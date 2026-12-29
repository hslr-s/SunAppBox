CREATE TABLE IF NOT EXISTS admins (
  id INT PRIMARY KEY CHECK(id=1),
  `user` VARCHAR(255) NOT NULL,
  hash VARCHAR(255) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS apps (
  id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
  added_order BIGINT NOT NULL,
  kind VARCHAR(12) NOT NULL CHECK(kind IN ('local','online')),
  owner_id VARCHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  icon_id VARCHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  trust_confirmed BOOL NOT NULL CHECK(trust_confirmed IN (0,1)),
  compatible BOOL NOT NULL CHECK(compatible IN (0,1)),
  website MEDIUMTEXT NOT NULL,
  name TEXT NOT NULL,
  icon MEDIUMTEXT NOT NULL,
  description MEDIUMTEXT NOT NULL,
  entry TEXT NOT NULL,
  warning BOOL NOT NULL CHECK(warning IN (0,1))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS sessions (
  token_hash VARBINARY(32) CHECK(octet_length(token_hash)=32) PRIMARY KEY,
  csrf VARCHAR(64) NOT NULL,
  created_at BIGINT NOT NULL,
  expires_at BIGINT NOT NULL,
  INDEX session_expiry(expires_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS embed_settings (
  id INT PRIMARY KEY CHECK(id=1),
  enabled BOOL NOT NULL CHECK(enabled IN (0,1)),
  origins MEDIUMTEXT NOT NULL CHECK(json_valid(origins))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS workspaces (
  id BIGINT AUTO_INCREMENT PRIMARY KEY,
  version BIGINT NOT NULL CHECK(version>0),
  name VARCHAR(48) NOT NULL,
  name_key VARCHAR(48) NOT NULL UNIQUE,
  layout MEDIUMTEXT NOT NULL CHECK(json_valid(layout))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS api_principals (
  id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
  name TEXT NOT NULL,
  created_at BIGINT NOT NULL,
  INDEX principal_order(created_at,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS api_tokens (
  id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
  principal_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  secret_hash VARBINARY(32) CHECK(octet_length(secret_hash)=32) NOT NULL,
  scopes TEXT NOT NULL CHECK(json_valid(scopes)),
  created_at BIGINT NOT NULL,
  expires_at BIGINT NOT NULL,
  revoked_at BIGINT NULL,
  FOREIGN KEY(principal_id) REFERENCES api_principals(id),
  INDEX token_order(principal_id,created_at,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS api_icons (
  icon_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
  principal_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  digest VARBINARY(32) CHECK(octet_length(digest)=32) NOT NULL,
  width INT NOT NULL CHECK(width>0),
  height INT NOT NULL CHECK(height>0),
  created_at BIGINT NOT NULL,
  retained_at BIGINT NOT NULL,
  UNIQUE(principal_id,digest)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS api_idempotency (
  principal_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  method VARCHAR(12) NOT NULL,
  path VARCHAR(256) NOT NULL,
  request_key VARCHAR(36) NOT NULL,
  fingerprint VARBINARY(32) CHECK(octet_length(fingerprint)=32) NOT NULL,
  status VARCHAR(16) NOT NULL CHECK(status IN ('in_progress','succeeded')),
  status_code INT NOT NULL DEFAULT 0,
  response MEDIUMTEXT NULL CHECK(response IS NULL OR json_valid(response)),
  resource_id VARCHAR(36) CHARACTER SET ascii COLLATE ascii_bin NULL,
  created_at BIGINT NOT NULL,
  expires_at BIGINT NOT NULL,
  PRIMARY KEY(principal_id,method,path,request_key),
  INDEX request_expiry(expires_at),
  INDEX pending_cleanup(status,created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
