CREATE TABLE admin_access_requests (
  github_id INTEGER PRIMARY KEY CHECK (github_id > 0),
  login TEXT NOT NULL,
  requested_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TRIGGER admin_access_request_authorized AFTER INSERT ON admins BEGIN
  DELETE FROM admin_access_requests WHERE github_id = NEW.github_id;
END;

INSERT INTO retention_policies (category, days) VALUES ('admin_access_requests', 30);
