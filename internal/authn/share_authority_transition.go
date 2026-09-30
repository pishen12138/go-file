package authn

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"math"
	"time"

	"go-file/internal/migrate"
)

const (
	shareAuthorityContractVersion = int64(1)
	shareAuthorityTarget          = "share_authority"
	shareAuthorityAction          = "share_authority.transition"
	shareAuthorityReason          = "legacy_share_authority_disabled"
	shareAuthorityFreshReason     = "fresh_share_authority_enabled"
	shareAuthorityRequestID       = "legacy-share-authority-transition"
)

type shareAuthoritySchemaState int

const (
	shareAuthoritySchemaAbsent shareAuthoritySchemaState = iota
	shareAuthoritySchemaDirty
	shareAuthoritySchemaClean
)

type shareAuthorityInventory struct {
	shares []shareProjection
	cutoff int64
}

type shareAuthorityProjection struct {
	ContractVersion int64
	LegacyState     string
	V2State         string
	CutoverEventID  int64
	LegacyCutoff    int64
	InventoryDigest string
	Binding         []byte
	UpdatedAt       int64
}

// ShareAuthorityTransitionOperation returns the authenticated callback used by
// migrate's v9-to-v10 Share authority transition.
func (maintenance *Maintenance) ShareAuthorityTransitionOperation(expectedDigest string) migrate.ShareAuthorityOperation {
	return func(ctx context.Context, tx *sql.Tx, seal bool) (string, error) {
		if maintenance == nil || maintenance.manager == nil || tx == nil {
			return "", ErrInvalidOptions
		}
		if err := validateContext(ctx); err != nil {
			return "", err
		}
		if expectedDigest != "" && !validLowerHex(expectedDigest, sha256.Size*2) {
			return "", ErrInvalidInput
		}
		if seal && expectedDigest == "" {
			return "", ErrInvalidInput
		}

		maintenance.mu.Lock()
		defer maintenance.mu.Unlock()
		maintenance.verified = false
		maintenance.restoreStarted = false
		maintenance.generation++
		return maintenance.manager.shareAuthorityTransitionTx(ctx, tx, expectedDigest, seal)
	}
}

func (m *Manager) shareAuthorityTransitionTx(ctx context.Context, tx *sql.Tx, expectedDigest string, seal bool) (string, error) {
	if err := validateContext(ctx); err != nil {
		return "", err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()

	if err := m.lockShareAuthorityTransitionTx(ctx, tx, seal); err != nil {
		return "", err
	}
	if _, err := m.verifyAuditChainStateTx(ctx, tx, false, false, true); err != nil {
		return "", err
	}
	if err := m.verifyLegacyShareProjectionInventoryTx(ctx, tx, true); err != nil {
		return "", err
	}
	inventory, headID, headHash, err := m.readShareAuthorityInventoryTx(ctx, tx)
	if err != nil {
		return "", err
	}
	digest := m.shareAuthorityInventoryDigest(inventory, headID, headHash)
	if expectedDigest != "" && subtle.ConstantTimeCompare([]byte(digest), []byte(expectedDigest)) != 1 {
		return digest, ErrInvalidInput
	}
	if !seal {
		return digest, nil
	}
	if err := ensureEmptyShareAuthorityTablesTx(ctx, tx); err != nil {
		return "", err
	}

	now := m.now()
	if err := m.insertShareAuthorityTx(ctx, tx, now, inventory.cutoff, digest, nil, AuthMethodSystem,
		AuditMetadata{RequestID: shareAuthorityRequestID, Source: SourceCLI}, shareAuthorityReason, headID); err != nil {
		return "", err
	}
	if err := m.verifyShareAuthorityRowsTx(ctx, tx, false); err != nil {
		return "", err
	}
	return digest, nil
}

func (m *Manager) lockShareAuthorityTransitionTx(ctx context.Context, tx *sql.Tx, seal bool) error {
	if !seal {
		return nil
	}
	if err := m.lockContentAuthorityTransitionTx(ctx, tx, true); err != nil {
		return err
	}
	if m.dialect == migrate.SQLite {
		return nil
	}
	queries := []string{
		`SELECT id FROM m5_publications ORDER BY id FOR UPDATE`,
		`SELECT publication_id FROM m5_publication_public_ids ORDER BY public_id FOR UPDATE`,
		`SELECT resource_id FROM m5_publication_heads ORDER BY resource_id FOR UPDATE`,
		`SELECT resource_id FROM m5_publication_blocks ORDER BY resource_id FOR UPDATE`,
		`SELECT publication_id FROM m5_publication_counters ORDER BY publication_id FOR UPDATE`,
		`SELECT publication_id FROM m5_publication_access_events ORDER BY event_id FOR UPDATE`,
		`SELECT id FROM m6_shares ORDER BY id FOR UPDATE`,
		`SELECT share_id FROM m6_share_download_policies ORDER BY share_id FOR UPDATE`,
		`SELECT share_id FROM m6_share_counters ORDER BY share_id FOR UPDATE`,
		`SELECT fencing_token FROM m6_runtime_instances ORDER BY fencing_token FOR UPDATE`,
		`SELECT share_id FROM m6_transfer_attempts ORDER BY id FOR UPDATE`,
		`SELECT share_id FROM m6_share_access_events ORDER BY event_id FOR UPDATE`,
		`SELECT id FROM m6_share_authority ORDER BY id FOR UPDATE`,
	}
	for _, query := range queries {
		rows, err := tx.QueryContext(ctx, query)
		if err != nil {
			return ErrInternal
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil || id <= 0 {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return ErrInternal
		}
		if err := rows.Close(); err != nil {
			return ErrInternal
		}
	}
	return nil
}

func (m *Manager) readShareAuthorityInventoryTx(ctx context.Context, tx *sql.Tx) (shareAuthorityInventory, int64, []byte, error) {
	var headID int64
	var headHash, anchor []byte
	if err := tx.QueryRowContext(ctx, `SELECT last_event_id, last_event_hash, anchor_hmac FROM m1_audit_head WHERE id = 1`).
		Scan(&headID, &headHash, &anchor); err != nil || headID <= 0 || len(headHash) != sha256.Size || len(anchor) != sha256.Size ||
		subtle.ConstantTimeCompare(anchor, m.auditAnchor(headID, headHash)) != 1 {
		return shareAuthorityInventory{}, 0, nil, ErrAuditIntegrity
	}
	inventory, err := readLegacyShareInventoryTx(ctx, tx)
	if err != nil {
		return shareAuthorityInventory{}, 0, nil, err
	}
	return inventory, headID, append([]byte(nil), headHash...), nil
}

func readLegacyShareInventoryTx(ctx context.Context, tx *sql.Tx) (shareAuthorityInventory, error) {
	var count, cutoff int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(MAX(id), 0) FROM m2_resource_shares`).Scan(&count, &cutoff); err != nil || count < 0 || cutoff < 0 {
		return shareAuthorityInventory{}, ErrAuditIntegrity
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, resource_id, creator_user_id, token_hmac, key_id, expires_at, revoked_at, created_at, updated_at FROM m2_resource_shares ORDER BY id`)
	if err != nil {
		return shareAuthorityInventory{}, ErrAuditIntegrity
	}
	defer rows.Close()
	inventory := shareAuthorityInventory{shares: make([]shareProjection, 0), cutoff: cutoff}
	for rows.Next() {
		share, err := scanShareProjection(rows)
		if err != nil {
			return shareAuthorityInventory{}, ErrAuditIntegrity
		}
		inventory.shares = append(inventory.shares, share)
	}
	if err := rows.Err(); err != nil {
		return shareAuthorityInventory{}, ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil || int64(len(inventory.shares)) != count {
		return shareAuthorityInventory{}, ErrAuditIntegrity
	}
	if count == 0 {
		if cutoff != 0 {
			return shareAuthorityInventory{}, ErrAuditIntegrity
		}
	} else if inventory.shares[len(inventory.shares)-1].ID != cutoff {
		return shareAuthorityInventory{}, ErrAuditIntegrity
	}
	return inventory, nil
}

func (m *Manager) shareAuthorityInventoryDigest(inventory shareAuthorityInventory, predecessorID int64, predecessorHash []byte) string {
	parts := make([][]byte, 0, 6+len(inventory.shares)*10)
	parts = append(parts, encodeInt64(predecessorID), predecessorHash, []byte("shares"), encodeInt64(int64(len(inventory.shares))), encodeInt64(inventory.cutoff))
	for _, share := range inventory.shares {
		parts = append(parts,
			encodeInt64(share.ID), encodeInt64(share.ResourceID), encodeInt64(share.CreatorUserID), share.TokenHMAC, []byte(share.KeyID),
			encodeNullableInt64(share.ExpiresAt), encodeNullableInt64(share.RevokedAt), encodeInt64(share.CreatedAt), encodeInt64(share.UpdatedAt),
			m.shareProjectionBinding(share),
		)
	}
	return hex.EncodeToString(keyedHMAC(m.keys.Audit, "p4-share-legacy-inventory-v1", parts...))
}

func (m *Manager) shareAuthorityBinding(authority shareAuthorityProjection) []byte {
	return keyedHMAC(m.keys.Audit, "p4-share-authority-projection-v1",
		encodeInt64(authority.ContractVersion), []byte(authority.LegacyState), []byte(authority.V2State),
		encodeInt64(authority.CutoverEventID), encodeInt64(authority.LegacyCutoff), []byte(authority.InventoryDigest), encodeInt64(authority.UpdatedAt))
}

func (m *Manager) shareAuthorityAuditState(authority shareAuthorityProjection) map[string]interface{} {
	return map[string]interface{}{
		"binding":                hex.EncodeToString(authority.Binding),
		"contract_version":       authority.ContractVersion,
		"inventory_digest":       authority.InventoryDigest,
		"legacy_share_id_cutoff": authority.LegacyCutoff,
		"legacy_state":           authority.LegacyState,
		"updated_at":             authority.UpdatedAt,
		"v2_state":               authority.V2State,
	}
}

func (m *Manager) insertShareAuthorityTx(ctx context.Context, tx *sql.Tx, now time.Time, cutoff int64, digest string, actor *int64, method AuthMethod, metadata AuditMetadata, reason string, predecessorID int64) error {
	nowMicros := now.UnixMicro()
	if now.IsZero() || nowMicros <= 0 || cutoff < 0 || !validLowerHex(digest, sha256.Size*2) || predecessorID <= 0 || predecessorID == math.MaxInt64 {
		return ErrInvalidInput
	}
	var currentHead, predecessorOccurred int64
	if err := tx.QueryRowContext(ctx, `SELECT last_event_id FROM m1_audit_head WHERE id = 1`).Scan(&currentHead); err != nil || currentHead != predecessorID {
		return ErrAuditIntegrity
	}
	if err := tx.QueryRowContext(ctx, `SELECT occurred_at FROM m1_audit_events WHERE event_id = ?`, predecessorID).Scan(&predecessorOccurred); err != nil || predecessorOccurred <= 0 || nowMicros < predecessorOccurred {
		return ErrAuditIntegrity
	}
	authority := shareAuthorityProjection{
		ContractVersion: shareAuthorityContractVersion,
		LegacyState:     "disabled",
		V2State:         "enabled",
		CutoverEventID:  predecessorID + 1,
		LegacyCutoff:    cutoff,
		InventoryDigest: digest,
		UpdatedAt:       nowMicros,
	}
	authority.Binding = m.shareAuthorityBinding(authority)
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{
		ActorUserID: actor,
		AuthMethod:  method,
		Metadata:    metadata,
		Event: auditEvent{
			TargetType: shareAuthorityTarget,
			TargetID:   "1",
			Action:     shareAuthorityAction,
			Result:     "success",
			Reason:     reason,
			Before:     map[string]interface{}{},
			After:      m.shareAuthorityAuditState(authority),
		},
	}); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO m6_share_authority
		(id, contract_version, legacy_m2_state, v2_state, cutover_event_id, legacy_share_id_cutoff, legacy_inventory_digest, projection_binding, updated_at)
		VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?)`, authority.ContractVersion, authority.LegacyState, authority.V2State, authority.CutoverEventID,
		authority.LegacyCutoff, authority.InventoryDigest, authority.Binding, authority.UpdatedAt)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrAuditIntegrity
	}
	return nil
}

func ensureEmptyShareAuthorityTablesTx(ctx context.Context, tx *sql.Tx) error {
	for _, table := range []string{
		"m6_shares", "m6_share_download_policies", "m6_share_counters", "m6_runtime_instances",
		"m6_transfer_attempts", "m6_share_access_events", "m6_share_authority",
	} {
		var count int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&count); err != nil || count != 0 {
			return ErrAuditIntegrity
		}
	}
	return nil
}

func (m *Manager) initializeFreshShareAuthorityTx(ctx context.Context, tx *sql.Tx, now time.Time, userID int64, metadata AuditMetadata) error {
	if userID <= 0 || (metadata.Source != SourceCLI && metadata.Source != SourceWeb) || !validBoundedASCII(metadata.RequestID, maxRequestIDLength) {
		return ErrInvalidInput
	}
	if err := ensureEmptyShareAuthorityTablesTx(ctx, tx); err != nil {
		return err
	}
	if err := m.verifyLegacyShareProjectionInventoryTx(ctx, tx, true); err != nil {
		return err
	}
	inventory, headID, headHash, err := m.readShareAuthorityInventoryTx(ctx, tx)
	if err != nil {
		return err
	}
	if len(inventory.shares) != 0 || inventory.cutoff != 0 {
		return ErrAuditIntegrity
	}
	digest := m.shareAuthorityInventoryDigest(inventory, headID, headHash)
	if err := m.insertShareAuthorityTx(ctx, tx, now, 0, digest, &userID, AuthMethodBootstrap, metadata, shareAuthorityFreshReason, headID); err != nil {
		return err
	}
	return m.verifyShareAuthorityRowsTx(ctx, tx, false)
}

func (m *Manager) verifyShareAuthorityRowsTx(ctx context.Context, tx *sql.Tx, allowPendingRestore bool) error {
	if err := m.verifyShareAuthorityRowsOnlyTx(ctx, tx); err != nil {
		return err
	}
	var headID int64
	var headHash, anchor []byte
	if err := tx.QueryRowContext(ctx, `SELECT last_event_id, last_event_hash, anchor_hmac FROM m1_audit_head WHERE id = 1`).Scan(&headID, &headHash, &anchor); err != nil ||
		headID <= 0 || len(headHash) != sha256.Size || len(anchor) != sha256.Size || subtle.ConstantTimeCompare(anchor, m.auditAnchor(headID, headHash)) != 1 {
		return ErrAuditIntegrity
	}
	if err := m.verifyAuditEventsTx(ctx, tx, headID, headHash, allowPendingRestore, false); err != nil {
		return err
	}
	if err := m.verifyShareV2LifecycleReplayTx(ctx, tx); err != nil {
		return err
	}
	if err := m.verifyShareV2DurableRowsTx(ctx, tx); err != nil {
		return err
	}
	return nil
}

func (m *Manager) verifyShareAuthorityRowsOnlyTx(ctx context.Context, tx *sql.Tx) error {
	var count, id int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m6_share_authority`).Scan(&count); err != nil || count != 1 {
		return ErrAuditIntegrity
	}
	var authority shareAuthorityProjection
	if err := tx.QueryRowContext(ctx, `SELECT id, contract_version, legacy_m2_state, v2_state, cutover_event_id, legacy_share_id_cutoff, legacy_inventory_digest, projection_binding, updated_at FROM m6_share_authority`).
		Scan(&id, &authority.ContractVersion, &authority.LegacyState, &authority.V2State, &authority.CutoverEventID, &authority.LegacyCutoff,
			&authority.InventoryDigest, &authority.Binding, &authority.UpdatedAt); err != nil {
		return ErrAuditIntegrity
	}
	if id != 1 || authority.ContractVersion != shareAuthorityContractVersion || authority.LegacyState != "disabled" || authority.V2State != "enabled" ||
		authority.CutoverEventID <= 1 || authority.LegacyCutoff < 0 || !validLowerHex(authority.InventoryDigest, sha256.Size*2) ||
		len(authority.Binding) != sha256.Size || authority.UpdatedAt <= 0 || subtle.ConstantTimeCompare(authority.Binding, m.shareAuthorityBinding(authority)) != 1 {
		return ErrAuditIntegrity
	}

	row := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE event_id = ?`, authority.CutoverEventID)
	eventID, occurred, previousHash, _, record, err := m.verifyStoredAuditEventRowAt(row)
	if err != nil || eventID != authority.CutoverEventID || occurred != authority.UpdatedAt || len(previousHash) != sha256.Size {
		return ErrAuditIntegrity
	}
	fresh := record.Event.Reason == shareAuthorityFreshReason
	offlineActor := !fresh && record.ActorUserID == nil && record.AuthMethod == AuthMethodSystem && record.Metadata.RequestID == shareAuthorityRequestID && record.Metadata.Source == SourceCLI
	freshActor := fresh && record.ActorUserID != nil && record.AuthMethod == AuthMethodBootstrap &&
		(record.Metadata.Source == SourceCLI || record.Metadata.Source == SourceWeb)
	if (!offlineActor && !freshActor) || record.Event.TargetType != shareAuthorityTarget || record.Event.TargetID != "1" ||
		record.Event.Action != shareAuthorityAction || record.Event.Result != "success" || !auditReasonIn(record.Event.Reason, shareAuthorityReason, shareAuthorityFreshReason) ||
		!auditExactFields(record.Event.Before) || !auditExactFields(record.Event.After, "binding", "contract_version", "inventory_digest", "legacy_share_id_cutoff", "legacy_state", "updated_at", "v2_state") {
		return ErrAuditIntegrity
	}
	binding, bindingOK := auditStringField(record.Event.After, "binding")
	contract, contractOK := auditIntegerField(record.Event.After, "contract_version")
	digest, digestOK := auditStringField(record.Event.After, "inventory_digest")
	cutoff, cutoffOK := auditIntegerField(record.Event.After, "legacy_share_id_cutoff")
	legacy, legacyOK := auditStringField(record.Event.After, "legacy_state")
	updated, updatedOK := auditIntegerField(record.Event.After, "updated_at")
	v2, v2OK := auditStringField(record.Event.After, "v2_state")
	if !bindingOK || binding != hex.EncodeToString(authority.Binding) || !contractOK || contract != authority.ContractVersion ||
		!digestOK || digest != authority.InventoryDigest || !cutoffOK || cutoff != authority.LegacyCutoff || !legacyOK || legacy != authority.LegacyState ||
		!updatedOK || updated != authority.UpdatedAt || !v2OK || v2 != authority.V2State {
		return ErrAuditIntegrity
	}
	var transitions int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE action = ?`, shareAuthorityAction).Scan(&transitions); err != nil || transitions != 1 {
		return ErrAuditIntegrity
	}
	checkpointID := authority.CutoverEventID - 1
	var checkpointHash []byte
	if err := tx.QueryRowContext(ctx, `SELECT event_hash FROM m1_audit_events WHERE event_id = ?`, checkpointID).Scan(&checkpointHash); err != nil ||
		len(checkpointHash) != sha256.Size || subtle.ConstantTimeCompare(checkpointHash, previousHash) != 1 {
		return ErrAuditIntegrity
	}
	if fresh {
		if err := m.verifyFreshShareAuthorityActorTx(ctx, tx, authority.CutoverEventID, record); err != nil {
			return err
		}
	}
	if err := m.verifyLegacyShareProjectionInventoryTx(ctx, tx, false); err != nil {
		return err
	}
	inventory, err := readLegacyShareInventoryTx(ctx, tx)
	if err != nil || inventory.cutoff != authority.LegacyCutoff {
		return ErrAuditIntegrity
	}
	for _, share := range inventory.shares {
		if share.ID > authority.LegacyCutoff {
			return ErrAuditIntegrity
		}
	}
	wantDigest := m.shareAuthorityInventoryDigest(inventory, checkpointID, previousHash)
	if subtle.ConstantTimeCompare([]byte(wantDigest), []byte(authority.InventoryDigest)) != 1 {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) verifyFreshShareAuthorityActorTx(ctx context.Context, tx *sql.Tx, cutoverEventID int64, transition auditRecord) error {
	if transition.ActorUserID == nil {
		return ErrAuditIntegrity
	}
	states, err := m.userAuthorityStatesBeforeTx(ctx, tx, cutoverEventID)
	if err != nil {
		return err
	}
	state, ok := states[*transition.ActorUserID]
	if !ok || !activeAuditAdministrator(state) {
		return ErrAuditIntegrity
	}
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE action = 'install.bootstrap' ORDER BY event_id`)
	if err != nil {
		return ErrAuditIntegrity
	}
	defer rows.Close()
	bootstraps := 0
	for rows.Next() {
		_, _, _, _, record, err := m.verifyStoredAuditEventRowAt(rows)
		if err != nil || record.ActorUserID == nil || *record.ActorUserID != *transition.ActorUserID || record.AuthMethod != AuthMethodBootstrap ||
			record.Metadata.RequestID != transition.Metadata.RequestID || record.Metadata.Source != transition.Metadata.Source {
			return ErrAuditIntegrity
		}
		bootstraps++
	}
	if err := rows.Err(); err != nil || bootstraps != 1 {
		return ErrAuditIntegrity
	}
	return nil
}

func shareSchemaStateTx(ctx context.Context, query rowQueryer) (shareAuthoritySchemaState, error) {
	var dirty int64
	err := query.QueryRowContext(ctx, `SELECT dirty FROM schema_migrations WHERE version = 10`).Scan(&dirty)
	if err == sql.ErrNoRows {
		return shareAuthoritySchemaAbsent, nil
	}
	if err != nil {
		return shareAuthoritySchemaAbsent, ErrAuditIntegrity
	}
	switch dirty {
	case 0:
		return shareAuthoritySchemaClean, nil
	case 1:
		return shareAuthoritySchemaDirty, nil
	default:
		return shareAuthoritySchemaAbsent, ErrAuditIntegrity
	}
}

func (m *Manager) legacyShareAuthorityDisabledTx(ctx context.Context, tx *sql.Tx) (bool, error) {
	state, err := shareSchemaStateTx(ctx, tx)
	if err != nil {
		return false, err
	}
	switch state {
	case shareAuthoritySchemaAbsent:
		return false, nil
	case shareAuthoritySchemaDirty:
		return false, ErrAuditIntegrity
	case shareAuthoritySchemaClean:
		installed, err := shareAuthorityInstalledTx(ctx, tx)
		if err != nil {
			return false, err
		}
		if !installed {
			if err := ensureEmptyShareAuthorityTablesTx(ctx, tx); err != nil {
				return false, err
			}
			return false, nil
		}
		if err := m.verifyShareAuthorityRowsOnlyTx(ctx, tx); err != nil {
			return false, err
		}
		return true, nil
	default:
		return false, ErrAuditIntegrity
	}
}

func shareAuthorityInstalledTx(ctx context.Context, query rowQueryer) (bool, error) {
	var installed sql.NullInt64
	if err := query.QueryRowContext(ctx, `SELECT installed_at FROM m1_install_state WHERE id = 1`).Scan(&installed); err != nil {
		return false, ErrAuditIntegrity
	}
	return installed.Valid, nil
}
