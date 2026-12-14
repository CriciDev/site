package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"cricidev/site/internal/content"
)

const refreshInterval = 24 * time.Hour

type Cache struct {
	db  *sql.DB
	api githubClient
	now func() time.Time
}

func NewCache(db *sql.DB) *Cache {
	return &Cache{
		db: db,
		api: githubClient{base: githubAPI, http: &http.Client{
			Timeout: 8 * time.Second,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}},
		now: time.Now,
	}
}

func (cache *Cache) Refresh(ctx context.Context, store *content.Store) error {
	names, err := publicRepositories(ctx, store)
	if err != nil {
		return err
	}
	return cache.refresh(ctx, names)
}

func publicRepositories(ctx context.Context, store *content.Store) ([]string, error) {
	projects, err := store.ListPublic(ctx, "project")
	if err != nil {
		return nil, err
	}
	var names []string
	seen := make(map[string]bool)
	for _, project := range projects {
		if project.Fields["official"] != "true" {
			continue
		}
		repos, err := repositories(project.Fields["repositories"])
		if err != nil {
			return nil, err
		}
		for _, name := range repos {
			key := strings.ToLower(name)
			if !seen[key] {
				names = append(names, name)
				seen[key] = true
			}
		}
	}
	slices.Sort(names)
	return names, nil
}

func (cache *Cache) CheckRefresh(ctx context.Context, store *content.Store) error {
	names, err := publicRepositories(ctx, store)
	if err != nil {
		return err
	}
	now := cache.now()
	stale := now.Add(-36 * time.Hour).Unix()
	for _, name := range names {
		var failed bool
		err := cache.db.QueryRowContext(ctx, `SELECT
			(state IN ('unavailable', 'throttled') AND (
				attempts >= 3 OR (failure_since > 0 AND failure_since <= ?) OR (fetched_at > 0 AND fetched_at <= ?)))
			OR (state = 'ok' AND fetched_at <= ?)
			FROM github_public_cache WHERE repository = ?`, stale, stale, stale, name).Scan(&failed)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if failed {
			return errors.New("atualização GitHub atrasada ou com falhas persistentes")
		}
	}
	return nil
}

func (cache *Cache) refresh(ctx context.Context, names []string) error {
	if len(names) == 0 {
		return nil
	}
	var throttledUntil int64
	err := cache.db.QueryRowContext(ctx, `
		SELECT coalesce(max(next_attempt_at), 0) FROM github_public_cache WHERE state = 'throttled'
	`).Scan(&throttledUntil)
	if err != nil {
		return err
	}
	if cache.now().Unix() < throttledUntil {
		return nil
	}

	failures := 0
	for _, name := range names {
		stop, failed, err := cache.refreshOne(ctx, name)
		if err != nil {
			return err
		}
		if failed {
			failures++
		}
		if stop {
			break
		}
	}
	if failures > 0 {
		return fmt.Errorf("atualização GitHub indisponível em %d repositório(s)", failures)
	}
	return nil
}

func (cache *Cache) refreshOne(ctx context.Context, name string) (throttled, failed bool, err error) {
	now := cache.now().UTC()
	lease := now.Add(5 * time.Minute).Unix()
	var cycle, attempt int64
	err = cache.db.QueryRowContext(ctx, `
		INSERT INTO github_public_cache(repository, cycle_started_at, next_attempt_at, attempts)
		VALUES (?, ?, ?, 1)
		ON CONFLICT(repository) DO UPDATE SET
		  cycle_started_at = CASE WHEN github_public_cache.cycle_started_at <= ? THEN excluded.cycle_started_at ELSE github_public_cache.cycle_started_at END,
		  attempts = CASE WHEN github_public_cache.cycle_started_at <= ? THEN 1 ELSE github_public_cache.attempts + 1 END,
		  next_attempt_at = excluded.next_attempt_at
		WHERE github_public_cache.next_attempt_at <= ?
		RETURNING cycle_started_at, attempts
	`, name, now.Unix(), lease, now.Add(-refreshInterval).Unix(), now.Add(-refreshInterval).Unix(), now.Unix()).Scan(&cycle, &attempt)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}

	providerCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	data, fetchErr := cache.api.snapshot(providerCtx, name)
	cancel()
	checked := cache.now().UTC()
	next := checked.Add(refreshInterval)
	if fetchErr == nil {
		payload, err := json.Marshal(data)
		if err != nil {
			return false, false, err
		}
		_, err = cache.db.ExecContext(ctx, `
			UPDATE github_public_cache SET payload_json = ?, fetched_at = ?, checked_at = ?, next_attempt_at = ?, state = 'ok', failure_since = 0
			WHERE repository = ? AND next_attempt_at = ?
		`, string(payload), checked.Unix(), checked.Unix(), next.Unix(), name, lease)
		return false, false, err
	}
	if errors.Is(fetchErr, errRepositoryHidden) {
		_, err = cache.db.ExecContext(ctx, `
			UPDATE github_public_cache SET payload_json = '', fetched_at = 0, checked_at = ?, next_attempt_at = ?, state = 'hidden', failure_since = 0
			WHERE repository = ? AND next_attempt_at = ?
		`, checked.Unix(), next.Unix(), name, lease)
		return false, false, err
	}

	state := "unavailable"
	switch attempt {
	case 1:
		next = checked.Add(time.Hour)
	case 2:
		next = checked.Add(4 * time.Hour)
	default:
		next = time.Unix(cycle, 0).Add(refreshInterval)
		if next.Before(checked.Add(time.Hour)) {
			next = checked.Add(time.Hour)
		}
	}
	var status *githubStatusError
	if errors.As(fetchErr, &status) && status.throttled {
		state = "throttled"
		retryAt := status.retryAfter
		if retryAt.After(checked.Add(refreshInterval)) {
			retryAt = checked.Add(refreshInterval)
		}
		if retryAt.After(next) {
			next = retryAt
		}
	}
	_, err = cache.db.ExecContext(ctx, `
		UPDATE github_public_cache SET checked_at = ?, next_attempt_at = ?, state = ?, failure_since = coalesce(nullif(failure_since, 0), ?)
		WHERE repository = ? AND next_attempt_at = ?
	`, checked.Unix(), next.Unix(), state, checked.Unix(), name, lease)
	return state == "throttled", true, err
}

type repositoryView struct {
	githubSnapshot
	Updated time.Time
	Stale   bool
}

func (cache *Cache) snapshot(ctx context.Context, name string) (repositoryView, error) {
	var data, state string
	var fetched int64
	err := cache.db.QueryRowContext(ctx, `
		SELECT payload_json, state, fetched_at FROM github_public_cache WHERE repository = ?`, name).Scan(&data, &state, &fetched)
	if err != nil {
		return repositoryView{}, err
	}
	if fetched == 0 || data == "" || state == "hidden" {
		return repositoryView{}, sql.ErrNoRows
	}
	view := repositoryView{Updated: time.Unix(fetched, 0).UTC()}
	view.Stale = state != "ok" || cache.now().Sub(view.Updated) > 25*time.Hour
	if err := json.Unmarshal([]byte(data), &view.githubSnapshot); err != nil {
		return repositoryView{}, err
	}
	if !validRepository(view.Name) || !strings.EqualFold(view.Name, name) {
		return repositoryView{}, sql.ErrNoRows
	}
	return view, nil
}
