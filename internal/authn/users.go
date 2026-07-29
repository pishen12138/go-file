package authn

import (
	"context"
	"database/sql"
	"fmt"
)

func (m *Manager) ChangePassword(ctx context.Context, actor Actor, request ChangePasswordRequest) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	if err := validatePasswordInput(request.NewPassword); err != nil {
		return err
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return err
	}
	encoded, err := m.password.Hash(ctx, request.NewPassword)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrInvalidInput
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	now := m.now()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return finishActorValidation(tx, err, ErrUnauthenticated)
	}
	var status string
	var oldAuth int64
	if err := tx.QueryRowContext(ctx, `SELECT status, auth_version FROM m1_users WHERE id = ?`, validated.UserID).Scan(&status, &oldAuth); err != nil {
		return ErrInternal
	}
	if oldAuth != validated.AuthVersion {
		return ErrUnauthenticated
	}
	if oldAuth == int64(^uint64(0)>>1) {
		return ErrInternal
	}
	result, err := tx.ExecContext(ctx, `UPDATE m1_users SET password_hash = ?, reset_required = '0', auth_version = auth_version + 1, updated_at = ? WHERE id = ? AND auth_version = ?`, []byte(encoded), now.UnixMicro(), validated.UserID, oldAuth)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrUnauthenticated
	}
	if err := m.revokeCredentialsTx(ctx, tx, now.UnixMicro(), validated.UserID); err != nil {
		return err
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{TargetType: "user", TargetID: fmt.Sprint(validated.UserID), Action: "user.password.change", Result: "success", Reason: "password_changed_credentials_revoked", Before: map[string]interface{}{"auth_version": oldAuth, "status": status, "username": validated.Username}, After: map[string]interface{}{"auth_version": oldAuth + 1, "reset_required": false, "status": status, "username": validated.Username}}}); err != nil {
		return err
	}
	return commit(tx)
}

// ResetPassword lets an authenticated administrator set another user's
// password. Hashing completes before the credential mutation transaction.
func (m *Manager) ResetPassword(ctx context.Context, actor Actor, request ResetUserPasswordRequest) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	if request.UserID <= 0 {
		return ErrInvalidInput
	}
	if err := validatePasswordInput(request.NewPassword); err != nil {
		return err
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return err
	}
	encoded, err := m.password.Hash(ctx, request.NewPassword)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrInvalidInput
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	now := m.now()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{admin: true, sessionOnly: true})
	if err != nil {
		return finishActorValidation(tx, err, ErrUnauthenticated)
	}
	var username, status string
	var reset, oldAuth int64
	if err := tx.QueryRowContext(ctx, `SELECT username, status, reset_required, auth_version FROM m1_users WHERE id = ?`, request.UserID).Scan(&username, &status, &reset, &oldAuth); err == sql.ErrNoRows {
		return ErrNotFound
	} else if err != nil || oldAuth == int64(^uint64(0)>>1) {
		return ErrInternal
	}
	result, err := tx.ExecContext(ctx, `UPDATE m1_users SET password_hash = ?, reset_required = '0', auth_version = auth_version + 1, updated_at = ? WHERE id = ? AND auth_version = ?`, []byte(encoded), now.UnixMicro(), request.UserID, oldAuth)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrInternal
	}
	if err := m.revokeCredentialsTx(ctx, tx, now.UnixMicro(), request.UserID); err != nil {
		return err
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{TargetType: "user", TargetID: fmt.Sprint(request.UserID), Action: "user.password.reset", Result: "success", Reason: "administrator_reset_password", Before: map[string]interface{}{"auth_version": oldAuth, "reset_required": reset == 1, "status": status, "username": username}, After: map[string]interface{}{"auth_version": oldAuth + 1, "reset_required": false, "status": status, "username": username}}}); err != nil {
		return err
	}
	return commit(tx)
}

func (m *Manager) RevokeUserCredentials(ctx context.Context, actor Actor, request UserMutationRequest) error {
	return m.mutateUserCredentials(ctx, actor, request, "credentials.revoke", "credentials_revoked", "", "", false)
}

func (m *Manager) DisableUser(ctx context.Context, actor Actor, request UserMutationRequest) error {
	return m.mutateUserCredentials(ctx, actor, request, "user.disable", "user_disabled", "status", "disabled", true)
}

func (m *Manager) DemoteUser(ctx context.Context, actor Actor, request UserMutationRequest) error {
	return m.mutateUserCredentials(ctx, actor, request, "user.demote", "administrator_demoted", "role", "user", true)
}

// RequirePasswordReset rejects future sessions and tokens immediately. The
// transition increments auth_version and revokes all existing credentials.
func (m *Manager) RequirePasswordReset(ctx context.Context, actor Actor, request UserMutationRequest) error {
	return m.mutateUserCredentials(ctx, actor, request, "user.password_reset.require", "password_reset_required", "reset_required", "1", true)
}

func (m *Manager) mutateUserCredentials(ctx context.Context, actor Actor, request UserMutationRequest, action, reason, field, value string, adminOnly bool) error {
	if err := validateContext(ctx); err != nil {
		return err
	}
	if request.UserID <= 0 {
		return fmt.Errorf("%w: invalid user", ErrInvalidInput)
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	now := m.now()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return ErrInternal
	}
	defer rollback(tx)
	if adminOnly && m.dialect != "mysql" {
		if err := m.lockLoginAdministratorInvariantTx(ctx, tx); err != nil {
			return err
		}
	}
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{admin: adminOnly, sessionOnly: true})
	if err != nil {
		return finishActorValidation(tx, err, ErrUnauthenticated)
	}
	if adminOnly && m.dialect == "mysql" {
		if err := m.lockLoginAdministratorInvariantTx(ctx, tx); err != nil {
			return err
		}
	}
	if !adminOnly && request.UserID != validated.UserID && validated.Role != "admin" {
		return ErrPermissionDenied
	}
	var username, role, status string
	var reset, authVersion int64
	if err := tx.QueryRowContext(ctx, `SELECT username, role, status, reset_required, auth_version FROM m1_users WHERE id = ?`, request.UserID).Scan(&username, &role, &status, &reset, &authVersion); err == sql.ErrNoRows {
		return ErrNotFound
	} else if err != nil {
		return ErrInternal
	}
	if authVersion == int64(^uint64(0)>>1) {
		return ErrInternal
	}
	if (field == "status" && status == value) || (field == "role" && role == value) || (field == "reset_required" && reset == 1) {
		return ErrNoChange
	}
	statement := `UPDATE m1_users SET auth_version = auth_version + 1, updated_at = ? WHERE id = ? AND auth_version = ?`
	arguments := []interface{}{now.UnixMicro(), request.UserID, authVersion}
	switch field {
	case "status":
		statement = `UPDATE m1_users SET status = ?, auth_version = auth_version + 1, updated_at = ? WHERE id = ? AND auth_version = ?`
		arguments = []interface{}{value, now.UnixMicro(), request.UserID, authVersion}
	case "role":
		statement = `UPDATE m1_users SET role = ?, auth_version = auth_version + 1, updated_at = ? WHERE id = ? AND auth_version = ?`
		arguments = []interface{}{value, now.UnixMicro(), request.UserID, authVersion}
	case "reset_required":
		statement = `UPDATE m1_users SET reset_required = '1', auth_version = auth_version + 1, updated_at = ? WHERE id = ? AND auth_version = ?`
		arguments = []interface{}{now.UnixMicro(), request.UserID, authVersion}
	}
	result, err := tx.ExecContext(ctx, statement, arguments...)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrInternal
	}
	if adminOnly {
		administrators, err := m.countLoginAdministratorsTx(ctx, tx)
		if err != nil {
			return err
		}
		if administrators < 1 {
			return ErrPermissionDenied
		}
	}
	if err := m.revokeCredentialsTx(ctx, tx, now.UnixMicro(), request.UserID); err != nil {
		return err
	}
	before := map[string]interface{}{"auth_version": authVersion, "reset_required": reset == 1, "role": role, "status": status, "username": username}
	after := map[string]interface{}{"auth_version": authVersion + 1, "reset_required": reset == 1, "role": role, "status": status, "username": username}
	switch field {
	case "status":
		after["status"] = value
	case "role":
		after["role"] = value
	case "reset_required":
		after["reset_required"] = true
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{TargetType: "user", TargetID: fmt.Sprint(request.UserID), Action: action, Result: "success", Reason: reason, Before: before, After: after}}); err != nil {
		return err
	}
	return commit(tx)
}

func (m *Manager) lockLoginAdministratorInvariantTx(ctx context.Context, tx *sql.Tx) error {
	if m.dialect == "mysql" {
		var id int64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM m1_install_state WHERE id = 1 FOR UPDATE`).Scan(&id); err != nil || id != 1 {
			return ErrInternal
		}
		return nil
	}
	result, err := tx.ExecContext(ctx, `UPDATE m1_install_state SET updated_at = updated_at WHERE id = 1`)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrInternal
	}
	return nil
}

func (m *Manager) countLoginAdministratorsTx(ctx context.Context, tx *sql.Tx) (int64, error) {
	if m.dialect != "mysql" {
		var administrators int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_users WHERE status = 'active' AND role = 'admin' AND reset_required = '0'`).Scan(&administrators); err != nil {
			return 0, ErrInternal
		}
		return administrators, nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT id FROM m1_users WHERE status = 'active' AND role = 'admin' AND reset_required = '0' FOR UPDATE`)
	if err != nil {
		return 0, ErrInternal
	}
	var administrators int64
	for rows.Next() {
		var userID int64
		if err := rows.Scan(&userID); err != nil || userID <= 0 || administrators == int64(^uint64(0)>>1) {
			_ = rows.Close()
			return 0, ErrInternal
		}
		administrators++
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, ErrInternal
	}
	if err := rows.Close(); err != nil {
		return 0, ErrInternal
	}
	return administrators, nil
}

func (m *Manager) revokeCredentialsTx(ctx context.Context, tx *sql.Tx, now, userID int64) error {
	if _, err := tx.ExecContext(ctx, `UPDATE m1_sessions SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`, now, userID); err != nil {
		return ErrInternal
	}
	if _, err := tx.ExecContext(ctx, `UPDATE m1_api_tokens SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`, now, userID); err != nil {
		return ErrInternal
	}
	return nil
}

func (m *Manager) InvalidateAllSessions(ctx context.Context, actor Actor, metadata AuditMetadata) (int64, error) {
	if err := validateContext(ctx); err != nil {
		return 0, err
	}
	metadata, err := m.normalizeAuditMetadata(ctx, metadata)
	if err != nil {
		return 0, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	now := m.now()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{admin: true, sessionOnly: true})
	if err != nil {
		return 0, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	var current int64
	if err := tx.QueryRowContext(ctx, `SELECT global_epoch FROM m1_install_state WHERE id = 1`).Scan(&current); err != nil || current == int64(^uint64(0)>>1) {
		return 0, ErrInternal
	}
	result, err := tx.ExecContext(ctx, `UPDATE m1_install_state SET global_epoch = global_epoch + 1, updated_at = ? WHERE id = 1 AND global_epoch = ?`, now.UnixMicro(), current)
	if err != nil {
		return 0, ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return 0, ErrInternal
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{TargetType: "install", TargetID: "1", Action: "session.global_invalidate", Result: "success", Reason: "global_session_epoch_incremented", Before: map[string]interface{}{"global_epoch": current}, After: map[string]interface{}{"global_epoch": current + 1}}}); err != nil {
		return 0, err
	}
	if err := commit(tx); err != nil {
		return 0, err
	}
	return current + 1, nil
}

func (m *Manager) IncrementGlobalEpoch(ctx context.Context, actor Actor, metadata AuditMetadata) (int64, error) {
	return m.InvalidateAllSessions(ctx, actor, metadata)
}
