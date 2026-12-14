ALTER TABLE sessions ADD COLUMN sequence INTEGER NOT NULL DEFAULT 0;
CREATE INDEX idx_events_created_julian ON events (julianday(created_at));
