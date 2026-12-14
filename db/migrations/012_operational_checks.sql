CREATE TABLE operational_checks (
  task TEXT PRIMARY KEY,
  first_checked_at INTEGER NOT NULL,
  checked_at INTEGER NOT NULL,
  consecutive_failures INTEGER NOT NULL
);
