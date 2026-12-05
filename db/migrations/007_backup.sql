CREATE TABLE backup_runs (
  slot TEXT PRIMARY KEY,
  state TEXT NOT NULL CHECK (state IN ('running', 'verified', 'error')),
  started_at INTEGER NOT NULL,
  finished_at INTEGER NOT NULL DEFAULT 0,
  retry_at INTEGER NOT NULL,
  attempts INTEGER NOT NULL,
  archive TEXT NOT NULL,
  bytes INTEGER NOT NULL DEFAULT 0,
  stage TEXT NOT NULL DEFAULT ''
);

CREATE INDEX backup_runs_started ON backup_runs(started_at DESC);
