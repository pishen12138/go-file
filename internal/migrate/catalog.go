// Package migrate owns the database schema used by the M1 platform.
package migrate

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"hash"
)

// Dialect identifies the SQL dialect used by a database.
type Dialect string

const (
	SQLite Dialect = "sqlite"
	MySQL  Dialect = "mysql"

	// DialectSQLite and DialectMySQL are descriptive aliases for SQLite and MySQL.
	DialectSQLite = SQLite
	DialectMySQL  = MySQL
)

// Migration is an immutable migration descriptor. Its SQL is exposed only
// through Statements, which returns a copy.
type Migration struct {
	version int64
	name    string
	sqlite  []string
	mysql   []string
}

// Version returns the monotonically increasing migration version.
func (m Migration) Version() int64 { return m.version }

// Name returns the stable migration name.
func (m Migration) Name() string { return m.name }

// Statements returns a copy of the statements for dialect.
func (m Migration) Statements(dialect Dialect) ([]string, error) {
	statements, err := m.statements(dialect)
	if err != nil {
		return nil, err
	}
	return append([]string(nil), statements...), nil
}

func (m Migration) statements(dialect Dialect) ([]string, error) {
	switch dialect {
	case SQLite:
		return m.sqlite, nil
	case MySQL:
		return m.mysql, nil
	default:
		return nil, &DialectError{Dialect: dialect}
	}
}

// Checksum returns the deterministic SHA-256 checksum for this migration and
// dialect. Length-prefixing makes the input unambiguous without depending on
// statement separators or platform line endings.
func (m Migration) Checksum(dialect Dialect) (string, error) {
	statements, err := m.statements(dialect)
	if err != nil {
		return "", err
	}

	h := sha256.New()
	writeInt64(h, m.version)
	writeString(h, m.name)
	writeString(h, string(dialect))
	writeInt64(h, int64(len(statements)))
	for _, statement := range statements {
		writeString(h, statement)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func writeInt64(h hash.Hash, value int64) {
	var encoded [8]byte
	binary.BigEndian.PutUint64(encoded[:], uint64(value))
	_, _ = h.Write(encoded[:])
}

func writeString(h hash.Hash, value string) {
	writeInt64(h, int64(len(value)))
	_, _ = h.Write([]byte(value))
}

// Catalog returns a deep copy of the ordered migration catalog.
func Catalog() []Migration {
	result := make([]Migration, len(initialCatalog))
	for i, migration := range initialCatalog {
		result[i] = migration
		result[i].sqlite = append([]string(nil), migration.sqlite...)
		result[i].mysql = append([]string(nil), migration.mysql...)
	}
	return result
}

var initialCatalog = []Migration{
	{
		version: 1,
		name:    "m1_identity_sessions_audit_uploads",
		sqlite: []string{
			`CREATE TABLE m1_install_state (
    id INTEGER NOT NULL PRIMARY KEY CHECK (id = 1),
    installed_at INTEGER,
    global_epoch INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
)`,
			`CREATE TABLE m1_users (
    id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    username TEXT NOT NULL COLLATE BINARY UNIQUE,
    password_hash BLOB NOT NULL,
    reset_required INTEGER NOT NULL DEFAULT 0 CHECK (reset_required IN (0, 1)),
    role TEXT NOT NULL CHECK (role IN ('admin', 'user')),
    status TEXT NOT NULL CHECK (status IN ('active', 'disabled')),
    auth_version INTEGER NOT NULL DEFAULT 1,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
)`,
			`CREATE TABLE m1_sessions (
    id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    lookup_id BLOB NOT NULL UNIQUE,
    secret_hmac BLOB NOT NULL,
    csrf_hmac BLOB NOT NULL,
    user_id INTEGER,
    idle_expires_at INTEGER NOT NULL,
    absolute_expires_at INTEGER NOT NULL,
    last_seen_at INTEGER NOT NULL,
    revoked_at INTEGER,
    auth_version INTEGER NOT NULL,
    global_epoch INTEGER NOT NULL,
    created_at INTEGER NOT NULL,
    FOREIGN KEY (user_id) REFERENCES m1_users(id) ON DELETE SET NULL
)`,
			`CREATE INDEX m1_sessions_user_id_idx ON m1_sessions(user_id)`,
			`CREATE INDEX m1_sessions_expiry_idx ON m1_sessions(idle_expires_at, absolute_expires_at)`,
			`CREATE TABLE m1_api_tokens (
    id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    lookup_id BLOB NOT NULL UNIQUE,
    secret_hmac BLOB NOT NULL,
    key_id TEXT NOT NULL,
    user_id INTEGER NOT NULL,
    auth_version INTEGER NOT NULL,
    name TEXT NOT NULL,
    scopes TEXT NOT NULL,
    expires_at INTEGER,
    revoked_at INTEGER,
    last_used_at INTEGER,
    created_at INTEGER NOT NULL,
    FOREIGN KEY (user_id) REFERENCES m1_users(id) ON DELETE CASCADE
)`,
			`CREATE INDEX m1_api_tokens_user_id_idx ON m1_api_tokens(user_id)`,
			`CREATE INDEX m1_api_tokens_expires_at_idx ON m1_api_tokens(expires_at)`,
			`CREATE TABLE m1_audit_head (
    id INTEGER NOT NULL PRIMARY KEY CHECK (id = 1),
    last_event_id INTEGER NOT NULL,
    last_event_hash BLOB NOT NULL,
    anchor_hmac BLOB NOT NULL,
    updated_at INTEGER NOT NULL
)`,
			`CREATE TABLE m1_audit_events (
    event_id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    occurred_at INTEGER NOT NULL,
    actor_user_id INTEGER,
    auth_method TEXT NOT NULL,
    target_type TEXT NOT NULL,
    target_id TEXT,
    action TEXT NOT NULL,
    result TEXT NOT NULL,
    reason TEXT,
    request_id TEXT NOT NULL,
    source_channel TEXT NOT NULL,
    before_json TEXT,
    after_json TEXT,
    previous_hash BLOB NOT NULL,
    event_hash BLOB NOT NULL UNIQUE
)`,
			`CREATE INDEX m1_audit_events_actor_idx ON m1_audit_events(actor_user_id)`,
			`CREATE INDEX m1_audit_events_occurred_at_idx ON m1_audit_events(occurred_at)`,
			`CREATE INDEX m1_audit_events_recovery_idx ON m1_audit_events(target_type, target_id, action, result)`,
			`CREATE TABLE m1_upload_intakes (
    id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    lookup_id BLOB NOT NULL UNIQUE,
    user_id INTEGER,
    original_filename TEXT NOT NULL,
    storage_key TEXT NOT NULL UNIQUE,
	artifact_id TEXT NOT NULL UNIQUE,
    content_type TEXT NOT NULL,
    expected_size INTEGER NOT NULL CHECK (expected_size >= 0),
    received_size INTEGER NOT NULL DEFAULT 0 CHECK (received_size >= 0),
    content_sha256 BLOB,
    status TEXT NOT NULL CHECK (status IN ('reserved', 'staged', 'failed')),
    expires_at INTEGER,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    FOREIGN KEY (user_id) REFERENCES m1_users(id) ON DELETE SET NULL
)`,
			`CREATE INDEX m1_upload_intakes_user_id_idx ON m1_upload_intakes(user_id)`,
			`CREATE INDEX m1_upload_intakes_status_expiry_idx ON m1_upload_intakes(status, expires_at)`,
			`CREATE TABLE m1_quota_reservations (
    id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    intake_id INTEGER NOT NULL UNIQUE,
    user_id INTEGER,
    reserved_bytes INTEGER NOT NULL CHECK (reserved_bytes >= 0),
    expires_at INTEGER NOT NULL,
    released_at INTEGER,
    created_at INTEGER NOT NULL,
    FOREIGN KEY (intake_id) REFERENCES m1_upload_intakes(id) ON DELETE CASCADE,
    FOREIGN KEY (user_id) REFERENCES m1_users(id) ON DELETE SET NULL
)`,
			`CREATE INDEX m1_quota_reservations_user_id_idx ON m1_quota_reservations(user_id)`,
			`CREATE INDEX m1_quota_reservations_expiry_idx ON m1_quota_reservations(expires_at, released_at)`,
		},
		mysql: []string{
			`CREATE TABLE m1_install_state (
    id ENUM('1') CHARACTER SET ascii COLLATE ascii_bin NOT NULL PRIMARY KEY DEFAULT '1',
    installed_at BIGINT NULL,
    global_epoch BIGINT NOT NULL DEFAULT 0,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m1_users (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    username VARCHAR(191) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    password_hash VARBINARY(255) NOT NULL,
    reset_required ENUM('0', '1') CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '0',
    role ENUM('user', 'admin') CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT 'user',
    status ENUM('disabled', 'active') CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT 'disabled',
    auth_version BIGINT NOT NULL DEFAULT 1,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL,
    UNIQUE KEY m1_users_username_uq (username)
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m1_sessions (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    lookup_id VARBINARY(64) NOT NULL,
    secret_hmac VARBINARY(64) NOT NULL,
    csrf_hmac VARBINARY(64) NOT NULL,
    user_id BIGINT NULL,
    idle_expires_at BIGINT NOT NULL,
    absolute_expires_at BIGINT NOT NULL,
    last_seen_at BIGINT NOT NULL,
    revoked_at BIGINT NULL,
    auth_version BIGINT NOT NULL,
    global_epoch BIGINT NOT NULL,
    created_at BIGINT NOT NULL,
    UNIQUE KEY m1_sessions_lookup_id_uq (lookup_id),
    KEY m1_sessions_user_id_idx (user_id),
    KEY m1_sessions_expiry_idx (idle_expires_at, absolute_expires_at),
    CONSTRAINT m1_sessions_user_fk FOREIGN KEY (user_id) REFERENCES m1_users(id) ON DELETE SET NULL
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m1_api_tokens (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    lookup_id VARBINARY(64) NOT NULL,
    secret_hmac VARBINARY(64) NOT NULL,
    key_id VARCHAR(191) NOT NULL,
    user_id BIGINT NOT NULL,
    auth_version BIGINT NOT NULL,
    name VARCHAR(255) NOT NULL,
    scopes TEXT NOT NULL,
    expires_at BIGINT NULL,
    revoked_at BIGINT NULL,
    last_used_at BIGINT NULL,
    created_at BIGINT NOT NULL,
    UNIQUE KEY m1_api_tokens_lookup_id_uq (lookup_id),
    KEY m1_api_tokens_user_id_idx (user_id),
    KEY m1_api_tokens_expires_at_idx (expires_at),
    CONSTRAINT m1_api_tokens_user_fk FOREIGN KEY (user_id) REFERENCES m1_users(id) ON DELETE CASCADE
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m1_audit_head (
    id ENUM('1') CHARACTER SET ascii COLLATE ascii_bin NOT NULL PRIMARY KEY DEFAULT '1',
    last_event_id BIGINT NOT NULL,
    last_event_hash VARBINARY(64) NOT NULL,
    anchor_hmac VARBINARY(64) NOT NULL,
    updated_at BIGINT NOT NULL
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m1_audit_events (
    event_id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    occurred_at BIGINT NOT NULL,
    actor_user_id BIGINT NULL,
    auth_method VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    target_type VARCHAR(191) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    target_id VARCHAR(255) CHARACTER SET ascii COLLATE ascii_bin NULL,
    action VARCHAR(191) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    result VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    reason VARCHAR(255) NULL,
    request_id VARCHAR(191) NOT NULL,
    source_channel VARCHAR(64) NOT NULL,
    before_json TEXT NULL,
    after_json TEXT NULL,
    previous_hash VARBINARY(64) NOT NULL,
    event_hash VARBINARY(64) NOT NULL,
    UNIQUE KEY m1_audit_events_hash_uq (event_hash),
    KEY m1_audit_events_actor_idx (actor_user_id),
    KEY m1_audit_events_occurred_at_idx (occurred_at),
    KEY m1_audit_events_recovery_idx (target_type, target_id, action, result)
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m1_upload_intakes (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    lookup_id VARBINARY(64) NOT NULL,
    user_id BIGINT NULL,
    original_filename VARCHAR(1024) NOT NULL,
    storage_key CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
	artifact_id CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    content_type VARCHAR(255) NOT NULL,
    expected_size BIGINT UNSIGNED NOT NULL,
    received_size BIGINT UNSIGNED NOT NULL DEFAULT 0,
    content_sha256 VARBINARY(64) NULL,
    status ENUM('failed', 'reserved', 'staged') CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT 'failed',
    expires_at BIGINT NULL,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL,
    UNIQUE KEY m1_upload_intakes_lookup_id_uq (lookup_id),
    UNIQUE KEY m1_upload_intakes_storage_key_uq (storage_key),
	UNIQUE KEY m1_upload_intakes_artifact_id_uq (artifact_id),
    KEY m1_upload_intakes_user_id_idx (user_id),
    KEY m1_upload_intakes_status_expiry_idx (status, expires_at),
    CONSTRAINT m1_upload_intakes_user_fk FOREIGN KEY (user_id) REFERENCES m1_users(id) ON DELETE SET NULL
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m1_quota_reservations (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    intake_id BIGINT NOT NULL,
    user_id BIGINT NULL,
    reserved_bytes BIGINT UNSIGNED NOT NULL,
    expires_at BIGINT NOT NULL,
    released_at BIGINT NULL,
    created_at BIGINT NOT NULL,
    UNIQUE KEY m1_quota_reservations_intake_uq (intake_id),
    KEY m1_quota_reservations_user_id_idx (user_id),
    KEY m1_quota_reservations_expiry_idx (expires_at, released_at),
    CONSTRAINT m1_quota_reservations_intake_fk FOREIGN KEY (intake_id) REFERENCES m1_upload_intakes(id) ON DELETE CASCADE,
    CONSTRAINT m1_quota_reservations_user_fk FOREIGN KEY (user_id) REFERENCES m1_users(id) ON DELETE SET NULL
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
		},
	},
	{
		version: 2,
		name:    "m1_api_token_expiry_required",
		sqlite: []string{
			`UPDATE m1_api_tokens SET expires_at = created_at, revoked_at = COALESCE(revoked_at, created_at) WHERE expires_at IS NULL`,
			`DROP INDEX m1_api_tokens_user_id_idx`,
			`DROP INDEX m1_api_tokens_expires_at_idx`,
			`ALTER TABLE m1_api_tokens RENAME TO m1_api_tokens_v1`,
			`CREATE TABLE m1_api_tokens (
    id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    lookup_id BLOB NOT NULL UNIQUE,
    secret_hmac BLOB NOT NULL,
    key_id TEXT NOT NULL,
    user_id INTEGER NOT NULL,
    auth_version INTEGER NOT NULL,
    name TEXT NOT NULL,
    scopes TEXT NOT NULL,
    expires_at INTEGER NOT NULL,
    revoked_at INTEGER,
    last_used_at INTEGER,
    created_at INTEGER NOT NULL,
    FOREIGN KEY (user_id) REFERENCES m1_users(id) ON DELETE CASCADE
)`,
			`INSERT INTO m1_api_tokens (id, lookup_id, secret_hmac, key_id, user_id, auth_version, name, scopes, expires_at, revoked_at, last_used_at, created_at)
SELECT id, lookup_id, secret_hmac, key_id, user_id, auth_version, name, scopes, expires_at, revoked_at, last_used_at, created_at FROM m1_api_tokens_v1`,
			`DROP TABLE m1_api_tokens_v1`,
			`CREATE INDEX m1_api_tokens_user_id_idx ON m1_api_tokens(user_id)`,
			`CREATE INDEX m1_api_tokens_expires_at_idx ON m1_api_tokens(expires_at)`,
		},
		mysql: []string{
			`UPDATE m1_api_tokens SET expires_at = created_at, revoked_at = COALESCE(revoked_at, created_at) WHERE expires_at IS NULL`,
			`ALTER TABLE m1_api_tokens MODIFY expires_at BIGINT NOT NULL`,
		},
	},
	{
		version: 3,
		name:    "m1_upload_intake_artifact_expected",
		sqlite: []string{
			`ALTER TABLE m1_upload_intakes ADD COLUMN artifact_expected INTEGER NOT NULL DEFAULT 0 CHECK (artifact_expected IN (0, 1))`,
			`ALTER TABLE m1_upload_intakes ADD COLUMN artifact_identity TEXT`,
			`UPDATE m1_upload_intakes SET artifact_expected = 1 WHERE status IN ('reserved', 'staged')`,
		},
		mysql: []string{
			`ALTER TABLE m1_upload_intakes ADD COLUMN artifact_expected ENUM('0', '1') CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '0'`,
			`ALTER TABLE m1_upload_intakes ADD COLUMN artifact_identity CHAR(48) CHARACTER SET ascii COLLATE ascii_bin NULL`,
			`UPDATE m1_upload_intakes SET artifact_expected = '1' WHERE status IN ('reserved', 'staged')`,
		},
	},
	{
		version: 4,
		name:    "m2_resources_and_shares",
		sqlite: []string{
			`CREATE TABLE m2_resources (
    id INTEGER NOT NULL PRIMARY KEY,
    owner_id INTEGER NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('active', 'deleted')),
    deleted_at INTEGER,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    CHECK ((status = 'active' AND deleted_at IS NULL) OR (status = 'deleted' AND deleted_at IS NOT NULL)),
    FOREIGN KEY (id) REFERENCES m1_upload_intakes(id) ON DELETE RESTRICT,
    FOREIGN KEY (owner_id) REFERENCES m1_users(id) ON DELETE RESTRICT
)`,
			`CREATE INDEX m2_resources_owner_status_id_idx ON m2_resources(owner_id, status, id)`,
			`CREATE INDEX m2_resources_status_id_idx ON m2_resources(status, id)`,
			`CREATE TABLE m2_resource_shares (
    id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    resource_id INTEGER NOT NULL,
    creator_user_id INTEGER NOT NULL,
    token_hmac BLOB NOT NULL UNIQUE CHECK (typeof(token_hmac) = 'blob' AND length(token_hmac) = 32),
    key_id TEXT NOT NULL COLLATE BINARY CHECK (length(CAST(key_id AS BLOB)) BETWEEN 1 AND 64 AND key_id NOT GLOB '*[^ -~]*'),
    expires_at INTEGER,
    revoked_at INTEGER,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    FOREIGN KEY (resource_id) REFERENCES m2_resources(id) ON DELETE CASCADE,
    FOREIGN KEY (creator_user_id) REFERENCES m1_users(id) ON DELETE RESTRICT
)`,
			`CREATE INDEX m2_resource_shares_resource_id_idx ON m2_resource_shares(resource_id, id)`,
			`CREATE INDEX m2_resource_shares_creator_id_idx ON m2_resource_shares(creator_user_id, id)`,
			`CREATE INDEX m2_resource_shares_expiry_revoked_idx ON m2_resource_shares(expires_at, revoked_at)`,
		},
		mysql: []string{
			`CREATE TABLE m2_resources (
    id BIGINT NOT NULL PRIMARY KEY,
    owner_id BIGINT NOT NULL,
    status ENUM('active', 'deleted') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    deleted_at BIGINT NULL,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL,
    KEY m2_resources_owner_status_id_idx (owner_id, status, id),
    KEY m2_resources_status_id_idx (status, id),
    CONSTRAINT m2_resources_state_ck CHECK ((status = 'active' AND deleted_at IS NULL) OR (status = 'deleted' AND deleted_at IS NOT NULL)),
    CONSTRAINT m2_resources_intake_fk FOREIGN KEY (id) REFERENCES m1_upload_intakes(id) ON DELETE RESTRICT,
    CONSTRAINT m2_resources_owner_fk FOREIGN KEY (owner_id) REFERENCES m1_users(id) ON DELETE RESTRICT
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m2_resource_shares (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    resource_id BIGINT NOT NULL,
    creator_user_id BIGINT NOT NULL,
    token_hmac BINARY(32) NOT NULL,
    key_id VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    expires_at BIGINT NULL,
    revoked_at BIGINT NULL,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL,
    UNIQUE KEY m2_resource_shares_token_hmac_uq (token_hmac),
    KEY m2_resource_shares_resource_id_idx (resource_id, id),
    KEY m2_resource_shares_creator_id_idx (creator_user_id, id),
    KEY m2_resource_shares_expiry_revoked_idx (expires_at, revoked_at),
    CONSTRAINT m2_resource_shares_key_id_ck CHECK (CHAR_LENGTH(key_id) BETWEEN 1 AND 64),
    CONSTRAINT m2_resource_shares_resource_fk FOREIGN KEY (resource_id) REFERENCES m2_resources(id) ON DELETE CASCADE,
    CONSTRAINT m2_resource_shares_creator_fk FOREIGN KEY (creator_user_id) REFERENCES m1_users(id) ON DELETE RESTRICT
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
		},
	},
	{
		version: 5,
		name:    "m2_resource_projection_binding_versions",
		sqlite: []string{
			`CREATE TABLE m2_resource_projection_versions (
    resource_id INTEGER NOT NULL PRIMARY KEY,
    binding_version INTEGER NOT NULL CHECK (binding_version = 1),
    FOREIGN KEY (resource_id) REFERENCES m2_resources(id) ON DELETE CASCADE
)`,
		},
		mysql: []string{
			`CREATE TABLE m2_resource_projection_versions (
    resource_id BIGINT NOT NULL PRIMARY KEY,
    binding_version BIGINT NOT NULL,
    CONSTRAINT m2_resource_projection_versions_binding_ck CHECK (binding_version = 1),
    CONSTRAINT m2_resource_projection_versions_resource_fk FOREIGN KEY (resource_id) REFERENCES m2_resources(id) ON DELETE CASCADE
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
		},
	},
	{
		version: 6,
		name:    "m1_http_listener_control",
		sqlite: []string{
			`CREATE TABLE m1_http_listener_control (
    id INTEGER NOT NULL PRIMARY KEY CHECK (typeof(id) = 'integer' AND id = 1),
    contract_version INTEGER NOT NULL CHECK (typeof(contract_version) = 'integer' AND contract_version = 1),
    operator_binding BLOB NOT NULL CHECK (typeof(operator_binding) = 'blob' AND length(operator_binding) = 32),
    desired_state TEXT NOT NULL COLLATE BINARY CHECK (typeof(desired_state) = 'text' AND desired_state IN ('enabled', 'disabled')),
    state_version INTEGER NOT NULL CHECK (typeof(state_version) = 'integer' AND state_version > 0),
    projection_binding BLOB NOT NULL CHECK (typeof(projection_binding) = 'blob' AND length(projection_binding) = 32),
    updated_at INTEGER NOT NULL CHECK (typeof(updated_at) = 'integer' AND updated_at > 0)
)`,
		},
		mysql: []string{
			`CREATE TABLE m1_http_listener_control (
    id ENUM('1') CHARACTER SET ascii COLLATE ascii_bin NOT NULL PRIMARY KEY DEFAULT '1',
    contract_version ENUM('1') CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '1',
    operator_binding VARBINARY(32) NOT NULL,
    desired_state ENUM('enabled', 'disabled') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    state_version BIGINT NOT NULL,
    projection_binding VARBINARY(32) NOT NULL,
    updated_at BIGINT NOT NULL,
    CONSTRAINT m1_http_listener_control_operator_binding_ck CHECK (OCTET_LENGTH(operator_binding) = 32),
    CONSTRAINT m1_http_listener_control_state_version_ck CHECK (state_version > 0),
    CONSTRAINT m1_http_listener_control_projection_binding_ck CHECK (OCTET_LENGTH(projection_binding) = 32),
    CONSTRAINT m1_http_listener_control_updated_at_ck CHECK (updated_at > 0)
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
		},
	},
}
