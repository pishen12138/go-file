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
	{
		version: 7,
		name:    "m3_group_policy_and_token_v2_authority",
		sqlite: []string{
			`CREATE TABLE m3_groups (
    id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    system_key TEXT COLLATE BINARY UNIQUE CHECK (system_key IS NULL OR (typeof(system_key) = 'text' AND system_key IN ('default_admin', 'default_user'))),
    name TEXT NOT NULL COLLATE BINARY UNIQUE CHECK (typeof(name) = 'text' AND length(name) <= 255),
    status TEXT NOT NULL COLLATE BINARY CHECK (typeof(status) = 'text' AND status IN ('active', 'disabled')),
    policy_version INTEGER NOT NULL CHECK (typeof(policy_version) = 'integer' AND policy_version > 0),
    can_login INTEGER NOT NULL CHECK (typeof(can_login) = 'integer' AND can_login IN (0, 1)),
    can_upload_web INTEGER NOT NULL CHECK (typeof(can_upload_web) = 'integer' AND can_upload_web IN (0, 1)),
    can_upload_api INTEGER NOT NULL CHECK (typeof(can_upload_api) = 'integer' AND can_upload_api IN (0, 1)),
    can_publish_public INTEGER NOT NULL CHECK (typeof(can_publish_public) = 'integer' AND can_publish_public IN (0, 1)),
    can_create_private_share INTEGER NOT NULL CHECK (typeof(can_create_private_share) = 'integer' AND can_create_private_share IN (0, 1)),
    can_share_folder INTEGER NOT NULL CHECK (typeof(can_share_folder) = 'integer' AND can_share_folder IN (0, 1)),
    can_create_api_token INTEGER NOT NULL CHECK (typeof(can_create_api_token) = 'integer' AND can_create_api_token IN (0, 1)),
    storage_quota_bytes INTEGER NOT NULL CHECK (typeof(storage_quota_bytes) = 'integer' AND storage_quota_bytes >= 0),
    max_file_size_bytes INTEGER NOT NULL CHECK (typeof(max_file_size_bytes) = 'integer' AND max_file_size_bytes >= 0),
    max_file_count INTEGER NOT NULL CHECK (typeof(max_file_count) = 'integer' AND max_file_count >= 0),
    monthly_egress_bytes INTEGER NOT NULL CHECK (typeof(monthly_egress_bytes) = 'integer' AND monthly_egress_bytes >= 0),
    download_bandwidth_bps INTEGER NOT NULL CHECK (typeof(download_bandwidth_bps) = 'integer' AND download_bandwidth_bps >= 0),
    max_share_lifetime_seconds INTEGER NOT NULL CHECK (typeof(max_share_lifetime_seconds) = 'integer' AND max_share_lifetime_seconds >= 0),
    max_share_downloads INTEGER NOT NULL CHECK (typeof(max_share_downloads) = 'integer' AND max_share_downloads >= 0),
    created_at INTEGER NOT NULL CHECK (typeof(created_at) = 'integer' AND created_at > 0),
    updated_at INTEGER NOT NULL CHECK (typeof(updated_at) = 'integer' AND updated_at >= created_at)
)`,
			`CREATE INDEX m3_groups_status_id_idx ON m3_groups(status, id)`,
			`CREATE TABLE m3_user_group_memberships (
    user_id INTEGER NOT NULL PRIMARY KEY,
    group_id INTEGER NOT NULL,
    created_at INTEGER NOT NULL CHECK (typeof(created_at) = 'integer' AND created_at > 0),
    updated_at INTEGER NOT NULL CHECK (typeof(updated_at) = 'integer' AND updated_at >= created_at),
    FOREIGN KEY (user_id) REFERENCES m1_users(id) ON DELETE CASCADE,
    FOREIGN KEY (group_id) REFERENCES m3_groups(id) ON DELETE RESTRICT
)`,
			`CREATE INDEX m3_user_group_memberships_group_user_idx ON m3_user_group_memberships(group_id, user_id)`,
			`CREATE TABLE m3_user_policy_overrides (
    user_id INTEGER NOT NULL PRIMARY KEY,
    policy_version INTEGER NOT NULL CHECK (typeof(policy_version) = 'integer' AND policy_version > 0),
    can_login INTEGER CHECK (can_login IS NULL OR (typeof(can_login) = 'integer' AND can_login IN (0, 1))),
    can_upload_web INTEGER CHECK (can_upload_web IS NULL OR (typeof(can_upload_web) = 'integer' AND can_upload_web IN (0, 1))),
    can_upload_api INTEGER CHECK (can_upload_api IS NULL OR (typeof(can_upload_api) = 'integer' AND can_upload_api IN (0, 1))),
    can_publish_public INTEGER CHECK (can_publish_public IS NULL OR (typeof(can_publish_public) = 'integer' AND can_publish_public IN (0, 1))),
    can_create_private_share INTEGER CHECK (can_create_private_share IS NULL OR (typeof(can_create_private_share) = 'integer' AND can_create_private_share IN (0, 1))),
    can_share_folder INTEGER CHECK (can_share_folder IS NULL OR (typeof(can_share_folder) = 'integer' AND can_share_folder IN (0, 1))),
    can_create_api_token INTEGER CHECK (can_create_api_token IS NULL OR (typeof(can_create_api_token) = 'integer' AND can_create_api_token IN (0, 1))),
    storage_quota_bytes INTEGER CHECK (storage_quota_bytes IS NULL OR (typeof(storage_quota_bytes) = 'integer' AND storage_quota_bytes >= 0)),
    max_file_size_bytes INTEGER CHECK (max_file_size_bytes IS NULL OR (typeof(max_file_size_bytes) = 'integer' AND max_file_size_bytes >= 0)),
    max_file_count INTEGER CHECK (max_file_count IS NULL OR (typeof(max_file_count) = 'integer' AND max_file_count >= 0)),
    monthly_egress_bytes INTEGER CHECK (monthly_egress_bytes IS NULL OR (typeof(monthly_egress_bytes) = 'integer' AND monthly_egress_bytes >= 0)),
    download_bandwidth_bps INTEGER CHECK (download_bandwidth_bps IS NULL OR (typeof(download_bandwidth_bps) = 'integer' AND download_bandwidth_bps >= 0)),
    max_share_lifetime_seconds INTEGER CHECK (max_share_lifetime_seconds IS NULL OR (typeof(max_share_lifetime_seconds) = 'integer' AND max_share_lifetime_seconds >= 0)),
    max_share_downloads INTEGER CHECK (max_share_downloads IS NULL OR (typeof(max_share_downloads) = 'integer' AND max_share_downloads >= 0)),
    created_at INTEGER NOT NULL CHECK (typeof(created_at) = 'integer' AND created_at > 0),
    updated_at INTEGER NOT NULL CHECK (typeof(updated_at) = 'integer' AND updated_at >= created_at),
    FOREIGN KEY (user_id) REFERENCES m1_users(id) ON DELETE CASCADE
)`,
			`CREATE TABLE m3_api_tokens (
    id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    lookup_id BLOB NOT NULL UNIQUE CHECK (typeof(lookup_id) = 'blob' AND length(lookup_id) = 16),
    secret_hmac BLOB NOT NULL CHECK (typeof(secret_hmac) = 'blob' AND length(secret_hmac) = 32),
    key_id TEXT NOT NULL COLLATE BINARY CHECK (typeof(key_id) = 'text' AND length(CAST(key_id AS BLOB)) BETWEEN 1 AND 64 AND key_id NOT GLOB '*[^ -~]*'),
    user_id INTEGER NOT NULL,
    auth_version INTEGER NOT NULL CHECK (typeof(auth_version) = 'integer' AND auth_version > 0),
    name TEXT NOT NULL COLLATE BINARY CHECK (typeof(name) = 'text' AND length(name) BETWEEN 1 AND 255),
    expires_at INTEGER NOT NULL CHECK (typeof(expires_at) = 'integer' AND expires_at > created_at),
    revoked_at INTEGER CHECK (revoked_at IS NULL OR (typeof(revoked_at) = 'integer' AND revoked_at >= created_at)),
    last_used_at INTEGER CHECK (last_used_at IS NULL OR (typeof(last_used_at) = 'integer' AND last_used_at >= created_at)),
    created_at INTEGER NOT NULL CHECK (typeof(created_at) = 'integer' AND created_at > 0),
    FOREIGN KEY (user_id) REFERENCES m1_users(id) ON DELETE CASCADE
)`,
			`CREATE INDEX m3_api_tokens_user_id_idx ON m3_api_tokens(user_id, id)`,
			`CREATE INDEX m3_api_tokens_expiry_revoked_idx ON m3_api_tokens(expires_at, revoked_at)`,
			`CREATE TABLE m3_api_token_scopes (
    token_id INTEGER NOT NULL CHECK (typeof(token_id) = 'integer' AND token_id > 0),
    scope TEXT NOT NULL COLLATE BINARY CHECK (typeof(scope) = 'text' AND scope IN ('upload:file', 'upload:image', 'publish:public')),
    PRIMARY KEY (token_id, scope),
    FOREIGN KEY (token_id) REFERENCES m3_api_tokens(id) ON DELETE CASCADE
)`,
			`CREATE TABLE m3_api_token_authority (
    id INTEGER NOT NULL PRIMARY KEY CHECK (typeof(id) = 'integer' AND id = 1),
    contract_version INTEGER NOT NULL CHECK (typeof(contract_version) = 'integer' AND contract_version = 1),
    legacy_v1_state TEXT NOT NULL COLLATE BINARY CHECK (typeof(legacy_v1_state) = 'text' AND legacy_v1_state = 'disabled'),
    v2_state TEXT NOT NULL COLLATE BINARY CHECK (typeof(v2_state) = 'text' AND v2_state = 'enabled'),
    cutover_event_id INTEGER NOT NULL UNIQUE CHECK (typeof(cutover_event_id) = 'integer' AND cutover_event_id > 0),
    legacy_inventory_digest TEXT NOT NULL COLLATE BINARY CHECK (typeof(legacy_inventory_digest) = 'text' AND length(CAST(legacy_inventory_digest AS BLOB)) = 64 AND legacy_inventory_digest NOT GLOB '*[^0-9a-f]*'),
    projection_binding BLOB NOT NULL CHECK (typeof(projection_binding) = 'blob' AND length(projection_binding) = 32),
    updated_at INTEGER NOT NULL CHECK (typeof(updated_at) = 'integer' AND updated_at > 0),
    FOREIGN KEY (cutover_event_id) REFERENCES m1_audit_events(event_id) ON DELETE RESTRICT
)`,
		},
		mysql: []string{
			`CREATE TABLE m3_groups (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    system_key ENUM('default_admin', 'default_user') CHARACTER SET ascii COLLATE ascii_bin NULL,
    name VARCHAR(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    status ENUM('active', 'disabled') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    policy_version BIGINT NOT NULL,
    can_login ENUM('0', '1') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    can_upload_web ENUM('0', '1') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    can_upload_api ENUM('0', '1') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    can_publish_public ENUM('0', '1') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    can_create_private_share ENUM('0', '1') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    can_share_folder ENUM('0', '1') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    can_create_api_token ENUM('0', '1') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    storage_quota_bytes BIGINT NOT NULL,
    max_file_size_bytes BIGINT NOT NULL,
    max_file_count BIGINT NOT NULL,
    monthly_egress_bytes BIGINT NOT NULL,
    download_bandwidth_bps BIGINT NOT NULL,
    max_share_lifetime_seconds BIGINT NOT NULL,
    max_share_downloads BIGINT NOT NULL,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL,
    UNIQUE KEY m3_groups_system_key_uq (system_key),
    UNIQUE KEY m3_groups_name_uq (name),
    KEY m3_groups_status_id_idx (status, id),
    CONSTRAINT m3_groups_policy_version_ck CHECK (policy_version > 0),
    CONSTRAINT m3_groups_storage_quota_bytes_ck CHECK (storage_quota_bytes >= 0),
    CONSTRAINT m3_groups_max_file_size_bytes_ck CHECK (max_file_size_bytes >= 0),
    CONSTRAINT m3_groups_max_file_count_ck CHECK (max_file_count >= 0),
    CONSTRAINT m3_groups_monthly_egress_bytes_ck CHECK (monthly_egress_bytes >= 0),
    CONSTRAINT m3_groups_download_bandwidth_bps_ck CHECK (download_bandwidth_bps >= 0),
    CONSTRAINT m3_groups_max_share_lifetime_seconds_ck CHECK (max_share_lifetime_seconds >= 0),
    CONSTRAINT m3_groups_max_share_downloads_ck CHECK (max_share_downloads >= 0),
    CONSTRAINT m3_groups_created_at_ck CHECK (created_at > 0),
    CONSTRAINT m3_groups_updated_at_ck CHECK (updated_at >= created_at)
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m3_user_group_memberships (
    user_id BIGINT NOT NULL PRIMARY KEY,
    group_id BIGINT NOT NULL,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL,
    KEY m3_user_group_memberships_group_user_idx (group_id, user_id),
    CONSTRAINT m3_user_group_memberships_created_at_ck CHECK (created_at > 0),
    CONSTRAINT m3_user_group_memberships_updated_at_ck CHECK (updated_at >= created_at),
    CONSTRAINT m3_user_group_memberships_user_fk FOREIGN KEY (user_id) REFERENCES m1_users(id) ON DELETE CASCADE,
    CONSTRAINT m3_user_group_memberships_group_fk FOREIGN KEY (group_id) REFERENCES m3_groups(id) ON DELETE RESTRICT
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m3_user_policy_overrides (
    user_id BIGINT NOT NULL PRIMARY KEY,
    policy_version BIGINT NOT NULL,
    can_login ENUM('0', '1') CHARACTER SET ascii COLLATE ascii_bin NULL,
    can_upload_web ENUM('0', '1') CHARACTER SET ascii COLLATE ascii_bin NULL,
    can_upload_api ENUM('0', '1') CHARACTER SET ascii COLLATE ascii_bin NULL,
    can_publish_public ENUM('0', '1') CHARACTER SET ascii COLLATE ascii_bin NULL,
    can_create_private_share ENUM('0', '1') CHARACTER SET ascii COLLATE ascii_bin NULL,
    can_share_folder ENUM('0', '1') CHARACTER SET ascii COLLATE ascii_bin NULL,
    can_create_api_token ENUM('0', '1') CHARACTER SET ascii COLLATE ascii_bin NULL,
    storage_quota_bytes BIGINT NULL,
    max_file_size_bytes BIGINT NULL,
    max_file_count BIGINT NULL,
    monthly_egress_bytes BIGINT NULL,
    download_bandwidth_bps BIGINT NULL,
    max_share_lifetime_seconds BIGINT NULL,
    max_share_downloads BIGINT NULL,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL,
    CONSTRAINT m3_user_policy_overrides_policy_version_ck CHECK (policy_version > 0),
    CONSTRAINT m3_user_policy_overrides_storage_quota_bytes_ck CHECK (storage_quota_bytes IS NULL OR storage_quota_bytes >= 0),
    CONSTRAINT m3_user_policy_overrides_max_file_size_bytes_ck CHECK (max_file_size_bytes IS NULL OR max_file_size_bytes >= 0),
    CONSTRAINT m3_user_policy_overrides_max_file_count_ck CHECK (max_file_count IS NULL OR max_file_count >= 0),
    CONSTRAINT m3_user_policy_overrides_monthly_egress_bytes_ck CHECK (monthly_egress_bytes IS NULL OR monthly_egress_bytes >= 0),
    CONSTRAINT m3_user_policy_overrides_download_bandwidth_bps_ck CHECK (download_bandwidth_bps IS NULL OR download_bandwidth_bps >= 0),
    CONSTRAINT m3_user_policy_overrides_max_share_lifetime_seconds_ck CHECK (max_share_lifetime_seconds IS NULL OR max_share_lifetime_seconds >= 0),
    CONSTRAINT m3_user_policy_overrides_max_share_downloads_ck CHECK (max_share_downloads IS NULL OR max_share_downloads >= 0),
    CONSTRAINT m3_user_policy_overrides_created_at_ck CHECK (created_at > 0),
    CONSTRAINT m3_user_policy_overrides_updated_at_ck CHECK (updated_at >= created_at),
    CONSTRAINT m3_user_policy_overrides_user_fk FOREIGN KEY (user_id) REFERENCES m1_users(id) ON DELETE CASCADE
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m3_api_tokens (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    lookup_id VARBINARY(16) NOT NULL,
    secret_hmac VARBINARY(32) NOT NULL,
    key_id VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    user_id BIGINT NOT NULL,
    auth_version BIGINT NOT NULL,
    name VARCHAR(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    expires_at BIGINT NOT NULL,
    revoked_at BIGINT NULL,
    last_used_at BIGINT NULL,
    created_at BIGINT NOT NULL,
    UNIQUE KEY m3_api_tokens_lookup_id_uq (lookup_id),
    KEY m3_api_tokens_user_id_idx (user_id, id),
    KEY m3_api_tokens_expiry_revoked_idx (expires_at, revoked_at),
    CONSTRAINT m3_api_tokens_lookup_id_ck CHECK (OCTET_LENGTH(lookup_id) = 16),
    CONSTRAINT m3_api_tokens_secret_hmac_ck CHECK (OCTET_LENGTH(secret_hmac) = 32),
    CONSTRAINT m3_api_tokens_key_id_ck CHECK (CHAR_LENGTH(key_id) BETWEEN 1 AND 64),
    CONSTRAINT m3_api_tokens_auth_version_ck CHECK (auth_version > 0),
    CONSTRAINT m3_api_tokens_name_ck CHECK (CHAR_LENGTH(name) BETWEEN 1 AND 255),
    CONSTRAINT m3_api_tokens_expires_at_ck CHECK (expires_at > created_at),
    CONSTRAINT m3_api_tokens_revoked_at_ck CHECK (revoked_at IS NULL OR revoked_at >= created_at),
    CONSTRAINT m3_api_tokens_last_used_at_ck CHECK (last_used_at IS NULL OR last_used_at >= created_at),
    CONSTRAINT m3_api_tokens_created_at_ck CHECK (created_at > 0),
    CONSTRAINT m3_api_tokens_user_fk FOREIGN KEY (user_id) REFERENCES m1_users(id) ON DELETE CASCADE
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m3_api_token_scopes (
    token_id BIGINT NOT NULL,
    scope ENUM('upload:file', 'upload:image', 'publish:public') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    PRIMARY KEY (token_id, scope),
    CONSTRAINT m3_api_token_scopes_token_fk FOREIGN KEY (token_id) REFERENCES m3_api_tokens(id) ON DELETE CASCADE
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m3_api_token_authority (
    id ENUM('1') CHARACTER SET ascii COLLATE ascii_bin NOT NULL PRIMARY KEY DEFAULT '1',
    contract_version ENUM('1') CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '1',
    legacy_v1_state ENUM('disabled') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    v2_state ENUM('enabled') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    cutover_event_id BIGINT NOT NULL,
    legacy_inventory_digest CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    projection_binding VARBINARY(32) NOT NULL,
    updated_at BIGINT NOT NULL,
    UNIQUE KEY m3_api_token_authority_cutover_event_uq (cutover_event_id),
    CONSTRAINT m3_api_token_authority_cutover_event_id_ck CHECK (cutover_event_id > 0),
    CONSTRAINT m3_api_token_authority_legacy_digest_ck CHECK (CHAR_LENGTH(legacy_inventory_digest) = 64 AND legacy_inventory_digest REGEXP '^[0-9a-f]{64}$'),
    CONSTRAINT m3_api_token_authority_projection_binding_ck CHECK (OCTET_LENGTH(projection_binding) = 32),
    CONSTRAINT m3_api_token_authority_updated_at_ck CHECK (updated_at > 0),
    CONSTRAINT m3_api_token_authority_cutover_event_fk FOREIGN KEY (cutover_event_id) REFERENCES m1_audit_events(event_id)
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
		},
	},
	{
		version: 8,
		name:    "m4_content_authority",
		sqlite: []string{
			`CREATE TABLE m4_folders (
    id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    owner_user_id INTEGER NOT NULL CONSTRAINT m4_folders_owner_user_id_ck CHECK (typeof(owner_user_id) = 'integer' AND owner_user_id > 0),
    parent_folder_id INTEGER CONSTRAINT m4_folders_parent_folder_id_ck CHECK (parent_folder_id IS NULL OR (typeof(parent_folder_id) = 'integer' AND parent_folder_id > 0)),
    root_owner_user_id INTEGER CONSTRAINT m4_folders_root_owner_user_id_ck CHECK (root_owner_user_id IS NULL OR (typeof(root_owner_user_id) = 'integer' AND root_owner_user_id > 0)),
    name TEXT COLLATE BINARY CONSTRAINT m4_folders_name_ck CHECK (name IS NULL OR (typeof(name) = 'text' AND length(name) BETWEEN 1 AND 255)),
    active_name TEXT COLLATE BINARY CONSTRAINT m4_folders_active_name_ck CHECK (active_name IS NULL OR (typeof(active_name) = 'text' AND length(active_name) BETWEEN 1 AND 255)),
    status TEXT NOT NULL COLLATE BINARY CONSTRAINT m4_folders_status_ck CHECK (typeof(status) = 'text' AND status IN ('active', 'recycled')),
    created_at INTEGER NOT NULL CONSTRAINT m4_folders_created_at_ck CHECK (typeof(created_at) = 'integer' AND created_at > 0),
    updated_at INTEGER NOT NULL CONSTRAINT m4_folders_updated_at_ck CHECK (typeof(updated_at) = 'integer' AND updated_at >= created_at),
    recycled_at INTEGER CONSTRAINT m4_folders_recycled_at_ck CHECK (recycled_at IS NULL OR (typeof(recycled_at) = 'integer' AND recycled_at > 0)),
    CONSTRAINT m4_folders_contract_ck CHECK (CASE WHEN
        (parent_folder_id IS NULL AND root_owner_user_id = owner_user_id AND name IS NULL AND active_name IS NULL AND status = 'active' AND recycled_at IS NULL)
        OR
        (parent_folder_id IS NOT NULL AND root_owner_user_id IS NULL AND name IS NOT NULL AND
            ((status = 'active' AND active_name = name AND recycled_at IS NULL)
             OR (status = 'recycled' AND active_name IS NULL AND recycled_at >= created_at)))
        THEN 1 ELSE 0 END = 1),
    CONSTRAINT m4_folders_owner_fk FOREIGN KEY (owner_user_id) REFERENCES m1_users(id) ON DELETE RESTRICT,
    CONSTRAINT m4_folders_parent_owner_fk FOREIGN KEY (parent_folder_id, owner_user_id) REFERENCES m4_folders(id, owner_user_id) ON DELETE RESTRICT
)`,
			`CREATE TABLE m4_blobs (
    id INTEGER NOT NULL PRIMARY KEY CONSTRAINT m4_blobs_id_ck CHECK (typeof(id) = 'integer' AND id > 0),
    owner_user_id INTEGER NOT NULL CONSTRAINT m4_blobs_owner_user_id_ck CHECK (typeof(owner_user_id) = 'integer' AND owner_user_id > 0),
    source_intake_id INTEGER NOT NULL CONSTRAINT m4_blobs_source_intake_id_ck CHECK (typeof(source_intake_id) = 'integer' AND source_intake_id > 0),
    storage_key TEXT NOT NULL COLLATE BINARY CONSTRAINT m4_blobs_storage_key_ck CHECK (typeof(storage_key) = 'text' AND length(CAST(storage_key AS BLOB)) = 64 AND storage_key NOT GLOB '*[^ -~]*'),
    artifact_id TEXT NOT NULL COLLATE BINARY CONSTRAINT m4_blobs_artifact_id_ck CHECK (typeof(artifact_id) = 'text' AND length(CAST(artifact_id AS BLOB)) = 64 AND artifact_id NOT GLOB '*[^ -~]*'),
    artifact_identity TEXT NOT NULL COLLATE BINARY CONSTRAINT m4_blobs_artifact_identity_ck CHECK (typeof(artifact_identity) = 'text' AND length(CAST(artifact_identity AS BLOB)) = 48 AND artifact_identity NOT GLOB '*[^ -~]*'),
    size_bytes INTEGER NOT NULL CONSTRAINT m4_blobs_size_bytes_ck CHECK (typeof(size_bytes) = 'integer' AND size_bytes >= 0),
    sha256 BLOB NOT NULL CONSTRAINT m4_blobs_sha256_ck CHECK (typeof(sha256) = 'blob' AND length(sha256) = 32),
    declared_mime TEXT NOT NULL COLLATE BINARY CONSTRAINT m4_blobs_declared_mime_ck CHECK (typeof(declared_mime) = 'text' AND length(declared_mime) BETWEEN 1 AND 255),
    detected_mime TEXT COLLATE BINARY CONSTRAINT m4_blobs_detected_mime_ck CHECK (detected_mime IS NULL OR (typeof(detected_mime) = 'text' AND length(detected_mime) BETWEEN 1 AND 255)),
    state TEXT NOT NULL COLLATE BINARY CONSTRAINT m4_blobs_state_ck CHECK (typeof(state) = 'text' AND state IN ('accounted', 'quarantined', 'purged')),
    created_at INTEGER NOT NULL CONSTRAINT m4_blobs_created_at_ck CHECK (typeof(created_at) = 'integer' AND created_at > 0),
    CONSTRAINT m4_blobs_identity_ck CHECK (id = source_intake_id),
    CONSTRAINT m4_blobs_source_intake_fk FOREIGN KEY (source_intake_id) REFERENCES m1_upload_intakes(id) ON DELETE RESTRICT,
    CONSTRAINT m4_blobs_owner_fk FOREIGN KEY (owner_user_id) REFERENCES m1_users(id) ON DELETE RESTRICT
)`,
			`CREATE TABLE m4_resources (
    id INTEGER NOT NULL PRIMARY KEY CONSTRAINT m4_resources_id_ck CHECK (typeof(id) = 'integer' AND id > 0),
    legacy_m2_resource_id INTEGER NOT NULL CONSTRAINT m4_resources_legacy_m2_resource_id_ck CHECK (typeof(legacy_m2_resource_id) = 'integer' AND legacy_m2_resource_id > 0),
    owner_user_id INTEGER NOT NULL CONSTRAINT m4_resources_owner_user_id_ck CHECK (typeof(owner_user_id) = 'integer' AND owner_user_id > 0),
    folder_id INTEGER NOT NULL CONSTRAINT m4_resources_folder_id_ck CHECK (typeof(folder_id) = 'integer' AND folder_id > 0),
    blob_id INTEGER NOT NULL CONSTRAINT m4_resources_blob_id_ck CHECK (typeof(blob_id) = 'integer' AND blob_id > 0),
    name TEXT NOT NULL COLLATE BINARY CONSTRAINT m4_resources_name_ck CHECK (typeof(name) = 'text' AND length(name) BETWEEN 1 AND 1024),
    title TEXT NOT NULL COLLATE BINARY DEFAULT '' CONSTRAINT m4_resources_title_ck CHECK (typeof(title) = 'text' AND length(title) <= 255),
    description TEXT NOT NULL COLLATE BINARY DEFAULT '' CONSTRAINT m4_resources_description_ck CHECK (typeof(description) = 'text' AND length(description) <= 4096),
    kind TEXT NOT NULL COLLATE BINARY CONSTRAINT m4_resources_kind_ck CHECK (typeof(kind) = 'text' AND kind IN ('file', 'text')),
    state TEXT NOT NULL COLLATE BINARY CONSTRAINT m4_resources_state_domain_ck CHECK (typeof(state) = 'text' AND state IN ('active', 'recycled')),
    created_at INTEGER NOT NULL CONSTRAINT m4_resources_created_at_ck CHECK (typeof(created_at) = 'integer' AND created_at > 0),
    updated_at INTEGER NOT NULL CONSTRAINT m4_resources_updated_at_ck CHECK (typeof(updated_at) = 'integer' AND updated_at >= created_at),
    recycled_at INTEGER CONSTRAINT m4_resources_recycled_at_ck CHECK (recycled_at IS NULL OR (typeof(recycled_at) = 'integer' AND recycled_at > 0)),
    CONSTRAINT m4_resources_identity_ck CHECK (id = legacy_m2_resource_id),
    CONSTRAINT m4_resources_state_ck CHECK (CASE WHEN (state = 'active' AND recycled_at IS NULL) OR (state = 'recycled' AND recycled_at >= created_at) THEN 1 ELSE 0 END = 1),
    CONSTRAINT m4_resources_folder_owner_fk FOREIGN KEY (folder_id, owner_user_id) REFERENCES m4_folders(id, owner_user_id) ON DELETE RESTRICT,
    CONSTRAINT m4_resources_blob_owner_fk FOREIGN KEY (blob_id, owner_user_id) REFERENCES m4_blobs(id, owner_user_id) ON DELETE RESTRICT,
    CONSTRAINT m4_resources_legacy_m2_fk FOREIGN KEY (legacy_m2_resource_id) REFERENCES m2_resources(id) ON DELETE RESTRICT
)`,
			`CREATE TABLE m4_tags (
    id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    owner_user_id INTEGER NOT NULL CONSTRAINT m4_tags_owner_user_id_ck CHECK (typeof(owner_user_id) = 'integer' AND owner_user_id > 0),
    name TEXT NOT NULL COLLATE BINARY CONSTRAINT m4_tags_name_ck CHECK (typeof(name) = 'text' AND length(name) BETWEEN 1 AND 255),
    created_at INTEGER NOT NULL CONSTRAINT m4_tags_created_at_ck CHECK (typeof(created_at) = 'integer' AND created_at > 0),
    updated_at INTEGER NOT NULL CONSTRAINT m4_tags_updated_at_ck CHECK (typeof(updated_at) = 'integer' AND updated_at >= created_at),
    CONSTRAINT m4_tags_owner_fk FOREIGN KEY (owner_user_id) REFERENCES m1_users(id) ON DELETE RESTRICT
)`,
			`CREATE TABLE m4_resource_tags (
    resource_id INTEGER NOT NULL CONSTRAINT m4_resource_tags_resource_id_ck CHECK (typeof(resource_id) = 'integer' AND resource_id > 0),
    tag_id INTEGER NOT NULL CONSTRAINT m4_resource_tags_tag_id_ck CHECK (typeof(tag_id) = 'integer' AND tag_id > 0),
    owner_user_id INTEGER NOT NULL CONSTRAINT m4_resource_tags_owner_user_id_ck CHECK (typeof(owner_user_id) = 'integer' AND owner_user_id > 0),
    created_at INTEGER NOT NULL CONSTRAINT m4_resource_tags_created_at_ck CHECK (typeof(created_at) = 'integer' AND created_at > 0),
    CONSTRAINT m4_resource_tags_pk PRIMARY KEY (resource_id, tag_id),
    CONSTRAINT m4_resource_tags_resource_owner_fk FOREIGN KEY (resource_id, owner_user_id) REFERENCES m4_resources(id, owner_user_id) ON DELETE CASCADE,
    CONSTRAINT m4_resource_tags_tag_owner_fk FOREIGN KEY (tag_id, owner_user_id) REFERENCES m4_tags(id, owner_user_id) ON DELETE CASCADE
)`,
			`CREATE TABLE m4_content_authority (
    id INTEGER NOT NULL PRIMARY KEY CONSTRAINT m4_content_authority_id_ck CHECK (typeof(id) = 'integer' AND id = 1),
    contract_version INTEGER NOT NULL CONSTRAINT m4_content_authority_contract_version_ck CHECK (typeof(contract_version) = 'integer' AND contract_version = 1),
    legacy_m2_state TEXT NOT NULL COLLATE BINARY CONSTRAINT m4_content_authority_legacy_m2_state_ck CHECK (typeof(legacy_m2_state) = 'text' AND legacy_m2_state = 'projection_only'),
    v2_state TEXT NOT NULL COLLATE BINARY CONSTRAINT m4_content_authority_v2_state_ck CHECK (typeof(v2_state) = 'text' AND v2_state = 'enabled'),
    cutover_event_id INTEGER NOT NULL CONSTRAINT m4_content_authority_cutover_event_id_ck CHECK (typeof(cutover_event_id) = 'integer' AND cutover_event_id > 0),
    legacy_inventory_digest TEXT NOT NULL COLLATE BINARY CONSTRAINT m4_content_authority_legacy_digest_ck CHECK (typeof(legacy_inventory_digest) = 'text' AND length(CAST(legacy_inventory_digest AS BLOB)) = 64 AND legacy_inventory_digest NOT GLOB '*[^0-9a-f]*'),
    projection_binding BLOB NOT NULL CONSTRAINT m4_content_authority_projection_binding_ck CHECK (typeof(projection_binding) = 'blob' AND length(projection_binding) = 32),
    updated_at INTEGER NOT NULL CONSTRAINT m4_content_authority_updated_at_ck CHECK (typeof(updated_at) = 'integer' AND updated_at > 0),
    CONSTRAINT m4_content_authority_cutover_event_fk FOREIGN KEY (cutover_event_id) REFERENCES m1_audit_events(event_id) ON DELETE RESTRICT
)`,
			`CREATE UNIQUE INDEX m4_folders_root_owner_uq ON m4_folders(root_owner_user_id)`,
			`CREATE UNIQUE INDEX m4_folders_id_owner_uq ON m4_folders(id, owner_user_id)`,
			`CREATE UNIQUE INDEX m4_folders_owner_parent_active_name_uq ON m4_folders(owner_user_id, parent_folder_id, active_name)`,
			`CREATE INDEX m4_folders_parent_owner_idx ON m4_folders(parent_folder_id, owner_user_id)`,
			`CREATE UNIQUE INDEX m4_blobs_source_intake_uq ON m4_blobs(source_intake_id)`,
			`CREATE UNIQUE INDEX m4_blobs_storage_key_uq ON m4_blobs(storage_key)`,
			`CREATE UNIQUE INDEX m4_blobs_artifact_id_uq ON m4_blobs(artifact_id)`,
			`CREATE UNIQUE INDEX m4_blobs_artifact_identity_uq ON m4_blobs(artifact_identity)`,
			`CREATE UNIQUE INDEX m4_blobs_id_owner_uq ON m4_blobs(id, owner_user_id)`,
			`CREATE INDEX m4_blobs_owner_user_id_idx ON m4_blobs(owner_user_id)`,
			`CREATE UNIQUE INDEX m4_resources_legacy_m2_uq ON m4_resources(legacy_m2_resource_id)`,
			`CREATE UNIQUE INDEX m4_resources_blob_uq ON m4_resources(blob_id)`,
			`CREATE UNIQUE INDEX m4_resources_id_owner_uq ON m4_resources(id, owner_user_id)`,
			`CREATE INDEX m4_resources_folder_owner_idx ON m4_resources(folder_id, owner_user_id)`,
			`CREATE INDEX m4_resources_blob_owner_idx ON m4_resources(blob_id, owner_user_id)`,
			`CREATE UNIQUE INDEX m4_tags_id_owner_uq ON m4_tags(id, owner_user_id)`,
			`CREATE UNIQUE INDEX m4_tags_owner_name_uq ON m4_tags(owner_user_id, name)`,
			`CREATE INDEX m4_resource_tags_resource_owner_idx ON m4_resource_tags(resource_id, owner_user_id)`,
			`CREATE INDEX m4_resource_tags_tag_owner_idx ON m4_resource_tags(tag_id, owner_user_id)`,
			`CREATE UNIQUE INDEX m4_content_authority_cutover_event_uq ON m4_content_authority(cutover_event_id)`,
		},
		mysql: []string{
			`CREATE TABLE m4_folders (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    owner_user_id BIGINT NOT NULL,
    parent_folder_id BIGINT NULL,
    root_owner_user_id BIGINT NULL,
    name VARCHAR(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NULL,
    active_name VARCHAR(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NULL,
    status ENUM('active', 'recycled') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL,
    recycled_at BIGINT NULL,
    UNIQUE KEY m4_folders_root_owner_uq (root_owner_user_id),
    UNIQUE KEY m4_folders_id_owner_uq (id, owner_user_id),
    UNIQUE KEY m4_folders_owner_parent_active_name_uq (owner_user_id, parent_folder_id, active_name),
    KEY m4_folders_parent_owner_idx (parent_folder_id, owner_user_id),
    CONSTRAINT m4_folders_owner_user_id_ck CHECK (owner_user_id > 0),
    CONSTRAINT m4_folders_parent_folder_id_ck CHECK (parent_folder_id IS NULL OR parent_folder_id > 0),
    CONSTRAINT m4_folders_root_owner_user_id_ck CHECK (root_owner_user_id IS NULL OR root_owner_user_id > 0),
    CONSTRAINT m4_folders_name_ck CHECK (name IS NULL OR CHAR_LENGTH(name) BETWEEN 1 AND 255),
    CONSTRAINT m4_folders_active_name_ck CHECK (active_name IS NULL OR CHAR_LENGTH(active_name) BETWEEN 1 AND 255),
    CONSTRAINT m4_folders_created_at_ck CHECK (created_at > 0),
    CONSTRAINT m4_folders_updated_at_ck CHECK (updated_at >= created_at),
    CONSTRAINT m4_folders_recycled_at_ck CHECK (recycled_at IS NULL OR recycled_at > 0),
    CONSTRAINT m4_folders_contract_ck CHECK (CASE WHEN
        (parent_folder_id IS NULL AND root_owner_user_id = owner_user_id AND name IS NULL AND active_name IS NULL AND status = 'active' AND recycled_at IS NULL)
        OR
        (parent_folder_id IS NOT NULL AND root_owner_user_id IS NULL AND name IS NOT NULL AND
            ((status = 'active' AND active_name = name AND recycled_at IS NULL)
             OR (status = 'recycled' AND active_name IS NULL AND recycled_at >= created_at)))
        THEN 1 ELSE 0 END = 1),
    CONSTRAINT m4_folders_owner_fk FOREIGN KEY (owner_user_id) REFERENCES m1_users(id) ON DELETE RESTRICT,
    CONSTRAINT m4_folders_parent_owner_fk FOREIGN KEY (parent_folder_id, owner_user_id) REFERENCES m4_folders(id, owner_user_id) ON DELETE RESTRICT
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m4_blobs (
    id BIGINT NOT NULL PRIMARY KEY,
    owner_user_id BIGINT NOT NULL,
    source_intake_id BIGINT NOT NULL,
    storage_key CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    artifact_id CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    artifact_identity CHAR(48) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    size_bytes BIGINT NOT NULL,
    sha256 BINARY(32) NOT NULL,
    declared_mime VARCHAR(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    detected_mime VARCHAR(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NULL,
    state ENUM('accounted', 'quarantined', 'purged') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    created_at BIGINT NOT NULL,
    UNIQUE KEY m4_blobs_source_intake_uq (source_intake_id),
    UNIQUE KEY m4_blobs_storage_key_uq (storage_key),
    UNIQUE KEY m4_blobs_artifact_id_uq (artifact_id),
    UNIQUE KEY m4_blobs_artifact_identity_uq (artifact_identity),
    UNIQUE KEY m4_blobs_id_owner_uq (id, owner_user_id),
    KEY m4_blobs_owner_user_id_idx (owner_user_id),
    CONSTRAINT m4_blobs_id_ck CHECK (id > 0),
    CONSTRAINT m4_blobs_owner_user_id_ck CHECK (owner_user_id > 0),
    CONSTRAINT m4_blobs_source_intake_id_ck CHECK (source_intake_id > 0),
    CONSTRAINT m4_blobs_storage_key_ck CHECK (CHAR_LENGTH(storage_key) = 64),
    CONSTRAINT m4_blobs_artifact_id_ck CHECK (CHAR_LENGTH(artifact_id) = 64),
    CONSTRAINT m4_blobs_artifact_identity_ck CHECK (CHAR_LENGTH(artifact_identity) = 48),
    CONSTRAINT m4_blobs_size_bytes_ck CHECK (size_bytes >= 0),
    CONSTRAINT m4_blobs_sha256_ck CHECK (OCTET_LENGTH(sha256) = 32),
    CONSTRAINT m4_blobs_declared_mime_ck CHECK (CHAR_LENGTH(declared_mime) BETWEEN 1 AND 255),
    CONSTRAINT m4_blobs_detected_mime_ck CHECK (detected_mime IS NULL OR CHAR_LENGTH(detected_mime) BETWEEN 1 AND 255),
    CONSTRAINT m4_blobs_created_at_ck CHECK (created_at > 0),
    CONSTRAINT m4_blobs_identity_ck CHECK (id = source_intake_id),
    CONSTRAINT m4_blobs_source_intake_fk FOREIGN KEY (source_intake_id) REFERENCES m1_upload_intakes(id) ON DELETE RESTRICT,
    CONSTRAINT m4_blobs_owner_fk FOREIGN KEY (owner_user_id) REFERENCES m1_users(id) ON DELETE RESTRICT
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m4_resources (
    id BIGINT NOT NULL PRIMARY KEY,
    legacy_m2_resource_id BIGINT NOT NULL,
    owner_user_id BIGINT NOT NULL,
    folder_id BIGINT NOT NULL,
    blob_id BIGINT NOT NULL,
    name VARCHAR(1024) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    title VARCHAR(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL DEFAULT '',
    description TEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL DEFAULT (''),
    kind ENUM('file', 'text') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    state ENUM('active', 'recycled') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL,
    recycled_at BIGINT NULL,
    UNIQUE KEY m4_resources_legacy_m2_uq (legacy_m2_resource_id),
    UNIQUE KEY m4_resources_blob_uq (blob_id),
    UNIQUE KEY m4_resources_id_owner_uq (id, owner_user_id),
    KEY m4_resources_folder_owner_idx (folder_id, owner_user_id),
    KEY m4_resources_blob_owner_idx (blob_id, owner_user_id),
    CONSTRAINT m4_resources_id_ck CHECK (id > 0),
    CONSTRAINT m4_resources_legacy_m2_resource_id_ck CHECK (legacy_m2_resource_id > 0),
    CONSTRAINT m4_resources_owner_user_id_ck CHECK (owner_user_id > 0),
    CONSTRAINT m4_resources_folder_id_ck CHECK (folder_id > 0),
    CONSTRAINT m4_resources_blob_id_ck CHECK (blob_id > 0),
    CONSTRAINT m4_resources_name_ck CHECK (CHAR_LENGTH(name) BETWEEN 1 AND 1024),
    CONSTRAINT m4_resources_title_ck CHECK (CHAR_LENGTH(title) <= 255),
    CONSTRAINT m4_resources_description_ck CHECK (CHAR_LENGTH(description) <= 4096),
    CONSTRAINT m4_resources_created_at_ck CHECK (created_at > 0),
    CONSTRAINT m4_resources_updated_at_ck CHECK (updated_at >= created_at),
    CONSTRAINT m4_resources_recycled_at_ck CHECK (recycled_at IS NULL OR recycled_at > 0),
    CONSTRAINT m4_resources_identity_ck CHECK (id = legacy_m2_resource_id),
    CONSTRAINT m4_resources_state_ck CHECK (CASE WHEN (state = 'active' AND recycled_at IS NULL) OR (state = 'recycled' AND recycled_at >= created_at) THEN 1 ELSE 0 END = 1),
    CONSTRAINT m4_resources_folder_owner_fk FOREIGN KEY (folder_id, owner_user_id) REFERENCES m4_folders(id, owner_user_id) ON DELETE RESTRICT,
    CONSTRAINT m4_resources_blob_owner_fk FOREIGN KEY (blob_id, owner_user_id) REFERENCES m4_blobs(id, owner_user_id) ON DELETE RESTRICT,
    CONSTRAINT m4_resources_legacy_m2_fk FOREIGN KEY (legacy_m2_resource_id) REFERENCES m2_resources(id) ON DELETE RESTRICT
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m4_tags (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    owner_user_id BIGINT NOT NULL,
    name VARCHAR(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL,
    UNIQUE KEY m4_tags_id_owner_uq (id, owner_user_id),
    UNIQUE KEY m4_tags_owner_name_uq (owner_user_id, name),
    CONSTRAINT m4_tags_owner_user_id_ck CHECK (owner_user_id > 0),
    CONSTRAINT m4_tags_name_ck CHECK (CHAR_LENGTH(name) BETWEEN 1 AND 255),
    CONSTRAINT m4_tags_created_at_ck CHECK (created_at > 0),
    CONSTRAINT m4_tags_updated_at_ck CHECK (updated_at >= created_at),
    CONSTRAINT m4_tags_owner_fk FOREIGN KEY (owner_user_id) REFERENCES m1_users(id) ON DELETE RESTRICT
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m4_resource_tags (
    resource_id BIGINT NOT NULL,
    tag_id BIGINT NOT NULL,
    owner_user_id BIGINT NOT NULL,
    created_at BIGINT NOT NULL,
    PRIMARY KEY (resource_id, tag_id),
    KEY m4_resource_tags_resource_owner_idx (resource_id, owner_user_id),
    KEY m4_resource_tags_tag_owner_idx (tag_id, owner_user_id),
    CONSTRAINT m4_resource_tags_resource_id_ck CHECK (resource_id > 0),
    CONSTRAINT m4_resource_tags_tag_id_ck CHECK (tag_id > 0),
    CONSTRAINT m4_resource_tags_owner_user_id_ck CHECK (owner_user_id > 0),
    CONSTRAINT m4_resource_tags_created_at_ck CHECK (created_at > 0),
    CONSTRAINT m4_resource_tags_resource_owner_fk FOREIGN KEY (resource_id, owner_user_id) REFERENCES m4_resources(id, owner_user_id) ON DELETE CASCADE,
    CONSTRAINT m4_resource_tags_tag_owner_fk FOREIGN KEY (tag_id, owner_user_id) REFERENCES m4_tags(id, owner_user_id) ON DELETE CASCADE
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m4_content_authority (
    id ENUM('1') CHARACTER SET ascii COLLATE ascii_bin NOT NULL PRIMARY KEY DEFAULT '1',
    contract_version ENUM('1') CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '1',
    legacy_m2_state ENUM('projection_only') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    v2_state ENUM('enabled') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    cutover_event_id BIGINT NOT NULL,
    legacy_inventory_digest CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    projection_binding VARBINARY(32) NOT NULL,
    updated_at BIGINT NOT NULL,
    UNIQUE KEY m4_content_authority_cutover_event_uq (cutover_event_id),
    CONSTRAINT m4_content_authority_cutover_event_id_ck CHECK (cutover_event_id > 0),
    CONSTRAINT m4_content_authority_legacy_digest_ck CHECK (CHAR_LENGTH(legacy_inventory_digest) = 64 AND legacy_inventory_digest REGEXP '^[0-9a-f]{64}$'),
    CONSTRAINT m4_content_authority_projection_binding_ck CHECK (OCTET_LENGTH(projection_binding) = 32),
    CONSTRAINT m4_content_authority_updated_at_ck CHECK (updated_at > 0),
    CONSTRAINT m4_content_authority_cutover_event_fk FOREIGN KEY (cutover_event_id) REFERENCES m1_audit_events(event_id) ON DELETE RESTRICT
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
		},
	},
	{
		version: 9,
		name:    "m5_publication_authority",
		sqlite: []string{
			`CREATE TABLE m5_publications (
    id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT CONSTRAINT m5_publications_id_ck CHECK (typeof(id) = 'integer' AND id > 0),
    resource_id INTEGER NOT NULL CONSTRAINT m5_publications_resource_id_ck CHECK (typeof(resource_id) = 'integer' AND resource_id > 0),
    owner_user_id INTEGER NOT NULL CONSTRAINT m5_publications_owner_user_id_ck CHECK (typeof(owner_user_id) = 'integer' AND owner_user_id > 0),
    publisher_user_id INTEGER NOT NULL CONSTRAINT m5_publications_publisher_user_id_ck CHECK (typeof(publisher_user_id) = 'integer' AND publisher_user_id > 0),
    public_id TEXT NOT NULL COLLATE BINARY UNIQUE CONSTRAINT m5_publications_public_id_ck CHECK (typeof(public_id) = 'text' AND length(CAST(public_id AS BLOB)) = 43 AND public_id NOT GLOB '*[^A-Za-z0-9_-]*'),
    state TEXT NOT NULL COLLATE BINARY CONSTRAINT m5_publications_state_domain_ck CHECK (typeof(state) = 'text' AND state IN ('active', 'unpublished', 'hidden', 'revoked')),
    published_at INTEGER NOT NULL CONSTRAINT m5_publications_published_at_ck CHECK (typeof(published_at) = 'integer' AND published_at > 0),
    unpublished_at INTEGER CONSTRAINT m5_publications_unpublished_at_ck CHECK (unpublished_at IS NULL OR (typeof(unpublished_at) = 'integer' AND unpublished_at > 0)),
    hidden_at INTEGER CONSTRAINT m5_publications_hidden_at_ck CHECK (hidden_at IS NULL OR (typeof(hidden_at) = 'integer' AND hidden_at > 0)),
    revoked_at INTEGER CONSTRAINT m5_publications_revoked_at_ck CHECK (revoked_at IS NULL OR (typeof(revoked_at) = 'integer' AND revoked_at > 0)),
    updated_at INTEGER NOT NULL CONSTRAINT m5_publications_updated_at_ck CHECK (typeof(updated_at) = 'integer' AND updated_at >= published_at),
    CONSTRAINT m5_publications_state_ck CHECK (CASE WHEN
        (state = 'active' AND unpublished_at IS NULL AND hidden_at IS NULL AND revoked_at IS NULL)
        OR (state = 'unpublished' AND unpublished_at >= published_at AND hidden_at IS NULL AND revoked_at IS NULL)
        OR (state = 'hidden' AND unpublished_at IS NULL AND hidden_at >= published_at AND revoked_at IS NULL)
        OR (state = 'revoked' AND unpublished_at IS NULL AND hidden_at IS NULL AND revoked_at >= published_at)
        THEN 1 ELSE 0 END = 1),
    CONSTRAINT m5_publications_resource_owner_fk FOREIGN KEY (resource_id, owner_user_id) REFERENCES m4_resources(id, owner_user_id) ON DELETE RESTRICT,
    CONSTRAINT m5_publications_owner_fk FOREIGN KEY (owner_user_id) REFERENCES m1_users(id) ON DELETE RESTRICT,
    CONSTRAINT m5_publications_publisher_fk FOREIGN KEY (publisher_user_id) REFERENCES m1_users(id) ON DELETE RESTRICT
)`,
			`CREATE TABLE m5_publication_public_ids (
    public_id TEXT NOT NULL COLLATE BINARY PRIMARY KEY CONSTRAINT m5_publication_public_ids_public_id_ck CHECK (typeof(public_id) = 'text' AND length(CAST(public_id AS BLOB)) = 43 AND public_id NOT GLOB '*[^A-Za-z0-9_-]*'),
    publication_id INTEGER NOT NULL CONSTRAINT m5_publication_public_ids_publication_id_ck CHECK (typeof(publication_id) = 'integer' AND publication_id > 0),
    issued_at INTEGER NOT NULL CONSTRAINT m5_publication_public_ids_issued_at_ck CHECK (typeof(issued_at) = 'integer' AND issued_at > 0),
    superseded_at INTEGER CONSTRAINT m5_publication_public_ids_superseded_at_ck CHECK (superseded_at IS NULL OR (typeof(superseded_at) = 'integer' AND superseded_at >= issued_at)),
    CONSTRAINT m5_publication_public_ids_publication_fk FOREIGN KEY (publication_id) REFERENCES m5_publications(id) ON DELETE RESTRICT
)`,
			`CREATE TABLE m5_publication_heads (
    resource_id INTEGER NOT NULL PRIMARY KEY CONSTRAINT m5_publication_heads_resource_id_ck CHECK (typeof(resource_id) = 'integer' AND resource_id > 0),
    publication_id INTEGER NOT NULL UNIQUE CONSTRAINT m5_publication_heads_publication_id_ck CHECK (typeof(publication_id) = 'integer' AND publication_id > 0),
    updated_at INTEGER NOT NULL CONSTRAINT m5_publication_heads_updated_at_ck CHECK (typeof(updated_at) = 'integer' AND updated_at > 0),
    CONSTRAINT m5_publication_heads_publication_resource_fk FOREIGN KEY (publication_id, resource_id) REFERENCES m5_publications(id, resource_id) ON DELETE RESTRICT,
    CONSTRAINT m5_publication_heads_resource_fk FOREIGN KEY (resource_id) REFERENCES m4_resources(id) ON DELETE RESTRICT
)`,
			`CREATE TABLE m5_publication_blocks (
    resource_id INTEGER NOT NULL PRIMARY KEY CONSTRAINT m5_publication_blocks_resource_id_ck CHECK (typeof(resource_id) = 'integer' AND resource_id > 0),
    blocked_by_user_id INTEGER NOT NULL CONSTRAINT m5_publication_blocks_blocked_by_user_id_ck CHECK (typeof(blocked_by_user_id) = 'integer' AND blocked_by_user_id > 0),
    reason TEXT NOT NULL COLLATE BINARY CONSTRAINT m5_publication_blocks_reason_ck CHECK (typeof(reason) = 'text' AND length(reason) BETWEEN 1 AND 1024),
    blocked_at INTEGER NOT NULL CONSTRAINT m5_publication_blocks_blocked_at_ck CHECK (typeof(blocked_at) = 'integer' AND blocked_at > 0),
    cleared_by_user_id INTEGER CONSTRAINT m5_publication_blocks_cleared_by_user_id_ck CHECK (cleared_by_user_id IS NULL OR (typeof(cleared_by_user_id) = 'integer' AND cleared_by_user_id > 0)),
    cleared_at INTEGER CONSTRAINT m5_publication_blocks_cleared_at_ck CHECK (cleared_at IS NULL OR (typeof(cleared_at) = 'integer' AND cleared_at > 0)),
    updated_at INTEGER NOT NULL CONSTRAINT m5_publication_blocks_updated_at_ck CHECK (typeof(updated_at) = 'integer' AND updated_at >= COALESCE(cleared_at, blocked_at)),
    CONSTRAINT m5_publication_blocks_updated_sequence_ck CHECK (updated_at >= blocked_at),
    CONSTRAINT m5_publication_blocks_clear_contract_ck CHECK ((cleared_by_user_id IS NULL AND cleared_at IS NULL) OR (cleared_by_user_id IS NOT NULL AND cleared_at IS NOT NULL)),
    CONSTRAINT m5_publication_blocks_cleared_sequence_ck CHECK (cleared_at IS NULL OR cleared_at >= blocked_at),
    CONSTRAINT m5_publication_blocks_resource_fk FOREIGN KEY (resource_id) REFERENCES m4_resources(id) ON DELETE RESTRICT,
    CONSTRAINT m5_publication_blocks_blocked_by_user_fk FOREIGN KEY (blocked_by_user_id) REFERENCES m1_users(id) ON DELETE RESTRICT,
    CONSTRAINT m5_publication_blocks_cleared_by_user_fk FOREIGN KEY (cleared_by_user_id) REFERENCES m1_users(id) ON DELETE RESTRICT
)`,
			`CREATE TABLE m5_publication_counters (
    publication_id INTEGER NOT NULL PRIMARY KEY CONSTRAINT m5_publication_counters_publication_id_ck CHECK (typeof(publication_id) = 'integer' AND publication_id > 0),
    view_count INTEGER NOT NULL CONSTRAINT m5_publication_counters_view_count_ck CHECK (typeof(view_count) = 'integer' AND view_count >= 0),
    download_count INTEGER NOT NULL CONSTRAINT m5_publication_counters_download_count_ck CHECK (typeof(download_count) = 'integer' AND download_count >= 0),
    updated_at INTEGER NOT NULL CONSTRAINT m5_publication_counters_updated_at_ck CHECK (typeof(updated_at) = 'integer' AND updated_at > 0),
    CONSTRAINT m5_publication_counters_publication_fk FOREIGN KEY (publication_id) REFERENCES m5_publications(id) ON DELETE RESTRICT
)`,
			`CREATE TABLE m5_publication_access_events (
    event_id TEXT NOT NULL COLLATE BINARY PRIMARY KEY CONSTRAINT m5_publication_access_events_event_id_ck CHECK (typeof(event_id) = 'text' AND length(CAST(event_id AS BLOB)) = 43 AND event_id NOT GLOB '*[^A-Za-z0-9_-]*'),
    publication_id INTEGER NOT NULL CONSTRAINT m5_publication_access_events_publication_id_ck CHECK (typeof(publication_id) = 'integer' AND publication_id > 0),
    kind TEXT NOT NULL COLLATE BINARY CONSTRAINT m5_publication_access_events_kind_ck CHECK (typeof(kind) = 'text' AND kind IN ('view', 'download')),
    occurred_at INTEGER NOT NULL CONSTRAINT m5_publication_access_events_occurred_at_ck CHECK (typeof(occurred_at) = 'integer' AND occurred_at > 0),
    CONSTRAINT m5_publication_access_events_publication_fk FOREIGN KEY (publication_id) REFERENCES m5_publications(id) ON DELETE RESTRICT
)`,
			`CREATE UNIQUE INDEX m5_publications_id_resource_uq ON m5_publications(id, resource_id)`,
			`CREATE INDEX m5_publications_state_published_id_idx ON m5_publications(state, published_at, id)`,
			`CREATE INDEX m5_publications_resource_owner_idx ON m5_publications(resource_id, owner_user_id)`,
			`CREATE INDEX m5_publications_owner_user_id_idx ON m5_publications(owner_user_id)`,
			`CREATE INDEX m5_publications_publisher_user_id_idx ON m5_publications(publisher_user_id)`,
			`CREATE INDEX m5_publication_public_ids_publication_id_idx ON m5_publication_public_ids(publication_id)`,
			`CREATE INDEX m5_publication_heads_publication_resource_idx ON m5_publication_heads(publication_id, resource_id)`,
			`CREATE INDEX m5_publication_blocks_blocked_by_user_id_idx ON m5_publication_blocks(blocked_by_user_id)`,
			`CREATE INDEX m5_publication_blocks_cleared_by_user_id_idx ON m5_publication_blocks(cleared_by_user_id)`,
			`CREATE INDEX m5_publication_counters_view_count_idx ON m5_publication_counters(view_count, publication_id)`,
			`CREATE INDEX m5_publication_counters_download_count_idx ON m5_publication_counters(download_count, publication_id)`,
			`CREATE INDEX m5_publication_access_events_publication_kind_event_idx ON m5_publication_access_events(publication_id, kind, event_id)`,
		},
		mysql: []string{
			`CREATE TABLE m5_publications (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    resource_id BIGINT NOT NULL,
    owner_user_id BIGINT NOT NULL,
    publisher_user_id BIGINT NOT NULL,
    public_id CHAR(43) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    state ENUM('active', 'unpublished', 'hidden', 'revoked') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    published_at BIGINT NOT NULL,
    unpublished_at BIGINT NULL,
    hidden_at BIGINT NULL,
    revoked_at BIGINT NULL,
    updated_at BIGINT NOT NULL,
    UNIQUE KEY m5_publications_public_id_uq (public_id),
    UNIQUE KEY m5_publications_id_resource_uq (id, resource_id),
    KEY m5_publications_state_published_id_idx (state, published_at, id),
    KEY m5_publications_resource_owner_idx (resource_id, owner_user_id),
    KEY m5_publications_owner_user_id_idx (owner_user_id),
    KEY m5_publications_publisher_user_id_idx (publisher_user_id),
    CONSTRAINT m5_publications_resource_id_ck CHECK (resource_id > 0),
    CONSTRAINT m5_publications_owner_user_id_ck CHECK (owner_user_id > 0),
    CONSTRAINT m5_publications_publisher_user_id_ck CHECK (publisher_user_id > 0),
    CONSTRAINT m5_publications_public_id_ck CHECK (public_id REGEXP '^[A-Za-z0-9_-]{43}$'),
    CONSTRAINT m5_publications_published_at_ck CHECK (published_at > 0),
    CONSTRAINT m5_publications_unpublished_at_ck CHECK (unpublished_at IS NULL OR unpublished_at > 0),
    CONSTRAINT m5_publications_hidden_at_ck CHECK (hidden_at IS NULL OR hidden_at > 0),
    CONSTRAINT m5_publications_revoked_at_ck CHECK (revoked_at IS NULL OR revoked_at > 0),
    CONSTRAINT m5_publications_updated_at_ck CHECK (updated_at >= published_at),
    CONSTRAINT m5_publications_state_ck CHECK (CASE WHEN
        (state = 'active' AND unpublished_at IS NULL AND hidden_at IS NULL AND revoked_at IS NULL)
        OR (state = 'unpublished' AND unpublished_at >= published_at AND hidden_at IS NULL AND revoked_at IS NULL)
        OR (state = 'hidden' AND unpublished_at IS NULL AND hidden_at >= published_at AND revoked_at IS NULL)
        OR (state = 'revoked' AND unpublished_at IS NULL AND hidden_at IS NULL AND revoked_at >= published_at)
        THEN 1 ELSE 0 END = 1),
    CONSTRAINT m5_publications_resource_owner_fk FOREIGN KEY (resource_id, owner_user_id) REFERENCES m4_resources(id, owner_user_id) ON DELETE RESTRICT,
    CONSTRAINT m5_publications_owner_fk FOREIGN KEY (owner_user_id) REFERENCES m1_users(id) ON DELETE RESTRICT,
    CONSTRAINT m5_publications_publisher_fk FOREIGN KEY (publisher_user_id) REFERENCES m1_users(id) ON DELETE RESTRICT
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m5_publication_public_ids (
    public_id CHAR(43) CHARACTER SET ascii COLLATE ascii_bin NOT NULL PRIMARY KEY,
    publication_id BIGINT UNSIGNED NOT NULL,
    issued_at BIGINT NOT NULL,
    superseded_at BIGINT NULL,
    KEY m5_publication_public_ids_publication_id_idx (publication_id),
    CONSTRAINT m5_publication_public_ids_public_id_ck CHECK (public_id REGEXP '^[A-Za-z0-9_-]{43}$'),
    CONSTRAINT m5_publication_public_ids_publication_id_ck CHECK (publication_id > 0),
    CONSTRAINT m5_publication_public_ids_issued_at_ck CHECK (issued_at > 0),
    CONSTRAINT m5_publication_public_ids_superseded_at_ck CHECK (superseded_at IS NULL OR superseded_at >= issued_at),
    CONSTRAINT m5_publication_public_ids_publication_fk FOREIGN KEY (publication_id) REFERENCES m5_publications(id) ON DELETE RESTRICT
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m5_publication_heads (
    resource_id BIGINT NOT NULL PRIMARY KEY,
    publication_id BIGINT UNSIGNED NOT NULL,
    updated_at BIGINT NOT NULL,
    UNIQUE KEY m5_publication_heads_publication_id_uq (publication_id),
    KEY m5_publication_heads_publication_resource_idx (publication_id, resource_id),
    CONSTRAINT m5_publication_heads_resource_id_ck CHECK (resource_id > 0),
    CONSTRAINT m5_publication_heads_publication_id_ck CHECK (publication_id > 0),
    CONSTRAINT m5_publication_heads_updated_at_ck CHECK (updated_at > 0),
    CONSTRAINT m5_publication_heads_publication_resource_fk FOREIGN KEY (publication_id, resource_id) REFERENCES m5_publications(id, resource_id) ON DELETE RESTRICT,
    CONSTRAINT m5_publication_heads_resource_fk FOREIGN KEY (resource_id) REFERENCES m4_resources(id) ON DELETE RESTRICT
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m5_publication_blocks (
    resource_id BIGINT NOT NULL PRIMARY KEY,
    blocked_by_user_id BIGINT NOT NULL,
    reason VARCHAR(1024) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    blocked_at BIGINT NOT NULL,
    cleared_by_user_id BIGINT NULL,
    cleared_at BIGINT NULL,
    updated_at BIGINT NOT NULL,
    KEY m5_publication_blocks_blocked_by_user_id_idx (blocked_by_user_id),
    KEY m5_publication_blocks_cleared_by_user_id_idx (cleared_by_user_id),
    CONSTRAINT m5_publication_blocks_resource_id_ck CHECK (resource_id > 0),
    CONSTRAINT m5_publication_blocks_blocked_by_user_id_ck CHECK (blocked_by_user_id > 0),
    CONSTRAINT m5_publication_blocks_reason_ck CHECK (CHAR_LENGTH(reason) BETWEEN 1 AND 1024),
    CONSTRAINT m5_publication_blocks_blocked_at_ck CHECK (blocked_at > 0),
    CONSTRAINT m5_publication_blocks_cleared_by_user_id_ck CHECK (cleared_by_user_id IS NULL OR cleared_by_user_id > 0),
    CONSTRAINT m5_publication_blocks_cleared_at_ck CHECK (cleared_at IS NULL OR cleared_at > 0),
    CONSTRAINT m5_publication_blocks_updated_at_ck CHECK (updated_at >= COALESCE(cleared_at, blocked_at)),
    CONSTRAINT m5_publication_blocks_updated_sequence_ck CHECK (updated_at >= blocked_at),
    CONSTRAINT m5_publication_blocks_clear_contract_ck CHECK ((cleared_by_user_id IS NULL AND cleared_at IS NULL) OR (cleared_by_user_id IS NOT NULL AND cleared_at IS NOT NULL)),
    CONSTRAINT m5_publication_blocks_cleared_sequence_ck CHECK (cleared_at IS NULL OR cleared_at >= blocked_at),
    CONSTRAINT m5_publication_blocks_resource_fk FOREIGN KEY (resource_id) REFERENCES m4_resources(id) ON DELETE RESTRICT,
    CONSTRAINT m5_publication_blocks_blocked_by_user_fk FOREIGN KEY (blocked_by_user_id) REFERENCES m1_users(id) ON DELETE RESTRICT,
    CONSTRAINT m5_publication_blocks_cleared_by_user_fk FOREIGN KEY (cleared_by_user_id) REFERENCES m1_users(id) ON DELETE RESTRICT
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m5_publication_counters (
    publication_id BIGINT UNSIGNED NOT NULL PRIMARY KEY,
    view_count BIGINT NOT NULL,
    download_count BIGINT NOT NULL,
    updated_at BIGINT NOT NULL,
    KEY m5_publication_counters_view_count_idx (view_count, publication_id),
    KEY m5_publication_counters_download_count_idx (download_count, publication_id),
    CONSTRAINT m5_publication_counters_publication_id_ck CHECK (publication_id > 0),
    CONSTRAINT m5_publication_counters_view_count_ck CHECK (view_count >= 0),
    CONSTRAINT m5_publication_counters_download_count_ck CHECK (download_count >= 0),
    CONSTRAINT m5_publication_counters_updated_at_ck CHECK (updated_at > 0),
    CONSTRAINT m5_publication_counters_publication_fk FOREIGN KEY (publication_id) REFERENCES m5_publications(id) ON DELETE RESTRICT
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m5_publication_access_events (
    event_id CHAR(43) CHARACTER SET ascii COLLATE ascii_bin NOT NULL PRIMARY KEY,
    publication_id BIGINT UNSIGNED NOT NULL,
    kind ENUM('view', 'download') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    occurred_at BIGINT NOT NULL,
    KEY m5_publication_access_events_publication_kind_event_idx (publication_id, kind, event_id),
    CONSTRAINT m5_publication_access_events_event_id_ck CHECK (event_id REGEXP '^[A-Za-z0-9_-]{43}$'),
    CONSTRAINT m5_publication_access_events_publication_id_ck CHECK (publication_id > 0),
    CONSTRAINT m5_publication_access_events_occurred_at_ck CHECK (occurred_at > 0),
    CONSTRAINT m5_publication_access_events_publication_fk FOREIGN KEY (publication_id) REFERENCES m5_publications(id) ON DELETE RESTRICT
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
		},
	},
	{
		version: 10,
		name:    "m6_share_v2_and_transfer_authority",
		sqlite: []string{
			`CREATE TABLE m6_shares (
    id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT CONSTRAINT m6_shares_id_ck CHECK (typeof(id) = 'integer' AND id > 0),
    owner_user_id INTEGER NOT NULL CONSTRAINT m6_shares_owner_user_id_ck CHECK (typeof(owner_user_id) = 'integer' AND owner_user_id > 0),
    creator_user_id INTEGER NOT NULL CONSTRAINT m6_shares_creator_user_id_ck CHECK (typeof(creator_user_id) = 'integer' AND creator_user_id > 0),
    target_type TEXT NOT NULL COLLATE BINARY CONSTRAINT m6_shares_target_type_ck CHECK (typeof(target_type) = 'text' AND target_type IN ('resource', 'folder')),
    resource_id INTEGER CONSTRAINT m6_shares_resource_id_ck CHECK (resource_id IS NULL OR (typeof(resource_id) = 'integer' AND resource_id > 0)),
    folder_id INTEGER CONSTRAINT m6_shares_folder_id_ck CHECK (folder_id IS NULL OR (typeof(folder_id) = 'integer' AND folder_id > 0)),
    token_hmac BLOB NOT NULL UNIQUE CONSTRAINT m6_shares_token_hmac_ck CHECK (typeof(token_hmac) = 'blob' AND length(token_hmac) = 32),
    key_id TEXT NOT NULL COLLATE BINARY CONSTRAINT m6_shares_key_id_ck CHECK (typeof(key_id) = 'text' AND length(CAST(key_id AS BLOB)) BETWEEN 1 AND 64 AND key_id NOT GLOB '*[^ -~]*'),
    sharer_display_name_snapshot TEXT NOT NULL COLLATE BINARY CONSTRAINT m6_shares_display_name_ck CHECK (typeof(sharer_display_name_snapshot) = 'text' AND length(sharer_display_name_snapshot) BETWEEN 1 AND 191),
    expires_at INTEGER NOT NULL CONSTRAINT m6_shares_expires_at_ck CHECK (typeof(expires_at) = 'integer' AND expires_at > created_at),
    revoked_at INTEGER CONSTRAINT m6_shares_revoked_at_ck CHECK (revoked_at IS NULL OR (typeof(revoked_at) = 'integer' AND revoked_at >= created_at)),
    revocation_cause TEXT COLLATE BINARY CONSTRAINT m6_shares_revocation_cause_ck CHECK (revocation_cause IS NULL OR (typeof(revocation_cause) = 'text' AND revocation_cause IN ('owner', 'account_disable', 'resource_recycle', 'restore'))),
    version INTEGER NOT NULL CONSTRAINT m6_shares_version_ck CHECK (typeof(version) = 'integer' AND version > 0),
    created_at INTEGER NOT NULL CONSTRAINT m6_shares_created_at_ck CHECK (typeof(created_at) = 'integer' AND created_at > 0),
    updated_at INTEGER NOT NULL CONSTRAINT m6_shares_updated_at_ck CHECK (typeof(updated_at) = 'integer' AND updated_at >= created_at),
    CONSTRAINT m6_shares_owner_creator_ck CHECK (owner_user_id = creator_user_id),
    CONSTRAINT m6_shares_target_ck CHECK ((target_type = 'resource' AND resource_id IS NOT NULL AND folder_id IS NULL) OR (target_type = 'folder' AND resource_id IS NULL AND folder_id IS NOT NULL)),
    CONSTRAINT m6_shares_lifecycle_ck CHECK (CASE WHEN
        (revoked_at IS NULL AND revocation_cause IS NULL AND version = 1 AND updated_at = created_at)
        OR
        (revoked_at IS NOT NULL AND revocation_cause IN ('owner', 'account_disable', 'resource_recycle', 'restore') AND revoked_at >= created_at AND version = 2 AND updated_at = revoked_at)
        THEN 1 ELSE 0 END = 1),
    CONSTRAINT m6_shares_owner_fk FOREIGN KEY (owner_user_id) REFERENCES m1_users(id) ON UPDATE NO ACTION ON DELETE RESTRICT,
    CONSTRAINT m6_shares_creator_fk FOREIGN KEY (creator_user_id) REFERENCES m1_users(id) ON UPDATE NO ACTION ON DELETE RESTRICT,
    CONSTRAINT m6_shares_resource_owner_fk FOREIGN KEY (resource_id, owner_user_id) REFERENCES m4_resources(id, owner_user_id) ON UPDATE NO ACTION ON DELETE RESTRICT,
    CONSTRAINT m6_shares_folder_owner_fk FOREIGN KEY (folder_id, owner_user_id) REFERENCES m4_folders(id, owner_user_id) ON UPDATE NO ACTION ON DELETE RESTRICT
)`,
			`CREATE TABLE m6_share_download_policies (
    share_id INTEGER NOT NULL PRIMARY KEY CONSTRAINT m6_share_download_policies_share_id_ck CHECK (typeof(share_id) = 'integer' AND share_id > 0),
    max_downloads INTEGER CONSTRAINT m6_share_download_policies_max_downloads_ck CHECK (max_downloads IS NULL OR (typeof(max_downloads) = 'integer' AND max_downloads > 0)),
    consumed_downloads INTEGER NOT NULL CONSTRAINT m6_share_download_policies_consumed_ck CHECK (typeof(consumed_downloads) = 'integer' AND consumed_downloads >= 0),
    reserved_downloads INTEGER NOT NULL CONSTRAINT m6_share_download_policies_reserved_ck CHECK (typeof(reserved_downloads) = 'integer' AND reserved_downloads >= 0),
    version INTEGER NOT NULL CONSTRAINT m6_share_download_policies_version_ck CHECK (typeof(version) = 'integer' AND version > 0),
    updated_at INTEGER NOT NULL CONSTRAINT m6_share_download_policies_updated_at_ck CHECK (typeof(updated_at) = 'integer' AND updated_at > 0),
    CONSTRAINT m6_share_download_policies_limit_ck CHECK (max_downloads IS NULL OR (consumed_downloads <= max_downloads AND reserved_downloads <= max_downloads - consumed_downloads)),
    CONSTRAINT m6_share_download_policies_share_fk FOREIGN KEY (share_id) REFERENCES m6_shares(id) ON UPDATE NO ACTION ON DELETE RESTRICT
)`,
			`CREATE TABLE m6_share_counters (
    share_id INTEGER NOT NULL PRIMARY KEY CONSTRAINT m6_share_counters_share_id_ck CHECK (typeof(share_id) = 'integer' AND share_id > 0),
    page_view_count INTEGER NOT NULL CONSTRAINT m6_share_counters_page_view_count_ck CHECK (typeof(page_view_count) = 'integer' AND page_view_count >= 0),
    download_count INTEGER NOT NULL CONSTRAINT m6_share_counters_download_count_ck CHECK (typeof(download_count) = 'integer' AND download_count >= 0),
    updated_at INTEGER NOT NULL CONSTRAINT m6_share_counters_updated_at_ck CHECK (typeof(updated_at) = 'integer' AND updated_at > 0),
    CONSTRAINT m6_share_counters_share_fk FOREIGN KEY (share_id) REFERENCES m6_shares(id) ON UPDATE NO ACTION ON DELETE RESTRICT
)`,
			`CREATE TABLE m6_runtime_instances (
    fencing_token INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT CONSTRAINT m6_runtime_instances_fencing_token_ck CHECK (typeof(fencing_token) = 'integer' AND fencing_token > 0),
    instance_id TEXT NOT NULL COLLATE BINARY UNIQUE CONSTRAINT m6_runtime_instances_instance_id_ck CHECK (typeof(instance_id) = 'text' AND length(CAST(instance_id AS BLOB)) = 43 AND instance_id NOT GLOB '*[^A-Za-z0-9_-]*'),
    current_marker INTEGER UNIQUE CONSTRAINT m6_runtime_instances_current_marker_ck CHECK (current_marker IS NULL OR (typeof(current_marker) = 'integer' AND current_marker = 1)),
    state TEXT NOT NULL COLLATE BINARY CONSTRAINT m6_runtime_instances_state_domain_ck CHECK (typeof(state) = 'text' AND state IN ('active', 'released', 'expired')),
    started_at INTEGER NOT NULL CONSTRAINT m6_runtime_instances_started_at_ck CHECK (typeof(started_at) = 'integer' AND started_at > 0),
    heartbeat_at INTEGER NOT NULL CONSTRAINT m6_runtime_instances_heartbeat_at_ck CHECK (typeof(heartbeat_at) = 'integer' AND heartbeat_at >= started_at),
    lease_expires_at INTEGER NOT NULL CONSTRAINT m6_runtime_instances_lease_expires_at_ck CHECK (typeof(lease_expires_at) = 'integer' AND lease_expires_at > started_at),
    stopped_at INTEGER CONSTRAINT m6_runtime_instances_stopped_at_ck CHECK (stopped_at IS NULL OR (typeof(stopped_at) = 'integer' AND stopped_at >= started_at)),
    updated_at INTEGER NOT NULL CONSTRAINT m6_runtime_instances_updated_at_ck CHECK (typeof(updated_at) = 'integer' AND updated_at >= started_at),
    CONSTRAINT m6_runtime_instances_state_ck CHECK (CASE WHEN
        (state = 'active' AND current_marker = 1 AND stopped_at IS NULL AND started_at <= heartbeat_at AND heartbeat_at < lease_expires_at AND updated_at = heartbeat_at)
        OR (state = 'released' AND current_marker IS NULL AND stopped_at IS NOT NULL AND stopped_at >= heartbeat_at AND heartbeat_at >= started_at AND updated_at = stopped_at)
        OR (state = 'expired' AND current_marker IS NULL AND stopped_at IS NOT NULL AND stopped_at >= heartbeat_at AND heartbeat_at >= started_at AND updated_at = stopped_at)
        THEN 1 ELSE 0 END = 1)
)`,
			`CREATE TABLE m6_transfer_attempts (
    id TEXT NOT NULL COLLATE BINARY PRIMARY KEY CONSTRAINT m6_transfer_attempts_id_ck CHECK (typeof(id) = 'text' AND length(CAST(id AS BLOB)) = 43 AND id NOT GLOB '*[^A-Za-z0-9_-]*'),
    share_id INTEGER NOT NULL CONSTRAINT m6_transfer_attempts_share_id_ck CHECK (typeof(share_id) = 'integer' AND share_id > 0),
    resource_id INTEGER NOT NULL CONSTRAINT m6_transfer_attempts_resource_id_ck CHECK (typeof(resource_id) = 'integer' AND resource_id > 0),
    owner_user_id INTEGER NOT NULL CONSTRAINT m6_transfer_attempts_owner_user_id_ck CHECK (typeof(owner_user_id) = 'integer' AND owner_user_id > 0),
    blob_id INTEGER NOT NULL CONSTRAINT m6_transfer_attempts_blob_id_ck CHECK (typeof(blob_id) = 'integer' AND blob_id > 0),
    response_size_bytes INTEGER NOT NULL CONSTRAINT m6_transfer_attempts_response_size_ck CHECK (typeof(response_size_bytes) = 'integer' AND response_size_bytes >= 0),
    blob_sha256 BLOB NOT NULL CONSTRAINT m6_transfer_attempts_blob_sha256_ck CHECK (typeof(blob_sha256) = 'blob' AND length(blob_sha256) = 32),
    artifact_identity TEXT NOT NULL COLLATE BINARY CONSTRAINT m6_transfer_attempts_artifact_identity_ck CHECK (typeof(artifact_identity) = 'text' AND length(CAST(artifact_identity AS BLOB)) = 48 AND artifact_identity NOT GLOB '*[^0-9a-f]*'),
    admitted_share_version INTEGER NOT NULL CONSTRAINT m6_transfer_attempts_admitted_share_version_ck CHECK (typeof(admitted_share_version) = 'integer' AND admitted_share_version > 0),
    runtime_instance_id TEXT NOT NULL COLLATE BINARY CONSTRAINT m6_transfer_attempts_runtime_instance_id_ck CHECK (typeof(runtime_instance_id) = 'text' AND length(CAST(runtime_instance_id AS BLOB)) = 43 AND runtime_instance_id NOT GLOB '*[^A-Za-z0-9_-]*'),
    runtime_fencing_token INTEGER NOT NULL CONSTRAINT m6_transfer_attempts_runtime_fencing_token_ck CHECK (typeof(runtime_fencing_token) = 'integer' AND runtime_fencing_token > 0),
    state TEXT NOT NULL COLLATE BINARY CONSTRAINT m6_transfer_attempts_state_domain_ck CHECK (typeof(state) = 'text' AND state IN ('admitted', 'released_prewrite', 'write_intent', 'completed', 'interrupted', 'unknown')),
    state_version INTEGER NOT NULL CONSTRAINT m6_transfer_attempts_state_version_ck CHECK (typeof(state_version) = 'integer' AND state_version > 0),
    admission_expires_at INTEGER NOT NULL CONSTRAINT m6_transfer_attempts_admission_expires_at_ck CHECK (typeof(admission_expires_at) = 'integer' AND admission_expires_at > created_at),
    write_intent_at INTEGER CONSTRAINT m6_transfer_attempts_write_intent_at_ck CHECK (write_intent_at IS NULL OR (typeof(write_intent_at) = 'integer' AND write_intent_at >= created_at)),
    created_at INTEGER NOT NULL CONSTRAINT m6_transfer_attempts_created_at_ck CHECK (typeof(created_at) = 'integer' AND created_at > 0),
    finalized_at INTEGER CONSTRAINT m6_transfer_attempts_finalized_at_ck CHECK (finalized_at IS NULL OR (typeof(finalized_at) = 'integer' AND finalized_at >= created_at)),
    updated_at INTEGER NOT NULL CONSTRAINT m6_transfer_attempts_updated_at_ck CHECK (typeof(updated_at) = 'integer' AND updated_at >= created_at),
    CONSTRAINT m6_transfer_attempts_state_ck CHECK (CASE WHEN
        (state = 'admitted' AND state_version = 1 AND write_intent_at IS NULL AND finalized_at IS NULL AND updated_at = created_at)
        OR (state = 'released_prewrite' AND state_version = 2 AND write_intent_at IS NULL AND finalized_at >= created_at AND updated_at = finalized_at)
        OR (state = 'write_intent' AND state_version = 2 AND write_intent_at >= created_at AND finalized_at IS NULL AND updated_at = write_intent_at)
        OR (state IN ('completed', 'interrupted', 'unknown') AND state_version = 3 AND write_intent_at >= created_at AND finalized_at >= write_intent_at AND updated_at = finalized_at)
        THEN 1 ELSE 0 END = 1),
    CONSTRAINT m6_transfer_attempts_share_owner_fk FOREIGN KEY (share_id, owner_user_id) REFERENCES m6_shares(id, owner_user_id) ON UPDATE NO ACTION ON DELETE RESTRICT,
    CONSTRAINT m6_transfer_attempts_resource_owner_fk FOREIGN KEY (resource_id, owner_user_id) REFERENCES m4_resources(id, owner_user_id) ON UPDATE NO ACTION ON DELETE RESTRICT,
    CONSTRAINT m6_transfer_attempts_blob_owner_fk FOREIGN KEY (blob_id, owner_user_id) REFERENCES m4_blobs(id, owner_user_id) ON UPDATE NO ACTION ON DELETE RESTRICT,
    CONSTRAINT m6_transfer_attempts_runtime_fk FOREIGN KEY (runtime_instance_id, runtime_fencing_token) REFERENCES m6_runtime_instances(instance_id, fencing_token) ON UPDATE NO ACTION ON DELETE RESTRICT
)`,
			`CREATE TABLE m6_share_access_events (
    event_id TEXT NOT NULL COLLATE BINARY PRIMARY KEY CONSTRAINT m6_share_access_events_event_id_ck CHECK (typeof(event_id) = 'text' AND length(CAST(event_id AS BLOB)) = 43 AND event_id NOT GLOB '*[^A-Za-z0-9_-]*'),
    share_id INTEGER NOT NULL CONSTRAINT m6_share_access_events_share_id_ck CHECK (typeof(share_id) = 'integer' AND share_id > 0),
    transfer_attempt_id TEXT COLLATE BINARY CONSTRAINT m6_share_access_events_transfer_attempt_id_ck CHECK (transfer_attempt_id IS NULL OR (typeof(transfer_attempt_id) = 'text' AND length(CAST(transfer_attempt_id AS BLOB)) = 43 AND transfer_attempt_id NOT GLOB '*[^A-Za-z0-9_-]*')),
    kind TEXT NOT NULL COLLATE BINARY CONSTRAINT m6_share_access_events_kind_domain_ck CHECK (typeof(kind) = 'text' AND kind IN ('page_view', 'download')),
    occurred_at INTEGER NOT NULL CONSTRAINT m6_share_access_events_occurred_at_ck CHECK (typeof(occurred_at) = 'integer' AND occurred_at > 0),
    CONSTRAINT m6_share_access_events_kind_ck CHECK ((kind = 'page_view' AND transfer_attempt_id IS NULL) OR (kind = 'download' AND transfer_attempt_id IS NOT NULL AND event_id = transfer_attempt_id)),
    CONSTRAINT m6_share_access_events_share_fk FOREIGN KEY (share_id) REFERENCES m6_shares(id) ON UPDATE NO ACTION ON DELETE RESTRICT,
    CONSTRAINT m6_share_access_events_attempt_share_fk FOREIGN KEY (transfer_attempt_id, share_id) REFERENCES m6_transfer_attempts(id, share_id) ON UPDATE NO ACTION ON DELETE RESTRICT
)`,
			`CREATE TABLE m6_share_authority (
    id INTEGER NOT NULL PRIMARY KEY CONSTRAINT m6_share_authority_id_ck CHECK (typeof(id) = 'integer' AND id = 1),
    contract_version INTEGER NOT NULL CONSTRAINT m6_share_authority_contract_version_ck CHECK (typeof(contract_version) = 'integer' AND contract_version = 1),
    legacy_m2_state TEXT NOT NULL COLLATE BINARY CONSTRAINT m6_share_authority_legacy_m2_state_ck CHECK (typeof(legacy_m2_state) = 'text' AND legacy_m2_state = 'disabled'),
    v2_state TEXT NOT NULL COLLATE BINARY CONSTRAINT m6_share_authority_v2_state_ck CHECK (typeof(v2_state) = 'text' AND v2_state = 'enabled'),
    cutover_event_id INTEGER NOT NULL UNIQUE CONSTRAINT m6_share_authority_cutover_event_id_ck CHECK (typeof(cutover_event_id) = 'integer' AND cutover_event_id > 0),
    legacy_share_id_cutoff INTEGER NOT NULL CONSTRAINT m6_share_authority_legacy_cutoff_ck CHECK (typeof(legacy_share_id_cutoff) = 'integer' AND legacy_share_id_cutoff >= 0),
    legacy_inventory_digest TEXT NOT NULL COLLATE BINARY CONSTRAINT m6_share_authority_legacy_digest_ck CHECK (typeof(legacy_inventory_digest) = 'text' AND length(CAST(legacy_inventory_digest AS BLOB)) = 64 AND legacy_inventory_digest NOT GLOB '*[^0-9a-f]*'),
    projection_binding BLOB NOT NULL CONSTRAINT m6_share_authority_projection_binding_ck CHECK (typeof(projection_binding) = 'blob' AND length(projection_binding) = 32),
    updated_at INTEGER NOT NULL CONSTRAINT m6_share_authority_updated_at_ck CHECK (typeof(updated_at) = 'integer' AND updated_at > 0),
    CONSTRAINT m6_share_authority_cutover_event_fk FOREIGN KEY (cutover_event_id) REFERENCES m1_audit_events(event_id) ON UPDATE NO ACTION ON DELETE RESTRICT
)`,
			`CREATE UNIQUE INDEX m6_shares_id_owner_uq ON m6_shares(id, owner_user_id)`,
			`CREATE INDEX m6_shares_owner_user_id_idx ON m6_shares(owner_user_id, id)`,
			`CREATE INDEX m6_shares_resource_id_idx ON m6_shares(resource_id, id)`,
			`CREATE INDEX m6_shares_folder_id_idx ON m6_shares(folder_id, id)`,
			`CREATE INDEX m6_shares_expiry_revoked_idx ON m6_shares(expires_at, revoked_at, id)`,
			`CREATE UNIQUE INDEX m6_runtime_instances_instance_fence_uq ON m6_runtime_instances(instance_id, fencing_token)`,
			`CREATE UNIQUE INDEX m6_transfer_attempts_id_share_uq ON m6_transfer_attempts(id, share_id)`,
			`CREATE INDEX m6_transfer_attempts_state_fence_expiry_idx ON m6_transfer_attempts(state, runtime_fencing_token, admission_expires_at, id)`,
			`CREATE INDEX m6_transfer_attempts_share_state_idx ON m6_transfer_attempts(share_id, state, id)`,
			`CREATE INDEX m6_transfer_attempts_resource_state_idx ON m6_transfer_attempts(resource_id, state, id)`,
			`CREATE UNIQUE INDEX m6_share_access_events_attempt_uq ON m6_share_access_events(transfer_attempt_id)`,
			`CREATE INDEX m6_share_access_events_attempt_share_idx ON m6_share_access_events(transfer_attempt_id, share_id)`,
		},
		mysql: []string{
			`CREATE TABLE m6_shares (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    owner_user_id BIGINT NOT NULL,
    creator_user_id BIGINT NOT NULL,
    target_type ENUM('resource', 'folder') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    resource_id BIGINT NULL,
    folder_id BIGINT NULL,
    token_hmac BINARY(32) NOT NULL,
    key_id VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    sharer_display_name_snapshot VARCHAR(191) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    expires_at BIGINT NOT NULL,
    revoked_at BIGINT NULL,
    revocation_cause ENUM('owner', 'account_disable', 'resource_recycle', 'restore') CHARACTER SET ascii COLLATE ascii_bin NULL,
    version BIGINT NOT NULL,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL,
    UNIQUE KEY m6_shares_token_hmac_uq (token_hmac),
    UNIQUE KEY m6_shares_id_owner_uq (id, owner_user_id),
    KEY m6_shares_owner_user_id_idx (owner_user_id, id),
    KEY m6_shares_creator_user_id_idx (creator_user_id),
    KEY m6_shares_resource_id_idx (resource_id, id),
    KEY m6_shares_resource_owner_idx (resource_id, owner_user_id),
    KEY m6_shares_folder_id_idx (folder_id, id),
    KEY m6_shares_folder_owner_idx (folder_id, owner_user_id),
    KEY m6_shares_expiry_revoked_idx (expires_at, revoked_at, id),
    CONSTRAINT m6_shares_owner_user_id_ck CHECK (owner_user_id > 0),
    CONSTRAINT m6_shares_creator_user_id_ck CHECK (creator_user_id > 0),
    CONSTRAINT m6_shares_resource_id_ck CHECK (resource_id IS NULL OR resource_id > 0),
    CONSTRAINT m6_shares_folder_id_ck CHECK (folder_id IS NULL OR folder_id > 0),
    CONSTRAINT m6_shares_token_hmac_ck CHECK (OCTET_LENGTH(token_hmac) = 32),
    CONSTRAINT m6_shares_key_id_ck CHECK (key_id REGEXP '^[ -~]{1,64}$'),
    CONSTRAINT m6_shares_display_name_ck CHECK (CHAR_LENGTH(sharer_display_name_snapshot) BETWEEN 1 AND 191),
    CONSTRAINT m6_shares_expires_at_ck CHECK (expires_at > created_at),
    CONSTRAINT m6_shares_revoked_at_ck CHECK (revoked_at IS NULL OR revoked_at >= created_at),
    CONSTRAINT m6_shares_version_ck CHECK (version > 0),
    CONSTRAINT m6_shares_created_at_ck CHECK (created_at > 0),
    CONSTRAINT m6_shares_updated_at_ck CHECK (updated_at >= created_at),
    CONSTRAINT m6_shares_owner_creator_ck CHECK (owner_user_id = creator_user_id),
    CONSTRAINT m6_shares_target_ck CHECK ((target_type = 'resource' AND resource_id IS NOT NULL AND folder_id IS NULL) OR (target_type = 'folder' AND resource_id IS NULL AND folder_id IS NOT NULL)),
    CONSTRAINT m6_shares_lifecycle_ck CHECK (CASE WHEN
        (revoked_at IS NULL AND revocation_cause IS NULL AND version = 1 AND updated_at = created_at)
        OR
        (revoked_at IS NOT NULL AND revocation_cause IN ('owner', 'account_disable', 'resource_recycle', 'restore') AND revoked_at >= created_at AND version = 2 AND updated_at = revoked_at)
        THEN 1 ELSE 0 END = 1),
    CONSTRAINT m6_shares_owner_fk FOREIGN KEY (owner_user_id) REFERENCES m1_users(id) ON UPDATE NO ACTION ON DELETE RESTRICT,
    CONSTRAINT m6_shares_creator_fk FOREIGN KEY (creator_user_id) REFERENCES m1_users(id) ON UPDATE NO ACTION ON DELETE RESTRICT,
    CONSTRAINT m6_shares_resource_owner_fk FOREIGN KEY (resource_id, owner_user_id) REFERENCES m4_resources(id, owner_user_id) ON UPDATE NO ACTION ON DELETE RESTRICT,
    CONSTRAINT m6_shares_folder_owner_fk FOREIGN KEY (folder_id, owner_user_id) REFERENCES m4_folders(id, owner_user_id) ON UPDATE NO ACTION ON DELETE RESTRICT
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m6_share_download_policies (
    share_id BIGINT NOT NULL PRIMARY KEY,
    max_downloads BIGINT NULL,
    consumed_downloads BIGINT NOT NULL,
    reserved_downloads BIGINT NOT NULL,
    version BIGINT NOT NULL,
    updated_at BIGINT NOT NULL,
    CONSTRAINT m6_share_download_policies_share_id_ck CHECK (share_id > 0),
    CONSTRAINT m6_share_download_policies_max_downloads_ck CHECK (max_downloads IS NULL OR max_downloads > 0),
    CONSTRAINT m6_share_download_policies_consumed_ck CHECK (consumed_downloads >= 0),
    CONSTRAINT m6_share_download_policies_reserved_ck CHECK (reserved_downloads >= 0),
    CONSTRAINT m6_share_download_policies_version_ck CHECK (version > 0),
    CONSTRAINT m6_share_download_policies_updated_at_ck CHECK (updated_at > 0),
    CONSTRAINT m6_share_download_policies_limit_ck CHECK (max_downloads IS NULL OR (consumed_downloads <= max_downloads AND reserved_downloads <= max_downloads - consumed_downloads)),
    CONSTRAINT m6_share_download_policies_share_fk FOREIGN KEY (share_id) REFERENCES m6_shares(id) ON UPDATE NO ACTION ON DELETE RESTRICT
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m6_share_counters (
    share_id BIGINT NOT NULL PRIMARY KEY,
    page_view_count BIGINT NOT NULL,
    download_count BIGINT NOT NULL,
    updated_at BIGINT NOT NULL,
    CONSTRAINT m6_share_counters_share_id_ck CHECK (share_id > 0),
    CONSTRAINT m6_share_counters_page_view_count_ck CHECK (page_view_count >= 0),
    CONSTRAINT m6_share_counters_download_count_ck CHECK (download_count >= 0),
    CONSTRAINT m6_share_counters_updated_at_ck CHECK (updated_at > 0),
    CONSTRAINT m6_share_counters_share_fk FOREIGN KEY (share_id) REFERENCES m6_shares(id) ON UPDATE NO ACTION ON DELETE RESTRICT
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m6_runtime_instances (
    fencing_token BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    instance_id CHAR(43) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    current_marker ENUM('1') CHARACTER SET ascii COLLATE ascii_bin NULL,
    state ENUM('active', 'released', 'expired') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    started_at BIGINT NOT NULL,
    heartbeat_at BIGINT NOT NULL,
    lease_expires_at BIGINT NOT NULL,
    stopped_at BIGINT NULL,
    updated_at BIGINT NOT NULL,
    UNIQUE KEY m6_runtime_instances_instance_id_uq (instance_id),
    UNIQUE KEY m6_runtime_instances_current_marker_uq (current_marker),
    UNIQUE KEY m6_runtime_instances_instance_fence_uq (instance_id, fencing_token),
    CONSTRAINT m6_runtime_instances_instance_id_ck CHECK (instance_id REGEXP '^[A-Za-z0-9_-]{43}$'),
    CONSTRAINT m6_runtime_instances_started_at_ck CHECK (started_at > 0),
    CONSTRAINT m6_runtime_instances_heartbeat_at_ck CHECK (heartbeat_at >= started_at),
    CONSTRAINT m6_runtime_instances_lease_expires_at_ck CHECK (lease_expires_at > started_at),
    CONSTRAINT m6_runtime_instances_stopped_at_ck CHECK (stopped_at IS NULL OR stopped_at >= started_at),
    CONSTRAINT m6_runtime_instances_updated_at_ck CHECK (updated_at >= started_at),
    CONSTRAINT m6_runtime_instances_state_ck CHECK (CASE WHEN
        (state = 'active' AND current_marker = '1' AND stopped_at IS NULL AND started_at <= heartbeat_at AND heartbeat_at < lease_expires_at AND updated_at = heartbeat_at)
        OR (state = 'released' AND current_marker IS NULL AND stopped_at IS NOT NULL AND stopped_at >= heartbeat_at AND heartbeat_at >= started_at AND updated_at = stopped_at)
        OR (state = 'expired' AND current_marker IS NULL AND stopped_at IS NOT NULL AND stopped_at >= heartbeat_at AND heartbeat_at >= started_at AND updated_at = stopped_at)
        THEN 1 ELSE 0 END = 1)
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m6_transfer_attempts (
    id CHAR(43) CHARACTER SET ascii COLLATE ascii_bin NOT NULL PRIMARY KEY,
    share_id BIGINT NOT NULL,
    resource_id BIGINT NOT NULL,
    owner_user_id BIGINT NOT NULL,
    blob_id BIGINT NOT NULL,
    response_size_bytes BIGINT NOT NULL,
    blob_sha256 BINARY(32) NOT NULL,
    artifact_identity CHAR(48) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    admitted_share_version BIGINT NOT NULL,
    runtime_instance_id CHAR(43) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    runtime_fencing_token BIGINT NOT NULL,
    state ENUM('admitted', 'released_prewrite', 'write_intent', 'completed', 'interrupted', 'unknown') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    state_version BIGINT NOT NULL,
    admission_expires_at BIGINT NOT NULL,
    write_intent_at BIGINT NULL,
    created_at BIGINT NOT NULL,
    finalized_at BIGINT NULL,
    updated_at BIGINT NOT NULL,
    UNIQUE KEY m6_transfer_attempts_id_share_uq (id, share_id),
    KEY m6_transfer_attempts_state_fence_expiry_idx (state, runtime_fencing_token, admission_expires_at, id),
    KEY m6_transfer_attempts_share_state_idx (share_id, state, id),
    KEY m6_transfer_attempts_resource_state_idx (resource_id, state, id),
    KEY m6_transfer_attempts_share_owner_idx (share_id, owner_user_id),
    KEY m6_transfer_attempts_resource_owner_idx (resource_id, owner_user_id),
    KEY m6_transfer_attempts_blob_owner_idx (blob_id, owner_user_id),
    KEY m6_transfer_attempts_runtime_idx (runtime_instance_id, runtime_fencing_token),
    CONSTRAINT m6_transfer_attempts_id_ck CHECK (id REGEXP '^[A-Za-z0-9_-]{43}$'),
    CONSTRAINT m6_transfer_attempts_share_id_ck CHECK (share_id > 0),
    CONSTRAINT m6_transfer_attempts_resource_id_ck CHECK (resource_id > 0),
    CONSTRAINT m6_transfer_attempts_owner_user_id_ck CHECK (owner_user_id > 0),
    CONSTRAINT m6_transfer_attempts_blob_id_ck CHECK (blob_id > 0),
    CONSTRAINT m6_transfer_attempts_response_size_ck CHECK (response_size_bytes >= 0),
    CONSTRAINT m6_transfer_attempts_blob_sha256_ck CHECK (OCTET_LENGTH(blob_sha256) = 32),
    CONSTRAINT m6_transfer_attempts_artifact_identity_ck CHECK (artifact_identity REGEXP '^[0-9a-f]{48}$'),
    CONSTRAINT m6_transfer_attempts_admitted_share_version_ck CHECK (admitted_share_version > 0),
    CONSTRAINT m6_transfer_attempts_runtime_instance_id_ck CHECK (runtime_instance_id REGEXP '^[A-Za-z0-9_-]{43}$'),
    CONSTRAINT m6_transfer_attempts_runtime_fencing_token_ck CHECK (runtime_fencing_token > 0),
    CONSTRAINT m6_transfer_attempts_state_version_ck CHECK (state_version > 0),
    CONSTRAINT m6_transfer_attempts_admission_expires_at_ck CHECK (admission_expires_at > created_at),
    CONSTRAINT m6_transfer_attempts_write_intent_at_ck CHECK (write_intent_at IS NULL OR write_intent_at >= created_at),
    CONSTRAINT m6_transfer_attempts_created_at_ck CHECK (created_at > 0),
    CONSTRAINT m6_transfer_attempts_finalized_at_ck CHECK (finalized_at IS NULL OR finalized_at >= created_at),
    CONSTRAINT m6_transfer_attempts_updated_at_ck CHECK (updated_at >= created_at),
    CONSTRAINT m6_transfer_attempts_state_ck CHECK (CASE WHEN
        (state = 'admitted' AND state_version = 1 AND write_intent_at IS NULL AND finalized_at IS NULL AND updated_at = created_at)
        OR (state = 'released_prewrite' AND state_version = 2 AND write_intent_at IS NULL AND finalized_at >= created_at AND updated_at = finalized_at)
        OR (state = 'write_intent' AND state_version = 2 AND write_intent_at >= created_at AND finalized_at IS NULL AND updated_at = write_intent_at)
        OR (state IN ('completed', 'interrupted', 'unknown') AND state_version = 3 AND write_intent_at >= created_at AND finalized_at >= write_intent_at AND updated_at = finalized_at)
        THEN 1 ELSE 0 END = 1),
    CONSTRAINT m6_transfer_attempts_share_owner_fk FOREIGN KEY (share_id, owner_user_id) REFERENCES m6_shares(id, owner_user_id) ON UPDATE NO ACTION ON DELETE RESTRICT,
    CONSTRAINT m6_transfer_attempts_resource_owner_fk FOREIGN KEY (resource_id, owner_user_id) REFERENCES m4_resources(id, owner_user_id) ON UPDATE NO ACTION ON DELETE RESTRICT,
    CONSTRAINT m6_transfer_attempts_blob_owner_fk FOREIGN KEY (blob_id, owner_user_id) REFERENCES m4_blobs(id, owner_user_id) ON UPDATE NO ACTION ON DELETE RESTRICT,
    CONSTRAINT m6_transfer_attempts_runtime_fk FOREIGN KEY (runtime_instance_id, runtime_fencing_token) REFERENCES m6_runtime_instances(instance_id, fencing_token) ON UPDATE NO ACTION ON DELETE RESTRICT
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m6_share_access_events (
    event_id CHAR(43) CHARACTER SET ascii COLLATE ascii_bin NOT NULL PRIMARY KEY,
    share_id BIGINT NOT NULL,
    transfer_attempt_id CHAR(43) CHARACTER SET ascii COLLATE ascii_bin NULL,
    kind ENUM('page_view', 'download') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    occurred_at BIGINT NOT NULL,
    UNIQUE KEY m6_share_access_events_attempt_uq (transfer_attempt_id),
    KEY m6_share_access_events_attempt_share_idx (transfer_attempt_id, share_id),
    KEY m6_share_access_events_share_id_idx (share_id),
    CONSTRAINT m6_share_access_events_event_id_ck CHECK (event_id REGEXP '^[A-Za-z0-9_-]{43}$'),
    CONSTRAINT m6_share_access_events_share_id_ck CHECK (share_id > 0),
    CONSTRAINT m6_share_access_events_transfer_attempt_id_ck CHECK (transfer_attempt_id IS NULL OR transfer_attempt_id REGEXP '^[A-Za-z0-9_-]{43}$'),
    CONSTRAINT m6_share_access_events_occurred_at_ck CHECK (occurred_at > 0),
    CONSTRAINT m6_share_access_events_kind_ck CHECK ((kind = 'page_view' AND transfer_attempt_id IS NULL) OR (kind = 'download' AND transfer_attempt_id IS NOT NULL AND event_id = transfer_attempt_id)),
    CONSTRAINT m6_share_access_events_share_fk FOREIGN KEY (share_id) REFERENCES m6_shares(id) ON UPDATE NO ACTION ON DELETE RESTRICT,
    CONSTRAINT m6_share_access_events_attempt_share_fk FOREIGN KEY (transfer_attempt_id, share_id) REFERENCES m6_transfer_attempts(id, share_id) ON UPDATE NO ACTION ON DELETE RESTRICT
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE m6_share_authority (
    id ENUM('1') CHARACTER SET ascii COLLATE ascii_bin NOT NULL PRIMARY KEY DEFAULT '1',
    contract_version ENUM('1') CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '1',
    legacy_m2_state ENUM('disabled') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    v2_state ENUM('enabled') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    cutover_event_id BIGINT NOT NULL,
    legacy_share_id_cutoff BIGINT NOT NULL,
    legacy_inventory_digest CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    projection_binding BINARY(32) NOT NULL,
    updated_at BIGINT NOT NULL,
    UNIQUE KEY m6_share_authority_cutover_event_uq (cutover_event_id),
    CONSTRAINT m6_share_authority_cutover_event_id_ck CHECK (cutover_event_id > 0),
    CONSTRAINT m6_share_authority_legacy_cutoff_ck CHECK (legacy_share_id_cutoff >= 0),
    CONSTRAINT m6_share_authority_legacy_digest_ck CHECK (CHAR_LENGTH(legacy_inventory_digest) = 64 AND legacy_inventory_digest REGEXP '^[0-9a-f]{64}$'),
    CONSTRAINT m6_share_authority_projection_binding_ck CHECK (OCTET_LENGTH(projection_binding) = 32),
    CONSTRAINT m6_share_authority_updated_at_ck CHECK (updated_at > 0),
    CONSTRAINT m6_share_authority_cutover_event_fk FOREIGN KEY (cutover_event_id) REFERENCES m1_audit_events(event_id) ON UPDATE NO ACTION ON DELETE RESTRICT
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
		},
	},
	{
		version: 11,
		name:    "p5_storage_quota_ledger",
		sqlite: []string{
			`CREATE TABLE storage_quota_accounts (
    user_id INTEGER NOT NULL PRIMARY KEY,
    policy_version INTEGER NOT NULL CHECK (policy_version > 0),
    limit_bytes INTEGER NOT NULL CHECK (limit_bytes >= 0),
    limit_count INTEGER NOT NULL CHECK (limit_count >= 0),
    committed_bytes INTEGER NOT NULL CHECK (committed_bytes >= 0),
    reserved_bytes INTEGER NOT NULL CHECK (reserved_bytes >= 0),
    committed_count INTEGER NOT NULL CHECK (committed_count >= 0),
    reserved_count INTEGER NOT NULL CHECK (reserved_count >= 0),
    version INTEGER NOT NULL CHECK (version > 0),
    updated_at INTEGER NOT NULL CHECK (updated_at > 0),
    FOREIGN KEY (user_id) REFERENCES m1_users(id) ON DELETE RESTRICT
)`,
			`CREATE TABLE storage_quota_reservations (
    id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL,
    purpose TEXT NOT NULL CHECK (purpose IN ('upload', 'derivative')),
    subject_id INTEGER NOT NULL CHECK (subject_id > 0),
    reserved_bytes INTEGER NOT NULL CHECK (reserved_bytes >= 0),
    reserved_count INTEGER NOT NULL CHECK (reserved_count >= 0),
    state TEXT NOT NULL CHECK (state IN ('active', 'committed', 'released', 'unknown')),
    expires_at INTEGER NOT NULL CHECK (expires_at > 0),
    finalized_at INTEGER,
    FOREIGN KEY (user_id) REFERENCES m1_users(id) ON DELETE RESTRICT
)`,
			`CREATE TABLE storage_quota_objects (
    id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL,
    target_type TEXT NOT NULL CHECK (target_type IN ('resource', 'derivative')),
    target_id INTEGER NOT NULL CHECK (target_id > 0),
    charged_bytes INTEGER NOT NULL CHECK (charged_bytes >= 0),
    charged_count INTEGER NOT NULL CHECK (charged_count >= 0),
    state TEXT NOT NULL CHECK (state IN ('accounted', 'released')),
    accounted_at INTEGER NOT NULL CHECK (accounted_at > 0),
    released_at INTEGER,
    FOREIGN KEY (user_id) REFERENCES m1_users(id) ON DELETE RESTRICT,
    CHECK ((state = 'accounted' AND released_at IS NULL) OR (state = 'released' AND released_at IS NOT NULL))
)`,
			`CREATE UNIQUE INDEX storage_quota_reservations_purpose_subject_uq ON storage_quota_reservations(purpose, subject_id)`,
			`CREATE INDEX storage_quota_reservations_user_state_idx ON storage_quota_reservations(user_id, state, id)`,
			`CREATE INDEX storage_quota_reservations_expiry_idx ON storage_quota_reservations(state, expires_at, id)`,
			`CREATE UNIQUE INDEX storage_quota_objects_target_uq ON storage_quota_objects(target_type, target_id)`,
			`CREATE INDEX storage_quota_objects_user_state_idx ON storage_quota_objects(user_id, state, id)`,
			`INSERT INTO storage_quota_accounts (user_id, policy_version, limit_bytes, limit_count, committed_bytes, reserved_bytes, committed_count, reserved_count, version, updated_at)
SELECT u.id, MAX(g.policy_version, COALESCE(o.policy_version, g.policy_version)),
       CASE WHEN o.storage_quota_bytes IS NULL THEN g.storage_quota_bytes ELSE o.storage_quota_bytes END,
       CASE WHEN o.max_file_count IS NULL THEN g.max_file_count ELSE o.max_file_count END,
       0, 0, 0, 0, 1, u.updated_at
FROM m1_users u JOIN m3_user_group_memberships m ON m.user_id = u.id JOIN m3_groups g ON g.id = m.group_id LEFT JOIN m3_user_policy_overrides o ON o.user_id = u.id`,
			`INSERT INTO storage_quota_objects (user_id, target_type, target_id, charged_bytes, charged_count, state, accounted_at)
SELECT r.owner_user_id, 'resource', r.id, b.size_bytes, 1, 'accounted', b.created_at
 FROM m4_resources r JOIN m4_blobs b ON b.id = r.blob_id AND b.owner_user_id = r.owner_user_id WHERE b.state IN ('accounted', 'quarantined')`,
			`INSERT INTO storage_quota_reservations (user_id, purpose, subject_id, reserved_bytes, reserved_count, state, expires_at)
SELECT i.user_id, 'upload', i.id, i.expected_size, 1, 'active', q.expires_at
FROM m1_upload_intakes i JOIN m1_quota_reservations q ON q.intake_id = i.id AND q.user_id = i.user_id WHERE i.status = 'reserved' AND q.released_at IS NULL`,
			`UPDATE storage_quota_accounts SET committed_bytes = (SELECT COALESCE(SUM(o.charged_bytes), 0) FROM storage_quota_objects o WHERE o.user_id = storage_quota_accounts.user_id AND o.state = 'accounted'), committed_count = (SELECT COALESCE(SUM(o.charged_count), 0) FROM storage_quota_objects o WHERE o.user_id = storage_quota_accounts.user_id AND o.state = 'accounted'), reserved_bytes = (SELECT COALESCE(SUM(r.reserved_bytes), 0) FROM storage_quota_reservations r WHERE r.user_id = storage_quota_accounts.user_id AND r.state = 'active'), reserved_count = (SELECT COALESCE(SUM(r.reserved_count), 0) FROM storage_quota_reservations r WHERE r.user_id = storage_quota_accounts.user_id AND r.state = 'active')`,
		},
		mysql: []string{
			`CREATE TABLE storage_quota_accounts (user_id BIGINT NOT NULL PRIMARY KEY, policy_version BIGINT NOT NULL, limit_bytes BIGINT NOT NULL, limit_count BIGINT NOT NULL, committed_bytes BIGINT NOT NULL, reserved_bytes BIGINT NOT NULL, committed_count BIGINT NOT NULL, reserved_count BIGINT NOT NULL, version BIGINT NOT NULL, updated_at BIGINT NOT NULL, CONSTRAINT storage_quota_accounts_policy_ck CHECK (policy_version > 0), CONSTRAINT storage_quota_accounts_limit_bytes_ck CHECK (limit_bytes >= 0), CONSTRAINT storage_quota_accounts_limit_count_ck CHECK (limit_count >= 0), CONSTRAINT storage_quota_accounts_committed_bytes_ck CHECK (committed_bytes >= 0), CONSTRAINT storage_quota_accounts_reserved_bytes_ck CHECK (reserved_bytes >= 0), CONSTRAINT storage_quota_accounts_committed_count_ck CHECK (committed_count >= 0), CONSTRAINT storage_quota_accounts_reserved_count_ck CHECK (reserved_count >= 0), CONSTRAINT storage_quota_accounts_version_ck CHECK (version > 0), CONSTRAINT storage_quota_accounts_updated_ck CHECK (updated_at > 0), CONSTRAINT storage_quota_accounts_user_fk FOREIGN KEY (user_id) REFERENCES m1_users(id) ON DELETE RESTRICT) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE storage_quota_reservations (id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY, user_id BIGINT NOT NULL, purpose ENUM('upload', 'derivative') CHARACTER SET ascii COLLATE ascii_bin NOT NULL, subject_id BIGINT NOT NULL, reserved_bytes BIGINT NOT NULL, reserved_count BIGINT NOT NULL, state ENUM('active', 'committed', 'released', 'unknown') CHARACTER SET ascii COLLATE ascii_bin NOT NULL, expires_at BIGINT NOT NULL, finalized_at BIGINT NULL, CONSTRAINT storage_quota_reservations_subject_ck CHECK (subject_id > 0), CONSTRAINT storage_quota_reservations_reserved_ck CHECK (reserved_bytes >= 0 AND reserved_count >= 0), CONSTRAINT storage_quota_reservations_expires_ck CHECK (expires_at > 0), CONSTRAINT storage_quota_reservations_user_fk FOREIGN KEY (user_id) REFERENCES m1_users(id) ON DELETE RESTRICT) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE storage_quota_objects (id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY, user_id BIGINT NOT NULL, target_type ENUM('resource', 'derivative') CHARACTER SET ascii COLLATE ascii_bin NOT NULL, target_id BIGINT NOT NULL, charged_bytes BIGINT NOT NULL, charged_count BIGINT NOT NULL, state ENUM('accounted', 'released') CHARACTER SET ascii COLLATE ascii_bin NOT NULL, accounted_at BIGINT NOT NULL, released_at BIGINT NULL, CONSTRAINT storage_quota_objects_target_ck CHECK (target_id > 0), CONSTRAINT storage_quota_objects_charged_ck CHECK (charged_bytes >= 0 AND charged_count >= 0), CONSTRAINT storage_quota_objects_state_ck CHECK ((state = 'accounted' AND released_at IS NULL) OR (state = 'released' AND released_at IS NOT NULL)), CONSTRAINT storage_quota_objects_accounted_ck CHECK (accounted_at > 0), CONSTRAINT storage_quota_objects_user_fk FOREIGN KEY (user_id) REFERENCES m1_users(id) ON DELETE RESTRICT) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE UNIQUE INDEX storage_quota_reservations_purpose_subject_uq ON storage_quota_reservations(purpose, subject_id)`,
			`CREATE INDEX storage_quota_reservations_user_state_idx ON storage_quota_reservations(user_id, state, id)`,
			`CREATE INDEX storage_quota_reservations_expiry_idx ON storage_quota_reservations(state, expires_at, id)`,
			`CREATE UNIQUE INDEX storage_quota_objects_target_uq ON storage_quota_objects(target_type, target_id)`,
			`CREATE INDEX storage_quota_objects_user_state_idx ON storage_quota_objects(user_id, state, id)`,
			`INSERT INTO storage_quota_accounts (user_id, policy_version, limit_bytes, limit_count, committed_bytes, reserved_bytes, committed_count, reserved_count, version, updated_at) SELECT u.id, GREATEST(g.policy_version, COALESCE(o.policy_version, g.policy_version)), CASE WHEN o.storage_quota_bytes IS NULL THEN g.storage_quota_bytes ELSE o.storage_quota_bytes END, CASE WHEN o.max_file_count IS NULL THEN g.max_file_count ELSE o.max_file_count END, 0, 0, 0, 0, 1, u.updated_at FROM m1_users u JOIN m3_user_group_memberships m ON m.user_id = u.id JOIN m3_groups g ON g.id = m.group_id LEFT JOIN m3_user_policy_overrides o ON o.user_id = u.id`,
			`INSERT INTO storage_quota_objects (user_id, target_type, target_id, charged_bytes, charged_count, state, accounted_at) SELECT r.owner_user_id, 'resource', r.id, b.size_bytes, 1, 'accounted', b.created_at FROM m4_resources r JOIN m4_blobs b ON b.id = r.blob_id AND b.owner_user_id = r.owner_user_id WHERE b.state IN ('accounted', 'quarantined')`,
			`INSERT INTO storage_quota_reservations (user_id, purpose, subject_id, reserved_bytes, reserved_count, state, expires_at) SELECT i.user_id, 'upload', i.id, i.expected_size, 1, 'active', q.expires_at FROM m1_upload_intakes i JOIN m1_quota_reservations q ON q.intake_id = i.id AND q.user_id = i.user_id WHERE i.status = 'reserved' AND q.released_at IS NULL`,
			`UPDATE storage_quota_accounts a SET committed_bytes = (SELECT COALESCE(SUM(o.charged_bytes), 0) FROM storage_quota_objects o WHERE o.user_id = a.user_id AND o.state = 'accounted'), committed_count = (SELECT COALESCE(SUM(o.charged_count), 0) FROM storage_quota_objects o WHERE o.user_id = a.user_id AND o.state = 'accounted'), reserved_bytes = (SELECT COALESCE(SUM(r.reserved_bytes), 0) FROM storage_quota_reservations r WHERE r.user_id = a.user_id AND r.state = 'active'), reserved_count = (SELECT COALESCE(SUM(r.reserved_count), 0) FROM storage_quota_reservations r WHERE r.user_id = a.user_id AND r.state = 'active')`,
		},
	},
	{
		version: 12,
		name:    "p5_monthly_traffic_ledger",
		sqlite: []string{
			`CREATE TABLE transfer_buckets (
    owner_user_id INTEGER NOT NULL CHECK (typeof(owner_user_id) = 'integer' AND owner_user_id > 0),
    period_start_utc INTEGER NOT NULL CHECK (typeof(period_start_utc) = 'integer' AND period_start_utc > 0),
    period_end_utc INTEGER NOT NULL CHECK (typeof(period_end_utc) = 'integer' AND period_end_utc > period_start_utc),
    policy_version INTEGER NOT NULL CHECK (typeof(policy_version) = 'integer' AND policy_version > 0),
    limit_bytes INTEGER NOT NULL CHECK (typeof(limit_bytes) = 'integer' AND limit_bytes >= 0),
    committed_bytes INTEGER NOT NULL CHECK (typeof(committed_bytes) = 'integer' AND committed_bytes >= 0),
    reserved_bytes INTEGER NOT NULL CHECK (typeof(reserved_bytes) = 'integer' AND reserved_bytes >= 0),
    version INTEGER NOT NULL CHECK (typeof(version) = 'integer' AND version > 0),
    PRIMARY KEY (owner_user_id, period_start_utc),
    CHECK (limit_bytes = 0 OR (committed_bytes <= limit_bytes AND reserved_bytes <= limit_bytes - committed_bytes)),
    FOREIGN KEY (owner_user_id) REFERENCES m1_users(id) ON UPDATE NO ACTION ON DELETE RESTRICT
)`,
			`CREATE TABLE traffic_attempts (
    id TEXT NOT NULL COLLATE BINARY PRIMARY KEY CHECK (typeof(id) = 'text' AND length(CAST(id AS BLOB)) = 43 AND id NOT GLOB '*[^A-Za-z0-9_-]*'),
    share_transfer_attempt_id TEXT COLLATE BINARY UNIQUE CHECK (share_transfer_attempt_id IS NULL OR (typeof(share_transfer_attempt_id) = 'text' AND length(CAST(share_transfer_attempt_id AS BLOB)) = 43 AND share_transfer_attempt_id NOT GLOB '*[^A-Za-z0-9_-]*')),
    source_type TEXT NOT NULL COLLATE BINARY CHECK (typeof(source_type) = 'text' AND source_type IN ('share_download', 'share_thumbnail', 'publication_download', 'publication_thumbnail', 'authenticated_download')),
    resource_id INTEGER NOT NULL CHECK (typeof(resource_id) = 'integer' AND resource_id > 0),
    owner_user_id INTEGER NOT NULL CHECK (typeof(owner_user_id) = 'integer' AND owner_user_id > 0),
    content_blob_id INTEGER NOT NULL CHECK (typeof(content_blob_id) = 'integer' AND content_blob_id > 0),
    runtime_instance_id TEXT NOT NULL COLLATE BINARY CHECK (typeof(runtime_instance_id) = 'text' AND length(CAST(runtime_instance_id AS BLOB)) = 43 AND runtime_instance_id NOT GLOB '*[^A-Za-z0-9_-]*'),
    runtime_fencing_token INTEGER NOT NULL CHECK (typeof(runtime_fencing_token) = 'integer' AND runtime_fencing_token > 0),
    state TEXT NOT NULL COLLATE BINARY CHECK (typeof(state) = 'text' AND state IN ('admitted', 'released_prewrite', 'write_intent', 'completed', 'interrupted', 'unknown')),
    created_at INTEGER NOT NULL CHECK (typeof(created_at) = 'integer' AND created_at > 0),
    write_intent_at INTEGER CHECK (write_intent_at IS NULL OR (typeof(write_intent_at) = 'integer' AND write_intent_at >= created_at)),
    finalized_at INTEGER CHECK (finalized_at IS NULL OR (typeof(finalized_at) = 'integer' AND finalized_at >= created_at)),
    CHECK (CASE WHEN (source_type = 'share_download' AND share_transfer_attempt_id = id) OR (source_type <> 'share_download' AND share_transfer_attempt_id IS NULL) THEN 1 ELSE 0 END = 1),
    CHECK (CASE WHEN (state = 'admitted' AND write_intent_at IS NULL AND finalized_at IS NULL) OR (state = 'released_prewrite' AND write_intent_at IS NULL AND finalized_at >= created_at) OR (state = 'write_intent' AND write_intent_at >= created_at AND finalized_at IS NULL) OR (state IN ('completed', 'interrupted', 'unknown') AND write_intent_at >= created_at AND finalized_at >= write_intent_at) THEN 1 ELSE 0 END = 1),
    FOREIGN KEY (share_transfer_attempt_id) REFERENCES m6_transfer_attempts(id) ON UPDATE NO ACTION ON DELETE RESTRICT,
    FOREIGN KEY (resource_id, owner_user_id) REFERENCES m4_resources(id, owner_user_id) ON UPDATE NO ACTION ON DELETE RESTRICT,
    FOREIGN KEY (content_blob_id, owner_user_id) REFERENCES m4_blobs(id, owner_user_id) ON UPDATE NO ACTION ON DELETE RESTRICT,
    FOREIGN KEY (runtime_instance_id, runtime_fencing_token) REFERENCES m6_runtime_instances(instance_id, fencing_token) ON UPDATE NO ACTION ON DELETE RESTRICT
)`,
			`CREATE TABLE traffic_attempt_reservations (
    traffic_attempt_id TEXT NOT NULL COLLATE BINARY PRIMARY KEY CHECK (typeof(traffic_attempt_id) = 'text' AND length(CAST(traffic_attempt_id AS BLOB)) = 43 AND traffic_attempt_id NOT GLOB '*[^A-Za-z0-9_-]*'),
    period_start_utc INTEGER NOT NULL CHECK (typeof(period_start_utc) = 'integer' AND period_start_utc > 0),
    reserved_bytes INTEGER NOT NULL CHECK (typeof(reserved_bytes) = 'integer' AND reserved_bytes >= 0),
    actual_bytes INTEGER NOT NULL DEFAULT 0 CHECK (typeof(actual_bytes) = 'integer' AND actual_bytes >= 0 AND actual_bytes <= reserved_bytes),
    settlement_state TEXT NOT NULL COLLATE BINARY CHECK (typeof(settlement_state) = 'text' AND settlement_state IN ('active', 'settled', 'unknown')),
    updated_at INTEGER NOT NULL CHECK (typeof(updated_at) = 'integer' AND updated_at > 0),
    CHECK (CASE WHEN (settlement_state = 'active' AND actual_bytes = 0) OR settlement_state IN ('settled', 'unknown') THEN 1 ELSE 0 END = 1),
    FOREIGN KEY (traffic_attempt_id) REFERENCES traffic_attempts(id) ON UPDATE NO ACTION ON DELETE RESTRICT
)`,
			`CREATE INDEX transfer_buckets_period_idx ON transfer_buckets(period_start_utc, owner_user_id)`,
			`CREATE INDEX traffic_attempts_state_runtime_idx ON traffic_attempts(state, runtime_fencing_token, id)`,
			`CREATE INDEX traffic_attempts_resource_owner_idx ON traffic_attempts(resource_id, owner_user_id)`,
			`CREATE INDEX traffic_attempts_blob_owner_idx ON traffic_attempts(content_blob_id, owner_user_id)`,
			`CREATE INDEX traffic_attempts_runtime_idx ON traffic_attempts(runtime_instance_id, runtime_fencing_token)`,
			`CREATE INDEX traffic_attempt_reservations_period_idx ON traffic_attempt_reservations(period_start_utc, settlement_state, traffic_attempt_id)`,
		},
		mysql: []string{
			`CREATE TABLE transfer_buckets (
    owner_user_id BIGINT NOT NULL,
    period_start_utc BIGINT NOT NULL,
    period_end_utc BIGINT NOT NULL,
    policy_version BIGINT NOT NULL,
    limit_bytes BIGINT NOT NULL,
    committed_bytes BIGINT NOT NULL,
    reserved_bytes BIGINT NOT NULL,
    version BIGINT NOT NULL,
    PRIMARY KEY (owner_user_id, period_start_utc),
    KEY transfer_buckets_period_idx (period_start_utc, owner_user_id),
    CONSTRAINT transfer_buckets_owner_ck CHECK (owner_user_id > 0),
    CONSTRAINT transfer_buckets_period_ck CHECK (period_start_utc > 0 AND period_end_utc > period_start_utc),
    CONSTRAINT transfer_buckets_policy_ck CHECK (policy_version > 0),
    CONSTRAINT transfer_buckets_limit_ck CHECK (limit_bytes >= 0),
    CONSTRAINT transfer_buckets_committed_ck CHECK (committed_bytes >= 0),
    CONSTRAINT transfer_buckets_reserved_ck CHECK (reserved_bytes >= 0),
    CONSTRAINT transfer_buckets_version_ck CHECK (version > 0),
    CONSTRAINT transfer_buckets_balance_ck CHECK (limit_bytes = 0 OR (committed_bytes <= limit_bytes AND reserved_bytes <= limit_bytes - committed_bytes)),
    CONSTRAINT transfer_buckets_owner_fk FOREIGN KEY (owner_user_id) REFERENCES m1_users(id) ON UPDATE NO ACTION ON DELETE RESTRICT
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE traffic_attempts (
    id CHAR(43) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    share_transfer_attempt_id CHAR(43) CHARACTER SET ascii COLLATE ascii_bin NULL,
    source_type ENUM('share_download', 'share_thumbnail', 'publication_download', 'publication_thumbnail', 'authenticated_download') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    resource_id BIGINT NOT NULL,
    owner_user_id BIGINT NOT NULL,
    content_blob_id BIGINT NOT NULL,
    runtime_instance_id CHAR(43) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    runtime_fencing_token BIGINT NOT NULL,
    state ENUM('admitted', 'released_prewrite', 'write_intent', 'completed', 'interrupted', 'unknown') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    created_at BIGINT NOT NULL,
    write_intent_at BIGINT NULL,
    finalized_at BIGINT NULL,
    PRIMARY KEY (id),
    UNIQUE KEY traffic_attempts_share_attempt_uq (share_transfer_attempt_id),
    KEY traffic_attempts_state_runtime_idx (state, runtime_fencing_token, id),
    KEY traffic_attempts_resource_owner_idx (resource_id, owner_user_id),
    KEY traffic_attempts_blob_owner_idx (content_blob_id, owner_user_id),
    KEY traffic_attempts_runtime_idx (runtime_instance_id, runtime_fencing_token),
    CONSTRAINT traffic_attempts_id_ck CHECK (id REGEXP '^[A-Za-z0-9_-]{43}$'),
    CONSTRAINT traffic_attempts_share_id_ck CHECK (share_transfer_attempt_id IS NULL OR share_transfer_attempt_id REGEXP '^[A-Za-z0-9_-]{43}$'),
    CONSTRAINT traffic_attempts_resource_ck CHECK (resource_id > 0 AND owner_user_id > 0 AND content_blob_id > 0),
    CONSTRAINT traffic_attempts_runtime_ck CHECK (runtime_instance_id REGEXP '^[A-Za-z0-9_-]{43}$' AND runtime_fencing_token > 0),
    CONSTRAINT traffic_attempts_created_ck CHECK (created_at > 0),
    CONSTRAINT traffic_attempts_intent_ck CHECK (write_intent_at IS NULL OR write_intent_at >= created_at),
    CONSTRAINT traffic_attempts_finalized_ck CHECK (finalized_at IS NULL OR finalized_at >= created_at),
    CONSTRAINT traffic_attempts_source_ck CHECK (CASE WHEN (source_type = 'share_download' AND share_transfer_attempt_id = id) OR (source_type <> 'share_download' AND share_transfer_attempt_id IS NULL) THEN 1 ELSE 0 END = 1),
    CONSTRAINT traffic_attempts_state_ck CHECK (CASE WHEN (state = 'admitted' AND write_intent_at IS NULL AND finalized_at IS NULL) OR (state = 'released_prewrite' AND write_intent_at IS NULL AND finalized_at >= created_at) OR (state = 'write_intent' AND write_intent_at >= created_at AND finalized_at IS NULL) OR (state IN ('completed', 'interrupted', 'unknown') AND write_intent_at >= created_at AND finalized_at >= write_intent_at) THEN 1 ELSE 0 END = 1),
    CONSTRAINT traffic_attempts_share_fk FOREIGN KEY (share_transfer_attempt_id) REFERENCES m6_transfer_attempts(id) ON UPDATE NO ACTION ON DELETE RESTRICT,
    CONSTRAINT traffic_attempts_resource_fk FOREIGN KEY (resource_id, owner_user_id) REFERENCES m4_resources(id, owner_user_id) ON UPDATE NO ACTION ON DELETE RESTRICT,
    CONSTRAINT traffic_attempts_blob_fk FOREIGN KEY (content_blob_id, owner_user_id) REFERENCES m4_blobs(id, owner_user_id) ON UPDATE NO ACTION ON DELETE RESTRICT,
    CONSTRAINT traffic_attempts_runtime_fk FOREIGN KEY (runtime_instance_id, runtime_fencing_token) REFERENCES m6_runtime_instances(instance_id, fencing_token) ON UPDATE NO ACTION ON DELETE RESTRICT
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE traffic_attempt_reservations (
    traffic_attempt_id CHAR(43) CHARACTER SET ascii COLLATE ascii_bin NOT NULL PRIMARY KEY,
    period_start_utc BIGINT NOT NULL,
    reserved_bytes BIGINT NOT NULL,
    actual_bytes BIGINT NOT NULL DEFAULT 0,
    settlement_state ENUM('active', 'settled', 'unknown') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    updated_at BIGINT NOT NULL,
    KEY traffic_attempt_reservations_period_idx (period_start_utc, settlement_state, traffic_attempt_id),
    CONSTRAINT traffic_attempt_reservations_id_ck CHECK (traffic_attempt_id REGEXP '^[A-Za-z0-9_-]{43}$'),
    CONSTRAINT traffic_attempt_reservations_period_ck CHECK (period_start_utc > 0),
    CONSTRAINT traffic_attempt_reservations_bytes_ck CHECK (reserved_bytes >= 0 AND actual_bytes >= 0 AND actual_bytes <= reserved_bytes),
    CONSTRAINT traffic_attempt_reservations_updated_ck CHECK (updated_at > 0),
    CONSTRAINT traffic_attempt_reservations_state_ck CHECK (CASE WHEN (settlement_state = 'active' AND actual_bytes = 0) OR settlement_state IN ('settled', 'unknown') THEN 1 ELSE 0 END = 1),
    CONSTRAINT traffic_attempt_reservations_attempt_fk FOREIGN KEY (traffic_attempt_id) REFERENCES traffic_attempts(id) ON UPDATE NO ACTION ON DELETE RESTRICT
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
		},
	},
	{
		version: 13,
		name:    "p6_recycle_and_purge_jobs",
		sqlite: []string{
			`CREATE TABLE recycle_entries (
    resource_id INTEGER NOT NULL CHECK (typeof(resource_id) = 'integer' AND resource_id > 0) PRIMARY KEY,
    owner_user_id INTEGER NOT NULL CHECK (typeof(owner_user_id) = 'integer' AND owner_user_id > 0),
    recycled_at INTEGER NOT NULL CHECK (typeof(recycled_at) = 'integer' AND recycled_at > 0),
    purge_after INTEGER NOT NULL CHECK (typeof(purge_after) = 'integer' AND purge_after >= recycled_at),
    state TEXT NOT NULL COLLATE BINARY CHECK (typeof(state) = 'text' AND state IN ('recycled', 'restored', 'purge_pending', 'purged')),
    FOREIGN KEY (resource_id, owner_user_id) REFERENCES m4_resources(id, owner_user_id) ON UPDATE NO ACTION ON DELETE RESTRICT
)`,
			`CREATE TABLE purge_jobs (
    id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT CHECK (typeof(id) = 'integer' AND id > 0),
    resource_id INTEGER NOT NULL CHECK (typeof(resource_id) = 'integer' AND resource_id > 0),
    blob_id INTEGER NOT NULL UNIQUE CHECK (typeof(blob_id) = 'integer' AND blob_id > 0),
    state TEXT NOT NULL COLLATE BINARY CHECK (typeof(state) = 'text' AND state IN ('pending', 'claimed', 'purge_intent', 'purged', 'reconcile_required')),
    claim_id TEXT COLLATE BINARY,
    claim_expires_at INTEGER CHECK (claim_expires_at IS NULL OR (typeof(claim_expires_at) = 'integer' AND claim_expires_at > 0)),
    expected_storage_key TEXT NOT NULL COLLATE BINARY CHECK (typeof(expected_storage_key) = 'text' AND length(CAST(expected_storage_key AS BLOB)) = 64 AND expected_storage_key NOT GLOB '*[^ -~]*'),
    expected_artifact_id TEXT NOT NULL COLLATE BINARY CHECK (typeof(expected_artifact_id) = 'text' AND length(CAST(expected_artifact_id AS BLOB)) = 64 AND expected_artifact_id NOT GLOB '*[^ -~]*'),
    expected_artifact_identity TEXT NOT NULL COLLATE BINARY CHECK (typeof(expected_artifact_identity) = 'text' AND length(CAST(expected_artifact_identity AS BLOB)) = 48 AND expected_artifact_identity NOT GLOB '*[^ -~]*'),
    expected_size INTEGER NOT NULL CHECK (typeof(expected_size) = 'integer' AND expected_size >= 0),
    expected_sha256 BLOB NOT NULL CHECK (typeof(expected_sha256) = 'blob' AND length(expected_sha256) = 32),
    updated_at INTEGER NOT NULL CHECK (typeof(updated_at) = 'integer' AND updated_at > 0),
    FOREIGN KEY (resource_id) REFERENCES m4_resources(id) ON UPDATE NO ACTION ON DELETE RESTRICT,
    FOREIGN KEY (blob_id) REFERENCES m4_blobs(id) ON UPDATE NO ACTION ON DELETE RESTRICT
)`,
			`CREATE INDEX recycle_entries_state_purge_after_idx ON recycle_entries(state, purge_after, resource_id)`,
			`CREATE INDEX purge_jobs_state_claim_expires_idx ON purge_jobs(state, claim_expires_at, id)`,
			`INSERT INTO recycle_entries (resource_id, owner_user_id, recycled_at, purge_after, state)
SELECT r.id, r.owner_user_id, r.recycled_at, r.recycled_at + 2592000000000, 'recycled'
FROM m4_resources r JOIN m2_resources legacy ON legacy.id = r.id AND legacy.owner_id = r.owner_user_id
WHERE r.state = 'recycled' AND r.recycled_at IS NOT NULL AND legacy.status = 'deleted' AND legacy.deleted_at = r.recycled_at`,
			`INSERT INTO purge_jobs (resource_id, blob_id, state, expected_storage_key, expected_artifact_id, expected_artifact_identity, expected_size, expected_sha256, updated_at)
SELECT r.id, b.id, 'pending', b.storage_key, b.artifact_id, b.artifact_identity, b.size_bytes, b.sha256, r.recycled_at
FROM m4_resources r JOIN m4_blobs b ON b.id = r.blob_id AND b.owner_user_id = r.owner_user_id
JOIN recycle_entries e ON e.resource_id = r.id
WHERE r.state = 'recycled' AND b.state = 'accounted' AND b.id = r.id`,
		},
		mysql: []string{
			`CREATE TABLE recycle_entries (
    resource_id BIGINT NOT NULL PRIMARY KEY,
    owner_user_id BIGINT NOT NULL,
    recycled_at BIGINT NOT NULL,
    purge_after BIGINT NOT NULL,
    state ENUM('recycled', 'restored', 'purge_pending', 'purged') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    KEY recycle_entries_resource_owner_idx (resource_id, owner_user_id),
    KEY recycle_entries_state_purge_after_idx (state, purge_after, resource_id),
    CONSTRAINT recycle_entries_resource_id_ck CHECK (resource_id > 0),
    CONSTRAINT recycle_entries_owner_user_id_ck CHECK (owner_user_id > 0),
    CONSTRAINT recycle_entries_recycled_at_ck CHECK (recycled_at > 0),
    CONSTRAINT recycle_entries_purge_after_ck CHECK (purge_after >= recycled_at),
    CONSTRAINT recycle_entries_resource_owner_fk FOREIGN KEY (resource_id, owner_user_id) REFERENCES m4_resources(id, owner_user_id) ON UPDATE NO ACTION ON DELETE RESTRICT
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`CREATE TABLE purge_jobs (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    resource_id BIGINT NOT NULL,
    blob_id BIGINT NOT NULL,
    state ENUM('pending', 'claimed', 'purge_intent', 'purged', 'reconcile_required') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    claim_id TEXT NULL,
    claim_expires_at BIGINT NULL,
    expected_storage_key CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    expected_artifact_id CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    expected_artifact_identity CHAR(48) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    expected_size BIGINT NOT NULL,
    expected_sha256 BINARY(32) NOT NULL,
    updated_at BIGINT NOT NULL,
    UNIQUE KEY purge_jobs_blob_id_uq (blob_id),
    KEY purge_jobs_resource_id_idx (resource_id),
    KEY purge_jobs_state_claim_expires_idx (state, claim_expires_at, id),
    CONSTRAINT purge_jobs_resource_id_ck CHECK (resource_id > 0),
    CONSTRAINT purge_jobs_blob_id_ck CHECK (blob_id > 0),
    CONSTRAINT purge_jobs_claim_expires_at_ck CHECK (claim_expires_at IS NULL OR claim_expires_at > 0),
    CONSTRAINT purge_jobs_expected_storage_key_ck CHECK (CHAR_LENGTH(expected_storage_key) = 64),
    CONSTRAINT purge_jobs_expected_artifact_id_ck CHECK (CHAR_LENGTH(expected_artifact_id) = 64),
    CONSTRAINT purge_jobs_expected_artifact_identity_ck CHECK (CHAR_LENGTH(expected_artifact_identity) = 48),
    CONSTRAINT purge_jobs_expected_size_ck CHECK (expected_size >= 0),
    CONSTRAINT purge_jobs_expected_sha256_ck CHECK (OCTET_LENGTH(expected_sha256) = 32),
    CONSTRAINT purge_jobs_updated_at_ck CHECK (updated_at > 0),
    CONSTRAINT purge_jobs_resource_fk FOREIGN KEY (resource_id) REFERENCES m4_resources(id) ON UPDATE NO ACTION ON DELETE RESTRICT,
    CONSTRAINT purge_jobs_blob_fk FOREIGN KEY (blob_id) REFERENCES m4_blobs(id) ON UPDATE NO ACTION ON DELETE RESTRICT
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
			`INSERT INTO recycle_entries (resource_id, owner_user_id, recycled_at, purge_after, state)
SELECT r.id, r.owner_user_id, r.recycled_at, r.recycled_at + 2592000000000, 'recycled'
FROM m4_resources r JOIN m2_resources legacy ON legacy.id = r.id AND legacy.owner_id = r.owner_user_id
WHERE r.state = 'recycled' AND r.recycled_at IS NOT NULL AND legacy.status = 'deleted' AND legacy.deleted_at = r.recycled_at`,
			`INSERT INTO purge_jobs (resource_id, blob_id, state, expected_storage_key, expected_artifact_id, expected_artifact_identity, expected_size, expected_sha256, updated_at)
SELECT r.id, b.id, 'pending', b.storage_key, b.artifact_id, b.artifact_identity, b.size_bytes, b.sha256, r.recycled_at
FROM m4_resources r JOIN m4_blobs b ON b.id = r.blob_id AND b.owner_user_id = r.owner_user_id
JOIN recycle_entries e ON e.resource_id = r.id
WHERE r.state = 'recycled' AND b.state = 'accounted' AND b.id = r.id`,
		},
	},
	{
		version: 14,
		name:    "p7_resource_derivatives",
		sqlite: []string{
			`CREATE TABLE resource_derivatives (
    id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT CHECK (typeof(id) = 'integer' AND id > 0),
    resource_id INTEGER NOT NULL CHECK (typeof(resource_id) = 'integer' AND resource_id > 0),
    blob_id INTEGER NOT NULL UNIQUE CHECK (typeof(blob_id) = 'integer' AND blob_id > 0),
    kind TEXT NOT NULL COLLATE BINARY CHECK (typeof(kind) = 'text' AND kind = 'thumbnail'),
    generator_version INTEGER NOT NULL CHECK (typeof(generator_version) = 'integer' AND generator_version > 0),
    width INTEGER NOT NULL CHECK (typeof(width) = 'integer' AND width BETWEEN 1 AND 256),
    height INTEGER NOT NULL CHECK (typeof(height) = 'integer' AND height BETWEEN 1 AND 256),
    created_at INTEGER NOT NULL CHECK (typeof(created_at) = 'integer' AND created_at > 0),
    FOREIGN KEY (resource_id) REFERENCES m4_resources(id) ON UPDATE NO ACTION ON DELETE RESTRICT,
    FOREIGN KEY (blob_id) REFERENCES m4_blobs(id) ON UPDATE NO ACTION ON DELETE RESTRICT
)`,
			`CREATE UNIQUE INDEX resource_derivatives_resource_kind_generator_uq ON resource_derivatives(resource_id, kind, generator_version)`,
		},
		mysql: []string{
			`CREATE TABLE resource_derivatives (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    resource_id BIGINT NOT NULL,
    blob_id BIGINT NOT NULL,
    kind ENUM('thumbnail') CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    generator_version BIGINT NOT NULL,
    width BIGINT NOT NULL,
    height BIGINT NOT NULL,
    created_at BIGINT NOT NULL,
    UNIQUE KEY resource_derivatives_blob_id_uq (blob_id),
    UNIQUE KEY resource_derivatives_resource_kind_generator_uq (resource_id, kind, generator_version),
    CONSTRAINT resource_derivatives_resource_id_ck CHECK (resource_id > 0),
    CONSTRAINT resource_derivatives_blob_id_ck CHECK (blob_id > 0),
    CONSTRAINT resource_derivatives_generator_version_ck CHECK (generator_version > 0),
    CONSTRAINT resource_derivatives_width_ck CHECK (width BETWEEN 1 AND 256),
    CONSTRAINT resource_derivatives_height_ck CHECK (height BETWEEN 1 AND 256),
    CONSTRAINT resource_derivatives_created_at_ck CHECK (created_at > 0),
    CONSTRAINT resource_derivatives_resource_fk FOREIGN KEY (resource_id) REFERENCES m4_resources(id) ON UPDATE NO ACTION ON DELETE RESTRICT,
    CONSTRAINT resource_derivatives_blob_fk FOREIGN KEY (blob_id) REFERENCES m4_blobs(id) ON UPDATE NO ACTION ON DELETE RESTRICT
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`,
		},
	},
	{
		version: 15,
		name:    "p8_site_indexing_setting",
		sqlite: []string{`CREATE TABLE site_indexing_setting (
    id INTEGER NOT NULL PRIMARY KEY CHECK (typeof(id) = 'integer' AND id = 1),
    enabled INTEGER NOT NULL DEFAULT 0 CHECK (typeof(enabled) = 'integer' AND enabled IN (0, 1)),
    version INTEGER NOT NULL DEFAULT 1 CHECK (typeof(version) = 'integer' AND version > 0)
)`, `INSERT INTO site_indexing_setting (id, enabled, version) VALUES (1, 0, 1)`},
		mysql: []string{`CREATE TABLE site_indexing_setting (
    id BIGINT NOT NULL PRIMARY KEY,
    enabled TINYINT UNSIGNED NOT NULL DEFAULT 0,
    version BIGINT NOT NULL DEFAULT 1,
    CONSTRAINT site_indexing_setting_id_ck CHECK (id = 1),
    CONSTRAINT site_indexing_setting_enabled_ck CHECK (enabled IN (0, 1)),
    CONSTRAINT site_indexing_setting_version_ck CHECK (version > 0)
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`, `INSERT INTO site_indexing_setting (id, enabled, version) VALUES (1, 0, 1)`},
	},
}
