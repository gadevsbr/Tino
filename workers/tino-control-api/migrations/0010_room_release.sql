CREATE TABLE commands_new (
  id TEXT PRIMARY KEY,
  instance_id TEXT NOT NULL,
  account TEXT NOT NULL,
  contact TEXT NOT NULL,
  action TEXT NOT NULL CHECK(action IN ('pause','resume','takeover','restart_quote','complete','room_assume','room_done','governance_reset','panel_refresh','room_release')),
  status TEXT NOT NULL CHECK(status IN ('pending','delivered','executed','failed')),
  message TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

INSERT INTO commands_new(id,instance_id,account,contact,action,status,message,created_at,updated_at)
SELECT id,instance_id,account,contact,action,status,message,created_at,updated_at FROM commands;

DROP TABLE commands;

ALTER TABLE commands_new RENAME TO commands;

CREATE INDEX commands_pending ON commands(instance_id,status,created_at);
