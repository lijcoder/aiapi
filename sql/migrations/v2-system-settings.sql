CREATE TABLE IF NOT EXISTS system_settings (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    skey        TEXT NOT NULL,
    svalue      TEXT NOT NULL DEFAULT '',
    value_type  TEXT NOT NULL DEFAULT 'string',
    description TEXT NOT NULL DEFAULT '',
    updated_at  DATETIME DEFAULT (datetime('now', 'localtime'))
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_system_settings_skey ON system_settings(skey);
