CREATE TABLE admin_requests (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  uid TEXT NOT NULL UNIQUE DEFAULT (lower(hex(randomblob(16)))),
  type TEXT NOT NULL CHECK(type IN ('event', 'talk', 'project', 'media', 'conduct', 'privacy')),
  origin TEXT NOT NULL CHECK(origin IN ('web', 'whatsapp')),
  name TEXT NOT NULL,
  contact TEXT NOT NULL,
  title TEXT NOT NULL,
  description TEXT NOT NULL,
  extra TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'received' CHECK(status IN ('received', 'triage', 'review', 'waiting', 'approved', 'closed', 'rejected')),
  priority TEXT NOT NULL DEFAULT 'normal' CHECK(priority IN ('low', 'normal', 'high', 'urgent')),
  assignee_id INTEGER REFERENCES admins(github_id),
  linked_id INTEGER REFERENCES content_documents(id),
  created_at INTEGER NOT NULL DEFAULT (unixepoch()),
  updated_at INTEGER NOT NULL DEFAULT (unixepoch()),
  closed_at INTEGER,
  hold_until INTEGER,
  hold_reason TEXT NOT NULL DEFAULT '',
  version INTEGER NOT NULL DEFAULT 1
);

CREATE INDEX admin_requests_queue ON admin_requests(type, status, priority, created_at DESC);
CREATE INDEX admin_requests_assignee ON admin_requests(assignee_id, created_at DESC);
CREATE INDEX admin_requests_retention ON admin_requests(closed_at) WHERE closed_at IS NOT NULL;

CREATE TABLE request_attachments (
  request_id INTEGER NOT NULL REFERENCES admin_requests(id) ON DELETE CASCADE,
  asset_id TEXT NOT NULL,
  PRIMARY KEY(request_id, asset_id)
);

CREATE TABLE request_conflicts (
  request_id INTEGER NOT NULL REFERENCES admin_requests(id) ON DELETE CASCADE,
  github_id INTEGER NOT NULL REFERENCES admins(github_id),
  PRIMARY KEY(request_id, github_id)
);

CREATE TABLE request_history (
  id INTEGER PRIMARY KEY,
  request_id INTEGER NOT NULL REFERENCES admin_requests(id) ON DELETE CASCADE,
  author_id INTEGER NOT NULL REFERENCES admins(github_id),
  action TEXT NOT NULL,
  detail TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX request_history_request ON request_history(request_id, id DESC);

CREATE TABLE request_notifications (
  request_id INTEGER NOT NULL REFERENCES admin_requests(id) ON DELETE CASCADE,
  recipient_id INTEGER NOT NULL REFERENCES admins(github_id),
  created_at INTEGER NOT NULL DEFAULT (unixepoch()),
  read_at INTEGER,
  PRIMARY KEY(request_id, recipient_id)
);
CREATE INDEX request_notifications_unread ON request_notifications(recipient_id) WHERE read_at IS NULL;

CREATE TABLE email_outbox (
  id INTEGER PRIMARY KEY,
  request_id INTEGER NOT NULL REFERENCES admin_requests(id) ON DELETE CASCADE,
  recipient_id INTEGER NOT NULL REFERENCES admins(github_id),
  attempts INTEGER NOT NULL DEFAULT 0,
  next_attempt_at INTEGER NOT NULL DEFAULT (unixepoch()),
  sent_at INTEGER,
  failed_at INTEGER,
  UNIQUE(request_id, recipient_id)
);
CREATE INDEX email_outbox_due ON email_outbox(next_attempt_at) WHERE sent_at IS NULL AND failed_at IS NULL;

CREATE TABLE retention_policies (
  category TEXT PRIMARY KEY,
  days INTEGER NOT NULL CHECK(days BETWEEN 1 AND 3650)
);

INSERT INTO retention_policies(category, days) VALUES
  ('event', 180), ('talk', 180), ('project', 180), ('media', 90),
  ('conduct', 365), ('privacy', 365), ('analytics', 90), ('quarantine', 90),
  ('notifications', 90);

CREATE TABLE retention_policy_history (
  id INTEGER PRIMARY KEY,
  category TEXT NOT NULL REFERENCES retention_policies(category),
  previous_days INTEGER NOT NULL,
  days INTEGER NOT NULL,
  author_id INTEGER NOT NULL REFERENCES admins(github_id),
  created_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE retention_runs (
  id INTEGER PRIMARY KEY,
  executed_at INTEGER NOT NULL,
  erased_requests INTEGER NOT NULL
);

CREATE TABLE request_erasure_log (
  request_uid TEXT PRIMARY KEY,
  erased_at INTEGER NOT NULL
);
