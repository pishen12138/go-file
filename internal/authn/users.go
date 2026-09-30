package authn

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/go-sql-driver/mysql"
)

// CreateUser creates an active ordinary user. Role changes are separate
// audited transitions so account creation cannot directly mint an administrator.
func (m *Manager) CreateUser(ctx context.Context, actor Actor, request CreateUserRequest) (User, error) {
	user, _, err := m.createUser(ctx, actor, request, false)
	return user, err
}

// CreateUserInGroup is the strict P1 account creation contract. GroupID is
// required even though CreateUser retains a zero-value legacy UI default.
func (m *Manager) CreateUserInGroup(ctx context.Context, actor Actor, request CreateUserRequest) (UserSummary, error) {
	_, summary, err := m.createUser(ctx, actor, request, true)
	return summary, err
}

func (m *Manager) createUser(ctx context.Context, actor Actor, request CreateUserRequest, strict bool) (User, UserSummary, error) {
	if err := validateContext(ctx); err != nil {
		return User{}, UserSummary{}, err
	}
	if err := validateUsername(request.Username); err != nil {
		return User{}, UserSummary{}, err
	}
	if err := validatePasswordInput(request.Password); err != nil {
		return User{}, UserSummary{}, err
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return User{}, UserSummary{}, err
	}
	encoded, err := m.password.Hash(ctx, request.Password)
	if err != nil {
		if ctx.Err() != nil {
			return User{}, UserSummary{}, ctx.Err()
		}
		return User{}, UserSummary{}, ErrInvalidInput
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	now := m.now()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, UserSummary{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{admin: true, sessionOnly: true})
	if err != nil {
		return User{}, UserSummary{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	p1Active, err := p1SchemaActiveTx(ctx, tx)
	if err != nil {
		return User{}, UserSummary{}, err
	}
	if strict && !p1Active {
		return User{}, UserSummary{}, ErrPermissionDenied
	}
	contentActive, err := contentSchemaCleanTx(ctx, tx)
	if err != nil {
		return User{}, UserSummary{}, err
	}
	groupID := request.GroupID
	if p1Active && groupID == 0 && !strict {
		if err := tx.QueryRowContext(ctx, `SELECT id FROM m3_groups WHERE system_key = 'default_user'`).Scan(&groupID); err != nil {
			return User{}, UserSummary{}, ErrAuditIntegrity
		}
	}
	if p1Active && groupID <= 0 {
		return User{}, UserSummary{}, ErrInvalidInput
	}
	var group groupProjection
	if p1Active {
		group, err = readGroupProjection(ctx, tx, groupID)
		if err != nil {
			return User{}, UserSummary{}, err
		}
	} else if groupID != 0 {
		return User{}, UserSummary{}, ErrInvalidInput
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO m1_users (username, password_hash, reset_required, role, status, auth_version, created_at, updated_at) VALUES (?, ?, '0', 'user', 'active', 1, ?, ?)`, request.Username, []byte(encoded), now.UnixMicro(), now.UnixMicro())
	if err != nil {
		if ctx.Err() != nil {
			return User{}, UserSummary{}, ctx.Err()
		}
		if mysqlDuplicateKeyError(err, "m1_users_username_uq") || m.dialect != "mysql" && usernameExists(ctx, tx, request.Username) {
			return User{}, UserSummary{}, ErrNoChange
		}
		return User{}, UserSummary{}, ErrInternal
	}
	userID, err := result.LastInsertId()
	if err != nil || userID <= 0 {
		return User{}, UserSummary{}, ErrInternal
	}
	user := User{ID: userID, Username: request.Username, Role: RoleUser, Status: UserStatusActive, AuthVersion: 1, CreatedAt: now, UpdatedAt: now}
	summary := UserSummary{ID: userID, Username: request.Username, Role: RoleUser, Status: UserStatusActive, CreatedAt: now, UpdatedAt: now}
	if p1Active {
		summary.Group = groupReference(group.Group)
	}
	projection := userAuthorityProjection{ID: userID, Username: request.Username, PasswordHash: []byte(encoded), Role: RoleUser, Status: UserStatusActive, AuthVersion: 1, CreatedAt: now.UnixMicro(), UpdatedAt: now.UnixMicro()}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{TargetType: "user", TargetID: fmt.Sprint(userID), Action: "user.create", Result: "success", Reason: "ordinary_user_created", After: m.userAuthorityAuditState(projection)}}); err != nil {
		return User{}, UserSummary{}, err
	}
	if p1Active {
		if _, err := tx.ExecContext(ctx, `INSERT INTO m3_user_group_memberships (user_id, group_id, created_at, updated_at) VALUES (?, ?, ?, ?)`, userID, groupID, now.UnixMicro(), now.UnixMicro()); err != nil {
			return User{}, UserSummary{}, ErrInternal
		}
		membership, err := readMembershipProjection(ctx, tx, userID)
		if err != nil {
			return User{}, UserSummary{}, err
		}
		if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{
			TargetType: "membership", TargetID: fmt.Sprint(userID), Action: "membership.assign", Result: "success", Reason: "membership_assigned", After: m.membershipAuditState(membership),
		}}); err != nil {
			return User{}, UserSummary{}, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO m3_user_policy_overrides (user_id, policy_version, created_at, updated_at) VALUES (?, 1, ?, ?)`, userID, now.UnixMicro(), now.UnixMicro()); err != nil {
			return User{}, UserSummary{}, ErrInternal
		}
		if err := m.ensureStorageQuotaAccountTx(ctx, tx, userID, now.UnixMicro()); err != nil {
			return User{}, UserSummary{}, err
		}
		override, err := readOverrideProjection(ctx, tx, userID)
		if err != nil {
			return User{}, UserSummary{}, err
		}
		if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{
			TargetType: "policy_override", TargetID: fmt.Sprint(userID), Action: "policy_override.initialize", Result: "success", Reason: "policy_override_initialized", After: m.overrideAuditState(override),
		}}); err != nil {
			return User{}, UserSummary{}, err
		}
	}
	if contentActive {
		rootID, err := m.createContentAuthorityRootTx(ctx, tx, userID, now.UnixMicro())
		if err != nil {
			return User{}, UserSummary{}, err
		}
		if err := m.appendContentAuthorityRootAuditTx(ctx, tx, now, rootID, userID, auditRecord{
			ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata,
		}); err != nil {
			return User{}, UserSummary{}, err
		}
		if err := m.verifyContentAuthorityRowsTx(ctx, tx, false); err != nil {
			return User{}, UserSummary{}, err
		}
	}
	if err := commit(tx); err != nil {
		return User{}, UserSummary{}, err
	}
	return user, summary, nil
}

func mysqlDuplicateKeyError(err error, indexes ...string) bool {
	var duplicate *mysql.MySQLError
	if !errors.As(err, &duplicate) || duplicate.Number != 1062 {
		return false
	}
	message := strings.TrimSpace(duplicate.Message)
	marker := strings.LastIndex(strings.ToLower(message), " for key ")
	if marker == -1 {
		return false
	}
	key := strings.TrimSpace(message[marker+len(" for key "):])
	if len(key) >= 2 && (key[0] == '\'' && key[len(key)-1] == '\'' || key[0] == '`' && key[len(key)-1] == '`' || key[0] == '"' && key[len(key)-1] == '"') {
		key = key[1 : len(key)-1]
	}
	if qualifier := strings.LastIndexByte(key, '.'); qualifier != -1 {
		key = key[qualifier+1:]
	}
	key = strings.Trim(key, "`\"'")
	for _, index := range indexes {
		if strings.EqualFold(key, index) {
			return true
		}
	}
	return false
}

func usernameExists(ctx context.Context, tx *sql.Tx, username string) bool {
	var count int64
	return tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_users WHERE username = ?`, username).Scan(&count) == nil && count == 1
}

func (m *Manager) ChangePassword(ctx context.Context, actor Actor, request ChangePasswordRequest) (SessionCredentials, error) {
	if err := validateContext(ctx); err != nil {
		return SessionCredentials{}, err
	}
	if err := validatePasswordInput(request.NewPassword); err != nil {
		return SessionCredentials{}, err
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return SessionCredentials{}, err
	}
	encoded, err := m.password.Hash(ctx, request.NewPassword)
	if err != nil {
		if ctx.Err() != nil {
			return SessionCredentials{}, ctx.Err()
		}
		return SessionCredentials{}, ErrInvalidInput
	}
	raw, lookup, secret, csrf, err := m.newSessionMaterial()
	if err != nil {
		return SessionCredentials{}, err
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	now := m.now()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return SessionCredentials{}, ErrInternal
	}
	defer rollback(tx)
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{sessionOnly: true})
	if err != nil {
		return SessionCredentials{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	before, err := readUserAuthorityProjection(ctx, tx, validated.UserID)
	if err != nil {
		return SessionCredentials{}, err
	}
	var created, absolute int64
	if err := tx.QueryRowContext(ctx, `SELECT created_at, absolute_expires_at FROM m1_sessions WHERE id = ? AND user_id = ?`, actor.credentialID, validated.UserID).Scan(&created, &absolute); err != nil {
		return SessionCredentials{}, ErrInternal
	}
	if before.AuthVersion != validated.AuthVersion || !now.Before(fromMicros(absolute)) {
		return SessionCredentials{}, ErrUnauthenticated
	}
	if before.AuthVersion == int64(^uint64(0)>>1) {
		return SessionCredentials{}, ErrInternal
	}
	result, err := tx.ExecContext(ctx, `UPDATE m1_users SET password_hash = ?, reset_required = '0', auth_version = auth_version + 1, updated_at = ? WHERE id = ? AND auth_version = ?`, []byte(encoded), now.UnixMicro(), validated.UserID, before.AuthVersion)
	if err != nil {
		return SessionCredentials{}, ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return SessionCredentials{}, ErrUnauthenticated
	}
	if err := m.revokeCredentialsTx(ctx, tx, now.UnixMicro(), validated.UserID, validated, metadata); err != nil {
		return SessionCredentials{}, err
	}
	afterUser, err := readUserAuthorityProjection(ctx, tx, validated.UserID)
	if err != nil {
		return SessionCredentials{}, err
	}
	user := User{ID: validated.UserID, Username: validated.Username, Role: validated.Role, Status: afterUser.Status, AuthVersion: afterUser.AuthVersion}
	credentials, err := m.insertAuthenticatedSessionTx(ctx, tx, now, fromMicros(created), fromMicros(absolute), user, raw, lookup, secret, csrf, actor.browserOrigin)
	if err != nil {
		return SessionCredentials{}, err
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{TargetType: "user", TargetID: fmt.Sprint(validated.UserID), Action: "user.password.change", Result: "success", Reason: "password_changed_credentials_revoked", Before: m.userAuthorityAuditState(before), After: m.userAuthorityAuditState(afterUser)}}); err != nil {
		return SessionCredentials{}, err
	}
	after, err := m.sessionCredentialAuditAfter(ctx, tx, credentials.Session.SessionID, map[string]interface{}{"session_id": credentials.Session.SessionID})
	if err != nil {
		return SessionCredentials{}, err
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: AuthMethodSession, Metadata: metadata, Event: auditEvent{TargetType: "session", TargetID: fmt.Sprint(credentials.Session.SessionID), Action: "session.reissue", Result: "success", Reason: "session_credential_reissued", Before: map[string]interface{}{"session_id": actor.credentialID}, After: after}}); err != nil {
		return SessionCredentials{}, err
	}
	if err := commit(tx); err != nil {
		return SessionCredentials{}, err
	}
	credentials.Session.Actor = m.newActor(actorSession, credentials.Session.SessionID, user.ID, lookup, m.sessionSecretHMAC(actor.browserOrigin, lookup, secret), metadata, actor.browserOrigin)
	return credentials, nil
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
	before, projectionErr := readUserAuthorityProjection(ctx, tx, request.UserID)
	if projectionErr != nil {
		var exists int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_users WHERE id = ?`, request.UserID).Scan(&exists); err == nil && exists == 0 {
			return ErrNotFound
		}
		return projectionErr
	}
	oldAuth := before.AuthVersion
	if oldAuth == int64(^uint64(0)>>1) {
		return ErrInternal
	}
	result, err := tx.ExecContext(ctx, `UPDATE m1_users SET password_hash = ?, reset_required = '0', auth_version = auth_version + 1, updated_at = ? WHERE id = ? AND auth_version = ?`, []byte(encoded), now.UnixMicro(), request.UserID, oldAuth)
	if err != nil {
		return ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return ErrInternal
	}
	if err := m.revokeCredentialsTx(ctx, tx, now.UnixMicro(), request.UserID, validated, metadata); err != nil {
		return err
	}
	after, err := readUserAuthorityProjection(ctx, tx, request.UserID)
	if err != nil {
		return err
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{TargetType: "user", TargetID: fmt.Sprint(request.UserID), Action: "user.password.reset", Result: "success", Reason: "administrator_reset_password", Before: m.userAuthorityAuditState(before), After: m.userAuthorityAuditState(after)}}); err != nil {
		return err
	}
	return commit(tx)
}

func (m *Manager) RevokeUserCredentials(ctx context.Context, actor Actor, request UserMutationRequest) error {
	_, err := m.mutateUserCredentials(ctx, actor, request, "credentials.revoke", "credentials_revoked", "", "", false)
	return err
}

func (m *Manager) DisableUser(ctx context.Context, actor Actor, request UserMutationRequest) error {
	_, err := m.SetUserStatus(ctx, actor, SetUserStatusRequest{UserID: request.UserID, Status: UserStatusDisabled, Audit: request.Audit})
	return err
}

func (m *Manager) DemoteUser(ctx context.Context, actor Actor, request UserMutationRequest) (SessionCredentials, error) {
	return m.SetUserRole(ctx, actor, SetUserRoleRequest{UserID: request.UserID, Role: RoleUser, Audit: request.Audit})
}

// RequirePasswordReset rejects future sessions and tokens immediately. The
// transition increments auth_version and revokes all existing credentials.
func (m *Manager) RequirePasswordReset(ctx context.Context, actor Actor, request UserMutationRequest) error {
	_, err := m.mutateUserCredentials(ctx, actor, request, "user.password_reset.require", "password_reset_required", "reset_required", "1", true)
	return err
}

func (m *Manager) SetUserRole(ctx context.Context, actor Actor, request SetUserRoleRequest) (SessionCredentials, error) {
	if !validRole(request.Role) {
		return SessionCredentials{}, ErrInvalidInput
	}
	return m.mutateUserCredentials(ctx, actor, UserMutationRequest{UserID: request.UserID, Audit: request.Audit}, "", "", "role", request.Role, true)
}

func (m *Manager) SetUserStatus(ctx context.Context, actor Actor, request SetUserStatusRequest) (SessionCredentials, error) {
	if request.Status != UserStatusActive && request.Status != UserStatusDisabled {
		return SessionCredentials{}, ErrInvalidInput
	}
	return m.mutateUserCredentials(ctx, actor, UserMutationRequest{UserID: request.UserID, Audit: request.Audit}, "", "", "status", request.Status, true)
}

func (m *Manager) mutateUserCredentials(ctx context.Context, actor Actor, request UserMutationRequest, action, reason, field, value string, adminOnly bool) (SessionCredentials, error) {
	if err := validateContext(ctx); err != nil {
		return SessionCredentials{}, err
	}
	if request.UserID <= 0 {
		return SessionCredentials{}, fmt.Errorf("%w: invalid user", ErrInvalidInput)
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return SessionCredentials{}, err
	}
	var raw string
	var lookup, secret, csrf []byte
	if field == "role" {
		raw, lookup, secret, csrf, err = m.newSessionMaterial()
		if err != nil {
			return SessionCredentials{}, err
		}
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	now := m.now()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return SessionCredentials{}, ErrInternal
	}
	defer rollback(tx)
	if adminOnly && m.dialect != "mysql" {
		if err := m.lockLoginAdministratorInvariantTx(ctx, tx); err != nil {
			return SessionCredentials{}, err
		}
	}
	validated, err := m.validateActorTx(ctx, tx, actor, actorRequirements{admin: adminOnly, sessionOnly: true})
	if err != nil {
		return SessionCredentials{}, finishActorValidation(tx, err, ErrUnauthenticated)
	}
	if adminOnly && m.dialect == "mysql" {
		if err := m.lockLoginAdministratorInvariantTx(ctx, tx); err != nil {
			return SessionCredentials{}, err
		}
	}
	if !adminOnly && request.UserID != validated.UserID && validated.Role != "admin" {
		return SessionCredentials{}, ErrPermissionDenied
	}
	before, projectionErr := readUserAuthorityProjection(ctx, tx, request.UserID)
	if projectionErr != nil {
		var exists int64
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_users WHERE id = ?`, request.UserID).Scan(&exists); err == nil && exists == 0 {
			return SessionCredentials{}, ErrNotFound
		}
		return SessionCredentials{}, projectionErr
	}
	username, role, status, reset, authVersion := before.Username, before.Role, before.Status, before.ResetRequired, before.AuthVersion
	if authVersion == int64(^uint64(0)>>1) {
		return SessionCredentials{}, ErrInternal
	}
	if (field == "status" && status == value) || (field == "role" && role == value) || (field == "reset_required" && reset) {
		return SessionCredentials{}, ErrNoChange
	}
	if field == "status" {
		if value == UserStatusActive {
			action, reason = "user.enable", "user_enabled"
		} else {
			action, reason = "user.disable", "user_disabled"
		}
	}
	if field == "role" {
		if value == RoleAdmin {
			action, reason = "user.promote", "user_promoted"
		} else {
			action, reason = "user.demote", "administrator_demoted"
		}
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
		return SessionCredentials{}, ErrInternal
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		return SessionCredentials{}, ErrInternal
	}
	if adminOnly {
		p1Active, err := p1SchemaActiveTx(ctx, tx)
		if err != nil {
			return SessionCredentials{}, err
		}
		administrators, err := m.countLoginAdministratorsTx(ctx, tx)
		if p1Active {
			administrators, err = m.countP1LoginAdministratorsTx(ctx, tx)
		}
		if err != nil {
			return SessionCredentials{}, err
		}
		if administrators < 1 {
			if !p1Active && request.UserID == validated.UserID {
				return SessionCredentials{}, ErrPermissionDenied
			}
			return SessionCredentials{}, ErrConflict
		}
	}
	if err := m.revokeCredentialsTx(ctx, tx, now.UnixMicro(), request.UserID, validated, metadata); err != nil {
		return SessionCredentials{}, err
	}
	if field == "status" && value == UserStatusDisabled {
		if err := m.revokeUserSharesTx(ctx, tx, now, request.UserID, validated, metadata); err != nil {
			return SessionCredentials{}, err
		}
		if err := m.revokeUserPublicationsTx(ctx, tx, now, request.UserID, validated, metadata); err != nil {
			return SessionCredentials{}, err
		}
		if err := m.revokeUserSharesV2Tx(ctx, tx, now, request.UserID, validated, metadata); err != nil {
			return SessionCredentials{}, err
		}
	}
	after, err := readUserAuthorityProjection(ctx, tx, request.UserID)
	if err != nil {
		return SessionCredentials{}, err
	}
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: validated.Method, Metadata: metadata, Event: auditEvent{TargetType: "user", TargetID: fmt.Sprint(request.UserID), Action: action, Result: "success", Reason: reason, Before: m.userAuthorityAuditState(before), After: m.userAuthorityAuditState(after)}}); err != nil {
		return SessionCredentials{}, err
	}
	if err := m.verifyPublicationAuthorityTx(ctx, tx); err != nil {
		return SessionCredentials{}, err
	}
	if err := m.verifyShareV2AuthorityOptionalTx(ctx, tx); err != nil {
		return SessionCredentials{}, err
	}
	var replacement SessionCredentials
	if field == "role" && request.UserID == validated.UserID {
		var created, absolute int64
		if err := tx.QueryRowContext(ctx, `SELECT created_at, absolute_expires_at FROM m1_sessions WHERE id = ?`, actor.credentialID).Scan(&created, &absolute); err != nil || !now.Before(fromMicros(absolute)) {
			return SessionCredentials{}, ErrUnauthenticated
		}
		user := User{ID: request.UserID, Username: username, Role: value, Status: status, ResetRequired: reset, AuthVersion: authVersion + 1}
		replacement, err = m.insertAuthenticatedSessionTx(ctx, tx, now, fromMicros(created), fromMicros(absolute), user, raw, lookup, secret, csrf, actor.browserOrigin)
		if err != nil {
			return SessionCredentials{}, err
		}
		after, err := m.sessionCredentialAuditAfter(ctx, tx, replacement.Session.SessionID, map[string]interface{}{"session_id": replacement.Session.SessionID})
		if err != nil {
			return SessionCredentials{}, err
		}
		if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &validated.UserID, AuthMethod: AuthMethodSession, Metadata: metadata, Event: auditEvent{TargetType: "session", TargetID: fmt.Sprint(replacement.Session.SessionID), Action: "session.reissue", Result: "success", Reason: "session_credential_reissued", Before: map[string]interface{}{"session_id": actor.credentialID}, After: after}}); err != nil {
			return SessionCredentials{}, err
		}
	}
	if err := commit(tx); err != nil {
		return SessionCredentials{}, err
	}
	if replacement.Session.SessionID != 0 {
		replacement.Session.Actor = m.newActor(actorSession, replacement.Session.SessionID, request.UserID, lookup, m.sessionSecretHMAC(actor.browserOrigin, lookup, secret), metadata, actor.browserOrigin)
	}
	return replacement, nil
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

func (m *Manager) revokeCredentialsTx(ctx context.Context, tx *sql.Tx, now, userID int64, actor validatedActor, metadata AuditMetadata) error {
	if _, err := tx.ExecContext(ctx, `UPDATE m1_sessions SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`, now, userID); err != nil {
		return ErrInternal
	}
	if _, err := tx.ExecContext(ctx, `UPDATE m1_api_tokens SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`, now, userID); err != nil {
		return ErrInternal
	}
	p1Active, err := p1SchemaActiveTx(ctx, tx)
	if err != nil {
		return err
	}
	if !p1Active {
		return nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT id FROM m3_api_tokens WHERE user_id = ? AND revoked_at IS NULL ORDER BY id`, userID)
	if err != nil {
		return ErrInternal
	}
	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil || id <= 0 {
			_ = rows.Close()
			return ErrInternal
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
		before, err := m.readTokenV2Projection(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE m3_api_tokens SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, now, id); err != nil {
			return ErrInternal
		}
		after, err := m.readTokenV2Projection(ctx, tx, id)
		if err != nil {
			return err
		}
		actorID := actor.UserID
		if err := m.appendAuditTx(ctx, tx, fromMicros(now), auditRecord{ActorUserID: &actorID, AuthMethod: actor.Method, Metadata: metadata, Event: auditEvent{
			TargetType: "credential_v2", TargetID: fmt.Sprint(id), Action: "credential_v2.revoke", Result: "success", Reason: "user_credentials_revoked",
			Before: m.tokenV2AuditState(before), After: m.tokenV2AuditState(after),
		}}); err != nil {
			return err
		}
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
