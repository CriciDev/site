CREATE TABLE content_documents (
  id INTEGER PRIMARY KEY,
  kind TEXT NOT NULL,
  slug TEXT NOT NULL,
  current_revision_id INTEGER,
  public_revision_id INTEGER,
  first_published_at TEXT,
  removed_at TEXT,
  UNIQUE (kind, slug),
  FOREIGN KEY (id, current_revision_id) REFERENCES content_revisions(document_id, id),
  FOREIGN KEY (id, public_revision_id) REFERENCES content_revisions(document_id, id),
  CHECK (removed_at IS NULL OR public_revision_id IS NULL)
);

CREATE TABLE content_revisions (
  id INTEGER PRIMARY KEY,
  document_id INTEGER NOT NULL REFERENCES content_documents(id),
  title TEXT NOT NULL,
  fields_json TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(fields_json) AND json_type(fields_json) = 'object'),
  state TEXT NOT NULL CHECK (state IN ('draft', 'review', 'published', 'archived', 'removed')),
  author_id INTEGER NOT NULL DEFAULT 0 CHECK (author_id >= 0),
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
  restored_from_id INTEGER,
  UNIQUE (document_id, id),
  FOREIGN KEY (document_id, restored_from_id) REFERENCES content_revisions(document_id, id)
);

CREATE TABLE content_audit (
  id INTEGER PRIMARY KEY,
  document_id INTEGER NOT NULL REFERENCES content_documents(id),
  revision_id INTEGER NOT NULL UNIQUE,
  action TEXT NOT NULL,
  reason TEXT NOT NULL DEFAULT '',
  actor_id INTEGER NOT NULL CHECK (actor_id >= 0),
  created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
  FOREIGN KEY (document_id, revision_id) REFERENCES content_revisions(document_id, id)
);

CREATE TABLE content_removals (
  kind TEXT NOT NULL,
  slug_hash TEXT NOT NULL CHECK (length(slug_hash) = 64),
  scope TEXT NOT NULL DEFAULT 'document' CHECK (scope IN ('document', 'download', 'card')),
  removed_at TEXT NOT NULL,
  PRIMARY KEY (kind, slug_hash, scope)
);

CREATE INDEX content_public ON content_documents(kind, public_revision_id) WHERE removed_at IS NULL;
CREATE INDEX content_audit_document ON content_audit(document_id, id);
