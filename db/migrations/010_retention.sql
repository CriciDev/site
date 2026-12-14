INSERT INTO retention_policies(category, days) VALUES
  ('administrative_audit', 365), ('editorial_revisions', 365);

CREATE TABLE retention_cutoffs (
  category TEXT PRIMARY KEY REFERENCES retention_policies(category),
  before_at INTEGER NOT NULL
);

CREATE TABLE retention_revision_erasure (
  revision_id INTEGER NOT NULL,
  created_at TEXT NOT NULL,
  erased_at INTEGER NOT NULL,
  PRIMARY KEY (revision_id, created_at)
);

CREATE INDEX content_revision_age ON content_revisions(julianday(created_at));

ALTER TABLE email_outbox ADD COLUMN queued_at INTEGER NOT NULL DEFAULT 0;
UPDATE email_outbox SET queued_at = min(next_attempt_at, unixepoch());

UPDATE request_history SET detail = '' WHERE action = 'Descarte suspenso';

UPDATE admins SET login = '', notification_email = '', restricted = 0, revision = revision + 1
WHERE active = 0 AND (login <> '' OR notification_email <> '' OR restricted <> 0);

UPDATE admin_requests AS q SET assignee_id = NULL, version = version + 1, updated_at = unixepoch()
WHERE q.type IN ('conduct', 'privacy') AND q.assignee_id IS NOT NULL AND NOT EXISTS (
  SELECT 1 FROM admins a WHERE a.github_id = q.assignee_id AND a.active = 1 AND a.role = 'admin' AND a.restricted = 1
);

CREATE TRIGGER release_restricted_assignee AFTER UPDATE OF active, role, restricted ON admins
WHEN OLD.active = 1 AND OLD.role = 'admin' AND OLD.restricted = 1
  AND (NEW.active = 0 OR NEW.role <> 'admin' OR NEW.restricted = 0)
BEGIN
  UPDATE admin_requests SET assignee_id = NULL, version = version + 1, updated_at = unixepoch()
  WHERE assignee_id = NEW.github_id AND type IN ('conduct', 'privacy');
END;
