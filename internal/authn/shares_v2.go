package authn

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"go-file/internal/migrate"
)

const shareV2TokenAttempts = 8

func (m *Manager) CreateShareV2(ctx context.Context, actor Actor, request CreateShareV2Request) (ShareV2Credentials, error) {
	if err := validateContext(ctx); err != nil {
		return ShareV2Credentials{}, err
	}
	if request.TargetID <= 0 || request.TargetType != ShareV2TargetResource && request.TargetType != ShareV2TargetFolder ||
		request.MaxDownloads != nil && *request.MaxDownloads <= 0 {
		return ShareV2Credentials{}, ErrInvalidInput
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return ShareV2Credentials{}, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ShareV2Credentials{}, ErrInternal
	}
	defer rollback(tx)
	if err := m.requireShareV2SchemaTx(ctx, tx); err != nil {
		return ShareV2Credentials{}, err
	}
	validated, err := m.validateShareV2ActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true, capability: CapabilityCreatePrivateShare})
	if err != nil {
		return ShareV2Credentials{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	policy, err := m.effectivePolicyTx(ctx, tx, validated.UserID)
	if err != nil {
		return ShareV2Credentials{}, err
	}
	if request.TargetType == ShareV2TargetFolder && !policy.Capabilities.CanShareFolder {
		return ShareV2Credentials{}, ErrPermissionDenied
	}
	if err := m.validateShareV2TargetTx(ctx, tx, request.TargetType, request.TargetID, validated.UserID, true); err != nil {
		return ShareV2Credentials{}, err
	}
	now := fromMicros(m.now().UnixMicro())
	expires, err := canonicalShareV2Expiry(now, request.ExpiresAt, policy.NumericLimits.MaxShareLifetimeSeconds)
	if err != nil {
		return ShareV2Credentials{}, err
	}
	if err := validateShareV2DownloadLimit(request.MaxDownloads, policy.NumericLimits.MaxShareDownloads); err != nil {
		return ShareV2Credentials{}, err
	}
	if !validShareDisplayName(validated.Username) {
		return ShareV2Credentials{}, ErrAuditIntegrity
	}
	token, tokenHMAC, err := m.unusedShareV2TokenTx(ctx, tx)
	if err != nil {
		return ShareV2Credentials{}, err
	}
	var resourceID, folderID interface{}
	if request.TargetType == ShareV2TargetResource {
		resourceID = request.TargetID
	} else {
		folderID = request.TargetID
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO m6_shares (owner_user_id, creator_user_id, target_type, resource_id, folder_id, token_hmac, key_id, sharer_display_name_snapshot, expires_at, revoked_at, revocation_cause, version, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, NULL, NULL, 1, ?, ?)`,
		validated.UserID, validated.UserID, request.TargetType, resourceID, folderID, tokenHMAC, shareV2KeyID, validated.Username, expires.UnixMicro(), now.UnixMicro(), now.UnixMicro())
	if err != nil {
		return ShareV2Credentials{}, ErrInternal
	}
	shareID, err := result.LastInsertId()
	if err != nil || shareID <= 0 {
		return ShareV2Credentials{}, ErrInternal
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO m6_share_download_policies (share_id, max_downloads, consumed_downloads, reserved_downloads, version, updated_at) VALUES (?, ?, 0, 0, 1, ?)`, shareID, request.MaxDownloads, now.UnixMicro()); err != nil {
		return ShareV2Credentials{}, ErrInternal
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO m6_share_counters (share_id, page_view_count, download_count, updated_at) VALUES (?, 0, 0, ?)`, shareID, now.UnixMicro()); err != nil {
		return ShareV2Credentials{}, ErrInternal
	}
	share, downloadPolicy, counter, err := m.readShareV2StateTx(ctx, tx, shareID, false)
	if err != nil {
		return ShareV2Credentials{}, err
	}
	if err := m.appendShareV2AuditTx(ctx, tx, now, &validated, metadata, "share_v2.create", "share_created", shareV2Projection{}, share, downloadPolicy.MaxDownloads); err != nil {
		return ShareV2Credentials{}, err
	}
	if err := m.verifyShareV2AuthorityTx(ctx, tx); err != nil {
		return ShareV2Credentials{}, err
	}
	management := shareV2Management(share, downloadPolicy, counter, now)
	if err := commit(tx); err != nil {
		return ShareV2Credentials{}, err
	}
	return ShareV2Credentials{Token: token, Metadata: management}, nil
}

func (m *Manager) ListSharesV2(ctx context.Context, actor Actor, page PageRequest) (ShareV2Page, error) {
	if err := validateContext(ctx); err != nil {
		return ShareV2Page{}, err
	}
	before, limit, err := pageValues(page)
	if err != nil {
		return ShareV2Page{}, err
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ShareV2Page{}, ErrInternal
	}
	defer rollback(tx)
	if err := m.requireShareV2SchemaTx(ctx, tx); err != nil {
		return ShareV2Page{}, err
	}
	validated, err := m.validateShareV2ActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return ShareV2Page{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	rows, err := tx.QueryContext(ctx, `SELECT id FROM m6_shares WHERE owner_user_id = ? AND id < ? ORDER BY id DESC LIMIT ?`, validated.UserID, before, limit+1)
	if err != nil {
		return ShareV2Page{}, ErrInternal
	}
	ids := make([]int64, 0, limit+1)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil || id <= 0 {
			_ = rows.Close()
			return ShareV2Page{}, ErrAuditIntegrity
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ShareV2Page{}, ErrInternal
	}
	if err := rows.Close(); err != nil {
		return ShareV2Page{}, ErrInternal
	}
	hasMore := len(ids) > limit
	if hasMore {
		ids = ids[:limit]
	}
	now := fromMicros(m.now().UnixMicro())
	shares := make([]ShareV2Management, 0, len(ids))
	for _, id := range ids {
		share, policy, counter, err := m.readShareV2StateTx(ctx, tx, id, false)
		if err != nil || share.OwnerUserID != validated.UserID {
			return ShareV2Page{}, ErrAuditIntegrity
		}
		shares = append(shares, shareV2Management(share, policy, counter, now))
	}
	return ShareV2Page{Shares: shares, HasMore: hasMore, NextBeforeID: nextPageID(ids, hasMore)}, nil
}

func (m *Manager) RevokeShareV2(ctx context.Context, actor Actor, request RevokeShareV2Request) (int64, error) {
	if err := validateContext(ctx); err != nil {
		return 0, err
	}
	if request.ShareID <= 0 {
		return 0, ErrInvalidInput
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return 0, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, ErrInternal
	}
	defer rollback(tx)
	if err := m.requireShareV2SchemaTx(ctx, tx); err != nil {
		return 0, err
	}
	validated, err := m.validateShareV2ActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return 0, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	before, policy, _, err := m.readShareV2StateTx(ctx, tx, request.ShareID, true)
	if errors.Is(err, ErrNotFound) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if before.OwnerUserID != validated.UserID || before.RevokedAt.Valid {
		return 0, ErrNotFound
	}
	now := fromMicros(m.now().UnixMicro())
	if err := m.revokeShareV2ProjectionTx(ctx, tx, now, before, policy, &validated, metadata, "owner", "share_revoked"); err != nil {
		return 0, err
	}
	if err := m.verifyShareV2AuthorityTx(ctx, tx); err != nil {
		return 0, err
	}
	if err := commit(tx); err != nil {
		return 0, err
	}
	return request.ShareID, nil
}

func (m *Manager) revokeUserSharesV2Tx(ctx context.Context, tx *sql.Tx, now time.Time, userID int64, actor validatedActor, metadata AuditMetadata) error {
	_, err := m.revokeSharesV2Tx(ctx, tx, now, &actor, metadata,
		`SELECT id FROM m6_shares WHERE owner_user_id = ? AND revoked_at IS NULL ORDER BY id`, []interface{}{userID},
		"account_disable", "share_revoked_account_disabled", func(share shareV2Projection) bool { return share.OwnerUserID == userID })
	return err
}

func (m *Manager) revokeResourceSharesV2Tx(ctx context.Context, tx *sql.Tx, now time.Time, resourceID int64, actor validatedActor, metadata AuditMetadata) error {
	_, err := m.revokeSharesV2Tx(ctx, tx, now, &actor, metadata,
		`SELECT id FROM m6_shares WHERE resource_id = ? AND revoked_at IS NULL ORDER BY id`, []interface{}{resourceID},
		"resource_recycle", "share_revoked_resource_recycled", func(share shareV2Projection) bool {
			return share.TargetType == ShareV2TargetResource && share.ResourceID.Valid && share.ResourceID.Int64 == resourceID
		})
	return err
}

func (m *Manager) revokeRestoredSharesV2Tx(ctx context.Context, tx *sql.Tx, now time.Time) (int64, error) {
	return m.revokeSharesV2Tx(ctx, tx, now, nil, AuditMetadata{RequestID: "operator-restore-rebind", Source: SourceCLI},
		`SELECT id FROM m6_shares WHERE revoked_at IS NULL ORDER BY id`, nil, "restore", "share_revoked_restore", func(shareV2Projection) bool { return true })
}

func (m *Manager) revokeSharesV2Tx(ctx context.Context, tx *sql.Tx, now time.Time, actor *validatedActor, metadata AuditMetadata, query string, arguments []interface{}, cause, reason string, applies func(shareV2Projection) bool) (int64, error) {
	state, err := shareSchemaStateTx(ctx, tx)
	if err != nil {
		return 0, err
	}
	if state == shareAuthoritySchemaAbsent {
		return 0, nil
	}
	if state != shareAuthoritySchemaClean {
		return 0, ErrAuditIntegrity
	}
	rows, err := tx.QueryContext(ctx, query, arguments...)
	if err != nil {
		return 0, ErrInternal
	}
	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil || id <= 0 {
			_ = rows.Close()
			return 0, ErrAuditIntegrity
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, ErrInternal
	}
	if err := rows.Close(); err != nil {
		return 0, ErrInternal
	}
	for _, id := range ids {
		before, policy, _, err := m.readShareV2StateTx(ctx, tx, id, true)
		if err != nil || before.RevokedAt.Valid || !applies(before) {
			return 0, ErrAuditIntegrity
		}
		if err := m.revokeShareV2ProjectionTx(ctx, tx, now, before, policy, actor, metadata, cause, reason); err != nil {
			return 0, err
		}
	}
	return int64(len(ids)), nil
}

func (m *Manager) revokeShareV2ProjectionTx(ctx context.Context, tx *sql.Tx, now time.Time, before shareV2Projection, policy shareDownloadPolicyProjection, actor *validatedActor, metadata AuditMetadata, cause, reason string) error {
	if before.ID <= 0 || before.RevokedAt.Valid || before.Version != 1 || now.UnixMicro() < before.UpdatedAt ||
		cause != "owner" && cause != "account_disable" && cause != "resource_recycle" && cause != "restore" {
		return ErrAuditIntegrity
	}
	result, err := tx.ExecContext(ctx, `UPDATE m6_shares SET revoked_at = ?, revocation_cause = ?, version = 2, updated_at = ? WHERE id = ? AND revoked_at IS NULL AND version = 1`, now.UnixMicro(), cause, now.UnixMicro(), before.ID)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrAuditIntegrity
	}
	after, afterPolicy, _, err := m.readShareV2StateTx(ctx, tx, before.ID, false)
	if err != nil || afterPolicy.MaxDownloads.Valid != policy.MaxDownloads.Valid || afterPolicy.MaxDownloads.Int64 != policy.MaxDownloads.Int64 {
		return ErrAuditIntegrity
	}
	return m.appendShareV2AuditTx(ctx, tx, now, actor, metadata, "share_v2.revoke", reason, before, after, policy.MaxDownloads)
}

func (m *Manager) verifyShareV2AuthorityOptionalTx(ctx context.Context, tx *sql.Tx) error {
	state, err := shareSchemaStateTx(ctx, tx)
	if err != nil {
		return err
	}
	if state == shareAuthoritySchemaAbsent {
		return nil
	}
	if state != shareAuthoritySchemaClean {
		return ErrAuditIntegrity
	}
	return m.verifyShareV2AuthorityTx(ctx, tx)
}

func (m *Manager) validateShareV2ActorTx(ctx context.Context, tx *sql.Tx, actor Actor, requirements actorRequirements) (validatedActor, error) {
	if actor.kind != actorSession {
		return validatedActor{}, ErrUnauthenticated
	}
	return m.validateActorTx(ctx, tx, actor, requirements)
}

func (m *Manager) validateShareV2TargetTx(ctx context.Context, tx *sql.Tx, targetType string, targetID, ownerID int64, lock bool) error {
	switch targetType {
	case ShareV2TargetResource:
		resource, err := m.readResourceV2ProjectionTx(ctx, tx, targetID, ownerID, lock)
		if err != nil {
			return err
		}
		if resource.State != "active" || resource.RecycledAt.Valid {
			return ErrNotFound
		}
	case ShareV2TargetFolder:
		_, err := m.readFolderProjectionTx(ctx, tx, targetID, ownerID, lock)
		return err
	default:
		return ErrInvalidInput
	}
	return nil
}

func canonicalShareV2Expiry(now, requested time.Time, policyLimit int64) (time.Time, error) {
	if requested.IsZero() || now.UnixMicro() <= 0 || policyLimit < 0 {
		return time.Time{}, ErrInvalidInput
	}
	created := fromMicros(now.UTC().UnixMicro())
	expires := fromMicros(requested.UTC().UnixMicro())
	limit := policyLimit
	if limit == 0 || limit > MaxShareLifetimeSeconds {
		limit = MaxShareLifetimeSeconds
	}
	if !expires.After(created) || expires.After(created.Add(time.Duration(limit)*time.Second)) {
		return time.Time{}, ErrInvalidInput
	}
	return expires, nil
}

func validateShareV2DownloadLimit(requested *int64, policyLimit int64) error {
	if policyLimit < 0 || requested == nil && policyLimit != 0 || requested != nil && (*requested <= 0 || policyLimit != 0 && *requested > policyLimit) {
		return ErrInvalidInput
	}
	return nil
}

func (m *Manager) unusedShareV2TokenTx(ctx context.Context, tx *sql.Tx) (string, []byte, error) {
	for attempt := 0; attempt < shareV2TokenAttempts; attempt++ {
		token, tokenHMAC, err := m.newShareV2Token()
		if err != nil {
			return "", nil, err
		}
		var count int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m6_shares WHERE token_hmac = ?`, tokenHMAC).Scan(&count); err != nil {
			return "", nil, ErrInternal
		}
		if count == 0 {
			return token, tokenHMAC, nil
		}
		if count != 1 {
			return "", nil, ErrAuditIntegrity
		}
	}
	return "", nil, ErrRandom
}

func (m *Manager) readShareV2StateTx(ctx context.Context, tx *sql.Tx, shareID int64, lock bool) (shareV2Projection, shareDownloadPolicyProjection, shareCounterProjection, error) {
	query := `SELECT id, owner_user_id, creator_user_id, target_type, resource_id, folder_id, token_hmac, key_id, sharer_display_name_snapshot, expires_at, revoked_at, revocation_cause, version, created_at, updated_at FROM m6_shares WHERE id = ?`
	if lock && m.dialect == migrate.MySQL {
		query += ` FOR UPDATE`
	}
	share, err := scanShareV2Projection(tx.QueryRowContext(ctx, query, shareID))
	if err == sql.ErrNoRows {
		return shareV2Projection{}, shareDownloadPolicyProjection{}, shareCounterProjection{}, ErrNotFound
	}
	if err != nil {
		return shareV2Projection{}, shareDownloadPolicyProjection{}, shareCounterProjection{}, err
	}
	policyQuery := `SELECT share_id, max_downloads, consumed_downloads, reserved_downloads, version, updated_at FROM m6_share_download_policies WHERE share_id = ?`
	counterQuery := `SELECT share_id, page_view_count, download_count, updated_at FROM m6_share_counters WHERE share_id = ?`
	if lock && m.dialect == migrate.MySQL {
		policyQuery += ` FOR UPDATE`
		counterQuery += ` FOR UPDATE`
	}
	policy, err := scanShareDownloadPolicyProjection(tx.QueryRowContext(ctx, policyQuery, shareID))
	if err != nil {
		return shareV2Projection{}, shareDownloadPolicyProjection{}, shareCounterProjection{}, ErrAuditIntegrity
	}
	counter, err := scanShareCounterProjection(tx.QueryRowContext(ctx, counterQuery, shareID))
	if err != nil || policy.ShareID != share.ID || counter.ShareID != share.ID {
		return shareV2Projection{}, shareDownloadPolicyProjection{}, shareCounterProjection{}, ErrAuditIntegrity
	}
	return share, policy, counter, nil
}

func shareV2Management(share shareV2Projection, policy shareDownloadPolicyProjection, counter shareCounterProjection, now time.Time) ShareV2Management {
	status := ShareV2StatusActive
	if share.RevokedAt.Valid {
		status = ShareV2StatusRevoked
	} else if !now.Before(fromMicros(share.ExpiresAt)) {
		status = ShareV2StatusExpired
	}
	targetID := share.ResourceID.Int64
	if share.TargetType == ShareV2TargetFolder {
		targetID = share.FolderID.Int64
	}
	result := ShareV2Management{
		ID: share.ID, TargetType: share.TargetType, TargetID: targetID, SharerDisplayName: share.DisplayName, Status: status,
		ExpiresAt: fromMicros(share.ExpiresAt), ConsumedDownloads: policy.ConsumedDownloads, PageViews: counter.PageViewCount, CreatedAt: fromMicros(share.CreatedAt),
	}
	if share.RevokedAt.Valid {
		value := fromMicros(share.RevokedAt.Int64)
		result.RevokedAt = &value
	}
	if policy.MaxDownloads.Valid {
		maximum := policy.MaxDownloads.Int64
		remaining := int64(0)
		if status == ShareV2StatusActive {
			remaining = maximum - policy.ConsumedDownloads - policy.ReservedDownloads
		}
		result.MaxDownloads = &maximum
		result.RemainingDownloads = &remaining
	}
	return result
}
