package app

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"cricidev/site/internal/analytics"
	"cricidev/site/internal/server"
	_ "modernc.org/sqlite"
)

func Run() error {
	addr := env("ADDR", ":8080")
	dbPath := env("DB_PATH", "data/cricidev.db")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, store, err := openState(ctx, dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	cfg, err := loadConfig(dbPath)
	if err != nil {
		return err
	}
	platform, err := newPlatform(ctx, db, cfg)
	if err != nil {
		return err
	}
	srv := server.New(store, platform)
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       45 * time.Second,
		WriteTimeout:      90 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}

	workerCtx, cancelWorkers := context.WithCancel(ctx)
	var workers sync.WaitGroup
	defer func() {
		cancelWorkers()
		workers.Wait()
	}()
	if os.Getenv("SITE_JOBS_DISABLED") != "1" {
		workers.Go(func() { platform.Mail.Run(workerCtx) })
		if platform.Backup != nil {
			workers.Go(func() { platform.Backup.Run(workerCtx) })
		}
		workers.Go(func() {
			periodic(workerCtx, "GitHub", 15*time.Minute, func(ctx context.Context) error {
				return platform.Catalog.Refresh(ctx, platform.Content)
			})
		})
		workers.Go(func() {
			periodic(workerCtx, "retenção diária", 24*time.Hour, func(ctx context.Context) error {
				return purge(ctx, platform, store, time.Now())
			})
		})
	}

	log.Printf("cricidev site listening on %s", displayURL(addr))
	serve := make(chan error, 1)
	go func() { serve <- httpServer.ListenAndServe() }()
	select {
	case err := <-serve:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(shutdown); err != nil {
			_ = httpServer.Close()
			return err
		}
	}
	return nil
}

func purge(ctx context.Context, platform *server.Platform, store *analytics.Store, now time.Time) error {
	if _, err := platform.Content.Public(ctx, "policy", "privacidade"); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	_, requestErr := platform.Requests.Purge(ctx, now)
	analyticsDays, analyticsErr := platform.Requests.RetentionDays(ctx, "analytics")
	if analyticsErr == nil {
		_, analyticsErr = store.Purge(ctx, now.AddDate(0, 0, -analyticsDays))
	}
	quarantineDays, mediaErr := platform.Requests.RetentionDays(ctx, "quarantine")
	if mediaErr == nil {
		_, mediaErr = platform.Media.PruneQuarantine(ctx, now.AddDate(0, 0, -quarantineDays))
	}
	return errors.Join(requestErr, analyticsErr, mediaErr)
}

func periodic(ctx context.Context, name string, interval time.Duration, task func(context.Context) error) {
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for ctx.Err() == nil {
		if err := task(ctx); err != nil && ctx.Err() == nil {
			log.Printf("falha na tarefa %s", name)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func displayURL(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "http://" + addr
	}

	// When binding to all interfaces, log a browser-friendly local URL instead.
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "localhost"
	}

	return "http://" + net.JoinHostPort(host, port)
}
