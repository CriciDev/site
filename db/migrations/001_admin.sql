CREATE TABLE admins (
    github_id INTEGER PRIMARY KEY CHECK (github_id > 0),
    login TEXT NOT NULL DEFAULT '',
    role TEXT NOT NULL CHECK (role IN ('admin', 'organizer', 'editor')),
    active INTEGER NOT NULL CHECK (active IN (0, 1)),
    restricted INTEGER NOT NULL DEFAULT 0 CHECK (restricted IN (0, 1) AND (restricted = 0 OR role = 'admin')),
    notification_email TEXT NOT NULL DEFAULT '',
    revision INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE sessions_admin (
    token_hash BLOB PRIMARY KEY NOT NULL,
    github_id INTEGER NOT NULL REFERENCES admins(github_id),
    csrf TEXT NOT NULL,
    expires_at INTEGER NOT NULL,
    idle_until INTEGER NOT NULL
);

CREATE INDEX sessions_admin_by_user ON sessions_admin(github_id);

CREATE TABLE admin_access_audit (
    id INTEGER PRIMARY KEY,
    actor_id INTEGER REFERENCES admins(github_id),
    github_id INTEGER NOT NULL REFERENCES admins(github_id),
    action TEXT NOT NULL CHECK (action IN ('bootstrap', 'authorize', 'update')),
    role TEXT NOT NULL,
    active INTEGER NOT NULL,
    restricted INTEGER NOT NULL,
    created_at INTEGER NOT NULL
);
