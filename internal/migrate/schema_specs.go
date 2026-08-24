package migrate

type mysqlColumnSpec struct {
	name, columnType, defaultValue, extra, charset, collation string
	nullable, hasDefault                                      bool
}

func mysqlColumn(name, columnType string, nullable bool) mysqlColumnSpec {
	spec := mysqlColumnSpec{name: name, columnType: columnType, nullable: nullable}
	if columnType == "text" || len(columnType) >= 5 && columnType[:5] == "char(" || len(columnType) >= 8 && columnType[:8] == "varchar(" {
		spec.charset, spec.collation = "utf8mb4", "utf8mb4_bin"
	}
	return spec
}

func mysqlDefaultColumn(name, columnType, value string) mysqlColumnSpec {
	spec := mysqlColumn(name, columnType, false)
	spec.defaultValue, spec.hasDefault = value, true
	return spec
}

func mysqlIdentityColumn(name string) mysqlColumnSpec {
	spec := mysqlColumn(name, "bigint", false)
	spec.extra = "auto_increment"
	return spec
}

func mysqlASCIIColumn(name, columnType string) mysqlColumnSpec {
	spec := mysqlColumn(name, columnType, false)
	spec.charset, spec.collation = "ascii", "ascii_bin"
	return spec
}

func mysqlDefaultASCIIColumn(name, columnType, value string) mysqlColumnSpec {
	spec := mysqlASCIIColumn(name, columnType)
	spec.defaultValue, spec.hasDefault = value, true
	return spec
}

func mysqlNullableASCIIColumn(name, columnType string) mysqlColumnSpec {
	spec := mysqlASCIIColumn(name, columnType)
	spec.nullable = true
	return spec
}

var expectedMySQLColumns = map[string][]mysqlColumnSpec{
	"schema_migrations": {
		mysqlColumn("version", "bigint", false), mysqlColumn("name", "varchar(255)", false),
		mysqlColumn("checksum", "char(64)", false), mysqlColumn("dirty", "tinyint unsigned", false), mysqlColumn("applied_at", "bigint", false),
	},
	"m1_install_state": {
		mysqlDefaultASCIIColumn("id", "enum('1')", "1"), mysqlColumn("installed_at", "bigint", true), mysqlDefaultColumn("global_epoch", "bigint", "0"),
		mysqlColumn("created_at", "bigint", false), mysqlColumn("updated_at", "bigint", false),
	},
	"m1_http_listener_control": {
		mysqlDefaultASCIIColumn("id", "enum('1')", "1"), mysqlDefaultASCIIColumn("contract_version", "enum('1')", "1"),
		mysqlColumn("operator_binding", "varbinary(32)", false), mysqlASCIIColumn("desired_state", "enum('enabled','disabled')"), mysqlColumn("state_version", "bigint", false),
		mysqlColumn("projection_binding", "varbinary(32)", false), mysqlColumn("updated_at", "bigint", false),
	},
	"m1_users": {
		mysqlIdentityColumn("id"), mysqlColumn("username", "varchar(191)", false), mysqlColumn("password_hash", "varbinary(255)", false),
		mysqlDefaultASCIIColumn("reset_required", "enum('0','1')", "0"), mysqlDefaultASCIIColumn("role", "enum('user','admin')", "user"), mysqlDefaultASCIIColumn("status", "enum('disabled','active')", "disabled"),
		mysqlDefaultColumn("auth_version", "bigint", "1"), mysqlColumn("created_at", "bigint", false), mysqlColumn("updated_at", "bigint", false),
	},
	"m1_sessions": {
		mysqlIdentityColumn("id"), mysqlColumn("lookup_id", "varbinary(64)", false), mysqlColumn("secret_hmac", "varbinary(64)", false),
		mysqlColumn("csrf_hmac", "varbinary(64)", false), mysqlColumn("user_id", "bigint", true), mysqlColumn("idle_expires_at", "bigint", false),
		mysqlColumn("absolute_expires_at", "bigint", false), mysqlColumn("last_seen_at", "bigint", false), mysqlColumn("revoked_at", "bigint", true),
		mysqlColumn("auth_version", "bigint", false), mysqlColumn("global_epoch", "bigint", false), mysqlColumn("created_at", "bigint", false),
	},
	"m1_api_tokens": {
		mysqlIdentityColumn("id"), mysqlColumn("lookup_id", "varbinary(64)", false), mysqlColumn("secret_hmac", "varbinary(64)", false),
		mysqlColumn("key_id", "varchar(191)", false), mysqlColumn("user_id", "bigint", false), mysqlColumn("auth_version", "bigint", false),
		mysqlColumn("name", "varchar(255)", false), mysqlColumn("scopes", "text", false), mysqlColumn("expires_at", "bigint", false),
		mysqlColumn("revoked_at", "bigint", true), mysqlColumn("last_used_at", "bigint", true), mysqlColumn("created_at", "bigint", false),
	},
	"m1_audit_head": {
		mysqlDefaultASCIIColumn("id", "enum('1')", "1"), mysqlColumn("last_event_id", "bigint", false), mysqlColumn("last_event_hash", "varbinary(64)", false),
		mysqlColumn("anchor_hmac", "varbinary(64)", false), mysqlColumn("updated_at", "bigint", false),
	},
	"m1_audit_events": {
		mysqlIdentityColumn("event_id"), mysqlColumn("occurred_at", "bigint", false), mysqlColumn("actor_user_id", "bigint", true),
		mysqlASCIIColumn("auth_method", "varchar(64)"), mysqlASCIIColumn("target_type", "varchar(191)"), mysqlNullableASCIIColumn("target_id", "varchar(255)"),
		mysqlASCIIColumn("action", "varchar(191)"), mysqlASCIIColumn("result", "varchar(64)"), mysqlColumn("reason", "varchar(255)", true),
		mysqlColumn("request_id", "varchar(191)", false), mysqlColumn("source_channel", "varchar(64)", false), mysqlColumn("before_json", "text", true),
		mysqlColumn("after_json", "text", true), mysqlColumn("previous_hash", "varbinary(64)", false), mysqlColumn("event_hash", "varbinary(64)", false),
	},
	"m1_upload_intakes": {
		mysqlIdentityColumn("id"), mysqlColumn("lookup_id", "varbinary(64)", false), mysqlColumn("user_id", "bigint", true),
		mysqlColumn("original_filename", "varchar(1024)", false), mysqlASCIIColumn("storage_key", "char(64)"), mysqlASCIIColumn("artifact_id", "char(64)"),
		mysqlColumn("content_type", "varchar(255)", false), mysqlColumn("expected_size", "bigint unsigned", false), mysqlDefaultColumn("received_size", "bigint unsigned", "0"),
		mysqlColumn("content_sha256", "varbinary(64)", true), mysqlDefaultASCIIColumn("status", "enum('failed','reserved','staged')", "failed"), mysqlColumn("expires_at", "bigint", true),
		mysqlColumn("created_at", "bigint", false), mysqlColumn("updated_at", "bigint", false), mysqlDefaultASCIIColumn("artifact_expected", "enum('0','1')", "0"), mysqlNullableASCIIColumn("artifact_identity", "char(48)"),
	},
	"m1_quota_reservations": {
		mysqlIdentityColumn("id"), mysqlColumn("intake_id", "bigint", false), mysqlColumn("user_id", "bigint", true),
		mysqlColumn("reserved_bytes", "bigint unsigned", false), mysqlColumn("expires_at", "bigint", false), mysqlColumn("released_at", "bigint", true),
		mysqlColumn("created_at", "bigint", false),
	},
	"m2_resources": {
		mysqlColumn("id", "bigint", false), mysqlColumn("owner_id", "bigint", false), mysqlASCIIColumn("status", "enum('active','deleted')"),
		mysqlColumn("deleted_at", "bigint", true), mysqlColumn("created_at", "bigint", false), mysqlColumn("updated_at", "bigint", false),
	},
	"m2_resource_projection_versions": {
		mysqlColumn("resource_id", "bigint", false), mysqlColumn("binding_version", "bigint", false),
	},
	"m2_resource_shares": {
		mysqlIdentityColumn("id"), mysqlColumn("resource_id", "bigint", false), mysqlColumn("creator_user_id", "bigint", false),
		mysqlColumn("token_hmac", "binary(32)", false), mysqlASCIIColumn("key_id", "varchar(64)"), mysqlColumn("expires_at", "bigint", true),
		mysqlColumn("revoked_at", "bigint", true), mysqlColumn("created_at", "bigint", false), mysqlColumn("updated_at", "bigint", false),
	},
}

var expectedMySQLChecks = map[string]map[string][]string{
	"m1_http_listener_control": {
		"m1_http_listener_control_operator_binding_ck":   {`OCTET_LENGTH(operator_binding) = 32`, `LENGTH(operator_binding) = 32`},
		"m1_http_listener_control_state_version_ck":      {`state_version > 0`},
		"m1_http_listener_control_projection_binding_ck": {`OCTET_LENGTH(projection_binding) = 32`, `LENGTH(projection_binding) = 32`},
		"m1_http_listener_control_updated_at_ck":         {`updated_at > 0`},
	},
	"m2_resources": {
		"m2_resources_state_ck": {
			`(status = 'active' AND deleted_at IS NULL) OR (status = 'deleted' AND deleted_at IS NOT NULL)`,
			`((status = 'active') AND (deleted_at IS NULL)) OR ((status = 'deleted') AND (deleted_at IS NOT NULL))`,
		},
	},
	"m2_resource_projection_versions": {
		"m2_resource_projection_versions_binding_ck": {`binding_version = 1`},
	},
	"m2_resource_shares": {
		"m2_resource_shares_key_id_ck": {`CHAR_LENGTH(key_id) BETWEEN 1 AND 64`},
	},
}

type indexSpec struct {
	name    string
	unique  bool
	columns []string
}

var expectedMySQLIndexes = map[string][]indexSpec{
	"schema_migrations":               {{name: "PRIMARY", unique: true, columns: []string{"version"}}},
	"m1_install_state":                {{name: "PRIMARY", unique: true, columns: []string{"id"}}},
	"m1_http_listener_control":        {{name: "PRIMARY", unique: true, columns: []string{"id"}}},
	"m1_users":                        {{name: "PRIMARY", unique: true, columns: []string{"id"}}, {name: "m1_users_username_uq", unique: true, columns: []string{"username"}}},
	"m1_sessions":                     {{name: "PRIMARY", unique: true, columns: []string{"id"}}, {name: "m1_sessions_lookup_id_uq", unique: true, columns: []string{"lookup_id"}}, {name: "m1_sessions_user_id_idx", columns: []string{"user_id"}}, {name: "m1_sessions_expiry_idx", columns: []string{"idle_expires_at", "absolute_expires_at"}}},
	"m1_api_tokens":                   {{name: "PRIMARY", unique: true, columns: []string{"id"}}, {name: "m1_api_tokens_lookup_id_uq", unique: true, columns: []string{"lookup_id"}}, {name: "m1_api_tokens_user_id_idx", columns: []string{"user_id"}}, {name: "m1_api_tokens_expires_at_idx", columns: []string{"expires_at"}}},
	"m1_audit_head":                   {{name: "PRIMARY", unique: true, columns: []string{"id"}}},
	"m1_audit_events":                 {{name: "PRIMARY", unique: true, columns: []string{"event_id"}}, {name: "m1_audit_events_hash_uq", unique: true, columns: []string{"event_hash"}}, {name: "m1_audit_events_actor_idx", columns: []string{"actor_user_id"}}, {name: "m1_audit_events_occurred_at_idx", columns: []string{"occurred_at"}}, {name: "m1_audit_events_recovery_idx", columns: []string{"target_type", "target_id", "action", "result"}}},
	"m1_upload_intakes":               {{name: "PRIMARY", unique: true, columns: []string{"id"}}, {name: "m1_upload_intakes_lookup_id_uq", unique: true, columns: []string{"lookup_id"}}, {name: "m1_upload_intakes_storage_key_uq", unique: true, columns: []string{"storage_key"}}, {name: "m1_upload_intakes_artifact_id_uq", unique: true, columns: []string{"artifact_id"}}, {name: "m1_upload_intakes_user_id_idx", columns: []string{"user_id"}}, {name: "m1_upload_intakes_status_expiry_idx", columns: []string{"status", "expires_at"}}},
	"m1_quota_reservations":           {{name: "PRIMARY", unique: true, columns: []string{"id"}}, {name: "m1_quota_reservations_intake_uq", unique: true, columns: []string{"intake_id"}}, {name: "m1_quota_reservations_user_id_idx", columns: []string{"user_id"}}, {name: "m1_quota_reservations_expiry_idx", columns: []string{"expires_at", "released_at"}}},
	"m2_resources":                    {{name: "PRIMARY", unique: true, columns: []string{"id"}}, {name: "m2_resources_owner_status_id_idx", columns: []string{"owner_id", "status", "id"}}, {name: "m2_resources_status_id_idx", columns: []string{"status", "id"}}},
	"m2_resource_projection_versions": {{name: "PRIMARY", unique: true, columns: []string{"resource_id"}}},
	"m2_resource_shares":              {{name: "PRIMARY", unique: true, columns: []string{"id"}}, {name: "m2_resource_shares_token_hmac_uq", unique: true, columns: []string{"token_hmac"}}, {name: "m2_resource_shares_resource_id_idx", columns: []string{"resource_id", "id"}}, {name: "m2_resource_shares_creator_id_idx", columns: []string{"creator_user_id", "id"}}, {name: "m2_resource_shares_expiry_revoked_idx", columns: []string{"expires_at", "revoked_at"}}},
}

var expectedSQLiteIndexes = map[string][]indexSpec{
	"schema_migrations":               {},
	"schema_migration_lock":           {},
	"m1_install_state":                {},
	"m1_http_listener_control":        {},
	"m1_users":                        {{unique: true, columns: []string{"username"}}},
	"m1_sessions":                     {{unique: true, columns: []string{"lookup_id"}}, {name: "m1_sessions_user_id_idx", columns: []string{"user_id"}}, {name: "m1_sessions_expiry_idx", columns: []string{"idle_expires_at", "absolute_expires_at"}}},
	"m1_api_tokens":                   {{unique: true, columns: []string{"lookup_id"}}, {name: "m1_api_tokens_user_id_idx", columns: []string{"user_id"}}, {name: "m1_api_tokens_expires_at_idx", columns: []string{"expires_at"}}},
	"m1_audit_head":                   {},
	"m1_audit_events":                 {{unique: true, columns: []string{"event_hash"}}, {name: "m1_audit_events_actor_idx", columns: []string{"actor_user_id"}}, {name: "m1_audit_events_occurred_at_idx", columns: []string{"occurred_at"}}, {name: "m1_audit_events_recovery_idx", columns: []string{"target_type", "target_id", "action", "result"}}},
	"m1_upload_intakes":               {{unique: true, columns: []string{"lookup_id"}}, {unique: true, columns: []string{"storage_key"}}, {unique: true, columns: []string{"artifact_id"}}, {name: "m1_upload_intakes_user_id_idx", columns: []string{"user_id"}}, {name: "m1_upload_intakes_status_expiry_idx", columns: []string{"status", "expires_at"}}},
	"m1_quota_reservations":           {{unique: true, columns: []string{"intake_id"}}, {name: "m1_quota_reservations_user_id_idx", columns: []string{"user_id"}}, {name: "m1_quota_reservations_expiry_idx", columns: []string{"expires_at", "released_at"}}},
	"m2_resources":                    {{name: "m2_resources_owner_status_id_idx", columns: []string{"owner_id", "status", "id"}}, {name: "m2_resources_status_id_idx", columns: []string{"status", "id"}}},
	"m2_resource_projection_versions": {},
	"m2_resource_shares":              {{unique: true, columns: []string{"token_hmac"}}, {name: "m2_resource_shares_resource_id_idx", columns: []string{"resource_id", "id"}}, {name: "m2_resource_shares_creator_id_idx", columns: []string{"creator_user_id", "id"}}, {name: "m2_resource_shares_expiry_revoked_idx", columns: []string{"expires_at", "revoked_at"}}},
}
