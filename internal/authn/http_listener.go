package authn

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"fmt"
	"time"
)

func (m *Manager) EnsureHTTPListenerControl(ctx context.Context) (HTTPListenerState, error) {
	if err := validateContext(ctx); err != nil {
		return HTTPListenerState{}, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return HTTPListenerState{}, ErrInternal
	}
	defer rollback(tx)
	if err := m.lockOnlineAuthorityTx(ctx, tx); err != nil {
		return HTTPListenerState{}, err
	}
	if _, err := m.verifyAuditChainTx(ctx, tx, false); err != nil {
		return HTTPListenerState{}, err
	}
	install, err := m.installState(ctx, tx)
	if err != nil || install.InstalledAt == nil {
		return HTTPListenerState{}, ErrNotInstalled
	}
	if len(m.operatorHTTPListenerBinding) != sha256.Size {
		return HTTPListenerState{}, ErrNotFound
	}
	projection, err := m.readHTTPListenerProjection(ctx, tx)
	if err == nil {
		if subtle.ConstantTimeCompare(projection.OperatorBinding, m.operatorHTTPListenerBinding) != 1 {
			return HTTPListenerState{}, ErrAuditIntegrity
		}
		return m.httpListenerState(projection), nil
	}
	if err != ErrNotFound {
		return HTTPListenerState{}, err
	}
	now := m.now()
	projection, err = m.newHTTPListenerProjection(HTTPListenerDisabled, 1, now.UnixMicro())
	if err != nil {
		return HTTPListenerState{}, err
	}
	if err := m.insertHTTPListenerProjectionTx(ctx, tx, projection); err != nil {
		return HTTPListenerState{}, err
	}
	if err := m.appendHTTPListenerBindAuditTx(ctx, tx, now, projection); err != nil {
		return HTTPListenerState{}, err
	}
	if err := commit(tx); err != nil {
		return HTTPListenerState{}, err
	}
	return m.httpListenerState(projection), nil
}

func (m *Manager) HTTPListenerControlState(ctx context.Context, actor Actor) (HTTPListenerState, error) {
	if err := validateContext(ctx); err != nil {
		return HTTPListenerState{}, err
	}
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return HTTPListenerState{}, ErrInternal
	}
	defer rollback(tx)
	if _, err := m.verifyAuditChainTx(ctx, tx, false); err != nil {
		return HTTPListenerState{}, err
	}
	if err := m.validateHTTPListenerReadActorTx(ctx, tx, actor); err != nil {
		return HTTPListenerState{}, err
	}
	if len(m.operatorHTTPListenerBinding) != sha256.Size {
		return HTTPListenerState{}, ErrNotFound
	}
	projection, err := m.readHTTPListenerProjection(ctx, tx)
	if err != nil {
		return HTTPListenerState{}, err
	}
	if subtle.ConstantTimeCompare(projection.OperatorBinding, m.operatorHTTPListenerBinding) != 1 {
		return HTTPListenerState{}, ErrAuditIntegrity
	}
	return m.httpListenerState(projection), nil
}

func (m *Manager) validateHTTPListenerReadActorTx(ctx context.Context, tx *sql.Tx, actor Actor) error {
	if !m.actorProofValid(actor) {
		return ErrUnauthenticated
	}
	if actor.kind != actorSession {
		return ErrPermissionDenied
	}
	if actor.source != SourceWeb {
		return ErrPermissionDenied
	}
	var userID, sessionAuth, sessionEpoch, created, lastSeen, idleExpires, absoluteExpires int64
	var currentAuth, currentEpoch, reset int64
	var lookup, storedMAC []byte
	var role, status string
	var revoked sql.NullInt64
	err := tx.QueryRowContext(ctx, `SELECT s.user_id, s.lookup_id, s.secret_hmac, s.auth_version, s.global_epoch, s.created_at, s.last_seen_at, s.idle_expires_at, s.absolute_expires_at, s.revoked_at, u.role, u.status, u.reset_required, u.auth_version, i.global_epoch FROM m1_sessions s JOIN m1_users u ON u.id = s.user_id JOIN m1_install_state i ON i.id = 1 WHERE s.id = ?`, actor.credentialID).
		Scan(&userID, &lookup, &storedMAC, &sessionAuth, &sessionEpoch, &created, &lastSeen, &idleExpires, &absoluteExpires, &revoked, &role, &status, &reset, &currentAuth, &currentEpoch)
	if err != nil || userID != actor.userID || subtle.ConstantTimeCompare(lookup, actor.lookup) != 1 ||
		len(storedMAC) != sha256.Size || subtle.ConstantTimeCompare(storedMAC, actor.credentialMAC) != 1 {
		return ErrUnauthenticated
	}
	now := m.now()
	if revoked.Valid || status != UserStatusActive || !validRole(role) || reset != 0 || sessionAuth != currentAuth || sessionEpoch != currentEpoch ||
		clockRewound(now, fromMicros(created), fromMicros(lastSeen)) {
		return ErrUnauthenticated
	}
	idleDeadline, absoluteDeadline := m.effectiveSessionDeadlines(fromMicros(created), fromMicros(lastSeen), fromMicros(idleExpires), fromMicros(absoluteExpires))
	if expiredWithSkew(now, idleDeadline) || expiredWithSkew(now, absoluteDeadline) {
		return ErrUnauthenticated
	}
	if role != RoleAdmin {
		return ErrPermissionDenied
	}
	return nil
}

func (m *Manager) SetHTTPListenerControl(ctx context.Context, actor Actor, request HTTPListenerControlRequest) (HTTPListenerControlResult, error) {
	if err := validateContext(ctx); err != nil {
		return HTTPListenerControlResult{}, err
	}
	if !m.actorProofValid(actor) || actor.kind != actorSession || actor.source != SourceWeb {
		return HTTPListenerControlResult{}, ErrUnauthenticated
	}
	if request.ExpectedVersion <= 0 || validatePasswordInput(request.CurrentPassword) != nil {
		return HTTPListenerControlResult{}, ErrInvalidInput
	}
	acknowledgement := ""
	switch request.DesiredState {
	case HTTPListenerEnabled:
		acknowledgement = HTTPListenerEnableRiskConfirmation
	case HTTPListenerDisabled:
		acknowledgement = HTTPListenerDisableRiskConfirmation
	default:
		return HTTPListenerControlResult{}, ErrInvalidInput
	}
	if request.RiskConfirmation != acknowledgement {
		return HTTPListenerControlResult{}, ErrInvalidInput
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return HTTPListenerControlResult{}, err
	}
	if metadata.Source != SourceWeb {
		return HTTPListenerControlResult{}, ErrUnauthenticated
	}
	passwordHash, err := m.httpListenerReauthenticationHash(ctx, actor)
	if err != nil {
		return HTTPListenerControlResult{}, err
	}
	if len(m.operatorHTTPListenerBinding) != sha256.Size {
		return HTTPListenerControlResult{}, ErrNotFound
	}
	select {
	case m.loginSlots <- struct{}{}:
		defer func() { <-m.loginSlots }()
	default:
		return HTTPListenerControlResult{}, ErrAuthenticationCapacity
	}
	verification, verifyErr := m.password.Verify(ctx, string(passwordHash), request.CurrentPassword)
	if ctx.Err() != nil {
		return HTTPListenerControlResult{}, ctx.Err()
	}
	if verifyErr != nil {
		return HTTPListenerControlResult{}, ErrAuditIntegrity
	}
	if !verification.Valid {
		return HTTPListenerControlResult{}, ErrReauthenticationFailed
	}
	var rehash []byte
	if verification.NeedsRehash {
		encoded, hashErr := m.password.Hash(ctx, request.CurrentPassword)
		if ctx.Err() != nil {
			return HTTPListenerControlResult{}, ctx.Err()
		}
		if hashErr != nil {
			return HTTPListenerControlResult{}, ErrInternal
		}
		rehash = []byte(encoded)
	}
	raw, lookup, secret, csrf, err := m.newSessionMaterial()
	if err != nil {
		return HTTPListenerControlResult{}, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	now := m.now()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return HTTPListenerControlResult{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{admin: true, sessionOnly: true})
	if err != nil {
		return HTTPListenerControlResult{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	if actor.source != SourceWeb {
		return HTTPListenerControlResult{}, ErrPermissionDenied
	}
	beforeUser, err := readUserAuthorityProjection(ctx, tx, validated.UserID)
	if err != nil {
		return HTTPListenerControlResult{}, err
	}
	if !bytes.Equal(beforeUser.PasswordHash, passwordHash) {
		return HTTPListenerControlResult{}, ErrReauthenticationFailed
	}
	if len(rehash) != 0 {
		result, updateErr := tx.ExecContext(ctx, `UPDATE m1_users SET password_hash = ?, updated_at = ? WHERE id = ? AND password_hash = ?`, rehash, now.UnixMicro(), validated.UserID, passwordHash)
		if updateErr != nil {
			return HTTPListenerControlResult{}, ErrInternal
		}
		if changed, rowsErr := result.RowsAffected(); rowsErr != nil || changed != 1 {
			return HTTPListenerControlResult{}, ErrReauthenticationFailed
		}
		afterUser, projectionErr := readUserAuthorityProjection(ctx, tx, validated.UserID)
		if projectionErr != nil {
			return HTTPListenerControlResult{}, projectionErr
		}
		if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: AuthMethodPassword, Metadata: metadata, Event: auditEvent{
			TargetType: "user", TargetID: fmt.Sprint(validated.UserID), Action: "user.password.rehash", Result: "success", Reason: "password_verifier_rehashed",
			Before: m.userAuthorityAuditState(beforeUser), After: m.userAuthorityAuditState(afterUser),
		}}); err != nil {
			return HTTPListenerControlResult{}, err
		}
	}
	before, err := m.readHTTPListenerProjection(ctx, tx)
	if err != nil {
		return HTTPListenerControlResult{}, err
	}
	if subtle.ConstantTimeCompare(before.OperatorBinding, m.operatorHTTPListenerBinding) != 1 {
		return HTTPListenerControlResult{}, ErrAuditIntegrity
	}
	if before.StateVersion != request.ExpectedVersion {
		return HTTPListenerControlResult{}, ErrNoChange
	}
	if before.DesiredState == request.DesiredState {
		return HTTPListenerControlResult{}, ErrNoChange
	}
	if before.StateVersion == int64(^uint64(0)>>1) {
		return HTTPListenerControlResult{}, ErrInternal
	}
	after := before
	after.DesiredState = request.DesiredState
	after.StateVersion++
	after.UpdatedAt = now.UnixMicro()
	after.ProjectionBinding = m.httpListenerProjectionBinding(after)
	result, err := tx.ExecContext(ctx, `UPDATE m1_http_listener_control SET desired_state = ?, state_version = ?, projection_binding = ?, updated_at = ? WHERE id = 1 AND contract_version = ? AND operator_binding = ? AND desired_state = ? AND state_version = ? AND projection_binding = ? AND updated_at = ?`,
		after.DesiredState, after.StateVersion, after.ProjectionBinding, after.UpdatedAt, before.ContractVersion, before.OperatorBinding, before.DesiredState, before.StateVersion, before.ProjectionBinding, before.UpdatedAt)
	if err != nil {
		return HTTPListenerControlResult{}, ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return HTTPListenerControlResult{}, ErrNoChange
	}
	action, reason := "listener.http.enable", "cleartext_http_enabled"
	if after.DesiredState == HTTPListenerDisabled {
		action, reason = "listener.http.disable", "cleartext_http_disabled"
	}
	afterAudit := m.httpListenerAuditState(after)
	afterAudit["risk_acknowledgement"] = acknowledgement
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: AuthMethodSession, Metadata: metadata, Event: auditEvent{
		TargetType: "http_listener", TargetID: "1", Action: action, Result: "success", Reason: reason,
		Before: m.httpListenerAuditState(before), After: afterAudit,
	}}); err != nil {
		return HTTPListenerControlResult{}, err
	}
	var created, absolute int64
	if err := tx.QueryRowContext(ctx, `SELECT created_at, absolute_expires_at FROM m1_sessions WHERE id = ?`, actor.credentialID).Scan(&created, &absolute); err != nil || !now.Before(fromMicros(absolute)) {
		return HTTPListenerControlResult{}, ErrUnauthenticated
	}
	result, err = tx.ExecContext(ctx, `UPDATE m1_sessions SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, now.UnixMicro(), actor.credentialID)
	if err != nil {
		return HTTPListenerControlResult{}, ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return HTTPListenerControlResult{}, ErrUnauthenticated
	}
	user := User{ID: validated.UserID, Username: validated.Username, Role: validated.Role, Status: UserStatusActive, AuthVersion: validated.AuthVersion}
	credentials, err := m.insertAuthenticatedSessionTx(ctx, tx, now, fromMicros(created), fromMicros(absolute), user, raw, lookup, secret, csrf, actor.browserOrigin)
	if err != nil {
		return HTTPListenerControlResult{}, err
	}
	sessionAfter, err := m.sessionCredentialAuditAfter(ctx, tx, credentials.Session.SessionID, map[string]interface{}{"session_id": credentials.Session.SessionID})
	if err != nil {
		return HTTPListenerControlResult{}, err
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: AuthMethodSession, Metadata: metadata, Event: auditEvent{
		TargetType: "session", TargetID: fmt.Sprint(credentials.Session.SessionID), Action: "session.rotate", Result: "success", Reason: "session_credential_rotated",
		Before: map[string]interface{}{"session_id": actor.credentialID}, After: sessionAfter,
	}}); err != nil {
		return HTTPListenerControlResult{}, err
	}
	if err := commit(tx); err != nil {
		return HTTPListenerControlResult{}, err
	}
	credentials.Session.Actor = m.newActor(actorSession, credentials.Session.SessionID, validated.UserID, lookup, m.sessionSecretHMAC(actor.browserOrigin, lookup, secret), metadata, actor.browserOrigin)
	return HTTPListenerControlResult{State: m.httpListenerState(after), SessionCredentials: credentials}, nil
}

func (m *Manager) httpListenerReauthenticationHash(ctx context.Context, actor Actor) ([]byte, error) {
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{admin: true, sessionOnly: true})
	if err != nil {
		return nil, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	if actor.source != SourceWeb {
		return nil, ErrPermissionDenied
	}
	projection, err := readUserAuthorityProjection(ctx, tx, validated.UserID)
	if err != nil {
		return nil, err
	}
	return append([]byte(nil), projection.PasswordHash...), nil
}

func (m *Manager) appendHTTPListenerBindAuditTx(ctx context.Context, tx *sql.Tx, now time.Time, projection httpListenerProjection) error {
	return m.appendAuditTx(ctx, tx, now, auditRecord{AuthMethod: AuthMethodSystem, Metadata: AuditMetadata{RequestID: httpListenerBindRequestID, Source: SourceSystem}, Event: auditEvent{
		TargetType: "http_listener", TargetID: "1", Action: "listener.http.bind", Result: "success", Reason: "operator_http_listener_bound",
		After: m.httpListenerAuditState(projection),
	}})
}

func (m *Manager) restoreDisableHTTPListenerTx(ctx context.Context, tx *sql.Tx, now time.Time) error {
	if err := m.verifyHTTPListenerControlProjectionTx(ctx, tx); err != nil {
		return err
	}
	applied, err := m.httpListenerControlSchemaApplied(ctx, tx)
	if err != nil {
		return err
	}
	if !applied {
		return nil
	}
	before, err := m.readHTTPListenerProjection(ctx, tx)
	if err == ErrNotFound {
		return nil
	}
	if err != nil {
		return err
	}
	if before.DesiredState == HTTPListenerDisabled {
		return nil
	}
	if before.StateVersion == int64(^uint64(0)>>1) {
		return ErrAuditIntegrity
	}
	after := before
	after.DesiredState = HTTPListenerDisabled
	after.StateVersion++
	after.UpdatedAt = now.UnixMicro()
	after.ProjectionBinding = m.httpListenerProjectionBinding(after)
	result, err := tx.ExecContext(ctx, `UPDATE m1_http_listener_control SET desired_state = ?, state_version = ?, projection_binding = ?, updated_at = ? WHERE id = 1 AND contract_version = ? AND operator_binding = ? AND desired_state = ? AND state_version = ? AND projection_binding = ? AND updated_at = ?`,
		after.DesiredState, after.StateVersion, after.ProjectionBinding, after.UpdatedAt, before.ContractVersion, before.OperatorBinding, before.DesiredState, before.StateVersion, before.ProjectionBinding, before.UpdatedAt)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrAuditIntegrity
	}
	return m.appendAuditTx(ctx, tx, now, auditRecord{AuthMethod: AuthMethodSystem, Metadata: AuditMetadata{RequestID: "operator-restore-rebind", Source: SourceCLI}, Event: auditEvent{
		TargetType: "http_listener", TargetID: "1", Action: "listener.http.restore_disable", Result: "success", Reason: "restored_http_listener_disabled",
		Before: m.httpListenerAuditState(before), After: m.httpListenerAuditState(after),
	}})
}
