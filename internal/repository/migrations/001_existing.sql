CREATE TABLE IF NOT EXISTS sessions (
 token_hash BLOB PRIMARY KEY NOT NULL CHECK(length(token_hash)=32),
 csrf TEXT NOT NULL,
 created_at INTEGER NOT NULL,
 expires_at INTEGER NOT NULL
 ) WITHOUT ROWID;
 CREATE INDEX IF NOT EXISTS session_expiry ON sessions(expires_at);
CREATE TABLE IF NOT EXISTS embed_settings (
 id INTEGER PRIMARY KEY CHECK(id=1),
 enabled INTEGER NOT NULL DEFAULT 0,
 origins TEXT NOT NULL DEFAULT '[]'
 );
 INSERT OR IGNORE INTO embed_settings(id, enabled, origins) VALUES(1, 0, '[]');
CREATE TABLE IF NOT EXISTS api_principals (
 id TEXT PRIMARY KEY NOT NULL CHECK(length(id)=36),
 name TEXT NOT NULL,
 created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS api_tokens (
 id TEXT PRIMARY KEY NOT NULL CHECK(length(id)=36),
 principal_id TEXT NOT NULL REFERENCES api_principals(id),
 secret_hash BLOB NOT NULL CHECK(length(secret_hash)=32),
 scopes TEXT NOT NULL,
 created_at INTEGER NOT NULL,
 expires_at INTEGER NOT NULL,
 revoked_at INTEGER
);
CREATE INDEX IF NOT EXISTS api_tokens_principal ON api_tokens(principal_id);
CREATE TABLE IF NOT EXISTS api_idempotency (
 principal_id TEXT NOT NULL,
 method TEXT NOT NULL,
 path TEXT NOT NULL,
 key TEXT NOT NULL,
 fingerprint BLOB NOT NULL CHECK(length(fingerprint)=32),
 status TEXT NOT NULL,
 status_code INTEGER NOT NULL DEFAULT 0,
 response BLOB,
 resource_id TEXT,
 created_at INTEGER NOT NULL,
 expires_at INTEGER NOT NULL,
 PRIMARY KEY (principal_id, method, path, key)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS api_icons (
 icon_id TEXT PRIMARY KEY NOT NULL CHECK(length(icon_id)=36),
 principal_id TEXT NOT NULL,
 digest BLOB NOT NULL CHECK(length(digest)=32),
 width INTEGER NOT NULL,
 height INTEGER NOT NULL,
 created_at INTEGER NOT NULL,
 retained_at INTEGER NOT NULL,
 UNIQUE(principal_id, digest)
);
CREATE TABLE IF NOT EXISTS workspaces(id INTEGER PRIMARY KEY AUTOINCREMENT,version INTEGER NOT NULL,name TEXT UNIQUE NOT NULL,layout BLOB NOT NULL);
