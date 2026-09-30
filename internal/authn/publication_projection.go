package authn

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"strconv"
	"time"
)

type publicationSchemaState int

const (
	publicationSchemaAbsent publicationSchemaState = iota
	publicationSchemaDirty
	publicationSchemaClean
)

type publicationPublicIDProjection struct {
	PublicID     string
	IssuedAt     int64
	SupersededAt sql.NullInt64
}

type publicationProjection struct {
	ID, ResourceID, OwnerUserID, PublisherUserID int64
	PublicID, State                              string
	PublishedAt, UpdatedAt                       int64
	UnpublishedAt, HiddenAt, RevokedAt           sql.NullInt64
	Head                                         bool
	HeadUpdatedAt                                int64
	ViewCount, DownloadCount, CounterUpdatedAt   int64
	PublicIDs                                    []publicationPublicIDProjection
}

type publicationBlockProjection struct {
	Present                                bool
	ResourceID, BlockedByUserID, BlockedAt int64
	Reason                                 string
	ClearedByUserID, ClearedAt             sql.NullInt64
	UpdatedAt                              int64
}

func (block publicationBlockProjection) Active() bool {
	return block.Present && !block.ClearedByUserID.Valid && !block.ClearedAt.Valid
}

type publicationAuditState struct {
	authority                                     string
	binding, publicIDBinding                      string
	resourceID, ownerID, publisherID, publishedAt int64
	updatedAt                                     int64
	state                                         string
}

type publicationBlockAuditState struct {
	binding, reason                             string
	resourceID, blockedBy, blockedAt, updatedAt int64
	clearedBy, clearedAt                        *int64
}

func publicationSchemaStateTx(ctx context.Context, query rowQueryer) (publicationSchemaState, error) {
	var dirty int64
	err := query.QueryRowContext(ctx, `SELECT dirty FROM schema_migrations WHERE version = 9`).Scan(&dirty)
	if err == sql.ErrNoRows {
		return publicationSchemaAbsent, nil
	}
	if err != nil {
		return publicationSchemaAbsent, ErrAuditIntegrity
	}
	switch dirty {
	case 0:
		return publicationSchemaClean, nil
	case 1:
		return publicationSchemaDirty, nil
	default:
		return publicationSchemaAbsent, ErrAuditIntegrity
	}
}

func (m *Manager) readOwnedPublicationProjectionTx(ctx context.Context, tx *sql.Tx, publicationID, ownerID int64) (publicationProjection, error) {
	projection, err := m.readPublicationProjectionTx(ctx, tx, publicationID)
	if err != nil {
		return publicationProjection{}, err
	}
	if projection.OwnerUserID != ownerID {
		return publicationProjection{}, ErrNotFound
	}
	return projection, nil
}

func (m *Manager) readPublicationProjectionTx(ctx context.Context, tx *sql.Tx, publicationID int64) (publicationProjection, error) {
	var value publicationProjection
	err := tx.QueryRowContext(ctx, `SELECT p.id, p.resource_id, p.owner_user_id, p.publisher_user_id, p.public_id, p.state, p.published_at, p.unpublished_at, p.hidden_at, p.revoked_at, p.updated_at,
		h.resource_id, h.updated_at, c.view_count, c.download_count, c.updated_at
		FROM m5_publications p
		LEFT JOIN m5_publication_heads h ON h.publication_id = p.id AND h.resource_id = p.resource_id
		JOIN m5_publication_counters c ON c.publication_id = p.id
		WHERE p.id = ?`, publicationID).Scan(&value.ID, &value.ResourceID, &value.OwnerUserID, &value.PublisherUserID, &value.PublicID, &value.State,
		&value.PublishedAt, &value.UnpublishedAt, &value.HiddenAt, &value.RevokedAt, &value.UpdatedAt,
		newNullableHead(&value), newNullableHeadUpdated(&value), &value.ViewCount, &value.DownloadCount, &value.CounterUpdatedAt)
	if err == sql.ErrNoRows {
		return publicationProjection{}, ErrNotFound
	}
	if err != nil {
		return publicationProjection{}, ErrAuditIntegrity
	}
	rows, err := tx.QueryContext(ctx, `SELECT public_id, issued_at, superseded_at FROM m5_publication_public_ids WHERE publication_id = ? ORDER BY issued_at, public_id`, publicationID)
	if err != nil {
		return publicationProjection{}, ErrAuditIntegrity
	}
	for rows.Next() {
		var item publicationPublicIDProjection
		if err := rows.Scan(&item.PublicID, &item.IssuedAt, &item.SupersededAt); err != nil {
			_ = rows.Close()
			return publicationProjection{}, ErrAuditIntegrity
		}
		value.PublicIDs = append(value.PublicIDs, item)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return publicationProjection{}, ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil {
		return publicationProjection{}, ErrAuditIntegrity
	}
	if !validPublicationProjection(value) {
		return publicationProjection{}, ErrAuditIntegrity
	}
	return value, nil
}

type nullableHeadScanner struct {
	value *publicationProjection
	head  sql.NullInt64
}

func newNullableHead(value *publicationProjection) *nullableHeadScanner {
	return &nullableHeadScanner{value: value}
}

func (scanner *nullableHeadScanner) Scan(src interface{}) error {
	if src == nil {
		scanner.value.Head = false
		return nil
	}
	var value sql.NullInt64
	if err := value.Scan(src); err != nil {
		return err
	}
	scanner.value.Head = value.Valid
	return nil
}

type nullableHeadUpdatedScanner struct {
	value *publicationProjection
}

func newNullableHeadUpdated(value *publicationProjection) *nullableHeadUpdatedScanner {
	return &nullableHeadUpdatedScanner{value: value}
}

func (scanner *nullableHeadUpdatedScanner) Scan(src interface{}) error {
	if src == nil {
		scanner.value.HeadUpdatedAt = 0
		return nil
	}
	var value sql.NullInt64
	if err := value.Scan(src); err != nil {
		return err
	}
	if value.Valid {
		scanner.value.HeadUpdatedAt = value.Int64
	}
	return nil
}

func validPublicationProjection(value publicationProjection) bool {
	if value.ID <= 0 || value.ResourceID <= 0 || value.OwnerUserID <= 0 || value.PublisherUserID <= 0 || !validPublicID(value.PublicID) ||
		value.PublishedAt <= 0 || value.UpdatedAt < value.PublishedAt || value.ViewCount < 0 || value.DownloadCount < 0 ||
		value.CounterUpdatedAt < value.PublishedAt || len(value.PublicIDs) == 0 {
		return false
	}
	switch value.State {
	case PublicationStateActive:
		if value.UnpublishedAt.Valid || value.HiddenAt.Valid || value.RevokedAt.Valid {
			return false
		}
	case PublicationStateUnpublished:
		if !value.UnpublishedAt.Valid || value.UnpublishedAt.Int64 < value.PublishedAt || value.UnpublishedAt.Int64 > value.UpdatedAt || value.HiddenAt.Valid || value.RevokedAt.Valid {
			return false
		}
	case PublicationStateHidden:
		if value.UnpublishedAt.Valid || !value.HiddenAt.Valid || value.HiddenAt.Int64 < value.PublishedAt || value.HiddenAt.Int64 > value.UpdatedAt || value.RevokedAt.Valid {
			return false
		}
	case PublicationStateRevoked:
		if value.UnpublishedAt.Valid || value.HiddenAt.Valid || !value.RevokedAt.Valid || value.RevokedAt.Int64 < value.PublishedAt || value.RevokedAt.Int64 > value.UpdatedAt {
			return false
		}
	default:
		return false
	}
	if value.State == PublicationStateRevoked {
		if value.Head || value.HeadUpdatedAt != 0 {
			return false
		}
	} else if !value.Head || value.HeadUpdatedAt != value.UpdatedAt {
		return false
	}
	current := 0
	publicIDs := make(map[string]bool, len(value.PublicIDs))
	for index, item := range value.PublicIDs {
		if !validPublicID(item.PublicID) || item.IssuedAt < value.PublishedAt || item.IssuedAt > value.UpdatedAt ||
			item.SupersededAt.Valid && (item.SupersededAt.Int64 < item.IssuedAt || item.SupersededAt.Int64 > value.UpdatedAt) ||
			index == 0 && item.IssuedAt != value.PublishedAt || index > 0 && item.IssuedAt < value.PublicIDs[index-1].IssuedAt || publicIDs[item.PublicID] {
			return false
		}
		publicIDs[item.PublicID] = true
		if !item.SupersededAt.Valid {
			current++
			if item.PublicID != value.PublicID {
				return false
			}
		}
	}
	if current != 1 {
		return false
	}
	for _, item := range value.PublicIDs {
		if !item.SupersededAt.Valid {
			continue
		}
		issuedReplacement := false
		for _, candidate := range value.PublicIDs {
			if candidate.PublicID != item.PublicID && candidate.IssuedAt == item.SupersededAt.Int64 {
				issuedReplacement = true
				break
			}
		}
		if !issuedReplacement {
			return false
		}
	}
	return true
}

func (m *Manager) readPublicationBlockProjectionTx(ctx context.Context, tx *sql.Tx, resourceID int64) (publicationBlockProjection, error) {
	var block publicationBlockProjection
	err := tx.QueryRowContext(ctx, `SELECT resource_id, blocked_by_user_id, reason, blocked_at, cleared_by_user_id, cleared_at, updated_at FROM m5_publication_blocks WHERE resource_id = ?`, resourceID).
		Scan(&block.ResourceID, &block.BlockedByUserID, &block.Reason, &block.BlockedAt, &block.ClearedByUserID, &block.ClearedAt, &block.UpdatedAt)
	if err == sql.ErrNoRows {
		return publicationBlockProjection{}, nil
	}
	if err != nil {
		return publicationBlockProjection{}, ErrAuditIntegrity
	}
	block.Present = true
	if !validPublicationBlockProjection(block) {
		return publicationBlockProjection{}, ErrAuditIntegrity
	}
	return block, nil
}

func validPublicationBlockProjection(block publicationBlockProjection) bool {
	if !block.Present || block.ResourceID <= 0 || block.BlockedByUserID <= 0 || validatePublicationReason(block.Reason) != nil ||
		block.BlockedAt <= 0 || block.UpdatedAt < block.BlockedAt || block.ClearedByUserID.Valid != block.ClearedAt.Valid {
		return false
	}
	return !block.ClearedAt.Valid || block.ClearedByUserID.Int64 > 0 && block.ClearedAt.Int64 >= block.BlockedAt && block.UpdatedAt >= block.ClearedAt.Int64
}

func (m *Manager) publicationBinding(value publicationProjection) string {
	parts := [][]byte{
		encodeInt64(value.ID), encodeInt64(value.ResourceID), encodeInt64(value.OwnerUserID), encodeInt64(value.PublisherUserID),
		[]byte(value.PublicID), []byte(value.State), encodeInt64(value.PublishedAt), encodeNullableInt64(value.UnpublishedAt),
		encodeNullableInt64(value.HiddenAt), encodeNullableInt64(value.RevokedAt), encodeInt64(value.UpdatedAt),
		boolByte(value.Head), encodeInt64(value.HeadUpdatedAt), encodeInt64(int64(len(value.PublicIDs))),
	}
	for _, item := range value.PublicIDs {
		parts = append(parts, []byte(item.PublicID), encodeInt64(item.IssuedAt), encodeNullableInt64(item.SupersededAt))
	}
	return hex.EncodeToString(keyedHMAC(m.keys.Audit, "publication-projection-v1", parts...))
}

func (m *Manager) publicationBlockBinding(value publicationBlockProjection) string {
	if !value.Present {
		return ""
	}
	return hex.EncodeToString(keyedHMAC(m.keys.Audit, "publication-block-projection-v1", encodeInt64(value.ResourceID), encodeInt64(value.BlockedByUserID),
		[]byte(value.Reason), encodeInt64(value.BlockedAt), encodeNullableInt64(value.ClearedByUserID), encodeNullableInt64(value.ClearedAt), encodeInt64(value.UpdatedAt)))
}

func (m *Manager) publicationAuditState(value publicationProjection, authority string) map[string]interface{} {
	return map[string]interface{}{
		"authority": authority, "binding": m.publicationBinding(value), "owner_user_id": value.OwnerUserID,
		"public_id_binding": publicationPublicIDBinding(m, value.PublicID), "published_at": value.PublishedAt,
		"publisher_user_id": value.PublisherUserID, "resource_id": value.ResourceID,
		"state": value.State, "updated_at": value.UpdatedAt,
	}
}

func (m *Manager) publicationBlockAuditState(value publicationBlockProjection) map[string]interface{} {
	if !value.Present {
		return map[string]interface{}{}
	}
	return map[string]interface{}{
		"binding": m.publicationBlockBinding(value), "blocked_at": value.BlockedAt, "blocked_by_user_id": value.BlockedByUserID,
		"cleared_at": nullableInt64Value(value.ClearedAt), "cleared_by_user_id": nullableInt64Value(value.ClearedByUserID),
		"reason": value.Reason, "resource_id": value.ResourceID, "updated_at": value.UpdatedAt,
	}
}

func readPublicationAuditState(value map[string]interface{}) (publicationAuditState, bool) {
	var state publicationAuditState
	var authorityOK, bindingOK, ownerOK, publicIDOK, publishedOK, publisherOK, resourceOK, stateOK, updatedOK bool
	state.authority, authorityOK = auditStringField(value, "authority")
	state.binding, bindingOK = auditStringField(value, "binding")
	state.ownerID, ownerOK = auditIntegerField(value, "owner_user_id")
	state.publicIDBinding, publicIDOK = auditStringField(value, "public_id_binding")
	state.publishedAt, publishedOK = auditIntegerField(value, "published_at")
	state.publisherID, publisherOK = auditIntegerField(value, "publisher_user_id")
	state.resourceID, resourceOK = auditIntegerField(value, "resource_id")
	state.state, stateOK = auditStringField(value, "state")
	state.updatedAt, updatedOK = auditIntegerField(value, "updated_at")
	validAuthority := state.authority == "owner_management" || state.authority == "owner_publish_capability" || state.authority == "administrator" || state.authority == "account_disable" || state.authority == "resource_recycle" || state.authority == "restore"
	validState := state.state == PublicationStateActive || state.state == PublicationStateUnpublished || state.state == PublicationStateHidden || state.state == PublicationStateRevoked
	return state, auditExactFields(value, "authority", "binding", "owner_user_id", "public_id_binding", "published_at", "publisher_user_id", "resource_id", "state", "updated_at") &&
		authorityOK && validAuthority && bindingOK && validLowerHex(state.binding, sha256.Size*2) && ownerOK && state.ownerID > 0 &&
		publicIDOK && validLowerHex(state.publicIDBinding, sha256.Size*2) && publishedOK && state.publishedAt > 0 &&
		publisherOK && state.publisherID > 0 && resourceOK && state.resourceID > 0 &&
		stateOK && validState && updatedOK && state.updatedAt >= state.publishedAt
}

func readPublicationBlockAuditState(value map[string]interface{}) (publicationBlockAuditState, bool) {
	var state publicationBlockAuditState
	var bindingOK, blockedAtOK, blockedByOK, clearedAtOK, clearedByOK, reasonOK, resourceOK, updatedOK bool
	state.binding, bindingOK = auditStringField(value, "binding")
	state.blockedAt, blockedAtOK = auditIntegerField(value, "blocked_at")
	state.blockedBy, blockedByOK = auditIntegerField(value, "blocked_by_user_id")
	state.clearedAt, clearedAtOK = auditNullableIntegerField(value, "cleared_at")
	state.clearedBy, clearedByOK = auditNullableIntegerField(value, "cleared_by_user_id")
	state.reason, reasonOK = auditStringField(value, "reason")
	state.resourceID, resourceOK = auditIntegerField(value, "resource_id")
	state.updatedAt, updatedOK = auditIntegerField(value, "updated_at")
	return state, auditExactFields(value, "binding", "blocked_at", "blocked_by_user_id", "cleared_at", "cleared_by_user_id", "reason", "resource_id", "updated_at") &&
		bindingOK && validLowerHex(state.binding, sha256.Size*2) && blockedAtOK && state.blockedAt > 0 && blockedByOK && state.blockedBy > 0 &&
		clearedAtOK && clearedByOK && (state.clearedAt == nil) == (state.clearedBy == nil) &&
		(state.clearedAt == nil || *state.clearedAt >= state.blockedAt && *state.clearedAt <= state.updatedAt && *state.clearedBy > 0) &&
		reasonOK && validatePublicationReason(state.reason) == nil && resourceOK && state.resourceID > 0 && updatedOK && state.updatedAt >= state.blockedAt
}

func samePublicationAuditImmutable(left, right publicationAuditState) bool {
	return left.resourceID == right.resourceID && left.ownerID == right.ownerID && left.publisherID == right.publisherID && left.publishedAt == right.publishedAt
}

func samePublicationBlockAuditState(left, right publicationBlockAuditState) bool {
	return left.binding == right.binding && left.reason == right.reason && left.resourceID == right.resourceID && left.blockedBy == right.blockedBy &&
		left.blockedAt == right.blockedAt && sameNullableAuditInt(left.clearedBy, right.clearedBy) && sameNullableAuditInt(left.clearedAt, right.clearedAt) && left.updatedAt == right.updatedAt
}

func (m *Manager) appendPublicationAuditTx(ctx context.Context, tx *sql.Tx, now time.Time, actor validatedActor, metadata AuditMetadata, action, reason string, before, after publicationProjection, authority string) error {
	beforeState := map[string]interface{}{}
	if before.ID != 0 {
		beforeState = m.publicationAuditState(before, authority)
	}
	return m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &actor.UserID, AuthMethod: actor.Method, Metadata: metadata, Event: auditEvent{
		TargetType: "publication", TargetID: strconv.FormatInt(after.ID, 10), Action: action, Result: "success", Reason: reason,
		Before: beforeState, After: m.publicationAuditState(after, authority),
	}})
}

func (m *Manager) appendPublicationBlockAuditTx(ctx context.Context, tx *sql.Tx, now time.Time, actor validatedActor, metadata AuditMetadata, action, reason string, before, after publicationBlockProjection) error {
	return m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &actor.UserID, AuthMethod: actor.Method, Metadata: metadata, Event: auditEvent{
		TargetType: "publication_block", TargetID: strconv.FormatInt(after.ResourceID, 10), Action: action, Result: "success", Reason: reason,
		Before: m.publicationBlockAuditState(before), After: m.publicationBlockAuditState(after),
	}})
}

func (m *Manager) appendSystemPublicationRevokeAuditTx(ctx context.Context, tx *sql.Tx, now time.Time, actor validatedActor, metadata AuditMetadata, before, after publicationProjection, authority, reason string) error {
	return m.appendPublicationAuditTx(ctx, tx, now, actor, metadata, "publication.system_revoke", reason, before, after, authority)
}

func (m *Manager) appendRestorePublicationRevokeAuditTx(ctx context.Context, tx *sql.Tx, now time.Time, before, after publicationProjection) error {
	return m.appendAuditTx(ctx, tx, now, auditRecord{
		AuthMethod: AuthMethodSystem,
		Metadata:   AuditMetadata{RequestID: "operator-restore-rebind", Source: SourceCLI},
		Event: auditEvent{
			TargetType: "publication", TargetID: strconv.FormatInt(after.ID, 10), Action: "publication.system_revoke", Result: "success", Reason: "publication_revoked_restore",
			Before: m.publicationAuditState(before, "restore"), After: m.publicationAuditState(after, "restore"),
		},
	})
}

func (m *Manager) revokeRestoredPublicationsTx(ctx context.Context, tx *sql.Tx, now time.Time) (int64, error) {
	state, err := publicationSchemaStateTx(ctx, tx)
	if err != nil {
		return 0, err
	}
	if state == publicationSchemaAbsent {
		return 0, nil
	}
	if state != publicationSchemaClean {
		return 0, ErrAuditIntegrity
	}
	rows, err := tx.QueryContext(ctx, `SELECT p.id FROM m5_publications p JOIN m5_publication_heads h ON h.publication_id = p.id AND h.resource_id = p.resource_id WHERE p.state IN ('active', 'unpublished', 'hidden') ORDER BY p.id`)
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
		before, err := m.readPublicationProjectionTx(ctx, tx, id)
		if err != nil || before.State == PublicationStateRevoked || !before.Head {
			return 0, ErrAuditIntegrity
		}
		if err := m.revokePublicationProjectionTx(ctx, tx, now, before); err != nil {
			return 0, err
		}
		after, err := m.readPublicationProjectionTx(ctx, tx, id)
		if err != nil {
			return 0, err
		}
		if err := m.appendRestorePublicationRevokeAuditTx(ctx, tx, now, before, after); err != nil {
			return 0, err
		}
	}
	return int64(len(ids)), nil
}

func (m *Manager) revokeUserPublicationsTx(ctx context.Context, tx *sql.Tx, now time.Time, userID int64, actor validatedActor, metadata AuditMetadata) error {
	state, err := publicationSchemaStateTx(ctx, tx)
	if err != nil || state == publicationSchemaDirty {
		if err != nil {
			return err
		}
		return ErrAuditIntegrity
	}
	if state == publicationSchemaAbsent {
		return nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT p.id FROM m5_publications p JOIN m5_publication_heads h ON h.publication_id = p.id AND h.resource_id = p.resource_id WHERE p.owner_user_id = ? AND p.state IN ('active', 'unpublished', 'hidden') ORDER BY p.id`, userID)
	if err != nil {
		return ErrInternal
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
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrInternal
	}
	if err := rows.Close(); err != nil {
		return ErrInternal
	}
	for _, id := range ids {
		before, err := m.readPublicationProjectionTx(ctx, tx, id)
		if err != nil || before.OwnerUserID != userID {
			return ErrAuditIntegrity
		}
		if err := m.revokePublicationProjectionTx(ctx, tx, now, before); err != nil {
			return err
		}
		after, err := m.readPublicationProjectionTx(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := m.appendSystemPublicationRevokeAuditTx(ctx, tx, now, actor, metadata, before, after, "account_disable", "publication_revoked_account_disabled"); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) revokeResourcePublicationTx(ctx context.Context, tx *sql.Tx, now time.Time, resourceID int64, actor validatedActor, metadata AuditMetadata) error {
	state, err := publicationSchemaStateTx(ctx, tx)
	if err != nil || state == publicationSchemaDirty {
		if err != nil {
			return err
		}
		return ErrAuditIntegrity
	}
	if state == publicationSchemaAbsent {
		return nil
	}
	var publicationID int64
	err = tx.QueryRowContext(ctx, `SELECT publication_id FROM m5_publication_heads WHERE resource_id = ?`, resourceID).Scan(&publicationID)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil || publicationID <= 0 {
		return ErrAuditIntegrity
	}
	before, err := m.readPublicationProjectionTx(ctx, tx, publicationID)
	if err != nil || before.ResourceID != resourceID || before.State == PublicationStateRevoked {
		return ErrAuditIntegrity
	}
	if err := m.revokePublicationProjectionTx(ctx, tx, now, before); err != nil {
		return err
	}
	after, err := m.readPublicationProjectionTx(ctx, tx, publicationID)
	if err != nil {
		return err
	}
	if err := m.appendSystemPublicationRevokeAuditTx(ctx, tx, now, actor, metadata, before, after, "resource_recycle", "publication_revoked_resource_recycled"); err != nil {
		return err
	}
	return nil
}

func (m *Manager) verifyPublicationAuthorityTx(ctx context.Context, tx *sql.Tx) error {
	state, err := publicationSchemaStateTx(ctx, tx)
	if err != nil {
		return err
	}
	if state == publicationSchemaAbsent {
		return nil
	}
	if state != publicationSchemaClean {
		return ErrAuditIntegrity
	}
	if err := m.verifyPublicationLifecycleReplayTx(ctx, tx); err != nil {
		return err
	}
	if err := m.verifyPublicationBlockReplayTx(ctx, tx); err != nil {
		return err
	}
	return m.verifyPublicationRuntimeRowsTx(ctx, tx)
}

// verifyCurrentPublicationAuditTx authenticates the latest lifecycle event and
// binds it to the current generation without replaying unrelated history.
func (m *Manager) verifyCurrentPublicationAuditTx(ctx context.Context, tx *sql.Tx, publicationID int64) error {
	projection, err := m.readPublicationProjectionTx(ctx, tx, publicationID)
	if err != nil {
		return err
	}
	row := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash
		FROM m1_audit_events WHERE target_type = 'publication' AND target_id = ? AND action IN
		('publication.create', 'publication.unpublish', 'publication.republish', 'publication.rotate', 'publication.hide', 'publication.unhide', 'publication.revoke', 'publication.system_revoke')
		ORDER BY event_id DESC LIMIT 1`, strconv.FormatInt(publicationID, 10))
	_, occurred, _, _, record, err := m.verifyStoredAuditEventRowAt(row)
	if err != nil || occurred != projection.UpdatedAt || record.Event.Result != "success" || record.Event.TargetType != "publication" || record.Event.TargetID != strconv.FormatInt(publicationID, 10) {
		return ErrAuditIntegrity
	}
	after, ok := readPublicationAuditState(record.Event.After)
	if !ok || after.binding != m.publicationBinding(projection) || after.publicIDBinding != publicationPublicIDBinding(m, projection.PublicID) ||
		after.resourceID != projection.ResourceID || after.ownerID != projection.OwnerUserID || after.publisherID != projection.PublisherUserID ||
		after.publishedAt != projection.PublishedAt || after.updatedAt != projection.UpdatedAt || after.state != projection.State {
		return ErrAuditIntegrity
	}
	if err := m.verifyCurrentPublicationCountersTx(ctx, tx, projection); err != nil {
		return err
	}
	return m.verifyCurrentPublicationBlockAuditTx(ctx, tx, projection.ResourceID)
}

func (m *Manager) verifyCurrentPublicationCountersTx(ctx context.Context, tx *sql.Tx, projection publicationProjection) error {
	var latestAt sql.NullInt64
	var latestKind sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT occurred_at, kind FROM m5_publication_access_events WHERE publication_id = ? ORDER BY occurred_at DESC, event_id DESC LIMIT 1`, projection.ID).Scan(&latestAt, &latestKind); err != nil && err != sql.ErrNoRows {
		return ErrAuditIntegrity
	}
	if !latestAt.Valid {
		if projection.ViewCount != 0 || projection.DownloadCount != 0 || projection.CounterUpdatedAt != projection.PublishedAt {
			return ErrAuditIntegrity
		}
		return nil
	}
	if latestAt.Int64 < projection.PublishedAt || latestAt.Int64 != projection.CounterUpdatedAt || !latestKind.Valid || latestKind.String != "view" && latestKind.String != "download" {
		return ErrAuditIntegrity
	}
	for _, item := range []struct {
		kind  string
		count int64
	}{{"view", projection.ViewCount}, {"download", projection.DownloadCount}} {
		var exists int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM (SELECT event_id FROM m5_publication_access_events WHERE publication_id = ? AND kind = ? LIMIT 1) present`, projection.ID, item.kind).Scan(&exists); err != nil || exists != 0 && exists != 1 || item.count == 0 && exists != 0 || item.count > 0 && exists != 1 {
			return ErrAuditIntegrity
		}
	}
	return nil
}

func (m *Manager) verifyCurrentPublicationBlockAuditTx(ctx context.Context, tx *sql.Tx, resourceID int64) error {
	block, err := m.readPublicationBlockProjectionTx(ctx, tx, resourceID)
	if err != nil {
		return err
	}
	row := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash
		FROM m1_audit_events WHERE target_type = 'publication_block' AND target_id = ? AND action IN ('publication.block_set', 'publication.block_clear')
		ORDER BY event_id DESC LIMIT 1`, strconv.FormatInt(resourceID, 10))
	_, occurred, _, _, record, eventErr := m.verifyStoredAuditEventRowAt(row)
	if !block.Present {
		if eventErr != nil {
			var count int64
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE target_type = 'publication_block' AND target_id = ?`, strconv.FormatInt(resourceID, 10)).Scan(&count); err != nil || count != 0 {
				return ErrAuditIntegrity
			}
			return nil
		}
		return ErrAuditIntegrity
	}
	if eventErr != nil || occurred != block.UpdatedAt || record.Event.Result != "success" || record.Event.TargetType != "publication_block" || record.Event.TargetID != strconv.FormatInt(resourceID, 10) {
		return ErrAuditIntegrity
	}
	after, ok := readPublicationBlockAuditState(record.Event.After)
	if !ok || after.binding != m.publicationBlockBinding(block) || after.resourceID != block.ResourceID || after.blockedBy != block.BlockedByUserID ||
		after.blockedAt != block.BlockedAt || after.reason != block.Reason || after.updatedAt != block.UpdatedAt ||
		!sameNullableAuditInt(after.clearedBy, nullableAuditInt64(block.ClearedByUserID)) || !sameNullableAuditInt(after.clearedAt, nullableAuditInt64(block.ClearedAt)) {
		return ErrAuditIntegrity
	}
	if block.Active() {
		var heads int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m5_publication_heads WHERE resource_id = ?`, resourceID).Scan(&heads); err != nil || heads != 0 {
			return ErrAuditIntegrity
		}
	}
	return nil
}

func nullableAuditInt64(value sql.NullInt64) *int64 {
	if !value.Valid {
		return nil
	}
	result := value.Int64
	return &result
}

func (m *Manager) verifyPublicationLifecycleReplayTx(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE action IN ('publication.create', 'publication.unpublish', 'publication.republish', 'publication.rotate', 'publication.hide', 'publication.unhide', 'publication.revoke', 'publication.system_revoke') ORDER BY event_id`)
	if err != nil {
		return ErrAuditIntegrity
	}
	states := make(map[int64]publicationAuditState)
	bindings := make(map[int64]string)
	known := make(map[int64]bool)
	type authorityRequest struct {
		eventID, actorID int64
		state            publicationAuditState
		action           string
		metadata         AuditMetadata
	}
	requests := make([]authorityRequest, 0)
	stateRequests := make(map[int64][]int64)
	for rows.Next() {
		eventID, occurred, _, _, record, err := m.verifyStoredAuditEventRowAt(rows)
		id, idOK := auditPositiveDecimal(record.Event.TargetID)
		after, afterOK := readPublicationAuditState(record.Event.After)
		restoreSystem := after.authority == "restore"
		apiUploadCreate := record.Event.Action == "publication.create" && after.authority == "owner_publish_capability" && record.AuthMethod == AuthMethodAPIToken && record.Metadata.Source == SourceAPI
		if err != nil || eventID <= 0 || !idOK || !afterOK || occurred != after.updatedAt || record.Event.TargetType != "publication" || record.Event.Result != "success" ||
			(!restoreSystem && (record.ActorUserID == nil || record.AuthMethod != AuthMethodSession && !apiUploadCreate)) ||
			(restoreSystem && (record.ActorUserID != nil || record.AuthMethod != AuthMethodSystem || record.Metadata.Source != SourceCLI || record.Metadata.RequestID != "operator-restore-rebind")) {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		current, exists := states[id]
		if record.Event.Action == "publication.create" {
			if exists || known[id] || !auditExactFields(record.Event.Before) || after.state != PublicationStateActive || after.publishedAt != after.updatedAt || after.publisherID != *record.ActorUserID ||
				after.authority != "owner_publish_capability" && after.authority != "administrator" {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
			known[id] = true
		} else {
			before, beforeOK := readPublicationAuditState(record.Event.Before)
			if !exists || !beforeOK || before.binding != bindings[id] || before.publicIDBinding != current.publicIDBinding || before.state != current.state || before.updatedAt != current.updatedAt ||
				!samePublicationAuditImmutable(before, current) || !samePublicationAuditImmutable(before, after) || after.updatedAt < before.updatedAt || before.binding == after.binding || !validPublicationTransition(record, before, after) {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
			current = before
		}
		states[id], bindings[id] = after, after.binding
		actorID := int64(0)
		if record.ActorUserID != nil {
			actorID = *record.ActorUserID
			stateRequests[eventID] = append(stateRequests[eventID], actorID)
		}
		requests = append(requests, authorityRequest{eventID: eventID, actorID: actorID, state: after, action: record.Event.Action, metadata: record.Metadata})
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil {
		return ErrAuditIntegrity
	}
	userStates, err := m.userAuthorityStatesAtEventsTx(ctx, tx, stateRequests)
	if err != nil {
		return err
	}
	for _, request := range requests {
		if request.state.authority == "restore" {
			if request.action != "publication.system_revoke" || request.metadata.Source != SourceCLI || request.metadata.RequestID != "operator-restore-rebind" {
				return ErrAuditIntegrity
			}
			continue
		}
		actor, ok := userStates[request.eventID][request.actorID]
		if !ok || !activeAuditUser(actor) {
			return ErrAuditIntegrity
		}
		switch request.state.authority {
		case "owner_management", "owner_publish_capability":
			if request.actorID != request.state.ownerID {
				return ErrAuditIntegrity
			}
		case "administrator":
			if !activeAuditAdministrator(actor) {
				return ErrAuditIntegrity
			}
			if request.action == "publication.revoke" {
				if err := m.verifyAdminPublicationRevokePairTx(ctx, tx, request.eventID, request.state.resourceID, request.actorID, request.state.updatedAt, request.metadata); err != nil {
					return err
				}
			}
		case "account_disable", "resource_recycle":
			if request.actorID != request.state.ownerID && !activeAuditAdministrator(actor) {
				return ErrAuditIntegrity
			}
			if err := m.verifySystemPublicationRevokeCauseTx(ctx, tx, request.eventID, request.actorID, request.state, request.action); err != nil {
				return err
			}
		default:
			return ErrAuditIntegrity
		}
	}
	rows, err = tx.QueryContext(ctx, `SELECT id FROM m5_publications ORDER BY id`)
	if err != nil {
		return ErrAuditIntegrity
	}
	ids := make([]int64, 0, len(states))
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil || id <= 0 {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil || len(ids) != len(states) {
		return ErrAuditIntegrity
	}
	for _, id := range ids {
		projection, err := m.readPublicationProjectionTx(ctx, tx, id)
		state, ok := states[id]
		if err != nil || !ok || state.binding != m.publicationBinding(projection) || state.publicIDBinding != publicationPublicIDBinding(m, projection.PublicID) || state.resourceID != projection.ResourceID || state.ownerID != projection.OwnerUserID || state.publisherID != projection.PublisherUserID || state.state != projection.State || state.publishedAt != projection.PublishedAt || state.updatedAt != projection.UpdatedAt {
			return ErrAuditIntegrity
		}
		var owner int64
		var resourceState, ownerStatus string
		if err := tx.QueryRowContext(ctx, `SELECT r.owner_user_id, r.state, u.status FROM m4_resources r JOIN m1_users u ON u.id = r.owner_user_id WHERE r.id = ?`, projection.ResourceID).Scan(&owner, &resourceState, &ownerStatus); err != nil || owner != projection.OwnerUserID ||
			projection.State != PublicationStateRevoked && (resourceState != "active" || ownerStatus != UserStatusActive) {
			return ErrAuditIntegrity
		}
	}
	return nil
}

func (m *Manager) verifySystemPublicationRevokeCauseTx(ctx context.Context, tx *sql.Tx, eventID, actorID int64, state publicationAuditState, action string) error {
	if action != "publication.system_revoke" {
		return ErrAuditIntegrity
	}
	targetType, targetID, causeAction := "user", strconv.FormatInt(state.ownerID, 10), "user.disable"
	if state.authority == "resource_recycle" {
		targetType, targetID, causeAction = "resource", strconv.FormatInt(state.resourceID, 10), "resource.delete"
	}
	row := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE event_id > ? AND target_type = ? AND target_id = ? AND action = ? ORDER BY event_id LIMIT 1`, eventID, targetType, targetID, causeAction)
	causeID, occurred, _, _, record, err := m.verifyStoredAuditEventRowAt(row)
	if err != nil || causeID <= eventID || occurred != state.updatedAt || record.ActorUserID == nil || *record.ActorUserID != actorID || record.AuthMethod != AuthMethodSession || record.Event.Result != "success" {
		return ErrAuditIntegrity
	}
	var revokeOccurred int64
	var revokeRequestID, revokeSource string
	if err := tx.QueryRowContext(ctx, `SELECT occurred_at, request_id, source_channel FROM m1_audit_events WHERE event_id = ?`, eventID).Scan(&revokeOccurred, &revokeRequestID, &revokeSource); err != nil || revokeOccurred != occurred || revokeRequestID != record.Metadata.RequestID || revokeSource != string(record.Metadata.Source) {
		return ErrAuditIntegrity
	}
	return nil
}

func validPublicationTransition(record auditRecord, before, after publicationAuditState) bool {
	if before.state == PublicationStateRevoked || before.authority != after.authority {
		return false
	}
	publicIDUnchanged := before.publicIDBinding == after.publicIDBinding
	switch record.Event.Action {
	case "publication.unpublish":
		return record.Event.Reason == "publication_unpublished" && after.authority == "owner_management" && publicIDUnchanged && before.state == PublicationStateActive && after.state == PublicationStateUnpublished
	case "publication.republish":
		return record.Event.Reason == "publication_republished" && after.authority == "owner_publish_capability" && publicIDUnchanged && before.state == PublicationStateUnpublished && after.state == PublicationStateActive
	case "publication.rotate":
		return record.Event.Reason == "publication_public_id_rotated" && (after.authority == "owner_publish_capability" || after.authority == "administrator") &&
			!publicIDUnchanged && (before.state == PublicationStateActive || before.state == PublicationStateUnpublished) && after.state == before.state
	case "publication.hide":
		return record.Event.Reason == "publication_hidden" && after.authority == "administrator" && publicIDUnchanged && before.state == PublicationStateActive && after.state == PublicationStateHidden
	case "publication.unhide":
		return record.Event.Reason == "publication_unhidden" && after.authority == "administrator" && publicIDUnchanged && before.state == PublicationStateHidden && after.state == PublicationStateActive
	case "publication.revoke":
		return record.Event.Reason == "publication_revoked" && after.authority == "administrator" && publicIDUnchanged && after.state == PublicationStateRevoked
	case "publication.system_revoke":
		reasonOK := after.authority == "account_disable" && record.Event.Reason == "publication_revoked_account_disabled" ||
			after.authority == "resource_recycle" && record.Event.Reason == "publication_revoked_resource_recycled" ||
			after.authority == "restore" && record.Event.Reason == "publication_revoked_restore"
		return reasonOK && publicIDUnchanged && after.state == PublicationStateRevoked
	default:
		return false
	}
}

func (m *Manager) verifyPublicationBlockReplayTx(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE action IN ('publication.block_set', 'publication.block_clear') ORDER BY event_id`)
	if err != nil {
		return ErrAuditIntegrity
	}
	states := make(map[int64]publicationBlockAuditState)
	type request struct {
		eventID, actorID, occurred int64
		action, reason             string
		state                      publicationBlockAuditState
		metadata                   AuditMetadata
	}
	requests := make([]request, 0)
	stateRequests := make(map[int64][]int64)
	for rows.Next() {
		eventID, occurred, _, _, record, err := m.verifyStoredAuditEventRowAt(rows)
		resourceID, idOK := auditPositiveDecimal(record.Event.TargetID)
		after, afterOK := readPublicationBlockAuditState(record.Event.After)
		if err != nil || !idOK || !afterOK || after.resourceID != resourceID || occurred != after.updatedAt || record.Event.TargetType != "publication_block" || record.Event.Result != "success" || record.ActorUserID == nil || record.AuthMethod != AuthMethodSession {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		current, exists := states[resourceID]
		if record.Event.Action == "publication.block_set" {
			if record.Event.Reason != "publication_blocked" || after.clearedAt != nil || after.clearedBy != nil || after.blockedBy != *record.ActorUserID || after.blockedAt != occurred {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
			if exists {
				before, beforeOK := readPublicationBlockAuditState(record.Event.Before)
				if !beforeOK || !samePublicationBlockAuditState(before, current) || before.clearedAt == nil || occurred < before.updatedAt {
					_ = rows.Close()
					return ErrAuditIntegrity
				}
			} else if !auditExactFields(record.Event.Before) {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
		} else {
			before, beforeOK := readPublicationBlockAuditState(record.Event.Before)
			if !exists || !beforeOK || !samePublicationBlockAuditState(before, current) || before.clearedAt != nil || after.clearedAt == nil || after.clearedBy == nil ||
				*after.clearedBy != *record.ActorUserID || after.resourceID != before.resourceID || after.blockedBy != before.blockedBy || after.blockedAt != before.blockedAt || after.reason != before.reason ||
				*after.clearedAt != occurred || occurred < before.updatedAt || !auditReasonIn(record.Event.Reason, "publication_block_cleared", "publication_block_cleared_for_publish") {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
		}
		states[resourceID] = after
		requests = append(requests, request{eventID: eventID, actorID: *record.ActorUserID, occurred: occurred, action: record.Event.Action, reason: record.Event.Reason, state: after, metadata: record.Metadata})
		stateRequests[eventID] = append(stateRequests[eventID], *record.ActorUserID)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil {
		return ErrAuditIntegrity
	}
	users, err := m.userAuthorityStatesAtEventsTx(ctx, tx, stateRequests)
	if err != nil {
		return err
	}
	for _, request := range requests {
		if actor, ok := users[request.eventID][request.actorID]; !ok || !activeAuditAdministrator(actor) {
			return ErrAuditIntegrity
		}
		if request.action == "publication.block_set" {
			if err := m.verifyAdminPublicationRevokePairTx(ctx, tx, request.eventID-1, request.state.resourceID, request.actorID, request.occurred, request.metadata); err != nil {
				return err
			}
		}
		if request.action == "publication.block_clear" && request.reason == "publication_block_cleared_for_publish" {
			if err := m.verifyPublicationClearPublishPairTx(ctx, tx, request.eventID, request.state.resourceID, request.actorID, request.occurred, request.metadata); err != nil {
				return err
			}
		}
	}
	rows, err = tx.QueryContext(ctx, `SELECT resource_id FROM m5_publication_blocks ORDER BY resource_id`)
	if err != nil {
		return ErrAuditIntegrity
	}
	resourceIDs := make([]int64, 0, len(states))
	for rows.Next() {
		var resourceID int64
		if err := rows.Scan(&resourceID); err != nil || resourceID <= 0 {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		resourceIDs = append(resourceIDs, resourceID)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil || len(resourceIDs) != len(states) {
		return ErrAuditIntegrity
	}
	for _, resourceID := range resourceIDs {
		block, err := m.readPublicationBlockProjectionTx(ctx, tx, resourceID)
		state, ok := states[resourceID]
		if err != nil || !ok || state.binding != m.publicationBlockBinding(block) {
			return ErrAuditIntegrity
		}
	}
	return nil
}

func (m *Manager) verifyAdminPublicationRevokePairTx(ctx context.Context, tx *sql.Tx, publicationEventID, resourceID, actorID, occurred int64, metadata AuditMetadata) error {
	if publicationEventID <= 0 || resourceID <= 0 || actorID <= 0 || occurred <= 0 {
		return ErrAuditIntegrity
	}
	publicationRow := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE event_id = ?`, publicationEventID)
	loadedPublicationID, publicationOccurred, _, _, publicationRecord, err := m.verifyStoredAuditEventRowAt(publicationRow)
	publicationAfter, publicationAfterOK := readPublicationAuditState(publicationRecord.Event.After)
	if err != nil || loadedPublicationID != publicationEventID || publicationOccurred != occurred || publicationRecord.ActorUserID == nil || *publicationRecord.ActorUserID != actorID ||
		publicationRecord.AuthMethod != AuthMethodSession || publicationRecord.Metadata != metadata || publicationRecord.Event.TargetType != "publication" ||
		publicationRecord.Event.Action != "publication.revoke" || publicationRecord.Event.Result != "success" || publicationRecord.Event.Reason != "publication_revoked" ||
		!publicationAfterOK || publicationAfter.authority != "administrator" || publicationAfter.resourceID != resourceID || publicationAfter.state != PublicationStateRevoked {
		return ErrAuditIntegrity
	}
	blockRow := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE event_id = ?`, publicationEventID+1)
	blockEventID, blockOccurred, _, _, blockRecord, err := m.verifyStoredAuditEventRowAt(blockRow)
	blockAfter, blockAfterOK := readPublicationBlockAuditState(blockRecord.Event.After)
	blockResourceID, blockTargetOK := auditPositiveDecimal(blockRecord.Event.TargetID)
	if err != nil || blockEventID != publicationEventID+1 || blockOccurred != occurred || blockRecord.ActorUserID == nil || *blockRecord.ActorUserID != actorID ||
		blockRecord.AuthMethod != AuthMethodSession || blockRecord.Metadata != metadata || blockRecord.Event.TargetType != "publication_block" ||
		blockRecord.Event.Action != "publication.block_set" || blockRecord.Event.Result != "success" || blockRecord.Event.Reason != "publication_blocked" ||
		!blockTargetOK || blockResourceID != resourceID || !blockAfterOK || blockAfter.resourceID != resourceID || blockAfter.blockedBy != actorID ||
		blockAfter.updatedAt != occurred || blockAfter.clearedBy != nil || blockAfter.clearedAt != nil {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) verifyPublicationClearPublishPairTx(ctx context.Context, tx *sql.Tx, clearEventID, resourceID, actorID, occurred int64, metadata AuditMetadata) error {
	if clearEventID <= 0 || resourceID <= 0 || actorID <= 0 || occurred <= 0 {
		return ErrAuditIntegrity
	}
	createRow := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE event_id = ?`, clearEventID+1)
	createEventID, createOccurred, _, _, createRecord, err := m.verifyStoredAuditEventRowAt(createRow)
	createAfter, createAfterOK := readPublicationAuditState(createRecord.Event.After)
	if err != nil || createEventID != clearEventID+1 || createOccurred != occurred || createRecord.ActorUserID == nil || *createRecord.ActorUserID != actorID ||
		createRecord.AuthMethod != AuthMethodSession || createRecord.Metadata != metadata || createRecord.Event.TargetType != "publication" ||
		createRecord.Event.Action != "publication.create" || createRecord.Event.Result != "success" || createRecord.Event.Reason != "publication_created" ||
		!auditExactFields(createRecord.Event.Before) || !createAfterOK || createAfter.authority != "administrator" || createAfter.resourceID != resourceID ||
		createAfter.publisherID != actorID || createAfter.state != PublicationStateActive || createAfter.publishedAt != occurred || createAfter.updatedAt != occurred {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) verifyPublicationRuntimeRowsTx(ctx context.Context, tx *sql.Tx) error {
	var publications, counters int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m5_publications`).Scan(&publications); err != nil || publications < 0 {
		return ErrAuditIntegrity
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m5_publication_counters`).Scan(&counters); err != nil || counters != publications {
		return ErrAuditIntegrity
	}
	var blockedHeads int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m5_publication_blocks b JOIN m5_publication_heads h ON h.resource_id = b.resource_id WHERE b.cleared_by_user_id IS NULL AND b.cleared_at IS NULL`).Scan(&blockedHeads); err != nil || blockedHeads != 0 {
		return ErrAuditIntegrity
	}
	rows, err := tx.QueryContext(ctx, `SELECT p.id, p.published_at, c.view_count, c.download_count, c.updated_at,
		COALESCE(SUM(CASE WHEN e.kind = 'view' THEN 1 ELSE 0 END), 0), COALESCE(SUM(CASE WHEN e.kind = 'download' THEN 1 ELSE 0 END), 0), COALESCE(MAX(e.occurred_at), 0)
		FROM m5_publications p JOIN m5_publication_counters c ON c.publication_id = p.id LEFT JOIN m5_publication_access_events e ON e.publication_id = p.id
		GROUP BY p.id, p.published_at, c.view_count, c.download_count, c.updated_at ORDER BY p.id`)
	if err != nil {
		return ErrAuditIntegrity
	}
	eventTotal := int64(0)
	for rows.Next() {
		var id, published, views, downloads, updated, eventViews, eventDownloads, latest int64
		if err := rows.Scan(&id, &published, &views, &downloads, &updated, &eventViews, &eventDownloads, &latest); err != nil || id <= 0 || published <= 0 ||
			views != eventViews || downloads != eventDownloads || views < 0 || downloads < 0 || updated < published || latest != 0 && updated != latest {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		if latest == 0 && updated != published {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		eventTotal += eventViews + eventDownloads
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil {
		return ErrAuditIntegrity
	}
	var storedEvents int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m5_publication_access_events`).Scan(&storedEvents); err != nil || storedEvents != eventTotal {
		return ErrAuditIntegrity
	}
	rows, err = tx.QueryContext(ctx, `SELECT event_id, p.published_at, e.occurred_at, e.kind FROM m5_publication_access_events e JOIN m5_publications p ON p.id = e.publication_id ORDER BY e.event_id`)
	if err != nil {
		return ErrAuditIntegrity
	}
	for rows.Next() {
		var eventID, kind string
		var published, occurred int64
		if err := rows.Scan(&eventID, &published, &occurred, &kind); err != nil || !validPublicID(eventID) || occurred < published || kind != "view" && kind != "download" {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil {
		return ErrAuditIntegrity
	}
	return nil
}

func publicationAuditSchemaValid(record auditRecord) bool {
	event := record.Event
	if event.Action == "publication.block_set" || event.Action == "publication.block_clear" {
		_, idOK := auditPositiveDecimal(event.TargetID)
		after, afterOK := readPublicationBlockAuditState(event.After)
		if !idOK || !afterOK || event.TargetType != "publication_block" || event.Result != "success" || record.ActorUserID == nil || record.AuthMethod != AuthMethodSession {
			return false
		}
		if event.Action == "publication.block_set" {
			_, beforeOK := readPublicationBlockAuditState(event.Before)
			return event.Reason == "publication_blocked" && after.clearedAt == nil && after.clearedBy == nil && (auditExactFields(event.Before) || beforeOK)
		}
		before, beforeOK := readPublicationBlockAuditState(event.Before)
		return beforeOK && before.clearedAt == nil && after.clearedAt != nil && after.clearedBy != nil &&
			auditReasonIn(event.Reason, "publication_block_cleared", "publication_block_cleared_for_publish")
	}
	_, idOK := auditPositiveDecimal(event.TargetID)
	after, afterOK := readPublicationAuditState(event.After)
	restoreSystem := afterOK && after.authority == "restore"
	apiUploadCreate := event.Action == "publication.create" && after.authority == "owner_publish_capability" && record.AuthMethod == AuthMethodAPIToken && record.Metadata.Source == SourceAPI
	if !idOK || !afterOK || event.TargetType != "publication" || event.Result != "success" ||
		(!restoreSystem && (record.ActorUserID == nil || record.AuthMethod != AuthMethodSession && !apiUploadCreate)) ||
		(restoreSystem && (record.ActorUserID != nil || record.AuthMethod != AuthMethodSystem || record.Metadata.Source != SourceCLI || record.Metadata.RequestID != "operator-restore-rebind")) {
		return false
	}
	if event.Action == "publication.create" {
		return event.Reason == "publication_created" && auditExactFields(event.Before) && after.state == PublicationStateActive &&
			(after.authority == "owner_publish_capability" || after.authority == "administrator")
	}
	before, beforeOK := readPublicationAuditState(event.Before)
	return beforeOK && samePublicationAuditImmutable(before, after) && before.binding != after.binding && validPublicationTransition(record, before, after)
}
