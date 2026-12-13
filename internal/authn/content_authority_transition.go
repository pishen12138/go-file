package authn

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"math"
	"sort"
	"strconv"
	"time"

	"go-file/internal/migrate"
)

const (
	contentAuthorityContractVersion = int64(1)
	contentAuthorityTarget          = "content_authority"
	contentAuthorityAction          = "content_authority.transition"
	contentAuthorityReason          = "legacy_resource_projection_cutover"
	contentAuthorityFreshReason     = "fresh_content_authority_enabled"
	contentAuthorityRequestID       = "content-authority-transition"
)

type contentAuthorityInventory struct {
	users     []int64
	resources []resourceProjection
}

type contentAuthorityProjection struct {
	ContractVersion int64
	LegacyState     string
	V2State         string
	CutoverEventID  int64
	InventoryDigest string
	Binding         []byte
	UpdatedAt       int64
}

type contentAuthorityRootEvent struct {
	eventID, occurred, rootID, ownerID, createdAt, updatedAt int64
	actor                                                    sql.NullInt64
	method, requestID, source, binding                       string
}

type contentAuthorityRoot struct {
	id, ownerID, createdAt, updatedAt int64
}

type contentAuthorityUserCreateEvent struct {
	eventID, occurred int64
	actor             sql.NullInt64
	method            AuthMethod
	requestID         string
	source            Source
}

type contentAuthorityProvisionEvent struct {
	eventID, occurred int64
	actor             sql.NullInt64
	method            AuthMethod
	requestID         string
	source            Source
}

// ContentAuthorityTransitionOperation returns the v8 callback consumed by the
// migration coordinator. The coordinator owns the schema lock and transaction;
// this callback owns the authenticated authority checks and DML.
func (maintenance *Maintenance) ContentAuthorityTransitionOperation(expectedDigest string) migrate.ContentAuthorityOperation {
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
		return maintenance.manager.contentAuthorityTransitionTx(ctx, tx, expectedDigest, seal)
	}
}

func (m *Manager) contentAuthorityTransitionTx(ctx context.Context, tx *sql.Tx, expectedDigest string, seal bool) (string, error) {
	if err := validateContext(ctx); err != nil {
		return "", err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()

	if err := m.lockContentAuthorityTransitionTx(ctx, tx, seal); err != nil {
		return "", err
	}
	if _, err := m.verifyAuditChainStateTx(ctx, tx, false, true, false); err != nil {
		return "", err
	}
	active, err := p1SchemaActiveTx(ctx, tx)
	if err != nil || !active {
		return "", ErrAuditIntegrity
	}
	if err := m.verifyCommittedResourceProjectionTx(ctx, tx); err != nil {
		return "", err
	}
	if err := m.verifyP1AuthorityTx(ctx, tx); err != nil {
		return "", err
	}

	inventory, headID, headHash, err := m.readContentAuthorityInventoryTx(ctx, tx)
	if err != nil {
		return "", err
	}
	digest := m.contentAuthorityInventoryDigest(inventory, headID, headHash)
	if expectedDigest != "" && subtle.ConstantTimeCompare([]byte(digest), []byte(expectedDigest)) != 1 {
		return digest, ErrInvalidInput
	}
	if !seal {
		return digest, nil
	}
	if err := ensureEmptyContentAuthorityTablesTx(ctx, tx); err != nil {
		return "", err
	}

	now := m.now()
	nowMicros := now.UnixMicro()
	if now.IsZero() || nowMicros <= 0 {
		return "", ErrInvalidInput
	}
	var headOccurredAt int64
	if err := tx.QueryRowContext(ctx, `SELECT occurred_at FROM m1_audit_events WHERE event_id = ?`, headID).Scan(&headOccurredAt); err != nil || headOccurredAt <= 0 || nowMicros < headOccurredAt {
		return "", ErrAuditIntegrity
	}
	for _, projection := range inventory.resources {
		if nowMicros < projection.UpdatedAt {
			return "", ErrAuditIntegrity
		}
	}
	roots, err := m.createContentAuthorityRootsTx(ctx, tx, inventory.users, nowMicros)
	if err != nil {
		return "", err
	}
	for _, ownerID := range inventory.users {
		rootID, ok := roots[ownerID]
		if !ok {
			return "", ErrAuditIntegrity
		}
		if err := m.appendContentAuthorityRootAuditTx(ctx, tx, now, rootID, ownerID, auditRecord{
			AuthMethod: AuthMethodSystem,
			Metadata:   AuditMetadata{RequestID: contentAuthorityRequestID, Source: SourceCLI},
		}); err != nil {
			return "", err
		}
	}
	if err := m.createContentAuthorityMappingsTx(ctx, tx, inventory.resources, roots); err != nil {
		return "", err
	}

	var currentHead int64
	if err := tx.QueryRowContext(ctx, `SELECT last_event_id FROM m1_audit_head WHERE id = 1`).Scan(&currentHead); err != nil || currentHead <= 0 || currentHead == math.MaxInt64 {
		return "", ErrAuditIntegrity
	}
	authority := contentAuthorityProjection{
		ContractVersion: contentAuthorityContractVersion,
		LegacyState:     "projection_only",
		V2State:         "enabled",
		CutoverEventID:  currentHead + 1,
		InventoryDigest: digest,
		UpdatedAt:       nowMicros,
	}
	authority.Binding = m.contentAuthorityBinding(authority)
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{
		AuthMethod: AuthMethodSystem,
		Metadata:   AuditMetadata{RequestID: contentAuthorityRequestID, Source: SourceCLI},
		Event: auditEvent{
			TargetType: contentAuthorityTarget,
			TargetID:   "1",
			Action:     contentAuthorityAction,
			Result:     "success",
			Reason:     contentAuthorityReason,
			Before:     map[string]interface{}{},
			After:      m.contentAuthorityAuditState(authority),
		},
	}); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO m4_content_authority
		(id, contract_version, legacy_m2_state, v2_state, cutover_event_id, legacy_inventory_digest, projection_binding, updated_at)
		VALUES (1, ?, ?, ?, ?, ?, ?, ?)`, authority.ContractVersion, authority.LegacyState, authority.V2State,
		authority.CutoverEventID, authority.InventoryDigest, authority.Binding, authority.UpdatedAt); err != nil {
		return "", ErrInternal
	}
	if err := m.verifyContentAuthorityRowsTx(ctx, tx, false); err != nil {
		return "", err
	}
	return digest, nil
}

func (m *Manager) lockContentAuthorityTransitionTx(ctx context.Context, tx *sql.Tx, includeM4 bool) error {
	// The operator's inspection callback runs under the advisory lock and a
	// database-enforced read-only transaction. Row locks are only needed for
	// the sealing phase, which is the phase that mutates authority state.
	if !includeM4 {
		return nil
	}
	if m.dialect == migrate.SQLite {
		return nil
	}
	queries := []string{
		`SELECT id FROM m1_install_state ORDER BY id FOR UPDATE`,
		`SELECT id FROM m1_audit_head ORDER BY id FOR UPDATE`,
		`SELECT event_id FROM m1_audit_events ORDER BY event_id FOR UPDATE`,
		`SELECT id FROM m1_http_listener_control ORDER BY id FOR UPDATE`,
		`SELECT id FROM m1_users ORDER BY id FOR UPDATE`,
		`SELECT id FROM m1_sessions ORDER BY id FOR UPDATE`,
		`SELECT id FROM m1_api_tokens ORDER BY id FOR UPDATE`,
		`SELECT id FROM m1_upload_intakes ORDER BY id FOR UPDATE`,
		`SELECT id FROM m1_quota_reservations ORDER BY id FOR UPDATE`,
		`SELECT id FROM m2_resources ORDER BY id FOR UPDATE`,
		`SELECT id FROM m2_resource_shares ORDER BY id FOR UPDATE`,
		`SELECT resource_id FROM m2_resource_projection_versions ORDER BY resource_id FOR UPDATE`,
		`SELECT id FROM m3_groups ORDER BY id FOR UPDATE`,
		`SELECT user_id FROM m3_user_group_memberships ORDER BY user_id FOR UPDATE`,
		`SELECT user_id FROM m3_user_policy_overrides ORDER BY user_id FOR UPDATE`,
		`SELECT id FROM m3_api_tokens ORDER BY id FOR UPDATE`,
		`SELECT token_id FROM m3_api_token_scopes ORDER BY token_id, scope FOR UPDATE`,
		`SELECT id FROM m3_api_token_authority ORDER BY id FOR UPDATE`,
	}
	if includeM4 {
		queries = append(queries,
			`SELECT id FROM m4_folders ORDER BY id FOR UPDATE`,
			`SELECT id FROM m4_blobs ORDER BY id FOR UPDATE`,
			`SELECT id FROM m4_resources ORDER BY id FOR UPDATE`,
			`SELECT id FROM m4_tags ORDER BY id FOR UPDATE`,
			`SELECT resource_id FROM m4_resource_tags ORDER BY resource_id, tag_id FOR UPDATE`,
			`SELECT id FROM m4_content_authority ORDER BY id FOR UPDATE`,
		)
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

func (m *Manager) readContentAuthorityInventoryTx(ctx context.Context, tx *sql.Tx) (contentAuthorityInventory, int64, []byte, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM m1_users ORDER BY id`)
	if err != nil {
		return contentAuthorityInventory{}, 0, nil, ErrAuditIntegrity
	}
	inventory := contentAuthorityInventory{users: make([]int64, 0)}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil || id <= 0 {
			_ = rows.Close()
			return contentAuthorityInventory{}, 0, nil, ErrAuditIntegrity
		}
		inventory.users = append(inventory.users, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return contentAuthorityInventory{}, 0, nil, ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil {
		return contentAuthorityInventory{}, 0, nil, ErrAuditIntegrity
	}
	if len(inventory.users) == 0 {
		return contentAuthorityInventory{}, 0, nil, ErrAuditIntegrity
	}

	rows, err = tx.QueryContext(ctx, `SELECT id FROM m2_resources ORDER BY id`)
	if err != nil {
		return contentAuthorityInventory{}, 0, nil, ErrAuditIntegrity
	}
	resourceIDs := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil || id <= 0 {
			_ = rows.Close()
			return contentAuthorityInventory{}, 0, nil, ErrAuditIntegrity
		}
		resourceIDs = append(resourceIDs, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return contentAuthorityInventory{}, 0, nil, ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil {
		return contentAuthorityInventory{}, 0, nil, ErrAuditIntegrity
	}
	inventory.resources = make([]resourceProjection, 0, len(resourceIDs))
	for _, id := range resourceIDs {
		projection, err := m.readResourceProjectionTx(ctx, tx, id)
		if err != nil {
			return contentAuthorityInventory{}, 0, nil, err
		}
		inventory.resources = append(inventory.resources, projection)
	}

	var headID int64
	var headHash, anchor []byte
	if err := tx.QueryRowContext(ctx, `SELECT last_event_id, last_event_hash, anchor_hmac FROM m1_audit_head WHERE id = 1`).
		Scan(&headID, &headHash, &anchor); err != nil || headID <= 0 || len(headHash) != sha256.Size || len(anchor) != sha256.Size ||
		subtle.ConstantTimeCompare(anchor, m.auditAnchor(headID, headHash)) != 1 {
		return contentAuthorityInventory{}, 0, nil, ErrAuditIntegrity
	}
	return inventory, headID, append([]byte(nil), headHash...), nil
}

func (m *Manager) contentAuthorityInventoryDigest(inventory contentAuthorityInventory, headID int64, headHash []byte) string {
	parts := make([][]byte, 0, 4+len(inventory.users)+len(inventory.resources)*16)
	parts = append(parts, encodeInt64(headID), headHash, []byte("users"), encodeInt64(int64(len(inventory.users))))
	for _, userID := range inventory.users {
		parts = append(parts, encodeInt64(userID))
	}
	parts = append(parts, []byte("resources"), encodeInt64(int64(len(inventory.resources))))
	for _, projection := range inventory.resources {
		identity := ""
		if projection.ArtifactIdentity.Valid {
			identity = projection.ArtifactIdentity.String
		}
		parts = append(parts,
			encodeInt64(projection.ResourceID),
			m.resourceProjectionBinding(projection),
			encodeInt64(projection.IntakeOwnerID), encodeInt64(projection.OwnerID),
			[]byte(projection.OriginalFilename), []byte(projection.ContentType),
			[]byte(projection.Status), encodeInt64(projection.CreatedAt), encodeInt64(projection.UpdatedAt), encodeNullableInt64(projection.DeletedAt),
			[]byte(projection.StorageKey), []byte(projection.ArtifactID), []byte(identity),
			encodeInt64(projection.ExpectedSize), encodeInt64(projection.ReceivedSize), projection.SHA256,
			[]byte(projection.IntakeStatus), encodeInt64(projection.ArtifactExpected),
		)
	}
	return hex.EncodeToString(keyedHMAC(m.keys.Audit, "content-authority-inventory-v1", parts...))
}

func ensureEmptyContentAuthorityTablesTx(ctx context.Context, tx *sql.Tx) error {
	for _, table := range []string{"m4_folders", "m4_blobs", "m4_resources", "m4_tags", "m4_resource_tags", "m4_content_authority"} {
		var count int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&count); err != nil || count != 0 {
			return ErrAuditIntegrity
		}
	}
	return nil
}

func (m *Manager) createContentAuthorityRootsTx(ctx context.Context, tx *sql.Tx, userIDs []int64, now int64) (map[int64]int64, error) {
	roots := make(map[int64]int64, len(userIDs))
	for _, userID := range userIDs {
		rootID, err := m.createContentAuthorityRootTx(ctx, tx, userID, now)
		if err != nil {
			return nil, err
		}
		roots[userID] = rootID
	}
	return roots, nil
}

func (m *Manager) createContentAuthorityRootTx(ctx context.Context, tx *sql.Tx, userID, now int64) (int64, error) {
	if userID <= 0 || now <= 0 {
		return 0, ErrInvalidInput
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO m4_folders
		(owner_user_id, parent_folder_id, root_owner_user_id, name, active_name, status, created_at, updated_at, recycled_at)
		VALUES (?, NULL, ?, NULL, NULL, 'active', ?, ?, NULL)`, userID, userID, now, now)
	if err != nil {
		return 0, ErrInternal
	}
	rootID, err := result.LastInsertId()
	if err != nil || rootID <= 0 {
		return 0, ErrInternal
	}
	return rootID, nil
}

func (m *Manager) contentAuthorityRootTx(ctx context.Context, tx *sql.Tx, userID int64) (int64, error) {
	return m.readContentAuthorityRootTx(ctx, tx, userID, true)
}

func (m *Manager) readContentAuthorityRootTx(ctx context.Context, tx *sql.Tx, userID int64, lock bool) (int64, error) {
	if userID <= 0 {
		return 0, ErrAuditIntegrity
	}
	query := `SELECT id, owner_user_id, parent_folder_id, root_owner_user_id, name, active_name, status, created_at, updated_at, recycled_at FROM m4_folders WHERE owner_user_id = ? AND parent_folder_id IS NULL ORDER BY id`
	if lock && m.dialect == migrate.MySQL {
		query += ` FOR UPDATE`
	}
	rows, err := tx.QueryContext(ctx, query, userID)
	if err != nil {
		return 0, ErrAuditIntegrity
	}
	defer rows.Close()
	var rootID int64
	count := 0
	for rows.Next() {
		var id, owner, created, updated int64
		var parent, rootOwner, recycled sql.NullInt64
		var name, activeName sql.NullString
		var status string
		if err := rows.Scan(&id, &owner, &parent, &rootOwner, &name, &activeName, &status, &created, &updated, &recycled); err != nil ||
			id <= 0 || owner != userID || parent.Valid || !rootOwner.Valid || rootOwner.Int64 != userID || name.Valid || activeName.Valid || status != "active" ||
			created <= 0 || updated != created || recycled.Valid {
			return 0, ErrAuditIntegrity
		}
		rootID = id
		count++
	}
	if err := rows.Err(); err != nil || count != 1 {
		return 0, ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil {
		return 0, ErrAuditIntegrity
	}
	return rootID, nil
}

func (m *Manager) contentAuthorityRootBinding(rootID, ownerID, createdAt, updatedAt int64) string {
	return hex.EncodeToString(keyedHMAC(m.keys.Audit, "content-authority-root-v1",
		encodeInt64(rootID), encodeInt64(ownerID), encodeInt64(createdAt), encodeInt64(updatedAt)))
}

func (m *Manager) contentAuthorityRootAuditState(rootID, ownerID, createdAt, updatedAt int64) map[string]interface{} {
	return map[string]interface{}{
		"binding":    m.contentAuthorityRootBinding(rootID, ownerID, createdAt, updatedAt),
		"created_at": createdAt, "owner_id": ownerID, "updated_at": updatedAt,
	}
}

func (m *Manager) appendContentAuthorityRootAuditTx(ctx context.Context, tx *sql.Tx, now time.Time, rootID, ownerID int64, recordBase auditRecord) error {
	recordBase.Event = auditEvent{
		TargetType: "folder", TargetID: strconv.FormatInt(rootID, 10), Action: "folder.root.create",
		Result: "success", Reason: "root_folder_created", After: m.contentAuthorityRootAuditState(rootID, ownerID, now.UnixMicro(), now.UnixMicro()),
	}
	return m.appendAuditTx(ctx, tx, now, recordBase)
}

func (m *Manager) initializeFreshContentAuthorityTx(ctx context.Context, tx *sql.Tx, now time.Time, userID int64, metadata AuditMetadata) error {
	if now.IsZero() || now.UnixMicro() <= 0 {
		return ErrInvalidInput
	}
	if err := ensureEmptyContentAuthorityTablesTx(ctx, tx); err != nil {
		return err
	}
	inventory, headID, headHash, err := m.readContentAuthorityInventoryTx(ctx, tx)
	if err != nil {
		return err
	}
	roots, err := m.createContentAuthorityRootsTx(ctx, tx, inventory.users, now.UnixMicro())
	if err != nil {
		return err
	}
	for _, ownerID := range inventory.users {
		rootID, ok := roots[ownerID]
		if !ok {
			return ErrAuditIntegrity
		}
		if err := m.appendContentAuthorityRootAuditTx(ctx, tx, now, rootID, ownerID, auditRecord{
			ActorUserID: &userID, AuthMethod: AuthMethodBootstrap, Metadata: metadata,
		}); err != nil {
			return err
		}
	}
	var currentHead int64
	if err := tx.QueryRowContext(ctx, `SELECT last_event_id FROM m1_audit_head WHERE id = 1`).Scan(&currentHead); err != nil || currentHead <= 0 || currentHead == math.MaxInt64 {
		return ErrAuditIntegrity
	}
	authority := contentAuthorityProjection{
		ContractVersion: contentAuthorityContractVersion, LegacyState: "projection_only", V2State: "enabled",
		CutoverEventID: currentHead + 1, UpdatedAt: now.UnixMicro(),
	}
	authority.InventoryDigest = m.contentAuthorityInventoryDigest(inventory, headID, headHash)
	authority.Binding = m.contentAuthorityBinding(authority)
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{
		ActorUserID: &userID, AuthMethod: AuthMethodBootstrap,
		Metadata: metadata,
		Event: auditEvent{TargetType: contentAuthorityTarget, TargetID: "1", Action: contentAuthorityAction,
			Result: "success", Reason: contentAuthorityFreshReason, Before: map[string]interface{}{}, After: m.contentAuthorityAuditState(authority)},
	}); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO m4_content_authority
		(id, contract_version, legacy_m2_state, v2_state, cutover_event_id, legacy_inventory_digest, projection_binding, updated_at)
		VALUES (1, ?, ?, ?, ?, ?, ?, ?)`, authority.ContractVersion, authority.LegacyState, authority.V2State,
		authority.CutoverEventID, authority.InventoryDigest, authority.Binding, authority.UpdatedAt); err != nil {
		return ErrInternal
	}
	return m.verifyContentAuthorityRowsTx(ctx, tx, false)
}

func (m *Manager) createContentAuthorityMappingsTx(ctx context.Context, tx *sql.Tx, projections []resourceProjection, roots map[int64]int64) error {
	for _, projection := range projections {
		rootID, ok := roots[projection.OwnerID]
		if !ok || rootID <= 0 {
			return ErrAuditIntegrity
		}
		if err := m.insertContentAuthorityMappingTx(ctx, tx, projection, rootID); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) insertContentAuthorityMappingTx(ctx context.Context, tx *sql.Tx, projection resourceProjection, rootID int64) error {
	if rootID <= 0 || !projection.ArtifactIdentity.Valid || len(projection.SHA256) != sha256.Size ||
		validateContentText(projection.OriginalFilename, 1, 1024) != nil || validateContentText(projection.ContentType, 1, 255) != nil {
		return ErrAuditIntegrity
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO m4_blobs
		(id, owner_user_id, source_intake_id, storage_key, artifact_id, artifact_identity, size_bytes, sha256, declared_mime, detected_mime, state, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, NULL, 'accounted', ?)`, projection.ResourceID, projection.OwnerID, projection.ResourceID,
		projection.StorageKey, projection.ArtifactID, projection.ArtifactIdentity.String, projection.ExpectedSize, projection.SHA256, projection.ContentType, projection.CreatedAt); err != nil {
		return ErrInternal
	}
	state := "active"
	var recycled interface{}
	if projection.Status == ResourceStatusDeleted {
		state = "recycled"
		recycled = projection.DeletedAt.Int64
	} else if projection.Status != ResourceStatusActive || projection.DeletedAt.Valid {
		return ErrAuditIntegrity
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO m4_resources
		(id, legacy_m2_resource_id, owner_user_id, folder_id, blob_id, name, title, description, kind, state, created_at, updated_at, recycled_at)
		VALUES (?, ?, ?, ?, ?, ?, '', '', 'file', ?, ?, ?, ?)`, projection.ResourceID, projection.ResourceID, projection.OwnerID, rootID,
		projection.ResourceID, projection.OriginalFilename, state, projection.CreatedAt, projection.UpdatedAt, recycled); err != nil {
		return ErrInternal
	}
	return nil
}

func (m *Manager) verifyContentAuthorityProjectionTx(ctx context.Context, tx *sql.Tx, projection resourceProjection) error {
	active, err := contentSchemaCleanTx(ctx, tx)
	if err != nil {
		return err
	}
	if !active {
		return nil
	}
	if err := verifyContentAuthorityBlobTx(ctx, tx, projection, m); err != nil {
		return err
	}
	content, err := m.readResourceV2ProjectionTx(ctx, tx, projection.ResourceID, projection.OwnerID, false)
	if err != nil || content.BlobID != projection.ResourceID || content.CreatedAt != projection.CreatedAt ||
		projection.Status == ResourceStatusActive && (content.State != "active" || content.RecycledAt.Valid) ||
		projection.Status == ResourceStatusDeleted && (!projection.DeletedAt.Valid || content.State != "recycled" || !content.RecycledAt.Valid || content.RecycledAt.Int64 != projection.DeletedAt.Int64) {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) contentAuthorityBinding(value contentAuthorityProjection) []byte {
	return keyedHMAC(m.keys.Audit, "content-authority-projection-v1",
		encodeInt64(value.ContractVersion), []byte(value.LegacyState), []byte(value.V2State),
		encodeInt64(value.CutoverEventID), []byte(value.InventoryDigest), encodeInt64(value.UpdatedAt))
}

func (m *Manager) contentAuthorityAuditState(value contentAuthorityProjection) map[string]interface{} {
	return map[string]interface{}{
		"binding":          hex.EncodeToString(value.Binding),
		"contract_version": value.ContractVersion,
		"inventory_digest": value.InventoryDigest,
		"legacy_state":     value.LegacyState,
		"updated_at":       value.UpdatedAt,
		"v2_state":         value.V2State,
	}
}

func (m *Manager) verifyContentAuthorityRowsTx(ctx context.Context, tx *sql.Tx, allowPendingRestore bool) error {
	if err := m.verifyContentAuthorityRowsOnlyTx(ctx, tx); err != nil {
		return err
	}
	var headID int64
	var headHash, anchor []byte
	if err := tx.QueryRowContext(ctx, `SELECT last_event_id, last_event_hash, anchor_hmac FROM m1_audit_head WHERE id = 1`).Scan(&headID, &headHash, &anchor); err != nil ||
		headID <= 0 || len(headHash) != sha256.Size || len(anchor) != sha256.Size || subtle.ConstantTimeCompare(anchor, m.auditAnchor(headID, headHash)) != 1 {
		return ErrAuditIntegrity
	}
	return m.verifyAuditEventsTx(ctx, tx, headID, headHash, allowPendingRestore, false)
}

func (m *Manager) verifyContentAuthorityRowsOnlyTx(ctx context.Context, tx *sql.Tx) error {
	var userCount, resourceCount int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_users`).Scan(&userCount); err != nil || userCount <= 0 {
		return ErrAuditIntegrity
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m2_resources`).Scan(&resourceCount); err != nil || resourceCount < 0 {
		return ErrAuditIntegrity
	}
	var folderCount int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m4_folders`).Scan(&folderCount); err != nil || folderCount < userCount {
		return ErrAuditIntegrity
	}
	var blobCount, contentCount int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m4_blobs`).Scan(&blobCount); err != nil {
		return ErrAuditIntegrity
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m4_resources`).Scan(&contentCount); err != nil || contentCount != resourceCount {
		return ErrAuditIntegrity
	}
	derivativeActive, err := derivativeSchemaActiveTx(ctx, tx)
	if err != nil {
		return err
	}
	if derivativeActive {
		var derivativeCount, invalidDerivatives int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM resource_derivatives`).Scan(&derivativeCount); err != nil || blobCount != resourceCount+derivativeCount {
			return ErrAuditIntegrity
		}
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM resource_derivatives d JOIN m4_resources r ON r.id = d.resource_id JOIN m4_blobs b ON b.id = d.blob_id JOIN m1_upload_intakes i ON i.id = b.source_intake_id WHERE b.id <> i.id OR b.owner_user_id <> r.owner_user_id OR i.user_id IS NULL OR i.user_id <> r.owner_user_id OR i.status <> 'staged' OR i.artifact_expected <> '1' OR b.storage_key <> i.storage_key OR b.artifact_id <> i.artifact_id OR b.artifact_identity <> i.artifact_identity OR b.size_bytes <> i.received_size OR b.sha256 <> i.content_sha256 OR b.declared_mime <> 'image/png' OR b.detected_mime <> 'image/png' OR b.state NOT IN ('accounted', 'purged')`).Scan(&invalidDerivatives); err != nil || invalidDerivatives != 0 {
			return ErrAuditIntegrity
		}
		rows, err := tx.QueryContext(ctx, `SELECT d.resource_id, d.blob_id FROM resource_derivatives d JOIN m4_blobs b ON b.id = d.blob_id WHERE b.state = 'purged' ORDER BY d.id`)
		if err != nil {
			return ErrAuditIntegrity
		}
		var purgedDerivatives [][2]int64
		for rows.Next() {
			var resourceID, blobID int64
			if err := rows.Scan(&resourceID, &blobID); err != nil {
				_ = rows.Close()
				return ErrAuditIntegrity
			}
			purgedDerivatives = append(purgedDerivatives, [2]int64{resourceID, blobID})
		}
		if err := rows.Err(); err != nil || rows.Close() != nil {
			return ErrAuditIntegrity
		}
		for _, derivative := range purgedDerivatives {
			if m.verifyTerminalBlobPurgeTx(ctx, tx, derivative[0], derivative[1]) != nil {
				return ErrAuditIntegrity
			}
		}
	} else if blobCount != resourceCount {
		return ErrAuditIntegrity
	}
	roots, err := m.readContentAuthorityRootsTx(ctx, tx, userCount)
	if err != nil {
		return err
	}
	resourceIDs, err := m.readContentAuthorityResourceIDsTx(ctx, tx)
	if err != nil {
		return err
	}
	if int64(len(resourceIDs)) != resourceCount {
		return ErrAuditIntegrity
	}
	for _, resourceID := range resourceIDs {
		projection, err := m.readResourceProjectionTx(ctx, tx, resourceID)
		if err != nil {
			return err
		}
		if _, ok := roots[projection.OwnerID]; !ok {
			return ErrAuditIntegrity
		}
		if err := verifyContentAuthorityBlobTx(ctx, tx, projection, m); err != nil {
			return err
		}
	}
	if err := m.verifyMutableContentProjectionsTx(ctx, tx, roots); err != nil {
		return err
	}

	var authority contentAuthorityProjection
	var storedBinding []byte
	if err := tx.QueryRowContext(ctx, `SELECT contract_version, legacy_m2_state, v2_state, cutover_event_id, legacy_inventory_digest, projection_binding, updated_at FROM m4_content_authority WHERE id = 1`).
		Scan(&authority.ContractVersion, &authority.LegacyState, &authority.V2State, &authority.CutoverEventID, &authority.InventoryDigest, &storedBinding, &authority.UpdatedAt); err != nil {
		return ErrAuditIntegrity
	}
	var authorityCount int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m4_content_authority`).Scan(&authorityCount); err != nil || authorityCount != 1 {
		return ErrAuditIntegrity
	}
	authority.Binding = storedBinding
	if authority.ContractVersion != contentAuthorityContractVersion || authority.LegacyState != "projection_only" || authority.V2State != "enabled" ||
		authority.CutoverEventID <= 0 || !validLowerHex(authority.InventoryDigest, sha256.Size*2) || authority.UpdatedAt <= 0 || len(authority.Binding) != sha256.Size ||
		subtle.ConstantTimeCompare(authority.Binding, m.contentAuthorityBinding(authority)) != 1 {
		return ErrAuditIntegrity
	}
	var event auditRecord
	row := tx.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE event_id = ?`, authority.CutoverEventID)
	eventID, occurred, _, _, stored, err := m.verifyStoredAuditEventRowAt(row)
	if err != nil || eventID != authority.CutoverEventID || occurred != authority.UpdatedAt {
		return ErrAuditIntegrity
	}
	event = stored
	freshAuthority := event.Event.Reason == contentAuthorityFreshReason
	operatorActorOK := !freshAuthority && event.ActorUserID == nil && event.AuthMethod == AuthMethodSystem && event.Metadata.Source == SourceCLI && event.Metadata.RequestID == contentAuthorityRequestID
	freshActorOK := freshAuthority && event.ActorUserID != nil && event.AuthMethod == AuthMethodBootstrap &&
		(event.Metadata.Source == SourceCLI || event.Metadata.Source == SourceWeb || event.Metadata.Source == SourceAPI)
	if (!operatorActorOK && !freshActorOK) || event.Event.TargetType != contentAuthorityTarget || event.Event.TargetID != "1" ||
		event.Event.Action != contentAuthorityAction || event.Event.Result != "success" || !auditReasonIn(event.Event.Reason, contentAuthorityReason, contentAuthorityFreshReason) ||
		!auditExactFields(event.Event.Before) || !auditExactFields(event.Event.After, "binding", "contract_version", "inventory_digest", "legacy_state", "updated_at", "v2_state") {
		return ErrAuditIntegrity
	}
	binding, bindingOK := auditStringField(event.Event.After, "binding")
	contract, contractOK := auditIntegerField(event.Event.After, "contract_version")
	digest, digestOK := auditStringField(event.Event.After, "inventory_digest")
	legacy, legacyOK := auditStringField(event.Event.After, "legacy_state")
	updated, updatedOK := auditIntegerField(event.Event.After, "updated_at")
	v2, v2OK := auditStringField(event.Event.After, "v2_state")
	if !bindingOK || binding != hex.EncodeToString(authority.Binding) || !contractOK || contract != authority.ContractVersion ||
		!digestOK || digest != authority.InventoryDigest || !legacyOK || legacy != authority.LegacyState || !updatedOK || updated != authority.UpdatedAt ||
		!v2OK || v2 != authority.V2State {
		return ErrAuditIntegrity
	}
	if err := m.verifyContentAuthorityTransitionEventCardinalityTx(ctx, tx); err != nil {
		return err
	}
	if authority.CutoverEventID == math.MinInt64 || authority.CutoverEventID-1 <= 0 {
		return ErrAuditIntegrity
	}
	if freshAuthority {
		states, err := m.userAuthorityStatesBeforeTx(ctx, tx, authority.CutoverEventID)
		if err != nil {
			return err
		}
		if state, ok := states[*event.ActorUserID]; !ok || !activeAuditAdministrator(state) {
			return ErrAuditIntegrity
		}
	}
	snapshotHead, err := m.verifyContentAuthorityRootEventsTx(ctx, tx, authority, event)
	if err != nil {
		return ErrAuditIntegrity
	}
	if err := m.verifyContentAuthorityHistoricalInventoryTx(ctx, tx, authority, snapshotHead); err != nil {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) readContentAuthorityRootsTx(ctx context.Context, tx *sql.Tx, expectedUsers int64) (map[int64]contentAuthorityRoot, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, owner_user_id, parent_folder_id, root_owner_user_id, name, active_name, status, created_at, updated_at, recycled_at FROM m4_folders WHERE parent_folder_id IS NULL ORDER BY id`)
	if err != nil {
		return nil, ErrAuditIntegrity
	}
	roots := make(map[int64]contentAuthorityRoot)
	for rows.Next() {
		var id, owner, created, updated int64
		var parent, rootOwner, recycled sql.NullInt64
		var name, activeName sql.NullString
		var status string
		if err := rows.Scan(&id, &owner, &parent, &rootOwner, &name, &activeName, &status, &created, &updated, &recycled); err != nil ||
			id <= 0 || owner <= 0 || parent.Valid || !rootOwner.Valid || rootOwner.Int64 != owner || name.Valid || activeName.Valid || status != "active" ||
			created <= 0 || updated < created || recycled.Valid {
			return nil, ErrAuditIntegrity
		}
		if _, exists := roots[owner]; exists {
			return nil, ErrAuditIntegrity
		}
		roots[owner] = contentAuthorityRoot{id: id, ownerID: owner, createdAt: created, updatedAt: updated}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil {
		return nil, ErrAuditIntegrity
	}
	if expectedUsers >= 0 && int64(len(roots)) != expectedUsers {
		return nil, ErrAuditIntegrity
	}
	userRows, err := tx.QueryContext(ctx, `SELECT id FROM m1_users ORDER BY id`)
	if err != nil {
		return nil, ErrAuditIntegrity
	}
	defer userRows.Close()
	for userRows.Next() {
		var userID int64
		if err := userRows.Scan(&userID); err != nil || userID <= 0 {
			return nil, ErrAuditIntegrity
		}
		if _, ok := roots[userID]; !ok {
			return nil, ErrAuditIntegrity
		}
	}
	if err := userRows.Err(); err != nil {
		return nil, ErrAuditIntegrity
	}
	return roots, nil
}

func (m *Manager) verifyContentAuthorityRootEventsTx(ctx context.Context, tx *sql.Tx, authority contentAuthorityProjection, transition auditRecord) (int64, error) {
	var userCount int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_users`).Scan(&userCount); err != nil || userCount <= 0 {
		return 0, ErrAuditIntegrity
	}
	roots, err := m.readContentAuthorityRootsTx(ctx, tx, userCount)
	if err != nil {
		return 0, err
	}
	boundary, err := legacySealBoundaryTx(ctx, tx)
	if err != nil {
		return 0, err
	}
	var totalRootEvents int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE action = 'folder.root.create'`).Scan(&totalRootEvents); err != nil || totalRootEvents != int64(len(roots)) {
		return 0, ErrAuditIntegrity
	}
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE event_id > ? AND ((target_type = 'user' AND action IN ('install.bootstrap', 'user.authority_seal', 'user.create', 'user.password.change', 'user.password.reset', 'user.password.rehash', 'credentials.revoke', 'user.enable', 'user.disable', 'user.promote', 'user.demote', 'user.password_reset.require', 'user.restore_rebind')) OR (target_type = 'membership' AND action = 'membership.assign') OR (target_type = 'policy_override' AND action = 'policy_override.initialize') OR action = 'folder.root.create') ORDER BY event_id`, boundary.eventID)
	if err != nil {
		return 0, ErrAuditIntegrity
	}
	replay := newUserAuthorityReplay(boundary.eventID != 0, boundary)
	events := make(map[int64]contentAuthorityRootEvent, len(roots))
	userCreates := make(map[int64]contentAuthorityUserCreateEvent)
	membershipAssigns := make(map[int64]contentAuthorityProvisionEvent)
	overrideInitializations := make(map[int64]contentAuthorityProvisionEvent)
	initialRootEvents := make([]int64, 0, len(roots))
	for rows.Next() {
		eventID, occurred, _, _, record, err := m.verifyStoredAuditEventRowAt(rows)
		if err != nil || eventID <= 0 || occurred <= 0 {
			_ = rows.Close()
			return 0, ErrAuditIntegrity
		}
		if record.Event.Action == "membership.assign" || record.Event.Action == "policy_override.initialize" {
			target, ok := auditPositiveDecimal(record.Event.TargetID)
			if !ok {
				_ = rows.Close()
				return 0, ErrAuditIntegrity
			}
			item := contentAuthorityProvisionEvent{eventID: eventID, occurred: occurred, actor: nullableAuditActor(record.ActorUserID), method: record.AuthMethod, requestID: record.Metadata.RequestID, source: record.Metadata.Source}
			destination := membershipAssigns
			if record.Event.Action == "policy_override.initialize" {
				destination = overrideInitializations
			}
			if _, exists := destination[target]; exists {
				_ = rows.Close()
				return 0, ErrAuditIntegrity
			}
			destination[target] = item
			continue
		}
		if record.Event.Action != "folder.root.create" {
			target, ok := auditPositiveDecimal(record.Event.TargetID)
			if !ok || record.Event.TargetType != "user" {
				_ = rows.Close()
				return 0, ErrAuditIntegrity
			}
			if err := replay.apply(m, userAuthorityTransition{eventID: eventID, occurred: occurred, actor: nullableAuditActor(record.ActorUserID), method: record.AuthMethod, target: target, action: record.Event.Action, before: record.Event.Before, after: record.Event.After}); err != nil {
				_ = rows.Close()
				return 0, err
			}
			if record.Event.Action == "user.create" {
				userCreates[target] = contentAuthorityUserCreateEvent{eventID: eventID, occurred: occurred, actor: nullableAuditActor(record.ActorUserID), method: record.AuthMethod, requestID: record.Metadata.RequestID, source: record.Metadata.Source}
			}
			continue
		}
		item, err := readContentAuthorityRootEvent(eventID, occurred, record)
		if err != nil {
			_ = rows.Close()
			return 0, err
		}
		if _, exists := events[item.rootID]; exists {
			_ = rows.Close()
			return 0, ErrAuditIntegrity
		}
		owner, ownerOK := replay.states[item.ownerID]
		if !ownerOK || owner.CreatedAt > item.createdAt || owner.UpdatedAt > item.createdAt {
			_ = rows.Close()
			return 0, ErrAuditIntegrity
		}
		if item.eventID < authority.CutoverEventID {
			initialRootEvents = append(initialRootEvents, item.eventID)
			if item.createdAt != authority.UpdatedAt {
				_ = rows.Close()
				return 0, ErrAuditIntegrity
			}
			if transition.Event.Reason == contentAuthorityFreshReason {
				if AuthMethod(item.method) != AuthMethodBootstrap || !item.actor.Valid || transition.ActorUserID == nil || item.actor.Int64 != *transition.ActorUserID || item.ownerID != item.actor.Int64 ||
					!activeAuditAdministrator(owner) || item.source != string(transition.Metadata.Source) || item.requestID != transition.Metadata.RequestID {
					_ = rows.Close()
					return 0, ErrAuditIntegrity
				}
			} else if AuthMethod(item.method) != AuthMethodSystem || item.actor.Valid || item.source != string(SourceCLI) || item.requestID != contentAuthorityRequestID {
				_ = rows.Close()
				return 0, ErrAuditIntegrity
			}
		} else if item.eventID > authority.CutoverEventID {
			created, ok := userCreates[item.ownerID]
			membership, membershipOK := membershipAssigns[item.ownerID]
			override, overrideOK := overrideInitializations[item.ownerID]
			if !ok || !membershipOK || !overrideOK || created.eventID <= authority.CutoverEventID || membership.eventID != created.eventID+1 ||
				override.eventID != membership.eventID+1 || item.eventID != override.eventID+1 || created.occurred != item.occurred ||
				membership.occurred != item.occurred || override.occurred != item.occurred || created.method != AuthMethodSession ||
				membership.method != created.method || override.method != created.method || !created.actor.Valid || !membership.actor.Valid || !override.actor.Valid || !item.actor.Valid ||
				created.actor.Int64 != item.actor.Int64 || membership.actor.Int64 != item.actor.Int64 || override.actor.Int64 != item.actor.Int64 ||
				item.method != string(created.method) || created.requestID != item.requestID || membership.requestID != item.requestID || override.requestID != item.requestID ||
				created.source != Source(item.source) || membership.source != Source(item.source) || override.source != Source(item.source) {
				_ = rows.Close()
				return 0, ErrAuditIntegrity
			}
			if state, ok := replay.states[item.actor.Int64]; !ok || !activeAuditAdministrator(state) {
				_ = rows.Close()
				return 0, ErrAuditIntegrity
			}
		} else {
			_ = rows.Close()
			return 0, ErrAuditIntegrity
		}
		events[item.rootID] = item
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil || len(events) != len(roots) {
		return 0, ErrAuditIntegrity
	}
	if transition.Event.Reason == contentAuthorityFreshReason {
		if len(initialRootEvents) != 1 || initialRootEvents[0] != authority.CutoverEventID-1 {
			return 0, ErrAuditIntegrity
		}
	} else {
		if len(initialRootEvents) == 0 || initialRootEvents[0] != authority.CutoverEventID-int64(len(initialRootEvents)) {
			return 0, ErrAuditIntegrity
		}
		for index, eventID := range initialRootEvents {
			if eventID != initialRootEvents[0]+int64(index) {
				return 0, ErrAuditIntegrity
			}
		}
	}
	for ownerID, root := range roots {
		item, ok := events[root.id]
		if !ok || item.ownerID != ownerID || root.ownerID != ownerID || root.createdAt != item.createdAt || root.updatedAt != item.updatedAt ||
			item.binding != m.contentAuthorityRootBinding(root.id, ownerID, item.createdAt, item.updatedAt) {
			return 0, ErrAuditIntegrity
		}
	}
	snapshotHead := initialRootEvents[0] - 1
	if snapshotHead <= 0 {
		return 0, ErrAuditIntegrity
	}
	return snapshotHead, nil
}

func (m *Manager) verifyContentAuthorityHistoricalInventoryTx(ctx context.Context, tx *sql.Tx, authority contentAuthorityProjection, snapshotHead int64) error {
	if snapshotHead <= 0 || snapshotHead >= authority.CutoverEventID || snapshotHead == math.MaxInt64 {
		return ErrAuditIntegrity
	}
	var snapshotHash []byte
	if err := tx.QueryRowContext(ctx, `SELECT event_hash FROM m1_audit_events WHERE event_id = ?`, snapshotHead).Scan(&snapshotHash); err != nil || len(snapshotHash) != sha256.Size {
		return ErrAuditIntegrity
	}
	states, err := m.userAuthorityStatesBeforeTx(ctx, tx, snapshotHead+1)
	if err != nil || len(states) == 0 {
		return ErrAuditIntegrity
	}
	inventory := contentAuthorityInventory{users: make([]int64, 0, len(states))}
	for userID := range states {
		inventory.users = append(inventory.users, userID)
	}
	sort.Slice(inventory.users, func(left, right int) bool { return inventory.users[left] < inventory.users[right] })

	resourceIDs, err := m.readContentAuthorityResourceIDsTx(ctx, tx)
	if err != nil {
		return err
	}
	inventory.resources = make([]resourceProjection, 0, len(resourceIDs))
	resourceOwners := make(map[int64]int64, len(resourceIDs))
	for _, resourceID := range resourceIDs {
		projection, err := m.readResourceProjectionTx(ctx, tx, resourceID)
		if err != nil {
			return err
		}
		resourceOwners[resourceID] = projection.OwnerID
	}
	deleteAuthority, err := m.resourceActorAuthoritiesTx(ctx, tx, resourceOwners)
	if err != nil {
		return err
	}
	for _, resourceID := range resourceIDs {
		record, err := m.verifiedResourceRecordModeTx(ctx, tx, resourceID, deleteAuthority)
		if err != nil {
			return err
		}
		projection, err := m.readResourceProjectionTx(ctx, tx, resourceID)
		if err != nil || projection.restoreRecord() != record {
			return ErrAuditIntegrity
		}
		lifecycle, err := m.singleResourceAuthorityEventTx(ctx, tx, "resource", strconv.FormatInt(resourceID, 10), "'resource.create', 'resource.adopt'")
		if err != nil {
			return err
		}
		if lifecycle.eventID > snapshotHead {
			continue
		}
		if _, ok := states[projection.OwnerID]; !ok {
			return ErrAuditIntegrity
		}
		restores, initialIdentity, err := m.resourceAuthorityRestoresTx(ctx, tx, record)
		if err != nil {
			return err
		}
		snapshot := projection
		snapshot.ArtifactIdentity = sql.NullString{String: resourceIdentityAtSnapshot(initialIdentity, restores, snapshotHead), Valid: true}
		snapshot, err = historicalResourceStatusTx(ctx, tx, snapshot, lifecycle, snapshotHead)
		if err != nil {
			return err
		}
		if !validResourceProjection(snapshot) {
			return ErrAuditIntegrity
		}
		inventory.resources = append(inventory.resources, snapshot)
	}
	want := m.contentAuthorityInventoryDigest(inventory, snapshotHead, snapshotHash)
	if subtle.ConstantTimeCompare([]byte(want), []byte(authority.InventoryDigest)) != 1 {
		return ErrAuditIntegrity
	}
	return nil
}

func historicalResourceStatusTx(ctx context.Context, tx *sql.Tx, snapshot resourceProjection, lifecycle resourceAuthorityEvent, snapshotHead int64) (resourceProjection, error) {
	if lifecycle.eventID <= 0 || snapshotHead < lifecycle.eventID {
		return resourceProjection{}, ErrAuditIntegrity
	}
	snapshot.Status = ResourceStatusActive
	snapshot.DeletedAt = sql.NullInt64{}
	snapshot.UpdatedAt = snapshot.CreatedAt
	if lifecycle.record.Event.Action == "resource.adopt" {
		snapshot.UpdatedAt = lifecycle.occurred
	}

	// Rebuild the status at the cutover event, rather than projecting the
	// current status backward. A post-cutover restore must not erase a
	// pre-cutover delete from the historical inventory.
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, action, before_json, after_json FROM m1_audit_events
		WHERE target_type = 'resource' AND target_id = ? AND action IN ('resource.delete', 'resource.restore') AND event_id > ? AND event_id <= ? ORDER BY event_id`,
		strconv.FormatInt(snapshot.ResourceID, 10), lifecycle.eventID, snapshotHead)
	if err != nil {
		return resourceProjection{}, ErrAuditIntegrity
	}
	for rows.Next() {
		var eventID, occurred int64
		var action, beforeJSON, afterJSON string
		if err := rows.Scan(&eventID, &occurred, &action, &beforeJSON, &afterJSON); err != nil || eventID <= lifecycle.eventID || occurred < snapshot.UpdatedAt {
			_ = rows.Close()
			return resourceProjection{}, ErrAuditIntegrity
		}
		var before, after map[string]interface{}
		if decodeCanonicalObject(beforeJSON, &before) != nil || decodeCanonicalObject(afterJSON, &after) != nil ||
			!(auditExactFields(before, "status") && auditExactFields(after, "status") ||
				auditExactFields(before, "binding", "binding_version", "status") && auditExactFields(after, "binding", "binding_version", "status")) {
			_ = rows.Close()
			return resourceProjection{}, ErrAuditIntegrity
		}
		switch action {
		case "resource.delete":
			beforeStatus, beforeOK := auditStringField(before, "status")
			afterStatus, afterOK := auditStringField(after, "status")
			if snapshot.Status != ResourceStatusActive || !beforeOK || beforeStatus != ResourceStatusActive || !afterOK || afterStatus != ResourceStatusDeleted {
				_ = rows.Close()
				return resourceProjection{}, ErrAuditIntegrity
			}
			snapshot.Status = ResourceStatusDeleted
			snapshot.DeletedAt = sql.NullInt64{Int64: occurred, Valid: true}
			snapshot.UpdatedAt = occurred
		case "resource.restore":
			beforeStatus, beforeOK := auditStringField(before, "status")
			afterStatus, afterOK := auditStringField(after, "status")
			if snapshot.Status != ResourceStatusDeleted || !beforeOK || beforeStatus != ResourceStatusDeleted || !afterOK || afterStatus != ResourceStatusActive {
				_ = rows.Close()
				return resourceProjection{}, ErrAuditIntegrity
			}
			snapshot.Status = ResourceStatusActive
			snapshot.DeletedAt = sql.NullInt64{}
			snapshot.UpdatedAt = occurred
		default:
			_ = rows.Close()
			return resourceProjection{}, ErrAuditIntegrity
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return resourceProjection{}, ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil {
		return resourceProjection{}, ErrAuditIntegrity
	}
	return snapshot, nil
}

func resourceIdentityAtSnapshot(initial string, restores []resourceAuthorityRestore, snapshotHead int64) string {
	identity := initial
	for _, restore := range restores {
		if restore.eventID > snapshotHead {
			break
		}
		identity = restore.next
	}
	return identity
}

func nullableAuditActor(actor *int64) sql.NullInt64 {
	if actor == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *actor, Valid: true}
}

func readContentAuthorityRootEvent(eventID, occurred int64, record auditRecord) (contentAuthorityRootEvent, error) {
	var item contentAuthorityRootEvent
	var rootOK bool
	item.eventID, item.occurred, item.actor = eventID, occurred, nullableAuditActor(record.ActorUserID)
	item.method, item.requestID, item.source = string(record.AuthMethod), record.Metadata.RequestID, string(record.Metadata.Source)
	item.rootID, rootOK = auditPositiveDecimal(record.Event.TargetID)
	if !rootOK || record.Event.TargetType != "folder" || record.Event.Result != "success" || record.Event.Reason != "root_folder_created" ||
		!auditExactFields(record.Event.Before) || !auditExactFields(record.Event.After, "binding", "created_at", "owner_id", "updated_at") {
		return item, ErrAuditIntegrity
	}
	var bindingOK, createdOK, ownerOK, updatedOK bool
	item.binding, bindingOK = auditStringField(record.Event.After, "binding")
	item.createdAt, createdOK = auditIntegerField(record.Event.After, "created_at")
	item.ownerID, ownerOK = auditIntegerField(record.Event.After, "owner_id")
	item.updatedAt, updatedOK = auditIntegerField(record.Event.After, "updated_at")
	if !bindingOK || !validLowerHex(item.binding, sha256.Size*2) || !createdOK || !ownerOK || !updatedOK || item.createdAt <= 0 || item.ownerID <= 0 || item.updatedAt != item.createdAt || item.occurred != item.createdAt {
		return item, ErrAuditIntegrity
	}
	return item, nil
}

func (m *Manager) readContentAuthorityResourceIDsTx(ctx context.Context, tx *sql.Tx) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM m2_resources ORDER BY id`)
	if err != nil {
		return nil, ErrAuditIntegrity
	}
	defer rows.Close()
	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil || id <= 0 {
			return nil, ErrAuditIntegrity
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, ErrAuditIntegrity
	}
	return ids, nil
}

func verifyContentAuthorityBlobTx(ctx context.Context, tx *sql.Tx, projection resourceProjection, manager *Manager) error {
	var owner, source, size, created int64
	var storageKey, artifactID, identity, declared, state string
	var checksum []byte
	var detected sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT owner_user_id, source_intake_id, storage_key, artifact_id, artifact_identity, size_bytes, sha256, declared_mime, detected_mime, state, created_at FROM m4_blobs WHERE id = ?`, projection.ResourceID).
		Scan(&owner, &source, &storageKey, &artifactID, &identity, &size, &checksum, &declared, &detected, &state, &created); err != nil {
		return ErrAuditIntegrity
	}
	if owner != projection.OwnerID || source != projection.ResourceID || storageKey != projection.StorageKey || artifactID != projection.ArtifactID ||
		identity != projection.ArtifactIdentity.String || size != projection.ExpectedSize || len(checksum) != sha256.Size || subtle.ConstantTimeCompare(checksum, projection.SHA256) != 1 ||
		declared != projection.ContentType || created != projection.CreatedAt {
		return ErrAuditIntegrity
	}
	metadata, _, err := manager.readIntakeReservationMetadataAudit(ctx, tx, projection.StorageKey, projection.OwnerID, projection.ExpectedSize)
	if err != nil || metadata.Image == nil && detected.Valid || metadata.Image != nil && (!detected.Valid || detected.String != metadata.Image.DetectedMIME || detected.String != declared) {
		return ErrAuditIntegrity
	}
	if state == "purged" {
		return manager.verifyTerminalBlobPurgeTx(ctx, tx, projection.ResourceID, projection.ResourceID)
	}
	if state != "accounted" {
		return ErrAuditIntegrity
	}
	return nil
}

func verifyContentAuthorityBlobBinding(ctx context.Context, query rowQueryer, manager *Manager, resourceID, ownerID, size int64, storageKey, artifactID, identity string, checksum []byte, declaredMIME string) error {
	metadata, _, err := manager.readIntakeReservationMetadataAudit(ctx, query, storageKey, ownerID, size)
	if err != nil {
		return err
	}
	var detected interface{}
	if metadata.Image != nil {
		detected = metadata.Image.DetectedMIME
	}
	var count int64
	if err := query.QueryRowContext(ctx, `SELECT COUNT(*) FROM m4_blobs WHERE id = ? AND owner_user_id = ? AND source_intake_id = ? AND storage_key = ? AND artifact_id = ? AND artifact_identity = ? AND size_bytes = ? AND sha256 = ? AND declared_mime = ? AND ((? IS NULL AND detected_mime IS NULL) OR detected_mime = ?) AND state = 'accounted'`,
		resourceID, ownerID, resourceID, storageKey, artifactID, identity, size, checksum, declaredMIME, detected, detected).Scan(&count); err != nil || count != 1 {
		return ErrAuditIntegrity
	}
	return nil
}

func verifyContentAuthorityResourceBinding(ctx context.Context, query rowQueryer, resourceID int64) error {
	var count int64
	if err := query.QueryRowContext(ctx, `SELECT COUNT(*)
		FROM m4_resources r
		JOIN m2_resources legacy ON legacy.id = r.id
		JOIN m1_upload_intakes intake ON intake.id = r.id
		JOIN m4_folders folder ON folder.id = r.folder_id
		WHERE r.id = ? AND r.legacy_m2_resource_id = r.id AND r.owner_user_id = legacy.owner_id AND r.blob_id = r.id AND
			r.created_at = legacy.created_at AND folder.owner_user_id = legacy.owner_id AND folder.status = 'active' AND folder.recycled_at IS NULL AND
			((legacy.status = 'active' AND legacy.deleted_at IS NULL AND r.state = 'active' AND r.recycled_at IS NULL) OR
			 (legacy.status = 'deleted' AND legacy.deleted_at IS NOT NULL AND r.state = 'recycled' AND r.recycled_at = legacy.deleted_at))`, resourceID).Scan(&count); err != nil || count != 1 {
		return ErrAuditIntegrity
	}
	return nil
}

func updateContentAuthorityBlobIdentityTx(ctx context.Context, tx *sql.Tx, projection resourceProjection, priorIdentity, newIdentity string) error {
	if !projection.ArtifactIdentity.Valid || priorIdentity == "" || !validArtifactIdentity(priorIdentity) || !validArtifactIdentity(newIdentity) {
		return ErrAuditIntegrity
	}
	if priorIdentity == newIdentity {
		return nil
	}
	result, err := tx.ExecContext(ctx, `UPDATE m4_blobs SET artifact_identity = ? WHERE id = ? AND owner_user_id = ? AND source_intake_id = ? AND storage_key = ? AND artifact_id = ? AND artifact_identity = ? AND size_bytes = ? AND sha256 = ? AND declared_mime = ? AND (detected_mime IS NULL OR detected_mime = declared_mime) AND state = 'accounted'`,
		newIdentity, projection.ResourceID, projection.OwnerID, projection.ResourceID, projection.StorageKey, projection.ArtifactID, priorIdentity, projection.ExpectedSize, projection.SHA256, projection.ContentType)
	if err != nil {
		return ErrInternal
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return ErrInternal
	}
	if changed != 1 {
		return ErrAuditIntegrity
	}
	var v13 int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE version = 13 AND dirty = 0`).Scan(&v13); err != nil || v13 < 0 || v13 > 1 {
		return ErrAuditIntegrity
	}
	if v13 == 1 {
		var jobs int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM purge_jobs j JOIN m4_resources r ON r.id = j.resource_id AND r.blob_id = j.blob_id WHERE j.resource_id = ?`, projection.ResourceID).Scan(&jobs); err != nil || jobs < 0 || jobs > 1 {
			return ErrAuditIntegrity
		}
		if jobs == 1 {
			result, err := tx.ExecContext(ctx, `UPDATE purge_jobs SET expected_artifact_identity = ? WHERE resource_id = ? AND blob_id = (SELECT blob_id FROM m4_resources WHERE id = ?) AND state = 'pending' AND claim_id IS NULL AND claim_expires_at IS NULL AND expected_artifact_identity = ?`, newIdentity, projection.ResourceID, projection.ResourceID, priorIdentity)
			if err != nil {
				return ErrInternal
			}
			if changed, err := result.RowsAffected(); err != nil || changed != 1 {
				return ErrAuditIntegrity
			}
		}
	}
	return nil
}

func verifyContentAuthorityResourceTx(ctx context.Context, tx *sql.Tx, projection resourceProjection, rootID int64) error {
	var legacyID, owner, folder, blob, created, updated int64
	var name, title, description, kind, state string
	var recycled sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT legacy_m2_resource_id, owner_user_id, folder_id, blob_id, name, title, description, kind, state, created_at, updated_at, recycled_at FROM m4_resources WHERE id = ?`, projection.ResourceID).
		Scan(&legacyID, &owner, &folder, &blob, &name, &title, &description, &kind, &state, &created, &updated, &recycled); err != nil {
		return ErrAuditIntegrity
	}
	wantState := "active"
	if projection.Status == ResourceStatusDeleted {
		wantState = "recycled"
	}
	if projection.Status != ResourceStatusActive && projection.Status != ResourceStatusDeleted ||
		legacyID != projection.ResourceID || owner != projection.OwnerID || folder != rootID || blob != projection.ResourceID || name != projection.OriginalFilename ||
		title != "" || description != "" || kind != "file" || state != wantState || created != projection.CreatedAt || updated != projection.UpdatedAt {
		return ErrAuditIntegrity
	}
	if projection.Status == ResourceStatusActive {
		if recycled.Valid {
			return ErrAuditIntegrity
		}
	} else if !projection.DeletedAt.Valid || !recycled.Valid || recycled.Int64 != projection.DeletedAt.Int64 {
		return ErrAuditIntegrity
	}
	return nil
}

func (m *Manager) verifyContentAuthorityTransitionEventCardinalityTx(ctx context.Context, tx *sql.Tx) error {
	var count int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE action = ?`, contentAuthorityAction).Scan(&count); err != nil || count != 1 {
		return ErrAuditIntegrity
	}
	return nil
}
