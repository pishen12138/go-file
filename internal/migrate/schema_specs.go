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

func mysqlExpressionDefaultColumn(name, columnType, value string) mysqlColumnSpec {
	spec := mysqlDefaultColumn(name, columnType, value)
	spec.extra = "default_generated"
	return spec
}

func mysqlIdentityColumn(name string) mysqlColumnSpec {
	spec := mysqlColumn(name, "bigint", false)
	spec.extra = "auto_increment"
	return spec
}

func mysqlUnsignedIdentityColumn(name string) mysqlColumnSpec {
	spec := mysqlColumn(name, "bigint unsigned", false)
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
	"m3_groups": {
		mysqlIdentityColumn("id"), mysqlNullableASCIIColumn("system_key", "enum('default_admin','default_user')"), mysqlColumn("name", "varchar(255)", false),
		mysqlASCIIColumn("status", "enum('active','disabled')"), mysqlColumn("policy_version", "bigint", false), mysqlASCIIColumn("can_login", "enum('0','1')"),
		mysqlASCIIColumn("can_upload_web", "enum('0','1')"), mysqlASCIIColumn("can_upload_api", "enum('0','1')"), mysqlASCIIColumn("can_publish_public", "enum('0','1')"),
		mysqlASCIIColumn("can_create_private_share", "enum('0','1')"), mysqlASCIIColumn("can_share_folder", "enum('0','1')"), mysqlASCIIColumn("can_create_api_token", "enum('0','1')"),
		mysqlColumn("storage_quota_bytes", "bigint", false), mysqlColumn("max_file_size_bytes", "bigint", false), mysqlColumn("max_file_count", "bigint", false),
		mysqlColumn("monthly_egress_bytes", "bigint", false), mysqlColumn("download_bandwidth_bps", "bigint", false), mysqlColumn("max_share_lifetime_seconds", "bigint", false),
		mysqlColumn("max_share_downloads", "bigint", false), mysqlColumn("created_at", "bigint", false), mysqlColumn("updated_at", "bigint", false),
	},
	"m3_user_group_memberships": {
		mysqlColumn("user_id", "bigint", false), mysqlColumn("group_id", "bigint", false), mysqlColumn("created_at", "bigint", false), mysqlColumn("updated_at", "bigint", false),
	},
	"m3_user_policy_overrides": {
		mysqlColumn("user_id", "bigint", false), mysqlColumn("policy_version", "bigint", false), mysqlNullableASCIIColumn("can_login", "enum('0','1')"),
		mysqlNullableASCIIColumn("can_upload_web", "enum('0','1')"), mysqlNullableASCIIColumn("can_upload_api", "enum('0','1')"), mysqlNullableASCIIColumn("can_publish_public", "enum('0','1')"),
		mysqlNullableASCIIColumn("can_create_private_share", "enum('0','1')"), mysqlNullableASCIIColumn("can_share_folder", "enum('0','1')"), mysqlNullableASCIIColumn("can_create_api_token", "enum('0','1')"),
		mysqlColumn("storage_quota_bytes", "bigint", true), mysqlColumn("max_file_size_bytes", "bigint", true), mysqlColumn("max_file_count", "bigint", true),
		mysqlColumn("monthly_egress_bytes", "bigint", true), mysqlColumn("download_bandwidth_bps", "bigint", true), mysqlColumn("max_share_lifetime_seconds", "bigint", true),
		mysqlColumn("max_share_downloads", "bigint", true), mysqlColumn("created_at", "bigint", false), mysqlColumn("updated_at", "bigint", false),
	},
	"m3_api_tokens": {
		mysqlIdentityColumn("id"), mysqlColumn("lookup_id", "varbinary(16)", false), mysqlColumn("secret_hmac", "varbinary(32)", false), mysqlASCIIColumn("key_id", "varchar(64)"),
		mysqlColumn("user_id", "bigint", false), mysqlColumn("auth_version", "bigint", false), mysqlColumn("name", "varchar(255)", false),
		mysqlColumn("expires_at", "bigint", false), mysqlColumn("revoked_at", "bigint", true), mysqlColumn("last_used_at", "bigint", true), mysqlColumn("created_at", "bigint", false),
	},
	"m3_api_token_scopes": {
		mysqlColumn("token_id", "bigint", false), mysqlASCIIColumn("scope", "enum('upload:file','upload:image','publish:public')"),
	},
	"m3_api_token_authority": {
		mysqlDefaultASCIIColumn("id", "enum('1')", "1"), mysqlDefaultASCIIColumn("contract_version", "enum('1')", "1"), mysqlASCIIColumn("legacy_v1_state", "enum('disabled')"),
		mysqlASCIIColumn("v2_state", "enum('enabled')"), mysqlColumn("cutover_event_id", "bigint", false), mysqlASCIIColumn("legacy_inventory_digest", "char(64)"),
		mysqlColumn("projection_binding", "varbinary(32)", false), mysqlColumn("updated_at", "bigint", false),
	},
	"m4_folders": {
		mysqlIdentityColumn("id"), mysqlColumn("owner_user_id", "bigint", false), mysqlColumn("parent_folder_id", "bigint", true), mysqlColumn("root_owner_user_id", "bigint", true),
		mysqlColumn("name", "varchar(255)", true), mysqlColumn("active_name", "varchar(255)", true), mysqlASCIIColumn("status", "enum('active','recycled')"),
		mysqlColumn("created_at", "bigint", false), mysqlColumn("updated_at", "bigint", false), mysqlColumn("recycled_at", "bigint", true),
	},
	"m4_blobs": {
		mysqlColumn("id", "bigint", false), mysqlColumn("owner_user_id", "bigint", false), mysqlColumn("source_intake_id", "bigint", false),
		mysqlASCIIColumn("storage_key", "char(64)"), mysqlASCIIColumn("artifact_id", "char(64)"), mysqlASCIIColumn("artifact_identity", "char(48)"),
		mysqlColumn("size_bytes", "bigint", false), mysqlColumn("sha256", "binary(32)", false), mysqlColumn("declared_mime", "varchar(255)", false),
		mysqlColumn("detected_mime", "varchar(255)", true), mysqlASCIIColumn("state", "enum('accounted','quarantined','purged')"), mysqlColumn("created_at", "bigint", false),
	},
	"m4_resources": {
		mysqlColumn("id", "bigint", false), mysqlColumn("legacy_m2_resource_id", "bigint", false), mysqlColumn("owner_user_id", "bigint", false),
		mysqlColumn("folder_id", "bigint", false), mysqlColumn("blob_id", "bigint", false), mysqlColumn("name", "varchar(1024)", false),
		mysqlDefaultColumn("title", "varchar(255)", ""), mysqlExpressionDefaultColumn("description", "text", `_utf8mb4\'\'`), mysqlASCIIColumn("kind", "enum('file','text')"),
		mysqlASCIIColumn("state", "enum('active','recycled')"), mysqlColumn("created_at", "bigint", false), mysqlColumn("updated_at", "bigint", false), mysqlColumn("recycled_at", "bigint", true),
	},
	"m4_tags": {
		mysqlIdentityColumn("id"), mysqlColumn("owner_user_id", "bigint", false), mysqlColumn("name", "varchar(255)", false),
		mysqlColumn("created_at", "bigint", false), mysqlColumn("updated_at", "bigint", false),
	},
	"m4_resource_tags": {
		mysqlColumn("resource_id", "bigint", false), mysqlColumn("tag_id", "bigint", false), mysqlColumn("owner_user_id", "bigint", false), mysqlColumn("created_at", "bigint", false),
	},
	"m4_content_authority": {
		mysqlDefaultASCIIColumn("id", "enum('1')", "1"), mysqlDefaultASCIIColumn("contract_version", "enum('1')", "1"), mysqlASCIIColumn("legacy_m2_state", "enum('projection_only')"),
		mysqlASCIIColumn("v2_state", "enum('enabled')"), mysqlColumn("cutover_event_id", "bigint", false), mysqlASCIIColumn("legacy_inventory_digest", "char(64)"),
		mysqlColumn("projection_binding", "varbinary(32)", false), mysqlColumn("updated_at", "bigint", false),
	},
	"m5_publications": {
		mysqlUnsignedIdentityColumn("id"), mysqlColumn("resource_id", "bigint", false), mysqlColumn("owner_user_id", "bigint", false), mysqlColumn("publisher_user_id", "bigint", false),
		mysqlASCIIColumn("public_id", "char(43)"), mysqlASCIIColumn("state", "enum('active','unpublished','hidden','revoked')"), mysqlColumn("published_at", "bigint", false),
		mysqlColumn("unpublished_at", "bigint", true), mysqlColumn("hidden_at", "bigint", true), mysqlColumn("revoked_at", "bigint", true), mysqlColumn("updated_at", "bigint", false),
	},
	"m5_publication_public_ids": {
		mysqlASCIIColumn("public_id", "char(43)"), mysqlColumn("publication_id", "bigint unsigned", false), mysqlColumn("issued_at", "bigint", false), mysqlColumn("superseded_at", "bigint", true),
	},
	"m5_publication_heads": {
		mysqlColumn("resource_id", "bigint", false), mysqlColumn("publication_id", "bigint unsigned", false), mysqlColumn("updated_at", "bigint", false),
	},
	"m5_publication_blocks": {
		mysqlColumn("resource_id", "bigint", false), mysqlColumn("blocked_by_user_id", "bigint", false), mysqlColumn("reason", "varchar(1024)", false),
		mysqlColumn("blocked_at", "bigint", false), mysqlColumn("cleared_by_user_id", "bigint", true), mysqlColumn("cleared_at", "bigint", true), mysqlColumn("updated_at", "bigint", false),
	},
	"m5_publication_counters": {
		mysqlColumn("publication_id", "bigint unsigned", false), mysqlColumn("view_count", "bigint", false), mysqlColumn("download_count", "bigint", false), mysqlColumn("updated_at", "bigint", false),
	},
	"m5_publication_access_events": {
		mysqlASCIIColumn("event_id", "char(43)"), mysqlColumn("publication_id", "bigint unsigned", false), mysqlASCIIColumn("kind", "enum('view','download')"), mysqlColumn("occurred_at", "bigint", false),
	},
	"m6_shares": {
		mysqlIdentityColumn("id"), mysqlColumn("owner_user_id", "bigint", false), mysqlColumn("creator_user_id", "bigint", false), mysqlASCIIColumn("target_type", "enum('resource','folder')"),
		mysqlColumn("resource_id", "bigint", true), mysqlColumn("folder_id", "bigint", true), mysqlColumn("token_hmac", "binary(32)", false), mysqlASCIIColumn("key_id", "varchar(64)"),
		mysqlColumn("sharer_display_name_snapshot", "varchar(191)", false), mysqlColumn("expires_at", "bigint", false), mysqlColumn("revoked_at", "bigint", true), mysqlNullableASCIIColumn("revocation_cause", "enum('owner','account_disable','resource_recycle','restore')"),
		mysqlColumn("version", "bigint", false), mysqlColumn("created_at", "bigint", false), mysqlColumn("updated_at", "bigint", false),
	},
	"m6_share_download_policies": {
		mysqlColumn("share_id", "bigint", false), mysqlColumn("max_downloads", "bigint", true), mysqlColumn("consumed_downloads", "bigint", false),
		mysqlColumn("reserved_downloads", "bigint", false), mysqlColumn("version", "bigint", false), mysqlColumn("updated_at", "bigint", false),
	},
	"m6_share_counters": {
		mysqlColumn("share_id", "bigint", false), mysqlColumn("page_view_count", "bigint", false), mysqlColumn("download_count", "bigint", false), mysqlColumn("updated_at", "bigint", false),
	},
	"m6_runtime_instances": {
		mysqlIdentityColumn("fencing_token"), mysqlASCIIColumn("instance_id", "char(43)"), mysqlNullableASCIIColumn("current_marker", "enum('1')"), mysqlASCIIColumn("state", "enum('active','released','expired')"),
		mysqlColumn("started_at", "bigint", false), mysqlColumn("heartbeat_at", "bigint", false), mysqlColumn("lease_expires_at", "bigint", false), mysqlColumn("stopped_at", "bigint", true), mysqlColumn("updated_at", "bigint", false),
	},
	"m6_transfer_attempts": {
		mysqlASCIIColumn("id", "char(43)"), mysqlColumn("share_id", "bigint", false), mysqlColumn("resource_id", "bigint", false), mysqlColumn("owner_user_id", "bigint", false),
		mysqlColumn("blob_id", "bigint", false), mysqlColumn("response_size_bytes", "bigint", false), mysqlColumn("blob_sha256", "binary(32)", false), mysqlASCIIColumn("artifact_identity", "char(48)"),
		mysqlColumn("admitted_share_version", "bigint", false), mysqlASCIIColumn("runtime_instance_id", "char(43)"), mysqlColumn("runtime_fencing_token", "bigint", false), mysqlASCIIColumn("state", "enum('admitted','released_prewrite','write_intent','completed','interrupted','unknown')"),
		mysqlColumn("state_version", "bigint", false), mysqlColumn("admission_expires_at", "bigint", false), mysqlColumn("write_intent_at", "bigint", true), mysqlColumn("created_at", "bigint", false),
		mysqlColumn("finalized_at", "bigint", true), mysqlColumn("updated_at", "bigint", false),
	},
	"m6_share_access_events": {
		mysqlASCIIColumn("event_id", "char(43)"), mysqlColumn("share_id", "bigint", false), mysqlNullableASCIIColumn("transfer_attempt_id", "char(43)"),
		mysqlASCIIColumn("kind", "enum('page_view','download')"), mysqlColumn("occurred_at", "bigint", false),
	},
	"m6_share_authority": {
		mysqlDefaultASCIIColumn("id", "enum('1')", "1"), mysqlDefaultASCIIColumn("contract_version", "enum('1')", "1"), mysqlASCIIColumn("legacy_m2_state", "enum('disabled')"),
		mysqlASCIIColumn("v2_state", "enum('enabled')"), mysqlColumn("cutover_event_id", "bigint", false), mysqlColumn("legacy_share_id_cutoff", "bigint", false),
		mysqlASCIIColumn("legacy_inventory_digest", "char(64)"), mysqlColumn("projection_binding", "binary(32)", false), mysqlColumn("updated_at", "bigint", false),
	},
	"storage_quota_accounts": {
		mysqlColumn("user_id", "bigint", false), mysqlColumn("policy_version", "bigint", false), mysqlColumn("limit_bytes", "bigint", false), mysqlColumn("limit_count", "bigint", false),
		mysqlColumn("committed_bytes", "bigint", false), mysqlColumn("reserved_bytes", "bigint", false), mysqlColumn("committed_count", "bigint", false), mysqlColumn("reserved_count", "bigint", false), mysqlColumn("version", "bigint", false), mysqlColumn("updated_at", "bigint", false),
	},
	"storage_quota_reservations": {
		mysqlIdentityColumn("id"), mysqlColumn("user_id", "bigint", false), mysqlASCIIColumn("purpose", "enum('upload','derivative')"), mysqlColumn("subject_id", "bigint", false), mysqlColumn("reserved_bytes", "bigint", false), mysqlColumn("reserved_count", "bigint", false), mysqlASCIIColumn("state", "enum('active','committed','released','unknown')"), mysqlColumn("expires_at", "bigint", false), mysqlColumn("finalized_at", "bigint", true),
	},
	"storage_quota_objects": {
		mysqlIdentityColumn("id"), mysqlColumn("user_id", "bigint", false), mysqlASCIIColumn("target_type", "enum('resource','derivative')"), mysqlColumn("target_id", "bigint", false), mysqlColumn("charged_bytes", "bigint", false), mysqlColumn("charged_count", "bigint", false), mysqlASCIIColumn("state", "enum('accounted','released')"), mysqlColumn("accounted_at", "bigint", false), mysqlColumn("released_at", "bigint", true),
	},
	"transfer_buckets": {
		mysqlColumn("owner_user_id", "bigint", false), mysqlColumn("period_start_utc", "bigint", false), mysqlColumn("period_end_utc", "bigint", false), mysqlColumn("policy_version", "bigint", false), mysqlColumn("limit_bytes", "bigint", false), mysqlColumn("committed_bytes", "bigint", false), mysqlColumn("reserved_bytes", "bigint", false), mysqlColumn("version", "bigint", false),
	},
	"traffic_attempts": {
		mysqlASCIIColumn("id", "char(43)"), mysqlNullableASCIIColumn("share_transfer_attempt_id", "char(43)"), mysqlASCIIColumn("source_type", "enum('share_download','share_thumbnail','publication_download','publication_thumbnail','authenticated_download')"), mysqlColumn("resource_id", "bigint", false), mysqlColumn("owner_user_id", "bigint", false), mysqlColumn("content_blob_id", "bigint", false), mysqlASCIIColumn("runtime_instance_id", "char(43)"), mysqlColumn("runtime_fencing_token", "bigint", false), mysqlASCIIColumn("state", "enum('admitted','released_prewrite','write_intent','completed','interrupted','unknown')"), mysqlColumn("created_at", "bigint", false), mysqlColumn("write_intent_at", "bigint", true), mysqlColumn("finalized_at", "bigint", true),
	},
	"traffic_attempt_reservations": {
		mysqlASCIIColumn("traffic_attempt_id", "char(43)"), mysqlColumn("period_start_utc", "bigint", false), mysqlColumn("reserved_bytes", "bigint", false), mysqlDefaultColumn("actual_bytes", "bigint", "0"), mysqlASCIIColumn("settlement_state", "enum('active','settled','unknown')"), mysqlColumn("updated_at", "bigint", false),
	},
	"recycle_entries": {
		mysqlColumn("resource_id", "bigint", false), mysqlColumn("owner_user_id", "bigint", false), mysqlColumn("recycled_at", "bigint", false), mysqlColumn("purge_after", "bigint", false), mysqlASCIIColumn("state", "enum('recycled','restored','purge_pending','purged')"),
	},
	"purge_jobs": {
		mysqlIdentityColumn("id"), mysqlColumn("resource_id", "bigint", false), mysqlColumn("blob_id", "bigint", false), mysqlASCIIColumn("state", "enum('pending','claimed','purge_intent','purged','reconcile_required')"), mysqlColumn("claim_id", "text", true), mysqlColumn("claim_expires_at", "bigint", true),
		mysqlASCIIColumn("expected_storage_key", "char(64)"), mysqlASCIIColumn("expected_artifact_id", "char(64)"), mysqlASCIIColumn("expected_artifact_identity", "char(48)"), mysqlColumn("expected_size", "bigint", false), mysqlColumn("expected_sha256", "binary(32)", false), mysqlColumn("updated_at", "bigint", false),
	},
	"resource_derivatives": {
		mysqlIdentityColumn("id"), mysqlColumn("resource_id", "bigint", false), mysqlColumn("blob_id", "bigint", false), mysqlASCIIColumn("kind", "enum('thumbnail')"),
		mysqlColumn("generator_version", "bigint", false), mysqlColumn("width", "bigint", false), mysqlColumn("height", "bigint", false), mysqlColumn("created_at", "bigint", false),
	},
	"site_indexing_setting": {mysqlColumn("id", "bigint", false), mysqlDefaultColumn("enabled", "tinyint unsigned", "0"), mysqlDefaultColumn("version", "bigint", "1")},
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
	"m3_groups": {
		"m3_groups_policy_version_ck":             {`policy_version > 0`},
		"m3_groups_storage_quota_bytes_ck":        {`storage_quota_bytes >= 0`},
		"m3_groups_max_file_size_bytes_ck":        {`max_file_size_bytes >= 0`},
		"m3_groups_max_file_count_ck":             {`max_file_count >= 0`},
		"m3_groups_monthly_egress_bytes_ck":       {`monthly_egress_bytes >= 0`},
		"m3_groups_download_bandwidth_bps_ck":     {`download_bandwidth_bps >= 0`},
		"m3_groups_max_share_lifetime_seconds_ck": {`max_share_lifetime_seconds >= 0`},
		"m3_groups_max_share_downloads_ck":        {`max_share_downloads >= 0`},
		"m3_groups_created_at_ck":                 {`created_at > 0`},
		"m3_groups_updated_at_ck":                 {`updated_at >= created_at`},
	},
	"m3_user_group_memberships": {
		"m3_user_group_memberships_created_at_ck": {`created_at > 0`},
		"m3_user_group_memberships_updated_at_ck": {`updated_at >= created_at`},
	},
	"m3_user_policy_overrides": {
		"m3_user_policy_overrides_policy_version_ck":             {`policy_version > 0`},
		"m3_user_policy_overrides_storage_quota_bytes_ck":        {`storage_quota_bytes IS NULL OR storage_quota_bytes >= 0`, `(storage_quota_bytes IS NULL) OR (storage_quota_bytes >= 0)`},
		"m3_user_policy_overrides_max_file_size_bytes_ck":        {`max_file_size_bytes IS NULL OR max_file_size_bytes >= 0`, `(max_file_size_bytes IS NULL) OR (max_file_size_bytes >= 0)`},
		"m3_user_policy_overrides_max_file_count_ck":             {`max_file_count IS NULL OR max_file_count >= 0`, `(max_file_count IS NULL) OR (max_file_count >= 0)`},
		"m3_user_policy_overrides_monthly_egress_bytes_ck":       {`monthly_egress_bytes IS NULL OR monthly_egress_bytes >= 0`, `(monthly_egress_bytes IS NULL) OR (monthly_egress_bytes >= 0)`},
		"m3_user_policy_overrides_download_bandwidth_bps_ck":     {`download_bandwidth_bps IS NULL OR download_bandwidth_bps >= 0`, `(download_bandwidth_bps IS NULL) OR (download_bandwidth_bps >= 0)`},
		"m3_user_policy_overrides_max_share_lifetime_seconds_ck": {`max_share_lifetime_seconds IS NULL OR max_share_lifetime_seconds >= 0`, `(max_share_lifetime_seconds IS NULL) OR (max_share_lifetime_seconds >= 0)`},
		"m3_user_policy_overrides_max_share_downloads_ck":        {`max_share_downloads IS NULL OR max_share_downloads >= 0`, `(max_share_downloads IS NULL) OR (max_share_downloads >= 0)`},
		"m3_user_policy_overrides_created_at_ck":                 {`created_at > 0`},
		"m3_user_policy_overrides_updated_at_ck":                 {`updated_at >= created_at`},
	},
	"m3_api_tokens": {
		"m3_api_tokens_lookup_id_ck":    {`OCTET_LENGTH(lookup_id) = 16`, `LENGTH(lookup_id) = 16`},
		"m3_api_tokens_secret_hmac_ck":  {`OCTET_LENGTH(secret_hmac) = 32`, `LENGTH(secret_hmac) = 32`},
		"m3_api_tokens_key_id_ck":       {`CHAR_LENGTH(key_id) BETWEEN 1 AND 64`},
		"m3_api_tokens_auth_version_ck": {`auth_version > 0`},
		"m3_api_tokens_name_ck":         {`CHAR_LENGTH(name) BETWEEN 1 AND 255`},
		"m3_api_tokens_expires_at_ck":   {`expires_at > created_at`},
		"m3_api_tokens_revoked_at_ck":   {`revoked_at IS NULL OR revoked_at >= created_at`, `(revoked_at IS NULL) OR (revoked_at >= created_at)`},
		"m3_api_tokens_last_used_at_ck": {`last_used_at IS NULL OR last_used_at >= created_at`, `(last_used_at IS NULL) OR (last_used_at >= created_at)`},
		"m3_api_tokens_created_at_ck":   {`created_at > 0`},
	},
	"m3_api_token_authority": {
		"m3_api_token_authority_cutover_event_id_ck":   {`cutover_event_id > 0`},
		"m3_api_token_authority_legacy_digest_ck":      {`CHAR_LENGTH(legacy_inventory_digest) = 64 AND legacy_inventory_digest REGEXP '^[0-9a-f]{64}$'`, `CHAR_LENGTH(legacy_inventory_digest) = 64 AND REGEXP_LIKE(legacy_inventory_digest, '^[0-9a-f]{64}$')`, `((CHAR_LENGTH(legacy_inventory_digest) = 64) AND REGEXP_LIKE(legacy_inventory_digest, _utf8mb4\'^[0-9a-f]{64}$\'))`},
		"m3_api_token_authority_projection_binding_ck": {`OCTET_LENGTH(projection_binding) = 32`, `LENGTH(projection_binding) = 32`},
		"m3_api_token_authority_updated_at_ck":         {`updated_at > 0`},
	},
	"m4_folders": {
		"m4_folders_owner_user_id_ck":      {`owner_user_id > 0`},
		"m4_folders_parent_folder_id_ck":   {`parent_folder_id IS NULL OR parent_folder_id > 0`, `(parent_folder_id IS NULL) OR (parent_folder_id > 0)`},
		"m4_folders_root_owner_user_id_ck": {`root_owner_user_id IS NULL OR root_owner_user_id > 0`, `(root_owner_user_id IS NULL) OR (root_owner_user_id > 0)`},
		"m4_folders_name_ck":               {`name IS NULL OR CHAR_LENGTH(name) BETWEEN 1 AND 255`, `(name IS NULL) OR (CHAR_LENGTH(name) BETWEEN 1 AND 255)`},
		"m4_folders_active_name_ck":        {`active_name IS NULL OR CHAR_LENGTH(active_name) BETWEEN 1 AND 255`, `(active_name IS NULL) OR (CHAR_LENGTH(active_name) BETWEEN 1 AND 255)`},
		"m4_folders_created_at_ck":         {`created_at > 0`},
		"m4_folders_updated_at_ck":         {`updated_at >= created_at`},
		"m4_folders_recycled_at_ck":        {`recycled_at IS NULL OR recycled_at > 0`, `(recycled_at IS NULL) OR (recycled_at > 0)`},
		"m4_folders_contract_ck": {
			`CASE WHEN (parent_folder_id IS NULL AND root_owner_user_id = owner_user_id AND name IS NULL AND active_name IS NULL AND status = 'active' AND recycled_at IS NULL) OR (parent_folder_id IS NOT NULL AND root_owner_user_id IS NULL AND name IS NOT NULL AND ((status = 'active' AND active_name = name AND recycled_at IS NULL) OR (status = 'recycled' AND active_name IS NULL AND recycled_at >= created_at))) THEN 1 ELSE 0 END = 1`,
			`CASE WHEN (((parent_folder_id IS NULL) AND (root_owner_user_id = owner_user_id) AND (name IS NULL) AND (active_name IS NULL) AND (status = 'active') AND (recycled_at IS NULL)) OR ((parent_folder_id IS NOT NULL) AND (root_owner_user_id IS NULL) AND (name IS NOT NULL) AND (((status = 'active') AND (active_name = name) AND (recycled_at IS NULL)) OR ((status = 'recycled') AND (active_name IS NULL) AND (recycled_at >= created_at))))) THEN 1 ELSE 0 END = 1`,
			`(CASE WHEN (parent_folder_id IS NULL AND root_owner_user_id = owner_user_id AND name IS NULL AND active_name IS NULL AND status = 'active' AND recycled_at IS NULL) OR (parent_folder_id IS NOT NULL AND root_owner_user_id IS NULL AND name IS NOT NULL AND ((status = 'active' AND active_name = name AND recycled_at IS NULL) OR (status = 'recycled' AND active_name IS NULL AND recycled_at >= created_at))) THEN 1 ELSE 0 END) = 1`,
			`(CASE WHEN (((parent_folder_id IS NULL) AND (root_owner_user_id = owner_user_id) AND (name IS NULL) AND (active_name IS NULL) AND (status = 'active') AND (recycled_at IS NULL)) OR ((parent_folder_id IS NOT NULL) AND (root_owner_user_id IS NULL) AND (name IS NOT NULL) AND (((status = 'active') AND (active_name = name) AND (recycled_at IS NULL)) OR ((status = 'recycled') AND (active_name IS NULL) AND (recycled_at >= created_at))))) THEN 1 ELSE 0 END) = 1`,
		},
	},
	"m4_blobs": {
		"m4_blobs_id_ck":                {`id > 0`},
		"m4_blobs_owner_user_id_ck":     {`owner_user_id > 0`},
		"m4_blobs_source_intake_id_ck":  {`source_intake_id > 0`},
		"m4_blobs_storage_key_ck":       {`CHAR_LENGTH(storage_key) = 64`},
		"m4_blobs_artifact_id_ck":       {`CHAR_LENGTH(artifact_id) = 64`},
		"m4_blobs_artifact_identity_ck": {`CHAR_LENGTH(artifact_identity) = 48`},
		"m4_blobs_size_bytes_ck":        {`size_bytes >= 0`},
		"m4_blobs_sha256_ck":            {`OCTET_LENGTH(sha256) = 32`, `LENGTH(sha256) = 32`},
		"m4_blobs_declared_mime_ck":     {`CHAR_LENGTH(declared_mime) BETWEEN 1 AND 255`},
		"m4_blobs_detected_mime_ck":     {`detected_mime IS NULL OR CHAR_LENGTH(detected_mime) BETWEEN 1 AND 255`, `(detected_mime IS NULL) OR (CHAR_LENGTH(detected_mime) BETWEEN 1 AND 255)`},
		"m4_blobs_created_at_ck":        {`created_at > 0`},
		"m4_blobs_identity_ck":          {`id = source_intake_id`},
	},
	"m4_resources": {
		"m4_resources_id_ck":                    {`id > 0`},
		"m4_resources_legacy_m2_resource_id_ck": {`legacy_m2_resource_id > 0`},
		"m4_resources_owner_user_id_ck":         {`owner_user_id > 0`},
		"m4_resources_folder_id_ck":             {`folder_id > 0`},
		"m4_resources_blob_id_ck":               {`blob_id > 0`},
		"m4_resources_name_ck":                  {`CHAR_LENGTH(name) BETWEEN 1 AND 1024`},
		"m4_resources_title_ck":                 {`CHAR_LENGTH(title) <= 255`},
		"m4_resources_description_ck":           {`CHAR_LENGTH(description) <= 4096`},
		"m4_resources_created_at_ck":            {`created_at > 0`},
		"m4_resources_updated_at_ck":            {`updated_at >= created_at`},
		"m4_resources_recycled_at_ck":           {`recycled_at IS NULL OR recycled_at > 0`, `(recycled_at IS NULL) OR (recycled_at > 0)`},
		"m4_resources_identity_ck":              {`id = legacy_m2_resource_id`},
		"m4_resources_state_ck": {
			`CASE WHEN (state = 'active' AND recycled_at IS NULL) OR (state = 'recycled' AND recycled_at >= created_at) THEN 1 ELSE 0 END = 1`,
			`CASE WHEN (((state = 'active') AND (recycled_at IS NULL)) OR ((state = 'recycled') AND (recycled_at >= created_at))) THEN 1 ELSE 0 END = 1`,
			`(CASE WHEN (state = 'active' AND recycled_at IS NULL) OR (state = 'recycled' AND recycled_at >= created_at) THEN 1 ELSE 0 END) = 1`,
			`(CASE WHEN (((state = 'active') AND (recycled_at IS NULL)) OR ((state = 'recycled') AND (recycled_at >= created_at))) THEN 1 ELSE 0 END) = 1`,
		},
	},
	"m4_tags": {
		"m4_tags_owner_user_id_ck": {`owner_user_id > 0`},
		"m4_tags_name_ck":          {`CHAR_LENGTH(name) BETWEEN 1 AND 255`},
		"m4_tags_created_at_ck":    {`created_at > 0`},
		"m4_tags_updated_at_ck":    {`updated_at >= created_at`},
	},
	"m4_resource_tags": {
		"m4_resource_tags_resource_id_ck":   {`resource_id > 0`},
		"m4_resource_tags_tag_id_ck":        {`tag_id > 0`},
		"m4_resource_tags_owner_user_id_ck": {`owner_user_id > 0`},
		"m4_resource_tags_created_at_ck":    {`created_at > 0`},
	},
	"m4_content_authority": {
		"m4_content_authority_cutover_event_id_ck":   {`cutover_event_id > 0`},
		"m4_content_authority_legacy_digest_ck":      {`CHAR_LENGTH(legacy_inventory_digest) = 64 AND legacy_inventory_digest REGEXP '^[0-9a-f]{64}$'`, `CHAR_LENGTH(legacy_inventory_digest) = 64 AND REGEXP_LIKE(legacy_inventory_digest, '^[0-9a-f]{64}$')`, `((CHAR_LENGTH(legacy_inventory_digest) = 64) AND REGEXP_LIKE(legacy_inventory_digest, _utf8mb4\'^[0-9a-f]{64}$\'))`},
		"m4_content_authority_projection_binding_ck": {`OCTET_LENGTH(projection_binding) = 32`, `LENGTH(projection_binding) = 32`},
		"m4_content_authority_updated_at_ck":         {`updated_at > 0`},
	},
	"m5_publications": {
		"m5_publications_resource_id_ck":       {`resource_id > 0`},
		"m5_publications_owner_user_id_ck":     {`owner_user_id > 0`},
		"m5_publications_publisher_user_id_ck": {`publisher_user_id > 0`},
		"m5_publications_public_id_ck": {
			`public_id REGEXP '^[A-Za-z0-9_-]{43}$'`,
			`REGEXP_LIKE(public_id, '^[A-Za-z0-9_-]{43}$')`,
			`REGEXP_LIKE(public_id, _utf8mb4\'^[A-Za-z0-9_-]{43}$\')`,
		},
		"m5_publications_published_at_ck":   {`published_at > 0`},
		"m5_publications_unpublished_at_ck": {`unpublished_at IS NULL OR unpublished_at > 0`, `(unpublished_at IS NULL) OR (unpublished_at > 0)`},
		"m5_publications_hidden_at_ck":      {`hidden_at IS NULL OR hidden_at > 0`, `(hidden_at IS NULL) OR (hidden_at > 0)`},
		"m5_publications_revoked_at_ck":     {`revoked_at IS NULL OR revoked_at > 0`, `(revoked_at IS NULL) OR (revoked_at > 0)`},
		"m5_publications_updated_at_ck":     {`updated_at >= published_at`},
		"m5_publications_state_ck": {
			`CASE WHEN (state = 'active' AND unpublished_at IS NULL AND hidden_at IS NULL AND revoked_at IS NULL) OR (state = 'unpublished' AND unpublished_at >= published_at AND hidden_at IS NULL AND revoked_at IS NULL) OR (state = 'hidden' AND unpublished_at IS NULL AND hidden_at >= published_at AND revoked_at IS NULL) OR (state = 'revoked' AND unpublished_at IS NULL AND hidden_at IS NULL AND revoked_at >= published_at) THEN 1 ELSE 0 END = 1`,
			`CASE WHEN (((state = 'active') AND (unpublished_at IS NULL) AND (hidden_at IS NULL) AND (revoked_at IS NULL)) OR ((state = 'unpublished') AND (unpublished_at >= published_at) AND (hidden_at IS NULL) AND (revoked_at IS NULL)) OR ((state = 'hidden') AND (unpublished_at IS NULL) AND (hidden_at >= published_at) AND (revoked_at IS NULL)) OR ((state = 'revoked') AND (unpublished_at IS NULL) AND (hidden_at IS NULL) AND (revoked_at >= published_at))) THEN 1 ELSE 0 END = 1`,
			`(CASE WHEN (state = 'active' AND unpublished_at IS NULL AND hidden_at IS NULL AND revoked_at IS NULL) OR (state = 'unpublished' AND unpublished_at >= published_at AND hidden_at IS NULL AND revoked_at IS NULL) OR (state = 'hidden' AND unpublished_at IS NULL AND hidden_at >= published_at AND revoked_at IS NULL) OR (state = 'revoked' AND unpublished_at IS NULL AND hidden_at IS NULL AND revoked_at >= published_at) THEN 1 ELSE 0 END) = 1`,
			`(CASE WHEN (((state = 'active') AND (unpublished_at IS NULL) AND (hidden_at IS NULL) AND (revoked_at IS NULL)) OR ((state = 'unpublished') AND (unpublished_at >= published_at) AND (hidden_at IS NULL) AND (revoked_at IS NULL)) OR ((state = 'hidden') AND (unpublished_at IS NULL) AND (hidden_at >= published_at) AND (revoked_at IS NULL)) OR ((state = 'revoked') AND (unpublished_at IS NULL) AND (hidden_at IS NULL) AND (revoked_at >= published_at))) THEN 1 ELSE 0 END) = 1`,
		},
	},
	"m5_publication_public_ids": {
		"m5_publication_public_ids_public_id_ck": {
			`public_id REGEXP '^[A-Za-z0-9_-]{43}$'`,
			`REGEXP_LIKE(public_id, '^[A-Za-z0-9_-]{43}$')`,
			`REGEXP_LIKE(public_id, _utf8mb4\'^[A-Za-z0-9_-]{43}$\')`,
		},
		"m5_publication_public_ids_publication_id_ck": {`publication_id > 0`},
		"m5_publication_public_ids_issued_at_ck":      {`issued_at > 0`},
		"m5_publication_public_ids_superseded_at_ck":  {`superseded_at IS NULL OR superseded_at >= issued_at`, `(superseded_at IS NULL) OR (superseded_at >= issued_at)`},
	},
	"m5_publication_heads": {
		"m5_publication_heads_resource_id_ck":    {`resource_id > 0`},
		"m5_publication_heads_publication_id_ck": {`publication_id > 0`},
		"m5_publication_heads_updated_at_ck":     {`updated_at > 0`},
	},
	"m5_publication_blocks": {
		"m5_publication_blocks_resource_id_ck":        {`resource_id > 0`},
		"m5_publication_blocks_blocked_by_user_id_ck": {`blocked_by_user_id > 0`},
		"m5_publication_blocks_reason_ck":             {`CHAR_LENGTH(reason) BETWEEN 1 AND 1024`},
		"m5_publication_blocks_blocked_at_ck":         {`blocked_at > 0`},
		"m5_publication_blocks_cleared_by_user_id_ck": {`cleared_by_user_id IS NULL OR cleared_by_user_id > 0`, `(cleared_by_user_id IS NULL) OR (cleared_by_user_id > 0)`},
		"m5_publication_blocks_cleared_at_ck":         {`cleared_at IS NULL OR cleared_at > 0`, `(cleared_at IS NULL) OR (cleared_at > 0)`},
		"m5_publication_blocks_updated_at_ck":         {`updated_at >= COALESCE(cleared_at, blocked_at)`},
		"m5_publication_blocks_updated_sequence_ck":   {`updated_at >= blocked_at`},
		"m5_publication_blocks_clear_contract_ck": {
			`(cleared_by_user_id IS NULL AND cleared_at IS NULL) OR (cleared_by_user_id IS NOT NULL AND cleared_at IS NOT NULL)`,
			`((cleared_by_user_id IS NULL) AND (cleared_at IS NULL)) OR ((cleared_by_user_id IS NOT NULL) AND (cleared_at IS NOT NULL))`,
		},
		"m5_publication_blocks_cleared_sequence_ck": {`cleared_at IS NULL OR cleared_at >= blocked_at`, `(cleared_at IS NULL) OR (cleared_at >= blocked_at)`},
	},
	"m5_publication_counters": {
		"m5_publication_counters_publication_id_ck": {`publication_id > 0`},
		"m5_publication_counters_view_count_ck":     {`view_count >= 0`},
		"m5_publication_counters_download_count_ck": {`download_count >= 0`},
		"m5_publication_counters_updated_at_ck":     {`updated_at > 0`},
	},
	"m5_publication_access_events": {
		"m5_publication_access_events_event_id_ck": {
			`event_id REGEXP '^[A-Za-z0-9_-]{43}$'`,
			`REGEXP_LIKE(event_id, '^[A-Za-z0-9_-]{43}$')`,
			`REGEXP_LIKE(event_id, _utf8mb4\'^[A-Za-z0-9_-]{43}$\')`,
		},
		"m5_publication_access_events_publication_id_ck": {`publication_id > 0`},
		"m5_publication_access_events_occurred_at_ck":    {`occurred_at > 0`},
	},
	"m6_shares": {
		"m6_shares_owner_user_id_ck":   {`owner_user_id > 0`},
		"m6_shares_creator_user_id_ck": {`creator_user_id > 0`},
		"m6_shares_resource_id_ck":     {`resource_id IS NULL OR resource_id > 0`, `(resource_id IS NULL) OR (resource_id > 0)`},
		"m6_shares_folder_id_ck":       {`folder_id IS NULL OR folder_id > 0`, `(folder_id IS NULL) OR (folder_id > 0)`},
		"m6_shares_token_hmac_ck":      {`OCTET_LENGTH(token_hmac) = 32`, `LENGTH(token_hmac) = 32`},
		"m6_shares_key_id_ck": {
			`key_id REGEXP '^[ -~]{1,64}$'`,
			`REGEXP_LIKE(key_id, '^[ -~]{1,64}$')`,
			`REGEXP_LIKE(key_id, _utf8mb4\'^[ -~]{1,64}$\')`,
		},
		"m6_shares_display_name_ck":  {`CHAR_LENGTH(sharer_display_name_snapshot) BETWEEN 1 AND 191`},
		"m6_shares_expires_at_ck":    {`expires_at > created_at`},
		"m6_shares_revoked_at_ck":    {`revoked_at IS NULL OR revoked_at >= created_at`, `(revoked_at IS NULL) OR (revoked_at >= created_at)`},
		"m6_shares_version_ck":       {`version > 0`},
		"m6_shares_created_at_ck":    {`created_at > 0`},
		"m6_shares_updated_at_ck":    {`updated_at >= created_at`},
		"m6_shares_owner_creator_ck": {`owner_user_id = creator_user_id`},
		"m6_shares_target_ck": {
			`(target_type = 'resource' AND resource_id IS NOT NULL AND folder_id IS NULL) OR (target_type = 'folder' AND resource_id IS NULL AND folder_id IS NOT NULL)`,
			`((target_type = 'resource') AND (resource_id IS NOT NULL) AND (folder_id IS NULL)) OR ((target_type = 'folder') AND (resource_id IS NULL) AND (folder_id IS NOT NULL))`,
		},
		"m6_shares_lifecycle_ck": {
			`CASE WHEN (revoked_at IS NULL AND revocation_cause IS NULL AND version = 1 AND updated_at = created_at) OR (revoked_at IS NOT NULL AND revocation_cause IN ('owner', 'account_disable', 'resource_recycle', 'restore') AND revoked_at >= created_at AND version = 2 AND updated_at = revoked_at) THEN 1 ELSE 0 END = 1`,
			`CASE WHEN (((revoked_at IS NULL) AND (revocation_cause IS NULL) AND (version = 1) AND (updated_at = created_at)) OR ((revoked_at IS NOT NULL) AND (revocation_cause IN ('owner', 'account_disable', 'resource_recycle', 'restore')) AND (revoked_at >= created_at) AND (version = 2) AND (updated_at = revoked_at))) THEN 1 ELSE 0 END = 1`,
			`(CASE WHEN (revoked_at IS NULL AND revocation_cause IS NULL AND version = 1 AND updated_at = created_at) OR (revoked_at IS NOT NULL AND revocation_cause IN ('owner', 'account_disable', 'resource_recycle', 'restore') AND revoked_at >= created_at AND version = 2 AND updated_at = revoked_at) THEN 1 ELSE 0 END) = 1`,
			`(CASE WHEN (((revoked_at IS NULL) AND (revocation_cause IS NULL) AND (version = 1) AND (updated_at = created_at)) OR ((revoked_at IS NOT NULL) AND (revocation_cause IN ('owner', 'account_disable', 'resource_recycle', 'restore')) AND (revoked_at >= created_at) AND (version = 2) AND (updated_at = revoked_at))) THEN 1 ELSE 0 END) = 1`,
		},
	},
	"m6_share_download_policies": {
		"m6_share_download_policies_share_id_ck":      {`share_id > 0`},
		"m6_share_download_policies_max_downloads_ck": {`max_downloads IS NULL OR max_downloads > 0`, `(max_downloads IS NULL) OR (max_downloads > 0)`},
		"m6_share_download_policies_consumed_ck":      {`consumed_downloads >= 0`},
		"m6_share_download_policies_reserved_ck":      {`reserved_downloads >= 0`},
		"m6_share_download_policies_version_ck":       {`version > 0`},
		"m6_share_download_policies_updated_at_ck":    {`updated_at > 0`},
		"m6_share_download_policies_limit_ck": {
			`max_downloads IS NULL OR (consumed_downloads <= max_downloads AND reserved_downloads <= max_downloads - consumed_downloads)`,
			`(max_downloads IS NULL) OR ((consumed_downloads <= max_downloads) AND (reserved_downloads <= (max_downloads - consumed_downloads)))`,
			`(max_downloads IS NULL) OR ((consumed_downloads <= max_downloads) AND (reserved_downloads <= max_downloads - consumed_downloads))`,
		},
	},
	"m6_share_counters": {
		"m6_share_counters_share_id_ck":        {`share_id > 0`},
		"m6_share_counters_page_view_count_ck": {`page_view_count >= 0`},
		"m6_share_counters_download_count_ck":  {`download_count >= 0`},
		"m6_share_counters_updated_at_ck":      {`updated_at > 0`},
	},
	"m6_runtime_instances": {
		"m6_runtime_instances_instance_id_ck": {
			`instance_id REGEXP '^[A-Za-z0-9_-]{43}$'`,
			`REGEXP_LIKE(instance_id, '^[A-Za-z0-9_-]{43}$')`,
			`REGEXP_LIKE(instance_id, _utf8mb4\'^[A-Za-z0-9_-]{43}$\')`,
		},
		"m6_runtime_instances_started_at_ck":       {`started_at > 0`},
		"m6_runtime_instances_heartbeat_at_ck":     {`heartbeat_at >= started_at`},
		"m6_runtime_instances_lease_expires_at_ck": {`lease_expires_at > started_at`},
		"m6_runtime_instances_stopped_at_ck":       {`stopped_at IS NULL OR stopped_at >= started_at`, `(stopped_at IS NULL) OR (stopped_at >= started_at)`},
		"m6_runtime_instances_updated_at_ck":       {`updated_at >= started_at`},
		"m6_runtime_instances_state_ck": {
			`CASE WHEN (state = 'active' AND current_marker = '1' AND stopped_at IS NULL AND started_at <= heartbeat_at AND heartbeat_at < lease_expires_at AND updated_at = heartbeat_at) OR (state = 'released' AND current_marker IS NULL AND stopped_at IS NOT NULL AND stopped_at >= heartbeat_at AND heartbeat_at >= started_at AND updated_at = stopped_at) OR (state = 'expired' AND current_marker IS NULL AND stopped_at IS NOT NULL AND stopped_at >= heartbeat_at AND heartbeat_at >= started_at AND updated_at = stopped_at) THEN 1 ELSE 0 END = 1`,
			`CASE WHEN (((state = 'active') AND (current_marker = '1') AND (stopped_at IS NULL) AND (started_at <= heartbeat_at) AND (heartbeat_at < lease_expires_at) AND (updated_at = heartbeat_at)) OR ((state = 'released') AND (current_marker IS NULL) AND (stopped_at IS NOT NULL) AND (stopped_at >= heartbeat_at) AND (heartbeat_at >= started_at) AND (updated_at = stopped_at)) OR ((state = 'expired') AND (current_marker IS NULL) AND (stopped_at IS NOT NULL) AND (stopped_at >= heartbeat_at) AND (heartbeat_at >= started_at) AND (updated_at = stopped_at))) THEN 1 ELSE 0 END = 1`,
			`(CASE WHEN (state = 'active' AND current_marker = '1' AND stopped_at IS NULL AND started_at <= heartbeat_at AND heartbeat_at < lease_expires_at AND updated_at = heartbeat_at) OR (state = 'released' AND current_marker IS NULL AND stopped_at IS NOT NULL AND stopped_at >= heartbeat_at AND heartbeat_at >= started_at AND updated_at = stopped_at) OR (state = 'expired' AND current_marker IS NULL AND stopped_at IS NOT NULL AND stopped_at >= heartbeat_at AND heartbeat_at >= started_at AND updated_at = stopped_at) THEN 1 ELSE 0 END) = 1`,
			`(CASE WHEN (((state = 'active') AND (current_marker = '1') AND (stopped_at IS NULL) AND (started_at <= heartbeat_at) AND (heartbeat_at < lease_expires_at) AND (updated_at = heartbeat_at)) OR ((state = 'released') AND (current_marker IS NULL) AND (stopped_at IS NOT NULL) AND (stopped_at >= heartbeat_at) AND (heartbeat_at >= started_at) AND (updated_at = stopped_at)) OR ((state = 'expired') AND (current_marker IS NULL) AND (stopped_at IS NOT NULL) AND (stopped_at >= heartbeat_at) AND (heartbeat_at >= started_at) AND (updated_at = stopped_at))) THEN 1 ELSE 0 END) = 1`,
		},
	},
	"m6_transfer_attempts": {
		"m6_transfer_attempts_id_ck": {
			`id REGEXP '^[A-Za-z0-9_-]{43}$'`,
			`REGEXP_LIKE(id, '^[A-Za-z0-9_-]{43}$')`,
			`REGEXP_LIKE(id, _utf8mb4\'^[A-Za-z0-9_-]{43}$\')`,
		},
		"m6_transfer_attempts_share_id_ck":      {`share_id > 0`},
		"m6_transfer_attempts_resource_id_ck":   {`resource_id > 0`},
		"m6_transfer_attempts_owner_user_id_ck": {`owner_user_id > 0`},
		"m6_transfer_attempts_blob_id_ck":       {`blob_id > 0`},
		"m6_transfer_attempts_response_size_ck": {`response_size_bytes >= 0`},
		"m6_transfer_attempts_blob_sha256_ck":   {`OCTET_LENGTH(blob_sha256) = 32`, `LENGTH(blob_sha256) = 32`},
		"m6_transfer_attempts_artifact_identity_ck": {
			`artifact_identity REGEXP '^[0-9a-f]{48}$'`,
			`REGEXP_LIKE(artifact_identity, '^[0-9a-f]{48}$')`,
			`REGEXP_LIKE(artifact_identity, _utf8mb4\'^[0-9a-f]{48}$\')`,
		},
		"m6_transfer_attempts_admitted_share_version_ck": {`admitted_share_version > 0`},
		"m6_transfer_attempts_runtime_instance_id_ck": {
			`runtime_instance_id REGEXP '^[A-Za-z0-9_-]{43}$'`,
			`REGEXP_LIKE(runtime_instance_id, '^[A-Za-z0-9_-]{43}$')`,
			`REGEXP_LIKE(runtime_instance_id, _utf8mb4\'^[A-Za-z0-9_-]{43}$\')`,
		},
		"m6_transfer_attempts_runtime_fencing_token_ck": {`runtime_fencing_token > 0`},
		"m6_transfer_attempts_state_version_ck":         {`state_version > 0`},
		"m6_transfer_attempts_admission_expires_at_ck":  {`admission_expires_at > created_at`},
		"m6_transfer_attempts_write_intent_at_ck":       {`write_intent_at IS NULL OR write_intent_at >= created_at`, `(write_intent_at IS NULL) OR (write_intent_at >= created_at)`},
		"m6_transfer_attempts_created_at_ck":            {`created_at > 0`},
		"m6_transfer_attempts_finalized_at_ck":          {`finalized_at IS NULL OR finalized_at >= created_at`, `(finalized_at IS NULL) OR (finalized_at >= created_at)`},
		"m6_transfer_attempts_updated_at_ck":            {`updated_at >= created_at`},
		"m6_transfer_attempts_state_ck": {
			`CASE WHEN (state = 'admitted' AND state_version = 1 AND write_intent_at IS NULL AND finalized_at IS NULL AND updated_at = created_at) OR (state = 'released_prewrite' AND state_version = 2 AND write_intent_at IS NULL AND finalized_at >= created_at AND updated_at = finalized_at) OR (state = 'write_intent' AND state_version = 2 AND write_intent_at >= created_at AND finalized_at IS NULL AND updated_at = write_intent_at) OR (state IN ('completed', 'interrupted', 'unknown') AND state_version = 3 AND write_intent_at >= created_at AND finalized_at >= write_intent_at AND updated_at = finalized_at) THEN 1 ELSE 0 END = 1`,
			`CASE WHEN (((state = 'admitted') AND (state_version = 1) AND (write_intent_at IS NULL) AND (finalized_at IS NULL) AND (updated_at = created_at)) OR ((state = 'released_prewrite') AND (state_version = 2) AND (write_intent_at IS NULL) AND (finalized_at >= created_at) AND (updated_at = finalized_at)) OR ((state = 'write_intent') AND (state_version = 2) AND (write_intent_at >= created_at) AND (finalized_at IS NULL) AND (updated_at = write_intent_at)) OR ((state IN ('completed', 'interrupted', 'unknown')) AND (state_version = 3) AND (write_intent_at >= created_at) AND (finalized_at >= write_intent_at) AND (updated_at = finalized_at))) THEN 1 ELSE 0 END = 1`,
			`(CASE WHEN (state = 'admitted' AND state_version = 1 AND write_intent_at IS NULL AND finalized_at IS NULL AND updated_at = created_at) OR (state = 'released_prewrite' AND state_version = 2 AND write_intent_at IS NULL AND finalized_at >= created_at AND updated_at = finalized_at) OR (state = 'write_intent' AND state_version = 2 AND write_intent_at >= created_at AND finalized_at IS NULL AND updated_at = write_intent_at) OR (state IN ('completed', 'interrupted', 'unknown') AND state_version = 3 AND write_intent_at >= created_at AND finalized_at >= write_intent_at AND updated_at = finalized_at) THEN 1 ELSE 0 END) = 1`,
			`(CASE WHEN (((state = 'admitted') AND (state_version = 1) AND (write_intent_at IS NULL) AND (finalized_at IS NULL) AND (updated_at = created_at)) OR ((state = 'released_prewrite') AND (state_version = 2) AND (write_intent_at IS NULL) AND (finalized_at >= created_at) AND (updated_at = finalized_at)) OR ((state = 'write_intent') AND (state_version = 2) AND (write_intent_at >= created_at) AND (finalized_at IS NULL) AND (updated_at = write_intent_at)) OR ((state IN ('completed', 'interrupted', 'unknown')) AND (state_version = 3) AND (write_intent_at >= created_at) AND (finalized_at >= write_intent_at) AND (updated_at = finalized_at))) THEN 1 ELSE 0 END) = 1`,
		},
	},
	"m6_share_access_events": {
		"m6_share_access_events_event_id_ck": {
			`event_id REGEXP '^[A-Za-z0-9_-]{43}$'`,
			`REGEXP_LIKE(event_id, '^[A-Za-z0-9_-]{43}$')`,
			`REGEXP_LIKE(event_id, _utf8mb4\'^[A-Za-z0-9_-]{43}$\')`,
		},
		"m6_share_access_events_share_id_ck": {`share_id > 0`},
		"m6_share_access_events_transfer_attempt_id_ck": {
			`transfer_attempt_id IS NULL OR transfer_attempt_id REGEXP '^[A-Za-z0-9_-]{43}$'`,
			`transfer_attempt_id IS NULL OR REGEXP_LIKE(transfer_attempt_id, '^[A-Za-z0-9_-]{43}$')`,
			`(transfer_attempt_id IS NULL) OR REGEXP_LIKE(transfer_attempt_id, _utf8mb4\'^[A-Za-z0-9_-]{43}$\')`,
			`((transfer_attempt_id IS NULL) OR REGEXP_LIKE(transfer_attempt_id, _utf8mb4\'^[A-Za-z0-9_-]{43}$\'))`,
			`(transfer_attempt_id IS NULL) OR (REGEXP_LIKE(transfer_attempt_id, '^[A-Za-z0-9_-]{43}$'))`,
			`(transfer_attempt_id IS NULL) OR (REGEXP_LIKE(transfer_attempt_id, _utf8mb4\'^[A-Za-z0-9_-]{43}$\'))`,
		},
		"m6_share_access_events_occurred_at_ck": {`occurred_at > 0`},
		"m6_share_access_events_kind_ck": {
			`(kind = 'page_view' AND transfer_attempt_id IS NULL) OR (kind = 'download' AND transfer_attempt_id IS NOT NULL AND event_id = transfer_attempt_id)`,
			`((kind = 'page_view') AND (transfer_attempt_id IS NULL)) OR ((kind = 'download') AND (transfer_attempt_id IS NOT NULL) AND (event_id = transfer_attempt_id))`,
		},
	},
	"m6_share_authority": {
		"m6_share_authority_cutover_event_id_ck": {`cutover_event_id > 0`},
		"m6_share_authority_legacy_cutoff_ck":    {`legacy_share_id_cutoff >= 0`},
		"m6_share_authority_legacy_digest_ck": {
			`CHAR_LENGTH(legacy_inventory_digest) = 64 AND legacy_inventory_digest REGEXP '^[0-9a-f]{64}$'`,
			`CHAR_LENGTH(legacy_inventory_digest) = 64 AND REGEXP_LIKE(legacy_inventory_digest, '^[0-9a-f]{64}$')`,
			`((CHAR_LENGTH(legacy_inventory_digest) = 64) AND REGEXP_LIKE(legacy_inventory_digest, _utf8mb4\'^[0-9a-f]{64}$\'))`,
		},
		"m6_share_authority_projection_binding_ck": {`OCTET_LENGTH(projection_binding) = 32`, `LENGTH(projection_binding) = 32`},
		"m6_share_authority_updated_at_ck":         {`updated_at > 0`},
	},
	"storage_quota_accounts": {
		"storage_quota_accounts_policy_ck": {`policy_version > 0`}, "storage_quota_accounts_limit_bytes_ck": {`limit_bytes >= 0`}, "storage_quota_accounts_limit_count_ck": {`limit_count >= 0`}, "storage_quota_accounts_committed_bytes_ck": {`committed_bytes >= 0`}, "storage_quota_accounts_reserved_bytes_ck": {`reserved_bytes >= 0`}, "storage_quota_accounts_committed_count_ck": {`committed_count >= 0`}, "storage_quota_accounts_reserved_count_ck": {`reserved_count >= 0`}, "storage_quota_accounts_version_ck": {`version > 0`}, "storage_quota_accounts_updated_ck": {`updated_at > 0`},
	},
	"storage_quota_reservations": {
		"storage_quota_reservations_subject_ck": {`subject_id > 0`}, "storage_quota_reservations_reserved_ck": {`reserved_bytes >= 0 AND reserved_count >= 0`, `((reserved_bytes >= 0) AND (reserved_count >= 0))`}, "storage_quota_reservations_expires_ck": {`expires_at > 0`},
	},
	"storage_quota_objects": {
		"storage_quota_objects_target_ck": {`target_id > 0`}, "storage_quota_objects_charged_ck": {`charged_bytes >= 0 AND charged_count >= 0`, `((charged_bytes >= 0) AND (charged_count >= 0))`}, "storage_quota_objects_state_ck": {`(state = 'accounted' AND released_at IS NULL) OR (state = 'released' AND released_at IS NOT NULL)`, `((state = 'accounted') AND (released_at IS NULL)) OR ((state = 'released') AND (released_at IS NOT NULL))`}, "storage_quota_objects_accounted_ck": {`accounted_at > 0`},
	},
	"transfer_buckets": {
		"transfer_buckets_owner_ck": {`owner_user_id > 0`}, "transfer_buckets_period_ck": {`period_start_utc > 0 AND period_end_utc > period_start_utc`, `(period_start_utc > 0) AND (period_end_utc > period_start_utc)`}, "transfer_buckets_policy_ck": {`policy_version > 0`}, "transfer_buckets_limit_ck": {`limit_bytes >= 0`}, "transfer_buckets_committed_ck": {`committed_bytes >= 0`}, "transfer_buckets_reserved_ck": {`reserved_bytes >= 0`}, "transfer_buckets_version_ck": {`version > 0`},
		"transfer_buckets_balance_ck": {`limit_bytes = 0 OR (committed_bytes <= limit_bytes AND reserved_bytes <= limit_bytes - committed_bytes)`, `(limit_bytes = 0) OR ((committed_bytes <= limit_bytes) AND (reserved_bytes <= (limit_bytes - committed_bytes)))`, `(limit_bytes = 0) OR ((committed_bytes <= limit_bytes) AND (reserved_bytes <= limit_bytes - committed_bytes))`},
	},
	"traffic_attempts": {
		"traffic_attempts_id_ck":       {`id REGEXP '^[A-Za-z0-9_-]{43}$'`, `REGEXP_LIKE(id, '^[A-Za-z0-9_-]{43}$')`, `REGEXP_LIKE(id, _utf8mb4\'^[A-Za-z0-9_-]{43}$\')`},
		"traffic_attempts_share_id_ck": {`share_transfer_attempt_id IS NULL OR share_transfer_attempt_id REGEXP '^[A-Za-z0-9_-]{43}$'`, `(share_transfer_attempt_id IS NULL) OR REGEXP_LIKE(share_transfer_attempt_id, '^[A-Za-z0-9_-]{43}$')`, `(share_transfer_attempt_id IS NULL) OR REGEXP_LIKE(share_transfer_attempt_id, _utf8mb4\'^[A-Za-z0-9_-]{43}$\')`, `((share_transfer_attempt_id IS NULL) OR REGEXP_LIKE(share_transfer_attempt_id, _utf8mb4\'^[A-Za-z0-9_-]{43}$\'))`, `(share_transfer_attempt_id IS NULL) OR (REGEXP_LIKE(share_transfer_attempt_id, '^[A-Za-z0-9_-]{43}$'))`, `(share_transfer_attempt_id IS NULL) OR (REGEXP_LIKE(share_transfer_attempt_id, _utf8mb4\'^[A-Za-z0-9_-]{43}$\'))`},
		"traffic_attempts_resource_ck": {`resource_id > 0 AND owner_user_id > 0 AND content_blob_id > 0`, `(resource_id > 0) AND (owner_user_id > 0) AND (content_blob_id > 0)`},
		"traffic_attempts_runtime_ck":  {`runtime_instance_id REGEXP '^[A-Za-z0-9_-]{43}$' AND runtime_fencing_token > 0`, `REGEXP_LIKE(runtime_instance_id, '^[A-Za-z0-9_-]{43}$') AND (runtime_fencing_token > 0)`, `(REGEXP_LIKE(runtime_instance_id, '^[A-Za-z0-9_-]{43}$')) AND (runtime_fencing_token > 0)`, `REGEXP_LIKE(runtime_instance_id, _utf8mb4\'^[A-Za-z0-9_-]{43}$\') AND (runtime_fencing_token > 0)`, `(REGEXP_LIKE(runtime_instance_id, _utf8mb4\'^[A-Za-z0-9_-]{43}$\')) AND (runtime_fencing_token > 0)`, "(regexp_like(`runtime_instance_id`,_utf8mb4\\'^[A-Za-z0-9_-]{43}$\\') and (`runtime_fencing_token` > 0))"},
		"traffic_attempts_created_ck":  {`created_at > 0`}, "traffic_attempts_intent_ck": {`write_intent_at IS NULL OR write_intent_at >= created_at`, `(write_intent_at IS NULL) OR (write_intent_at >= created_at)`}, "traffic_attempts_finalized_ck": {`finalized_at IS NULL OR finalized_at >= created_at`, `(finalized_at IS NULL) OR (finalized_at >= created_at)`},
		"traffic_attempts_source_ck": {`CASE WHEN (source_type = 'share_download' AND share_transfer_attempt_id = id) OR (source_type <> 'share_download' AND share_transfer_attempt_id IS NULL) THEN 1 ELSE 0 END = 1`, `CASE WHEN (((source_type = 'share_download') AND (share_transfer_attempt_id = id)) OR ((source_type <> 'share_download') AND (share_transfer_attempt_id IS NULL))) THEN 1 ELSE 0 END = 1`, `(CASE WHEN (source_type = 'share_download' AND share_transfer_attempt_id = id) OR (source_type <> 'share_download' AND share_transfer_attempt_id IS NULL) THEN 1 ELSE 0 END) = 1`, `(CASE WHEN (((source_type = 'share_download') AND (share_transfer_attempt_id = id)) OR ((source_type <> 'share_download') AND (share_transfer_attempt_id IS NULL))) THEN 1 ELSE 0 END) = 1`},
		"traffic_attempts_state_ck":  {`CASE WHEN (state = 'admitted' AND write_intent_at IS NULL AND finalized_at IS NULL) OR (state = 'released_prewrite' AND write_intent_at IS NULL AND finalized_at >= created_at) OR (state = 'write_intent' AND write_intent_at >= created_at AND finalized_at IS NULL) OR (state IN ('completed', 'interrupted', 'unknown') AND write_intent_at >= created_at AND finalized_at >= write_intent_at) THEN 1 ELSE 0 END = 1`, `CASE WHEN (((state = 'admitted') AND (write_intent_at IS NULL) AND (finalized_at IS NULL)) OR ((state = 'released_prewrite') AND (write_intent_at IS NULL) AND (finalized_at >= created_at)) OR ((state = 'write_intent') AND (write_intent_at >= created_at) AND (finalized_at IS NULL)) OR ((state IN ('completed', 'interrupted', 'unknown')) AND (write_intent_at >= created_at) AND (finalized_at >= write_intent_at))) THEN 1 ELSE 0 END = 1`, `(CASE WHEN (state = 'admitted' AND write_intent_at IS NULL AND finalized_at IS NULL) OR (state = 'released_prewrite' AND write_intent_at IS NULL AND finalized_at >= created_at) OR (state = 'write_intent' AND write_intent_at >= created_at AND finalized_at IS NULL) OR (state IN ('completed', 'interrupted', 'unknown') AND write_intent_at >= created_at AND finalized_at >= write_intent_at) THEN 1 ELSE 0 END) = 1`, `(CASE WHEN (((state = 'admitted') AND (write_intent_at IS NULL) AND (finalized_at IS NULL)) OR ((state = 'released_prewrite') AND (write_intent_at IS NULL) AND (finalized_at >= created_at)) OR ((state = 'write_intent') AND (write_intent_at >= created_at) AND (finalized_at IS NULL)) OR ((state IN ('completed', 'interrupted', 'unknown')) AND (write_intent_at >= created_at) AND (finalized_at >= write_intent_at))) THEN 1 ELSE 0 END) = 1`},
	},
	"traffic_attempt_reservations": {
		"traffic_attempt_reservations_id_ck": {`traffic_attempt_id REGEXP '^[A-Za-z0-9_-]{43}$'`, `REGEXP_LIKE(traffic_attempt_id, '^[A-Za-z0-9_-]{43}$')`, `REGEXP_LIKE(traffic_attempt_id, _utf8mb4\'^[A-Za-z0-9_-]{43}$\')`}, "traffic_attempt_reservations_period_ck": {`period_start_utc > 0`}, "traffic_attempt_reservations_bytes_ck": {`reserved_bytes >= 0 AND actual_bytes >= 0 AND actual_bytes <= reserved_bytes`, `(reserved_bytes >= 0) AND (actual_bytes >= 0) AND (actual_bytes <= reserved_bytes)`}, "traffic_attempt_reservations_updated_ck": {`updated_at > 0`},
		"traffic_attempt_reservations_state_ck": {`CASE WHEN (settlement_state = 'active' AND actual_bytes = 0) OR settlement_state IN ('settled', 'unknown') THEN 1 ELSE 0 END = 1`, `CASE WHEN (((settlement_state = 'active') AND (actual_bytes = 0)) OR (settlement_state IN ('settled', 'unknown'))) THEN 1 ELSE 0 END = 1`, `(CASE WHEN (settlement_state = 'active' AND actual_bytes = 0) OR settlement_state IN ('settled', 'unknown') THEN 1 ELSE 0 END) = 1`, `(CASE WHEN (((settlement_state = 'active') AND (actual_bytes = 0)) OR (settlement_state IN ('settled', 'unknown'))) THEN 1 ELSE 0 END) = 1`},
	},
	"recycle_entries": {
		"recycle_entries_resource_id_ck": {`resource_id > 0`}, "recycle_entries_owner_user_id_ck": {`owner_user_id > 0`}, "recycle_entries_recycled_at_ck": {`recycled_at > 0`}, "recycle_entries_purge_after_ck": {`purge_after >= recycled_at`},
	},
	"purge_jobs": {
		"purge_jobs_resource_id_ck": {`resource_id > 0`}, "purge_jobs_blob_id_ck": {`blob_id > 0`}, "purge_jobs_claim_expires_at_ck": {`claim_expires_at IS NULL OR claim_expires_at > 0`, `(claim_expires_at IS NULL) OR (claim_expires_at > 0)`}, "purge_jobs_expected_storage_key_ck": {`CHAR_LENGTH(expected_storage_key) = 64`}, "purge_jobs_expected_artifact_id_ck": {`CHAR_LENGTH(expected_artifact_id) = 64`}, "purge_jobs_expected_artifact_identity_ck": {`CHAR_LENGTH(expected_artifact_identity) = 48`}, "purge_jobs_expected_size_ck": {`expected_size >= 0`}, "purge_jobs_expected_sha256_ck": {`OCTET_LENGTH(expected_sha256) = 32`, `LENGTH(expected_sha256) = 32`}, "purge_jobs_updated_at_ck": {`updated_at > 0`},
	},
	"resource_derivatives": {
		"resource_derivatives_resource_id_ck": {`resource_id > 0`}, "resource_derivatives_blob_id_ck": {`blob_id > 0`}, "resource_derivatives_generator_version_ck": {`generator_version > 0`}, "resource_derivatives_width_ck": {`width BETWEEN 1 AND 256`}, "resource_derivatives_height_ck": {`height BETWEEN 1 AND 256`}, "resource_derivatives_created_at_ck": {`created_at > 0`},
	},
	"site_indexing_setting": {"site_indexing_setting_id_ck": {`id = 1`}, "site_indexing_setting_enabled_ck": {`enabled IN (0, 1)`}, "site_indexing_setting_version_ck": {`version > 0`}},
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
	"m3_groups":                       {{name: "PRIMARY", unique: true, columns: []string{"id"}}, {name: "m3_groups_system_key_uq", unique: true, columns: []string{"system_key"}}, {name: "m3_groups_name_uq", unique: true, columns: []string{"name"}}, {name: "m3_groups_status_id_idx", columns: []string{"status", "id"}}},
	"m3_user_group_memberships":       {{name: "PRIMARY", unique: true, columns: []string{"user_id"}}, {name: "m3_user_group_memberships_group_user_idx", columns: []string{"group_id", "user_id"}}},
	"m3_user_policy_overrides":        {{name: "PRIMARY", unique: true, columns: []string{"user_id"}}},
	"m3_api_tokens":                   {{name: "PRIMARY", unique: true, columns: []string{"id"}}, {name: "m3_api_tokens_lookup_id_uq", unique: true, columns: []string{"lookup_id"}}, {name: "m3_api_tokens_user_id_idx", columns: []string{"user_id", "id"}}, {name: "m3_api_tokens_expiry_revoked_idx", columns: []string{"expires_at", "revoked_at"}}},
	"m3_api_token_scopes":             {{name: "PRIMARY", unique: true, columns: []string{"token_id", "scope"}}},
	"m3_api_token_authority":          {{name: "PRIMARY", unique: true, columns: []string{"id"}}, {name: "m3_api_token_authority_cutover_event_uq", unique: true, columns: []string{"cutover_event_id"}}},
	"m4_folders":                      {{name: "PRIMARY", unique: true, columns: []string{"id"}}, {name: "m4_folders_root_owner_uq", unique: true, columns: []string{"root_owner_user_id"}}, {name: "m4_folders_id_owner_uq", unique: true, columns: []string{"id", "owner_user_id"}}, {name: "m4_folders_owner_parent_active_name_uq", unique: true, columns: []string{"owner_user_id", "parent_folder_id", "active_name"}}, {name: "m4_folders_parent_owner_idx", columns: []string{"parent_folder_id", "owner_user_id"}}},
	"m4_blobs":                        {{name: "PRIMARY", unique: true, columns: []string{"id"}}, {name: "m4_blobs_source_intake_uq", unique: true, columns: []string{"source_intake_id"}}, {name: "m4_blobs_storage_key_uq", unique: true, columns: []string{"storage_key"}}, {name: "m4_blobs_artifact_id_uq", unique: true, columns: []string{"artifact_id"}}, {name: "m4_blobs_artifact_identity_uq", unique: true, columns: []string{"artifact_identity"}}, {name: "m4_blobs_id_owner_uq", unique: true, columns: []string{"id", "owner_user_id"}}, {name: "m4_blobs_owner_user_id_idx", columns: []string{"owner_user_id"}}},
	"m4_resources":                    {{name: "PRIMARY", unique: true, columns: []string{"id"}}, {name: "m4_resources_legacy_m2_uq", unique: true, columns: []string{"legacy_m2_resource_id"}}, {name: "m4_resources_blob_uq", unique: true, columns: []string{"blob_id"}}, {name: "m4_resources_id_owner_uq", unique: true, columns: []string{"id", "owner_user_id"}}, {name: "m4_resources_folder_owner_idx", columns: []string{"folder_id", "owner_user_id"}}, {name: "m4_resources_blob_owner_idx", columns: []string{"blob_id", "owner_user_id"}}},
	"m4_tags":                         {{name: "PRIMARY", unique: true, columns: []string{"id"}}, {name: "m4_tags_id_owner_uq", unique: true, columns: []string{"id", "owner_user_id"}}, {name: "m4_tags_owner_name_uq", unique: true, columns: []string{"owner_user_id", "name"}}},
	"m4_resource_tags":                {{name: "PRIMARY", unique: true, columns: []string{"resource_id", "tag_id"}}, {name: "m4_resource_tags_resource_owner_idx", columns: []string{"resource_id", "owner_user_id"}}, {name: "m4_resource_tags_tag_owner_idx", columns: []string{"tag_id", "owner_user_id"}}},
	"m4_content_authority":            {{name: "PRIMARY", unique: true, columns: []string{"id"}}, {name: "m4_content_authority_cutover_event_uq", unique: true, columns: []string{"cutover_event_id"}}},
	"m5_publications":                 {{name: "PRIMARY", unique: true, columns: []string{"id"}}, {name: "m5_publications_public_id_uq", unique: true, columns: []string{"public_id"}}, {name: "m5_publications_id_resource_uq", unique: true, columns: []string{"id", "resource_id"}}, {name: "m5_publications_state_published_id_idx", columns: []string{"state", "published_at", "id"}}, {name: "m5_publications_resource_owner_idx", columns: []string{"resource_id", "owner_user_id"}}, {name: "m5_publications_owner_user_id_idx", columns: []string{"owner_user_id"}}, {name: "m5_publications_publisher_user_id_idx", columns: []string{"publisher_user_id"}}},
	"m5_publication_public_ids":       {{name: "PRIMARY", unique: true, columns: []string{"public_id"}}, {name: "m5_publication_public_ids_publication_id_idx", columns: []string{"publication_id"}}},
	"m5_publication_heads":            {{name: "PRIMARY", unique: true, columns: []string{"resource_id"}}, {name: "m5_publication_heads_publication_id_uq", unique: true, columns: []string{"publication_id"}}, {name: "m5_publication_heads_publication_resource_idx", columns: []string{"publication_id", "resource_id"}}},
	"m5_publication_blocks":           {{name: "PRIMARY", unique: true, columns: []string{"resource_id"}}, {name: "m5_publication_blocks_blocked_by_user_id_idx", columns: []string{"blocked_by_user_id"}}, {name: "m5_publication_blocks_cleared_by_user_id_idx", columns: []string{"cleared_by_user_id"}}},
	"m5_publication_counters":         {{name: "PRIMARY", unique: true, columns: []string{"publication_id"}}, {name: "m5_publication_counters_view_count_idx", columns: []string{"view_count", "publication_id"}}, {name: "m5_publication_counters_download_count_idx", columns: []string{"download_count", "publication_id"}}},
	"m5_publication_access_events":    {{name: "PRIMARY", unique: true, columns: []string{"event_id"}}, {name: "m5_publication_access_events_publication_kind_event_idx", columns: []string{"publication_id", "kind", "event_id"}}},
	"m6_shares":                       {{name: "PRIMARY", unique: true, columns: []string{"id"}}, {name: "m6_shares_token_hmac_uq", unique: true, columns: []string{"token_hmac"}}, {name: "m6_shares_id_owner_uq", unique: true, columns: []string{"id", "owner_user_id"}}, {name: "m6_shares_owner_user_id_idx", columns: []string{"owner_user_id", "id"}}, {name: "m6_shares_creator_user_id_idx", columns: []string{"creator_user_id"}}, {name: "m6_shares_resource_id_idx", columns: []string{"resource_id", "id"}}, {name: "m6_shares_resource_owner_idx", columns: []string{"resource_id", "owner_user_id"}}, {name: "m6_shares_folder_id_idx", columns: []string{"folder_id", "id"}}, {name: "m6_shares_folder_owner_idx", columns: []string{"folder_id", "owner_user_id"}}, {name: "m6_shares_expiry_revoked_idx", columns: []string{"expires_at", "revoked_at", "id"}}},
	"m6_share_download_policies":      {{name: "PRIMARY", unique: true, columns: []string{"share_id"}}},
	"m6_share_counters":               {{name: "PRIMARY", unique: true, columns: []string{"share_id"}}},
	"m6_runtime_instances":            {{name: "PRIMARY", unique: true, columns: []string{"fencing_token"}}, {name: "m6_runtime_instances_instance_id_uq", unique: true, columns: []string{"instance_id"}}, {name: "m6_runtime_instances_current_marker_uq", unique: true, columns: []string{"current_marker"}}, {name: "m6_runtime_instances_instance_fence_uq", unique: true, columns: []string{"instance_id", "fencing_token"}}},
	"m6_transfer_attempts":            {{name: "PRIMARY", unique: true, columns: []string{"id"}}, {name: "m6_transfer_attempts_id_share_uq", unique: true, columns: []string{"id", "share_id"}}, {name: "m6_transfer_attempts_state_fence_expiry_idx", columns: []string{"state", "runtime_fencing_token", "admission_expires_at", "id"}}, {name: "m6_transfer_attempts_share_state_idx", columns: []string{"share_id", "state", "id"}}, {name: "m6_transfer_attempts_resource_state_idx", columns: []string{"resource_id", "state", "id"}}, {name: "m6_transfer_attempts_share_owner_idx", columns: []string{"share_id", "owner_user_id"}}, {name: "m6_transfer_attempts_resource_owner_idx", columns: []string{"resource_id", "owner_user_id"}}, {name: "m6_transfer_attempts_blob_owner_idx", columns: []string{"blob_id", "owner_user_id"}}, {name: "m6_transfer_attempts_runtime_idx", columns: []string{"runtime_instance_id", "runtime_fencing_token"}}},
	"m6_share_access_events":          {{name: "PRIMARY", unique: true, columns: []string{"event_id"}}, {name: "m6_share_access_events_attempt_uq", unique: true, columns: []string{"transfer_attempt_id"}}, {name: "m6_share_access_events_attempt_share_idx", columns: []string{"transfer_attempt_id", "share_id"}}, {name: "m6_share_access_events_share_id_idx", columns: []string{"share_id"}}},
	"m6_share_authority":              {{name: "PRIMARY", unique: true, columns: []string{"id"}}, {name: "m6_share_authority_cutover_event_uq", unique: true, columns: []string{"cutover_event_id"}}},
	"storage_quota_accounts":          {{name: "PRIMARY", unique: true, columns: []string{"user_id"}}},
	"storage_quota_reservations":      {{name: "PRIMARY", unique: true, columns: []string{"id"}}, {name: "storage_quota_reservations_purpose_subject_uq", unique: true, columns: []string{"purpose", "subject_id"}}, {name: "storage_quota_reservations_user_state_idx", columns: []string{"user_id", "state", "id"}}, {name: "storage_quota_reservations_expiry_idx", columns: []string{"state", "expires_at", "id"}}},
	"storage_quota_objects":           {{name: "PRIMARY", unique: true, columns: []string{"id"}}, {name: "storage_quota_objects_target_uq", unique: true, columns: []string{"target_type", "target_id"}}, {name: "storage_quota_objects_user_state_idx", columns: []string{"user_id", "state", "id"}}},
	"transfer_buckets":                {{name: "PRIMARY", unique: true, columns: []string{"owner_user_id", "period_start_utc"}}, {name: "transfer_buckets_period_idx", columns: []string{"period_start_utc", "owner_user_id"}}},
	"traffic_attempts":                {{name: "PRIMARY", unique: true, columns: []string{"id"}}, {name: "traffic_attempts_share_attempt_uq", unique: true, columns: []string{"share_transfer_attempt_id"}}, {name: "traffic_attempts_state_runtime_idx", columns: []string{"state", "runtime_fencing_token", "id"}}, {name: "traffic_attempts_resource_owner_idx", columns: []string{"resource_id", "owner_user_id"}}, {name: "traffic_attempts_blob_owner_idx", columns: []string{"content_blob_id", "owner_user_id"}}, {name: "traffic_attempts_runtime_idx", columns: []string{"runtime_instance_id", "runtime_fencing_token"}}},
	"traffic_attempt_reservations":    {{name: "PRIMARY", unique: true, columns: []string{"traffic_attempt_id"}}, {name: "traffic_attempt_reservations_period_idx", columns: []string{"period_start_utc", "settlement_state", "traffic_attempt_id"}}},
	"recycle_entries":                 {{name: "PRIMARY", unique: true, columns: []string{"resource_id"}}, {name: "recycle_entries_resource_owner_idx", columns: []string{"resource_id", "owner_user_id"}}, {name: "recycle_entries_state_purge_after_idx", columns: []string{"state", "purge_after", "resource_id"}}},
	"purge_jobs":                      {{name: "PRIMARY", unique: true, columns: []string{"id"}}, {name: "purge_jobs_blob_id_uq", unique: true, columns: []string{"blob_id"}}, {name: "purge_jobs_resource_id_idx", columns: []string{"resource_id"}}, {name: "purge_jobs_state_claim_expires_idx", columns: []string{"state", "claim_expires_at", "id"}}},
	"resource_derivatives":            {{name: "PRIMARY", unique: true, columns: []string{"id"}}, {name: "resource_derivatives_blob_id_uq", unique: true, columns: []string{"blob_id"}}, {name: "resource_derivatives_resource_kind_generator_uq", unique: true, columns: []string{"resource_id", "kind", "generator_version"}}},
	"site_indexing_setting":           {{name: "PRIMARY", unique: true, columns: []string{"id"}}},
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
	"m3_groups":                       {{unique: true, columns: []string{"system_key"}}, {unique: true, columns: []string{"name"}}, {name: "m3_groups_status_id_idx", columns: []string{"status", "id"}}},
	"m3_user_group_memberships":       {{name: "m3_user_group_memberships_group_user_idx", columns: []string{"group_id", "user_id"}}},
	"m3_user_policy_overrides":        {},
	"m3_api_tokens":                   {{unique: true, columns: []string{"lookup_id"}}, {name: "m3_api_tokens_user_id_idx", columns: []string{"user_id", "id"}}, {name: "m3_api_tokens_expiry_revoked_idx", columns: []string{"expires_at", "revoked_at"}}},
	"m3_api_token_scopes":             {{unique: true, columns: []string{"token_id", "scope"}}},
	"m3_api_token_authority":          {{unique: true, columns: []string{"cutover_event_id"}}},
	"m4_folders":                      {{name: "m4_folders_root_owner_uq", unique: true, columns: []string{"root_owner_user_id"}}, {name: "m4_folders_id_owner_uq", unique: true, columns: []string{"id", "owner_user_id"}}, {name: "m4_folders_owner_parent_active_name_uq", unique: true, columns: []string{"owner_user_id", "parent_folder_id", "active_name"}}, {name: "m4_folders_parent_owner_idx", columns: []string{"parent_folder_id", "owner_user_id"}}},
	"m4_blobs":                        {{name: "m4_blobs_source_intake_uq", unique: true, columns: []string{"source_intake_id"}}, {name: "m4_blobs_storage_key_uq", unique: true, columns: []string{"storage_key"}}, {name: "m4_blobs_artifact_id_uq", unique: true, columns: []string{"artifact_id"}}, {name: "m4_blobs_artifact_identity_uq", unique: true, columns: []string{"artifact_identity"}}, {name: "m4_blobs_id_owner_uq", unique: true, columns: []string{"id", "owner_user_id"}}, {name: "m4_blobs_owner_user_id_idx", columns: []string{"owner_user_id"}}},
	"m4_resources":                    {{name: "m4_resources_legacy_m2_uq", unique: true, columns: []string{"legacy_m2_resource_id"}}, {name: "m4_resources_blob_uq", unique: true, columns: []string{"blob_id"}}, {name: "m4_resources_id_owner_uq", unique: true, columns: []string{"id", "owner_user_id"}}, {name: "m4_resources_folder_owner_idx", columns: []string{"folder_id", "owner_user_id"}}, {name: "m4_resources_blob_owner_idx", columns: []string{"blob_id", "owner_user_id"}}},
	"m4_tags":                         {{name: "m4_tags_id_owner_uq", unique: true, columns: []string{"id", "owner_user_id"}}, {name: "m4_tags_owner_name_uq", unique: true, columns: []string{"owner_user_id", "name"}}},
	"m4_resource_tags":                {{unique: true, columns: []string{"resource_id", "tag_id"}}, {name: "m4_resource_tags_resource_owner_idx", columns: []string{"resource_id", "owner_user_id"}}, {name: "m4_resource_tags_tag_owner_idx", columns: []string{"tag_id", "owner_user_id"}}},
	"m4_content_authority":            {{name: "m4_content_authority_cutover_event_uq", unique: true, columns: []string{"cutover_event_id"}}},
	"m5_publications":                 {{unique: true, columns: []string{"public_id"}}, {name: "m5_publications_id_resource_uq", unique: true, columns: []string{"id", "resource_id"}}, {name: "m5_publications_state_published_id_idx", columns: []string{"state", "published_at", "id"}}, {name: "m5_publications_resource_owner_idx", columns: []string{"resource_id", "owner_user_id"}}, {name: "m5_publications_owner_user_id_idx", columns: []string{"owner_user_id"}}, {name: "m5_publications_publisher_user_id_idx", columns: []string{"publisher_user_id"}}},
	"m5_publication_public_ids":       {{unique: true, columns: []string{"public_id"}}, {name: "m5_publication_public_ids_publication_id_idx", columns: []string{"publication_id"}}},
	"m5_publication_heads":            {{unique: true, columns: []string{"publication_id"}}, {name: "m5_publication_heads_publication_resource_idx", columns: []string{"publication_id", "resource_id"}}},
	"m5_publication_blocks":           {{name: "m5_publication_blocks_blocked_by_user_id_idx", columns: []string{"blocked_by_user_id"}}, {name: "m5_publication_blocks_cleared_by_user_id_idx", columns: []string{"cleared_by_user_id"}}},
	"m5_publication_counters":         {{name: "m5_publication_counters_view_count_idx", columns: []string{"view_count", "publication_id"}}, {name: "m5_publication_counters_download_count_idx", columns: []string{"download_count", "publication_id"}}},
	"m5_publication_access_events":    {{unique: true, columns: []string{"event_id"}}, {name: "m5_publication_access_events_publication_kind_event_idx", columns: []string{"publication_id", "kind", "event_id"}}},
	"m6_shares":                       {{unique: true, columns: []string{"token_hmac"}}, {name: "m6_shares_id_owner_uq", unique: true, columns: []string{"id", "owner_user_id"}}, {name: "m6_shares_owner_user_id_idx", columns: []string{"owner_user_id", "id"}}, {name: "m6_shares_resource_id_idx", columns: []string{"resource_id", "id"}}, {name: "m6_shares_folder_id_idx", columns: []string{"folder_id", "id"}}, {name: "m6_shares_expiry_revoked_idx", columns: []string{"expires_at", "revoked_at", "id"}}},
	"m6_share_download_policies":      {},
	"m6_share_counters":               {},
	"m6_runtime_instances":            {{unique: true, columns: []string{"instance_id"}}, {unique: true, columns: []string{"current_marker"}}, {name: "m6_runtime_instances_instance_fence_uq", unique: true, columns: []string{"instance_id", "fencing_token"}}},
	"m6_transfer_attempts":            {{unique: true, columns: []string{"id"}}, {name: "m6_transfer_attempts_id_share_uq", unique: true, columns: []string{"id", "share_id"}}, {name: "m6_transfer_attempts_state_fence_expiry_idx", columns: []string{"state", "runtime_fencing_token", "admission_expires_at", "id"}}, {name: "m6_transfer_attempts_share_state_idx", columns: []string{"share_id", "state", "id"}}, {name: "m6_transfer_attempts_resource_state_idx", columns: []string{"resource_id", "state", "id"}}},
	"m6_share_access_events":          {{unique: true, columns: []string{"event_id"}}, {name: "m6_share_access_events_attempt_uq", unique: true, columns: []string{"transfer_attempt_id"}}, {name: "m6_share_access_events_attempt_share_idx", columns: []string{"transfer_attempt_id", "share_id"}}},
	"m6_share_authority":              {{unique: true, columns: []string{"cutover_event_id"}}},
	"storage_quota_accounts":          {},
	"storage_quota_reservations":      {{name: "storage_quota_reservations_purpose_subject_uq", unique: true, columns: []string{"purpose", "subject_id"}}, {name: "storage_quota_reservations_user_state_idx", columns: []string{"user_id", "state", "id"}}, {name: "storage_quota_reservations_expiry_idx", columns: []string{"state", "expires_at", "id"}}},
	"storage_quota_objects":           {{name: "storage_quota_objects_target_uq", unique: true, columns: []string{"target_type", "target_id"}}, {name: "storage_quota_objects_user_state_idx", columns: []string{"user_id", "state", "id"}}},
	"transfer_buckets":                {{unique: true, columns: []string{"owner_user_id", "period_start_utc"}}, {name: "transfer_buckets_period_idx", columns: []string{"period_start_utc", "owner_user_id"}}},
	"traffic_attempts":                {{unique: true, columns: []string{"id"}}, {unique: true, columns: []string{"share_transfer_attempt_id"}}, {name: "traffic_attempts_state_runtime_idx", columns: []string{"state", "runtime_fencing_token", "id"}}, {name: "traffic_attempts_resource_owner_idx", columns: []string{"resource_id", "owner_user_id"}}, {name: "traffic_attempts_blob_owner_idx", columns: []string{"content_blob_id", "owner_user_id"}}, {name: "traffic_attempts_runtime_idx", columns: []string{"runtime_instance_id", "runtime_fencing_token"}}},
	"traffic_attempt_reservations":    {{unique: true, columns: []string{"traffic_attempt_id"}}, {name: "traffic_attempt_reservations_period_idx", columns: []string{"period_start_utc", "settlement_state", "traffic_attempt_id"}}},
	"recycle_entries":                 {{name: "recycle_entries_state_purge_after_idx", columns: []string{"state", "purge_after", "resource_id"}}},
	"purge_jobs":                      {{unique: true, columns: []string{"blob_id"}}, {name: "purge_jobs_state_claim_expires_idx", columns: []string{"state", "claim_expires_at", "id"}}},
	"resource_derivatives":            {{unique: true, columns: []string{"blob_id"}}, {name: "resource_derivatives_resource_kind_generator_uq", unique: true, columns: []string{"resource_id", "kind", "generator_version"}}},
	"site_indexing_setting":           {},
}
