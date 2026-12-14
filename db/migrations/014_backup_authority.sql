CREATE TABLE backup_recovery (
    generation INTEGER NOT NULL DEFAULT 0,
    instance_id TEXT NOT NULL UNIQUE CHECK (length(instance_id) = 32),
    enrolled INTEGER NOT NULL DEFAULT 0 CHECK (enrolled IN (0, 1)),
    singleton INTEGER PRIMARY KEY CHECK (singleton = 1)
);
INSERT INTO backup_recovery (instance_id, singleton) VALUES (lower(hex(randomblob(16))), 1);

CREATE TRIGGER recovery_admin_insert AFTER INSERT ON admins BEGIN
    UPDATE backup_recovery SET generation = generation + 1;
END;
CREATE TRIGGER recovery_admin_access AFTER UPDATE OF github_id, role, active, restricted, revision ON admins BEGIN
    UPDATE backup_recovery SET generation = generation + 1;
END;
CREATE TRIGGER recovery_admin_delete AFTER DELETE ON admins BEGIN
    UPDATE backup_recovery SET generation = generation + 1;
END;

CREATE TRIGGER recovery_document_public AFTER UPDATE OF public_revision_id ON content_documents
WHEN OLD.public_revision_id IS NOT NEW.public_revision_id BEGIN
    UPDATE backup_recovery SET generation = generation + 1;
END;
CREATE TRIGGER recovery_content_removed AFTER INSERT ON content_removals BEGIN
    UPDATE backup_recovery SET generation = generation + 1;
END;
CREATE TRIGGER recovery_content_removal_updated AFTER UPDATE ON content_removals BEGIN
    UPDATE backup_recovery SET generation = generation + 1;
END;
CREATE TRIGGER recovery_asset_revoked AFTER UPDATE OF revoked_at ON media_assets
WHEN OLD.revoked_at IS NOT NEW.revoked_at BEGIN
    UPDATE backup_recovery SET generation = generation + 1;
END;
CREATE TRIGGER recovery_asset_fingerprint AFTER INSERT ON media_erasure_fingerprints BEGIN
    UPDATE backup_recovery SET generation = generation + 1;
END;
CREATE TRIGGER recovery_asset_fingerprint_updated AFTER UPDATE ON media_erasure_fingerprints BEGIN
    UPDATE backup_recovery SET generation = generation + 1;
END;

CREATE TRIGGER recovery_request_created AFTER INSERT ON admin_requests BEGIN
    UPDATE backup_recovery SET generation = generation + 1;
END;
CREATE TRIGGER recovery_request_updated AFTER UPDATE OF assignee_id, hold_until, closed_at, status ON admin_requests
WHEN OLD.assignee_id IS NOT NEW.assignee_id OR OLD.hold_until IS NOT NEW.hold_until
  OR OLD.closed_at IS NOT NEW.closed_at OR OLD.status IS NOT NEW.status BEGIN
    UPDATE backup_recovery SET generation = generation + 1;
END;
CREATE TRIGGER recovery_request_conflict AFTER INSERT ON request_conflicts BEGIN
    UPDATE backup_recovery SET generation = generation + 1;
END;
CREATE TRIGGER recovery_request_erased AFTER INSERT ON request_erasure_log BEGIN
    UPDATE backup_recovery SET generation = generation + 1;
END;
CREATE TRIGGER recovery_request_deleted AFTER DELETE ON admin_requests BEGIN
    UPDATE backup_recovery SET generation = generation + 1;
END;

CREATE TRIGGER recovery_retention_policy AFTER UPDATE OF days ON retention_policies
WHEN OLD.days <> NEW.days BEGIN
    UPDATE backup_recovery SET generation = generation + 1;
END;
CREATE TRIGGER recovery_retention_cutoff_insert AFTER INSERT ON retention_cutoffs BEGIN
    UPDATE backup_recovery SET generation = generation + 1;
END;
CREATE TRIGGER recovery_retention_cutoff_update AFTER UPDATE ON retention_cutoffs
WHEN OLD.before_at <> NEW.before_at BEGIN
    UPDATE backup_recovery SET generation = generation + 1;
END;
CREATE TRIGGER recovery_retention_revision AFTER INSERT ON retention_revision_erasure BEGIN
    UPDATE backup_recovery SET generation = generation + 1;
END;
