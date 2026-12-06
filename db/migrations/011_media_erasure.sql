CREATE TABLE media_erasure_fingerprints (
  sha256 TEXT PRIMARY KEY CHECK (length(sha256) = 64),
  removed_at INTEGER NOT NULL
);

ALTER TABLE media_assets ADD COLUMN delete_attempted_at INTEGER;

CREATE INDEX content_asset_references ON content_revisions (json_extract(fields_json, '$.asset'))
  WHERE json_extract(fields_json, '$.asset') IS NOT NULL;

CREATE INDEX media_asset_digest ON media_assets(sha256) WHERE revoked_at IS NULL;
CREATE INDEX media_pending_deletion ON media_assets(delete_attempted_at, revoked_at, id)
  WHERE revoked_at IS NOT NULL AND deleted_at IS NULL;

CREATE TRIGGER remove_unused_document_media
BEFORE UPDATE OF removed_at ON content_documents
WHEN OLD.removed_at IS NULL AND NEW.removed_at IS NOT NULL AND OLD.kind IN ('media', 'material')
BEGIN
  UPDATE media_assets
  SET revoked_at = unixepoch(NEW.removed_at),
      revoked_by = (SELECT author_id FROM content_revisions WHERE id = NEW.current_revision_id)
  WHERE revoked_at IS NULL
    AND sha256 IN (
      SELECT a.sha256 FROM content_revisions r
      JOIN media_assets a ON a.id = json_extract(r.fields_json, '$.asset')
      WHERE r.document_id = OLD.id
    )
    AND NOT EXISTS (
      SELECT 1 FROM content_revisions r
      JOIN content_documents d ON d.id = r.document_id
      WHERE json_extract(r.fields_json, '$.asset') = media_assets.id
        AND d.id <> OLD.id AND d.kind IN ('media', 'material') AND d.removed_at IS NULL
        AND r.id IN (d.current_revision_id, d.public_revision_id)
    );
END;

CREATE TRIGGER detach_revoked_media
AFTER UPDATE OF revoked_at ON media_assets
WHEN OLD.revoked_at IS NULL AND NEW.revoked_at IS NOT NULL
BEGIN
  INSERT INTO media_erasure_fingerprints(sha256, removed_at)
    SELECT NEW.sha256, NEW.revoked_at WHERE NEW.revoked_by IS NOT NULL AND OLD.approved_at IS NOT NULL
    ON CONFLICT(sha256) DO UPDATE SET removed_at = max(removed_at, excluded.removed_at);
  DELETE FROM request_attachments WHERE asset_id = NEW.id;
  UPDATE media_assets SET request_id = NULL WHERE id = NEW.id;
  UPDATE content_audit SET reason = '' WHERE revision_id IN (
    SELECT r.id FROM content_revisions r JOIN content_documents d ON d.id = r.document_id
    WHERE json_extract(r.fields_json, '$.asset') = NEW.id
      AND r.id <> d.current_revision_id AND r.id IS NOT d.public_revision_id
  );
  UPDATE content_revisions SET title = 'Conteúdo removido', fields_json = '{}', state = 'removed' WHERE id IN (
    SELECT r.id FROM content_revisions r JOIN content_documents d ON d.id = r.document_id
    WHERE json_extract(r.fields_json, '$.asset') = NEW.id
      AND r.id <> d.current_revision_id AND r.id IS NOT d.public_revision_id
  );
END;

CREATE TRIGGER detach_deleted_request_media
AFTER DELETE ON admin_requests
BEGIN
  UPDATE media_assets
  SET request_id = NULL,
      revoked_at = CASE WHEN approved_at IS NULL THEN coalesce(revoked_at, unixepoch()) ELSE revoked_at END
  WHERE request_id = OLD.id;
END;

INSERT INTO media_erasure_fingerprints(sha256, removed_at)
SELECT sha256, max(revoked_at) FROM media_assets
WHERE revoked_at IS NOT NULL AND revoked_by IS NOT NULL AND approved_at IS NOT NULL GROUP BY sha256;

-- Older revisions were scrubbed before their objects could be found. Only retire
-- linked media when every known promoted document was removed and no live use remains.
UPDATE media_assets SET revoked_at = unixepoch(), revoked_by = 0
WHERE revoked_at IS NULL AND approved_at IS NOT NULL
  AND EXISTS (SELECT 1 FROM media_promotion_links p WHERE p.request_id = media_assets.request_id)
  AND NOT EXISTS (
    SELECT 1 FROM media_promotion_links p JOIN content_documents d ON d.id = p.document_id
    WHERE p.request_id = media_assets.request_id AND d.removed_at IS NULL
  )
  AND NOT EXISTS (
    SELECT 1 FROM content_revisions r JOIN content_documents d ON d.id = r.document_id
    WHERE json_extract(r.fields_json, '$.asset') = media_assets.id AND d.removed_at IS NULL
      AND r.id IN (d.current_revision_id, d.public_revision_id)
  );

UPDATE media_assets SET revoked_at = unixepoch()
WHERE revoked_at IS NULL AND approved_at IS NULL AND request_id IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM admin_requests r WHERE r.id = media_assets.request_id);

DELETE FROM request_attachments WHERE asset_id IN (SELECT id FROM media_assets WHERE revoked_at IS NOT NULL);
UPDATE media_assets SET request_id = NULL WHERE revoked_at IS NOT NULL
  OR (request_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM admin_requests r WHERE r.id = media_assets.request_id));
