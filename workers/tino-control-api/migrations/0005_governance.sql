CREATE TABLE IF NOT EXISTS housekeepers (
  instance_id TEXT NOT NULL,
  name TEXT NOT NULL,
  pin_hash TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  PRIMARY KEY (instance_id, name)
);

CREATE TABLE IF NOT EXISTS governance_queue (
  instance_id TEXT NOT NULL,
  room INTEGER NOT NULL,
  category TEXT NOT NULL DEFAULT '',
  kind TEXT NOT NULL,
  period TEXT NOT NULL DEFAULT '',
  state TEXT NOT NULL DEFAULT 'pending',
  by_name TEXT NOT NULL DEFAULT '',
  updated_at TEXT NOT NULL,
  PRIMARY KEY (instance_id, room)
);
