CREATE TABLE smtp_settings (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  revision INTEGER NOT NULL CHECK (revision >= 1),
  host TEXT NOT NULL,
  port INTEGER NOT NULL CHECK (port BETWEEN 1 AND 65535),
  mode TEXT NOT NULL CHECK (mode IN ('starttls', 'tls')),
  sender TEXT NOT NULL,
  username TEXT NOT NULL,
  secret BLOB
);

CREATE TABLE smtp_settings_history (
  revision INTEGER PRIMARY KEY,
  host TEXT NOT NULL,
  port INTEGER NOT NULL,
  mode TEXT NOT NULL,
  sender TEXT NOT NULL,
  changed_by INTEGER NOT NULL,
  changed_at INTEGER NOT NULL DEFAULT (unixepoch())
);

ALTER TABLE email_outbox ADD COLUMN last_error TEXT NOT NULL DEFAULT '';
