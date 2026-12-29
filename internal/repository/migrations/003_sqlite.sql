-- SQLite only. Executed inside the same transaction as the version insert.
-- Preserve the high water mark even when the highest workspace was deleted.
CREATE TEMP TABLE previous_sequence AS SELECT seq FROM sqlite_sequence WHERE name='workspaces';
ALTER TABLE api_tokens RENAME TO old_api_tokens;

ALTER TABLE admins RENAME TO old_admins;

CREATE TABLE admins (
  id INTEGER PRIMARY KEY CHECK(id=1) NOT NULL,
  user TEXT NOT NULL,
  hash TEXT NOT NULL
);
INSERT INTO admins (id, user, hash)
  SELECT id, user, hash FROM old_admins;

DROP TABLE old_admins;

ALTER TABLE apps RENAME TO old_apps;

CREATE TABLE apps (
  id TEXT NOT NULL CHECK(length(id)=36) PRIMARY KEY,
  added_order INTEGER NOT NULL,
  kind TEXT NOT NULL CHECK(kind IN ('local','online')),
  owner_id TEXT NOT NULL,
  icon_id TEXT NOT NULL,
  trust_confirmed INTEGER NOT NULL CHECK(trust_confirmed IN (0,1)),
  compatible INTEGER NOT NULL CHECK(compatible IN (0,1)),
  website TEXT NOT NULL,
  name TEXT NOT NULL,
  icon TEXT NOT NULL,
  description TEXT NOT NULL,
  entry TEXT NOT NULL,
  warning INTEGER NOT NULL CHECK(warning IN (0,1))
);
INSERT INTO apps (id, added_order, kind, owner_id, icon_id, trust_confirmed, compatible, website, name, icon, description, entry, warning)
  SELECT id, added_order, kind, owner_id, icon_id, trust_confirmed, compatible, website, name, icon, description, entry, warning FROM old_apps;

DROP TABLE old_apps;

ALTER TABLE sessions RENAME TO old_sessions;

CREATE TABLE sessions (
  token_hash BLOB NOT NULL CHECK(typeof(token_hash)='blob' AND length(token_hash)=32) PRIMARY KEY,
  csrf TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL
);
INSERT INTO sessions (token_hash, csrf, created_at, expires_at)
  SELECT token_hash, csrf, created_at, expires_at FROM old_sessions;

DROP TABLE old_sessions;

CREATE INDEX session_expiry ON sessions(expires_at);

ALTER TABLE embed_settings RENAME TO old_embed_settings;

CREATE TABLE embed_settings (
  id INTEGER PRIMARY KEY CHECK(id=1) NOT NULL,
  enabled INTEGER NOT NULL CHECK(enabled IN (0,1)),
  origins TEXT NOT NULL CHECK((typeof(origins)='text' AND json_valid(origins)))
);
INSERT INTO embed_settings (id, enabled, origins)
  SELECT id, enabled, origins FROM old_embed_settings;

DROP TABLE old_embed_settings;

ALTER TABLE workspaces RENAME TO old_workspaces;

CREATE TABLE workspaces (
  id INTEGER PRIMARY KEY AUTOINCREMENT NOT NULL,
  version INTEGER NOT NULL CHECK(version>0),
  name TEXT NOT NULL,
  name_key TEXT NOT NULL UNIQUE,
  layout TEXT NOT NULL CHECK((typeof(layout)='text' AND json_valid(layout)))
);
INSERT INTO workspaces (id, version, name, name_key, layout)
  SELECT id, version, name, lower(name), CAST(layout AS TEXT) FROM old_workspaces;

UPDATE sqlite_sequence SET seq=max(seq,coalesce((SELECT seq FROM previous_sequence),0)) WHERE name='workspaces';
DROP TABLE previous_sequence;

DROP TABLE old_workspaces;

ALTER TABLE api_principals RENAME TO old_api_principals;

CREATE TABLE api_principals (
  id TEXT NOT NULL CHECK(length(id)=36) PRIMARY KEY,
  name TEXT NOT NULL,
  created_at INTEGER NOT NULL
);
INSERT INTO api_principals (id, name, created_at)
  SELECT id, name, created_at FROM old_api_principals;

CREATE INDEX principal_order ON api_principals(created_at,id);

CREATE TABLE api_tokens (
  id TEXT NOT NULL CHECK(length(id)=36) PRIMARY KEY,
  principal_id TEXT NOT NULL CHECK(length(principal_id)=36),
  secret_hash BLOB NOT NULL CHECK(typeof(secret_hash)='blob' AND length(secret_hash)=32),
  scopes TEXT NOT NULL CHECK((typeof(scopes)='text' AND json_valid(scopes))),
  created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL,
  revoked_at INTEGER NULL,
  FOREIGN KEY(principal_id) REFERENCES api_principals(id)
);
INSERT INTO api_tokens (id, principal_id, secret_hash, scopes, created_at, expires_at, revoked_at)
  SELECT id, principal_id, secret_hash, scopes, created_at, expires_at, revoked_at FROM old_api_tokens;

DROP TABLE old_api_tokens;

DROP TABLE old_api_principals;

CREATE INDEX token_order ON api_tokens(principal_id,created_at,id);

ALTER TABLE api_icons RENAME TO old_api_icons;

CREATE TABLE api_icons (
  icon_id TEXT NOT NULL CHECK(length(icon_id)=36) PRIMARY KEY,
  principal_id TEXT NOT NULL CHECK(length(principal_id)=36),
  digest BLOB NOT NULL CHECK(typeof(digest)='blob' AND length(digest)=32),
  width INTEGER NOT NULL CHECK(width>0),
  height INTEGER NOT NULL CHECK(height>0),
  created_at INTEGER NOT NULL,
  retained_at INTEGER NOT NULL,
  UNIQUE(principal_id,digest)
);
INSERT INTO api_icons (icon_id, principal_id, digest, width, height, created_at, retained_at)
  SELECT icon_id, principal_id, digest, width, height, created_at, retained_at FROM old_api_icons;

DROP TABLE old_api_icons;

ALTER TABLE api_idempotency RENAME TO old_api_idempotency;

CREATE TABLE api_idempotency (
  principal_id TEXT NOT NULL CHECK(length(principal_id)=36),
  method TEXT NOT NULL,
  path TEXT NOT NULL,
  request_key TEXT NOT NULL,
  fingerprint BLOB NOT NULL CHECK(typeof(fingerprint)='blob' AND length(fingerprint)=32),
  status TEXT NOT NULL CHECK(status IN ('in_progress','succeeded')),
  status_code INTEGER NOT NULL DEFAULT 0,
  response TEXT NULL CHECK(response IS NULL OR (typeof(response)='text' AND json_valid(response))),
  resource_id TEXT NULL,
  created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL,
  PRIMARY KEY(principal_id,method,path,request_key)
);
INSERT INTO api_idempotency (principal_id, method, path, request_key, fingerprint, status, status_code, response, resource_id, created_at, expires_at)
  SELECT principal_id, method, path, "key", fingerprint, status, status_code, CAST(response AS TEXT), resource_id, created_at, expires_at FROM old_api_idempotency;

DROP TABLE old_api_idempotency;

CREATE INDEX request_expiry ON api_idempotency(expires_at);

CREATE INDEX pending_cleanup ON api_idempotency(status,created_at);
