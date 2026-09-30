package authn

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"strconv"
	"time"
)

type shareV2AuditState struct {
	binding, targetType                              string
	ownerID, creatorID, targetID, expiresAt, version int64
	createdAt, updatedAt                             int64
	revokedAt, maxDownloads                          *int64
	revocationCause                                  *string
}

type shareV2AuthorityRequest struct {
	eventID  int64
	actorID  *int64
	state    shareV2AuditState
	metadata AuditMetadata
}

func (m *Manager) shareV2ProjectionBinding(value shareV2Projection) string {
	var cause *string
	if value.RevocationCause.Valid {
		cause = &value.RevocationCause.String
	}
	return hex.EncodeToString(keyedHMAC(m.keys.Audit, "share-v2-projection-v1",
		encodeInt64(value.ID), encodeInt64(value.OwnerUserID), encodeInt64(value.CreatorUserID), []byte(value.TargetType),
		encodeNullableInt64(value.ResourceID), encodeNullableInt64(value.FolderID), value.TokenHMAC, []byte(value.KeyID), []byte(value.DisplayName),
		encodeInt64(value.ExpiresAt), encodeNullableInt64(value.RevokedAt), nullableStringBytes(cause), encodeInt64(value.Version),
		encodeInt64(value.CreatedAt), encodeInt64(value.UpdatedAt)))
}

func (m *Manager) shareV2AuditState(value shareV2Projection, maximum sql.NullInt64) map[string]interface{} {
	targetID := value.ResourceID.Int64
	if value.TargetType == ShareV2TargetFolder {
		targetID = value.FolderID.Int64
	}
	var cause interface{}
	if value.RevocationCause.Valid {
		cause = value.RevocationCause.String
	}
	return map[string]interface{}{
		"binding": m.shareV2ProjectionBinding(value), "owner_user_id": value.OwnerUserID, "creator_user_id": value.CreatorUserID,
		"target_type": value.TargetType, "target_id": targetID, "expires_at": value.ExpiresAt,
		"revoked_at": nullableInt64Value(value.RevokedAt), "revocation_cause": cause, "version": value.Version,
		"created_at": value.CreatedAt, "updated_at": value.UpdatedAt, "max_downloads": nullableInt64Value(maximum),
	}
}

func readShareV2AuditState(value map[string]interface{}) (shareV2AuditState, bool) {
	var state shareV2AuditState
	var bindingOK, ownerOK, creatorOK, targetTypeOK, targetIDOK, expiresOK, revokedOK, causeOK, versionOK, createdOK, updatedOK, maximumOK bool
	state.binding, bindingOK = auditStringField(value, "binding")
	state.ownerID, ownerOK = auditIntegerField(value, "owner_user_id")
	state.creatorID, creatorOK = auditIntegerField(value, "creator_user_id")
	state.targetType, targetTypeOK = auditStringField(value, "target_type")
	state.targetID, targetIDOK = auditIntegerField(value, "target_id")
	state.expiresAt, expiresOK = auditIntegerField(value, "expires_at")
	state.revokedAt, revokedOK = auditNullableIntegerField(value, "revoked_at")
	state.revocationCause, causeOK = auditNullableStringField(value, "revocation_cause")
	state.version, versionOK = auditIntegerField(value, "version")
	state.createdAt, createdOK = auditIntegerField(value, "created_at")
	state.updatedAt, updatedOK = auditIntegerField(value, "updated_at")
	state.maxDownloads, maximumOK = auditNullableIntegerField(value, "max_downloads")
	targetOK := state.targetType == ShareV2TargetResource || state.targetType == ShareV2TargetFolder
	lifecycleOK := state.revokedAt == nil && state.revocationCause == nil && state.version == 1 && state.updatedAt == state.createdAt ||
		state.revokedAt != nil && state.revocationCause != nil && validShareRevocationCause(*state.revocationCause) && state.version == 2 && *state.revokedAt >= state.createdAt && state.updatedAt == *state.revokedAt
	return state, auditExactFields(value, "binding", "owner_user_id", "creator_user_id", "target_type", "target_id", "expires_at", "revoked_at", "revocation_cause", "version", "created_at", "updated_at", "max_downloads") &&
		bindingOK && validLowerHex(state.binding, sha256.Size*2) && ownerOK && state.ownerID > 0 && creatorOK && state.creatorID == state.ownerID &&
		targetTypeOK && targetOK && targetIDOK && state.targetID > 0 && expiresOK && createdOK && state.createdAt > 0 && state.expiresAt > state.createdAt &&
		revokedOK && causeOK && versionOK && updatedOK && lifecycleOK && maximumOK && (state.maxDownloads == nil || *state.maxDownloads > 0)
}

func auditNullableStringField(value map[string]interface{}, name string) (*string, bool) {
	raw, ok := value[name]
	if !ok {
		return nil, false
	}
	if raw == nil {
		return nil, true
	}
	parsed, ok := auditStringField(value, name)
	if !ok {
		return nil, false
	}
	return &parsed, true
}

func sameShareV2AuditImmutable(left, right shareV2AuditState) bool {
	return left.ownerID == right.ownerID && left.creatorID == right.creatorID && left.targetType == right.targetType && left.targetID == right.targetID &&
		left.expiresAt == right.expiresAt && left.createdAt == right.createdAt && sameNullableAuditInt(left.maxDownloads, right.maxDownloads)
}

func shareV2AuditSchemaValid(record auditRecord) bool {
	event := record.Event
	if event.Action != "share_v2.create" && event.Action != "share_v2.revoke" {
		return false
	}
	targetID, targetOK := auditPositiveDecimal(event.TargetID)
	after, afterOK := readShareV2AuditState(event.After)
	if !targetOK || !afterOK || event.TargetType != "share_v2" || event.Result != "success" || targetID <= 0 {
		return false
	}
	if event.Action == "share_v2.create" {
		return record.ActorUserID != nil && *record.ActorUserID == after.ownerID && record.AuthMethod == AuthMethodSession && event.Reason == "share_created" && auditExactFields(event.Before) && after.version == 1 && after.revokedAt == nil && after.revocationCause == nil
	}
	before, beforeOK := readShareV2AuditState(event.Before)
	if !beforeOK || !sameShareV2AuditImmutable(before, after) || before.version != 1 || before.revokedAt != nil ||
		after.version != 2 || after.revokedAt == nil || after.revocationCause == nil || before.binding == after.binding || after.updatedAt < before.updatedAt {
		return false
	}
	switch *after.revocationCause {
	case "owner":
		return record.ActorUserID != nil && *record.ActorUserID == after.ownerID && record.AuthMethod == AuthMethodSession && event.Reason == "share_revoked"
	case "account_disable":
		return record.ActorUserID != nil && record.AuthMethod == AuthMethodSession && event.Reason == "share_revoked_account_disabled"
	case "resource_recycle":
		return record.ActorUserID != nil && record.AuthMethod == AuthMethodSession && event.Reason == "share_revoked_resource_recycled" && after.targetType == ShareV2TargetResource
	case "restore":
		return record.ActorUserID == nil && record.AuthMethod == AuthMethodSystem && record.Metadata.Source == SourceCLI && record.Metadata.RequestID == "operator-restore-rebind" && event.Reason == "share_revoked_restore"
	default:
		return false
	}
}

func (m *Manager) appendShareV2AuditTx(ctx context.Context, tx *sql.Tx, now time.Time, actor *validatedActor, metadata AuditMetadata, action, reason string, before, after shareV2Projection, maximum sql.NullInt64) error {
	beforeState := map[string]interface{}{}
	if before.ID != 0 {
		beforeState = m.shareV2AuditState(before, maximum)
	}
	record := auditRecord{AuthMethod: AuthMethodSystem, Metadata: metadata, Event: auditEvent{
		TargetType: "share_v2", TargetID: strconv.FormatInt(after.ID, 10), Action: action, Result: "success", Reason: reason,
		Before: beforeState, After: m.shareV2AuditState(after, maximum),
	}}
	if actor != nil {
		record.ActorUserID, record.AuthMethod = &actor.UserID, actor.Method
	}
	return m.appendAuditTx(ctx, tx, now, record)
}

func (m *Manager) verifyShareV2AuthorityTx(ctx context.Context, tx *sql.Tx) error {
	if err := m.verifyShareAuthorityRowsOnlyTx(ctx, tx); err != nil {
		return err
	}
	if err := m.verifyShareV2LifecycleReplayTx(ctx, tx); err != nil {
		return err
	}
	return m.verifyShareV2DurableRowsTx(ctx, tx)
}

func (m *Manager) verifyShareV2LifecycleReplayTx(ctx context.Context, tx *sql.Tx) error {
	var cutoverEventID int64
	if err := tx.QueryRowContext(ctx, `SELECT cutover_event_id FROM m6_share_authority WHERE id = 1`).Scan(&cutoverEventID); err != nil || cutoverEventID <= 0 {
		return ErrAuditIntegrity
	}
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE target_type = 'share_v2' OR action IN ('share_v2.create', 'share_v2.revoke') ORDER BY event_id`)
	if err != nil {
		return ErrAuditIntegrity
	}
	states := make(map[int64]shareV2AuditState)
	requests := make([]shareV2AuthorityRequest, 0)
	stateRequests := make(map[int64][]int64)
	for rows.Next() {
		eventID, occurred, _, _, record, err := m.verifyStoredAuditEventRowAt(rows)
		shareID, idOK := auditPositiveDecimal(record.Event.TargetID)
		after, afterOK := readShareV2AuditState(record.Event.After)
		systemRestore := record.Event.Action == "share_v2.revoke" && after.revocationCause != nil && *after.revocationCause == "restore"
		if err != nil || eventID <= cutoverEventID || !idOK || !afterOK || occurred != after.updatedAt || record.Event.TargetType != "share_v2" ||
			(record.AuthMethod != AuthMethodSession && !(systemRestore && record.AuthMethod == AuthMethodSystem && record.ActorUserID == nil)) ||
			(!systemRestore && record.ActorUserID == nil) {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		current, exists := states[shareID]
		switch record.Event.Action {
		case "share_v2.create":
			if exists || record.ActorUserID == nil || *record.ActorUserID != after.ownerID || !auditExactFields(record.Event.Before) || after.version != 1 || after.createdAt != occurred {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
		case "share_v2.revoke":
			before, beforeOK := readShareV2AuditState(record.Event.Before)
			if !exists || !beforeOK || before.binding != current.binding || !sameShareV2AuditImmutable(before, current) || !sameShareV2AuditImmutable(before, after) ||
				before.version != 1 || before.revokedAt != nil || after.version != 2 || after.revokedAt == nil || after.revocationCause == nil || before.binding == after.binding {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
		default:
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		states[shareID] = after
		requests = append(requests, shareV2AuthorityRequest{eventID: eventID, actorID: record.ActorUserID, state: after, metadata: record.Metadata})
		if record.ActorUserID != nil {
			stateRequests[eventID] = append(stateRequests[eventID], *record.ActorUserID)
		}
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
		if request.actorID == nil {
			if request.state.revocationCause == nil || *request.state.revocationCause != "restore" || request.metadata.Source != SourceCLI || request.metadata.RequestID != "operator-restore-rebind" {
				return ErrAuditIntegrity
			}
			continue
		}
		actor, ok := userStates[request.eventID][*request.actorID]
		if !ok || !activeAuditUser(actor) {
			return ErrAuditIntegrity
		}
		if request.state.version == 1 || request.state.revocationCause == nil || *request.state.revocationCause == "owner" {
			if *request.actorID != request.state.ownerID {
				return ErrAuditIntegrity
			}
			continue
		}
		if *request.actorID != request.state.ownerID && !activeAuditAdministrator(actor) {
			return ErrAuditIntegrity
		}
		if err := m.verifySystemShareV2RevokeCauseTx(ctx, tx, request); err != nil {
			return err
		}
	}
	rows, err = tx.QueryContext(ctx, `SELECT id, owner_user_id, creator_user_id, target_type, resource_id, folder_id, token_hmac, key_id, sharer_display_name_snapshot, expires_at, revoked_at, revocation_cause, version, created_at, updated_at FROM m6_shares ORDER BY id`)
	if err != nil {
		return ErrAuditIntegrity
	}
	projections := make([]shareV2Projection, 0, len(states))
	for rows.Next() {
		projection, err := scanShareV2Projection(rows)
		if err != nil {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		projections = append(projections, projection)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil || len(projections) != len(states) {
		return ErrAuditIntegrity
	}
	for _, projection := range projections {
		state, ok := states[projection.ID]
		if !ok {
			return ErrAuditIntegrity
		}
		var maximum sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT max_downloads FROM m6_share_download_policies WHERE share_id = ?`, projection.ID).Scan(&maximum); err != nil {
			return ErrAuditIntegrity
		}
		targetID := projection.ResourceID.Int64
		if projection.TargetType == ShareV2TargetFolder {
			targetID = projection.FolderID.Int64
		}
		var projectionCause *string
		if projection.RevocationCause.Valid {
			projectionCause = &projection.RevocationCause.String
		}
		if state.binding != m.shareV2ProjectionBinding(projection) || state.ownerID != projection.OwnerUserID || state.creatorID != projection.CreatorUserID ||
			state.targetType != projection.TargetType || state.targetID != targetID || state.expiresAt != projection.ExpiresAt || state.version != projection.Version ||
			state.createdAt != projection.CreatedAt || state.updatedAt != projection.UpdatedAt || !sameNullableAuditInt(state.revokedAt, nullableAuditInt64(projection.RevokedAt)) ||
			!sameNullableAuditString(state.revocationCause, projectionCause) || !sameNullableAuditInt(state.maxDownloads, nullableAuditInt64(maximum)) {
			return ErrAuditIntegrity
		}
	}
	return nil
}

func (m *Manager) verifySystemShareV2RevokeCauseTx(ctx context.Context, tx *sql.Tx, request shareV2AuthorityRequest) error {
	if request.actorID == nil {
		return ErrAuditIntegrity
	}
	targetType, targetID, action := "user", strconv.FormatInt(request.state.ownerID, 10), "user.disable"
	if request.state.revocationCause != nil && *request.state.revocationCause == "resource_recycle" {
		targetType, targetID, action = "resource", strconv.FormatInt(request.state.targetID, 10), "resource.delete"
	} else if request.state.revocationCause == nil || *request.state.revocationCause != "account_disable" {
		return ErrAuditIntegrity
	}
	row := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE event_id > ? AND target_type = ? AND target_id = ? AND action = ? ORDER BY event_id LIMIT 1`, request.eventID, targetType, targetID, action)
	causeID, occurred, _, _, record, err := m.verifyStoredAuditEventRowAt(row)
	if err != nil || causeID <= request.eventID || occurred != request.state.updatedAt || record.ActorUserID == nil || *record.ActorUserID != *request.actorID ||
		record.AuthMethod != AuthMethodSession || record.Event.Result != "success" || record.Metadata.RequestID != request.metadata.RequestID || record.Metadata.Source != request.metadata.Source {
		return ErrAuditIntegrity
	}
	return nil
}

func sameNullableAuditString(left, right *string) bool {
	return left == nil && right == nil || left != nil && right != nil && *left == *right
}
