package authn

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"fmt"
	"sort"
	"time"
)

type userAuthorityProjection struct {
	ID            int64
	Username      string
	PasswordHash  []byte
	ResetRequired bool
	Role          string
	Status        string
	AuthVersion   int64
	CreatedAt     int64
	UpdatedAt     int64
}

type userAuditState struct {
	ID            int64
	Username      string
	Password      string
	ResetRequired bool
	Role          string
	Status        string
	AuthVersion   int64
	CreatedAt     int64
	UpdatedAt     int64
	Binding       string
}

type userAuthorityTransition struct {
	eventID  int64
	occurred int64
	actor    sql.NullInt64
	method   AuthMethod
	target   int64
	action   string
	before   map[string]interface{}
	after    map[string]interface{}
}

func (m *Manager) userPasswordBinding(userID int64, passwordHash []byte) string {
	parts := [][]byte{encodeInt64(userID), passwordHash}
	sessionProof := keyedHMAC(m.keys.Sessions, "user-password-projection-v2", parts...)
	tokenProof := keyedHMAC(m.keys.Tokens, "user-password-projection-v2", parts...)
	csrfProof := keyedHMAC(m.keys.CSRF, "user-password-projection-v2", parts...)
	return hex.EncodeToString(keyedHMAC(m.keys.Audit, "user-password-projection-v2", sessionProof, tokenProof, csrfProof))
}

func (m *Manager) userAuthorityBinding(projection userAuthorityProjection) string {
	reset := byte(0)
	if projection.ResetRequired {
		reset = 1
	}
	parts := [][]byte{
		encodeInt64(projection.ID), []byte(projection.Username), projection.PasswordHash, []byte{reset},
		[]byte(projection.Role), []byte(projection.Status), encodeInt64(projection.AuthVersion),
		encodeInt64(projection.CreatedAt), encodeInt64(projection.UpdatedAt),
	}
	sessionProof := keyedHMAC(m.keys.Sessions, "user-authority-projection-v2", parts...)
	tokenProof := keyedHMAC(m.keys.Tokens, "user-authority-projection-v2", parts...)
	csrfProof := keyedHMAC(m.keys.CSRF, "user-authority-projection-v2", parts...)
	return hex.EncodeToString(keyedHMAC(m.keys.Audit, "user-authority-projection-v2", sessionProof, tokenProof, csrfProof))
}

func readUserAuthorityProjection(ctx context.Context, query rowQueryer, userID int64) (userAuthorityProjection, error) {
	var projection userAuthorityProjection
	var reset int64
	err := query.QueryRowContext(ctx, `SELECT id, username, password_hash, reset_required, role, status, auth_version, created_at, updated_at FROM m1_users WHERE id = ?`, userID).
		Scan(&projection.ID, &projection.Username, &projection.PasswordHash, &reset, &projection.Role, &projection.Status, &projection.AuthVersion, &projection.CreatedAt, &projection.UpdatedAt)
	if err != nil || reset != 0 && reset != 1 {
		return userAuthorityProjection{}, ErrAuditIntegrity
	}
	projection.ResetRequired = reset == 1
	if !validUserAuthorityProjection(projection) {
		return userAuthorityProjection{}, ErrAuditIntegrity
	}
	return projection, nil
}

func (m *Manager) readAuthenticatedUserCandidate(ctx context.Context, username string) (User, []byte, int64, error) {
	var projection userAuthorityProjection
	var reset int64
	err := m.db.QueryRowContext(ctx, `SELECT id, username, password_hash, reset_required, role, status, auth_version, created_at, updated_at FROM m1_users WHERE username = ?`, username).
		Scan(&projection.ID, &projection.Username, &projection.PasswordHash, &reset, &projection.Role, &projection.Status, &projection.AuthVersion, &projection.CreatedAt, &projection.UpdatedAt)
	if err == sql.ErrNoRows {
		return User{}, nil, 0, sql.ErrNoRows
	}
	if err != nil || reset != 0 && reset != 1 {
		return User{}, nil, 0, ErrAuditIntegrity
	}
	projection.ResetRequired = reset == 1
	if !validUserAuthorityProjection(projection) {
		return User{}, nil, 0, ErrAuditIntegrity
	}
	row := m.db.QueryRowContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE target_type = 'user' AND target_id = ? ORDER BY event_id DESC LIMIT 1`, fmt.Sprint(projection.ID))
	_, _, _, record, err := m.verifyStoredAuditEventRow(row)
	if err != nil {
		return User{}, nil, 0, ErrAuditIntegrity
	}
	after := record.Event.After
	if record.Event.Action == "install.bootstrap" {
		if _, modern := after["key_set_binding"]; !modern {
			return User{}, nil, 0, ErrAuditIntegrity
		}
		after = make(map[string]interface{}, len(record.Event.After)-1)
		for name, value := range record.Event.After {
			if name != "key_set_binding" {
				after[name] = value
			}
		}
	}
	state, stateOK := readUserAuditState(projection.ID, after)
	if !stateOK || projection.Username != state.Username || projection.ResetRequired != state.ResetRequired || projection.Role != state.Role ||
		projection.Status != state.Status || projection.AuthVersion != state.AuthVersion || projection.CreatedAt != state.CreatedAt || projection.UpdatedAt != state.UpdatedAt ||
		subtle.ConstantTimeCompare([]byte(m.userAuthorityBinding(projection)), []byte(state.Binding)) != 1 ||
		subtle.ConstantTimeCompare([]byte(m.userPasswordBinding(projection.ID, projection.PasswordHash)), []byte(state.Password)) != 1 {
		return User{}, nil, 0, ErrAuditIntegrity
	}
	user := User{
		ID: projection.ID, Username: projection.Username, ResetRequired: projection.ResetRequired, Role: projection.Role, Status: projection.Status,
		AuthVersion: projection.AuthVersion, CreatedAt: time.UnixMicro(projection.CreatedAt).UTC(), UpdatedAt: time.UnixMicro(projection.UpdatedAt).UTC(),
	}
	return user, projection.PasswordHash, reset, nil
}

func validUserAuthorityProjection(projection userAuthorityProjection) bool {
	return projection.ID > 0 && validateUsername(projection.Username) == nil && len(projection.PasswordHash) > 0 && len(projection.PasswordHash) <= 255 &&
		validRole(projection.Role) && validAuditUserStatus(projection.Status) && projection.AuthVersion > 0 &&
		projection.CreatedAt > 0 && projection.UpdatedAt >= projection.CreatedAt
}

func (m *Manager) userAuthorityAuditState(projection userAuthorityProjection) map[string]interface{} {
	return map[string]interface{}{
		"auth_version":     projection.AuthVersion,
		"binding":          m.userAuthorityBinding(projection),
		"created_at":       projection.CreatedAt,
		"verifier_binding": m.userPasswordBinding(projection.ID, projection.PasswordHash),
		"reset_required":   projection.ResetRequired,
		"role":             projection.Role,
		"status":           projection.Status,
		"updated_at":       projection.UpdatedAt,
		"username":         projection.Username,
	}
}

func readUserAuditState(userID int64, value map[string]interface{}) (userAuditState, bool) {
	state := userAuditState{ID: userID}
	var authOK, bindingOK, createdOK, passwordOK, resetOK, roleOK, statusOK, updatedOK, usernameOK bool
	state.AuthVersion, authOK = auditIntegerField(value, "auth_version")
	state.Binding, bindingOK = auditStringField(value, "binding")
	state.CreatedAt, createdOK = auditIntegerField(value, "created_at")
	state.Password, passwordOK = auditStringField(value, "verifier_binding")
	state.ResetRequired, resetOK = auditBoolField(value, "reset_required")
	state.Role, roleOK = auditStringField(value, "role")
	state.Status, statusOK = auditStringField(value, "status")
	state.UpdatedAt, updatedOK = auditIntegerField(value, "updated_at")
	state.Username, usernameOK = auditStringField(value, "username")
	valid := userID > 0 && auditExactFields(value, "auth_version", "binding", "created_at", "reset_required", "role", "status", "updated_at", "username", "verifier_binding") &&
		authOK && state.AuthVersion > 0 && bindingOK && validLowerHex(state.Binding, sha256.Size*2) && createdOK && state.CreatedAt > 0 &&
		passwordOK && validLowerHex(state.Password, sha256.Size*2) &&
		resetOK && roleOK && validRole(state.Role) && statusOK && validAuditUserStatus(state.Status) && updatedOK && state.UpdatedAt >= state.CreatedAt &&
		usernameOK && validateUsername(state.Username) == nil
	return state, valid
}

func sameUserAuditState(left, right userAuditState) bool {
	return left.ID == right.ID && left.Username == right.Username && left.ResetRequired == right.ResetRequired && left.Role == right.Role &&
		left.Status == right.Status && left.AuthVersion == right.AuthVersion && left.CreatedAt == right.CreatedAt && left.UpdatedAt == right.UpdatedAt &&
		subtle.ConstantTimeCompare([]byte(left.Binding), []byte(right.Binding)) == 1 && subtle.ConstantTimeCompare([]byte(left.Password), []byte(right.Password)) == 1
}

func activeAuditUser(state userAuditState) bool {
	return state.ID > 0 && state.Status == UserStatusActive && !state.ResetRequired
}

func activeAuditAdministrator(state userAuditState) bool {
	return activeAuditUser(state) && state.Role == RoleAdmin
}

func (m *Manager) verifyResourceDeleteActorAuthorityTx(ctx context.Context, tx *sql.Tx, eventID, ownerID int64, record auditRecord) error {
	return m.verifyResourceLifecycleActorAuthorityTx(ctx, tx, eventID, ownerID, record, nil)
}

func (m *Manager) verifyResourceDeleteActorAuthorityModeTx(ctx context.Context, tx *sql.Tx, eventID, ownerID int64, record auditRecord, authorized map[int64]bool) error {
	return m.verifyResourceLifecycleActorAuthorityTx(ctx, tx, eventID, ownerID, record, authorized)
}

func (m *Manager) verifyResourceLifecycleActorAuthorityTx(ctx context.Context, tx *sql.Tx, eventID, ownerID int64, record auditRecord, authorized map[int64]bool) error {
	if eventID <= 0 || ownerID <= 0 || record.ActorUserID == nil || record.AuthMethod != AuthMethodSession {
		return ErrAuditIntegrity
	}
	if authorized != nil {
		if !authorized[eventID] {
			return ErrAuditIntegrity
		}
		return nil
	}
	states, err := m.userAuthorityStatesBeforeTx(ctx, tx, eventID)
	if err != nil {
		return err
	}
	actor, ok := states[*record.ActorUserID]
	if !ok || !activeAuditUser(actor) || actor.ID != ownerID && !activeAuditAdministrator(actor) {
		return ErrAuditIntegrity
	}
	return nil
}

// Replay user history once per segment, still checking the actor at each mutation.
func (m *Manager) lifecycleAuthoritiesTx(ctx context.Context, tx *sql.Tx, events []resourceLifecycleAuditEvent, ownerID, boundary int64) (map[int64]bool, error) {
	requests := make(map[int64][]int64)
	for _, item := range events {
		action := item.record.Event.Action
		if item.id <= boundary || action != "resource.delete" && action != "resource.restore" {
			continue
		}
		if item.record.ActorUserID == nil || item.record.AuthMethod != AuthMethodSession {
			return nil, ErrAuditIntegrity
		}
		requests[item.id] = []int64{*item.record.ActorUserID}
	}
	states, err := m.userAuthorityStatesAtEventsTx(ctx, tx, requests)
	if err != nil {
		return nil, err
	}
	authorized := make(map[int64]bool, len(requests))
	for id, ids := range requests {
		actor, ok := states[id][ids[0]]
		if !ok || !activeAuditUser(actor) || actor.ID != ownerID && !activeAuditAdministrator(actor) {
			return nil, ErrAuditIntegrity
		}
		authorized[id] = true
	}
	return authorized, nil
}

func (m *Manager) resourceActorAuthoritiesTx(ctx context.Context, tx *sql.Tx, owners map[int64]int64) (map[int64]bool, error) {
	if len(owners) == 0 {
		return map[int64]bool{}, nil
	}
	p1Active, err := p1SchemaActiveTx(ctx, tx)
	if err != nil {
		return nil, err
	}
	var p1Cutover int64
	if p1Active {
		if err := tx.QueryRowContext(ctx, `SELECT cutover_event_id FROM m3_api_token_authority WHERE id = 1`).Scan(&p1Cutover); err != nil || p1Cutover <= 0 {
			return nil, ErrAuditIntegrity
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE target_type = 'resource' AND action IN ('resource.create', 'resource.delete', 'resource.restore') ORDER BY event_id`)
	if err != nil {
		return nil, ErrAuditIntegrity
	}
	defer rows.Close()
	type request struct {
		eventID, actorID, ownerID int64
		action                    string
	}
	requests := make([]request, 0)
	stateRequests := make(map[int64][]int64)
	seenCreates := make(map[int64]bool)
	for rows.Next() {
		eventID, _, _, _, record, err := m.verifyStoredAuditEventRowAt(rows)
		if err != nil || eventID <= 0 || record.ActorUserID == nil {
			return nil, ErrAuditIntegrity
		}
		resourceID, ok := auditPositiveDecimal(record.Event.TargetID)
		ownerID, exists := owners[resourceID]
		if !ok || !exists || ownerID <= 0 {
			return nil, ErrAuditIntegrity
		}
		switch record.Event.Action {
		case "resource.create":
			if seenCreates[resourceID] || *record.ActorUserID != ownerID {
				return nil, ErrAuditIntegrity
			}
			seenCreates[resourceID] = true
			if !p1Active || eventID <= p1Cutover {
				continue
			}
		case "resource.delete":
		case "resource.restore":
		default:
			return nil, ErrAuditIntegrity
		}
		if record.AuthMethod != AuthMethodSession {
			return nil, ErrAuditIntegrity
		}
		request := request{eventID: eventID, actorID: *record.ActorUserID, ownerID: ownerID, action: record.Event.Action}
		requests = append(requests, request)
		stateRequests[eventID] = append(stateRequests[eventID], request.actorID)
	}
	if err := rows.Err(); err != nil {
		return nil, ErrAuditIntegrity
	}
	states, err := m.userAuthorityStatesAtEventsTx(ctx, tx, stateRequests)
	if err != nil {
		return nil, err
	}
	// The map is used only after the user history has been replayed. Keep both
	// lifecycle mutations in it; restore has the same owner/admin authority as
	// delete, but is not an offline artifact rebind.
	deleteAuthority := make(map[int64]bool)
	for _, request := range requests {
		state, ok := states[request.eventID][request.actorID]
		if !ok || !activeAuditUser(state) || request.action == "resource.create" && request.actorID != request.ownerID ||
			(request.action == "resource.delete" || request.action == "resource.restore") && request.actorID != request.ownerID && !activeAuditAdministrator(state) {
			return nil, ErrAuditIntegrity
		}
		if request.action == "resource.delete" || request.action == "resource.restore" {
			deleteAuthority[request.eventID] = true
		}
	}
	return deleteAuthority, nil
}

// userAuthorityStatesBeforeTx replays the authenticated user authority
// baseline and all mutations preceding an event. A pre-seal legacy account
// projection is deliberately not treated as audited authority.
func (m *Manager) userAuthorityStatesBeforeTx(ctx context.Context, tx *sql.Tx, beforeEventID int64) (map[int64]userAuditState, error) {
	if beforeEventID <= 0 {
		return nil, ErrAuditIntegrity
	}
	boundary, err := legacySealBoundaryTx(ctx, tx)
	if err != nil {
		return nil, err
	}
	startEventID := int64(0)
	actions := "'install.bootstrap', 'user.create', 'user.password.change', 'user.password.reset', 'user.password.rehash', 'credentials.revoke', 'user.enable', 'user.disable', 'user.promote', 'user.demote', 'user.password_reset.require', 'user.restore_rebind'"
	if boundary.eventID != 0 && beforeEventID > boundary.eventID {
		startEventID = boundary.eventID
		actions = "'user.authority_seal', 'user.create', 'user.password.change', 'user.password.reset', 'user.password.rehash', 'credentials.revoke', 'user.enable', 'user.disable', 'user.promote', 'user.demote', 'user.password_reset.require', 'user.restore_rebind'"
	}
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE event_id > ? AND event_id < ? AND target_type = 'user' AND action IN (`+actions+`) ORDER BY event_id`, startEventID, beforeEventID)
	if err != nil {
		return nil, ErrAuditIntegrity
	}
	defer rows.Close()
	replay := newUserAuthorityReplay(startEventID != 0, boundary)
	for rows.Next() {
		eventID, occurred, _, _, record, err := m.verifyStoredAuditEventRowAt(rows)
		if err != nil {
			return nil, ErrAuditIntegrity
		}
		target, ok := auditPositiveDecimal(record.Event.TargetID)
		if !ok || eventID <= 0 || occurred <= 0 {
			return nil, ErrAuditIntegrity
		}
		item := userAuthorityTransition{eventID: eventID, occurred: occurred, method: record.AuthMethod, target: target,
			action: record.Event.Action, before: record.Event.Before, after: record.Event.After}
		if record.ActorUserID != nil {
			item.actor = sql.NullInt64{Int64: *record.ActorUserID, Valid: true}
		}
		if err := replay.apply(m, item); err != nil {
			return nil, err
		}
	}
	if err := rows.Err(); err != nil || !replay.bootstrapSeen {
		return nil, ErrAuditIntegrity
	}
	return replay.states, nil
}

func (m *Manager) userAuthorityStatesAtEventsTx(ctx context.Context, tx *sql.Tx, requests map[int64][]int64) (map[int64]map[int64]userAuditState, error) {
	results := make(map[int64]map[int64]userAuditState, len(requests))
	if len(requests) == 0 {
		return results, nil
	}
	boundary, err := legacySealBoundaryTx(ctx, tx)
	if err != nil {
		return nil, err
	}
	segments := [2][]int64{}
	for eventID := range requests {
		if eventID <= 0 {
			return nil, ErrAuditIntegrity
		}
		segment := 0
		if boundary.eventID != 0 && eventID > boundary.eventID {
			segment = 1
		}
		segments[segment] = append(segments[segment], eventID)
	}
	for segment, eventIDs := range segments {
		if len(eventIDs) == 0 {
			continue
		}
		sort.Slice(eventIDs, func(left, right int) bool { return eventIDs[left] < eventIDs[right] })
		startEventID := int64(0)
		actions := "'install.bootstrap', 'user.create', 'user.password.change', 'user.password.reset', 'user.password.rehash', 'credentials.revoke', 'user.enable', 'user.disable', 'user.promote', 'user.demote', 'user.password_reset.require', 'user.restore_rebind'"
		if segment == 1 {
			startEventID = boundary.eventID
			actions = "'user.authority_seal', 'user.create', 'user.password.change', 'user.password.reset', 'user.password.rehash', 'credentials.revoke', 'user.enable', 'user.disable', 'user.promote', 'user.demote', 'user.password_reset.require', 'user.restore_rebind'"
		}
		rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events WHERE event_id > ? AND event_id < ? AND target_type = 'user' AND action IN (`+actions+`) ORDER BY event_id`, startEventID, eventIDs[len(eventIDs)-1])
		if err != nil {
			return nil, ErrAuditIntegrity
		}
		replay := newUserAuthorityReplay(startEventID != 0, boundary)
		requestIndex := 0
		capture := func(beforeEventID int64) error {
			captured := make(map[int64]userAuditState, len(requests[beforeEventID]))
			for _, userID := range requests[beforeEventID] {
				if userID <= 0 {
					return ErrAuditIntegrity
				}
				state, ok := replay.states[userID]
				if ok {
					captured[userID] = state
				}
			}
			results[beforeEventID] = captured
			return nil
		}
		for rows.Next() {
			eventID, occurred, _, _, record, err := m.verifyStoredAuditEventRowAt(rows)
			if err != nil {
				_ = rows.Close()
				return nil, ErrAuditIntegrity
			}
			for requestIndex < len(eventIDs) && eventIDs[requestIndex] <= eventID {
				if err := capture(eventIDs[requestIndex]); err != nil {
					_ = rows.Close()
					return nil, err
				}
				requestIndex++
			}
			target, ok := auditPositiveDecimal(record.Event.TargetID)
			if !ok || eventID <= 0 || occurred <= 0 || replay.apply(m, userAuthorityTransition{
				eventID: eventID, occurred: occurred, actor: nullableAuditActor(record.ActorUserID), method: record.AuthMethod,
				target: target, action: record.Event.Action, before: record.Event.Before, after: record.Event.After,
			}) != nil {
				_ = rows.Close()
				return nil, ErrAuditIntegrity
			}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, ErrAuditIntegrity
		}
		if err := rows.Close(); err != nil {
			return nil, ErrAuditIntegrity
		}
		for requestIndex < len(eventIDs) {
			if err := capture(eventIDs[requestIndex]); err != nil {
				return nil, err
			}
			requestIndex++
		}
		if !replay.bootstrapSeen {
			return nil, ErrAuditIntegrity
		}
	}
	return results, nil
}

type userAuthorityReplay struct {
	states              map[int64]userAuditState
	boundary            legacySealBoundary
	bootstrapSeen       bool
	loginAdministrators int
}

func newUserAuthorityReplay(bootstrapSeen bool, boundary legacySealBoundary) *userAuthorityReplay {
	return &userAuthorityReplay{states: make(map[int64]userAuditState), boundary: boundary, bootstrapSeen: bootstrapSeen}
}

func (replay *userAuthorityReplay) apply(m *Manager, item userAuthorityTransition) error {
	current, exists := replay.states[item.target]
	afterState := item.after
	if item.action == "install.bootstrap" {
		if !auditExactFields(item.after, "auth_version", "binding", "created_at", "key_set_binding", "reset_required", "role", "status", "updated_at", "username", "verifier_binding") {
			return ErrAuditIntegrity
		}
		afterState = make(map[string]interface{}, len(item.after)-1)
		for name, value := range item.after {
			if name != "key_set_binding" {
				afterState[name] = value
			}
		}
	}
	next, nextOK := readUserAuditState(item.target, afterState)
	if !nextOK || next.UpdatedAt != item.occurred {
		return ErrAuditIntegrity
	}
	switch item.action {
	case "user.authority_seal":
		if replay.boundary.eventID == 0 || exists || item.actor.Valid || item.method != AuthMethodSystem || !auditExactFields(item.before) ||
			item.target == replay.boundary.recoveryUser && (next.Role != RoleAdmin || next.Status != UserStatusActive || next.ResetRequired) ||
			item.target != replay.boundary.recoveryUser && (next.Role != RoleUser || !next.ResetRequired) {
			return ErrAuditIntegrity
		}
	case "install.bootstrap":
		if replay.bootstrapSeen || exists || !item.actor.Valid || item.actor.Int64 != item.target || item.method != AuthMethodBootstrap ||
			!auditExactFields(item.before) || next.Role != RoleAdmin || next.Status != UserStatusActive || next.ResetRequired || next.AuthVersion != 1 ||
			next.CreatedAt != item.occurred || next.UpdatedAt != next.CreatedAt {
			return ErrAuditIntegrity
		}
		replay.bootstrapSeen = true
	case "user.create":
		if !replay.bootstrapSeen || exists || !validUserAuthorityCreation(replay.states, item, next) {
			return ErrAuditIntegrity
		}
	default:
		if !replay.bootstrapSeen || !exists || !validUserAuthorityMutation(replay.states, item, current, next) {
			return ErrAuditIntegrity
		}
	}
	if exists && activeAuditAdministrator(current) {
		replay.loginAdministrators--
	}
	if activeAuditAdministrator(next) {
		replay.loginAdministrators++
	}
	if replay.loginAdministrators < 1 {
		return ErrAuditIntegrity
	}
	replay.states[item.target] = next
	return nil
}

func validUserAuthorityCreation(states map[int64]userAuditState, item userAuthorityTransition, next userAuditState) bool {
	return item.actor.Valid && item.method == AuthMethodSession && auditExactFields(item.before) &&
		next.Role == RoleUser && next.Status == UserStatusActive && !next.ResetRequired && next.AuthVersion == 1 &&
		next.CreatedAt == item.occurred && next.UpdatedAt == next.CreatedAt && activeAuditAdministrator(states[item.actor.Int64])
}

func validUserAuthorityMutation(states map[int64]userAuditState, item userAuthorityTransition, current, next userAuditState) bool {
	previous, previousOK := readUserAuditState(item.target, item.before)
	if !previousOK || !sameUserAuditState(current, previous) || (item.action != "user.restore_rebind" && !item.actor.Valid) || next.ID != current.ID ||
		next.Username != current.Username || next.CreatedAt != current.CreatedAt || next.UpdatedAt < current.UpdatedAt {
		return false
	}
	actorState, actorOK := states[item.actor.Int64]
	switch item.action {
	case "user.restore_rebind":
		return !item.actor.Valid && item.method == AuthMethodSystem && next.Role == current.Role && next.Status == current.Status &&
			next.AuthVersion == current.AuthVersion+1 && next.Password != current.Password
	case "user.password.change":
		return item.method == AuthMethodSession && item.actor.Int64 == item.target && current.Status == UserStatusActive && !current.ResetRequired &&
			next.Role == current.Role && next.Status == current.Status && !next.ResetRequired && next.AuthVersion == current.AuthVersion+1 && next.Password != current.Password
	case "user.password.reset":
		return item.method == AuthMethodSession && actorOK && activeAuditAdministrator(actorState) && next.Role == current.Role && next.Status == current.Status &&
			!next.ResetRequired && next.AuthVersion == current.AuthVersion+1 && next.Password != current.Password
	case "user.password.rehash":
		return item.method == AuthMethodPassword && item.actor.Int64 == item.target && current.Status == UserStatusActive && !current.ResetRequired &&
			next.Role == current.Role && next.Status == current.Status && next.ResetRequired == current.ResetRequired &&
			next.AuthVersion == current.AuthVersion && next.Password != current.Password
	case "credentials.revoke":
		return item.method == AuthMethodSession && actorOK && activeAuditUser(actorState) && (item.actor.Int64 == item.target || activeAuditAdministrator(actorState)) &&
			next.Role == current.Role && next.Status == current.Status && next.ResetRequired == current.ResetRequired && next.AuthVersion == current.AuthVersion+1 && next.Password == current.Password
	case "user.enable":
		return item.method == AuthMethodSession && actorOK && activeAuditAdministrator(actorState) && current.Status == UserStatusDisabled &&
			next.Status == UserStatusActive && next.Role == current.Role && next.ResetRequired == current.ResetRequired && next.AuthVersion == current.AuthVersion+1 && next.Password == current.Password
	case "user.disable":
		return item.method == AuthMethodSession && actorOK && activeAuditAdministrator(actorState) && current.Status != UserStatusDisabled &&
			next.Status == UserStatusDisabled && next.Role == current.Role && next.ResetRequired == current.ResetRequired && next.AuthVersion == current.AuthVersion+1 && next.Password == current.Password
	case "user.promote":
		return item.method == AuthMethodSession && actorOK && activeAuditAdministrator(actorState) && current.Role == RoleUser && next.Role == RoleAdmin &&
			next.Status == current.Status && next.ResetRequired == current.ResetRequired && next.AuthVersion == current.AuthVersion+1 && next.Password == current.Password
	case "user.demote":
		return item.method == AuthMethodSession && actorOK && activeAuditAdministrator(actorState) && current.Role == RoleAdmin && next.Role == RoleUser &&
			next.Status == current.Status && next.ResetRequired == current.ResetRequired && next.AuthVersion == current.AuthVersion+1 && next.Password == current.Password
	case "user.password_reset.require":
		return item.method == AuthMethodSession && actorOK && activeAuditAdministrator(actorState) && !current.ResetRequired && next.ResetRequired &&
			next.Role == current.Role && next.Status == current.Status && next.AuthVersion == current.AuthVersion+1 && next.Password == current.Password
	default:
		return false
	}
}

func (m *Manager) verifyUserAuthorityProjectionsTx(ctx context.Context, tx *sql.Tx) error {
	boundary, err := legacySealBoundaryTx(ctx, tx)
	if err != nil {
		return err
	}
	actions := "'install.bootstrap', 'user.create', 'user.password.change', 'user.password.reset', 'user.password.rehash', 'credentials.revoke', 'user.enable', 'user.disable', 'user.promote', 'user.demote', 'user.password_reset.require', 'user.restore_rebind'"
	if boundary.eventID != 0 {
		actions = "'user.authority_seal', 'user.create', 'user.password.change', 'user.password.reset', 'user.password.rehash', 'credentials.revoke', 'user.enable', 'user.disable', 'user.promote', 'user.demote', 'user.password_reset.require', 'user.restore_rebind'"
	}
	rows, err := tx.QueryContext(ctx, `SELECT event_id, occurred_at, actor_user_id, auth_method, target_id, action, before_json, after_json FROM m1_audit_events WHERE event_id > ? AND target_type = 'user' AND action IN (`+actions+`) ORDER BY event_id`, boundary.eventID)
	if err != nil {
		return ErrAuditIntegrity
	}
	transitions := make([]userAuthorityTransition, 0)
	for rows.Next() {
		var item userAuthorityTransition
		var method, targetID, beforeJSON, afterJSON string
		if err := rows.Scan(&item.eventID, &item.occurred, &item.actor, &method, &targetID, &item.action, &beforeJSON, &afterJSON); err != nil {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		target, ok := auditPositiveDecimal(targetID)
		if !ok || item.eventID <= 0 || item.occurred <= 0 || decodeCanonicalObject(beforeJSON, &item.before) != nil || decodeCanonicalObject(afterJSON, &item.after) != nil {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		item.target = target
		item.method = AuthMethod(method)
		transitions = append(transitions, item)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil {
		return ErrAuditIntegrity
	}

	states := make(map[int64]userAuditState)
	bootstrapSeen := boundary.eventID != 0
	loginAdministrators := 0
	for _, item := range transitions {
		current, exists := states[item.target]
		afterState := item.after
		if item.action == "install.bootstrap" {
			if !auditExactFields(item.after, "auth_version", "binding", "created_at", "key_set_binding", "reset_required", "role", "status", "updated_at", "username", "verifier_binding") {
				return ErrAuditIntegrity
			}
			afterState = make(map[string]interface{}, len(item.after)-1)
			for name, value := range item.after {
				if name != "key_set_binding" {
					afterState[name] = value
				}
			}
		}
		next, nextOK := readUserAuditState(item.target, afterState)
		if !nextOK || next.UpdatedAt != item.occurred {
			return ErrAuditIntegrity
		}
		switch item.action {
		case "user.authority_seal":
			if boundary.eventID == 0 || exists || item.actor.Valid || item.method != AuthMethodSystem || !auditExactFields(item.before) ||
				next.UpdatedAt != item.occurred || item.target == boundary.recoveryUser && (next.Role != RoleAdmin || next.Status != UserStatusActive || next.ResetRequired) ||
				item.target != boundary.recoveryUser && (next.Role != RoleUser || !next.ResetRequired) {
				return ErrAuditIntegrity
			}
		case "install.bootstrap":
			if bootstrapSeen || exists || !item.actor.Valid || item.actor.Int64 != item.target || item.method != AuthMethodBootstrap ||
				!auditExactFields(item.before) || next.Role != RoleAdmin || next.Status != UserStatusActive || next.ResetRequired || next.AuthVersion != 1 ||
				next.CreatedAt != item.occurred || next.UpdatedAt != next.CreatedAt {
				return ErrAuditIntegrity
			}
			bootstrapSeen = true
		case "user.create":
			if !bootstrapSeen || exists || !validUserAuthorityCreation(states, item, next) {
				return ErrAuditIntegrity
			}
		default:
			if !bootstrapSeen || !exists || !validUserAuthorityMutation(states, item, current, next) {
				return ErrAuditIntegrity
			}
		}
		if exists && activeAuditAdministrator(current) {
			loginAdministrators--
		}
		if activeAuditAdministrator(next) {
			loginAdministrators++
		}
		if loginAdministrators < 1 {
			return ErrAuditIntegrity
		}
		states[item.target] = next
	}
	if !bootstrapSeen {
		return ErrAuditIntegrity
	}

	rows, err = tx.QueryContext(ctx, `SELECT id, username, password_hash, reset_required, role, status, auth_version, created_at, updated_at FROM m1_users ORDER BY id`)
	if err != nil {
		return ErrAuditIntegrity
	}
	found := 0
	for rows.Next() {
		var projection userAuthorityProjection
		var reset int64
		if err := rows.Scan(&projection.ID, &projection.Username, &projection.PasswordHash, &reset, &projection.Role, &projection.Status, &projection.AuthVersion, &projection.CreatedAt, &projection.UpdatedAt); err != nil || reset != 0 && reset != 1 {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		projection.ResetRequired = reset == 1
		state, ok := states[projection.ID]
		if !ok || !validUserAuthorityProjection(projection) || projection.Username != state.Username || projection.ResetRequired != state.ResetRequired ||
			projection.Role != state.Role || projection.Status != state.Status || projection.AuthVersion != state.AuthVersion ||
			projection.CreatedAt != state.CreatedAt || projection.UpdatedAt != state.UpdatedAt ||
			subtle.ConstantTimeCompare([]byte(m.userAuthorityBinding(projection)), []byte(state.Binding)) != 1 ||
			subtle.ConstantTimeCompare([]byte(m.userPasswordBinding(projection.ID, projection.PasswordHash)), []byte(state.Password)) != 1 {
			_ = rows.Close()
			return ErrAuditIntegrity
		}
		found++
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ErrAuditIntegrity
	}
	if err := rows.Close(); err != nil || found != len(states) {
		return ErrAuditIntegrity
	}
	return nil
}
