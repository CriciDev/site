package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"cricidev/site/internal/app"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	if len(os.Args) == 1 {
		return app.Run()
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return app.Command(ctx, os.Args[1:])
}
