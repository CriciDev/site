ALTER TABLE github_public_cache ADD COLUMN failure_since INTEGER NOT NULL DEFAULT 0;

UPDATE github_public_cache SET failure_since = cycle_started_at
WHERE state IN ('unavailable', 'throttled');
