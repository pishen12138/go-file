package authn

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	p1AuthorityContractVersion = int64(1)
	p1AuthorityTarget          = "api_token_authority"
	p1AuthorityRequestID       = "legacy-token-authority-transition"
	p1FreshAuthorityRequestID  = "fresh-token-authority-transition"
)

type groupProjection struct {
	Group
	createdMicros int64
	updatedMicros int64
}

type membershipProjection struct {
	UserID    int64
	GroupID   int64
	CreatedAt int64
	UpdatedAt int64
}

type overrideProjection struct {
	UserPolicyOverride
	createdMicros int64
	updatedMicros int64
}

type tokenV2Projection struct {
	ID          int64
	Lookup      []byte
	SecretHMAC  []byte
	KeyID       string
	UserID      int64
	AuthVersion int64
	Name        string
	Scopes      string
	ExpiresAt   int64
	LastUsedAt  sql.NullInt64
	RevokedAt   sql.NullInt64
	CreatedAt   int64
}

type tokenAuthorityProjection struct {
	ContractVersion int64
	LegacyState     string
	V2State         string
	CutoverEventID  int64
	InventoryDigest string
	Binding         []byte
	UpdatedAt       int64
}

func allPolicyCapabilities() PolicyCapabilities {
	return PolicyCapabilities{
		CanLogin: true, CanUploadWeb: true, CanUploadAPI: true,
		CanPublishPublic: true, CanCreatePrivateShare: true,
		CanShareFolder: true, CanCreateAPIToken: true,
	}
}

func validGroupStatus(value string) bool {
	return value == GroupStatusActive || value == GroupStatusDisabled
}

func validPolicyLimits(value PolicyLimits) bool {
	return value.StorageQuotaBytes >= 0 && value.MaxFileSizeBytes >= 0 && value.MaxFileCount >= 0 &&
		value.MonthlyEgressBytes >= 0 && value.DownloadBandwidthBPS >= 0 &&
		value.MaxShareLifetimeSeconds >= 0 && value.MaxShareDownloads >= 0
}

func validNullablePolicyLimits(value NullablePolicyLimits) bool {
	for _, item := range []*int64{
		value.StorageQuotaBytes, value.MaxFileSizeBytes, value.MaxFileCount,
		value.MonthlyEgressBytes, value.DownloadBandwidthBPS,
		value.MaxShareLifetimeSeconds, value.MaxShareDownloads,
	} {
		if item != nil && *item < 0 {
			return false
		}
	}
	return true
}

func boolByte(value bool) []byte {
	if value {
		return []byte{1}
	}
	return []byte{0}
}

func nullableBoolBytes(value *bool) []byte {
	if value == nil {
		return []byte{0}
	}
	if *value {
		return []byte{2}
	}
	return []byte{1}
}

func nullableInt64Bytes(value *int64) []byte {
	if value == nil {
		return []byte{0}
	}
	return append([]byte{1}, encodeInt64(*value)...)
}

func nullableStringBytes(value *string) []byte {
	if value == nil {
		return []byte{0}
	}
	return append([]byte{1}, []byte(*value)...)
}

func (m *Manager) groupBinding(value groupProjection) string {
	c := value.Capabilities
	l := value.NumericLimits
	parts := [][]byte{
		encodeInt64(value.ID), []byte(value.Name), nullableStringBytes(value.SystemKey), []byte(value.Status), encodeInt64(value.PolicyVersion),
		boolByte(c.CanLogin), boolByte(c.CanUploadWeb), boolByte(c.CanUploadAPI), boolByte(c.CanPublishPublic),
		boolByte(c.CanCreatePrivateShare), boolByte(c.CanShareFolder), boolByte(c.CanCreateAPIToken),
		encodeInt64(l.StorageQuotaBytes), encodeInt64(l.MaxFileSizeBytes), encodeInt64(l.MaxFileCount),
		encodeInt64(l.MonthlyEgressBytes), encodeInt64(l.DownloadBandwidthBPS), encodeInt64(l.MaxShareLifetimeSeconds),
		encodeInt64(l.MaxShareDownloads), encodeInt64(value.createdMicros), encodeInt64(value.updatedMicros),
	}
	return hex.EncodeToString(keyedHMAC(m.keys.Audit, "p1-group-projection-v1", parts...))
}

func (m *Manager) groupAuditState(value groupProjection) map[string]interface{} {
	return map[string]interface{}{
		"binding": m.groupBinding(value), "created_at": value.createdMicros,
		"policy_version": value.PolicyVersion, "status": value.Status, "updated_at": value.updatedMicros,
	}
}

func (m *Manager) membershipBinding(value membershipProjection) string {
	return hex.EncodeToString(keyedHMAC(m.keys.Audit, "p1-membership-projection-v1",
		encodeInt64(value.UserID), encodeInt64(value.GroupID), encodeInt64(value.CreatedAt), encodeInt64(value.UpdatedAt)))
}

func (m *Manager) membershipAuditState(value membershipProjection) map[string]interface{} {
	return map[string]interface{}{
		"binding": m.membershipBinding(value), "created_at": value.CreatedAt, "group_id": value.GroupID,
		"updated_at": value.UpdatedAt, "user_id": value.UserID,
	}
}

func (m *Manager) overrideBinding(value overrideProjection) string {
	c := value.Capabilities
	l := value.NumericLimits
	parts := [][]byte{
		encodeInt64(value.UserID), encodeInt64(value.PolicyVersion),
		nullableBoolBytes(c.CanLogin), nullableBoolBytes(c.CanUploadWeb), nullableBoolBytes(c.CanUploadAPI), nullableBoolBytes(c.CanPublishPublic),
		nullableBoolBytes(c.CanCreatePrivateShare), nullableBoolBytes(c.CanShareFolder), nullableBoolBytes(c.CanCreateAPIToken),
		nullableInt64Bytes(l.StorageQuotaBytes), nullableInt64Bytes(l.MaxFileSizeBytes), nullableInt64Bytes(l.MaxFileCount),
		nullableInt64Bytes(l.MonthlyEgressBytes), nullableInt64Bytes(l.DownloadBandwidthBPS), nullableInt64Bytes(l.MaxShareLifetimeSeconds),
		nullableInt64Bytes(l.MaxShareDownloads), encodeInt64(value.createdMicros), encodeInt64(value.updatedMicros),
	}
	return hex.EncodeToString(keyedHMAC(m.keys.Audit, "p1-override-projection-v1", parts...))
}

func (m *Manager) overrideAuditState(value overrideProjection) map[string]interface{} {
	return map[string]interface{}{
		"binding": m.overrideBinding(value), "created_at": value.createdMicros,
		"policy_version": value.PolicyVersion, "updated_at": value.updatedMicros, "user_id": value.UserID,
	}
}

func (m *Manager) tokenV2Binding(value tokenV2Projection) string {
	return hex.EncodeToString(keyedHMAC(m.keys.Audit, "p1-api-credential-projection-v1",
		encodeInt64(value.ID), value.Lookup, value.SecretHMAC, []byte(value.KeyID), encodeInt64(value.UserID),
		encodeInt64(value.AuthVersion), []byte(value.Name), []byte(value.Scopes), encodeInt64(value.ExpiresAt),
		encodeNullableInt64(value.LastUsedAt), encodeNullableInt64(value.RevokedAt), encodeInt64(value.CreatedAt)))
}

func (m *Manager) tokenV2AuditState(value tokenV2Projection) map[string]interface{} {
	return map[string]interface{}{
		"auth_version": value.AuthVersion, "binding": m.tokenV2Binding(value), "created_at": value.CreatedAt,
		"expires_at": value.ExpiresAt, "last_used_at": nullableInt64Value(value.LastUsedAt),
		"revoked_at": nullableInt64Value(value.RevokedAt), "scopes": value.Scopes, "user_id": value.UserID,
	}
}

func (m *Manager) tokenAuthorityBinding(value tokenAuthorityProjection) []byte {
	return keyedHMAC(m.keys.Audit, "p1-api-authority-projection-v1", encodeInt64(value.ContractVersion),
		[]byte(value.LegacyState), []byte(value.V2State), encodeInt64(value.CutoverEventID),
		[]byte(value.InventoryDigest), encodeInt64(value.UpdatedAt))
}

func (m *Manager) tokenAuthorityAuditState(value tokenAuthorityProjection) map[string]interface{} {
	return map[string]interface{}{
		"binding": hex.EncodeToString(m.tokenAuthorityBinding(value)), "contract_version": value.ContractVersion,
		"inventory_digest": value.InventoryDigest, "legacy_state": value.LegacyState,
		"updated_at": value.UpdatedAt, "v2_state": value.V2State,
	}
}

func scanGroup(scanner interface{ Scan(...interface{}) error }) (groupProjection, error) {
	var value groupProjection
	var system sql.NullString
	var booleans [7]int64
	err := scanner.Scan(&value.ID, &system, &value.Name, &value.Status, &value.PolicyVersion,
		&booleans[0], &booleans[1], &booleans[2], &booleans[3], &booleans[4], &booleans[5], &booleans[6],
		&value.NumericLimits.StorageQuotaBytes, &value.NumericLimits.MaxFileSizeBytes, &value.NumericLimits.MaxFileCount,
		&value.NumericLimits.MonthlyEgressBytes, &value.NumericLimits.DownloadBandwidthBPS,
		&value.NumericLimits.MaxShareLifetimeSeconds, &value.NumericLimits.MaxShareDownloads,
		&value.createdMicros, &value.updatedMicros)
	if err != nil {
		return groupProjection{}, err
	}
	for _, item := range booleans {
		if item != 0 && item != 1 {
			return groupProjection{}, ErrAuditIntegrity
		}
	}
	value.SystemKey = nil
	if system.Valid {
		key := system.String
		value.SystemKey = &key
	}
	value.Capabilities = PolicyCapabilities{
		CanLogin: booleans[0] == 1, CanUploadWeb: booleans[1] == 1, CanUploadAPI: booleans[2] == 1,
		CanPublishPublic: booleans[3] == 1, CanCreatePrivateShare: booleans[4] == 1,
		CanShareFolder: booleans[5] == 1, CanCreateAPIToken: booleans[6] == 1,
	}
	value.CreatedAt, value.UpdatedAt = fromMicros(value.createdMicros), fromMicros(value.updatedMicros)
	if value.ID <= 0 || validateGroupName(value.Name) != nil || !validGroupStatus(value.Status) || value.PolicyVersion <= 0 ||
		!validPolicyLimits(value.NumericLimits) || value.createdMicros <= 0 || value.updatedMicros < value.createdMicros ||
		(value.SystemKey != nil && *value.SystemKey != SystemGroupDefaultAdmin && *value.SystemKey != SystemGroupDefaultUser) {
		return groupProjection{}, ErrAuditIntegrity
	}
	return value, nil
}

const groupColumns = `id, system_key, name, status, policy_version, can_login, can_upload_web, can_upload_api, can_publish_public, can_create_private_share, can_share_folder, can_create_api_token, storage_quota_bytes, max_file_size_bytes, max_file_count, monthly_egress_bytes, download_bandwidth_bps, max_share_lifetime_seconds, max_share_downloads, created_at, updated_at`

func readGroupProjection(ctx context.Context, query rowQueryer, groupID int64) (groupProjection, error) {
	value, err := scanGroup(query.QueryRowContext(ctx, `SELECT `+groupColumns+` FROM m3_groups WHERE id = ?`, groupID))
	if err == sql.ErrNoRows {
		return groupProjection{}, ErrNotFound
	}
	if err != nil {
		return groupProjection{}, ErrAuditIntegrity
	}
	return value, nil
}

func scanNullableBool(value sql.NullInt64) (*bool, error) {
	if !value.Valid {
		return nil, nil
	}
	if value.Int64 != 0 && value.Int64 != 1 {
		return nil, ErrAuditIntegrity
	}
	result := value.Int64 == 1
	return &result, nil
}

func scanNullableInt(value sql.NullInt64) (*int64, error) {
	if !value.Valid {
		return nil, nil
	}
	if value.Int64 < 0 {
		return nil, ErrAuditIntegrity
	}
	result := value.Int64
	return &result, nil
}

func scanOverride(scanner interface{ Scan(...interface{}) error }) (overrideProjection, error) {
	var value overrideProjection
	var booleans [7]sql.NullInt64
	var limits [7]sql.NullInt64
	if err := scanner.Scan(&value.UserID, &value.PolicyVersion,
		&booleans[0], &booleans[1], &booleans[2], &booleans[3], &booleans[4], &booleans[5], &booleans[6],
		&limits[0], &limits[1], &limits[2], &limits[3], &limits[4], &limits[5], &limits[6],
		&value.createdMicros, &value.updatedMicros); err != nil {
		return overrideProjection{}, err
	}
	boolDestinations := []**bool{
		&value.Capabilities.CanLogin, &value.Capabilities.CanUploadWeb, &value.Capabilities.CanUploadAPI,
		&value.Capabilities.CanPublishPublic, &value.Capabilities.CanCreatePrivateShare,
		&value.Capabilities.CanShareFolder, &value.Capabilities.CanCreateAPIToken,
	}
	for index := range booleans {
		parsed, err := scanNullableBool(booleans[index])
		if err != nil {
			return overrideProjection{}, err
		}
		*boolDestinations[index] = parsed
	}
	limitDestinations := []**int64{
		&value.NumericLimits.StorageQuotaBytes, &value.NumericLimits.MaxFileSizeBytes, &value.NumericLimits.MaxFileCount,
		&value.NumericLimits.MonthlyEgressBytes, &value.NumericLimits.DownloadBandwidthBPS,
		&value.NumericLimits.MaxShareLifetimeSeconds, &value.NumericLimits.MaxShareDownloads,
	}
	for index := range limits {
		parsed, err := scanNullableInt(limits[index])
		if err != nil {
			return overrideProjection{}, err
		}
		*limitDestinations[index] = parsed
	}
	value.CreatedAt, value.UpdatedAt = fromMicros(value.createdMicros), fromMicros(value.updatedMicros)
	if value.UserID <= 0 || value.PolicyVersion <= 0 || value.createdMicros <= 0 || value.updatedMicros < value.createdMicros {
		return overrideProjection{}, ErrAuditIntegrity
	}
	return value, nil
}

const overrideColumns = `user_id, policy_version, can_login, can_upload_web, can_upload_api, can_publish_public, can_create_private_share, can_share_folder, can_create_api_token, storage_quota_bytes, max_file_size_bytes, max_file_count, monthly_egress_bytes, download_bandwidth_bps, max_share_lifetime_seconds, max_share_downloads, created_at, updated_at`

func readOverrideProjection(ctx context.Context, query rowQueryer, userID int64) (overrideProjection, error) {
	value, err := scanOverride(query.QueryRowContext(ctx, `SELECT `+overrideColumns+` FROM m3_user_policy_overrides WHERE user_id = ?`, userID))
	if err == sql.ErrNoRows {
		return overrideProjection{}, ErrNotFound
	}
	if err != nil {
		return overrideProjection{}, ErrAuditIntegrity
	}
	return value, nil
}

func readMembershipProjection(ctx context.Context, query rowQueryer, userID int64) (membershipProjection, error) {
	var value membershipProjection
	if err := query.QueryRowContext(ctx, `SELECT user_id, group_id, created_at, updated_at FROM m3_user_group_memberships WHERE user_id = ?`, userID).
		Scan(&value.UserID, &value.GroupID, &value.CreatedAt, &value.UpdatedAt); err == sql.ErrNoRows {
		return membershipProjection{}, ErrNotFound
	} else if err != nil || value.UserID <= 0 || value.GroupID <= 0 || value.CreatedAt <= 0 || value.UpdatedAt < value.CreatedAt {
		return membershipProjection{}, ErrAuditIntegrity
	}
	return value, nil
}

func (m *Manager) readTokenV2Projection(ctx context.Context, query rowQueryer, tokenID int64) (tokenV2Projection, error) {
	var value tokenV2Projection
	if err := query.QueryRowContext(ctx, `SELECT id, lookup_id, secret_hmac, key_id, user_id, auth_version, name, expires_at, last_used_at, revoked_at, created_at FROM m3_api_tokens WHERE id = ?`, tokenID).
		Scan(&value.ID, &value.Lookup, &value.SecretHMAC, &value.KeyID, &value.UserID, &value.AuthVersion, &value.Name,
			&value.ExpiresAt, &value.LastUsedAt, &value.RevokedAt, &value.CreatedAt); err == sql.ErrNoRows {
		return tokenV2Projection{}, ErrNotFound
	} else if err != nil {
		return tokenV2Projection{}, ErrAuditIntegrity
	}
	rows, err := query.QueryContext(ctx, `SELECT scope FROM m3_api_token_scopes WHERE token_id = ? ORDER BY CASE scope WHEN 'publish:public' THEN 1 WHEN 'upload:file' THEN 2 WHEN 'upload:image' THEN 3 ELSE 4 END`, tokenID)
	if err != nil {
		return tokenV2Projection{}, ErrAuditIntegrity
	}
	scopes := make([]TokenScope, 0, 3)
	for rows.Next() {
		var scope string
		if err := rows.Scan(&scope); err != nil {
			_ = rows.Close()
			return tokenV2Projection{}, ErrAuditIntegrity
		}
		scopes = append(scopes, TokenScope(scope))
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return tokenV2Projection{}, ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil {
		return tokenV2Projection{}, ErrAuditIntegrity
	}
	_, value.Scopes, err = normalizeTokenV2Scopes(scopes, false)
	if err != nil ||
		value.ID <= 0 || len(value.Lookup) != lookupLength || len(value.SecretHMAC) != sha256.Size || value.KeyID != m.keys.Tokens.ID ||
		value.UserID <= 0 || value.AuthVersion <= 0 || validateName(value.Name) != nil || value.ExpiresAt <= value.CreatedAt ||
		value.ExpiresAt-value.CreatedAt > TokenMaxLifetime.Microseconds() ||
		(value.LastUsedAt.Valid && value.LastUsedAt.Int64 < value.CreatedAt) || (value.RevokedAt.Valid && value.RevokedAt.Int64 < value.CreatedAt) {
		return tokenV2Projection{}, ErrAuditIntegrity
	}
	return value, nil
}

func stringsToTokenScopes(value string) []TokenScope {
	if value == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	result := make([]TokenScope, len(parts))
	for index := range parts {
		result[index] = TokenScope(parts[index])
	}
	return result
}

func parseP1Binding(value map[string]interface{}, fields ...string) (string, bool) {
	if !auditExactFields(value, fields...) {
		return "", false
	}
	binding, ok := auditStringField(value, "binding")
	return binding, ok && validLowerHex(binding, sha256.Size*2)
}

type groupAuditState struct {
	binding                   string
	created, version, updated int64
	status                    string
}

func parseGroupAuditState(value map[string]interface{}) (groupAuditState, bool) {
	binding, bindingOK := parseP1Binding(value, "binding", "created_at", "policy_version", "status", "updated_at")
	created, createdOK := auditIntegerField(value, "created_at")
	version, versionOK := auditIntegerField(value, "policy_version")
	status, statusOK := auditStringField(value, "status")
	updated, updatedOK := auditIntegerField(value, "updated_at")
	state := groupAuditState{binding: binding, created: created, version: version, status: status, updated: updated}
	return state, bindingOK && createdOK && created > 0 && versionOK && version > 0 && statusOK && validGroupStatus(status) && updatedOK && updated >= created
}

type membershipAuditState struct {
	binding                           string
	created, groupID, updated, userID int64
}

func parseMembershipAuditState(value map[string]interface{}) (membershipAuditState, bool) {
	binding, bindingOK := parseP1Binding(value, "binding", "created_at", "group_id", "updated_at", "user_id")
	created, createdOK := auditIntegerField(value, "created_at")
	groupID, groupOK := auditIntegerField(value, "group_id")
	updated, updatedOK := auditIntegerField(value, "updated_at")
	userID, userOK := auditIntegerField(value, "user_id")
	state := membershipAuditState{binding: binding, created: created, groupID: groupID, updated: updated, userID: userID}
	return state, bindingOK && createdOK && created > 0 && groupOK && groupID > 0 && updatedOK && updated >= created && userOK && userID > 0
}

type overrideAuditState struct {
	binding                           string
	created, version, updated, userID int64
}

func parseOverrideAuditState(value map[string]interface{}) (overrideAuditState, bool) {
	binding, bindingOK := parseP1Binding(value, "binding", "created_at", "policy_version", "updated_at", "user_id")
	created, createdOK := auditIntegerField(value, "created_at")
	version, versionOK := auditIntegerField(value, "policy_version")
	updated, updatedOK := auditIntegerField(value, "updated_at")
	userID, userOK := auditIntegerField(value, "user_id")
	state := overrideAuditState{binding: binding, created: created, version: version, updated: updated, userID: userID}
	return state, bindingOK && createdOK && created > 0 && versionOK && version > 0 && updatedOK && updated >= created && userOK && userID > 0
}

type tokenV2AuditState struct {
	binding                       string
	authVersion, created, expires int64
	lastUsed, revoked             *int64
	scopes                        string
	userID                        int64
}

func parseTokenV2AuditState(value map[string]interface{}) (tokenV2AuditState, bool) {
	binding, bindingOK := parseP1Binding(value, "auth_version", "binding", "created_at", "expires_at", "last_used_at", "revoked_at", "scopes", "user_id")
	authVersion, authOK := auditIntegerField(value, "auth_version")
	created, createdOK := auditIntegerField(value, "created_at")
	expires, expiresOK := auditIntegerField(value, "expires_at")
	lastUsed, lastOK := auditNullableIntegerField(value, "last_used_at")
	revoked, revokedOK := auditNullableIntegerField(value, "revoked_at")
	scopes, scopesOK := auditStringField(value, "scopes")
	userID, userOK := auditIntegerField(value, "user_id")
	_, scopesErr := parseTokenV2Scopes(scopes)
	state := tokenV2AuditState{binding: binding, authVersion: authVersion, created: created, expires: expires, lastUsed: lastUsed, revoked: revoked, scopes: scopes, userID: userID}
	validTimes := createdOK && created > 0 && expiresOK && expires > created && expires-created <= TokenMaxLifetime.Microseconds() &&
		lastOK && (lastUsed == nil || *lastUsed >= created) && revokedOK && (revoked == nil || *revoked >= created)
	return state, bindingOK && authOK && authVersion > 0 && validTimes && scopesOK && scopesErr == nil && userOK && userID > 0
}

func sameTokenV2Immutable(left, right tokenV2AuditState) bool {
	return left.authVersion == right.authVersion && left.created == right.created && left.expires == right.expires &&
		left.scopes == right.scopes && left.userID == right.userID
}

func sameNullableAuditInt(left, right *int64) bool {
	return left == nil && right == nil || left != nil && right != nil && *left == *right
}

func incrementedVersion(before, after int64) bool {
	return before > 0 && before < int64(^uint64(0)>>1) && after == before+1
}

func validateP1AuditSchema(record auditRecord) bool {
	event := record.Event
	targetID, positiveTarget := auditPositiveDecimal(event.TargetID)
	actor := record.ActorUserID != nil && record.AuthMethod == AuthMethodSession
	transitionSystem := record.ActorUserID == nil && record.AuthMethod == AuthMethodSystem && record.Metadata.Source == SourceCLI && record.Metadata.RequestID == p1AuthorityRequestID
	restoreSystem := record.ActorUserID == nil && record.AuthMethod == AuthMethodSystem && record.Metadata.Source == SourceCLI && record.Metadata.RequestID == "operator-restore-rebind"
	bootstrap := record.ActorUserID != nil && record.AuthMethod == AuthMethodBootstrap
	allowedAuthorityActor := actor || transitionSystem || bootstrap
	switch event.Action {
	case "group.create":
		after, ok := parseGroupAuditState(event.After)
		return event.TargetType == "group" && positiveTarget && event.Result == "success" && event.Reason == "group_created" &&
			auditExactFields(event.Before) && ok && after.version == 1 && after.created == after.updated && allowedAuthorityActor
	case "group.update":
		before, beforeOK := parseGroupAuditState(event.Before)
		after, afterOK := parseGroupAuditState(event.After)
		transitionOK := beforeOK && afterOK && before.binding != after.binding && before.created == after.created &&
			incrementedVersion(before.version, after.version) && after.updated >= before.updated
		return event.TargetType == "group" && positiveTarget && event.Result == "success" && event.Reason == "group_replaced" && transitionOK && actor
	case "group.delete":
		_, beforeOK := parseGroupAuditState(event.Before)
		return event.TargetType == "group" && positiveTarget && event.Result == "success" && event.Reason == "group_deleted" && beforeOK && auditExactFields(event.After) && actor
	case "membership.assign":
		after, ok := parseMembershipAuditState(event.After)
		return event.TargetType == "membership" && positiveTarget && targetID == after.userID && event.Result == "success" && event.Reason == "membership_assigned" &&
			auditExactFields(event.Before) && ok && after.created == after.updated && allowedAuthorityActor
	case "membership.change":
		before, beforeOK := parseMembershipAuditState(event.Before)
		after, afterOK := parseMembershipAuditState(event.After)
		transitionOK := beforeOK && afterOK && targetID == before.userID && before.userID == after.userID && before.created == after.created &&
			before.groupID != after.groupID && before.binding != after.binding && after.updated >= before.updated
		return event.TargetType == "membership" && positiveTarget && event.Result == "success" && event.Reason == "membership_changed" && transitionOK && actor
	case "policy_override.initialize":
		after, ok := parseOverrideAuditState(event.After)
		return event.TargetType == "policy_override" && positiveTarget && targetID == after.userID && event.Result == "success" && event.Reason == "policy_override_initialized" &&
			auditExactFields(event.Before) && ok && after.version == 1 && after.created == after.updated && allowedAuthorityActor
	case "policy_override.replace", "policy_override.clear":
		before, beforeOK := parseOverrideAuditState(event.Before)
		after, afterOK := parseOverrideAuditState(event.After)
		reason := "policy_override_replaced"
		if event.Action == "policy_override.clear" {
			reason = "policy_override_cleared"
		}
		transitionOK := beforeOK && afterOK && targetID == before.userID && before.userID == after.userID && before.created == after.created &&
			incrementedVersion(before.version, after.version) && before.binding != after.binding && after.updated >= before.updated
		return event.TargetType == "policy_override" && positiveTarget && event.Result == "success" && event.Reason == reason && transitionOK && actor
	case "credential_v2.create":
		after, ok := parseTokenV2AuditState(event.After)
		return event.TargetType == "credential_v2" && positiveTarget && event.Result == "success" && event.Reason == "api_credential_v2_created" &&
			auditExactFields(event.Before) && ok && after.lastUsed == nil && after.revoked == nil && actor && *record.ActorUserID == after.userID
	case "credential_v2.use", "credential_v2.revoke", "credential_v2.expire", "credential_v2.restore_revoke":
		before, beforeOK := parseTokenV2AuditState(event.Before)
		after, afterOK := parseTokenV2AuditState(event.After)
		common := event.TargetType == "credential_v2" && positiveTarget && event.Result == "success" && beforeOK && afterOK &&
			sameTokenV2Immutable(before, after) && before.binding != after.binding
		if !common {
			return false
		}
		switch event.Action {
		case "credential_v2.use":
			advanced := after.lastUsed != nil && (before.lastUsed == nil || *after.lastUsed > *before.lastUsed)
			return event.Reason == "api_credential_v2_use_recorded" && record.ActorUserID != nil && *record.ActorUserID == after.userID &&
				record.AuthMethod == AuthMethodAPIToken && before.revoked == nil && after.revoked == nil && advanced
		case "credential_v2.revoke":
			selfRevoke := actor && *record.ActorUserID == after.userID
			reasonOK := event.Reason == "api_credential_v2_revoked" && selfRevoke || event.Reason == "user_credentials_revoked"
			return actor && reasonOK && before.revoked == nil && after.revoked != nil && sameNullableAuditInt(before.lastUsed, after.lastUsed)
		case "credential_v2.expire":
			return event.Reason == "api_credential_v2_expired" && record.ActorUserID != nil && *record.ActorUserID == after.userID &&
				record.AuthMethod == AuthMethodAPIToken && before.revoked == nil && after.revoked != nil && sameNullableAuditInt(before.lastUsed, after.lastUsed)
		case "credential_v2.restore_revoke":
			return event.Reason == "restored_v2_credentials_invalidated" && restoreSystem && before.revoked == nil && after.revoked != nil && sameNullableAuditInt(before.lastUsed, after.lastUsed)
		}
		return false
	case "api_token_authority.transition":
		binding, bindingOK := parseP1Binding(event.After, "binding", "contract_version", "inventory_digest", "legacy_state", "updated_at", "v2_state")
		contract, contractOK := auditIntegerField(event.After, "contract_version")
		inventory, inventoryOK := auditStringField(event.After, "inventory_digest")
		legacy, legacyOK := auditStringField(event.After, "legacy_state")
		updated, updatedOK := auditIntegerField(event.After, "updated_at")
		v2, v2OK := auditStringField(event.After, "v2_state")
		stateOK := bindingOK && binding != "" && contractOK && contract == p1AuthorityContractVersion && inventoryOK && validLowerHex(inventory, sha256.Size*2) &&
			legacyOK && legacy == "disabled" && updatedOK && updated > 0 && v2OK && v2 == "enabled"
		actorOK := event.Reason == "fresh_api_token_authority_enabled" && bootstrap || event.Reason == "legacy_api_token_authority_disabled" && transitionSystem
		return event.TargetType == p1AuthorityTarget && event.TargetID == "1" && event.Result == "success" &&
			auditReasonIn(event.Reason, "fresh_api_token_authority_enabled", "legacy_api_token_authority_disabled") &&
			auditExactFields(event.Before) && stateOK && actorOK
	default:
		return false
	}
}

func stateBinding(value map[string]interface{}) (string, bool) {
	binding, ok := auditStringField(value, "binding")
	return binding, ok && validLowerHex(binding, sha256.Size*2)
}

func (m *Manager) verifyP1AuthorityTx(ctx context.Context, tx *sql.Tx) error {
	active, err := p1SchemaActiveTx(ctx, tx)
	if err != nil {
		return err
	}
	if !active {
		return nil
	}
	var installed sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT installed_at FROM m1_install_state WHERE id = 1`).Scan(&installed); err == sql.ErrNoRows {
		installed = sql.NullInt64{}
	} else if err != nil {
		return ErrAuditIntegrity
	}
	if !installed.Valid {
		for _, table := range []string{"m3_groups", "m3_user_group_memberships", "m3_user_policy_overrides", "m3_api_tokens", "m3_api_token_scopes", "m3_api_token_authority"} {
			var count int64
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&count); err != nil || count != 0 {
				return ErrAuditIntegrity
			}
		}
		return nil
	}
	return m.verifyP1AuthorityRowsTx(ctx, tx)
}

func p1SchemaActiveTx(ctx context.Context, query rowQueryer) (bool, error) {
	var version sql.NullInt64
	if err := query.QueryRowContext(ctx, `SELECT MAX(version) FROM schema_migrations WHERE dirty = 0`).Scan(&version); err != nil {
		return false, ErrAuditIntegrity
	}
	return version.Valid && version.Int64 >= 7, nil
}

func (m *Manager) verifyP1AuthorityRowsTx(ctx context.Context, tx *sql.Tx) error {
	if err := m.verifyGroupEventsAndRowsTx(ctx, tx); err != nil {
		return err
	}
	if err := m.verifyMembershipEventsAndRowsTx(ctx, tx); err != nil {
		return err
	}
	if err := m.verifyOverrideEventsAndRowsTx(ctx, tx); err != nil {
		return err
	}
	if err := m.verifyTokenV2EventsAndRowsTx(ctx, tx); err != nil {
		return err
	}
	return m.verifyTokenAuthorityTx(ctx, tx)
}

func (m *Manager) verifyGroupEventsAndRowsTx(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT target_id, action, before_json, after_json FROM m1_audit_events WHERE target_type = 'group' AND action IN ('group.create', 'group.update', 'group.delete') ORDER BY event_id`)
	if err != nil {
		return ErrAuditIntegrity
	}
	states := make(map[int64]string)
	for rows.Next() {
		var target, action, beforeJSON, afterJSON string
		if err := rows.Scan(&target, &action, &beforeJSON, &afterJSON); err != nil {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		id, ok := auditPositiveDecimal(target)
		var before, after map[string]interface{}
		if !ok || decodeCanonicalObject(beforeJSON, &before) != nil || decodeCanonicalObject(afterJSON, &after) != nil {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		beforeBinding, beforeOK := stateBinding(before)
		afterBinding, afterOK := stateBinding(after)
		current, exists := states[id]
		switch action {
		case "group.create":
			if exists || !auditExactFields(before) || !afterOK {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
			states[id] = afterBinding
		case "group.update":
			if !exists || !beforeOK || beforeBinding != current || !afterOK || afterBinding == beforeBinding {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
			states[id] = afterBinding
		case "group.delete":
			if !exists || !beforeOK || beforeBinding != current || !auditExactFields(after) {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
			delete(states, id)
		}
	}
	if err := rows.Close(); err != nil {
		return ErrAuditIntegrity
	}
	rows, err = tx.QueryContext(ctx, `SELECT `+groupColumns+` FROM m3_groups ORDER BY id`)
	if err != nil {
		return ErrAuditIntegrity
	}
	count := 0
	defaultAdmin, defaultUser := 0, 0
	for rows.Next() {
		value, err := scanGroup(rows)
		if err != nil || states[value.ID] != m.groupBinding(value) {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		if value.SystemKey != nil && *value.SystemKey == SystemGroupDefaultAdmin {
			defaultAdmin++
		}
		if value.SystemKey != nil && *value.SystemKey == SystemGroupDefaultUser {
			defaultUser++
		}
		count++
	}
	if err := rows.Close(); err != nil || count != len(states) || defaultAdmin != 1 || defaultUser != 1 {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) verifyMembershipEventsAndRowsTx(ctx context.Context, tx *sql.Tx) error {
	states, err := replaySimpleBindings(ctx, tx, "membership", "'membership.assign', 'membership.change'", "membership.assign", false)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT user_id, group_id, created_at, updated_at FROM m3_user_group_memberships ORDER BY user_id`)
	if err != nil {
		return ErrAuditIntegrity
	}
	count := 0
	for rows.Next() {
		var value membershipProjection
		if err := rows.Scan(&value.UserID, &value.GroupID, &value.CreatedAt, &value.UpdatedAt); err != nil || value.UserID <= 0 ||
			states[value.UserID] != m.membershipBinding(value) {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		count++
	}
	if err := rows.Close(); err != nil || count != len(states) {
		return ErrAuditIntegrity
	}
	var missing int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_users u WHERE (SELECT COUNT(*) FROM m3_user_group_memberships m WHERE m.user_id = u.id) <> 1`).Scan(&missing); err != nil || missing != 0 {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) verifyOverrideEventsAndRowsTx(ctx context.Context, tx *sql.Tx) error {
	states, err := replaySimpleBindings(ctx, tx, "policy_override", "'policy_override.initialize', 'policy_override.replace', 'policy_override.clear'", "policy_override.initialize", false)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+overrideColumns+` FROM m3_user_policy_overrides ORDER BY user_id`)
	if err != nil {
		return ErrAuditIntegrity
	}
	count := 0
	for rows.Next() {
		value, err := scanOverride(rows)
		if err != nil || states[value.UserID] != m.overrideBinding(value) {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		count++
	}
	if err := rows.Close(); err != nil || count != len(states) {
		return ErrAuditIntegrity
	}
	var missing int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_users u WHERE (SELECT COUNT(*) FROM m3_user_policy_overrides p WHERE p.user_id = u.id) <> 1`).Scan(&missing); err != nil || missing != 0 {
		return ErrAuditIntegrity
	}
	return nil
}

func replaySimpleBindings(ctx context.Context, tx *sql.Tx, targetType, actions, creation string, allowDelete bool) (map[int64]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT target_id, action, before_json, after_json FROM m1_audit_events WHERE target_type = ? AND action IN (`+actions+`) ORDER BY event_id`, targetType)
	if err != nil {
		return nil, ErrAuditIntegrity
	}
	states := make(map[int64]string)
	for rows.Next() {
		var target, action, beforeJSON, afterJSON string
		if err := rows.Scan(&target, &action, &beforeJSON, &afterJSON); err != nil {
			_ = rows.Close()
			return nil, ErrAuditIntegrity
		}
		id, idOK := auditPositiveDecimal(target)
		var before, after map[string]interface{}
		if !idOK || decodeCanonicalObject(beforeJSON, &before) != nil || decodeCanonicalObject(afterJSON, &after) != nil {
			_ = rows.Close()
			return nil, ErrAuditIntegrity
		}
		beforeBinding, beforeOK := stateBinding(before)
		afterBinding, afterOK := stateBinding(after)
		current, exists := states[id]
		if action == creation {
			if exists || !auditExactFields(before) || !afterOK {
				_ = rows.Close()
				return nil, ErrAuditIntegrity
			}
			states[id] = afterBinding
			continue
		}
		if allowDelete && auditExactFields(after) {
			if !exists || !beforeOK || beforeBinding != current {
				_ = rows.Close()
				return nil, ErrAuditIntegrity
			}
			delete(states, id)
			continue
		}
		if !exists || !beforeOK || beforeBinding != current || !afterOK || afterBinding == beforeBinding {
			_ = rows.Close()
			return nil, ErrAuditIntegrity
		}
		states[id] = afterBinding
	}
	if err := rows.Close(); err != nil {
		return nil, ErrAuditIntegrity
	}
	return states, nil
}

func (m *Manager) verifyTokenV2EventsAndRowsTx(ctx context.Context, tx *sql.Tx) error {
	states, err := replaySimpleBindings(ctx, tx, "credential_v2", "'credential_v2.create', 'credential_v2.use', 'credential_v2.revoke', 'credential_v2.expire', 'credential_v2.restore_revoke'", "credential_v2.create", false)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id FROM m3_api_tokens ORDER BY id`)
	if err != nil {
		return ErrAuditIntegrity
	}
	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil || id <= 0 {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		ids = append(ids, id)
	}
	if err := rows.Close(); err != nil || len(ids) != len(states) {
		return ErrAuditIntegrity
	}
	expectedScopeRows := 0
	for _, id := range ids {
		value, err := m.readTokenV2Projection(ctx, tx, id)
		if err != nil || states[id] != m.tokenV2Binding(value) {
			return ErrAuditIntegrity
		}
		expectedScopeRows += len(stringsToTokenScopes(value.Scopes))
	}
	var scopeRows int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m3_api_token_scopes`).Scan(&scopeRows); err != nil || scopeRows != expectedScopeRows {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) verifyTokenAuthorityTx(ctx context.Context, tx *sql.Tx) error {
	var value tokenAuthorityProjection
	if err := tx.QueryRowContext(ctx, `SELECT contract_version, legacy_v1_state, v2_state, cutover_event_id, legacy_inventory_digest, projection_binding, updated_at FROM m3_api_token_authority WHERE id = 1`).
		Scan(&value.ContractVersion, &value.LegacyState, &value.V2State, &value.CutoverEventID, &value.InventoryDigest, &value.Binding, &value.UpdatedAt); err != nil {
		return ErrAuditIntegrity
	}
	var count int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m3_api_token_authority`).Scan(&count); err != nil || count != 1 ||
		value.ContractVersion != p1AuthorityContractVersion || value.LegacyState != "disabled" || value.V2State != "enabled" ||
		value.CutoverEventID <= 0 || !validLowerHex(value.InventoryDigest, 64) || value.UpdatedAt <= 0 ||
		subtle.ConstantTimeCompare(value.Binding, m.tokenAuthorityBinding(value)) != 1 {
		return ErrAuditIntegrity
	}
	row := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE event_id = ?`, value.CutoverEventID)
	eventID, occurred, _, _, record, err := m.verifyStoredAuditEventRowAt(row)
	if err != nil || eventID != value.CutoverEventID || occurred != value.UpdatedAt || record.Event.Action != "api_token_authority.transition" {
		return ErrAuditIntegrity
	}
	binding, ok := stateBinding(record.Event.After)
	if !ok || binding != hex.EncodeToString(value.Binding) {
		return ErrAuditIntegrity
	}
	var transitionCount int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE action = 'api_token_authority.transition'`).Scan(&transitionCount); err != nil || transitionCount != 1 {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) legacyTokenInventoryDigestTx(ctx context.Context, tx *sql.Tx) (string, error) {
	var headID int64
	var headHash, anchor []byte
	if err := tx.QueryRowContext(ctx, `SELECT last_event_id, last_event_hash, anchor_hmac FROM m1_audit_head WHERE id = 1`).Scan(&headID, &headHash, &anchor); err != nil ||
		headID <= 0 || len(headHash) != sha256.Size || len(anchor) != sha256.Size || subtle.ConstantTimeCompare(anchor, m.auditAnchor(headID, headHash)) != 1 {
		return "", ErrAuditIntegrity
	}
	hash := sha256.New()
	writeMACPart(hash, []byte("gfp-p1-legacy-token-inventory-v1"))
	writeMACPart(hash, encodeInt64(headID))
	writeMACPart(hash, headHash)
	rows, err := tx.QueryContext(ctx, `SELECT id, role FROM m1_users ORDER BY id`)
	if err != nil {
		return "", ErrAuditIntegrity
	}
	users := 0
	for rows.Next() {
		var id int64
		var role string
		if err := rows.Scan(&id, &role); err != nil || id <= 0 || !validRole(role) {
			_ = rows.Close()
			return "", ErrAuditIntegrity
		}
		writeMACPart(hash, encodeInt64(id))
		writeMACPart(hash, []byte(role))
		users++
	}
	if err := rows.Close(); err != nil || users == 0 {
		return "", ErrAuditIntegrity
	}
	rows, err = tx.QueryContext(ctx, `SELECT id, revoked_at FROM m1_api_tokens ORDER BY id`)
	if err != nil {
		return "", ErrAuditIntegrity
	}
	type oldToken struct {
		id      int64
		revoked sql.NullInt64
	}
	tokens := make([]oldToken, 0)
	for rows.Next() {
		var item oldToken
		if err := rows.Scan(&item.id, &item.revoked); err != nil || item.id <= 0 {
			_ = rows.Close()
			return "", ErrAuditIntegrity
		}
		tokens = append(tokens, item)
	}
	if err := rows.Close(); err != nil {
		return "", ErrAuditIntegrity
	}
	for _, item := range tokens {
		projection, _, err := readTokenCredentialProjection(ctx, tx, item.id)
		if err != nil {
			return "", err
		}
		writeMACPart(hash, encodeInt64(item.id))
		writeMACPart(hash, []byte(m.tokenCredentialBinding(projection)))
		writeMACPart(hash, encodeNullableInt64(item.revoked))
	}
	writeMACPart(hash, []byte("default_admin|Default administrators|active|1|1111111|0,0,0,0,0,0,0"))
	writeMACPart(hash, []byte("default_user|Default users|active|1|1111111|0,0,0,0,0,0,0"))
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func (m *Manager) appendDefaultP1AuthorityTx(ctx context.Context, tx *sql.Tx, now time.Time, digest string, recordBase auditRecord) error {
	if !validLowerHex(digest, 64) {
		return ErrAuditIntegrity
	}
	groups := []struct {
		key  string
		name string
	}{{SystemGroupDefaultAdmin, "Default administrators"}, {SystemGroupDefaultUser, "Default users"}}
	groupIDs := make(map[string]int64, 2)
	for _, item := range groups {
		result, err := tx.ExecContext(ctx, `INSERT INTO m3_groups (system_key, name, status, policy_version, can_login, can_upload_web, can_upload_api, can_publish_public, can_create_private_share, can_share_folder, can_create_api_token, storage_quota_bytes, max_file_size_bytes, max_file_count, monthly_egress_bytes, download_bandwidth_bps, max_share_lifetime_seconds, max_share_downloads, created_at, updated_at) VALUES (?, ?, 'active', 1, '1', '1', '1', '1', '1', '1', '1', 0, 0, 0, 0, 0, 0, 0, ?, ?)`, item.key, item.name, now.UnixMicro(), now.UnixMicro())
		if err != nil {
			return ErrInternal
		}
		id, err := result.LastInsertId()
		if err != nil || id <= 0 {
			return ErrInternal
		}
		groupIDs[item.key] = id
		projection, err := readGroupProjection(ctx, tx, id)
		if err != nil {
			return err
		}
		record := recordBase
		record.Event = auditEvent{TargetType: "group", TargetID: strconv.FormatInt(id, 10), Action: "group.create", Result: "success", Reason: "group_created", After: m.groupAuditState(projection)}
		if err := m.appendAuditTx(ctx, tx, now, record); err != nil {
			return err
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, role FROM m1_users ORDER BY id`)
	if err != nil {
		return ErrInternal
	}
	type userRole struct {
		id   int64
		role string
	}
	users := make([]userRole, 0)
	for rows.Next() {
		var value userRole
		if err := rows.Scan(&value.id, &value.role); err != nil || value.id <= 0 || !validRole(value.role) {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		users = append(users, value)
	}
	if err := rows.Close(); err != nil || len(users) == 0 {
		return ErrAuditIntegrity
	}
	for _, user := range users {
		groupKey := SystemGroupDefaultUser
		if user.role == RoleAdmin {
			groupKey = SystemGroupDefaultAdmin
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO m3_user_group_memberships (user_id, group_id, created_at, updated_at) VALUES (?, ?, ?, ?)`, user.id, groupIDs[groupKey], now.UnixMicro(), now.UnixMicro()); err != nil {
			return ErrInternal
		}
		membership, err := readMembershipProjection(ctx, tx, user.id)
		if err != nil {
			return err
		}
		record := recordBase
		record.Event = auditEvent{TargetType: "membership", TargetID: strconv.FormatInt(user.id, 10), Action: "membership.assign", Result: "success", Reason: "membership_assigned", After: m.membershipAuditState(membership)}
		if err := m.appendAuditTx(ctx, tx, now, record); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO m3_user_policy_overrides (user_id, policy_version, created_at, updated_at) VALUES (?, 1, ?, ?)`, user.id, now.UnixMicro(), now.UnixMicro()); err != nil {
			return ErrInternal
		}
		override, err := readOverrideProjection(ctx, tx, user.id)
		if err != nil {
			return err
		}
		record = recordBase
		record.Event = auditEvent{TargetType: "policy_override", TargetID: strconv.FormatInt(user.id, 10), Action: "policy_override.initialize", Result: "success", Reason: "policy_override_initialized", After: m.overrideAuditState(override)}
		if err := m.appendAuditTx(ctx, tx, now, record); err != nil {
			return err
		}
	}
	var currentHead int64
	if err := tx.QueryRowContext(ctx, `SELECT last_event_id FROM m1_audit_head WHERE id = 1`).Scan(&currentHead); err != nil || currentHead <= 0 || currentHead == int64(^uint64(0)>>1) {
		return ErrAuditIntegrity
	}
	authority := tokenAuthorityProjection{ContractVersion: 1, LegacyState: "disabled", V2State: "enabled", CutoverEventID: currentHead + 1, InventoryDigest: digest, UpdatedAt: now.UnixMicro()}
	authority.Binding = m.tokenAuthorityBinding(authority)
	record := recordBase
	reason := "legacy_api_token_authority_disabled"
	if record.AuthMethod == AuthMethodBootstrap {
		reason = "fresh_api_token_authority_enabled"
	}
	record.Event = auditEvent{TargetType: p1AuthorityTarget, TargetID: "1", Action: "api_token_authority.transition", Result: "success", Reason: reason, After: m.tokenAuthorityAuditState(authority)}
	if err := m.appendAuditTx(ctx, tx, now, record); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO m3_api_token_authority (id, contract_version, legacy_v1_state, v2_state, cutover_event_id, legacy_inventory_digest, projection_binding, updated_at) VALUES (1, 1, 'disabled', 'enabled', ?, ?, ?, ?)`, authority.CutoverEventID, authority.InventoryDigest, authority.Binding, authority.UpdatedAt); err != nil {
		return ErrInternal
	}
	return nil
}

func minNonzero(left, right int64) int64 {
	if left == 0 {
		return right
	}
	if right == 0 || left < right {
		return left
	}
	return right
}

func selectBool(override *bool, inherited bool) bool {
	if override == nil {
		return inherited
	}
	return *override
}

func selectInt(override *int64, inherited int64) int64 {
	if override == nil {
		return inherited
	}
	return *override
}

func (m *Manager) effectivePolicyTx(ctx context.Context, query rowQueryer, userID int64) (EffectivePolicy, error) {
	var status string
	var reset int64
	if err := query.QueryRowContext(ctx, `SELECT status, reset_required FROM m1_users WHERE id = ?`, userID).Scan(&status, &reset); err == sql.ErrNoRows {
		return EffectivePolicy{}, ErrNotFound
	} else if err != nil {
		return EffectivePolicy{}, ErrInternal
	}
	membership, err := readMembershipProjection(ctx, query, userID)
	if err != nil {
		return EffectivePolicy{}, err
	}
	group, err := readGroupProjection(ctx, query, membership.GroupID)
	if err != nil {
		return EffectivePolicy{}, err
	}
	override, err := readOverrideProjection(ctx, query, userID)
	if err != nil {
		return EffectivePolicy{}, err
	}
	gc, oc := group.Capabilities, override.Capabilities
	gl, ol := group.NumericLimits, override.NumericLimits
	capabilities := PolicyCapabilities{
		CanLogin: selectBool(oc.CanLogin, gc.CanLogin), CanUploadWeb: selectBool(oc.CanUploadWeb, gc.CanUploadWeb),
		CanUploadAPI: selectBool(oc.CanUploadAPI, gc.CanUploadAPI), CanPublishPublic: selectBool(oc.CanPublishPublic, gc.CanPublishPublic),
		CanCreatePrivateShare: selectBool(oc.CanCreatePrivateShare, gc.CanCreatePrivateShare),
		CanShareFolder:        selectBool(oc.CanShareFolder, gc.CanShareFolder), CanCreateAPIToken: selectBool(oc.CanCreateAPIToken, gc.CanCreateAPIToken),
	}
	userBandwidth := int64(0)
	if ol.DownloadBandwidthBPS != nil {
		userBandwidth = *ol.DownloadBandwidthBPS
	}
	selected := PolicyLimits{
		StorageQuotaBytes: selectInt(ol.StorageQuotaBytes, gl.StorageQuotaBytes), MaxFileSizeBytes: selectInt(ol.MaxFileSizeBytes, gl.MaxFileSizeBytes),
		MaxFileCount: selectInt(ol.MaxFileCount, gl.MaxFileCount), MonthlyEgressBytes: selectInt(ol.MonthlyEgressBytes, gl.MonthlyEgressBytes),
		DownloadBandwidthBPS:    minNonzero(gl.DownloadBandwidthBPS, userBandwidth),
		MaxShareLifetimeSeconds: selectInt(ol.MaxShareLifetimeSeconds, gl.MaxShareLifetimeSeconds), MaxShareDownloads: selectInt(ol.MaxShareDownloads, gl.MaxShareDownloads),
	}
	system := m.systemPolicyLimits
	effective := PolicyLimits{
		StorageQuotaBytes: minNonzero(selected.StorageQuotaBytes, system.StorageQuotaBytes), MaxFileSizeBytes: minNonzero(selected.MaxFileSizeBytes, system.MaxFileSizeBytes),
		MaxFileCount: minNonzero(selected.MaxFileCount, system.MaxFileCount), MonthlyEgressBytes: minNonzero(selected.MonthlyEgressBytes, system.MonthlyEgressBytes),
		DownloadBandwidthBPS:    minNonzero(selected.DownloadBandwidthBPS, system.DownloadBandwidthBPS),
		MaxShareLifetimeSeconds: minNonzero(selected.MaxShareLifetimeSeconds, system.MaxShareLifetimeSeconds), MaxShareDownloads: minNonzero(selected.MaxShareDownloads, system.MaxShareDownloads),
	}
	if status != UserStatusActive || reset != 0 || group.Status != GroupStatusActive {
		capabilities.CanLogin = false
	}
	return EffectivePolicy{UserID: userID, Group: groupReference(group.Group), OverridePolicyVersion: override.PolicyVersion, Capabilities: capabilities, NumericLimits: effective, SystemHardLimits: system}, nil
}

func (m *Manager) downloadBandwidthPolicyTx(ctx context.Context, query rowQueryer, userID int64) (DownloadBandwidthPolicy, error) {
	var policy DownloadBandwidthPolicy
	var userBPS sql.NullInt64
	err := query.QueryRowContext(ctx, `SELECT g.id, g.download_bandwidth_bps, o.download_bandwidth_bps FROM m3_user_group_memberships m JOIN m3_groups g ON g.id = m.group_id JOIN m3_user_policy_overrides o ON o.user_id = m.user_id WHERE m.user_id = ?`, userID).
		Scan(&policy.GroupID, &policy.GroupBPS, &userBPS)
	if err != nil {
		return DownloadBandwidthPolicy{}, ErrAuditIntegrity
	}
	policy.GlobalBPS = m.systemPolicyLimits.DownloadBandwidthBPS
	policy.UserID = userID
	if userBPS.Valid {
		policy.UserBPS = userBPS.Int64
	}
	if policy.GroupID <= 0 || policy.UserID <= 0 || policy.GlobalBPS < 0 || policy.GroupBPS < 0 || policy.UserBPS < 0 {
		return DownloadBandwidthPolicy{}, ErrAuditIntegrity
	}
	return policy, nil
}

func groupReference(group Group) GroupReference {
	return GroupReference{ID: group.ID, Name: group.Name, SystemKey: group.SystemKey, Status: group.Status, PolicyVersion: group.PolicyVersion}
}

func capabilityAllowed(value PolicyCapabilities, capability Capability) (bool, bool) {
	switch capability {
	case CapabilityLogin:
		return value.CanLogin, true
	case CapabilityUploadWeb:
		return value.CanUploadWeb, true
	case CapabilityUploadAPI:
		return value.CanUploadAPI, true
	case CapabilityPublishPublic:
		return value.CanPublishPublic, true
	case CapabilityCreatePrivateShare:
		return value.CanCreatePrivateShare, true
	case CapabilityShareFolder:
		return value.CanShareFolder, true
	case CapabilityCreateAPIToken:
		return value.CanCreateAPIToken, true
	default:
		return false, false
	}
}

func (m *Manager) countP1LoginAdministratorsTx(ctx context.Context, tx *sql.Tx) (int64, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM m1_users WHERE role = 'admin' AND status = 'active' AND reset_required = '0' ORDER BY id`)
	if err != nil {
		return 0, ErrInternal
	}
	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil || id <= 0 {
			_ = rows.Close()
			return 0, ErrInternal
		}
		ids = append(ids, id)
	}
	if err := rows.Close(); err != nil {
		return 0, ErrInternal
	}
	var count int64
	for _, id := range ids {
		policy, err := m.effectivePolicyTx(ctx, tx, id)
		if err != nil {
			return 0, err
		}
		if policy.Capabilities.CanLogin && policy.Group.Status == GroupStatusActive {
			count++
		}
	}
	return count, nil
}

func sortedTokenScopes(scopes []TokenScope) []TokenScope {
	result := append([]TokenScope(nil), scopes...)
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

func pageValues(page PageRequest) (int64, int, error) {
	if page.BeforeID < 0 || page.Limit < 0 || page.Limit > 100 {
		return 0, 0, ErrInvalidInput
	}
	limit := page.Limit
	if limit == 0 {
		limit = 20
	}
	before := page.BeforeID
	if before == 0 {
		before = int64(^uint64(0) >> 1)
	}
	return before, limit, nil
}

func nextPageID(ids []int64, hasMore bool) *int64 {
	if !hasMore || len(ids) == 0 {
		return nil
	}
	value := ids[len(ids)-1]
	return &value
}

func canonicalID(value int64) string { return strconv.FormatInt(value, 10) }

func policyStateEqual(left, right string) bool {
	return subtle.ConstantTimeCompare([]byte(left), []byte(right)) == 1
}

func ensureNoP1RowsTx(ctx context.Context, tx *sql.Tx) error {
	for _, table := range []string{"m3_groups", "m3_user_group_memberships", "m3_user_policy_overrides", "m3_api_tokens", "m3_api_token_scopes", "m3_api_token_authority"} {
		var count int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&count); err != nil || count != 0 {
			return fmt.Errorf("%w: preexisting P1 authority", ErrAuditIntegrity)
		}
	}
	return nil
}

func (m *Manager) legacySealNeedsP1InitializationTx(ctx context.Context, tx *sql.Tx) (bool, error) {
	active, err := p1SchemaActiveTx(ctx, tx)
	if err != nil || !active {
		return false, err
	}
	rowsPresent := false
	for _, table := range []string{"m3_groups", "m3_user_group_memberships", "m3_user_policy_overrides", "m3_api_tokens", "m3_api_token_scopes", "m3_api_token_authority"} {
		var count int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&count); err != nil || count < 0 {
			return false, ErrAuditIntegrity
		}
		rowsPresent = rowsPresent || count != 0
	}
	if rowsPresent {
		if err := m.verifyP1AuthorityRowsTx(ctx, tx); err != nil {
			return false, err
		}
		return false, nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT action FROM m1_audit_events ORDER BY event_id`)
	if err != nil {
		return false, ErrAuditIntegrity
	}
	defer rows.Close()
	for rows.Next() {
		var action string
		if err := rows.Scan(&action); err != nil {
			return false, ErrAuditIntegrity
		}
		if isP1AuditAction(action) {
			return false, ErrAuditIntegrity
		}
	}
	if err := rows.Err(); err != nil {
		return false, ErrAuditIntegrity
	}
	return true, nil
}
