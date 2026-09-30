package migrate

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

type schemaQueryer interface {
	QueryContext(context.Context, string, ...interface{}) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...interface{}) *sql.Row
}

var schemaColumns = map[string][]string{
	"schema_migrations":               {"version", "name", "checksum", "dirty", "applied_at"},
	"schema_migration_lock":           {"id"},
	"m1_install_state":                {"id", "installed_at", "global_epoch", "created_at", "updated_at"},
	"m1_http_listener_control":        {"id", "contract_version", "operator_binding", "desired_state", "state_version", "projection_binding", "updated_at"},
	"m1_users":                        {"id", "username", "password_hash", "reset_required", "role", "status", "auth_version", "created_at", "updated_at"},
	"m1_sessions":                     {"id", "lookup_id", "secret_hmac", "csrf_hmac", "user_id", "idle_expires_at", "absolute_expires_at", "last_seen_at", "revoked_at", "auth_version", "global_epoch", "created_at"},
	"m1_api_tokens":                   {"id", "lookup_id", "secret_hmac", "key_id", "user_id", "auth_version", "name", "scopes", "expires_at", "revoked_at", "last_used_at", "created_at"},
	"m1_audit_head":                   {"id", "last_event_id", "last_event_hash", "anchor_hmac", "updated_at"},
	"m1_audit_events":                 {"event_id", "occurred_at", "actor_user_id", "auth_method", "target_type", "target_id", "action", "result", "reason", "request_id", "source_channel", "before_json", "after_json", "previous_hash", "event_hash"},
	"m1_upload_intakes":               {"id", "lookup_id", "user_id", "original_filename", "storage_key", "artifact_id", "content_type", "expected_size", "received_size", "content_sha256", "status", "expires_at", "created_at", "updated_at", "artifact_expected", "artifact_identity"},
	"m1_quota_reservations":           {"id", "intake_id", "user_id", "reserved_bytes", "expires_at", "released_at", "created_at"},
	"m2_resources":                    {"id", "owner_id", "status", "deleted_at", "created_at", "updated_at"},
	"m2_resource_projection_versions": {"resource_id", "binding_version"},
	"m2_resource_shares":              {"id", "resource_id", "creator_user_id", "token_hmac", "key_id", "expires_at", "revoked_at", "created_at", "updated_at"},
	"m3_groups":                       {"id", "system_key", "name", "status", "policy_version", "can_login", "can_upload_web", "can_upload_api", "can_publish_public", "can_create_private_share", "can_share_folder", "can_create_api_token", "storage_quota_bytes", "max_file_size_bytes", "max_file_count", "monthly_egress_bytes", "download_bandwidth_bps", "max_share_lifetime_seconds", "max_share_downloads", "created_at", "updated_at"},
	"m3_user_group_memberships":       {"user_id", "group_id", "created_at", "updated_at"},
	"m3_user_policy_overrides":        {"user_id", "policy_version", "can_login", "can_upload_web", "can_upload_api", "can_publish_public", "can_create_private_share", "can_share_folder", "can_create_api_token", "storage_quota_bytes", "max_file_size_bytes", "max_file_count", "monthly_egress_bytes", "download_bandwidth_bps", "max_share_lifetime_seconds", "max_share_downloads", "created_at", "updated_at"},
	"m3_api_tokens":                   {"id", "lookup_id", "secret_hmac", "key_id", "user_id", "auth_version", "name", "expires_at", "revoked_at", "last_used_at", "created_at"},
	"m3_api_token_scopes":             {"token_id", "scope"},
	"m3_api_token_authority":          {"id", "contract_version", "legacy_v1_state", "v2_state", "cutover_event_id", "legacy_inventory_digest", "projection_binding", "updated_at"},
	"m4_folders":                      {"id", "owner_user_id", "parent_folder_id", "root_owner_user_id", "name", "active_name", "status", "created_at", "updated_at", "recycled_at"},
	"m4_blobs":                        {"id", "owner_user_id", "source_intake_id", "storage_key", "artifact_id", "artifact_identity", "size_bytes", "sha256", "declared_mime", "detected_mime", "state", "created_at"},
	"m4_resources":                    {"id", "legacy_m2_resource_id", "owner_user_id", "folder_id", "blob_id", "name", "title", "description", "kind", "state", "created_at", "updated_at", "recycled_at"},
	"m4_tags":                         {"id", "owner_user_id", "name", "created_at", "updated_at"},
	"m4_resource_tags":                {"resource_id", "tag_id", "owner_user_id", "created_at"},
	"m4_content_authority":            {"id", "contract_version", "legacy_m2_state", "v2_state", "cutover_event_id", "legacy_inventory_digest", "projection_binding", "updated_at"},
	"m5_publications":                 {"id", "resource_id", "owner_user_id", "publisher_user_id", "public_id", "state", "published_at", "unpublished_at", "hidden_at", "revoked_at", "updated_at"},
	"m5_publication_public_ids":       {"public_id", "publication_id", "issued_at", "superseded_at"},
	"m5_publication_heads":            {"resource_id", "publication_id", "updated_at"},
	"m5_publication_blocks":           {"resource_id", "blocked_by_user_id", "reason", "blocked_at", "cleared_by_user_id", "cleared_at", "updated_at"},
	"m5_publication_counters":         {"publication_id", "view_count", "download_count", "updated_at"},
	"m5_publication_access_events":    {"event_id", "publication_id", "kind", "occurred_at"},
	"m6_shares":                       {"id", "owner_user_id", "creator_user_id", "target_type", "resource_id", "folder_id", "token_hmac", "key_id", "sharer_display_name_snapshot", "expires_at", "revoked_at", "revocation_cause", "version", "created_at", "updated_at"},
	"m6_share_download_policies":      {"share_id", "max_downloads", "consumed_downloads", "reserved_downloads", "version", "updated_at"},
	"m6_share_counters":               {"share_id", "page_view_count", "download_count", "updated_at"},
	"m6_runtime_instances":            {"fencing_token", "instance_id", "current_marker", "state", "started_at", "heartbeat_at", "lease_expires_at", "stopped_at", "updated_at"},
	"m6_transfer_attempts":            {"id", "share_id", "resource_id", "owner_user_id", "blob_id", "response_size_bytes", "blob_sha256", "artifact_identity", "admitted_share_version", "runtime_instance_id", "runtime_fencing_token", "state", "state_version", "admission_expires_at", "write_intent_at", "created_at", "finalized_at", "updated_at"},
	"m6_share_access_events":          {"event_id", "share_id", "transfer_attempt_id", "kind", "occurred_at"},
	"m6_share_authority":              {"id", "contract_version", "legacy_m2_state", "v2_state", "cutover_event_id", "legacy_share_id_cutoff", "legacy_inventory_digest", "projection_binding", "updated_at"},
	"storage_quota_accounts":          {"user_id", "policy_version", "limit_bytes", "limit_count", "committed_bytes", "reserved_bytes", "committed_count", "reserved_count", "version", "updated_at"},
	"storage_quota_reservations":      {"id", "user_id", "purpose", "subject_id", "reserved_bytes", "reserved_count", "state", "expires_at", "finalized_at"},
	"storage_quota_objects":           {"id", "user_id", "target_type", "target_id", "charged_bytes", "charged_count", "state", "accounted_at", "released_at"},
	"transfer_buckets":                {"owner_user_id", "period_start_utc", "period_end_utc", "policy_version", "limit_bytes", "committed_bytes", "reserved_bytes", "version"},
	"traffic_attempts":                {"id", "share_transfer_attempt_id", "source_type", "resource_id", "owner_user_id", "content_blob_id", "runtime_instance_id", "runtime_fencing_token", "state", "created_at", "write_intent_at", "finalized_at"},
	"traffic_attempt_reservations":    {"traffic_attempt_id", "period_start_utc", "reserved_bytes", "actual_bytes", "settlement_state", "updated_at"},
	"recycle_entries":                 {"resource_id", "owner_user_id", "recycled_at", "purge_after", "state"},
	"purge_jobs":                      {"id", "resource_id", "blob_id", "state", "claim_id", "claim_expires_at", "expected_storage_key", "expected_artifact_id", "expected_artifact_identity", "expected_size", "expected_sha256", "updated_at"},
	"resource_derivatives":            {"id", "resource_id", "blob_id", "kind", "generator_version", "width", "height", "created_at"},
	"site_indexing_setting":           {"id", "enabled", "version"},
}

var requiredUniqueColumns = map[string][][]string{
	"m1_users":                     {{"username"}},
	"m1_sessions":                  {{"lookup_id"}},
	"m1_api_tokens":                {{"lookup_id"}},
	"m1_audit_events":              {{"event_hash"}},
	"m1_upload_intakes":            {{"lookup_id"}, {"storage_key"}, {"artifact_id"}},
	"m1_quota_reservations":        {{"intake_id"}},
	"m2_resource_shares":           {{"token_hmac"}},
	"m3_groups":                    {{"system_key"}, {"name"}},
	"m3_api_tokens":                {{"lookup_id"}},
	"m3_api_token_scopes":          {{"token_id", "scope"}},
	"m3_api_token_authority":       {{"cutover_event_id"}},
	"m4_folders":                   {{"root_owner_user_id"}, {"id", "owner_user_id"}, {"owner_user_id", "parent_folder_id", "active_name"}},
	"m4_blobs":                     {{"source_intake_id"}, {"storage_key"}, {"artifact_id"}, {"artifact_identity"}, {"id", "owner_user_id"}},
	"m4_resources":                 {{"legacy_m2_resource_id"}, {"blob_id"}, {"id", "owner_user_id"}},
	"m4_tags":                      {{"id", "owner_user_id"}, {"owner_user_id", "name"}},
	"m4_resource_tags":             {{"resource_id", "tag_id"}},
	"m4_content_authority":         {{"cutover_event_id"}},
	"m5_publications":              {{"public_id"}, {"id", "resource_id"}},
	"m5_publication_public_ids":    {{"public_id"}},
	"m5_publication_heads":         {{"publication_id"}},
	"m5_publication_access_events": {{"event_id"}},
	"m6_shares":                    {{"token_hmac"}, {"id", "owner_user_id"}},
	"m6_runtime_instances":         {{"instance_id"}, {"current_marker"}, {"instance_id", "fencing_token"}},
	"m6_transfer_attempts":         {{"id"}, {"id", "share_id"}},
	"m6_share_access_events":       {{"event_id"}, {"transfer_attempt_id"}},
	"m6_share_authority":           {{"cutover_event_id"}},
	"storage_quota_reservations":   {{"purpose", "subject_id"}},
	"storage_quota_objects":        {{"target_type", "target_id"}},
	"transfer_buckets":             {{"owner_user_id", "period_start_utc"}},
	"traffic_attempts":             {{"id"}, {"share_transfer_attempt_id"}},
	"traffic_attempt_reservations": {{"traffic_attempt_id"}},
	"purge_jobs":                   {{"blob_id"}},
	"resource_derivatives":         {{"blob_id"}, {"resource_id", "kind", "generator_version"}},
}

type foreignKeySpec struct {
	name, table, column, referencedTable, referencedColumn, onUpdate, onDelete string
}

type mysqlSchemaPrivilege struct {
	pattern   string
	privilege string
}

const (
	mysqlExecutableGuardSchema  = "gfp_guard"
	mysqlExecutableGuardRoutine = "executable_objects_v1"
	mysqlExecutableGuardMarker  = "gfp-executable-guard-v1"
	mysqlApplicationAccount     = "gfp_app@%"
)

var requiredMySQLSchemaPrivileges = map[string]bool{
	"ALTER":      true,
	"CREATE":     true,
	"DELETE":     true,
	"DROP":       true,
	"INDEX":      true,
	"INSERT":     true,
	"REFERENCES": true,
	"SELECT":     true,
	"UPDATE":     true,
}

var requiredMySQLGlobalPrivileges = map[string]bool{
	"SHOW_ROUTINE": true,
	"USAGE":        true,
}

var requiredForeignKeys = []foreignKeySpec{
	{name: "m1_sessions_user_fk", table: "m1_sessions", column: "user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "SET NULL"},
	{name: "m1_api_tokens_user_fk", table: "m1_api_tokens", column: "user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "CASCADE"},
	{name: "m1_upload_intakes_user_fk", table: "m1_upload_intakes", column: "user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "SET NULL"},
	{name: "m1_quota_reservations_intake_fk", table: "m1_quota_reservations", column: "intake_id", referencedTable: "m1_upload_intakes", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "CASCADE"},
	{name: "m1_quota_reservations_user_fk", table: "m1_quota_reservations", column: "user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "SET NULL"},
	{name: "m2_resources_intake_fk", table: "m2_resources", column: "id", referencedTable: "m1_upload_intakes", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m2_resources_owner_fk", table: "m2_resources", column: "owner_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m2_resource_shares_resource_fk", table: "m2_resource_shares", column: "resource_id", referencedTable: "m2_resources", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "CASCADE"},
	{name: "m2_resource_shares_creator_fk", table: "m2_resource_shares", column: "creator_user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m2_resource_projection_versions_resource_fk", table: "m2_resource_projection_versions", column: "resource_id", referencedTable: "m2_resources", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "CASCADE"},
	{name: "m3_user_group_memberships_user_fk", table: "m3_user_group_memberships", column: "user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "CASCADE"},
	{name: "m3_user_group_memberships_group_fk", table: "m3_user_group_memberships", column: "group_id", referencedTable: "m3_groups", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m3_user_policy_overrides_user_fk", table: "m3_user_policy_overrides", column: "user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "CASCADE"},
	{name: "m3_api_tokens_user_fk", table: "m3_api_tokens", column: "user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "CASCADE"},
	{name: "m3_api_token_scopes_token_fk", table: "m3_api_token_scopes", column: "token_id", referencedTable: "m3_api_tokens", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "CASCADE"},
	{name: "m3_api_token_authority_cutover_event_fk", table: "m3_api_token_authority", column: "cutover_event_id", referencedTable: "m1_audit_events", referencedColumn: "event_id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m4_folders_owner_fk", table: "m4_folders", column: "owner_user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m4_folders_parent_owner_fk", table: "m4_folders", column: "parent_folder_id", referencedTable: "m4_folders", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m4_folders_parent_owner_fk", table: "m4_folders", column: "owner_user_id", referencedTable: "m4_folders", referencedColumn: "owner_user_id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m4_blobs_source_intake_fk", table: "m4_blobs", column: "source_intake_id", referencedTable: "m1_upload_intakes", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m4_blobs_owner_fk", table: "m4_blobs", column: "owner_user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m4_resources_folder_owner_fk", table: "m4_resources", column: "folder_id", referencedTable: "m4_folders", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m4_resources_folder_owner_fk", table: "m4_resources", column: "owner_user_id", referencedTable: "m4_folders", referencedColumn: "owner_user_id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m4_resources_blob_owner_fk", table: "m4_resources", column: "blob_id", referencedTable: "m4_blobs", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m4_resources_blob_owner_fk", table: "m4_resources", column: "owner_user_id", referencedTable: "m4_blobs", referencedColumn: "owner_user_id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m4_resources_legacy_m2_fk", table: "m4_resources", column: "legacy_m2_resource_id", referencedTable: "m2_resources", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m4_tags_owner_fk", table: "m4_tags", column: "owner_user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m4_resource_tags_resource_owner_fk", table: "m4_resource_tags", column: "resource_id", referencedTable: "m4_resources", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "CASCADE"},
	{name: "m4_resource_tags_resource_owner_fk", table: "m4_resource_tags", column: "owner_user_id", referencedTable: "m4_resources", referencedColumn: "owner_user_id", onUpdate: "NO ACTION", onDelete: "CASCADE"},
	{name: "m4_resource_tags_tag_owner_fk", table: "m4_resource_tags", column: "tag_id", referencedTable: "m4_tags", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "CASCADE"},
	{name: "m4_resource_tags_tag_owner_fk", table: "m4_resource_tags", column: "owner_user_id", referencedTable: "m4_tags", referencedColumn: "owner_user_id", onUpdate: "NO ACTION", onDelete: "CASCADE"},
	{name: "m4_content_authority_cutover_event_fk", table: "m4_content_authority", column: "cutover_event_id", referencedTable: "m1_audit_events", referencedColumn: "event_id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m5_publications_resource_owner_fk", table: "m5_publications", column: "resource_id", referencedTable: "m4_resources", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m5_publications_resource_owner_fk", table: "m5_publications", column: "owner_user_id", referencedTable: "m4_resources", referencedColumn: "owner_user_id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m5_publications_owner_fk", table: "m5_publications", column: "owner_user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m5_publications_publisher_fk", table: "m5_publications", column: "publisher_user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m5_publication_public_ids_publication_fk", table: "m5_publication_public_ids", column: "publication_id", referencedTable: "m5_publications", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m5_publication_heads_publication_resource_fk", table: "m5_publication_heads", column: "publication_id", referencedTable: "m5_publications", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m5_publication_heads_publication_resource_fk", table: "m5_publication_heads", column: "resource_id", referencedTable: "m5_publications", referencedColumn: "resource_id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m5_publication_heads_resource_fk", table: "m5_publication_heads", column: "resource_id", referencedTable: "m4_resources", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m5_publication_blocks_resource_fk", table: "m5_publication_blocks", column: "resource_id", referencedTable: "m4_resources", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m5_publication_blocks_blocked_by_user_fk", table: "m5_publication_blocks", column: "blocked_by_user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m5_publication_blocks_cleared_by_user_fk", table: "m5_publication_blocks", column: "cleared_by_user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m5_publication_counters_publication_fk", table: "m5_publication_counters", column: "publication_id", referencedTable: "m5_publications", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m5_publication_access_events_publication_fk", table: "m5_publication_access_events", column: "publication_id", referencedTable: "m5_publications", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m6_shares_owner_fk", table: "m6_shares", column: "owner_user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m6_shares_creator_fk", table: "m6_shares", column: "creator_user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m6_shares_resource_owner_fk", table: "m6_shares", column: "resource_id", referencedTable: "m4_resources", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m6_shares_resource_owner_fk", table: "m6_shares", column: "owner_user_id", referencedTable: "m4_resources", referencedColumn: "owner_user_id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m6_shares_folder_owner_fk", table: "m6_shares", column: "folder_id", referencedTable: "m4_folders", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m6_shares_folder_owner_fk", table: "m6_shares", column: "owner_user_id", referencedTable: "m4_folders", referencedColumn: "owner_user_id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m6_share_download_policies_share_fk", table: "m6_share_download_policies", column: "share_id", referencedTable: "m6_shares", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m6_share_counters_share_fk", table: "m6_share_counters", column: "share_id", referencedTable: "m6_shares", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m6_transfer_attempts_share_owner_fk", table: "m6_transfer_attempts", column: "share_id", referencedTable: "m6_shares", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m6_transfer_attempts_share_owner_fk", table: "m6_transfer_attempts", column: "owner_user_id", referencedTable: "m6_shares", referencedColumn: "owner_user_id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m6_transfer_attempts_resource_owner_fk", table: "m6_transfer_attempts", column: "resource_id", referencedTable: "m4_resources", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m6_transfer_attempts_resource_owner_fk", table: "m6_transfer_attempts", column: "owner_user_id", referencedTable: "m4_resources", referencedColumn: "owner_user_id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m6_transfer_attempts_blob_owner_fk", table: "m6_transfer_attempts", column: "blob_id", referencedTable: "m4_blobs", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m6_transfer_attempts_blob_owner_fk", table: "m6_transfer_attempts", column: "owner_user_id", referencedTable: "m4_blobs", referencedColumn: "owner_user_id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m6_transfer_attempts_runtime_fk", table: "m6_transfer_attempts", column: "runtime_instance_id", referencedTable: "m6_runtime_instances", referencedColumn: "instance_id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m6_transfer_attempts_runtime_fk", table: "m6_transfer_attempts", column: "runtime_fencing_token", referencedTable: "m6_runtime_instances", referencedColumn: "fencing_token", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m6_share_access_events_share_fk", table: "m6_share_access_events", column: "share_id", referencedTable: "m6_shares", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m6_share_access_events_attempt_share_fk", table: "m6_share_access_events", column: "transfer_attempt_id", referencedTable: "m6_transfer_attempts", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m6_share_access_events_attempt_share_fk", table: "m6_share_access_events", column: "share_id", referencedTable: "m6_transfer_attempts", referencedColumn: "share_id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "m6_share_authority_cutover_event_fk", table: "m6_share_authority", column: "cutover_event_id", referencedTable: "m1_audit_events", referencedColumn: "event_id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "storage_quota_accounts_user_fk", table: "storage_quota_accounts", column: "user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "storage_quota_reservations_user_fk", table: "storage_quota_reservations", column: "user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "storage_quota_objects_user_fk", table: "storage_quota_objects", column: "user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "transfer_buckets_owner_fk", table: "transfer_buckets", column: "owner_user_id", referencedTable: "m1_users", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "traffic_attempts_share_fk", table: "traffic_attempts", column: "share_transfer_attempt_id", referencedTable: "m6_transfer_attempts", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "traffic_attempts_resource_fk", table: "traffic_attempts", column: "resource_id", referencedTable: "m4_resources", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "traffic_attempts_resource_fk", table: "traffic_attempts", column: "owner_user_id", referencedTable: "m4_resources", referencedColumn: "owner_user_id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "traffic_attempts_blob_fk", table: "traffic_attempts", column: "content_blob_id", referencedTable: "m4_blobs", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "traffic_attempts_blob_fk", table: "traffic_attempts", column: "owner_user_id", referencedTable: "m4_blobs", referencedColumn: "owner_user_id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "traffic_attempts_runtime_fk", table: "traffic_attempts", column: "runtime_instance_id", referencedTable: "m6_runtime_instances", referencedColumn: "instance_id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "traffic_attempts_runtime_fk", table: "traffic_attempts", column: "runtime_fencing_token", referencedTable: "m6_runtime_instances", referencedColumn: "fencing_token", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "traffic_attempt_reservations_attempt_fk", table: "traffic_attempt_reservations", column: "traffic_attempt_id", referencedTable: "traffic_attempts", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "recycle_entries_resource_owner_fk", table: "recycle_entries", column: "resource_id", referencedTable: "m4_resources", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "recycle_entries_resource_owner_fk", table: "recycle_entries", column: "owner_user_id", referencedTable: "m4_resources", referencedColumn: "owner_user_id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "purge_jobs_resource_fk", table: "purge_jobs", column: "resource_id", referencedTable: "m4_resources", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "purge_jobs_blob_fk", table: "purge_jobs", column: "blob_id", referencedTable: "m4_blobs", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "resource_derivatives_resource_fk", table: "resource_derivatives", column: "resource_id", referencedTable: "m4_resources", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
	{name: "resource_derivatives_blob_fk", table: "resource_derivatives", column: "blob_id", referencedTable: "m4_blobs", referencedColumn: "id", onUpdate: "NO ACTION", onDelete: "RESTRICT"},
}

var requiredCheckFragments = map[string][]string{
	"m1_install_state":                {"id=1"},
	"m1_http_listener_control":        {"typeof(id)='integer'andid=1", "typeof(contract_version)='integer'andcontract_version=1", "typeof(operator_binding)='blob'andlength(operator_binding)=32", "typeof(desired_state)='text'anddesired_statein('enabled','disabled')", "typeof(state_version)='integer'andstate_version>0", "typeof(projection_binding)='blob'andlength(projection_binding)=32", "typeof(updated_at)='integer'andupdated_at>0"},
	"m1_audit_head":                   {"id=1"},
	"m1_users":                        {"reset_requiredin(0,1)", "rolein('admin','user')", "statusin('active','disabled')"},
	"m1_upload_intakes":               {"expected_size>=0", "received_size>=0", "statusin('reserved','staged','failed')", "artifact_expectedin(0,1)"},
	"m1_quota_reservations":           {"reserved_bytes>=0"},
	"m2_resources":                    {"statusin('active','deleted')", "(status='active'anddeleted_atisnull)or(status='deleted'anddeleted_atisnotnull)"},
	"m2_resource_projection_versions": {"binding_version=1"},
	"m2_resource_shares":              {"typeof(token_hmac)='blob'andlength(token_hmac)=32", "length(cast(key_idasblob))between1and64", "key_idnotglob'*[^ -~]*'"},
	"m3_groups":                       {"system_keyisnullor(typeof(system_key)='text'andsystem_keyin('default_admin','default_user'))", "typeof(name)='text'andlength(name)<=255", "typeof(status)='text'andstatusin('active','disabled')", "typeof(policy_version)='integer'andpolicy_version>0", "typeof(created_at)='integer'andcreated_at>0", "typeof(updated_at)='integer'andupdated_at>=created_at"},
	"m3_user_group_memberships":       {"typeof(created_at)='integer'andcreated_at>0", "typeof(updated_at)='integer'andupdated_at>=created_at"},
	"m3_user_policy_overrides":        {"typeof(policy_version)='integer'andpolicy_version>0", "typeof(created_at)='integer'andcreated_at>0", "typeof(updated_at)='integer'andupdated_at>=created_at"},
	"m3_api_tokens":                   {"typeof(lookup_id)='blob'andlength(lookup_id)=16", "typeof(secret_hmac)='blob'andlength(secret_hmac)=32", "length(cast(key_idasblob))between1and64", "key_idnotglob'*[^ -~]*'", "typeof(auth_version)='integer'andauth_version>0", "typeof(name)='text'andlength(name)between1and255", "typeof(expires_at)='integer'andexpires_at>created_at", "typeof(created_at)='integer'andcreated_at>0"},
	"m3_api_token_scopes":             {"typeof(token_id)='integer'andtoken_id>0", "typeof(scope)='text'andscopein('upload:file','upload:image','publish:public')"},
	"m3_api_token_authority":          {"typeof(id)='integer'andid=1", "typeof(contract_version)='integer'andcontract_version=1", "typeof(legacy_v1_state)='text'andlegacy_v1_state='disabled'", "typeof(v2_state)='text'andv2_state='enabled'", "typeof(cutover_event_id)='integer'andcutover_event_id>0", "length(cast(legacy_inventory_digestasblob))=64", "legacy_inventory_digestnotglob'*[^0-9a-f]*'", "typeof(projection_binding)='blob'andlength(projection_binding)=32", "typeof(updated_at)='integer'andupdated_at>0"},
	"m4_folders":                      {"typeof(owner_user_id)='integer'andowner_user_id>0", "parent_folder_idisnullor(typeof(parent_folder_id)='integer'andparent_folder_id>0)", "root_owner_user_idisnullor(typeof(root_owner_user_id)='integer'androot_owner_user_id>0)", "nameisnullor(typeof(name)='text'andlength(name)between1and255)", "active_nameisnullor(typeof(active_name)='text'andlength(active_name)between1and255)", "typeof(status)='text'andstatusin('active','recycled')", "typeof(created_at)='integer'andcreated_at>0", "typeof(updated_at)='integer'andupdated_at>=created_at", "recycled_atisnullor(typeof(recycled_at)='integer'andrecycled_at>0)", "parent_folder_idisnullandroot_owner_user_id=owner_user_idandnameisnullandactive_nameisnullandstatus='active'andrecycled_atisnull"},
	"m4_blobs":                        {"typeof(id)='integer'andid>0", "typeof(owner_user_id)='integer'andowner_user_id>0", "typeof(source_intake_id)='integer'andsource_intake_id>0", "length(cast(storage_keyasblob))=64", "storage_keynotglob'*[^ -~]*'", "length(cast(artifact_idasblob))=64", "artifact_idnotglob'*[^ -~]*'", "length(cast(artifact_identityasblob))=48", "artifact_identitynotglob'*[^ -~]*'", "typeof(size_bytes)='integer'andsize_bytes>=0", "typeof(sha256)='blob'andlength(sha256)=32", "typeof(declared_mime)='text'andlength(declared_mime)between1and255", "detected_mimeisnullor(typeof(detected_mime)='text'andlength(detected_mime)between1and255)", "typeof(state)='text'andstatein('accounted','quarantined','purged')", "typeof(created_at)='integer'andcreated_at>0", "id=source_intake_id"},
	"m4_resources":                    {"typeof(id)='integer'andid>0", "typeof(legacy_m2_resource_id)='integer'andlegacy_m2_resource_id>0", "typeof(owner_user_id)='integer'andowner_user_id>0", "typeof(folder_id)='integer'andfolder_id>0", "typeof(blob_id)='integer'andblob_id>0", "typeof(name)='text'andlength(name)between1and1024", "typeof(title)='text'andlength(title)<=255", "typeof(description)='text'andlength(description)<=4096", "typeof(kind)='text'andkindin('file','text')", "typeof(state)='text'andstatein('active','recycled')", "typeof(created_at)='integer'andcreated_at>0", "typeof(updated_at)='integer'andupdated_at>=created_at", "recycled_atisnullor(typeof(recycled_at)='integer'andrecycled_at>0)", "id=legacy_m2_resource_id", "(state='active'andrecycled_atisnull)or(state='recycled'andrecycled_at>=created_at)"},
	"m4_tags":                         {"typeof(owner_user_id)='integer'andowner_user_id>0", "typeof(name)='text'andlength(name)between1and255", "typeof(created_at)='integer'andcreated_at>0", "typeof(updated_at)='integer'andupdated_at>=created_at"},
	"m4_resource_tags":                {"typeof(resource_id)='integer'andresource_id>0", "typeof(tag_id)='integer'andtag_id>0", "typeof(owner_user_id)='integer'andowner_user_id>0", "typeof(created_at)='integer'andcreated_at>0"},
	"m4_content_authority":            {"typeof(id)='integer'andid=1", "typeof(contract_version)='integer'andcontract_version=1", "typeof(legacy_m2_state)='text'andlegacy_m2_state='projection_only'", "typeof(v2_state)='text'andv2_state='enabled'", "typeof(cutover_event_id)='integer'andcutover_event_id>0", "length(cast(legacy_inventory_digestasblob))=64", "legacy_inventory_digestnotglob'*[^0-9a-f]*'", "typeof(projection_binding)='blob'andlength(projection_binding)=32", "typeof(updated_at)='integer'andupdated_at>0"},
	"m5_publications":                 {"typeof(id)='integer'andid>0", "typeof(resource_id)='integer'andresource_id>0", "typeof(owner_user_id)='integer'andowner_user_id>0", "typeof(publisher_user_id)='integer'andpublisher_user_id>0", "length(cast(public_idasblob))=43", "public_idnotglob'*[^A-Za-z0-9_-]*'", "typeof(state)='text'andstatein('active','unpublished','hidden','revoked')", "typeof(published_at)='integer'andpublished_at>0", "typeof(updated_at)='integer'andupdated_at>=published_at", "state='active'andunpublished_atisnullandhidden_atisnullandrevoked_atisnull", "state='unpublished'andunpublished_at>=published_atandhidden_atisnullandrevoked_atisnull", "state='hidden'andunpublished_atisnullandhidden_at>=published_atandrevoked_atisnull", "state='revoked'andunpublished_atisnullandhidden_atisnullandrevoked_at>=published_at"},
	"m5_publication_public_ids":       {"length(cast(public_idasblob))=43", "public_idnotglob'*[^A-Za-z0-9_-]*'", "typeof(publication_id)='integer'andpublication_id>0", "typeof(issued_at)='integer'andissued_at>0", "superseded_atisnullor(typeof(superseded_at)='integer'andsuperseded_at>=issued_at)"},
	"m5_publication_heads":            {"typeof(resource_id)='integer'andresource_id>0", "typeof(publication_id)='integer'andpublication_id>0", "typeof(updated_at)='integer'andupdated_at>0"},
	"m5_publication_blocks":           {"typeof(resource_id)='integer'andresource_id>0", "typeof(blocked_by_user_id)='integer'andblocked_by_user_id>0", "typeof(reason)='text'andlength(reason)between1and1024", "typeof(blocked_at)='integer'andblocked_at>0", "cleared_by_user_idisnullor(typeof(cleared_by_user_id)='integer'andcleared_by_user_id>0)", "cleared_atisnullor(typeof(cleared_at)='integer'andcleared_at>0)", "typeof(updated_at)='integer'andupdated_at>=coalesce(cleared_at,blocked_at)", "updated_at>=blocked_at", "(cleared_by_user_idisnullandcleared_atisnull)or(cleared_by_user_idisnotnullandcleared_atisnotnull)", "cleared_atisnullorcleared_at>=blocked_at"},
	"m5_publication_counters":         {"typeof(publication_id)='integer'andpublication_id>0", "typeof(view_count)='integer'andview_count>=0", "typeof(download_count)='integer'anddownload_count>=0", "typeof(updated_at)='integer'andupdated_at>0"},
	"m5_publication_access_events":    {"length(cast(event_idasblob))=43", "event_idnotglob'*[^A-Za-z0-9_-]*'", "typeof(publication_id)='integer'andpublication_id>0", "typeof(kind)='text'andkindin('view','download')", "typeof(occurred_at)='integer'andoccurred_at>0"},
	"m6_shares":                       {"typeof(id)='integer'andid>0", "typeof(owner_user_id)='integer'andowner_user_id>0", "typeof(creator_user_id)='integer'andcreator_user_id>0", "typeof(target_type)='text'andtarget_typein('resource','folder')", "resource_idisnullor(typeof(resource_id)='integer'andresource_id>0)", "folder_idisnullor(typeof(folder_id)='integer'andfolder_id>0)", "typeof(token_hmac)='blob'andlength(token_hmac)=32", "length(cast(key_idasblob))between1and64", "key_idnotglob'*[^ -~]*'", "typeof(sharer_display_name_snapshot)='text'andlength(sharer_display_name_snapshot)between1and191", "typeof(expires_at)='integer'andexpires_at>created_at", "revoked_atisnullor(typeof(revoked_at)='integer'andrevoked_at>=created_at)", "revocation_causeisnullor(typeof(revocation_cause)='text'andrevocation_causein('owner','account_disable','resource_recycle','restore'))", "typeof(version)='integer'andversion>0", "owner_user_id=creator_user_id", "target_type='resource'andresource_idisnotnullandfolder_idisnull", "target_type='folder'andresource_idisnullandfolder_idisnotnull", "revoked_atisnullandrevocation_causeisnullandversion=1andupdated_at=created_at", "revoked_atisnotnullandrevocation_causein('owner','account_disable','resource_recycle','restore')andrevoked_at>=created_atandversion=2andupdated_at=revoked_at"},
	"m6_share_download_policies":      {"typeof(share_id)='integer'andshare_id>0", "max_downloadsisnullor(typeof(max_downloads)='integer'andmax_downloads>0)", "typeof(consumed_downloads)='integer'andconsumed_downloads>=0", "typeof(reserved_downloads)='integer'andreserved_downloads>=0", "typeof(version)='integer'andversion>0", "typeof(updated_at)='integer'andupdated_at>0", "max_downloadsisnullor(consumed_downloads<=max_downloadsandreserved_downloads<=max_downloads-consumed_downloads)"},
	"m6_share_counters":               {"typeof(share_id)='integer'andshare_id>0", "typeof(page_view_count)='integer'andpage_view_count>=0", "typeof(download_count)='integer'anddownload_count>=0", "typeof(updated_at)='integer'andupdated_at>0"},
	"m6_runtime_instances":            {"typeof(fencing_token)='integer'andfencing_token>0", "length(cast(instance_idasblob))=43", "instance_idnotglob'*[^A-Za-z0-9_-]*'", "current_markerisnullor(typeof(current_marker)='integer'andcurrent_marker=1)", "typeof(state)='text'andstatein('active','released','expired')", "typeof(started_at)='integer'andstarted_at>0", "typeof(heartbeat_at)='integer'andheartbeat_at>=started_at", "typeof(lease_expires_at)='integer'andlease_expires_at>started_at", "state='active'andcurrent_marker=1andstopped_atisnullandstarted_at<=heartbeat_atandheartbeat_at<lease_expires_atandupdated_at=heartbeat_at", "state='released'andcurrent_markerisnullandstopped_atisnotnullandstopped_at>=heartbeat_atandheartbeat_at>=started_atandupdated_at=stopped_at", "state='expired'andcurrent_markerisnullandstopped_atisnotnullandstopped_at>=heartbeat_atandheartbeat_at>=started_atandupdated_at=stopped_at"},
	"m6_transfer_attempts":            {"length(cast(idasblob))=43", "idnotglob'*[^A-Za-z0-9_-]*'", "typeof(share_id)='integer'andshare_id>0", "typeof(resource_id)='integer'andresource_id>0", "typeof(owner_user_id)='integer'andowner_user_id>0", "typeof(blob_id)='integer'andblob_id>0", "typeof(response_size_bytes)='integer'andresponse_size_bytes>=0", "typeof(blob_sha256)='blob'andlength(blob_sha256)=32", "length(cast(artifact_identityasblob))=48", "artifact_identitynotglob'*[^0-9a-f]*'", "typeof(admitted_share_version)='integer'andadmitted_share_version>0", "length(cast(runtime_instance_idasblob))=43", "runtime_instance_idnotglob'*[^A-Za-z0-9_-]*'", "typeof(runtime_fencing_token)='integer'andruntime_fencing_token>0", "typeof(state)='text'andstatein('admitted','released_prewrite','write_intent','completed','interrupted','unknown')", "typeof(state_version)='integer'andstate_version>0", "typeof(admission_expires_at)='integer'andadmission_expires_at>created_at", "state='admitted'andstate_version=1andwrite_intent_atisnullandfinalized_atisnullandupdated_at=created_at", "state='released_prewrite'andstate_version=2andwrite_intent_atisnullandfinalized_at>=created_atandupdated_at=finalized_at", "state='write_intent'andstate_version=2andwrite_intent_at>=created_atandfinalized_atisnullandupdated_at=write_intent_at", "statein('completed','interrupted','unknown')andstate_version=3andwrite_intent_at>=created_atandfinalized_at>=write_intent_atandupdated_at=finalized_at"},
	"m6_share_access_events":          {"length(cast(event_idasblob))=43", "event_idnotglob'*[^A-Za-z0-9_-]*'", "typeof(share_id)='integer'andshare_id>0", "transfer_attempt_idisnullor(typeof(transfer_attempt_id)='text'andlength(cast(transfer_attempt_idasblob))=43andtransfer_attempt_idnotglob'*[^A-Za-z0-9_-]*')", "typeof(kind)='text'andkindin('page_view','download')", "typeof(occurred_at)='integer'andoccurred_at>0", "kind='page_view'andtransfer_attempt_idisnull", "kind='download'andtransfer_attempt_idisnotnullandevent_id=transfer_attempt_id"},
	"m6_share_authority":              {"typeof(id)='integer'andid=1", "typeof(contract_version)='integer'andcontract_version=1", "typeof(legacy_m2_state)='text'andlegacy_m2_state='disabled'", "typeof(v2_state)='text'andv2_state='enabled'", "typeof(cutover_event_id)='integer'andcutover_event_id>0", "typeof(legacy_share_id_cutoff)='integer'andlegacy_share_id_cutoff>=0", "length(cast(legacy_inventory_digestasblob))=64", "legacy_inventory_digestnotglob'*[^0-9a-f]*'", "typeof(projection_binding)='blob'andlength(projection_binding)=32", "typeof(updated_at)='integer'andupdated_at>0"},
	"storage_quota_accounts":          {"typeof(user_id)='integer'anduser_id>0", "typeof(policy_version)='integer'andpolicy_version>0", "typeof(limit_bytes)='integer'andlimit_bytes>=0", "typeof(limit_count)='integer'andlimit_count>=0", "typeof(committed_bytes)='integer'andcommitted_bytes>=0", "typeof(reserved_bytes)='integer'andreserved_bytes>=0", "typeof(committed_count)='integer'andcommitted_count>=0", "typeof(reserved_count)='integer'andreserved_count>=0", "typeof(version)='integer'andversion>0", "typeof(updated_at)='integer'andupdated_at>0"},
	"storage_quota_reservations":      {"typeof(id)='integer'andid>0", "typeof(user_id)='integer'anduser_id>0", "typeof(purpose)='text'andpurposein('upload','derivative')", "typeof(subject_id)='integer'andsubject_id>0", "typeof(reserved_bytes)='integer'andreserved_bytes>=0", "typeof(reserved_count)='integer'andreserved_count>=0", "typeof(state)='text'andstatein('active','committed','released','unknown')", "typeof(expires_at)='integer'andexpires_at>0"},
	"storage_quota_objects":           {"typeof(id)='integer'andid>0", "typeof(user_id)='integer'anduser_id>0", "typeof(target_type)='text'andtarget_typein('resource','derivative')", "typeof(target_id)='integer'andtarget_id>0", "typeof(charged_bytes)='integer'andcharged_bytes>=0", "typeof(charged_count)='integer'andcharged_count>=0", "typeof(state)='text'andstatein('accounted','released')", "typeof(accounted_at)='integer'andaccounted_at>0"},
	"transfer_buckets":                {"typeof(owner_user_id)='integer'andowner_user_id>0", "typeof(period_start_utc)='integer'andperiod_start_utc>0", "typeof(period_end_utc)='integer'andperiod_end_utc>period_start_utc", "typeof(policy_version)='integer'andpolicy_version>0", "typeof(limit_bytes)='integer'andlimit_bytes>=0", "typeof(committed_bytes)='integer'andcommitted_bytes>=0", "typeof(reserved_bytes)='integer'andreserved_bytes>=0", "typeof(version)='integer'andversion>0", "limit_bytes=0or(committed_bytes<=limit_bytesandreserved_bytes<=limit_bytes-committed_bytes)"},
	"traffic_attempts":                {"length(cast(idasblob))=43", "share_transfer_attempt_idisnullor(typeof(share_transfer_attempt_id)='text'andlength(cast(share_transfer_attempt_idasblob))=43", "source_typein('share_download','share_thumbnail','publication_download','publication_thumbnail','authenticated_download')", "typeof(resource_id)='integer'andresource_id>0", "typeof(owner_user_id)='integer'andowner_user_id>0", "typeof(content_blob_id)='integer'andcontent_blob_id>0", "length(cast(runtime_instance_idasblob))=43", "typeof(runtime_fencing_token)='integer'andruntime_fencing_token>0", "statein('admitted','released_prewrite','write_intent','completed','interrupted','unknown')", "typeof(created_at)='integer'andcreated_at>0", "source_type='share_download'andshare_transfer_attempt_id=id", "state='admitted'andwrite_intent_atisnullandfinalized_atisnull"},
	"traffic_attempt_reservations":    {"length(cast(traffic_attempt_idasblob))=43", "typeof(period_start_utc)='integer'andperiod_start_utc>0", "typeof(reserved_bytes)='integer'andreserved_bytes>=0", "typeof(actual_bytes)='integer'andactual_bytes>=0andactual_bytes<=reserved_bytes", "settlement_statein('active','settled','unknown')", "typeof(updated_at)='integer'andupdated_at>0"},
	"recycle_entries":                 {"typeof(resource_id)='integer'andresource_id>0", "typeof(owner_user_id)='integer'andowner_user_id>0", "typeof(recycled_at)='integer'andrecycled_at>0", "typeof(purge_after)='integer'andpurge_after>=recycled_at", "statein('recycled','restored','purge_pending','purged')"},
	"purge_jobs":                      {"typeof(id)='integer'andid>0", "typeof(resource_id)='integer'andresource_id>0", "typeof(blob_id)='integer'andblob_id>0", "statein('pending','claimed','purge_intent','purged','reconcile_required')", "claim_expires_atisnullor(typeof(claim_expires_at)='integer'andclaim_expires_at>0)", "length(cast(expected_storage_keyasblob))=64", "expected_storage_keynotglob'*[^ -~]*'", "length(cast(expected_artifact_idasblob))=64", "expected_artifact_idnotglob'*[^ -~]*'", "length(cast(expected_artifact_identityasblob))=48", "expected_artifact_identitynotglob'*[^ -~]*'", "typeof(expected_size)='integer'andexpected_size>=0", "typeof(expected_sha256)='blob'andlength(expected_sha256)=32", "typeof(updated_at)='integer'andupdated_at>0"},
	"resource_derivatives":            {"typeof(id)='integer'andid>0", "typeof(resource_id)='integer'andresource_id>0", "typeof(blob_id)='integer'andblob_id>0", "typeof(kind)='text'andkind='thumbnail'", "typeof(generator_version)='integer'andgenerator_version>0", "typeof(width)='integer'andwidthbetween1and256", "typeof(height)='integer'andheightbetween1and256", "typeof(created_at)='integer'andcreated_at>0"},
	"site_indexing_setting":           {"typeof(id)='integer'andid=1", "typeof(enabled)='integer'andenabledin(0,1)", "typeof(version)='integer'andversion>0"},
}

// VerifyLiveSchema validates the structures that enforce authentication,
// audit, intake, resource, and transaction invariants. It performs no writes.
func VerifyLiveSchema(ctx context.Context, db *sql.DB, dialect Dialect) error {
	if db == nil {
		return ErrNilDatabase
	}
	if err := validateDialect(dialect); err != nil {
		return err
	}
	if ctx == nil {
		return &SchemaDriftError{Object: "context", Detail: "nil context"}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if dialect == SQLite {
		return verifySQLiteSchema(ctx, db)
	}
	return verifyMySQLSchema(ctx, db)
}

// VerifyCatalogPrefixSchema verifies the exact schema produced by the first
// applied migrations. Startup uses it before applying pending migrations so
// upgrade SQL never runs against an altered historical schema.
func VerifyCatalogPrefixSchema(ctx context.Context, db *sql.DB, dialect Dialect, applied int) error {
	if db == nil {
		return ErrNilDatabase
	}
	if err := validateDialect(dialect); err != nil {
		return err
	}
	if ctx == nil {
		return &SchemaDriftError{Object: "context", Detail: "nil context"}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if applied < 1 || applied > len(initialCatalog) {
		return &SchemaDriftError{Object: "migration prefix", Detail: "applied version is outside the catalog"}
	}
	if dialect == SQLite {
		return verifySQLiteCatalogPrefix(ctx, db, applied)
	}
	return verifyMySQLCatalogPrefix(ctx, db, applied)
}

// VerifyEmptyLedgerSchema admits the only safe MySQL initialization residue:
// an exact, empty migration ledger left by an implicit DDL commit before v1.
func VerifyEmptyLedgerSchema(ctx context.Context, db *sql.DB, dialect Dialect) error {
	if db == nil {
		return ErrNilDatabase
	}
	if err := validateDialect(dialect); err != nil {
		return err
	}
	if ctx == nil {
		return &SchemaDriftError{Object: "context", Detail: "nil context"}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if dialect != MySQL {
		return &SchemaDriftError{Object: "empty migration ledger", Detail: "resumable empty ledgers are supported only for MySQL implicit DDL commits"}
	}
	compatibility, err := InspectMySQLCompatibility(ctx, db)
	if err != nil {
		return err
	}
	if err := verifyMySQLExecutableObjectAuthority(ctx, db, compatibility); err != nil {
		return err
	}
	return verifyEmptyMySQLLedgerWith(ctx, db, compatibility)
}

func verifyEmptyMySQLLedgerWith(ctx context.Context, db schemaQueryer, compatibility MySQLCompatibility) error {
	rows, err := db.QueryContext(ctx, `SELECT table_name, engine, row_format, table_collation FROM information_schema.tables WHERE table_schema = DATABASE() ORDER BY table_name`)
	if err != nil {
		return schemaQueryError("empty migration ledger", err)
	}
	defer rows.Close()
	var tables int
	for rows.Next() {
		var table, engine, rowFormat, collation string
		if err := rows.Scan(&table, &engine, &rowFormat, &collation); err != nil {
			return schemaQueryError("empty migration ledger", err)
		}
		tables++
		if table != "schema_migrations" || !strings.EqualFold(engine, "InnoDB") || !strings.EqualFold(rowFormat, "Dynamic") || !strings.EqualFold(collation, "utf8mb4_bin") {
			return &SchemaDriftError{Object: "empty migration ledger", Detail: "table inventory or storage semantics differ"}
		}
	}
	if err := rows.Err(); err != nil {
		return schemaQueryError("empty migration ledger", err)
	}
	if tables != 1 {
		return &SchemaDriftError{Object: "empty migration ledger", Detail: "table inventory differs"}
	}
	var views, ledgerRows int
	if err := db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM information_schema.views WHERE table_schema = DATABASE()), (SELECT COUNT(*) FROM schema_migrations)`).Scan(&views, &ledgerRows); err != nil {
		return schemaQueryError("empty migration ledger", err)
	}
	if views != 0 || ledgerRows != 0 {
		return &SchemaDriftError{Object: "empty migration ledger", Detail: "ledger is not empty or an executable schema object is present"}
	}
	if err := verifyMySQLColumns(ctx, db, "schema_migrations", expectedMySQLColumns["schema_migrations"]); err != nil {
		return err
	}
	return verifyMySQLTableIndexes(ctx, db, "schema_migrations", expectedMySQLIndexes["schema_migrations"], compatibility)
}

func catalogPrefixTables(applied int, sqlite bool) []string {
	tables := []string{
		"m1_api_tokens", "m1_audit_events", "m1_audit_head", "m1_install_state", "m1_quota_reservations",
		"m1_sessions", "m1_upload_intakes", "m1_users", "schema_migrations",
	}
	if sqlite {
		tables = append(tables, "schema_migration_lock")
	}
	if applied >= 4 {
		tables = append(tables, "m2_resource_shares", "m2_resources")
	}
	if applied >= 5 {
		tables = append(tables, "m2_resource_projection_versions")
	}
	if applied >= 6 {
		tables = append(tables, "m1_http_listener_control")
	}
	if applied >= 7 {
		tables = append(tables, "m3_api_token_authority", "m3_api_token_scopes", "m3_api_tokens", "m3_groups", "m3_user_group_memberships", "m3_user_policy_overrides")
	}
	if applied >= 8 {
		tables = append(tables, "m4_blobs", "m4_content_authority", "m4_folders", "m4_resource_tags", "m4_resources", "m4_tags")
	}
	if applied >= 9 {
		tables = append(tables, "m5_publication_access_events", "m5_publication_blocks", "m5_publication_counters", "m5_publication_heads", "m5_publication_public_ids", "m5_publications")
	}
	if applied >= 10 {
		tables = append(tables, "m6_runtime_instances", "m6_share_access_events", "m6_share_authority", "m6_share_counters", "m6_share_download_policies", "m6_shares", "m6_transfer_attempts")
	}
	if applied >= 11 {
		tables = append(tables, "storage_quota_accounts", "storage_quota_objects", "storage_quota_reservations")
	}
	if applied >= 12 {
		tables = append(tables, "transfer_buckets", "traffic_attempts", "traffic_attempt_reservations")
	}
	if applied >= 13 {
		tables = append(tables, "purge_jobs", "recycle_entries")
	}
	if applied >= 14 {
		tables = append(tables, "resource_derivatives")
	}
	if applied >= 15 {
		tables = append(tables, "site_indexing_setting")
	}
	sort.Strings(tables)
	return tables
}

func catalogPrefixColumns(applied int) map[string][]string {
	result := make(map[string][]string)
	for table, columns := range schemaColumns {
		if applied < 4 && strings.HasPrefix(table, "m2_") {
			continue
		}
		if applied < 5 && table == "m2_resource_projection_versions" {
			continue
		}
		if applied < 6 && table == "m1_http_listener_control" {
			continue
		}
		if applied < 7 && strings.HasPrefix(table, "m3_") {
			continue
		}
		if applied < 8 && strings.HasPrefix(table, "m4_") {
			continue
		}
		if applied < 9 && strings.HasPrefix(table, "m5_") {
			continue
		}
		if applied < 10 && strings.HasPrefix(table, "m6_") {
			continue
		}
		if applied < 11 && strings.HasPrefix(table, "storage_quota_") {
			continue
		}
		if applied < 12 && (table == "transfer_buckets" || strings.HasPrefix(table, "traffic_attempt")) {
			continue
		}
		if applied < 13 && (table == "recycle_entries" || table == "purge_jobs") {
			continue
		}
		if applied < 14 && table == "resource_derivatives" {
			continue
		}
		if applied < 15 && table == "site_indexing_setting" {
			continue
		}
		copyColumns := append([]string(nil), columns...)
		if table == "m1_upload_intakes" && applied < 3 {
			copyColumns = copyColumns[:len(copyColumns)-2]
		}
		result[table] = copyColumns
	}
	return result
}

func catalogPrefixForeignKeys(applied int) []foreignKeySpec {
	count := 5
	if applied >= 4 {
		count = 9
	}
	if applied >= 5 {
		count = 10
	}
	if applied >= 7 {
		count = 16
	}
	if applied >= 8 {
		count = 32
	}
	if applied >= 9 {
		count = 45
	}
	if applied >= 10 {
		count = 65
	}
	if applied >= 11 {
		count = 68
	}
	if applied >= 12 {
		count = 77
	}
	if applied >= 13 {
		count = 81
	}
	if applied >= 14 {
		count = len(requiredForeignKeys)
	}
	return append([]foreignKeySpec(nil), requiredForeignKeys[:count]...)
}

func catalogPrefixMySQLForeignKeys(applied int) []foreignKeySpec {
	result := catalogPrefixForeignKeys(applied)
	for index := range result {
		if result[index].name == "m3_api_token_authority_cutover_event_fk" {
			result[index].onDelete = "NO ACTION"
		}
	}
	return result
}

func verifySQLiteCatalogPrefix(ctx context.Context, db *sql.DB, applied int) error {
	return verifySQLiteCatalogPrefixWith(ctx, db, applied)
}

func verifySQLiteCatalogPrefixWith(ctx context.Context, db schemaQueryer, applied int) error {
	tables, err := queryStrings(ctx, db, `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return schemaQueryError("tables", err)
	}
	if err := compareInventory("tables", tables, catalogPrefixTables(applied, true)); err != nil {
		return err
	}
	views, err := queryStrings(ctx, db, `SELECT name FROM sqlite_master WHERE type = 'view' ORDER BY name`)
	if err != nil {
		return schemaQueryError("views", err)
	}
	if len(views) != 0 {
		return &SchemaDriftError{Object: "views", Detail: "unexpected view present"}
	}
	triggers, err := queryStrings(ctx, db, `SELECT name FROM sqlite_master WHERE type = 'trigger' ORDER BY name`)
	if err != nil {
		return schemaQueryError("triggers", err)
	}
	if len(triggers) != 0 {
		return &SchemaDriftError{Object: "triggers", Detail: "unexpected trigger present"}
	}
	expectedDDL, err := sqliteCatalogPrefixDefinitions(applied)
	if err != nil {
		return err
	}
	for table, columns := range catalogPrefixColumns(applied) {
		actualColumns, err := sqliteColumns(ctx, db, table)
		if err != nil {
			return err
		}
		if err := compareInventory(table+" columns", actualColumns, columns); err != nil {
			return err
		}
		var ddl string
		if err := db.QueryRowContext(ctx, `SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&ddl); err != nil {
			return schemaQueryError(table+" definition", err)
		}
		want, ok := expectedDDL[table]
		if !ok || normalizeDDL(ddl) != normalizeDDL(want) {
			return &SchemaDriftError{Object: table, Detail: "table definition differs from applied catalog prefix"}
		}
	}
	if err := verifySQLiteIndexSet(ctx, db, catalogPrefixSQLiteIndexes(applied), catalogPrefixSQLiteIndexDefinitions(applied)); err != nil {
		return err
	}
	if err := verifySQLiteForeignKeySet(ctx, db, catalogPrefixColumns(applied), catalogPrefixForeignKeys(applied)); err != nil {
		return err
	}
	rows, err := db.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		return schemaQueryError("foreign key check", err)
	}
	defer rows.Close()
	if rows.Next() {
		return &SchemaDriftError{Object: "foreign keys", Detail: "existing rows violate a foreign key"}
	}
	if err := rows.Err(); err != nil {
		return schemaQueryError("foreign key check", err)
	}
	var lockRows, lockMarker int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(CASE WHEN id = 1 THEN 1 ELSE 0 END), 0) FROM schema_migration_lock`).Scan(&lockRows, &lockMarker); err != nil {
		return schemaQueryError("schema migration lock row", err)
	}
	if lockRows != 1 || lockMarker != 1 {
		return &SchemaDriftError{Object: "schema migration lock row", Detail: "lock row inventory differs"}
	}
	return verifySQLiteCatalogPrefixDomains(ctx, db, applied)
}

func verifySQLiteCatalogPrefixDomains(ctx context.Context, db schemaQueryer, applied int) error {
	checks := []struct {
		object string
		query  string
	}{
		{object: "m1_install_state.id", query: `SELECT 1 FROM m1_install_state WHERE id <> 1 LIMIT 1`},
		{object: "m1_audit_head.id", query: `SELECT 1 FROM m1_audit_head WHERE id <> 1 LIMIT 1`},
		{object: "m1_users.reset_required", query: `SELECT 1 FROM m1_users WHERE reset_required NOT IN (0, 1) LIMIT 1`},
		{object: "m1_users.role", query: `SELECT 1 FROM m1_users WHERE role NOT IN ('admin', 'user') LIMIT 1`},
		{object: "m1_users.status", query: `SELECT 1 FROM m1_users WHERE status NOT IN ('active', 'disabled') LIMIT 1`},
		{object: "m1_upload_intakes.status", query: `SELECT 1 FROM m1_upload_intakes WHERE status NOT IN ('reserved', 'staged', 'failed') LIMIT 1`},
		{object: "m1_upload_intakes.expected_size", query: `SELECT 1 FROM m1_upload_intakes WHERE expected_size < 0 LIMIT 1`},
		{object: "m1_upload_intakes.received_size", query: `SELECT 1 FROM m1_upload_intakes WHERE received_size < 0 LIMIT 1`},
		{object: "m1_quota_reservations.reserved_bytes", query: `SELECT 1 FROM m1_quota_reservations WHERE reserved_bytes < 0 LIMIT 1`},
	}
	if applied >= 3 {
		checks = append(checks,
			struct{ object, query string }{object: "m1_upload_intakes.artifact_expected", query: `SELECT 1 FROM m1_upload_intakes WHERE artifact_expected NOT IN (0, 1) OR status = 'staged' AND artifact_expected <> 1 LIMIT 1`},
			struct{ object, query string }{object: "m1_upload_intakes.artifact_identity", query: `SELECT 1 FROM m1_upload_intakes WHERE artifact_identity IS NOT NULL AND (length(artifact_identity) <> 48 OR artifact_identity GLOB '*[^0-9a-f]*' OR status <> 'failed' AND artifact_expected <> 1) LIMIT 1`},
		)
	}
	if applied >= 4 {
		checks = append(checks,
			struct{ object, query string }{object: "m2_resources.state", query: `SELECT 1 FROM m2_resources WHERE status NOT IN ('active', 'deleted') OR status = 'active' AND deleted_at IS NOT NULL OR status = 'deleted' AND deleted_at IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m2_resource_shares.token_hmac", query: `SELECT 1 FROM m2_resource_shares WHERE typeof(token_hmac) <> 'blob' OR length(token_hmac) <> 32 LIMIT 1`},
			struct{ object, query string }{object: "m2_resource_shares.key_id", query: `SELECT 1 FROM m2_resource_shares WHERE typeof(key_id) <> 'text' OR length(CAST(key_id AS BLOB)) NOT BETWEEN 1 AND 64 OR key_id GLOB '*[^ -~]*' LIMIT 1`},
		)
	}
	if applied >= 5 {
		checks = append(checks, struct{ object, query string }{object: "m2_resource_projection_versions.binding_version", query: `SELECT 1 FROM m2_resource_projection_versions WHERE binding_version <> 1 LIMIT 1`})
	}
	for _, check := range checks {
		var present int
		err := db.QueryRowContext(ctx, check.query).Scan(&present)
		if err == nil {
			return &SchemaDriftError{Object: check.object, Detail: "existing row is outside the supported domain"}
		}
		if err != sql.ErrNoRows {
			return schemaQueryError(check.object+" domain", err)
		}
	}
	if applied >= 6 {
		if err := verifyHTTPListenerControlDomain(ctx, db, SQLite); err != nil {
			return err
		}
	}
	if applied >= 7 {
		if err := verifyM3PolicyDomains(ctx, db, SQLite); err != nil {
			return err
		}
	}
	if applied >= 8 {
		if err := verifyM4ContentDomains(ctx, db, SQLite); err != nil {
			return err
		}
	}
	if applied >= 9 {
		if err := verifyM5PublicationDomains(ctx, db, SQLite); err != nil {
			return err
		}
	}
	if applied >= 10 {
		if err := verifyM6ShareTransferDomains(ctx, db, SQLite); err != nil {
			return err
		}
	}
	if applied >= 12 {
		if applied < 13 {
			return verifyTrafficDomains(ctx, db, SQLite)
		}
		if err := verifyTrafficDomains(ctx, db, SQLite); err != nil {
			return err
		}
	}
	if applied >= 13 {
		if err := verifyRecyclePurgeDomains(ctx, db, SQLite); err != nil {
			return err
		}
	}
	if applied >= 14 {
		if err := verifyResourceDerivativeDomains(ctx, db, SQLite); err != nil {
			return err
		}
	}
	if applied >= 15 {
		return verifySiteIndexingDomain(ctx, db)
	}
	return nil
}

func sqliteCatalogPrefixDefinitions(applied int) (map[string]string, error) {
	expected := map[string]string{"schema_migrations": sqliteLedgerSQL, "schema_migration_lock": sqliteLockSQL}
	for index := 0; index < applied; index++ {
		statements, err := initialCatalog[index].Statements(SQLite)
		if err != nil {
			return nil, err
		}
		for _, statement := range statements {
			for table := range catalogPrefixColumns(applied) {
				if strings.HasPrefix(statement, "CREATE TABLE "+table+" ") {
					expected[table] = statement
					continue
				}
				prefix := "ALTER TABLE " + table + " ADD COLUMN "
				if !strings.HasPrefix(statement, prefix) {
					continue
				}
				definition, ok := expected[table]
				if !ok {
					return nil, &SchemaDriftError{Object: table, Detail: "add-column migration precedes table creation"}
				}
				insertion := strings.LastIndex(definition, "\n    FOREIGN KEY")
				if insertion < 0 {
					insertion = strings.LastIndex(definition, ")")
				}
				if insertion < 0 {
					return nil, &SchemaDriftError{Object: table, Detail: "catalog table definition is malformed"}
				}
				expected[table] = definition[:insertion] + "\n    " + strings.TrimPrefix(statement, prefix) + "," + definition[insertion:]
			}
		}
	}
	return expected, nil
}

func catalogPrefixSQLiteIndexes(applied int) map[string][]indexSpec {
	result := make(map[string][]indexSpec)
	for table, indexes := range expectedSQLiteIndexes {
		if applied < 4 && strings.HasPrefix(table, "m2_") {
			continue
		}
		if applied < 5 && table == "m2_resource_projection_versions" {
			continue
		}
		if applied < 6 && table == "m1_http_listener_control" {
			continue
		}
		if applied < 7 && strings.HasPrefix(table, "m3_") {
			continue
		}
		if applied < 8 && strings.HasPrefix(table, "m4_") {
			continue
		}
		if applied < 9 && strings.HasPrefix(table, "m5_") {
			continue
		}
		if applied < 10 && strings.HasPrefix(table, "m6_") {
			continue
		}
		if applied < 11 && strings.HasPrefix(table, "storage_quota_") {
			continue
		}
		if applied < 12 && (table == "transfer_buckets" || strings.HasPrefix(table, "traffic_attempt")) {
			continue
		}
		if applied < 13 && (table == "recycle_entries" || table == "purge_jobs") {
			continue
		}
		if applied < 14 && table == "resource_derivatives" {
			continue
		}
		if applied < 15 && table == "site_indexing_setting" {
			continue
		}
		result[table] = append([]indexSpec(nil), indexes...)
	}
	return result
}

func catalogPrefixSQLiteIndexDefinitions(applied int) map[string]string {
	result := make(map[string]string)
	for _, migration := range initialCatalog[:applied] {
		for _, statement := range migration.sqlite {
			fields := strings.Fields(statement)
			if len(fields) >= 3 && strings.EqualFold(fields[0], "CREATE") && strings.EqualFold(fields[1], "INDEX") {
				result[fields[2]] = statement
			}
			if len(fields) >= 4 && strings.EqualFold(fields[0], "CREATE") && strings.EqualFold(fields[1], "UNIQUE") && strings.EqualFold(fields[2], "INDEX") {
				result[fields[3]] = statement
			}
		}
	}
	return result
}

func verifySQLiteIndexSet(ctx context.Context, db schemaQueryer, expectedByTable map[string][]indexSpec, expectedDefinitions map[string]string) error {
	for table, expected := range expectedByTable {
		rows, err := db.QueryContext(ctx, `PRAGMA index_list("`+table+`")`)
		if err != nil {
			return schemaQueryError(table+" indexes", err)
		}
		type sqliteIndex struct {
			name, origin string
			unique       bool
		}
		var indexes []sqliteIndex
		for rows.Next() {
			var sequence, unique, partial int
			var name, origin string
			if err := rows.Scan(&sequence, &name, &unique, &origin, &partial); err != nil {
				_ = rows.Close()
				return schemaQueryError(table+" indexes", err)
			}
			if partial != 0 {
				_ = rows.Close()
				return &SchemaDriftError{Object: table + " indexes", Detail: "partial index is not allowed"}
			}
			indexes = append(indexes, sqliteIndex{name: name, origin: origin, unique: unique == 1})
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return schemaQueryError(table+" indexes", err)
		}
		if err := rows.Close(); err != nil {
			return schemaQueryError(table+" indexes", err)
		}
		var actual []indexSpec
		for _, index := range indexes {
			columns, err := queryStrings(ctx, db, `SELECT name FROM pragma_index_info(?) ORDER BY seqno`, index.name)
			if err != nil {
				return schemaQueryError(table+" indexes", err)
			}
			name := ""
			if index.origin == "c" {
				name = index.name
				var definition string
				if err := db.QueryRowContext(ctx, `SELECT sql FROM sqlite_master WHERE type = 'index' AND name = ?`, index.name).Scan(&definition); err != nil {
					return schemaQueryError(table+" indexes", err)
				}
				if normalizeDDL(definition) != normalizeDDL(expectedDefinitions[index.name]) {
					return &SchemaDriftError{Object: index.name, Detail: "index definition differs from applied catalog prefix"}
				}
			}
			actual = append(actual, indexSpec{name: name, unique: index.unique, columns: columns})
		}
		if err := compareIndexSpecs(table+" indexes", actual, expected, true); err != nil {
			return err
		}
	}
	return nil
}

func verifySQLiteForeignKeySet(ctx context.Context, db schemaQueryer, columns map[string][]string, expected []foreignKeySpec) error {
	var actual []foreignKeySpec
	for table := range columns {
		rows, err := db.QueryContext(ctx, `PRAGMA foreign_key_list("`+table+`")`)
		if err != nil {
			return schemaQueryError(table+" foreign keys", err)
		}
		for rows.Next() {
			var id, sequence int
			var referencedTable, column, referencedColumn, onUpdate, onDelete, match string
			if err := rows.Scan(&id, &sequence, &referencedTable, &column, &referencedColumn, &onUpdate, &onDelete, &match); err != nil {
				_ = rows.Close()
				return schemaQueryError(table+" foreign keys", err)
			}
			actual = append(actual, foreignKeySpec{table: table, column: column, referencedTable: referencedTable, referencedColumn: referencedColumn, onUpdate: strings.ToUpper(onUpdate), onDelete: strings.ToUpper(onDelete)})
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return schemaQueryError(table+" foreign keys", err)
		}
		if err := rows.Close(); err != nil {
			return schemaQueryError(table+" foreign keys", err)
		}
	}
	return compareForeignKeySet(actual, expected)
}

func verifyMySQLCatalogPrefix(ctx context.Context, db *sql.DB, applied int) error {
	compatibility, err := InspectMySQLCompatibility(ctx, db)
	if err != nil {
		return err
	}
	if err := verifyMySQLExecutableObjectAuthority(ctx, db, compatibility); err != nil {
		return err
	}
	return verifyMySQLCatalogPrefixWith(ctx, db, applied, compatibility)
}

func verifyMySQLCatalogPrefixWith(ctx context.Context, db schemaQueryer, applied int, compatibility MySQLCompatibility) error {
	rows, err := db.QueryContext(ctx, `SELECT table_name, engine, row_format, table_collation FROM information_schema.tables WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE' ORDER BY table_name`)
	if err != nil {
		return schemaQueryError("tables", err)
	}
	var tables []string
	for rows.Next() {
		var table, engine, rowFormat, collation string
		if err := rows.Scan(&table, &engine, &rowFormat, &collation); err != nil {
			_ = rows.Close()
			return schemaQueryError("tables", err)
		}
		tables = append(tables, table)
		if !strings.EqualFold(engine, "InnoDB") || !strings.EqualFold(rowFormat, "Dynamic") || !strings.EqualFold(collation, "utf8mb4_bin") {
			_ = rows.Close()
			return &SchemaDriftError{Object: table, Detail: "table storage semantics differ from the catalog"}
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return schemaQueryError("tables", err)
	}
	if err := rows.Close(); err != nil {
		return schemaQueryError("tables", err)
	}
	if err := compareInventory("tables", tables, catalogPrefixTables(applied, false)); err != nil {
		return err
	}
	views, err := queryStrings(ctx, db, `SELECT table_name FROM information_schema.views WHERE table_schema = DATABASE() ORDER BY table_name`)
	if err != nil {
		return schemaQueryError("views", err)
	}
	if len(views) != 0 {
		return &SchemaDriftError{Object: "views", Detail: "unexpected view present"}
	}
	for table, expected := range catalogPrefixMySQLColumns(applied) {
		if err := verifyMySQLColumns(ctx, db, table, expected); err != nil {
			return err
		}
	}
	if err := verifyMySQLIndexSet(ctx, db, catalogPrefixMySQLIndexes(applied), compatibility); err != nil {
		return err
	}
	if err := verifyMySQLForeignKeySet(ctx, db, catalogPrefixMySQLForeignKeys(applied)); err != nil {
		return err
	}
	if err := verifyMySQLForeignKeyPrefixRows(ctx, db, applied); err != nil {
		return err
	}
	if compatibility.EnforcedCheckConstraint && applied < 4 {
		var checkCount int64
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.table_constraints WHERE table_schema = DATABASE() AND constraint_type = 'CHECK'`).Scan(&checkCount); err != nil {
			return schemaQueryError("checks", err)
		}
		if checkCount != 0 {
			return &SchemaDriftError{Object: "checks", Detail: "unexpected check constraint present before resource migration"}
		}
	}
	if compatibility.EnforcedCheckConstraint && applied >= 4 {
		if err := verifyMySQLChecksForVersion(ctx, db, applied); err != nil {
			return err
		}
	}
	return verifyMySQLCatalogPrefixDomains(ctx, db, applied)
}

func catalogPrefixMySQLColumns(applied int) map[string][]mysqlColumnSpec {
	result := make(map[string][]mysqlColumnSpec)
	for table, columns := range expectedMySQLColumns {
		if applied < 4 && strings.HasPrefix(table, "m2_") {
			continue
		}
		if applied < 5 && table == "m2_resource_projection_versions" {
			continue
		}
		if applied < 6 && table == "m1_http_listener_control" {
			continue
		}
		if applied < 7 && strings.HasPrefix(table, "m3_") {
			continue
		}
		if applied < 8 && strings.HasPrefix(table, "m4_") {
			continue
		}
		if applied < 9 && strings.HasPrefix(table, "m5_") {
			continue
		}
		if applied < 10 && strings.HasPrefix(table, "m6_") {
			continue
		}
		if applied < 11 && strings.HasPrefix(table, "storage_quota_") {
			continue
		}
		if applied < 12 && (table == "transfer_buckets" || strings.HasPrefix(table, "traffic_attempt")) {
			continue
		}
		if applied < 13 && (table == "recycle_entries" || table == "purge_jobs") {
			continue
		}
		if applied < 14 && table == "resource_derivatives" {
			continue
		}
		if applied < 15 && table == "site_indexing_setting" {
			continue
		}
		copyColumns := append([]mysqlColumnSpec(nil), columns...)
		if table == "m1_api_tokens" && applied < 2 {
			copyColumns[8].nullable = true
		}
		if table == "m1_upload_intakes" && applied < 3 {
			copyColumns = copyColumns[:len(copyColumns)-2]
		}
		result[table] = copyColumns
	}
	return result
}

func catalogPrefixMySQLIndexes(applied int) map[string][]indexSpec {
	result := make(map[string][]indexSpec)
	for table, indexes := range expectedMySQLIndexes {
		if applied < 4 && strings.HasPrefix(table, "m2_") {
			continue
		}
		if applied < 5 && table == "m2_resource_projection_versions" {
			continue
		}
		if applied < 6 && table == "m1_http_listener_control" {
			continue
		}
		if applied < 7 && strings.HasPrefix(table, "m3_") {
			continue
		}
		if applied < 8 && strings.HasPrefix(table, "m4_") {
			continue
		}
		if applied < 9 && strings.HasPrefix(table, "m5_") {
			continue
		}
		if applied < 10 && strings.HasPrefix(table, "m6_") {
			continue
		}
		if applied < 11 && strings.HasPrefix(table, "storage_quota_") {
			continue
		}
		if applied < 12 && (table == "transfer_buckets" || strings.HasPrefix(table, "traffic_attempt")) {
			continue
		}
		if applied < 13 && (table == "recycle_entries" || table == "purge_jobs") {
			continue
		}
		if applied < 14 && table == "resource_derivatives" {
			continue
		}
		if applied < 15 && table == "site_indexing_setting" {
			continue
		}
		result[table] = append([]indexSpec(nil), indexes...)
	}
	return result
}

func verifyMySQLIndexSet(ctx context.Context, db schemaQueryer, expectedByTable map[string][]indexSpec, compatibility MySQLCompatibility) error {
	for table, expected := range expectedByTable {
		if err := verifyMySQLTableIndexes(ctx, db, table, expected, compatibility); err != nil {
			return err
		}
	}
	return nil
}

func verifyMySQLForeignKeySet(ctx context.Context, db schemaQueryer, expected []foreignKeySpec) error {
	rows, err := db.QueryContext(ctx, `SELECT k.constraint_name, k.table_name, k.column_name, k.referenced_table_schema, k.referenced_table_name, k.referenced_column_name, DATABASE(), r.update_rule, r.delete_rule FROM information_schema.key_column_usage k JOIN information_schema.referential_constraints r ON r.constraint_schema = k.constraint_schema AND r.constraint_name = k.constraint_name WHERE k.table_schema = DATABASE() AND k.referenced_table_name IS NOT NULL ORDER BY k.table_name, k.constraint_name, k.ordinal_position`)
	if err != nil {
		return schemaQueryError("foreign keys", err)
	}
	defer rows.Close()
	var actual []foreignKeySpec
	for rows.Next() {
		var spec foreignKeySpec
		var referencedSchema, currentSchema string
		if err := rows.Scan(&spec.name, &spec.table, &spec.column, &referencedSchema, &spec.referencedTable, &spec.referencedColumn, &currentSchema, &spec.onUpdate, &spec.onDelete); err != nil {
			return schemaQueryError("foreign keys", err)
		}
		if referencedSchema != currentSchema {
			return &SchemaDriftError{Object: "foreign keys", Detail: "cross-schema reference present"}
		}
		actual = append(actual, spec)
	}
	if err := rows.Err(); err != nil {
		return schemaQueryError("foreign keys", err)
	}
	return compareMySQLForeignKeySet(actual, expected)
}

func verifyMySQLForeignKeyPrefixRows(ctx context.Context, db schemaQueryer, applied int) error {
	checks := []struct {
		object string
		query  string
	}{
		{object: "m1_sessions.user_id", query: `SELECT 1 FROM m1_sessions child LEFT JOIN m1_users parent ON parent.id = child.user_id WHERE child.user_id IS NOT NULL AND parent.id IS NULL LIMIT 1`},
		{object: "m1_api_tokens.user_id", query: `SELECT 1 FROM m1_api_tokens child LEFT JOIN m1_users parent ON parent.id = child.user_id WHERE child.user_id IS NOT NULL AND parent.id IS NULL LIMIT 1`},
		{object: "m1_upload_intakes.user_id", query: `SELECT 1 FROM m1_upload_intakes child LEFT JOIN m1_users parent ON parent.id = child.user_id WHERE child.user_id IS NOT NULL AND parent.id IS NULL LIMIT 1`},
		{object: "m1_quota_reservations.intake_id", query: `SELECT 1 FROM m1_quota_reservations child LEFT JOIN m1_upload_intakes parent ON parent.id = child.intake_id WHERE parent.id IS NULL LIMIT 1`},
		{object: "m1_quota_reservations.user_id", query: `SELECT 1 FROM m1_quota_reservations child LEFT JOIN m1_users parent ON parent.id = child.user_id WHERE child.user_id IS NOT NULL AND parent.id IS NULL LIMIT 1`},
	}
	if applied >= 4 {
		checks = append(checks,
			struct{ object, query string }{object: "m2_resources.id", query: `SELECT 1 FROM m2_resources child LEFT JOIN m1_upload_intakes parent ON parent.id = child.id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m2_resources.owner_id", query: `SELECT 1 FROM m2_resources child LEFT JOIN m1_users parent ON parent.id = child.owner_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m2_resource_shares.resource_id", query: `SELECT 1 FROM m2_resource_shares child LEFT JOIN m2_resources parent ON parent.id = child.resource_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m2_resource_shares.creator_user_id", query: `SELECT 1 FROM m2_resource_shares child LEFT JOIN m1_users parent ON parent.id = child.creator_user_id WHERE parent.id IS NULL LIMIT 1`},
		)
	}
	if applied >= 5 {
		checks = append(checks, struct{ object, query string }{object: "m2_resource_projection_versions.resource_id", query: `SELECT 1 FROM m2_resource_projection_versions child LEFT JOIN m2_resources parent ON parent.id = child.resource_id WHERE parent.id IS NULL LIMIT 1`})
	}
	if applied >= 7 {
		checks = append(checks,
			struct{ object, query string }{object: "m3_user_group_memberships.user_id", query: `SELECT 1 FROM m3_user_group_memberships child LEFT JOIN m1_users parent ON parent.id = child.user_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m3_user_group_memberships.group_id", query: `SELECT 1 FROM m3_user_group_memberships child LEFT JOIN m3_groups parent ON parent.id = child.group_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m3_user_policy_overrides.user_id", query: `SELECT 1 FROM m3_user_policy_overrides child LEFT JOIN m1_users parent ON parent.id = child.user_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m3_api_tokens.user_id", query: `SELECT 1 FROM m3_api_tokens child LEFT JOIN m1_users parent ON parent.id = child.user_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m3_api_token_scopes.token_id", query: `SELECT 1 FROM m3_api_token_scopes child LEFT JOIN m3_api_tokens parent ON parent.id = child.token_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m3_api_token_authority.cutover_event_id", query: `SELECT 1 FROM m3_api_token_authority child LEFT JOIN m1_audit_events parent ON parent.event_id = child.cutover_event_id WHERE parent.event_id IS NULL LIMIT 1`},
		)
	}
	if applied >= 8 {
		checks = append(checks,
			struct{ object, query string }{object: "m4_folders.owner_user_id", query: `SELECT 1 FROM m4_folders child LEFT JOIN m1_users parent ON parent.id = child.owner_user_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m4_folders.parent_folder_id", query: `SELECT 1 FROM m4_folders child LEFT JOIN m4_folders parent ON parent.id = child.parent_folder_id AND parent.owner_user_id = child.owner_user_id WHERE child.parent_folder_id IS NOT NULL AND parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m4_blobs.source_intake_id", query: `SELECT 1 FROM m4_blobs child LEFT JOIN m1_upload_intakes parent ON parent.id = child.source_intake_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m4_blobs.owner_user_id", query: `SELECT 1 FROM m4_blobs child LEFT JOIN m1_users parent ON parent.id = child.owner_user_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m4_resources.folder_id", query: `SELECT 1 FROM m4_resources child LEFT JOIN m4_folders parent ON parent.id = child.folder_id AND parent.owner_user_id = child.owner_user_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m4_resources.blob_id", query: `SELECT 1 FROM m4_resources child LEFT JOIN m4_blobs parent ON parent.id = child.blob_id AND parent.owner_user_id = child.owner_user_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m4_resources.legacy_m2_resource_id", query: `SELECT 1 FROM m4_resources child LEFT JOIN m2_resources parent ON parent.id = child.legacy_m2_resource_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m4_tags.owner_user_id", query: `SELECT 1 FROM m4_tags child LEFT JOIN m1_users parent ON parent.id = child.owner_user_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m4_resource_tags.resource_id", query: `SELECT 1 FROM m4_resource_tags child LEFT JOIN m4_resources parent ON parent.id = child.resource_id AND parent.owner_user_id = child.owner_user_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m4_resource_tags.tag_id", query: `SELECT 1 FROM m4_resource_tags child LEFT JOIN m4_tags parent ON parent.id = child.tag_id AND parent.owner_user_id = child.owner_user_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m4_content_authority.cutover_event_id", query: `SELECT 1 FROM m4_content_authority child LEFT JOIN m1_audit_events parent ON parent.event_id = child.cutover_event_id WHERE parent.event_id IS NULL LIMIT 1`},
		)
	}
	if applied >= 9 {
		checks = append(checks,
			struct{ object, query string }{object: "m5_publications.resource_id", query: `SELECT 1 FROM m5_publications child LEFT JOIN m4_resources parent ON parent.id = child.resource_id AND parent.owner_user_id = child.owner_user_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m5_publications.owner_user_id", query: `SELECT 1 FROM m5_publications child LEFT JOIN m1_users parent ON parent.id = child.owner_user_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m5_publications.publisher_user_id", query: `SELECT 1 FROM m5_publications child LEFT JOIN m1_users parent ON parent.id = child.publisher_user_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m5_publication_public_ids.publication_id", query: `SELECT 1 FROM m5_publication_public_ids child LEFT JOIN m5_publications parent ON parent.id = child.publication_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m5_publication_heads.publication_id", query: `SELECT 1 FROM m5_publication_heads child LEFT JOIN m5_publications parent ON parent.id = child.publication_id AND parent.resource_id = child.resource_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m5_publication_heads.resource_id", query: `SELECT 1 FROM m5_publication_heads child LEFT JOIN m4_resources parent ON parent.id = child.resource_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m5_publication_blocks.resource_id", query: `SELECT 1 FROM m5_publication_blocks child LEFT JOIN m4_resources parent ON parent.id = child.resource_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m5_publication_blocks.blocked_by_user_id", query: `SELECT 1 FROM m5_publication_blocks child LEFT JOIN m1_users parent ON parent.id = child.blocked_by_user_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m5_publication_blocks.cleared_by_user_id", query: `SELECT 1 FROM m5_publication_blocks child LEFT JOIN m1_users parent ON parent.id = child.cleared_by_user_id WHERE child.cleared_by_user_id IS NOT NULL AND parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m5_publication_counters.publication_id", query: `SELECT 1 FROM m5_publication_counters child LEFT JOIN m5_publications parent ON parent.id = child.publication_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m5_publication_access_events.publication_id", query: `SELECT 1 FROM m5_publication_access_events child LEFT JOIN m5_publications parent ON parent.id = child.publication_id WHERE parent.id IS NULL LIMIT 1`},
		)
	}
	if applied >= 10 {
		checks = append(checks,
			struct{ object, query string }{object: "m6_shares.owner_user_id", query: `SELECT 1 FROM m6_shares child LEFT JOIN m1_users parent ON parent.id = child.owner_user_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m6_shares.creator_user_id", query: `SELECT 1 FROM m6_shares child LEFT JOIN m1_users parent ON parent.id = child.creator_user_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m6_shares.resource_id", query: `SELECT 1 FROM m6_shares child LEFT JOIN m4_resources parent ON parent.id = child.resource_id AND parent.owner_user_id = child.owner_user_id WHERE child.resource_id IS NOT NULL AND parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m6_shares.folder_id", query: `SELECT 1 FROM m6_shares child LEFT JOIN m4_folders parent ON parent.id = child.folder_id AND parent.owner_user_id = child.owner_user_id WHERE child.folder_id IS NOT NULL AND parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m6_share_download_policies.share_id", query: `SELECT 1 FROM m6_share_download_policies child LEFT JOIN m6_shares parent ON parent.id = child.share_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m6_share_counters.share_id", query: `SELECT 1 FROM m6_share_counters child LEFT JOIN m6_shares parent ON parent.id = child.share_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m6_transfer_attempts.share_id", query: `SELECT 1 FROM m6_transfer_attempts child LEFT JOIN m6_shares parent ON parent.id = child.share_id AND parent.owner_user_id = child.owner_user_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m6_transfer_attempts.resource_id", query: `SELECT 1 FROM m6_transfer_attempts child LEFT JOIN m4_resources parent ON parent.id = child.resource_id AND parent.owner_user_id = child.owner_user_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m6_transfer_attempts.blob_id", query: `SELECT 1 FROM m6_transfer_attempts child LEFT JOIN m4_blobs parent ON parent.id = child.blob_id AND parent.owner_user_id = child.owner_user_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m6_transfer_attempts.runtime", query: `SELECT 1 FROM m6_transfer_attempts child LEFT JOIN m6_runtime_instances parent ON parent.instance_id = child.runtime_instance_id AND parent.fencing_token = child.runtime_fencing_token WHERE parent.fencing_token IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m6_share_access_events.share_id", query: `SELECT 1 FROM m6_share_access_events child LEFT JOIN m6_shares parent ON parent.id = child.share_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m6_share_access_events.transfer_attempt_id", query: `SELECT 1 FROM m6_share_access_events child LEFT JOIN m6_transfer_attempts parent ON parent.id = child.transfer_attempt_id AND parent.share_id = child.share_id WHERE child.transfer_attempt_id IS NOT NULL AND parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m6_share_authority.cutover_event_id", query: `SELECT 1 FROM m6_share_authority child LEFT JOIN m1_audit_events parent ON parent.event_id = child.cutover_event_id WHERE parent.event_id IS NULL LIMIT 1`},
		)
	}
	if applied >= 12 {
		checks = append(checks,
			struct{ object, query string }{object: "transfer_buckets.owner_user_id", query: `SELECT 1 FROM transfer_buckets child LEFT JOIN m1_users parent ON parent.id = child.owner_user_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "traffic_attempts.share_transfer_attempt_id", query: `SELECT 1 FROM traffic_attempts child LEFT JOIN m6_transfer_attempts parent ON parent.id = child.share_transfer_attempt_id WHERE child.share_transfer_attempt_id IS NOT NULL AND parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "traffic_attempts.resource_id", query: `SELECT 1 FROM traffic_attempts child LEFT JOIN m4_resources parent ON parent.id = child.resource_id AND parent.owner_user_id = child.owner_user_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "traffic_attempts.content_blob_id", query: `SELECT 1 FROM traffic_attempts child LEFT JOIN m4_blobs parent ON parent.id = child.content_blob_id AND parent.owner_user_id = child.owner_user_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "traffic_attempts.runtime", query: `SELECT 1 FROM traffic_attempts child LEFT JOIN m6_runtime_instances parent ON parent.instance_id = child.runtime_instance_id AND parent.fencing_token = child.runtime_fencing_token WHERE parent.instance_id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "traffic_attempt_reservations.traffic_attempt_id", query: `SELECT 1 FROM traffic_attempt_reservations child LEFT JOIN traffic_attempts parent ON parent.id = child.traffic_attempt_id WHERE parent.id IS NULL LIMIT 1`},
		)
	}
	if applied >= 13 {
		checks = append(checks,
			struct{ object, query string }{object: "recycle_entries.resource_id", query: `SELECT 1 FROM recycle_entries child LEFT JOIN m4_resources parent ON parent.id = child.resource_id AND parent.owner_user_id = child.owner_user_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "purge_jobs.resource_id", query: `SELECT 1 FROM purge_jobs child LEFT JOIN m4_resources parent ON parent.id = child.resource_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "purge_jobs.blob_id", query: `SELECT 1 FROM purge_jobs child LEFT JOIN m4_blobs parent ON parent.id = child.blob_id WHERE parent.id IS NULL LIMIT 1`},
		)
	}
	if applied >= 14 {
		checks = append(checks,
			struct{ object, query string }{object: "resource_derivatives.resource_id", query: `SELECT 1 FROM resource_derivatives child LEFT JOIN m4_resources parent ON parent.id = child.resource_id WHERE parent.id IS NULL LIMIT 1`},
			struct{ object, query string }{object: "resource_derivatives.blob_id", query: `SELECT 1 FROM resource_derivatives child LEFT JOIN m4_blobs parent ON parent.id = child.blob_id WHERE parent.id IS NULL LIMIT 1`},
		)
	}
	for _, check := range checks {
		var present int
		err := db.QueryRowContext(ctx, check.query).Scan(&present)
		if err == nil {
			return &SchemaDriftError{Object: check.object, Detail: "existing row violates foreign key"}
		}
		if err != sql.ErrNoRows {
			return schemaQueryError(check.object+" rows", err)
		}
	}
	return nil
}

func verifyMySQLCatalogPrefixDomains(ctx context.Context, db schemaQueryer, applied int) error {
	checks := []struct {
		object string
		query  string
	}{
		{object: "m1_install_state.id", query: `SELECT 1 FROM m1_install_state WHERE id <> '1' LIMIT 1`},
		{object: "m1_audit_head.id", query: `SELECT 1 FROM m1_audit_head WHERE id <> '1' LIMIT 1`},
		{object: "m1_users.reset_required", query: `SELECT 1 FROM m1_users WHERE reset_required NOT IN ('0', '1') LIMIT 1`},
		{object: "m1_users.role", query: `SELECT 1 FROM m1_users WHERE role NOT IN ('admin', 'user') LIMIT 1`},
		{object: "m1_users.status", query: `SELECT 1 FROM m1_users WHERE status NOT IN ('active', 'disabled') LIMIT 1`},
		{object: "m1_upload_intakes.status", query: `SELECT 1 FROM m1_upload_intakes WHERE status NOT IN ('reserved', 'staged', 'failed') LIMIT 1`},
		{object: "m1_upload_intakes.expected_size", query: `SELECT 1 FROM m1_upload_intakes WHERE expected_size > 9223372036854775807 LIMIT 1`},
		{object: "m1_upload_intakes.received_size", query: `SELECT 1 FROM m1_upload_intakes WHERE received_size > 9223372036854775807 LIMIT 1`},
		{object: "m1_quota_reservations.reserved_bytes", query: `SELECT 1 FROM m1_quota_reservations WHERE reserved_bytes > 9223372036854775807 LIMIT 1`},
	}
	if applied >= 3 {
		checks = append(checks,
			struct{ object, query string }{object: "m1_upload_intakes.artifact_expected", query: `SELECT 1 FROM m1_upload_intakes WHERE artifact_expected NOT IN ('0', '1') OR status = 'staged' AND artifact_expected <> '1' LIMIT 1`},
			struct{ object, query string }{object: "m1_upload_intakes.artifact_identity", query: `SELECT 1 FROM m1_upload_intakes WHERE artifact_identity IS NOT NULL AND (CHAR_LENGTH(artifact_identity) <> 48 OR artifact_identity <> LOWER(artifact_identity) OR artifact_identity REGEXP '[^0-9a-f]' OR status <> 'failed' AND artifact_expected <> '1') LIMIT 1`},
		)
	}
	if applied >= 4 {
		checks = append(checks,
			struct{ object, query string }{object: "m2_resources.state", query: `SELECT 1 FROM m2_resources WHERE status NOT IN ('active', 'deleted') OR status = 'active' AND deleted_at IS NOT NULL OR status = 'deleted' AND deleted_at IS NULL LIMIT 1`},
			struct{ object, query string }{object: "m2_resource_shares.token_hmac", query: `SELECT 1 FROM m2_resource_shares WHERE OCTET_LENGTH(token_hmac) <> 32 LIMIT 1`},
			struct{ object, query string }{object: "m2_resource_shares.key_id", query: `SELECT 1 FROM m2_resource_shares WHERE CHAR_LENGTH(key_id) NOT BETWEEN 1 AND 64 LIMIT 1`},
		)
	}
	if applied >= 5 {
		checks = append(checks, struct{ object, query string }{object: "m2_resource_projection_versions.binding_version", query: `SELECT 1 FROM m2_resource_projection_versions WHERE binding_version <> 1 LIMIT 1`})
	}
	for _, check := range checks {
		var present int
		err := db.QueryRowContext(ctx, check.query).Scan(&present)
		if err == nil {
			return &SchemaDriftError{Object: check.object, Detail: "existing row is outside the supported domain"}
		}
		if err != sql.ErrNoRows {
			return schemaQueryError(check.object+" domain", err)
		}
	}
	if applied >= 6 {
		if err := verifyHTTPListenerControlDomain(ctx, db, MySQL); err != nil {
			return err
		}
	}
	if applied >= 7 {
		if err := verifyM3PolicyDomains(ctx, db, MySQL); err != nil {
			return err
		}
	}
	if applied >= 8 {
		if err := verifyM4ContentDomains(ctx, db, MySQL); err != nil {
			return err
		}
	}
	if applied >= 9 {
		if err := verifyM5PublicationDomains(ctx, db, MySQL); err != nil {
			return err
		}
	}
	if applied >= 10 {
		if err := verifyM6ShareTransferDomains(ctx, db, MySQL); err != nil {
			return err
		}
	}
	if applied >= 12 {
		if applied < 13 {
			return verifyTrafficDomains(ctx, db, MySQL)
		}
		if err := verifyTrafficDomains(ctx, db, MySQL); err != nil {
			return err
		}
	}
	if applied >= 13 {
		if err := verifyRecyclePurgeDomains(ctx, db, MySQL); err != nil {
			return err
		}
	}
	if applied >= 14 {
		if err := verifyResourceDerivativeDomains(ctx, db, MySQL); err != nil {
			return err
		}
	}
	if applied >= 15 {
		return verifySiteIndexingDomain(ctx, db)
	}
	return nil
}

func verifyHTTPListenerControlDomain(ctx context.Context, db schemaQueryer, dialect Dialect) error {
	query := `SELECT 1 FROM m1_http_listener_control WHERE typeof(id) <> 'integer' OR id <> 1 OR typeof(contract_version) <> 'integer' OR contract_version <> 1 OR typeof(operator_binding) <> 'blob' OR length(operator_binding) <> 32 OR typeof(desired_state) <> 'text' OR desired_state NOT IN ('enabled', 'disabled') OR typeof(state_version) <> 'integer' OR state_version <= 0 OR typeof(projection_binding) <> 'blob' OR length(projection_binding) <> 32 OR typeof(updated_at) <> 'integer' OR updated_at <= 0 LIMIT 1`
	if dialect == MySQL {
		query = `SELECT 1 FROM m1_http_listener_control WHERE id <> '1' OR contract_version <> '1' OR LENGTH(operator_binding) <> 32 OR desired_state NOT IN ('enabled', 'disabled') OR state_version <= 0 OR LENGTH(projection_binding) <> 32 OR updated_at <= 0 LIMIT 1`
	}
	var present int
	err := db.QueryRowContext(ctx, query).Scan(&present)
	if err == nil {
		return &SchemaDriftError{Object: "m1_http_listener_control", Detail: "existing row is outside the supported domain"}
	}
	if err != sql.ErrNoRows {
		return schemaQueryError("m1_http_listener_control domain", err)
	}
	return nil
}

func verifyM3PolicyDomains(ctx context.Context, db schemaQueryer, dialect Dialect) error {
	booleanColumns := []string{"can_login", "can_upload_web", "can_upload_api", "can_publish_public", "can_create_private_share", "can_share_folder", "can_create_api_token"}
	numericColumns := []string{"storage_quota_bytes", "max_file_size_bytes", "max_file_count", "monthly_egress_bytes", "download_bandwidth_bps", "max_share_lifetime_seconds", "max_share_downloads"}

	groupInvalid := []string{"system_key IS NOT NULL AND system_key NOT IN ('default_admin', 'default_user')", "CHAR_LENGTH(name) > 255", "status NOT IN ('active', 'disabled')", "policy_version <= 0", "created_at <= 0", "updated_at < created_at"}
	overrideInvalid := []string{"policy_version <= 0", "created_at <= 0", "updated_at < created_at"}
	for _, column := range booleanColumns {
		groupInvalid = append(groupInvalid, column+" NOT IN ('0', '1')")
		overrideInvalid = append(overrideInvalid, column+" IS NOT NULL AND "+column+" NOT IN ('0', '1')")
	}
	for _, column := range numericColumns {
		groupInvalid = append(groupInvalid, column+" < 0")
		overrideInvalid = append(overrideInvalid, column+" < 0")
	}
	checks := []struct {
		object string
		query  string
	}{
		{object: "m3_groups", query: `SELECT 1 FROM m3_groups WHERE ` + strings.Join(groupInvalid, " OR ") + ` LIMIT 1`},
		{object: "m3_user_group_memberships", query: `SELECT 1 FROM m3_user_group_memberships WHERE created_at <= 0 OR updated_at < created_at LIMIT 1`},
		{object: "m3_user_policy_overrides", query: `SELECT 1 FROM m3_user_policy_overrides WHERE ` + strings.Join(overrideInvalid, " OR ") + ` LIMIT 1`},
		{object: "m3_api_tokens", query: `SELECT 1 FROM m3_api_tokens WHERE OCTET_LENGTH(lookup_id) <> 16 OR OCTET_LENGTH(secret_hmac) <> 32 OR CHAR_LENGTH(key_id) NOT BETWEEN 1 AND 64 OR key_id REGEXP '[^ -~]' OR auth_version <= 0 OR CHAR_LENGTH(name) NOT BETWEEN 1 AND 255 OR expires_at <= created_at OR revoked_at IS NOT NULL AND revoked_at < created_at OR last_used_at IS NOT NULL AND last_used_at < created_at OR created_at <= 0 LIMIT 1`},
		{object: "m3_api_token_scopes", query: `SELECT 1 FROM m3_api_token_scopes WHERE scope NOT IN ('upload:file', 'upload:image', 'publish:public') LIMIT 1`},
		{object: "m3_api_token_scopes cardinality", query: `SELECT 1 FROM m3_api_tokens t WHERE (SELECT COUNT(*) FROM m3_api_token_scopes s WHERE s.token_id = t.id) NOT BETWEEN 1 AND 3 LIMIT 1`},
		{object: "m3_api_token_authority", query: `SELECT 1 FROM m3_api_token_authority WHERE id <> '1' OR contract_version <> '1' OR legacy_v1_state <> 'disabled' OR v2_state <> 'enabled' OR cutover_event_id <= 0 OR CHAR_LENGTH(legacy_inventory_digest) <> 64 OR legacy_inventory_digest REGEXP '[^0-9a-f]' OR LENGTH(projection_binding) <> 32 OR updated_at <= 0 LIMIT 1`},
	}
	if dialect == SQLite {
		groupInvalid = []string{"system_key IS NOT NULL AND (typeof(system_key) <> 'text' OR system_key NOT IN ('default_admin', 'default_user'))", "typeof(name) <> 'text'", "length(name) > 255", "typeof(status) <> 'text'", "status NOT IN ('active', 'disabled')", "typeof(policy_version) <> 'integer'", "policy_version <= 0", "typeof(created_at) <> 'integer'", "created_at <= 0", "typeof(updated_at) <> 'integer'", "updated_at < created_at"}
		overrideInvalid = []string{"typeof(user_id) <> 'integer'", "typeof(policy_version) <> 'integer'", "policy_version <= 0", "typeof(created_at) <> 'integer'", "created_at <= 0", "typeof(updated_at) <> 'integer'", "updated_at < created_at"}
		for _, column := range booleanColumns {
			groupInvalid = append(groupInvalid, "typeof("+column+") <> 'integer'", column+" NOT IN (0, 1)")
			overrideInvalid = append(overrideInvalid, column+" IS NOT NULL AND (typeof("+column+") <> 'integer' OR "+column+" NOT IN (0, 1))")
		}
		for _, column := range numericColumns {
			groupInvalid = append(groupInvalid, "typeof("+column+") <> 'integer'", column+" < 0")
			overrideInvalid = append(overrideInvalid, column+" IS NOT NULL AND (typeof("+column+") <> 'integer' OR "+column+" < 0)")
		}
		checks = []struct {
			object string
			query  string
		}{
			{object: "m3_groups", query: `SELECT 1 FROM m3_groups WHERE ` + strings.Join(groupInvalid, " OR ") + ` LIMIT 1`},
			{object: "m3_user_group_memberships", query: `SELECT 1 FROM m3_user_group_memberships WHERE typeof(user_id) <> 'integer' OR typeof(group_id) <> 'integer' OR typeof(created_at) <> 'integer' OR created_at <= 0 OR typeof(updated_at) <> 'integer' OR updated_at < created_at LIMIT 1`},
			{object: "m3_user_policy_overrides", query: `SELECT 1 FROM m3_user_policy_overrides WHERE ` + strings.Join(overrideInvalid, " OR ") + ` LIMIT 1`},
			{object: "m3_api_tokens", query: `SELECT 1 FROM m3_api_tokens WHERE typeof(lookup_id) <> 'blob' OR length(lookup_id) <> 16 OR typeof(secret_hmac) <> 'blob' OR length(secret_hmac) <> 32 OR typeof(key_id) <> 'text' OR length(CAST(key_id AS BLOB)) NOT BETWEEN 1 AND 64 OR key_id GLOB '*[^ -~]*' OR typeof(user_id) <> 'integer' OR typeof(auth_version) <> 'integer' OR auth_version <= 0 OR typeof(name) <> 'text' OR length(name) NOT BETWEEN 1 AND 255 OR typeof(expires_at) <> 'integer' OR expires_at <= created_at OR revoked_at IS NOT NULL AND (typeof(revoked_at) <> 'integer' OR revoked_at < created_at) OR last_used_at IS NOT NULL AND (typeof(last_used_at) <> 'integer' OR last_used_at < created_at) OR typeof(created_at) <> 'integer' OR created_at <= 0 LIMIT 1`},
			{object: "m3_api_token_scopes", query: `SELECT 1 FROM m3_api_token_scopes WHERE typeof(token_id) <> 'integer' OR token_id <= 0 OR typeof(scope) <> 'text' OR scope NOT IN ('upload:file', 'upload:image', 'publish:public') LIMIT 1`},
			{object: "m3_api_token_scopes cardinality", query: `SELECT 1 FROM m3_api_tokens t WHERE (SELECT COUNT(*) FROM m3_api_token_scopes s WHERE s.token_id = t.id) NOT BETWEEN 1 AND 3 LIMIT 1`},
			{object: "m3_api_token_authority", query: `SELECT 1 FROM m3_api_token_authority WHERE typeof(id) <> 'integer' OR id <> 1 OR typeof(contract_version) <> 'integer' OR contract_version <> 1 OR typeof(legacy_v1_state) <> 'text' OR legacy_v1_state <> 'disabled' OR typeof(v2_state) <> 'text' OR v2_state <> 'enabled' OR typeof(cutover_event_id) <> 'integer' OR cutover_event_id <= 0 OR typeof(legacy_inventory_digest) <> 'text' OR length(CAST(legacy_inventory_digest AS BLOB)) <> 64 OR legacy_inventory_digest GLOB '*[^0-9a-f]*' OR typeof(projection_binding) <> 'blob' OR length(projection_binding) <> 32 OR typeof(updated_at) <> 'integer' OR updated_at <= 0 LIMIT 1`},
		}
	}
	for _, check := range checks {
		var present int
		err := db.QueryRowContext(ctx, check.query).Scan(&present)
		if err == nil {
			return &SchemaDriftError{Object: check.object, Detail: "existing row is outside the supported domain"}
		}
		if err != sql.ErrNoRows {
			return schemaQueryError(check.object+" domain", err)
		}
	}
	return nil
}

func verifyM4ContentDomains(ctx context.Context, db schemaQueryer, dialect Dialect) error {
	folderValid := `(parent_folder_id IS NULL AND root_owner_user_id = owner_user_id AND name IS NULL AND active_name IS NULL AND status = 'active' AND recycled_at IS NULL) OR (parent_folder_id IS NOT NULL AND root_owner_user_id IS NULL AND name IS NOT NULL AND ((status = 'active' AND active_name = name AND recycled_at IS NULL) OR (status = 'recycled' AND active_name IS NULL AND recycled_at >= created_at)))`
	checks := []struct {
		object string
		query  string
	}{
		{object: "m4_folders", query: `SELECT 1 FROM m4_folders WHERE owner_user_id <= 0 OR parent_folder_id IS NOT NULL AND parent_folder_id <= 0 OR root_owner_user_id IS NOT NULL AND root_owner_user_id <= 0 OR name IS NOT NULL AND CHAR_LENGTH(name) NOT BETWEEN 1 AND 255 OR active_name IS NOT NULL AND CHAR_LENGTH(active_name) NOT BETWEEN 1 AND 255 OR status NOT IN ('active', 'recycled') OR created_at <= 0 OR updated_at < created_at OR recycled_at IS NOT NULL AND recycled_at <= 0 OR CASE WHEN ` + folderValid + ` THEN 0 ELSE 1 END = 1 LIMIT 1`},
		{object: "m4_blobs", query: `SELECT 1 FROM m4_blobs WHERE id <= 0 OR owner_user_id <= 0 OR source_intake_id <= 0 OR id <> source_intake_id OR CHAR_LENGTH(storage_key) <> 64 OR CHAR_LENGTH(artifact_id) <> 64 OR CHAR_LENGTH(artifact_identity) <> 48 OR size_bytes < 0 OR OCTET_LENGTH(sha256) <> 32 OR CHAR_LENGTH(declared_mime) NOT BETWEEN 1 AND 255 OR detected_mime IS NOT NULL AND CHAR_LENGTH(detected_mime) NOT BETWEEN 1 AND 255 OR state NOT IN ('accounted', 'quarantined', 'purged') OR created_at <= 0 LIMIT 1`},
		{object: "m4_resources", query: `SELECT 1 FROM m4_resources WHERE id <= 0 OR legacy_m2_resource_id <= 0 OR id <> legacy_m2_resource_id OR owner_user_id <= 0 OR folder_id <= 0 OR blob_id <= 0 OR CHAR_LENGTH(name) NOT BETWEEN 1 AND 1024 OR CHAR_LENGTH(title) > 255 OR CHAR_LENGTH(description) > 4096 OR kind NOT IN ('file', 'text') OR state NOT IN ('active', 'recycled') OR created_at <= 0 OR updated_at < created_at OR recycled_at IS NOT NULL AND recycled_at <= 0 OR state = 'active' AND recycled_at IS NOT NULL OR state = 'recycled' AND (recycled_at IS NULL OR recycled_at < created_at) LIMIT 1`},
		{object: "m4_tags", query: `SELECT 1 FROM m4_tags WHERE owner_user_id <= 0 OR CHAR_LENGTH(name) NOT BETWEEN 1 AND 255 OR created_at <= 0 OR updated_at < created_at LIMIT 1`},
		{object: "m4_resource_tags", query: `SELECT 1 FROM m4_resource_tags WHERE resource_id <= 0 OR tag_id <= 0 OR owner_user_id <= 0 OR created_at <= 0 LIMIT 1`},
		{object: "m4_content_authority", query: `SELECT 1 FROM m4_content_authority WHERE id <> '1' OR contract_version <> '1' OR legacy_m2_state <> 'projection_only' OR v2_state <> 'enabled' OR cutover_event_id <= 0 OR CHAR_LENGTH(legacy_inventory_digest) <> 64 OR legacy_inventory_digest REGEXP '[^0-9a-f]' OR OCTET_LENGTH(projection_binding) <> 32 OR updated_at <= 0 LIMIT 1`},
		{object: "m4_blobs owner binding", query: `SELECT 1 FROM m4_blobs b JOIN m1_upload_intakes intake ON intake.id = b.source_intake_id WHERE intake.user_id IS NULL OR intake.user_id <> b.owner_user_id LIMIT 1`},
		{object: "m4_resources owner binding", query: `SELECT 1 FROM m4_resources r JOIN m2_resources legacy ON legacy.id = r.legacy_m2_resource_id WHERE legacy.owner_id <> r.owner_user_id LIMIT 1`},
	}
	if dialect == SQLite {
		checks = []struct {
			object string
			query  string
		}{
			{object: "m4_folders", query: `SELECT 1 FROM m4_folders WHERE typeof(id) <> 'integer' OR id <= 0 OR typeof(owner_user_id) <> 'integer' OR owner_user_id <= 0 OR parent_folder_id IS NOT NULL AND (typeof(parent_folder_id) <> 'integer' OR parent_folder_id <= 0) OR root_owner_user_id IS NOT NULL AND (typeof(root_owner_user_id) <> 'integer' OR root_owner_user_id <= 0) OR name IS NOT NULL AND (typeof(name) <> 'text' OR length(name) NOT BETWEEN 1 AND 255) OR active_name IS NOT NULL AND (typeof(active_name) <> 'text' OR length(active_name) NOT BETWEEN 1 AND 255) OR typeof(status) <> 'text' OR status NOT IN ('active', 'recycled') OR typeof(created_at) <> 'integer' OR created_at <= 0 OR typeof(updated_at) <> 'integer' OR updated_at < created_at OR recycled_at IS NOT NULL AND (typeof(recycled_at) <> 'integer' OR recycled_at <= 0) OR CASE WHEN ` + folderValid + ` THEN 0 ELSE 1 END = 1 LIMIT 1`},
			{object: "m4_blobs", query: `SELECT 1 FROM m4_blobs WHERE typeof(id) <> 'integer' OR id <= 0 OR typeof(owner_user_id) <> 'integer' OR owner_user_id <= 0 OR typeof(source_intake_id) <> 'integer' OR source_intake_id <= 0 OR id <> source_intake_id OR typeof(storage_key) <> 'text' OR length(CAST(storage_key AS BLOB)) <> 64 OR storage_key GLOB '*[^ -~]*' OR typeof(artifact_id) <> 'text' OR length(CAST(artifact_id AS BLOB)) <> 64 OR artifact_id GLOB '*[^ -~]*' OR typeof(artifact_identity) <> 'text' OR length(CAST(artifact_identity AS BLOB)) <> 48 OR artifact_identity GLOB '*[^ -~]*' OR typeof(size_bytes) <> 'integer' OR size_bytes < 0 OR typeof(sha256) <> 'blob' OR length(sha256) <> 32 OR typeof(declared_mime) <> 'text' OR length(declared_mime) NOT BETWEEN 1 AND 255 OR detected_mime IS NOT NULL AND (typeof(detected_mime) <> 'text' OR length(detected_mime) NOT BETWEEN 1 AND 255) OR typeof(state) <> 'text' OR state NOT IN ('accounted', 'quarantined', 'purged') OR typeof(created_at) <> 'integer' OR created_at <= 0 LIMIT 1`},
			{object: "m4_resources", query: `SELECT 1 FROM m4_resources WHERE typeof(id) <> 'integer' OR id <= 0 OR typeof(legacy_m2_resource_id) <> 'integer' OR legacy_m2_resource_id <= 0 OR id <> legacy_m2_resource_id OR typeof(owner_user_id) <> 'integer' OR owner_user_id <= 0 OR typeof(folder_id) <> 'integer' OR folder_id <= 0 OR typeof(blob_id) <> 'integer' OR blob_id <= 0 OR typeof(name) <> 'text' OR length(name) NOT BETWEEN 1 AND 1024 OR typeof(title) <> 'text' OR length(title) > 255 OR typeof(description) <> 'text' OR length(description) > 4096 OR typeof(kind) <> 'text' OR kind NOT IN ('file', 'text') OR typeof(state) <> 'text' OR state NOT IN ('active', 'recycled') OR typeof(created_at) <> 'integer' OR created_at <= 0 OR typeof(updated_at) <> 'integer' OR updated_at < created_at OR recycled_at IS NOT NULL AND (typeof(recycled_at) <> 'integer' OR recycled_at <= 0) OR state = 'active' AND recycled_at IS NOT NULL OR state = 'recycled' AND (recycled_at IS NULL OR recycled_at < created_at) LIMIT 1`},
			{object: "m4_tags", query: `SELECT 1 FROM m4_tags WHERE typeof(id) <> 'integer' OR id <= 0 OR typeof(owner_user_id) <> 'integer' OR owner_user_id <= 0 OR typeof(name) <> 'text' OR length(name) NOT BETWEEN 1 AND 255 OR typeof(created_at) <> 'integer' OR created_at <= 0 OR typeof(updated_at) <> 'integer' OR updated_at < created_at LIMIT 1`},
			{object: "m4_resource_tags", query: `SELECT 1 FROM m4_resource_tags WHERE typeof(resource_id) <> 'integer' OR resource_id <= 0 OR typeof(tag_id) <> 'integer' OR tag_id <= 0 OR typeof(owner_user_id) <> 'integer' OR owner_user_id <= 0 OR typeof(created_at) <> 'integer' OR created_at <= 0 LIMIT 1`},
			{object: "m4_content_authority", query: `SELECT 1 FROM m4_content_authority WHERE typeof(id) <> 'integer' OR id <> 1 OR typeof(contract_version) <> 'integer' OR contract_version <> 1 OR typeof(legacy_m2_state) <> 'text' OR legacy_m2_state <> 'projection_only' OR typeof(v2_state) <> 'text' OR v2_state <> 'enabled' OR typeof(cutover_event_id) <> 'integer' OR cutover_event_id <= 0 OR typeof(legacy_inventory_digest) <> 'text' OR length(CAST(legacy_inventory_digest AS BLOB)) <> 64 OR legacy_inventory_digest GLOB '*[^0-9a-f]*' OR typeof(projection_binding) <> 'blob' OR length(projection_binding) <> 32 OR typeof(updated_at) <> 'integer' OR updated_at <= 0 LIMIT 1`},
			{object: "m4_blobs owner binding", query: `SELECT 1 FROM m4_blobs b JOIN m1_upload_intakes intake ON intake.id = b.source_intake_id WHERE intake.user_id IS NULL OR intake.user_id <> b.owner_user_id LIMIT 1`},
			{object: "m4_resources owner binding", query: `SELECT 1 FROM m4_resources r JOIN m2_resources legacy ON legacy.id = r.legacy_m2_resource_id WHERE legacy.owner_id <> r.owner_user_id LIMIT 1`},
		}
	}
	for _, check := range checks {
		var present int
		err := db.QueryRowContext(ctx, check.query).Scan(&present)
		if err == nil {
			return &SchemaDriftError{Object: check.object, Detail: "existing row is outside the supported domain"}
		}
		if err != sql.ErrNoRows {
			return schemaQueryError(check.object+" domain", err)
		}
	}
	if err := verifyM4FolderCycles(ctx, db); err != nil {
		return err
	}
	var installed int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_install_state WHERE installed_at IS NOT NULL`).Scan(&installed); err != nil {
		return schemaQueryError("m4 installed content contract", err)
	}
	if installed == 0 {
		return nil
	}
	var authorityRows int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM m4_content_authority`).Scan(&authorityRows); err != nil {
		return schemaQueryError("m4_content_authority cardinality", err)
	}
	if authorityRows != 1 {
		return &SchemaDriftError{Object: "m4_content_authority cardinality", Detail: "installed v8 database must contain exactly one authority row"}
	}
	rootQuery := `SELECT 1 FROM m1_users u WHERE (SELECT COUNT(*) FROM m4_folders f WHERE f.owner_user_id = u.id AND f.parent_folder_id IS NULL AND f.root_owner_user_id = u.id AND f.name IS NULL AND f.active_name IS NULL AND f.status = 'active' AND f.recycled_at IS NULL) <> 1 LIMIT 1`
	var present int
	err := db.QueryRowContext(ctx, rootQuery).Scan(&present)
	if err == nil {
		return &SchemaDriftError{Object: "m4_folders root cardinality", Detail: "installed v8 database must contain exactly one contract root per user"}
	}
	if err != sql.ErrNoRows {
		return schemaQueryError("m4_folders root cardinality", err)
	}
	orphanRootQuery := `SELECT 1 FROM m4_folders f LEFT JOIN m1_users u ON u.id = f.owner_user_id WHERE f.parent_folder_id IS NULL AND u.id IS NULL LIMIT 1`
	err = db.QueryRowContext(ctx, orphanRootQuery).Scan(&present)
	if err == nil {
		return &SchemaDriftError{Object: "m4_folders root owner", Detail: "installed v8 database contains a root for an absent user"}
	}
	if err != sql.ErrNoRows {
		return schemaQueryError("m4_folders root owner", err)
	}
	return nil
}

func verifyM5PublicationDomains(ctx context.Context, db schemaQueryer, dialect Dialect) error {
	publicationState := `(state = 'active' AND unpublished_at IS NULL AND hidden_at IS NULL AND revoked_at IS NULL) OR (state = 'unpublished' AND unpublished_at >= published_at AND hidden_at IS NULL AND revoked_at IS NULL) OR (state = 'hidden' AND unpublished_at IS NULL AND hidden_at >= published_at AND revoked_at IS NULL) OR (state = 'revoked' AND unpublished_at IS NULL AND hidden_at IS NULL AND revoked_at >= published_at)`
	checks := []struct {
		object string
		query  string
	}{
		{object: "m5_publications", query: `SELECT 1 FROM m5_publications WHERE id <= 0 OR resource_id <= 0 OR owner_user_id <= 0 OR publisher_user_id <= 0 OR CHAR_LENGTH(public_id) <> 43 OR public_id REGEXP '[^A-Za-z0-9_-]' OR state NOT IN ('active', 'unpublished', 'hidden', 'revoked') OR published_at <= 0 OR unpublished_at IS NOT NULL AND unpublished_at <= 0 OR hidden_at IS NOT NULL AND hidden_at <= 0 OR revoked_at IS NOT NULL AND revoked_at <= 0 OR updated_at < published_at OR CASE WHEN ` + publicationState + ` THEN 0 ELSE 1 END = 1 LIMIT 1`},
		{object: "m5_publication_public_ids", query: `SELECT 1 FROM m5_publication_public_ids WHERE CHAR_LENGTH(public_id) <> 43 OR public_id REGEXP '[^A-Za-z0-9_-]' OR publication_id <= 0 OR issued_at <= 0 OR superseded_at IS NOT NULL AND superseded_at < issued_at LIMIT 1`},
		{object: "m5_publication_heads", query: `SELECT 1 FROM m5_publication_heads WHERE resource_id <= 0 OR publication_id <= 0 OR updated_at <= 0 LIMIT 1`},
		{object: "m5_publication_blocks", query: `SELECT 1 FROM m5_publication_blocks WHERE resource_id <= 0 OR blocked_by_user_id <= 0 OR CHAR_LENGTH(reason) NOT BETWEEN 1 AND 1024 OR blocked_at <= 0 OR cleared_by_user_id IS NOT NULL AND cleared_by_user_id <= 0 OR cleared_at IS NOT NULL AND cleared_at <= 0 OR (cleared_by_user_id IS NULL) <> (cleared_at IS NULL) OR cleared_at IS NOT NULL AND cleared_at < blocked_at OR updated_at < blocked_at OR updated_at < COALESCE(cleared_at, blocked_at) LIMIT 1`},
		{object: "m5_publication_counters", query: `SELECT 1 FROM m5_publication_counters WHERE publication_id <= 0 OR view_count < 0 OR download_count < 0 OR updated_at <= 0 LIMIT 1`},
		{object: "m5_publication_access_events", query: `SELECT 1 FROM m5_publication_access_events WHERE CHAR_LENGTH(event_id) <> 43 OR event_id REGEXP '[^A-Za-z0-9_-]' OR publication_id <= 0 OR kind NOT IN ('view', 'download') OR occurred_at <= 0 LIMIT 1`},
	}
	if dialect == SQLite {
		checks = []struct {
			object string
			query  string
		}{
			{object: "m5_publications", query: `SELECT 1 FROM m5_publications WHERE typeof(id) <> 'integer' OR id <= 0 OR typeof(resource_id) <> 'integer' OR resource_id <= 0 OR typeof(owner_user_id) <> 'integer' OR owner_user_id <= 0 OR typeof(publisher_user_id) <> 'integer' OR publisher_user_id <= 0 OR typeof(public_id) <> 'text' OR length(CAST(public_id AS BLOB)) <> 43 OR public_id GLOB '*[^A-Za-z0-9_-]*' OR typeof(state) <> 'text' OR state NOT IN ('active', 'unpublished', 'hidden', 'revoked') OR typeof(published_at) <> 'integer' OR published_at <= 0 OR unpublished_at IS NOT NULL AND (typeof(unpublished_at) <> 'integer' OR unpublished_at <= 0) OR hidden_at IS NOT NULL AND (typeof(hidden_at) <> 'integer' OR hidden_at <= 0) OR revoked_at IS NOT NULL AND (typeof(revoked_at) <> 'integer' OR revoked_at <= 0) OR typeof(updated_at) <> 'integer' OR updated_at < published_at OR CASE WHEN ` + publicationState + ` THEN 0 ELSE 1 END = 1 LIMIT 1`},
			{object: "m5_publication_public_ids", query: `SELECT 1 FROM m5_publication_public_ids WHERE typeof(public_id) <> 'text' OR length(CAST(public_id AS BLOB)) <> 43 OR public_id GLOB '*[^A-Za-z0-9_-]*' OR typeof(publication_id) <> 'integer' OR publication_id <= 0 OR typeof(issued_at) <> 'integer' OR issued_at <= 0 OR superseded_at IS NOT NULL AND (typeof(superseded_at) <> 'integer' OR superseded_at < issued_at) LIMIT 1`},
			{object: "m5_publication_heads", query: `SELECT 1 FROM m5_publication_heads WHERE typeof(resource_id) <> 'integer' OR resource_id <= 0 OR typeof(publication_id) <> 'integer' OR publication_id <= 0 OR typeof(updated_at) <> 'integer' OR updated_at <= 0 LIMIT 1`},
			{object: "m5_publication_blocks", query: `SELECT 1 FROM m5_publication_blocks WHERE typeof(resource_id) <> 'integer' OR resource_id <= 0 OR typeof(blocked_by_user_id) <> 'integer' OR blocked_by_user_id <= 0 OR typeof(reason) <> 'text' OR length(reason) NOT BETWEEN 1 AND 1024 OR typeof(blocked_at) <> 'integer' OR blocked_at <= 0 OR cleared_by_user_id IS NOT NULL AND (typeof(cleared_by_user_id) <> 'integer' OR cleared_by_user_id <= 0) OR cleared_at IS NOT NULL AND (typeof(cleared_at) <> 'integer' OR cleared_at <= 0) OR (cleared_by_user_id IS NULL) <> (cleared_at IS NULL) OR cleared_at IS NOT NULL AND cleared_at < blocked_at OR typeof(updated_at) <> 'integer' OR updated_at < blocked_at OR updated_at < COALESCE(cleared_at, blocked_at) LIMIT 1`},
			{object: "m5_publication_counters", query: `SELECT 1 FROM m5_publication_counters WHERE typeof(publication_id) <> 'integer' OR publication_id <= 0 OR typeof(view_count) <> 'integer' OR view_count < 0 OR typeof(download_count) <> 'integer' OR download_count < 0 OR typeof(updated_at) <> 'integer' OR updated_at <= 0 LIMIT 1`},
			{object: "m5_publication_access_events", query: `SELECT 1 FROM m5_publication_access_events WHERE typeof(event_id) <> 'text' OR length(CAST(event_id AS BLOB)) <> 43 OR event_id GLOB '*[^A-Za-z0-9_-]*' OR typeof(publication_id) <> 'integer' OR publication_id <= 0 OR typeof(kind) <> 'text' OR kind NOT IN ('view', 'download') OR typeof(occurred_at) <> 'integer' OR occurred_at <= 0 LIMIT 1`},
		}
	}
	checks = append(checks,
		struct{ object, query string }{object: "m5 publication current registry cardinality", query: `SELECT 1 FROM m5_publications p WHERE (SELECT COUNT(*) FROM m5_publication_public_ids registry WHERE registry.publication_id = p.id AND registry.superseded_at IS NULL) <> 1 LIMIT 1`},
		struct{ object, query string }{object: "m5 publication head contract", query: `SELECT 1 FROM m5_publication_heads head JOIN m5_publications p ON p.id = head.publication_id WHERE p.state = 'revoked' OR p.resource_id <> head.resource_id OR (SELECT COUNT(*) FROM m5_publication_public_ids registry WHERE registry.publication_id = p.id AND registry.superseded_at IS NULL AND registry.public_id = p.public_id) <> 1 LIMIT 1`},
		struct{ object, query string }{object: "m5 publication current registry match", query: `SELECT 1 FROM m5_publications p JOIN m5_publication_public_ids registry ON registry.publication_id = p.id AND registry.superseded_at IS NULL WHERE registry.public_id <> p.public_id LIMIT 1`},
		struct{ object, query string }{object: "m5 active publication block", query: `SELECT 1 FROM m5_publication_blocks block JOIN m5_publication_heads head ON head.resource_id = block.resource_id WHERE block.cleared_by_user_id IS NULL OR block.cleared_at IS NULL LIMIT 1`},
		struct{ object, query string }{object: "m5 publication counter cardinality", query: `SELECT 1 FROM m5_publications p WHERE (SELECT COUNT(*) FROM m5_publication_counters counter WHERE counter.publication_id = p.id) <> 1 LIMIT 1`},
		struct{ object, query string }{object: "m5 publication counter totals", query: `SELECT 1 FROM m5_publication_counters counter WHERE counter.view_count <> (SELECT COUNT(*) FROM m5_publication_access_events event WHERE event.publication_id = counter.publication_id AND event.kind = 'view') OR counter.download_count <> (SELECT COUNT(*) FROM m5_publication_access_events event WHERE event.publication_id = counter.publication_id AND event.kind = 'download') LIMIT 1`},
	)
	for _, check := range checks {
		var present int
		err := db.QueryRowContext(ctx, check.query).Scan(&present)
		if err == nil {
			return &SchemaDriftError{Object: check.object, Detail: "existing row is outside the publication authority contract"}
		}
		if err != sql.ErrNoRows {
			return schemaQueryError(check.object+" domain", err)
		}
	}
	return nil
}

func verifyM6ShareTransferDomains(ctx context.Context, db schemaQueryer, dialect Dialect) error {
	shareLifecycle := `(revoked_at IS NULL AND revocation_cause IS NULL AND version = 1 AND updated_at = created_at) OR (revoked_at IS NOT NULL AND revocation_cause IN ('owner', 'account_disable', 'resource_recycle', 'restore') AND revoked_at >= created_at AND version = 2 AND updated_at = revoked_at)`
	shareTarget := `(target_type = 'resource' AND resource_id IS NOT NULL AND folder_id IS NULL) OR (target_type = 'folder' AND resource_id IS NULL AND folder_id IS NOT NULL)`
	runtimeState := `(state = 'active' AND current_marker = '1' AND stopped_at IS NULL AND started_at <= heartbeat_at AND heartbeat_at < lease_expires_at AND updated_at = heartbeat_at) OR (state = 'released' AND current_marker IS NULL AND stopped_at IS NOT NULL AND stopped_at >= heartbeat_at AND heartbeat_at >= started_at AND updated_at = stopped_at) OR (state = 'expired' AND current_marker IS NULL AND stopped_at IS NOT NULL AND stopped_at >= heartbeat_at AND heartbeat_at >= started_at AND updated_at = stopped_at)`
	attemptState := `(state = 'admitted' AND state_version = 1 AND write_intent_at IS NULL AND finalized_at IS NULL AND updated_at = created_at) OR (state = 'released_prewrite' AND state_version = 2 AND write_intent_at IS NULL AND finalized_at >= created_at AND updated_at = finalized_at) OR (state = 'write_intent' AND state_version = 2 AND write_intent_at >= created_at AND finalized_at IS NULL AND updated_at = write_intent_at) OR (state IN ('completed', 'interrupted', 'unknown') AND state_version = 3 AND write_intent_at >= created_at AND finalized_at >= write_intent_at AND updated_at = finalized_at)`
	checks := []struct {
		object string
		query  string
	}{
		{object: "m6_shares", query: `SELECT 1 FROM m6_shares WHERE id <= 0 OR owner_user_id <= 0 OR creator_user_id <= 0 OR owner_user_id <> creator_user_id OR target_type NOT IN ('resource', 'folder') OR CASE WHEN ` + shareTarget + ` THEN 0 ELSE 1 END = 1 OR OCTET_LENGTH(token_hmac) <> 32 OR CHAR_LENGTH(key_id) NOT BETWEEN 1 AND 64 OR key_id REGEXP '[^ -~]' OR CHAR_LENGTH(sharer_display_name_snapshot) NOT BETWEEN 1 AND 191 OR created_at <= 0 OR expires_at <= created_at OR revoked_at IS NOT NULL AND revoked_at < created_at OR revocation_cause IS NOT NULL AND revocation_cause NOT IN ('owner', 'account_disable', 'resource_recycle', 'restore') OR version <= 0 OR updated_at < created_at OR CASE WHEN ` + shareLifecycle + ` THEN 0 ELSE 1 END = 1 LIMIT 1`},
		{object: "m6_share_download_policies", query: `SELECT 1 FROM m6_share_download_policies WHERE share_id <= 0 OR max_downloads IS NOT NULL AND max_downloads <= 0 OR consumed_downloads < 0 OR reserved_downloads < 0 OR version <= 0 OR updated_at <= 0 OR max_downloads IS NOT NULL AND (consumed_downloads > max_downloads OR reserved_downloads > max_downloads - consumed_downloads) LIMIT 1`},
		{object: "m6_share_counters", query: `SELECT 1 FROM m6_share_counters WHERE share_id <= 0 OR page_view_count < 0 OR download_count < 0 OR updated_at <= 0 LIMIT 1`},
		{object: "m6_runtime_instances", query: `SELECT 1 FROM m6_runtime_instances WHERE fencing_token <= 0 OR CHAR_LENGTH(instance_id) <> 43 OR instance_id REGEXP '[^A-Za-z0-9_-]' OR current_marker IS NOT NULL AND current_marker <> '1' OR state NOT IN ('active', 'released', 'expired') OR started_at <= 0 OR heartbeat_at < started_at OR lease_expires_at <= started_at OR stopped_at IS NOT NULL AND stopped_at < started_at OR updated_at < started_at OR CASE WHEN ` + runtimeState + ` THEN 0 ELSE 1 END = 1 LIMIT 1`},
		{object: "m6_transfer_attempts", query: `SELECT 1 FROM m6_transfer_attempts WHERE CHAR_LENGTH(id) <> 43 OR id REGEXP '[^A-Za-z0-9_-]' OR share_id <= 0 OR resource_id <= 0 OR owner_user_id <= 0 OR blob_id <= 0 OR response_size_bytes < 0 OR OCTET_LENGTH(blob_sha256) <> 32 OR CHAR_LENGTH(artifact_identity) <> 48 OR artifact_identity <> LOWER(artifact_identity) OR artifact_identity REGEXP '[^0-9a-f]' OR admitted_share_version <= 0 OR CHAR_LENGTH(runtime_instance_id) <> 43 OR runtime_instance_id REGEXP '[^A-Za-z0-9_-]' OR runtime_fencing_token <= 0 OR state NOT IN ('admitted', 'released_prewrite', 'write_intent', 'completed', 'interrupted', 'unknown') OR state_version <= 0 OR created_at <= 0 OR admission_expires_at <= created_at OR write_intent_at IS NOT NULL AND write_intent_at < created_at OR finalized_at IS NOT NULL AND finalized_at < created_at OR updated_at < created_at OR CASE WHEN ` + attemptState + ` THEN 0 ELSE 1 END = 1 LIMIT 1`},
		{object: "m6_share_access_events", query: `SELECT 1 FROM m6_share_access_events WHERE CHAR_LENGTH(event_id) <> 43 OR event_id REGEXP '[^A-Za-z0-9_-]' OR share_id <= 0 OR transfer_attempt_id IS NOT NULL AND (CHAR_LENGTH(transfer_attempt_id) <> 43 OR transfer_attempt_id REGEXP '[^A-Za-z0-9_-]') OR kind NOT IN ('page_view', 'download') OR occurred_at <= 0 OR kind = 'page_view' AND transfer_attempt_id IS NOT NULL OR kind = 'download' AND (transfer_attempt_id IS NULL OR event_id <> transfer_attempt_id) LIMIT 1`},
		{object: "m6_share_authority", query: `SELECT 1 FROM m6_share_authority WHERE id <> '1' OR contract_version <> '1' OR legacy_m2_state <> 'disabled' OR v2_state <> 'enabled' OR cutover_event_id <= 0 OR legacy_share_id_cutoff < 0 OR CHAR_LENGTH(legacy_inventory_digest) <> 64 OR legacy_inventory_digest REGEXP '[^0-9a-f]' OR OCTET_LENGTH(projection_binding) <> 32 OR updated_at <= 0 LIMIT 1`},
	}
	if dialect == SQLite {
		runtimeState = `(state = 'active' AND current_marker = 1 AND stopped_at IS NULL AND started_at <= heartbeat_at AND heartbeat_at < lease_expires_at AND updated_at = heartbeat_at) OR (state = 'released' AND current_marker IS NULL AND stopped_at IS NOT NULL AND stopped_at >= heartbeat_at AND heartbeat_at >= started_at AND updated_at = stopped_at) OR (state = 'expired' AND current_marker IS NULL AND stopped_at IS NOT NULL AND stopped_at >= heartbeat_at AND heartbeat_at >= started_at AND updated_at = stopped_at)`
		checks = []struct {
			object string
			query  string
		}{
			{object: "m6_shares", query: `SELECT 1 FROM m6_shares WHERE typeof(id) <> 'integer' OR id <= 0 OR typeof(owner_user_id) <> 'integer' OR owner_user_id <= 0 OR typeof(creator_user_id) <> 'integer' OR creator_user_id <= 0 OR owner_user_id <> creator_user_id OR typeof(target_type) <> 'text' OR target_type NOT IN ('resource', 'folder') OR resource_id IS NOT NULL AND (typeof(resource_id) <> 'integer' OR resource_id <= 0) OR folder_id IS NOT NULL AND (typeof(folder_id) <> 'integer' OR folder_id <= 0) OR CASE WHEN ` + shareTarget + ` THEN 0 ELSE 1 END = 1 OR typeof(token_hmac) <> 'blob' OR length(token_hmac) <> 32 OR typeof(key_id) <> 'text' OR length(CAST(key_id AS BLOB)) NOT BETWEEN 1 AND 64 OR key_id GLOB '*[^ -~]*' OR typeof(sharer_display_name_snapshot) <> 'text' OR length(sharer_display_name_snapshot) NOT BETWEEN 1 AND 191 OR typeof(created_at) <> 'integer' OR created_at <= 0 OR typeof(expires_at) <> 'integer' OR expires_at <= created_at OR revoked_at IS NOT NULL AND (typeof(revoked_at) <> 'integer' OR revoked_at < created_at) OR revocation_cause IS NOT NULL AND (typeof(revocation_cause) <> 'text' OR revocation_cause NOT IN ('owner', 'account_disable', 'resource_recycle', 'restore')) OR typeof(version) <> 'integer' OR version <= 0 OR typeof(updated_at) <> 'integer' OR updated_at < created_at OR CASE WHEN ` + shareLifecycle + ` THEN 0 ELSE 1 END = 1 LIMIT 1`},
			{object: "m6_share_download_policies", query: `SELECT 1 FROM m6_share_download_policies WHERE typeof(share_id) <> 'integer' OR share_id <= 0 OR max_downloads IS NOT NULL AND (typeof(max_downloads) <> 'integer' OR max_downloads <= 0) OR typeof(consumed_downloads) <> 'integer' OR consumed_downloads < 0 OR typeof(reserved_downloads) <> 'integer' OR reserved_downloads < 0 OR typeof(version) <> 'integer' OR version <= 0 OR typeof(updated_at) <> 'integer' OR updated_at <= 0 OR max_downloads IS NOT NULL AND (consumed_downloads > max_downloads OR reserved_downloads > max_downloads - consumed_downloads) LIMIT 1`},
			{object: "m6_share_counters", query: `SELECT 1 FROM m6_share_counters WHERE typeof(share_id) <> 'integer' OR share_id <= 0 OR typeof(page_view_count) <> 'integer' OR page_view_count < 0 OR typeof(download_count) <> 'integer' OR download_count < 0 OR typeof(updated_at) <> 'integer' OR updated_at <= 0 LIMIT 1`},
			{object: "m6_runtime_instances", query: `SELECT 1 FROM m6_runtime_instances WHERE typeof(fencing_token) <> 'integer' OR fencing_token <= 0 OR typeof(instance_id) <> 'text' OR length(CAST(instance_id AS BLOB)) <> 43 OR instance_id GLOB '*[^A-Za-z0-9_-]*' OR current_marker IS NOT NULL AND (typeof(current_marker) <> 'integer' OR current_marker <> 1) OR typeof(state) <> 'text' OR state NOT IN ('active', 'released', 'expired') OR typeof(started_at) <> 'integer' OR started_at <= 0 OR typeof(heartbeat_at) <> 'integer' OR heartbeat_at < started_at OR typeof(lease_expires_at) <> 'integer' OR lease_expires_at <= started_at OR stopped_at IS NOT NULL AND (typeof(stopped_at) <> 'integer' OR stopped_at < started_at) OR typeof(updated_at) <> 'integer' OR updated_at < started_at OR CASE WHEN ` + runtimeState + ` THEN 0 ELSE 1 END = 1 LIMIT 1`},
			{object: "m6_transfer_attempts", query: `SELECT 1 FROM m6_transfer_attempts WHERE typeof(id) <> 'text' OR length(CAST(id AS BLOB)) <> 43 OR id GLOB '*[^A-Za-z0-9_-]*' OR typeof(share_id) <> 'integer' OR share_id <= 0 OR typeof(resource_id) <> 'integer' OR resource_id <= 0 OR typeof(owner_user_id) <> 'integer' OR owner_user_id <= 0 OR typeof(blob_id) <> 'integer' OR blob_id <= 0 OR typeof(response_size_bytes) <> 'integer' OR response_size_bytes < 0 OR typeof(blob_sha256) <> 'blob' OR length(blob_sha256) <> 32 OR typeof(artifact_identity) <> 'text' OR length(CAST(artifact_identity AS BLOB)) <> 48 OR artifact_identity GLOB '*[^0-9a-f]*' OR typeof(admitted_share_version) <> 'integer' OR admitted_share_version <= 0 OR typeof(runtime_instance_id) <> 'text' OR length(CAST(runtime_instance_id AS BLOB)) <> 43 OR runtime_instance_id GLOB '*[^A-Za-z0-9_-]*' OR typeof(runtime_fencing_token) <> 'integer' OR runtime_fencing_token <= 0 OR typeof(state) <> 'text' OR state NOT IN ('admitted', 'released_prewrite', 'write_intent', 'completed', 'interrupted', 'unknown') OR typeof(state_version) <> 'integer' OR state_version <= 0 OR typeof(created_at) <> 'integer' OR created_at <= 0 OR typeof(admission_expires_at) <> 'integer' OR admission_expires_at <= created_at OR write_intent_at IS NOT NULL AND (typeof(write_intent_at) <> 'integer' OR write_intent_at < created_at) OR finalized_at IS NOT NULL AND (typeof(finalized_at) <> 'integer' OR finalized_at < created_at) OR typeof(updated_at) <> 'integer' OR updated_at < created_at OR CASE WHEN ` + attemptState + ` THEN 0 ELSE 1 END = 1 LIMIT 1`},
			{object: "m6_share_access_events", query: `SELECT 1 FROM m6_share_access_events WHERE typeof(event_id) <> 'text' OR length(CAST(event_id AS BLOB)) <> 43 OR event_id GLOB '*[^A-Za-z0-9_-]*' OR typeof(share_id) <> 'integer' OR share_id <= 0 OR transfer_attempt_id IS NOT NULL AND (typeof(transfer_attempt_id) <> 'text' OR length(CAST(transfer_attempt_id AS BLOB)) <> 43 OR transfer_attempt_id GLOB '*[^A-Za-z0-9_-]*') OR typeof(kind) <> 'text' OR kind NOT IN ('page_view', 'download') OR typeof(occurred_at) <> 'integer' OR occurred_at <= 0 OR kind = 'page_view' AND transfer_attempt_id IS NOT NULL OR kind = 'download' AND (transfer_attempt_id IS NULL OR event_id <> transfer_attempt_id) LIMIT 1`},
			{object: "m6_share_authority", query: `SELECT 1 FROM m6_share_authority WHERE typeof(id) <> 'integer' OR id <> 1 OR typeof(contract_version) <> 'integer' OR contract_version <> 1 OR typeof(legacy_m2_state) <> 'text' OR legacy_m2_state <> 'disabled' OR typeof(v2_state) <> 'text' OR v2_state <> 'enabled' OR typeof(cutover_event_id) <> 'integer' OR cutover_event_id <= 0 OR typeof(legacy_share_id_cutoff) <> 'integer' OR legacy_share_id_cutoff < 0 OR typeof(legacy_inventory_digest) <> 'text' OR length(CAST(legacy_inventory_digest AS BLOB)) <> 64 OR legacy_inventory_digest GLOB '*[^0-9a-f]*' OR typeof(projection_binding) <> 'blob' OR length(projection_binding) <> 32 OR typeof(updated_at) <> 'integer' OR updated_at <= 0 LIMIT 1`},
		}
	}
	checks = append(checks,
		struct{ object, query string }{object: "m6 Share policy/counter cardinality", query: `SELECT 1 FROM m6_shares share WHERE (SELECT COUNT(*) FROM m6_share_download_policies policy WHERE policy.share_id = share.id) <> 1 OR (SELECT COUNT(*) FROM m6_share_counters counter WHERE counter.share_id = share.id) <> 1 LIMIT 1`},
		struct{ object, query string }{object: "m6 Share reserved downloads", query: `SELECT 1 FROM m6_share_download_policies policy WHERE policy.reserved_downloads <> (SELECT COUNT(*) FROM m6_transfer_attempts attempt WHERE attempt.share_id = policy.share_id AND attempt.state = 'admitted') LIMIT 1`},
		struct{ object, query string }{object: "m6 Share consumed downloads", query: `SELECT 1 FROM m6_share_download_policies policy JOIN m6_share_counters counter ON counter.share_id = policy.share_id WHERE policy.consumed_downloads <> counter.download_count OR policy.consumed_downloads <> (SELECT COUNT(*) FROM m6_transfer_attempts attempt WHERE attempt.share_id = policy.share_id AND attempt.state IN ('write_intent', 'completed', 'interrupted', 'unknown')) OR policy.consumed_downloads <> (SELECT COUNT(*) FROM m6_share_access_events event WHERE event.share_id = policy.share_id AND event.kind = 'download') LIMIT 1`},
		struct{ object, query string }{object: "m6 Share page views", query: `SELECT 1 FROM m6_share_counters counter WHERE counter.page_view_count <> (SELECT COUNT(*) FROM m6_share_access_events event WHERE event.share_id = counter.share_id AND event.kind = 'page_view') LIMIT 1`},
		struct{ object, query string }{object: "m6 transfer attempt event contract", query: `SELECT 1 FROM m6_transfer_attempts attempt WHERE (attempt.state IN ('write_intent', 'completed', 'interrupted', 'unknown') AND (SELECT COUNT(*) FROM m6_share_access_events event WHERE event.transfer_attempt_id = attempt.id AND event.share_id = attempt.share_id AND event.kind = 'download' AND event.event_id = attempt.id) <> 1) OR (attempt.state IN ('admitted', 'released_prewrite') AND (SELECT COUNT(*) FROM m6_share_access_events event WHERE event.transfer_attempt_id = attempt.id) <> 0) LIMIT 1`},
		struct{ object, query string }{object: "m6 runtime current cardinality", query: `SELECT 1 WHERE (SELECT COUNT(*) FROM m6_runtime_instances WHERE current_marker IS NOT NULL) <> (SELECT COUNT(*) FROM m6_runtime_instances WHERE state = 'active') OR (SELECT COUNT(*) FROM m6_runtime_instances WHERE current_marker IS NOT NULL) > 1`},
	)
	for _, check := range checks {
		var present int
		err := db.QueryRowContext(ctx, check.query).Scan(&present)
		if err == nil {
			return &SchemaDriftError{Object: check.object, Detail: "existing row is outside the Share transfer authority contract"}
		}
		if err != sql.ErrNoRows {
			return schemaQueryError(check.object+" domain", err)
		}
	}

	var installed, authorityRows, m6Rows int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_install_state WHERE installed_at IS NOT NULL`).Scan(&installed); err != nil {
		return schemaQueryError("m6 installed Share contract", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM m6_share_authority`).Scan(&authorityRows); err != nil {
		return schemaQueryError("m6_share_authority cardinality", err)
	}
	if installed != 0 {
		if authorityRows != 1 {
			return &SchemaDriftError{Object: "m6_share_authority cardinality", Detail: "installed v10 database must contain exactly one authority row"}
		}
		return nil
	}
	if err := db.QueryRowContext(ctx, `SELECT
        (SELECT COUNT(*) FROM m6_shares) +
        (SELECT COUNT(*) FROM m6_share_download_policies) +
        (SELECT COUNT(*) FROM m6_share_counters) +
        (SELECT COUNT(*) FROM m6_runtime_instances) +
        (SELECT COUNT(*) FROM m6_transfer_attempts) +
        (SELECT COUNT(*) FROM m6_share_access_events) +
        (SELECT COUNT(*) FROM m6_share_authority)`).Scan(&m6Rows); err != nil {
		return schemaQueryError("m6 fresh inventory", err)
	}
	if m6Rows != 0 {
		return &SchemaDriftError{Object: "m6 fresh inventory", Detail: "uninstalled v10 database must keep all Share authority tables empty until bootstrap"}
	}
	return nil
}

func verifyTrafficDomains(ctx context.Context, db schemaQueryer, dialect Dialect) error {
	checks := []struct{ object, query string }{
		{"transfer_buckets", `SELECT 1 FROM transfer_buckets WHERE owner_user_id <= 0 OR period_start_utc <= 0 OR period_end_utc <= period_start_utc OR policy_version <= 0 OR limit_bytes < 0 OR committed_bytes < 0 OR reserved_bytes < 0 OR version <= 0 OR limit_bytes <> 0 AND (committed_bytes > limit_bytes OR reserved_bytes > limit_bytes - committed_bytes) LIMIT 1`},
		{"traffic_attempts", `SELECT 1 FROM traffic_attempts WHERE CHAR_LENGTH(id) <> 43 OR id REGEXP '[^A-Za-z0-9_-]' OR share_transfer_attempt_id IS NOT NULL AND (CHAR_LENGTH(share_transfer_attempt_id) <> 43 OR share_transfer_attempt_id REGEXP '[^A-Za-z0-9_-]') OR source_type NOT IN ('share_download', 'share_thumbnail', 'publication_download', 'publication_thumbnail', 'authenticated_download') OR resource_id <= 0 OR owner_user_id <= 0 OR content_blob_id <= 0 OR CHAR_LENGTH(runtime_instance_id) <> 43 OR runtime_instance_id REGEXP '[^A-Za-z0-9_-]' OR runtime_fencing_token <= 0 OR created_at <= 0 OR write_intent_at IS NOT NULL AND write_intent_at < created_at OR finalized_at IS NOT NULL AND finalized_at < created_at OR CASE WHEN (source_type = 'share_download' AND share_transfer_attempt_id = id) OR (source_type <> 'share_download' AND share_transfer_attempt_id IS NULL) THEN 0 ELSE 1 END = 1 OR CASE WHEN (state = 'admitted' AND write_intent_at IS NULL AND finalized_at IS NULL) OR (state = 'released_prewrite' AND write_intent_at IS NULL AND finalized_at >= created_at) OR (state = 'write_intent' AND write_intent_at >= created_at AND finalized_at IS NULL) OR (state IN ('completed', 'interrupted', 'unknown') AND write_intent_at >= created_at AND finalized_at >= write_intent_at) THEN 0 ELSE 1 END = 1 LIMIT 1`},
		{"traffic_attempt_reservations", `SELECT 1 FROM traffic_attempt_reservations WHERE CHAR_LENGTH(traffic_attempt_id) <> 43 OR traffic_attempt_id REGEXP '[^A-Za-z0-9_-]' OR period_start_utc <= 0 OR reserved_bytes < 0 OR actual_bytes < 0 OR actual_bytes > reserved_bytes OR settlement_state NOT IN ('active', 'settled', 'unknown') OR updated_at <= 0 OR settlement_state = 'active' AND actual_bytes <> 0 LIMIT 1`},
	}
	if dialect == SQLite {
		checks = []struct{ object, query string }{
			{"transfer_buckets", `SELECT 1 FROM transfer_buckets WHERE typeof(owner_user_id) <> 'integer' OR owner_user_id <= 0 OR typeof(period_start_utc) <> 'integer' OR period_start_utc <= 0 OR typeof(period_end_utc) <> 'integer' OR period_end_utc <= period_start_utc OR typeof(policy_version) <> 'integer' OR policy_version <= 0 OR typeof(limit_bytes) <> 'integer' OR limit_bytes < 0 OR typeof(committed_bytes) <> 'integer' OR committed_bytes < 0 OR typeof(reserved_bytes) <> 'integer' OR reserved_bytes < 0 OR typeof(version) <> 'integer' OR version <= 0 OR limit_bytes <> 0 AND (committed_bytes > limit_bytes OR reserved_bytes > limit_bytes - committed_bytes) LIMIT 1`},
			{"traffic_attempts", `SELECT 1 FROM traffic_attempts WHERE typeof(id) <> 'text' OR length(CAST(id AS BLOB)) <> 43 OR id GLOB '*[^A-Za-z0-9_-]*' OR share_transfer_attempt_id IS NOT NULL AND (typeof(share_transfer_attempt_id) <> 'text' OR length(CAST(share_transfer_attempt_id AS BLOB)) <> 43 OR share_transfer_attempt_id GLOB '*[^A-Za-z0-9_-]*') OR typeof(source_type) <> 'text' OR source_type NOT IN ('share_download', 'share_thumbnail', 'publication_download', 'publication_thumbnail', 'authenticated_download') OR typeof(resource_id) <> 'integer' OR resource_id <= 0 OR typeof(owner_user_id) <> 'integer' OR owner_user_id <= 0 OR typeof(content_blob_id) <> 'integer' OR content_blob_id <= 0 OR typeof(runtime_instance_id) <> 'text' OR length(CAST(runtime_instance_id AS BLOB)) <> 43 OR runtime_instance_id GLOB '*[^A-Za-z0-9_-]*' OR typeof(runtime_fencing_token) <> 'integer' OR runtime_fencing_token <= 0 OR typeof(created_at) <> 'integer' OR created_at <= 0 OR write_intent_at IS NOT NULL AND (typeof(write_intent_at) <> 'integer' OR write_intent_at < created_at) OR finalized_at IS NOT NULL AND (typeof(finalized_at) <> 'integer' OR finalized_at < created_at) OR CASE WHEN (source_type = 'share_download' AND share_transfer_attempt_id = id) OR (source_type <> 'share_download' AND share_transfer_attempt_id IS NULL) THEN 0 ELSE 1 END = 1 OR CASE WHEN (state = 'admitted' AND write_intent_at IS NULL AND finalized_at IS NULL) OR (state = 'released_prewrite' AND write_intent_at IS NULL AND finalized_at >= created_at) OR (state = 'write_intent' AND write_intent_at >= created_at AND finalized_at IS NULL) OR (state IN ('completed', 'interrupted', 'unknown') AND write_intent_at >= created_at AND finalized_at >= write_intent_at) THEN 0 ELSE 1 END = 1 LIMIT 1`},
			{"traffic_attempt_reservations", `SELECT 1 FROM traffic_attempt_reservations WHERE typeof(traffic_attempt_id) <> 'text' OR length(CAST(traffic_attempt_id AS BLOB)) <> 43 OR traffic_attempt_id GLOB '*[^A-Za-z0-9_-]*' OR typeof(period_start_utc) <> 'integer' OR period_start_utc <= 0 OR typeof(reserved_bytes) <> 'integer' OR reserved_bytes < 0 OR typeof(actual_bytes) <> 'integer' OR actual_bytes < 0 OR actual_bytes > reserved_bytes OR typeof(settlement_state) <> 'text' OR settlement_state NOT IN ('active', 'settled', 'unknown') OR typeof(updated_at) <> 'integer' OR updated_at <= 0 OR settlement_state = 'active' AND actual_bytes <> 0 LIMIT 1`},
		}
	}
	checks = append(checks,
		struct{ object, query string }{"traffic attempt reservation cardinality", `SELECT 1 FROM traffic_attempts a LEFT JOIN traffic_attempt_reservations r ON r.traffic_attempt_id = a.id WHERE r.traffic_attempt_id IS NULL LIMIT 1`},
		struct{ object, query string }{"traffic reservation bucket", `SELECT 1 FROM traffic_attempt_reservations r JOIN traffic_attempts a ON a.id = r.traffic_attempt_id LEFT JOIN transfer_buckets b ON b.owner_user_id = a.owner_user_id AND b.period_start_utc = r.period_start_utc WHERE b.owner_user_id IS NULL OR a.created_at < b.period_start_utc OR a.created_at >= b.period_end_utc OR r.updated_at < a.created_at LIMIT 1`},
		struct{ object, query string }{"traffic settlement state", `SELECT 1 FROM traffic_attempt_reservations r JOIN traffic_attempts a ON a.id = r.traffic_attempt_id WHERE (a.state IN ('admitted', 'write_intent') AND r.settlement_state <> 'active') OR (a.state IN ('released_prewrite', 'completed', 'interrupted') AND r.settlement_state <> 'settled') OR (a.state = 'unknown' AND r.settlement_state <> 'unknown') OR (a.state = 'released_prewrite' AND r.actual_bytes <> 0) LIMIT 1`},
		struct{ object, query string }{"traffic Share identity", `SELECT 1 FROM traffic_attempts a JOIN m6_transfer_attempts s ON s.id = a.share_transfer_attempt_id WHERE a.source_type <> 'share_download' OR a.resource_id <> s.resource_id OR a.owner_user_id <> s.owner_user_id OR a.content_blob_id <> s.blob_id OR a.runtime_instance_id <> s.runtime_instance_id OR a.runtime_fencing_token <> s.runtime_fencing_token OR a.created_at <> s.created_at OR a.state <> s.state OR COALESCE(a.write_intent_at, -1) <> COALESCE(s.write_intent_at, -1) OR COALESCE(a.finalized_at, -1) <> COALESCE(s.finalized_at, -1) LIMIT 1`},
		struct{ object, query string }{"traffic bucket balances", `SELECT 1 FROM transfer_buckets b WHERE b.committed_bytes <> (SELECT COALESCE(SUM(r.actual_bytes), 0) FROM traffic_attempt_reservations r JOIN traffic_attempts a ON a.id = r.traffic_attempt_id WHERE a.owner_user_id = b.owner_user_id AND r.period_start_utc = b.period_start_utc AND r.settlement_state = 'settled') OR b.reserved_bytes <> (SELECT COALESCE(SUM(r.reserved_bytes), 0) FROM traffic_attempt_reservations r JOIN traffic_attempts a ON a.id = r.traffic_attempt_id WHERE a.owner_user_id = b.owner_user_id AND r.period_start_utc = b.period_start_utc AND r.settlement_state IN ('active', 'unknown')) LIMIT 1`},
	)
	for _, check := range checks {
		var present int
		err := db.QueryRowContext(ctx, check.query).Scan(&present)
		if err == nil {
			return &SchemaDriftError{Object: check.object, Detail: "existing row is outside the monthly traffic contract"}
		}
		if err != sql.ErrNoRows {
			return schemaQueryError(check.object+" domain", err)
		}
	}
	rows, err := db.QueryContext(ctx, `SELECT period_start_utc, period_end_utc FROM transfer_buckets`)
	if err != nil {
		return schemaQueryError("transfer_buckets periods", err)
	}
	for rows.Next() {
		var start, end int64
		if err := rows.Scan(&start, &end); err != nil {
			_ = rows.Close()
			return schemaQueryError("transfer_buckets periods", err)
		}
		month := time.UnixMicro(start).UTC()
		if month.Day() != 1 || month.Hour() != 0 || month.Minute() != 0 || month.Second() != 0 || month.Nanosecond() != 0 || time.Date(month.Year(), month.Month()+1, 1, 0, 0, 0, 0, time.UTC).UnixMicro() != end {
			_ = rows.Close()
			return &SchemaDriftError{Object: "transfer_buckets periods", Detail: "period is not a UTC calendar month"}
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return schemaQueryError("transfer_buckets periods", err)
	}
	return rows.Close()
}

func verifyRecyclePurgeDomains(ctx context.Context, db schemaQueryer, dialect Dialect) error {
	query := `SELECT 1 FROM recycle_entries WHERE resource_id <= 0 OR owner_user_id <= 0 OR recycled_at <= 0 OR purge_after < recycled_at OR state NOT IN ('recycled', 'restored', 'purge_pending', 'purged') LIMIT 1`
	purgeQuery := `SELECT 1 FROM purge_jobs WHERE id <= 0 OR resource_id <= 0 OR blob_id <= 0 OR state NOT IN ('pending', 'claimed', 'purge_intent', 'purged', 'reconcile_required') OR claim_expires_at IS NOT NULL AND claim_expires_at <= 0 OR CHAR_LENGTH(expected_storage_key) <> 64 OR CHAR_LENGTH(expected_artifact_id) <> 64 OR CHAR_LENGTH(expected_artifact_identity) <> 48 OR expected_size < 0 OR OCTET_LENGTH(expected_sha256) <> 32 OR updated_at <= 0 LIMIT 1`
	if dialect == SQLite {
		query = `SELECT 1 FROM recycle_entries WHERE typeof(resource_id) <> 'integer' OR resource_id <= 0 OR typeof(owner_user_id) <> 'integer' OR owner_user_id <= 0 OR typeof(recycled_at) <> 'integer' OR recycled_at <= 0 OR typeof(purge_after) <> 'integer' OR purge_after < recycled_at OR typeof(state) <> 'text' OR state NOT IN ('recycled', 'restored', 'purge_pending', 'purged') LIMIT 1`
		purgeQuery = `SELECT 1 FROM purge_jobs WHERE typeof(id) <> 'integer' OR id <= 0 OR typeof(resource_id) <> 'integer' OR resource_id <= 0 OR typeof(blob_id) <> 'integer' OR blob_id <= 0 OR typeof(state) <> 'text' OR state NOT IN ('pending', 'claimed', 'purge_intent', 'purged', 'reconcile_required') OR claim_expires_at IS NOT NULL AND (typeof(claim_expires_at) <> 'integer' OR claim_expires_at <= 0) OR typeof(expected_storage_key) <> 'text' OR length(CAST(expected_storage_key AS BLOB)) <> 64 OR expected_storage_key GLOB '*[^ -~]*' OR typeof(expected_artifact_id) <> 'text' OR length(CAST(expected_artifact_id AS BLOB)) <> 64 OR expected_artifact_id GLOB '*[^ -~]*' OR typeof(expected_artifact_identity) <> 'text' OR length(CAST(expected_artifact_identity AS BLOB)) <> 48 OR expected_artifact_identity GLOB '*[^ -~]*' OR typeof(expected_size) <> 'integer' OR expected_size < 0 OR typeof(expected_sha256) <> 'blob' OR length(expected_sha256) <> 32 OR typeof(updated_at) <> 'integer' OR updated_at <= 0 LIMIT 1`
	}
	for _, check := range []struct {
		object string
		query  string
	}{{"recycle_entries", query}, {"purge_jobs", purgeQuery}} {
		var present int
		err := db.QueryRowContext(ctx, check.query).Scan(&present)
		if err == nil {
			return &SchemaDriftError{Object: check.object, Detail: "existing row is outside the recycle and purge contract"}
		}
		if err != sql.ErrNoRows {
			return schemaQueryError(check.object+" domain", err)
		}
	}
	return nil
}

func verifyResourceDerivativeDomains(ctx context.Context, db schemaQueryer, dialect Dialect) error {
	query := `SELECT 1 FROM resource_derivatives d JOIN m4_resources r ON r.id = d.resource_id JOIN m4_blobs b ON b.id = d.blob_id WHERE d.id <= 0 OR d.resource_id <= 0 OR d.blob_id <= 0 OR d.kind <> 'thumbnail' OR d.generator_version <= 0 OR d.width NOT BETWEEN 1 AND 256 OR d.height NOT BETWEEN 1 AND 256 OR d.created_at <= 0 OR r.owner_user_id <> b.owner_user_id LIMIT 1`
	if dialect == SQLite {
		query = `SELECT 1 FROM resource_derivatives d JOIN m4_resources r ON r.id = d.resource_id JOIN m4_blobs b ON b.id = d.blob_id WHERE typeof(d.id) <> 'integer' OR d.id <= 0 OR typeof(d.resource_id) <> 'integer' OR d.resource_id <= 0 OR typeof(d.blob_id) <> 'integer' OR d.blob_id <= 0 OR typeof(d.kind) <> 'text' OR d.kind <> 'thumbnail' OR typeof(d.generator_version) <> 'integer' OR d.generator_version <= 0 OR typeof(d.width) <> 'integer' OR d.width NOT BETWEEN 1 AND 256 OR typeof(d.height) <> 'integer' OR d.height NOT BETWEEN 1 AND 256 OR typeof(d.created_at) <> 'integer' OR d.created_at <= 0 OR r.owner_user_id <> b.owner_user_id LIMIT 1`
	}
	var present int
	err := db.QueryRowContext(ctx, query).Scan(&present)
	if err == nil {
		return &SchemaDriftError{Object: "resource_derivatives", Detail: "existing row is outside the derivative contract"}
	}
	if err != sql.ErrNoRows {
		return schemaQueryError("resource_derivatives domain", err)
	}
	return nil
}

func verifyM4FolderCycles(ctx context.Context, db schemaQueryer) error {
	type folder struct {
		owner  int64
		parent sql.NullInt64
	}
	rows, err := db.QueryContext(ctx, `SELECT id, owner_user_id, parent_folder_id FROM m4_folders`)
	if err != nil {
		return schemaQueryError("m4_folders cycles", err)
	}
	folders := make(map[int64]folder)
	for rows.Next() {
		var id int64
		var value folder
		if err := rows.Scan(&id, &value.owner, &value.parent); err != nil {
			_ = rows.Close()
			return schemaQueryError("m4_folders cycles", err)
		}
		folders[id] = value
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return schemaQueryError("m4_folders cycles", err)
	}
	if err := rows.Close(); err != nil {
		return schemaQueryError("m4_folders cycles", err)
	}
	state := make(map[int64]uint8, len(folders))
	for start := range folders {
		if state[start] == 2 {
			continue
		}
		path := make([]int64, 0, 8)
		for id := start; ; {
			switch state[id] {
			case 1:
				return &SchemaDriftError{Object: "m4_folders cycles", Detail: "folder parent graph contains a cycle"}
			case 2:
				for _, pathID := range path {
					state[pathID] = 2
				}
				goto nextFolder
			}
			state[id] = 1
			path = append(path, id)
			current := folders[id]
			if !current.parent.Valid {
				for _, pathID := range path {
					state[pathID] = 2
				}
				goto nextFolder
			}
			parent, ok := folders[current.parent.Int64]
			if !ok || parent.owner != current.owner {
				return &SchemaDriftError{Object: "m4_folders parent owner", Detail: "folder parent is absent or belongs to another owner"}
			}
			id = current.parent.Int64
		}
	nextFolder:
	}
	return nil
}

func verifySQLiteSchema(ctx context.Context, db *sql.DB) error {
	return verifySQLiteCatalogPrefixWith(ctx, db, len(initialCatalog))
}

func verifySQLiteDataDomains(ctx context.Context, db *sql.DB) error {
	return verifySQLiteCatalogPrefixDomains(ctx, db, len(initialCatalog))
}

func verifyMySQLSchema(ctx context.Context, db *sql.DB) error {
	compatibility, err := InspectMySQLCompatibility(ctx, db)
	if err != nil {
		return err
	}
	rows, err := db.QueryContext(ctx, `SELECT table_name, engine, row_format, table_collation FROM information_schema.tables WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE' ORDER BY table_name`)
	if err != nil {
		return schemaQueryError("tables", err)
	}
	var tables []string
	for rows.Next() {
		var table, engine, rowFormat, collation string
		if err := rows.Scan(&table, &engine, &rowFormat, &collation); err != nil {
			rows.Close()
			return schemaQueryError("tables", err)
		}
		tables = append(tables, table)
		if !strings.EqualFold(engine, "InnoDB") {
			rows.Close()
			return &SchemaDriftError{Object: table, Detail: "engine is not InnoDB"}
		}
		if !strings.EqualFold(rowFormat, "Dynamic") {
			rows.Close()
			return &SchemaDriftError{Object: table, Detail: "row format is not DYNAMIC"}
		}
		if !strings.EqualFold(collation, "utf8mb4_bin") {
			rows.Close()
			return &SchemaDriftError{Object: table, Detail: "table collation is not utf8mb4_bin"}
		}
	}
	if err := rows.Close(); err != nil {
		return schemaQueryError("tables", err)
	}
	if err := compareInventory("tables", tables, expectedTables(false)); err != nil {
		return err
	}
	views, err := queryStrings(ctx, db, `SELECT table_name FROM information_schema.views WHERE table_schema = DATABASE() ORDER BY table_name`)
	if err != nil {
		return schemaQueryError("views", err)
	}
	if len(views) != 0 {
		return &SchemaDriftError{Object: "views", Detail: "unexpected view present"}
	}
	if err := verifyMySQLExecutableObjectAuthority(ctx, db, compatibility); err != nil {
		return err
	}
	for table, expected := range expectedMySQLColumns {
		if err := verifyMySQLColumns(ctx, db, table, expected); err != nil {
			return err
		}
	}
	if err := verifyMySQLIndexInventory(ctx, db, compatibility); err != nil {
		return err
	}
	if err := verifyMySQLForeignKeys(ctx, db); err != nil {
		return err
	}
	if err := verifyMySQLForeignKeyRows(ctx, db); err != nil {
		return err
	}
	if compatibility.EnforcedCheckConstraint {
		if err := verifyMySQLChecks(ctx, db); err != nil {
			return err
		}
	}
	return verifyMySQLDataDomains(ctx, db)
}

// VerifyMySQLExecutableObjects authenticates the metadata authority used to
// reject executable objects which MySQL otherwise filters by caller privilege.
// It performs no writes.
func VerifyMySQLExecutableObjects(ctx context.Context, db *sql.DB) error {
	if db == nil {
		return ErrNilDatabase
	}
	compatibility, err := InspectMySQLCompatibility(ctx, db)
	if err != nil {
		return err
	}
	return verifyMySQLExecutableObjectAuthority(ctx, db, compatibility)
}

func verifyMySQLExecutableObjectAuthority(ctx context.Context, db *sql.DB, compatibility MySQLCompatibility) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return schemaQueryError("executable object authority", err)
	}
	defer conn.Close()
	return verifyMySQLExecutableObjectAuthorityConn(ctx, conn, compatibility)
}

func verifyMySQLExecutableObjectAuthorityConn(ctx context.Context, conn *sql.Conn, compatibility MySQLCompatibility) error {
	if compatibility.Major != 8 || compatibility.Minor != 4 {
		return &DatabaseSettingsError{
			Dialect: MySQL, Setting: "executable object guard", Expected: "Oracle MySQL 8.4.x", Actual: fmt.Sprintf("%d.%d.%d", compatibility.Major, compatibility.Minor, compatibility.Patch),
		}
	}
	partialRevokesAvailable := compatibility.Major > 8 || compatibility.Major == 8 && (compatibility.Minor > 0 || compatibility.Patch >= 16)
	var currentUser, database, currentRole string
	var partialRevokesValue int
	var err error
	if partialRevokesAvailable {
		err = conn.QueryRowContext(ctx, `SELECT CURRENT_USER(), DATABASE(), CURRENT_ROLE(), @@GLOBAL.partial_revokes`).Scan(&currentUser, &database, &currentRole, &partialRevokesValue)
	} else {
		err = conn.QueryRowContext(ctx, `SELECT CURRENT_USER(), DATABASE(), CURRENT_ROLE()`).Scan(&currentUser, &database, &currentRole)
	}
	if err != nil {
		return schemaQueryError("executable object authority", err)
	}
	grantee, ok := mysqlCurrentGrantee(currentUser)
	if !ok {
		return &SchemaDriftError{Object: "executable object authority", Detail: "database account identity is not canonical"}
	}
	if currentUser != mysqlApplicationAccount {
		return &SchemaDriftError{Object: "executable object authority", Detail: "database account identity differs from the deployment contract"}
	}
	if !safeMySQLGuardDatabase(database) {
		return &SchemaDriftError{Object: "executable object authority", Detail: "database name is outside the guard contract"}
	}
	if !strings.EqualFold(strings.TrimSpace(currentRole), "NONE") {
		return &SchemaDriftError{Object: "executable object authority", Detail: "database account has an active role"}
	}
	if partialRevokesValue != 0 && partialRevokesValue != 1 {
		return &SchemaDriftError{Object: "executable object authority", Detail: "partial_revokes setting is invalid"}
	}
	partialRevokes := partialRevokesValue == 1
	query := `SELECT table_schema, privilege_type, is_grantable FROM information_schema.schema_privileges WHERE CAST(grantee AS BINARY) = CAST(? AS BINARY) ORDER BY CAST(table_schema AS BINARY), privilege_type`
	if partialRevokesAvailable {
		query = `SELECT table_schema, privilege_type, is_grantable, @@GLOBAL.partial_revokes FROM information_schema.schema_privileges WHERE CAST(grantee AS BINARY) = CAST(? AS BINARY) ORDER BY CAST(table_schema AS BINARY), privilege_type`
	}
	rows, err := conn.QueryContext(ctx, query, grantee)
	if err != nil {
		return schemaQueryError("executable object authority", err)
	}
	defer rows.Close()
	var privileges []mysqlSchemaPrivilege
	for rows.Next() {
		var privilege mysqlSchemaPrivilege
		var grantable string
		if partialRevokesAvailable {
			var observedPartialRevokes int
			err = rows.Scan(&privilege.pattern, &privilege.privilege, &grantable, &observedPartialRevokes)
			if err == nil && observedPartialRevokes != partialRevokesValue {
				return &SchemaDriftError{Object: "executable object authority", Detail: "partial_revokes changed during verification"}
			}
		} else {
			err = rows.Scan(&privilege.pattern, &privilege.privilege, &grantable)
		}
		if err != nil {
			return schemaQueryError("executable object authority", err)
		}
		if !strings.EqualFold(grantable, "NO") {
			return &SchemaDriftError{Object: "executable object authority", Detail: "database account has a grant option"}
		}
		privileges = append(privileges, privilege)
	}
	if err := rows.Err(); err != nil {
		return schemaQueryError("executable object authority", err)
	}
	if err := rows.Close(); err != nil {
		return schemaQueryError("executable object authority", err)
	}
	globalRows, err := conn.QueryContext(ctx, `SELECT privilege_type, is_grantable FROM information_schema.user_privileges WHERE CAST(grantee AS BINARY) = CAST(? AS BINARY) ORDER BY privilege_type`, grantee)
	if err != nil {
		return schemaQueryError("executable object authority", err)
	}
	var globalPrivileges []string
	for globalRows.Next() {
		var privilege, grantable string
		if err := globalRows.Scan(&privilege, &grantable); err != nil {
			_ = globalRows.Close()
			return schemaQueryError("executable object authority", err)
		}
		if !strings.EqualFold(grantable, "NO") {
			_ = globalRows.Close()
			return &SchemaDriftError{Object: "executable object authority", Detail: "database account has a grant option"}
		}
		globalPrivileges = append(globalPrivileges, privilege)
	}
	if err := globalRows.Err(); err != nil {
		_ = globalRows.Close()
		return schemaQueryError("executable object authority", err)
	}
	if err := globalRows.Close(); err != nil {
		return schemaQueryError("executable object authority", err)
	}
	var tablePrivileges, columnPrivileges, applicableRoles int
	if err := conn.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM information_schema.table_privileges WHERE CAST(grantee AS BINARY) = CAST(? AS BINARY)), (SELECT COUNT(*) FROM information_schema.column_privileges WHERE CAST(grantee AS BINARY) = CAST(? AS BINARY)), (SELECT COUNT(*) FROM information_schema.applicable_roles)`, grantee, grantee).Scan(&tablePrivileges, &columnPrivileges, &applicableRoles); err != nil {
		return schemaQueryError("executable object authority", err)
	}
	if tablePrivileges != 0 || columnPrivileges != 0 || applicableRoles != 0 {
		return &SchemaDriftError{Object: "executable object authority", Detail: "database account has table, column, or role authority outside the contract"}
	}
	grantRows, err := conn.QueryContext(ctx, `SHOW GRANTS`)
	if err != nil {
		return schemaQueryError("executable object authority", err)
	}
	var grantStatements []string
	for grantRows.Next() {
		var statement string
		if err := grantRows.Scan(&statement); err != nil {
			_ = grantRows.Close()
			return schemaQueryError("executable object authority", err)
		}
		grantStatements = append(grantStatements, statement)
	}
	if err := grantRows.Err(); err != nil {
		_ = grantRows.Close()
		return schemaQueryError("executable object authority", err)
	}
	if err := grantRows.Close(); err != nil {
		return schemaQueryError("executable object authority", err)
	}
	if !mysqlHasExactGrantStatements(grantStatements, database, partialRevokes) {
		return &SchemaDriftError{Object: "executable object authority", Detail: "database account grant statements differ from the deployment contract"}
	}
	if partialRevokesAvailable {
		var finalPartialRevokes int
		if err := conn.QueryRowContext(ctx, `SELECT @@GLOBAL.partial_revokes`).Scan(&finalPartialRevokes); err != nil {
			return schemaQueryError("executable object authority", err)
		}
		if finalPartialRevokes != partialRevokesValue {
			return &SchemaDriftError{Object: "executable object authority", Detail: "partial_revokes changed during verification"}
		}
	}
	if !mysqlHasExactSchemaPrivileges(privileges, database, partialRevokes) || !sameStringSet(globalPrivileges, requiredMySQLGlobalPrivileges) {
		return &SchemaDriftError{Object: "executable object authority", Detail: "database account privilege inventory differs from the deployment contract"}
	}
	if err := verifyMySQLGuardRoutine(ctx, conn, database); err != nil {
		return err
	}
	return verifyMySQLExecutableObjectInventory(ctx, conn, database)
}

func mysqlHasExactSchemaPrivileges(privileges []mysqlSchemaPrivilege, database string, partialRevokes bool) bool {
	matchingPatterns := make(map[string][]string)
	for _, privilege := range privileges {
		if !mysqlSchemaGrantMatches(privilege.pattern, database, partialRevokes) && !mysqlSchemaGrantMatches(privilege.pattern, mysqlExecutableGuardSchema, partialRevokes) {
			return false
		}
		matchingPatterns[privilege.pattern] = append(matchingPatterns[privilege.pattern], privilege.privilege)
	}
	if len(matchingPatterns) != 2 {
		return false
	}
	appMatches, guardMatches := 0, 0
	for pattern, privileges := range matchingPatterns {
		switch {
		case mysqlSchemaGrantMatches(pattern, database, partialRevokes):
			if !sameStringSet(privileges, requiredMySQLSchemaPrivileges) {
				return false
			}
			appMatches++
		case mysqlSchemaGrantMatches(pattern, mysqlExecutableGuardSchema, partialRevokes):
			if !sameStringSet(privileges, map[string]bool{"EXECUTE": true}) {
				return false
			}
			guardMatches++
		default:
			return false
		}
	}
	return appMatches == 1 && guardMatches == 1
}

func sameStringSet(actual []string, expected map[string]bool) bool {
	if len(actual) != len(expected) {
		return false
	}
	seen := make(map[string]bool, len(actual))
	for _, value := range actual {
		value = strings.ToUpper(value)
		if !expected[value] || seen[value] {
			return false
		}
		seen[value] = true
	}
	return true
}

func mysqlHasExactGrantStatements(actual []string, database string, partialRevokes bool) bool {
	if !safeMySQLGuardDatabase(database) {
		return false
	}
	appSchema := mysqlGrantSchemaPattern(database, partialRevokes)
	guardSchema := mysqlGrantSchemaPattern(mysqlExecutableGuardSchema, partialRevokes)
	account := "`gfp_app`@`%`"
	expected := map[string]bool{
		"GRANT USAGE ON *.* TO " + account:        true,
		"GRANT SHOW_ROUTINE ON *.* TO " + account: true,
		"GRANT SELECT, INSERT, UPDATE, DELETE, CREATE, DROP, REFERENCES, INDEX, ALTER ON `" + appSchema + "`.* TO " + account: true,
		"GRANT EXECUTE ON `" + guardSchema + "`.* TO " + account:                                                              true,
	}
	return sameExactStringSet(actual, expected)
}

func mysqlGrantSchemaPattern(database string, partialRevokes bool) string {
	if partialRevokes {
		return database
	}
	return strings.ReplaceAll(database, "_", `\_`)
}

func sameExactStringSet(actual []string, expected map[string]bool) bool {
	if len(actual) != len(expected) {
		return false
	}
	seen := make(map[string]bool, len(actual))
	for _, value := range actual {
		if !expected[value] || seen[value] {
			return false
		}
		seen[value] = true
	}
	return true
}

func safeMySQLGuardDatabase(database string) bool {
	if database == "" || len(database) > 64 {
		return false
	}
	for index := 0; index < len(database); index++ {
		character := database[index]
		if character >= 'a' && character <= 'z' || character >= '0' && character <= '9' || character == '_' {
			continue
		}
		return false
	}
	return true
}

func mysqlGuardRoutineBody(database string) string {
	return `SELECT '` + database + `' AS guarded_schema, '` + mysqlExecutableGuardMarker + `' AS object_name, 'guard' AS object_type
  UNION ALL SELECT '` + database + `', trigger_name, 'trigger' FROM information_schema.triggers WHERE BINARY trigger_schema = BINARY '` + database + `'
  UNION ALL SELECT '` + database + `', event_name, 'event' FROM information_schema.events WHERE BINARY event_schema = BINARY '` + database + `'
  UNION ALL SELECT '` + database + `', routine_name, LOWER(routine_type) FROM information_schema.routines WHERE BINARY routine_schema = BINARY '` + database + `'`
}

func mysqlGuardRoutineDefinitionMatches(actual, database string) bool {
	actual = normalizeDDL(actual)
	expected := normalizeDDL(mysqlGuardRoutineBody(database))
	return actual == expected || strings.TrimSuffix(actual, ";") == expected && strings.HasSuffix(actual, ";")
}

func verifyMySQLGuardRoutine(ctx context.Context, db schemaQueryer, database string) error {
	var routineType, routineBody, securityType, dataAccess, deterministic, definer string
	var definition sql.NullString
	err := db.QueryRowContext(ctx, `SELECT routine_type, routine_body, security_type, sql_data_access, is_deterministic, definer, routine_definition FROM information_schema.routines WHERE routine_schema = ? AND routine_name = ?`, mysqlExecutableGuardSchema, mysqlExecutableGuardRoutine).Scan(&routineType, &routineBody, &securityType, &dataAccess, &deterministic, &definer, &definition)
	if err != nil {
		return schemaQueryError("executable object guard", err)
	}
	if !strings.EqualFold(routineType, "PROCEDURE") || !strings.EqualFold(routineBody, "SQL") || !strings.EqualFold(securityType, "DEFINER") || !strings.EqualFold(dataAccess, "READS SQL DATA") || !strings.EqualFold(deterministic, "NO") || definer != "root@localhost" || !definition.Valid || !mysqlGuardRoutineDefinitionMatches(definition.String, database) {
		return &SchemaDriftError{Object: "executable object guard", Detail: "guard routine definition or authority differs"}
	}
	return nil
}

func verifyMySQLExecutableObjectInventory(ctx context.Context, db schemaQueryer, database string) error {
	rows, err := db.QueryContext(ctx, `CALL `+mysqlExecutableGuardSchema+`.`+mysqlExecutableGuardRoutine+`()`) // Identifiers are repository constants.
	if err != nil {
		return schemaQueryError("executable objects", err)
	}
	defer rows.Close()
	return verifyMySQLExecutableObjectRows(rows, database)
}

func verifyMySQLExecutableObjectRows(rows *sql.Rows, database string) error {
	columns, err := rows.Columns()
	if err != nil || len(columns) != 3 || columns[0] != "guarded_schema" || columns[1] != "object_name" || columns[2] != "object_type" {
		return &SchemaDriftError{Object: "executable objects", Detail: "guard result schema differs"}
	}
	guardRows := 0
	for rows.Next() {
		var guardedSchema, objectName, objectType string
		if err := rows.Scan(&guardedSchema, &objectName, &objectType); err != nil {
			return schemaQueryError("executable objects", err)
		}
		if guardedSchema == database && objectName == mysqlExecutableGuardMarker && objectType == "guard" {
			guardRows++
			continue
		}
		return &SchemaDriftError{Object: "executable objects", Detail: "unexpected trigger, event, procedure, or function present"}
	}
	if err := rows.Err(); err != nil {
		return schemaQueryError("executable objects", err)
	}
	if guardRows != 1 {
		return &SchemaDriftError{Object: "executable objects", Detail: "guard sentinel inventory differs"}
	}
	return nil
}

func mysqlSchemaGrantMatches(pattern, database string, partialRevokes bool) bool {
	if pattern == "" || database == "" || !utf8.ValidString(pattern) || !utf8.ValidString(database) {
		return false
	}
	if partialRevokes {
		return pattern == database
	}
	literal := make([]byte, 0, len(pattern))
	for i := 0; i < len(pattern); i++ {
		switch pattern[i] {
		case '_', '%':
			return false
		case '\\':
			if i+1 == len(pattern) {
				literal = append(literal, pattern[i])
				continue
			}
			i++
			literal = append(literal, pattern[i])
		default:
			literal = append(literal, pattern[i])
		}
	}
	return string(literal) == database
}

func mysqlCurrentGrantee(currentUser string) (string, bool) {
	separator := strings.LastIndexByte(currentUser, '@')
	if separator <= 0 || separator == len(currentUser)-1 || strings.ContainsAny(currentUser, "'\\\x00") {
		return "", false
	}
	return "'" + currentUser[:separator] + "'@'" + currentUser[separator+1:] + "'", true
}

func verifySQLiteTableDefinitions(ctx context.Context, db *sql.DB) error {
	expected := map[string]string{
		"schema_migrations":     sqliteLedgerSQL,
		"schema_migration_lock": sqliteLockSQL,
	}
	for _, migration := range Catalog() {
		statements, err := migration.Statements(SQLite)
		if err != nil {
			return schemaQueryError("SQLite catalog", err)
		}
		for _, statement := range statements {
			for table := range schemaColumns {
				if strings.HasPrefix(statement, "CREATE TABLE "+table+" ") {
					expected[table] = statement
					continue
				}
				prefix := "ALTER TABLE " + table + " ADD COLUMN "
				if strings.HasPrefix(statement, prefix) {
					definition, ok := expected[table]
					if !ok {
						return &SchemaDriftError{Object: table, Detail: "add-column migration precedes table creation"}
					}
					insertion := strings.LastIndex(definition, "\n    FOREIGN KEY")
					if insertion < 0 {
						insertion = strings.LastIndex(definition, ")")
					}
					if insertion < 0 {
						return &SchemaDriftError{Object: table, Detail: "catalog table definition is malformed"}
					}
					expected[table] = definition[:insertion] + "\n    " + strings.TrimPrefix(statement, prefix) + "," + definition[insertion:]
				}
			}
		}
	}
	for table := range schemaColumns {
		var ddl string
		if err := db.QueryRowContext(ctx, `SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&ddl); err != nil {
			return schemaQueryError(table+" definition", err)
		}
		want, ok := expected[table]
		if !ok || normalizeDDL(ddl) != normalizeDDL(want) {
			return &SchemaDriftError{Object: table, Detail: fmt.Sprintf("table definition differs: want %s got %s", normalizeDDL(want), normalizeDDL(ddl))}
		}
	}
	return nil
}

func expectedTables(sqlite bool) []string {
	tables := make([]string, 0, len(schemaColumns))
	for table := range schemaColumns {
		if !sqlite && table == "schema_migration_lock" {
			continue
		}
		tables = append(tables, table)
	}
	sort.Strings(tables)
	return tables
}

func queryStrings(ctx context.Context, db schemaQueryer, query string, arguments ...interface{}) ([]string, error) {
	rows, err := db.QueryContext(ctx, query, arguments...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var values []string
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

func sqliteColumns(ctx context.Context, db schemaQueryer, table string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `PRAGMA table_info("`+table+`")`)
	if err != nil {
		return nil, schemaQueryError(table+" columns", err)
	}
	defer rows.Close()
	var columns []string
	for rows.Next() {
		var cid, notNull, primary int
		var name, dataType string
		var defaultValue interface{}
		if err := rows.Scan(&cid, &name, &dataType, &notNull, &defaultValue, &primary); err != nil {
			return nil, schemaQueryError(table+" columns", err)
		}
		columns = append(columns, name)
	}
	return columns, rows.Err()
}

func verifyMySQLColumns(ctx context.Context, db schemaQueryer, table string, expected []mysqlColumnSpec) error {
	rows, err := db.QueryContext(ctx, `SELECT column_name, column_type, is_nullable, column_default, extra, character_set_name, collation_name FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = ? ORDER BY ordinal_position`, table)
	if err != nil {
		return schemaQueryError(table+" columns", err)
	}
	defer rows.Close()
	actual := make([]mysqlColumnSpec, 0, len(expected))
	for rows.Next() {
		var spec mysqlColumnSpec
		var nullable string
		var defaultValue, charset, collation sql.NullString
		if err := rows.Scan(&spec.name, &spec.columnType, &nullable, &defaultValue, &spec.extra, &charset, &collation); err != nil {
			return schemaQueryError(table+" columns", err)
		}
		spec.columnType, spec.extra = normalizeMySQLColumnType(spec.columnType), strings.ToLower(spec.extra)
		spec.nullable = strings.EqualFold(nullable, "YES")
		spec.hasDefault = defaultValue.Valid
		if defaultValue.Valid {
			spec.defaultValue = defaultValue.String
		}
		if charset.Valid {
			spec.charset = strings.ToLower(charset.String)
		}
		if collation.Valid {
			spec.collation = strings.ToLower(collation.String)
		}
		actual = append(actual, spec)
	}
	if err := rows.Err(); err != nil {
		return schemaQueryError(table+" columns", err)
	}
	if len(actual) != len(expected) {
		return &SchemaDriftError{Object: table + " columns", Detail: "column inventory differs"}
	}
	for index := range expected {
		want := expected[index]
		want.columnType = normalizeMySQLColumnType(want.columnType)
		if actual[index] != want {
			return &SchemaDriftError{Object: table + "." + expected[index].name, Detail: "column definition differs"}
		}
	}
	return nil
}

func verifyMySQLChecks(ctx context.Context, db schemaQueryer) error {
	return verifyMySQLChecksForVersion(ctx, db, len(initialCatalog))
}

func verifyMySQLChecksForVersion(ctx context.Context, db schemaQueryer, applied int) error {
	for table := range catalogPrefixColumns(applied) {
		if err := verifyMySQLTableChecks(ctx, db, table); err != nil {
			return err
		}
	}
	return nil
}

func verifyMySQLTableChecks(ctx context.Context, db schemaQueryer, table string) error {
	rows, err := db.QueryContext(ctx, `SELECT tc.constraint_name, cc.check_clause, tc.enforced FROM information_schema.table_constraints tc JOIN information_schema.check_constraints cc ON cc.constraint_schema = tc.constraint_schema AND cc.constraint_name = tc.constraint_name WHERE tc.table_schema = DATABASE() AND tc.table_name = ? AND tc.constraint_type = 'CHECK' ORDER BY tc.constraint_name`, table)
	if err != nil {
		return schemaQueryError(table+" checks", err)
	}
	actual := make(map[string]string)
	for rows.Next() {
		var name, clause, enforced string
		if err := rows.Scan(&name, &clause, &enforced); err != nil {
			_ = rows.Close()
			return schemaQueryError(table+" checks", err)
		}
		if !strings.EqualFold(enforced, "YES") {
			_ = rows.Close()
			return &SchemaDriftError{Object: table + "." + name, Detail: "check constraint is not enforced"}
		}
		if _, exists := actual[name]; exists {
			_ = rows.Close()
			return &SchemaDriftError{Object: table + " checks", Detail: "check constraint inventory differs"}
		}
		actual[name] = normalizeCheck(clause)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return schemaQueryError(table+" checks", err)
	}
	if err := rows.Close(); err != nil {
		return schemaQueryError(table+" checks", err)
	}
	expected := expectedMySQLChecks[table]
	if len(actual) != len(expected) {
		return &SchemaDriftError{Object: table + " checks", Detail: "check constraint inventory differs"}
	}
	for name, acceptedClauses := range expected {
		clause, ok := actual[name]
		if !ok {
			return &SchemaDriftError{Object: table + " checks", Detail: "check constraint inventory differs"}
		}
		matched := false
		for _, accepted := range acceptedClauses {
			if clause == normalizeCheck(accepted) {
				matched = true
				break
			}
		}
		if !matched {
			return &SchemaDriftError{Object: table + "." + name, Detail: "check constraint differs"}
		}
	}
	return nil
}

func verifySQLiteChecks(ctx context.Context, db *sql.DB) error {
	for table, fragments := range requiredCheckFragments {
		var ddl string
		if err := db.QueryRowContext(ctx, `SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&ddl); err != nil {
			return schemaQueryError(table+" checks", err)
		}
		if err := requireDDLFragments(table, ddl, fragments); err != nil {
			return err
		}
	}
	return nil
}

func requireDDLFragments(table, ddl string, fragments []string) error {
	normalized := normalizeDDL(ddl)
	for _, fragment := range fragments {
		if !strings.Contains(normalized, normalizeDDL(fragment)) {
			return &SchemaDriftError{Object: table, Detail: "required CHECK constraint is absent"}
		}
	}
	return nil
}

func normalizeDDL(value string) string {
	var normalized strings.Builder
	for index := 0; index < len(value); {
		if end, ok := skipIfNotExists(value, index); ok {
			index = end
			continue
		}
		if value[index] == '_' {
			lower := strings.ToLower(value[index:])
			for _, introducer := range []string{"_utf8mb4", "_utf8mb3", "_ascii"} {
				if strings.HasPrefix(lower, introducer) && index+len(introducer) < len(value) && isSQLStringQuote(value[index+len(introducer)]) {
					index += len(introducer)
					goto next
				}
			}
		}
		switch value[index] {
		case ' ', '\t', '\r', '\n':
			index++
		case '\'', '"':
			end := quotedSQLEnd(value, index)
			if end <= index+1 || value[end-1] != value[index] {
				normalized.WriteString(value[index:])
				index = len(value)
				continue
			}
			normalized.WriteString(value[index:end])
			index = end
		case '`':
			end := quotedSQLEnd(value, index)
			if end <= index+1 || value[end-1] != value[index] {
				normalized.WriteString(value[index:])
				index = len(value)
				continue
			}
			identifier := value[index+1 : end-1]
			if simpleSQLIdentifier(identifier) {
				normalized.WriteString(strings.ToLower(identifier))
			} else {
				normalized.WriteString(value[index:end])
			}
			index = end
		default:
			character := value[index]
			if character >= 'A' && character <= 'Z' {
				character += 'a' - 'A'
			}
			normalized.WriteByte(character)
			index++
		}
	next:
	}
	return normalized.String()
}

func normalizeCheck(value string) string {
	value = normalizeMySQLMetadataLiterals(value)
	value = normalizeDDL(value)
	for len(value) >= 2 && value[0] == '(' && value[len(value)-1] == ')' && balancedOuterParentheses(value) {
		value = value[1 : len(value)-1]
	}
	return value
}

// MySQL 8.4 may expose simple character-set literals in CHECK_CLAUSE with the
// delimiter quotes backslash-escaped. Decode only the identifier-like literals
// used by this catalog; unfamiliar escapes remain unequal and fail closed.
func normalizeMySQLMetadataLiterals(value string) string {
	var normalized strings.Builder
	for index := 0; index < len(value); {
		matched := false
		lower := strings.ToLower(value[index:])
		for _, introducer := range []string{"_utf8mb4", "_utf8mb3", "_ascii"} {
			prefix := introducer + `\'`
			if !strings.HasPrefix(lower, prefix) {
				continue
			}
			start := index + len(prefix)
			endOffset := strings.Index(value[start:], `\'`)
			if endOffset < 1 {
				continue
			}
			end := start + endOffset
			if !simpleMySQLMetadataLiteral(value[start:end]) {
				continue
			}
			normalized.WriteString(value[index : index+len(introducer)])
			normalized.WriteByte('\'')
			normalized.WriteString(value[start:end])
			normalized.WriteByte('\'')
			index = end + 2
			matched = true
			break
		}
		if matched {
			continue
		}
		normalized.WriteByte(value[index])
		index++
	}
	return normalized.String()
}

func simpleMySQLMetadataLiteral(value string) bool {
	if value == "" {
		return false
	}
	for index := 0; index < len(value); index++ {
		character := value[index]
		if character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' ||
			character >= '0' && character <= '9' || character == '_' || character == '-' {
			continue
		}
		return false
	}
	return true
}

func balancedOuterParentheses(value string) bool {
	depth := 0
	for index := 0; index < len(value); index++ {
		switch value[index] {
		case '\'', '"', '`':
			index = quotedSQLEnd(value, index) - 1
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 && index != len(value)-1 {
				return false
			}
			if depth < 0 {
				return false
			}
		}
	}
	return depth == 0
}

func normalizeMySQLColumnType(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	open := strings.IndexByte(value, '(')
	if open < 0 {
		return value
	}
	base := strings.TrimSpace(value[:open])
	switch base {
	case "tinyint", "smallint", "mediumint", "int", "integer", "bigint":
	default:
		return value
	}
	close := strings.IndexByte(value[open+1:], ')')
	if close < 0 {
		return value
	}
	close += open + 1
	width := value[open+1 : close]
	if width == "" {
		return value
	}
	for index := range width {
		if width[index] < '0' || width[index] > '9' {
			return value
		}
	}
	suffix := strings.TrimSpace(value[close+1:])
	if suffix == "" {
		return base
	}
	return base + " " + suffix
}

func skipIfNotExists(value string, start int) (int, bool) {
	index := start
	for wordIndex, word := range []string{"if", "not", "exists"} {
		if wordIndex != 0 {
			spaceStart := index
			for index < len(value) && isSQLSpace(value[index]) {
				index++
			}
			if index == spaceStart {
				return start, false
			}
		}
		if index+len(word) > len(value) || !strings.EqualFold(value[index:index+len(word)], word) {
			return start, false
		}
		if (index > 0 && wordIndex == 0 && isSQLIdentifierByte(value[index-1])) || (index+len(word) < len(value) && isSQLIdentifierByte(value[index+len(word)])) {
			return start, false
		}
		index += len(word)
	}
	return index, true
}

func quotedSQLEnd(value string, start int) int {
	quote := value[start]
	for index := start + 1; index < len(value); index++ {
		if value[index] == '\\' && quote != '`' && index+1 < len(value) {
			index++
			continue
		}
		if value[index] != quote {
			continue
		}
		if index+1 < len(value) && value[index+1] == quote {
			index++
			continue
		}
		return index + 1
	}
	return len(value)
}

func simpleSQLIdentifier(value string) bool {
	if value == "" {
		return false
	}
	for index := range value {
		if !isSQLIdentifierByte(value[index]) {
			return false
		}
	}
	return true
}

func isSQLStringQuote(value byte) bool { return value == '\'' || value == '"' }

func isSQLSpace(value byte) bool {
	return value == ' ' || value == '\t' || value == '\r' || value == '\n'
}

func isSQLIdentifierByte(value byte) bool {
	return value >= 'a' && value <= 'z' || value >= 'A' && value <= 'Z' || value >= '0' && value <= '9' || value == '_' || value == '$'
}

func verifySQLiteIndexInventory(ctx context.Context, db *sql.DB) error {
	return verifySQLiteIndexSet(ctx, db, expectedSQLiteIndexes, catalogPrefixSQLiteIndexDefinitions(len(initialCatalog)))
}

func verifyMySQLIndexInventory(ctx context.Context, db *sql.DB, compatibility MySQLCompatibility) error {
	for table, expected := range expectedMySQLIndexes {
		if err := verifyMySQLTableIndexes(ctx, db, table, expected, compatibility); err != nil {
			return err
		}
	}
	return nil
}

func verifyMySQLTableIndexes(ctx context.Context, db schemaQueryer, table string, expected []indexSpec, compatibility MySQLCompatibility) error {
	query := `SELECT index_name, non_unique, column_name, sub_part, collation, index_type FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = ? ORDER BY index_name, seq_in_index`
	visible := compatibility.Major >= 8
	if visible {
		query = `SELECT index_name, non_unique, column_name, sub_part, collation, index_type, is_visible FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = ? ORDER BY index_name, seq_in_index`
	}
	rows, err := db.QueryContext(ctx, query, table)
	if err != nil {
		return schemaQueryError(table+" indexes", err)
	}
	grouped := make(map[string]indexSpec)
	for rows.Next() {
		var name, indexType string
		var column, collation sql.NullString
		var nonUnique int
		var prefix sql.NullInt64
		visibility := "YES"
		if visible {
			err = rows.Scan(&name, &nonUnique, &column, &prefix, &collation, &indexType, &visibility)
		} else {
			err = rows.Scan(&name, &nonUnique, &column, &prefix, &collation, &indexType)
		}
		if err != nil {
			rows.Close()
			return schemaQueryError(table+" indexes", err)
		}
		if !column.Valid || prefix.Valid || !collation.Valid || !strings.EqualFold(collation.String, "A") || !strings.EqualFold(indexType, "BTREE") || !strings.EqualFold(visibility, "YES") {
			rows.Close()
			return &SchemaDriftError{Object: table + " indexes", Detail: "index storage semantics differ from the catalog"}
		}
		spec := grouped[name]
		spec.name, spec.unique = name, nonUnique == 0
		spec.columns = append(spec.columns, column.String)
		grouped[name] = spec
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return schemaQueryError(table+" indexes", err)
	}
	if err := rows.Close(); err != nil {
		return schemaQueryError(table+" indexes", err)
	}
	actual := make([]indexSpec, 0, len(grouped))
	for _, spec := range grouped {
		actual = append(actual, spec)
	}
	if err := compareIndexSpecs(table+" indexes", actual, expected, true); err != nil {
		return err
	}
	return nil
}

func compareIndexSpecs(object string, actual, expected []indexSpec, includeName bool) error {
	canonical := func(spec indexSpec) string {
		name := ""
		if includeName {
			name = spec.name + ":"
		}
		return fmt.Sprintf("%s%t:%s", name, spec.unique, strings.Join(spec.columns, ","))
	}
	actualValues := make([]string, len(actual))
	expectedValues := make([]string, len(expected))
	for index := range actual {
		actualValues[index] = canonical(actual[index])
	}
	for index := range expected {
		expectedValues[index] = canonical(expected[index])
	}
	sort.Strings(actualValues)
	sort.Strings(expectedValues)
	if err := compareInventory(object, actualValues, expectedValues); err != nil {
		return &SchemaDriftError{Object: object, Detail: "index inventory differs"}
	}
	return nil
}

func verifySQLiteUniqueIndexes(ctx context.Context, db *sql.DB) error {
	for table, required := range requiredUniqueColumns {
		indexes, err := sqliteUniqueIndexes(ctx, db, table)
		if err != nil {
			return err
		}
		if err := requireColumnSets(table+" unique indexes", indexes, required); err != nil {
			return err
		}
	}
	return nil
}

func sqliteUniqueIndexes(ctx context.Context, db *sql.DB, table string) ([][]string, error) {
	rows, err := db.QueryContext(ctx, `PRAGMA index_list("`+table+`")`)
	if err != nil {
		return nil, schemaQueryError(table+" indexes", err)
	}
	type indexEntry struct {
		name   string
		unique int
	}
	var entries []indexEntry
	for rows.Next() {
		var sequence, unique, partial int
		var name, origin string
		if err := rows.Scan(&sequence, &name, &unique, &origin, &partial); err != nil {
			rows.Close()
			return nil, schemaQueryError(table+" indexes", err)
		}
		entries = append(entries, indexEntry{name: name, unique: unique})
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, schemaQueryError(table+" indexes", err)
	}
	if err := rows.Close(); err != nil {
		return nil, schemaQueryError(table+" indexes", err)
	}
	var result [][]string
	for _, entry := range entries {
		if entry.unique != 1 {
			continue
		}
		columns, err := queryStrings(ctx, db, `SELECT name FROM pragma_index_info(?) ORDER BY seqno`, entry.name)
		if err != nil {
			return nil, schemaQueryError(table+" indexes", err)
		}
		result = append(result, columns)
	}
	return result, nil
}

func verifyMySQLUniqueIndexes(ctx context.Context, db *sql.DB) error {
	for table, required := range requiredUniqueColumns {
		rows, err := db.QueryContext(ctx, `SELECT index_name, column_name FROM information_schema.statistics WHERE table_schema = DATABASE() AND table_name = ? AND non_unique = 0 ORDER BY index_name, seq_in_index`, table)
		if err != nil {
			return schemaQueryError(table+" indexes", err)
		}
		grouped := make(map[string][]string)
		for rows.Next() {
			var name, column string
			if err := rows.Scan(&name, &column); err != nil {
				rows.Close()
				return schemaQueryError(table+" indexes", err)
			}
			grouped[name] = append(grouped[name], column)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return schemaQueryError(table+" indexes", err)
		}
		if err := rows.Close(); err != nil {
			return schemaQueryError(table+" indexes", err)
		}
		actual := make([][]string, 0, len(grouped))
		for _, columns := range grouped {
			actual = append(actual, columns)
		}
		if err := requireColumnSets(table+" unique indexes", actual, required); err != nil {
			return err
		}
	}
	return nil
}

func verifySQLiteForeignKeys(ctx context.Context, db *sql.DB) error {
	var actual []foreignKeySpec
	for table := range schemaColumns {
		rows, err := db.QueryContext(ctx, `PRAGMA foreign_key_list("`+table+`")`)
		if err != nil {
			return schemaQueryError(table+" foreign keys", err)
		}
		for rows.Next() {
			var id, sequence int
			var referencedTable, column, referencedColumn, onUpdate, onDelete, match string
			if err := rows.Scan(&id, &sequence, &referencedTable, &column, &referencedColumn, &onUpdate, &onDelete, &match); err != nil {
				rows.Close()
				return schemaQueryError(table+" foreign keys", err)
			}
			actual = append(actual, foreignKeySpec{table: table, column: column, referencedTable: referencedTable, referencedColumn: referencedColumn, onUpdate: strings.ToUpper(onUpdate), onDelete: strings.ToUpper(onDelete)})
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return schemaQueryError(table+" foreign keys", err)
		}
		if err := rows.Close(); err != nil {
			return schemaQueryError(table+" foreign keys", err)
		}
	}
	return compareForeignKeys(actual)
}

func verifyMySQLForeignKeys(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, `SELECT k.constraint_name, k.table_name, k.column_name, k.referenced_table_schema, k.referenced_table_name, k.referenced_column_name, DATABASE(), r.update_rule, r.delete_rule FROM information_schema.key_column_usage k JOIN information_schema.referential_constraints r ON r.constraint_schema = k.constraint_schema AND r.constraint_name = k.constraint_name WHERE k.table_schema = DATABASE() AND k.referenced_table_name IS NOT NULL ORDER BY k.table_name, k.constraint_name, k.ordinal_position`)
	if err != nil {
		return schemaQueryError("foreign keys", err)
	}
	defer rows.Close()
	var actual []foreignKeySpec
	for rows.Next() {
		var spec foreignKeySpec
		var referencedSchema, currentSchema string
		if err := rows.Scan(&spec.name, &spec.table, &spec.column, &referencedSchema, &spec.referencedTable, &spec.referencedColumn, &currentSchema, &spec.onUpdate, &spec.onDelete); err != nil {
			return schemaQueryError("foreign keys", err)
		}
		if referencedSchema != currentSchema {
			return &SchemaDriftError{Object: "foreign keys", Detail: "cross-schema reference present"}
		}
		actual = append(actual, spec)
	}
	if err := rows.Err(); err != nil {
		return schemaQueryError("foreign keys", err)
	}
	return compareMySQLForeignKeySet(actual, catalogPrefixMySQLForeignKeys(len(initialCatalog)))
}

func verifyMySQLForeignKeyRows(ctx context.Context, db *sql.DB) error {
	return verifyMySQLForeignKeyPrefixRows(ctx, db, len(initialCatalog))
}

func verifyMySQLDataDomains(ctx context.Context, db *sql.DB) error {
	checks := []struct {
		object string
		query  string
	}{
		{object: "m1_install_state.id", query: `SELECT 1 FROM m1_install_state WHERE id <> '1' LIMIT 1`},
		{object: "m1_audit_head.id", query: `SELECT 1 FROM m1_audit_head WHERE id <> '1' LIMIT 1`},
		{object: "m1_users.reset_required", query: `SELECT 1 FROM m1_users WHERE reset_required NOT IN ('0', '1') LIMIT 1`},
		{object: "m1_users.role", query: `SELECT 1 FROM m1_users WHERE role NOT IN ('admin', 'user') LIMIT 1`},
		{object: "m1_users.status", query: `SELECT 1 FROM m1_users WHERE status NOT IN ('active', 'disabled') LIMIT 1`},
		{object: "m1_upload_intakes.status", query: `SELECT 1 FROM m1_upload_intakes WHERE status NOT IN ('reserved', 'staged', 'failed') LIMIT 1`},
		{object: "m1_upload_intakes.artifact_expected", query: `SELECT 1 FROM m1_upload_intakes WHERE artifact_expected NOT IN ('0', '1') OR status = 'staged' AND artifact_expected <> '1' LIMIT 1`},
		{object: "m1_upload_intakes.artifact_identity", query: `SELECT 1 FROM m1_upload_intakes WHERE artifact_identity IS NOT NULL AND (CHAR_LENGTH(artifact_identity) <> 48 OR artifact_identity <> LOWER(artifact_identity) OR artifact_identity REGEXP '[^0-9a-f]' OR status <> 'failed' AND artifact_expected <> '1') LIMIT 1`},
		{object: "m1_upload_intakes.expected_size", query: `SELECT 1 FROM m1_upload_intakes WHERE expected_size > 9223372036854775807 LIMIT 1`},
		{object: "m1_upload_intakes.received_size", query: `SELECT 1 FROM m1_upload_intakes WHERE received_size > 9223372036854775807 LIMIT 1`},
		{object: "m1_quota_reservations.reserved_bytes", query: `SELECT 1 FROM m1_quota_reservations WHERE reserved_bytes > 9223372036854775807 LIMIT 1`},
		{object: "m2_resources.state", query: `SELECT 1 FROM m2_resources WHERE status NOT IN ('active', 'deleted') OR status = 'active' AND deleted_at IS NOT NULL OR status = 'deleted' AND deleted_at IS NULL LIMIT 1`},
		{object: "m2_resource_projection_versions.binding_version", query: `SELECT 1 FROM m2_resource_projection_versions WHERE binding_version <> 1 LIMIT 1`},
		{object: "m2_resource_shares.token_hmac", query: `SELECT 1 FROM m2_resource_shares WHERE OCTET_LENGTH(token_hmac) <> 32 LIMIT 1`},
		{object: "m2_resource_shares.key_id", query: `SELECT 1 FROM m2_resource_shares WHERE CHAR_LENGTH(key_id) NOT BETWEEN 1 AND 64 LIMIT 1`},
	}
	for _, check := range checks {
		var present int
		err := db.QueryRowContext(ctx, check.query).Scan(&present)
		if err == nil {
			return &SchemaDriftError{Object: check.object, Detail: "existing row is outside the supported domain"}
		}
		if err != sql.ErrNoRows {
			return schemaQueryError(check.object+" domain", err)
		}
	}
	if err := verifyHTTPListenerControlDomain(ctx, db, MySQL); err != nil {
		return err
	}
	if err := verifyM3PolicyDomains(ctx, db, MySQL); err != nil {
		return err
	}
	if err := verifyM4ContentDomains(ctx, db, MySQL); err != nil {
		return err
	}
	if err := verifyM5PublicationDomains(ctx, db, MySQL); err != nil {
		return err
	}
	if err := verifyM6ShareTransferDomains(ctx, db, MySQL); err != nil {
		return err
	}
	if err := verifyTrafficDomains(ctx, db, MySQL); err != nil {
		return err
	}
	if err := verifyRecyclePurgeDomains(ctx, db, MySQL); err != nil {
		return err
	}
	if err := verifyResourceDerivativeDomains(ctx, db, MySQL); err != nil {
		return err
	}
	return verifySiteIndexingDomain(ctx, db)
}

func verifySiteIndexingDomain(ctx context.Context, db schemaQueryer) error {
	var id, enabled, version int64
	if err := db.QueryRowContext(ctx, `SELECT id, enabled, version FROM site_indexing_setting`).Scan(&id, &enabled, &version); err != nil || id != 1 || enabled < 0 || enabled > 1 || version <= 0 {
		return &SchemaDriftError{Object: "site_indexing_setting", Detail: "the singleton setting is missing or invalid"}
	}
	var count int64
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM site_indexing_setting`).Scan(&count); err != nil || count != 1 {
		return &SchemaDriftError{Object: "site_indexing_setting", Detail: "singleton row inventory differs"}
	}
	return nil
}

func compareForeignKeys(actual []foreignKeySpec) error {
	return compareForeignKeySet(actual, requiredForeignKeys)
}

func compareForeignKeySet(actual, expected []foreignKeySpec) error {
	return compareForeignKeySpecs(actual, expected, false)
}

func compareMySQLForeignKeySet(actual, expected []foreignKeySpec) error {
	return compareForeignKeySpecs(actual, expected, true)
}

func compareForeignKeySpecs(actual, expected []foreignKeySpec, includeName bool) error {
	key := func(spec foreignKeySpec) string {
		onUpdate := strings.ToUpper(spec.onUpdate)
		if onUpdate == "RESTRICT" {
			onUpdate = "NO ACTION"
		}
		name := ""
		if includeName {
			name = spec.name
		}
		return strings.Join([]string{name, spec.table, spec.column, spec.referencedTable, spec.referencedColumn, onUpdate, strings.ToUpper(spec.onDelete)}, ":")
	}
	want := make(map[string]int, len(expected))
	for _, spec := range expected {
		want[key(spec)]++
	}
	if len(actual) != len(expected) {
		return &SchemaDriftError{Object: "foreign keys", Detail: "foreign key inventory differs"}
	}
	for _, spec := range actual {
		canonical := key(spec)
		if want[canonical] == 0 {
			return &SchemaDriftError{Object: "foreign keys", Detail: "foreign key inventory differs"}
		}
		want[canonical]--
	}
	for _, count := range want {
		if count != 0 {
			return &SchemaDriftError{Object: "foreign keys", Detail: "foreign key inventory differs"}
		}
	}
	return nil
}

func requireColumnSets(object string, actual, required [][]string) error {
	present := make(map[string]bool, len(actual))
	for _, columns := range actual {
		present[strings.Join(columns, ",")] = true
	}
	for _, columns := range required {
		if !present[strings.Join(columns, ",")] {
			return &SchemaDriftError{Object: object, Detail: "required unique index is absent"}
		}
	}
	return nil
}

func compareInventory(object string, actual, expected []string) error {
	if len(actual) != len(expected) {
		return &SchemaDriftError{Object: object, Detail: "inventory differs"}
	}
	for index := range expected {
		if actual[index] != expected[index] {
			return &SchemaDriftError{Object: object, Detail: "inventory differs"}
		}
	}
	return nil
}

func schemaQueryError(object string, err error) error {
	return &SchemaDriftError{Object: object, Detail: fmt.Sprintf("could not verify structure: %v", err)}
}
