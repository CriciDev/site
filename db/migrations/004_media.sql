CREATE TABLE media_backends (
  name TEXT PRIMARY KEY CHECK (name IN ('local', 's3')),
  identity TEXT NOT NULL
);

CREATE TABLE media_upload_limits (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  photo_mb INTEGER NOT NULL CHECK (photo_mb BETWEEN 1 AND 10),
  pdf_mb INTEGER NOT NULL CHECK (pdf_mb BETWEEN 1 AND 20),
  photos INTEGER NOT NULL CHECK (photos BETWEEN 1 AND 10),
  total_mb INTEGER NOT NULL CHECK (total_mb BETWEEN 1 AND 50)
);

CREATE TABLE media_upload_limit_changes (
  id INTEGER PRIMARY KEY,
  actor_id INTEGER NOT NULL REFERENCES admins(github_id),
  photo_mb INTEGER NOT NULL,
  pdf_mb INTEGER NOT NULL,
  photos INTEGER NOT NULL,
  total_mb INTEGER NOT NULL,
  created_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE media_submissions (
  request_id INTEGER PRIMARY KEY REFERENCES admin_requests(id) ON DELETE CASCADE,
  kind TEXT NOT NULL CHECK (kind IN ('photo', 'video', 'pdf')),
  record_date TEXT NOT NULL,
  event_slug TEXT NOT NULL DEFAULT '',
  credit TEXT NOT NULL,
  license TEXT NOT NULL DEFAULT '',
  alt_text TEXT NOT NULL DEFAULT '',
  summary TEXT NOT NULL DEFAULT '',
  external_url TEXT NOT NULL DEFAULT '',
  created_at INTEGER NOT NULL,
  approved_at INTEGER,
  approved_by INTEGER
);

CREATE TABLE media_promotion_links (
  request_id INTEGER NOT NULL REFERENCES media_submissions(request_id) ON DELETE CASCADE,
  document_id INTEGER NOT NULL REFERENCES content_documents(id),
  PRIMARY KEY (request_id, document_id)
);

CREATE TABLE media_assets (
  id TEXT PRIMARY KEY CHECK (length(id) = 32),
  backend TEXT NOT NULL REFERENCES media_backends(name),
  kind TEXT NOT NULL CHECK (kind IN ('photo', 'pdf')),
  byte_size INTEGER NOT NULL CHECK (byte_size > 0),
  sha256 TEXT NOT NULL CHECK (length(sha256) = 64),
  width INTEGER NOT NULL DEFAULT 0,
  height INTEGER NOT NULL DEFAULT 0,
  thumbnail_bytes INTEGER NOT NULL DEFAULT 0,
  thumbnail_sha256 TEXT NOT NULL DEFAULT '',
  thumbnail_width INTEGER NOT NULL DEFAULT 0,
  thumbnail_height INTEGER NOT NULL DEFAULT 0,
  request_id INTEGER,
  publication INTEGER NOT NULL CHECK (publication IN (0, 1)),
  download INTEGER NOT NULL CHECK (download IN (0, 1)),
  card INTEGER NOT NULL CHECK (card IN (0, 1)),
  created_at INTEGER NOT NULL,
  approved_at INTEGER,
  approved_by INTEGER,
  revoked_at INTEGER,
  revoked_by INTEGER,
  deleted_at INTEGER,
  CHECK ((kind = 'pdf' AND width = 0 AND height = 0 AND thumbnail_bytes = 0)
    OR (kind = 'photo' AND width > 0 AND height > 0 AND thumbnail_bytes > 0
      AND length(thumbnail_sha256) = 64 AND thumbnail_width > 0 AND thumbnail_height > 0))
);

CREATE INDEX media_assets_request ON media_assets(request_id);
CREATE INDEX media_assets_revoked ON media_assets(revoked_at) WHERE deleted_at IS NULL;

CREATE TABLE media_asset_copies (
  asset_id TEXT NOT NULL REFERENCES media_assets(id),
  backend TEXT NOT NULL REFERENCES media_backends(name),
  PRIMARY KEY(asset_id, backend)
);
