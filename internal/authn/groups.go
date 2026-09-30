package authn

import (
	"context"
	"database/sql"
	"strconv"
)

func (m *Manager) ListGroups(ctx context.Context, actor Actor, page PageRequest) (GroupPage, error) {
	if err := validateContext(ctx); err != nil {
		return GroupPage{}, err
	}
	before, limit, err := pageValues(page)
	if err != nil {
		return GroupPage{}, err
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return GroupPage{}, ErrInternal
	}
	defer rollback(tx)
	if _, err := m.validateActorTx(ctx, tx, actor, actorRequirements{admin: true, sessionOnly: true}); err != nil {
		return GroupPage{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+groupColumns+` FROM m3_groups WHERE id < ? ORDER BY id DESC LIMIT ?`, before, limit+1)
	if err != nil {
		return GroupPage{}, ErrInternal
	}
	groups := make([]Group, 0, limit+1)
	ids := make([]int64, 0, limit+1)
	for rows.Next() {
		projection, err := scanGroup(rows)
		if err != nil {
			_ = rows.Close()
			return GroupPage{}, ErrAuditIntegrity
		}
		groups = append(groups, projection.Group)
		ids = append(ids, projection.ID)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return GroupPage{}, ErrInternal
	}
	if err := rows.Close(); err != nil {
		return GroupPage{}, ErrInternal
	}
	hasMore := len(groups) > limit
	if hasMore {
		groups, ids = groups[:limit], ids[:limit]
	}
	return GroupPage{Groups: groups, HasMore: hasMore, NextBeforeID: nextPageID(ids, hasMore)}, nil
}

func (m *Manager) GetGroup(ctx context.Context, actor Actor, groupID int64) (Group, error) {
	if err := validateContext(ctx); err != nil {
		return Group{}, err
	}
	if groupID <= 0 {
		return Group{}, ErrInvalidInput
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return Group{}, ErrInternal
	}
	defer rollback(tx)
	if _, err := m.validateActorTx(ctx, tx, actor, actorRequirements{admin: true, sessionOnly: true}); err != nil {
		return Group{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	value, err := readGroupProjection(ctx, tx, groupID)
	return value.Group, err
}

func (m *Manager) CreateGroup(ctx context.Context, actor Actor, request CreateGroupRequest) (Group, error) {
	if err := validateContext(ctx); err != nil {
		return Group{}, err
	}
	if validateGroupName(request.Name) != nil || !validGroupStatus(request.Status) || !validPolicyLimits(request.NumericLimits) {
		return Group{}, ErrInvalidInput
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return Group{}, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return Group{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{admin: true, sessionOnly: true})
	if err != nil {
		return Group{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	now := m.now()
	c := request.Capabilities
	l := request.NumericLimits
	result, err := tx.ExecContext(ctx, `INSERT INTO m3_groups (system_key, name, status, policy_version, can_login, can_upload_web, can_upload_api, can_publish_public, can_create_private_share, can_share_folder, can_create_api_token, storage_quota_bytes, max_file_size_bytes, max_file_count, monthly_egress_bytes, download_bandwidth_bps, max_share_lifetime_seconds, max_share_downloads, created_at, updated_at) VALUES (NULL, ?, ?, 1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		request.Name, request.Status, policyBool(c.CanLogin), policyBool(c.CanUploadWeb), policyBool(c.CanUploadAPI), policyBool(c.CanPublishPublic), policyBool(c.CanCreatePrivateShare),
		policyBool(c.CanShareFolder), policyBool(c.CanCreateAPIToken), l.StorageQuotaBytes, l.MaxFileSizeBytes, l.MaxFileCount,
		l.MonthlyEgressBytes, l.DownloadBandwidthBPS, l.MaxShareLifetimeSeconds, l.MaxShareDownloads, now.UnixMicro(), now.UnixMicro())
	if err != nil {
		if mysqlDuplicateKeyError(err, "m3_groups_name_uq") || m.dialect != "mysql" && groupNameExists(ctx, tx, request.Name) {
			return Group{}, ErrConflict
		}
		return Group{}, ErrInternal
	}
	id, err := result.LastInsertId()
	if err != nil || id <= 0 {
		return Group{}, ErrInternal
	}
	projection, err := readGroupProjection(ctx, tx, id)
	if err != nil {
		return Group{}, err
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{
		TargetType: "group", TargetID: strconv.FormatInt(id, 10), Action: "group.create", Result: "success", Reason: "group_created", After: m.groupAuditState(projection),
	}}); err != nil {
		return Group{}, err
	}
	if err := commit(tx); err != nil {
		return Group{}, err
	}
	return projection.Group, nil
}

func groupNameExists(ctx context.Context, tx *sql.Tx, name string) bool {
	var count int64
	return tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m3_groups WHERE name = ?`, name).Scan(&count) == nil && count == 1
}

func (m *Manager) ReplaceGroup(ctx context.Context, actor Actor, request ReplaceGroupRequest) (Group, error) {
	if err := validateContext(ctx); err != nil {
		return Group{}, err
	}
	if request.GroupID <= 0 || request.ExpectedPolicyVersion <= 0 || validateGroupName(request.Name) != nil ||
		!validGroupStatus(request.Status) || !validPolicyLimits(request.NumericLimits) {
		return Group{}, ErrInvalidInput
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return Group{}, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return Group{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{admin: true, sessionOnly: true})
	if err != nil {
		return Group{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	before, err := readGroupProjection(ctx, tx, request.GroupID)
	if err != nil {
		return Group{}, err
	}
	if before.PolicyVersion != request.ExpectedPolicyVersion {
		return Group{}, ErrConflict
	}
	if before.PolicyVersion == int64(^uint64(0)>>1) {
		return Group{}, ErrInternal
	}
	now := m.now()
	c, l := request.Capabilities, request.NumericLimits
	result, err := tx.ExecContext(ctx, `UPDATE m3_groups SET name = ?, status = ?, policy_version = policy_version + 1, can_login = ?, can_upload_web = ?, can_upload_api = ?, can_publish_public = ?, can_create_private_share = ?, can_share_folder = ?, can_create_api_token = ?, storage_quota_bytes = ?, max_file_size_bytes = ?, max_file_count = ?, monthly_egress_bytes = ?, download_bandwidth_bps = ?, max_share_lifetime_seconds = ?, max_share_downloads = ?, updated_at = ? WHERE id = ? AND policy_version = ?`,
		request.Name, request.Status, policyBool(c.CanLogin), policyBool(c.CanUploadWeb), policyBool(c.CanUploadAPI), policyBool(c.CanPublishPublic), policyBool(c.CanCreatePrivateShare),
		policyBool(c.CanShareFolder), policyBool(c.CanCreateAPIToken), l.StorageQuotaBytes, l.MaxFileSizeBytes, l.MaxFileCount,
		l.MonthlyEgressBytes, l.DownloadBandwidthBPS, l.MaxShareLifetimeSeconds, l.MaxShareDownloads,
		now.UnixMicro(), request.GroupID, request.ExpectedPolicyVersion)
	if err != nil {
		if mysqlDuplicateKeyError(err, "m3_groups_name_uq") || m.dialect != "mysql" && groupNameExists(ctx, tx, request.Name) {
			return Group{}, ErrConflict
		}
		return Group{}, ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return Group{}, ErrConflict
	}
	if err := m.refreshStorageQuotaGroupTx(ctx, tx, request.GroupID, now.UnixMicro()); err != nil {
		return Group{}, err
	}
	if administrators, err := m.countP1LoginAdministratorsTx(ctx, tx); err != nil {
		return Group{}, err
	} else if administrators < 1 {
		return Group{}, ErrConflict
	}
	after, err := readGroupProjection(ctx, tx, request.GroupID)
	if err != nil {
		return Group{}, err
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{
		TargetType: "group", TargetID: canonicalID(request.GroupID), Action: "group.update", Result: "success", Reason: "group_replaced",
		Before: m.groupAuditState(before), After: m.groupAuditState(after),
	}}); err != nil {
		return Group{}, err
	}
	if err := commit(tx); err != nil {
		return Group{}, err
	}
	return after.Group, nil
}

func (m *Manager) DeleteGroup(ctx context.Context, actor Actor, request GroupMutationRequest) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	if request.GroupID <= 0 {
		return ErrInvalidInput
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{admin: true, sessionOnly: true})
	if err != nil {
		return finishActorValidation(tx, err, ErrUnauthenticated)
	}
	before, err := readGroupProjection(ctx, tx, request.GroupID)
	if err != nil {
		return err
	}
	if before.SystemKey != nil {
		return ErrConflict
	}
	var members int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m3_user_group_memberships WHERE group_id = ?`, request.GroupID).Scan(&members); err != nil {
		return ErrInternal
	}
	if members != 0 {
		return ErrConflict
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM m3_groups WHERE id = ?`, request.GroupID); err != nil {
		return ErrInternal
	}
	if err := m.appendAuditTx(ctx, tx, m.now(), auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{
		TargetType: "group", TargetID: canonicalID(request.GroupID), Action: "group.delete", Result: "success", Reason: "group_deleted", Before: m.groupAuditState(before),
	}}); err != nil {
		return err
	}
	return commit(tx)
}

func (m *Manager) ListUsers(ctx context.Context, actor Actor, page PageRequest) (UserPage, error) {
	if err := validateContext(ctx); err != nil {
		return UserPage{}, err
	}
	before, limit, err := pageValues(page)
	if err != nil {
		return UserPage{}, err
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return UserPage{}, ErrInternal
	}
	defer rollback(tx)
	if _, err := m.validateActorTx(ctx, tx, actor, actorRequirements{admin: true, sessionOnly: true}); err != nil {
		return UserPage{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	rows, err := tx.QueryContext(ctx, `SELECT u.id, u.username, u.role, u.status, u.created_at, u.updated_at, m.group_id FROM m1_users u JOIN m3_user_group_memberships m ON m.user_id = u.id WHERE u.id < ? ORDER BY u.id DESC LIMIT ?`, before, limit+1)
	if err != nil {
		return UserPage{}, ErrInternal
	}
	type row struct {
		id, created, updated, groupID int64
		username, role, status        string
	}
	values := make([]row, 0, limit+1)
	for rows.Next() {
		var value row
		if err := rows.Scan(&value.id, &value.username, &value.role, &value.status, &value.created, &value.updated, &value.groupID); err != nil {
			_ = rows.Close()
			return UserPage{}, ErrInternal
		}
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return UserPage{}, ErrInternal
	}
	if err := rows.Close(); err != nil {
		return UserPage{}, ErrInternal
	}
	hasMore := len(values) > limit
	if hasMore {
		values = values[:limit]
	}
	users := make([]UserSummary, 0, len(values))
	ids := make([]int64, 0, len(values))
	for _, value := range values {
		group, err := readGroupProjection(ctx, tx, value.groupID)
		if err != nil {
			return UserPage{}, err
		}
		users = append(users, UserSummary{ID: value.id, Username: value.username, Role: value.role, Status: value.status,
			Group: groupReference(group.Group), CreatedAt: fromMicros(value.created), UpdatedAt: fromMicros(value.updated)})
		ids = append(ids, value.id)
	}
	return UserPage{Users: users, HasMore: hasMore, NextBeforeID: nextPageID(ids, hasMore)}, nil
}

func (m *Manager) GetUser(ctx context.Context, actor Actor, userID int64) (UserSummary, error) {
	if err := validateContext(ctx); err != nil {
		return UserSummary{}, err
	}
	if userID <= 0 {
		return UserSummary{}, ErrInvalidInput
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return UserSummary{}, ErrInternal
	}
	defer rollback(tx)
	if _, err := m.validateActorTx(ctx, tx, actor, actorRequirements{admin: true, sessionOnly: true}); err != nil {
		return UserSummary{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	return readUserSummary(ctx, tx, userID)
}

func readUserSummary(ctx context.Context, query rowQueryer, userID int64) (UserSummary, error) {
	var summary UserSummary
	var created, updated, groupID int64
	err := query.QueryRowContext(ctx, `SELECT u.id, u.username, u.role, u.status, u.created_at, u.updated_at, m.group_id FROM m1_users u JOIN m3_user_group_memberships m ON m.user_id = u.id WHERE u.id = ?`, userID).
		Scan(&summary.ID, &summary.Username, &summary.Role, &summary.Status, &created, &updated, &groupID)
	if err == sql.ErrNoRows {
		return UserSummary{}, ErrNotFound
	}
	if err != nil {
		return UserSummary{}, ErrInternal
	}
	group, err := readGroupProjection(ctx, query, groupID)
	if err != nil {
		return UserSummary{}, err
	}
	summary.Group = groupReference(group.Group)
	summary.CreatedAt, summary.UpdatedAt = fromMicros(created), fromMicros(updated)
	return summary, nil
}

// SetUserStatusP1 returns the authoritative post-mutation projection from the
// mutation transaction, including when the target is the current actor.
func (m *Manager) SetUserStatusP1(ctx context.Context, actor Actor, request SetUserStatusRequest) (UserSummary, error) {
	if err := validateContext(ctx); err != nil {
		return UserSummary{}, err
	}
	if request.UserID <= 0 || request.Status != UserStatusActive && request.Status != UserStatusDisabled {
		return UserSummary{}, ErrInvalidInput
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return UserSummary{}, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	now := m.now()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return UserSummary{}, ErrInternal
	}
	defer rollback(tx)
	if m.dialect != "mysql" {
		if err := m.lockLoginAdministratorInvariantTx(ctx, tx); err != nil {
			return UserSummary{}, err
		}
	}
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{admin: true, sessionOnly: true})
	if err != nil {
		return UserSummary{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	if m.dialect == "mysql" {
		if err := m.lockLoginAdministratorInvariantTx(ctx, tx); err != nil {
			return UserSummary{}, err
		}
	}
	before, projectionErr := readUserAuthorityProjection(ctx, tx, request.UserID)
	if projectionErr != nil {
		var exists int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_users WHERE id = ?`, request.UserID).Scan(&exists); err == nil && exists == 0 {
			return UserSummary{}, ErrNotFound
		}
		return UserSummary{}, projectionErr
	}
	if before.AuthVersion == int64(^uint64(0)>>1) {
		return UserSummary{}, ErrInternal
	}
	if before.Status == request.Status {
		return UserSummary{}, ErrNoChange
	}
	result, err := tx.ExecContext(ctx, `UPDATE m1_users SET status = ?, auth_version = auth_version + 1, updated_at = ? WHERE id = ? AND auth_version = ?`, request.Status, now.UnixMicro(), request.UserID, before.AuthVersion)
	if err != nil {
		return UserSummary{}, ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return UserSummary{}, ErrInternal
	}
	p1Active, err := p1SchemaActiveTx(ctx, tx)
	if err != nil {
		return UserSummary{}, err
	}
	administrators, err := m.countLoginAdministratorsTx(ctx, tx)
	if p1Active {
		administrators, err = m.countP1LoginAdministratorsTx(ctx, tx)
	}
	if err != nil {
		return UserSummary{}, err
	}
	if administrators < 1 {
		return UserSummary{}, ErrConflict
	}
	if err := m.revokeCredentialsTx(ctx, tx, now.UnixMicro(), request.UserID, validated, metadata); err != nil {
		return UserSummary{}, err
	}
	if request.Status == UserStatusDisabled {
		if err := m.revokeUserSharesTx(ctx, tx, now, request.UserID, validated, metadata); err != nil {
			return UserSummary{}, err
		}
		if err := m.revokeUserPublicationsTx(ctx, tx, now, request.UserID, validated, metadata); err != nil {
			return UserSummary{}, err
		}
		if err := m.revokeUserSharesV2Tx(ctx, tx, now, request.UserID, validated, metadata); err != nil {
			return UserSummary{}, err
		}
	}
	after, err := readUserAuthorityProjection(ctx, tx, request.UserID)
	if err != nil {
		return UserSummary{}, err
	}
	action, reason := "user.enable", "user_enabled"
	if request.Status == UserStatusDisabled {
		action, reason = "user.disable", "user_disabled"
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{
		TargetType: "user", TargetID: canonicalID(request.UserID), Action: action, Result: "success", Reason: reason,
		Before: m.userAuthorityAuditState(before), After: m.userAuthorityAuditState(after),
	}}); err != nil {
		return UserSummary{}, err
	}
	if err := m.verifyPublicationAuthorityTx(ctx, tx); err != nil {
		return UserSummary{}, err
	}
	if err := m.verifyShareV2AuthorityOptionalTx(ctx, tx); err != nil {
		return UserSummary{}, err
	}
	summary, err := readUserSummary(ctx, tx, request.UserID)
	if err != nil {
		return UserSummary{}, err
	}
	if err := commit(tx); err != nil {
		return UserSummary{}, err
	}
	return summary, nil
}

func (m *Manager) SetUserGroup(ctx context.Context, actor Actor, request SetUserGroupRequest) (UserSummary, error) {
	if err := validateContext(ctx); err != nil {
		return UserSummary{}, err
	}
	if request.UserID <= 0 || request.GroupID <= 0 {
		return UserSummary{}, ErrInvalidInput
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return UserSummary{}, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return UserSummary{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{admin: true, sessionOnly: true})
	if err != nil {
		return UserSummary{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	if _, err := readGroupProjection(ctx, tx, request.GroupID); err != nil {
		return UserSummary{}, err
	}
	before, err := readMembershipProjection(ctx, tx, request.UserID)
	if err != nil {
		return UserSummary{}, err
	}
	if before.GroupID == request.GroupID {
		return UserSummary{}, ErrNoChange
	}
	now := m.now()
	result, err := tx.ExecContext(ctx, `UPDATE m3_user_group_memberships SET group_id = ?, updated_at = ? WHERE user_id = ? AND group_id = ?`, request.GroupID, now.UnixMicro(), request.UserID, before.GroupID)
	if err != nil {
		return UserSummary{}, ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return UserSummary{}, ErrConflict
	}
	if err := m.refreshStorageQuotaAccountTx(ctx, tx, request.UserID, now.UnixMicro()); err != nil {
		return UserSummary{}, err
	}
	if administrators, err := m.countP1LoginAdministratorsTx(ctx, tx); err != nil {
		return UserSummary{}, err
	} else if administrators < 1 {
		return UserSummary{}, ErrConflict
	}
	after, err := readMembershipProjection(ctx, tx, request.UserID)
	if err != nil {
		return UserSummary{}, err
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{
		TargetType: "membership", TargetID: canonicalID(request.UserID), Action: "membership.change", Result: "success", Reason: "membership_changed",
		Before: m.membershipAuditState(before), After: m.membershipAuditState(after),
	}}); err != nil {
		return UserSummary{}, err
	}
	var summary UserSummary
	var created, updated int64
	if err := tx.QueryRowContext(ctx, `SELECT id, username, role, status, created_at, updated_at FROM m1_users WHERE id = ?`, request.UserID).
		Scan(&summary.ID, &summary.Username, &summary.Role, &summary.Status, &created, &updated); err == sql.ErrNoRows {
		return UserSummary{}, ErrNotFound
	} else if err != nil {
		return UserSummary{}, ErrInternal
	}
	group, err := readGroupProjection(ctx, tx, request.GroupID)
	if err != nil {
		return UserSummary{}, err
	}
	summary.Group, summary.CreatedAt, summary.UpdatedAt = groupReference(group.Group), fromMicros(created), fromMicros(updated)
	if err := commit(tx); err != nil {
		return UserSummary{}, err
	}
	return summary, nil
}

func (m *Manager) GetUserPolicyOverride(ctx context.Context, actor Actor, userID int64) (UserPolicyOverride, error) {
	if err := validateContext(ctx); err != nil {
		return UserPolicyOverride{}, err
	}
	if userID <= 0 {
		return UserPolicyOverride{}, ErrInvalidInput
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return UserPolicyOverride{}, ErrInternal
	}
	defer rollback(tx)
	if _, err := m.validateActorTx(ctx, tx, actor, actorRequirements{admin: true, sessionOnly: true}); err != nil {
		return UserPolicyOverride{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	value, err := readOverrideProjection(ctx, tx, userID)
	return value.UserPolicyOverride, err
}

func (m *Manager) ReplaceUserPolicyOverride(ctx context.Context, actor Actor, request ReplaceUserPolicyOverrideRequest) (UserPolicyOverride, error) {
	if request.UserID <= 0 || request.ExpectedPolicyVersion <= 0 || !validNullablePolicyLimits(request.NumericLimits) {
		return UserPolicyOverride{}, ErrInvalidInput
	}
	return m.mutateUserPolicyOverride(ctx, actor, request.UserID, request.ExpectedPolicyVersion, request.Capabilities, request.NumericLimits, request.Audit, false)
}

func (m *Manager) ClearUserPolicyOverride(ctx context.Context, actor Actor, request ClearUserPolicyOverrideRequest) (UserPolicyOverride, error) {
	if request.UserID <= 0 {
		return UserPolicyOverride{}, ErrInvalidInput
	}
	return m.mutateUserPolicyOverride(ctx, actor, request.UserID, 0, NullablePolicyCapabilities{}, NullablePolicyLimits{}, request.Audit, true)
}

func (m *Manager) mutateUserPolicyOverride(ctx context.Context, actor Actor, userID, expected int64, capabilities NullablePolicyCapabilities, limits NullablePolicyLimits, metadataInput AuditMetadata, clear bool) (UserPolicyOverride, error) {
	if err := validateContext(ctx); err != nil {
		return UserPolicyOverride{}, err
	}
	metadata, err := m.normalizeAuditMetadata(ctx, metadataInput)
	if err != nil {
		return UserPolicyOverride{}, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return UserPolicyOverride{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{admin: true, sessionOnly: true})
	if err != nil {
		return UserPolicyOverride{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	before, err := readOverrideProjection(ctx, tx, userID)
	if err != nil {
		return UserPolicyOverride{}, err
	}
	if !clear && before.PolicyVersion != expected {
		return UserPolicyOverride{}, ErrConflict
	}
	if before.PolicyVersion == int64(^uint64(0)>>1) {
		return UserPolicyOverride{}, ErrInternal
	}
	now := m.now()
	args := []interface{}{
		nullableBool(capabilities.CanLogin), nullableBool(capabilities.CanUploadWeb), nullableBool(capabilities.CanUploadAPI), nullableBool(capabilities.CanPublishPublic),
		nullableBool(capabilities.CanCreatePrivateShare), nullableBool(capabilities.CanShareFolder), nullableBool(capabilities.CanCreateAPIToken),
		nullablePolicyInt(limits.StorageQuotaBytes), nullablePolicyInt(limits.MaxFileSizeBytes), nullablePolicyInt(limits.MaxFileCount),
		nullablePolicyInt(limits.MonthlyEgressBytes), nullablePolicyInt(limits.DownloadBandwidthBPS), nullablePolicyInt(limits.MaxShareLifetimeSeconds), nullablePolicyInt(limits.MaxShareDownloads),
		now.UnixMicro(), userID, before.PolicyVersion,
	}
	result, err := tx.ExecContext(ctx, `UPDATE m3_user_policy_overrides SET can_login = ?, can_upload_web = ?, can_upload_api = ?, can_publish_public = ?, can_create_private_share = ?, can_share_folder = ?, can_create_api_token = ?, storage_quota_bytes = ?, max_file_size_bytes = ?, max_file_count = ?, monthly_egress_bytes = ?, download_bandwidth_bps = ?, max_share_lifetime_seconds = ?, max_share_downloads = ?, policy_version = policy_version + 1, updated_at = ? WHERE user_id = ? AND policy_version = ?`, args...)
	if err != nil {
		return UserPolicyOverride{}, ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return UserPolicyOverride{}, ErrConflict
	}
	if err := m.refreshStorageQuotaAccountTx(ctx, tx, userID, now.UnixMicro()); err != nil {
		return UserPolicyOverride{}, err
	}
	if administrators, err := m.countP1LoginAdministratorsTx(ctx, tx); err != nil {
		return UserPolicyOverride{}, err
	} else if administrators < 1 {
		return UserPolicyOverride{}, ErrConflict
	}
	after, err := readOverrideProjection(ctx, tx, userID)
	if err != nil {
		return UserPolicyOverride{}, err
	}
	action, reason := "policy_override.replace", "policy_override_replaced"
	if clear {
		action, reason = "policy_override.clear", "policy_override_cleared"
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{
		TargetType: "policy_override", TargetID: canonicalID(userID), Action: action, Result: "success", Reason: reason,
		Before: m.overrideAuditState(before), After: m.overrideAuditState(after),
	}}); err != nil {
		return UserPolicyOverride{}, err
	}
	if err := commit(tx); err != nil {
		return UserPolicyOverride{}, err
	}
	return after.UserPolicyOverride, nil
}

func nullableBool(value *bool) interface{} {
	if value == nil {
		return nil
	}
	return policyBool(*value)
}

func policyBool(value bool) string {
	if value {
		return "1"
	}
	return "0"
}

func nullablePolicyInt(value *int64) interface{} {
	if value == nil {
		return nil
	}
	return *value
}
