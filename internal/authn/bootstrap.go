package authn

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"fmt"

	"go-file/internal/migrate"
)

// BootstrapConsole performs a secretless bootstrap for an explicitly local,
// non-network console integration. HTTP adapters must only expose
// BootstrapNetwork.
func (m *Manager) BootstrapConsole(ctx context.Context, request BootstrapRequest) (User, error) {
	return m.bootstrap(ctx, request, nil, false)
}

// BootstrapNetwork always requires the exact configured one-time secret. It
// deliberately has no remote-address parameter and never exempts loopback.
func (m *Manager) BootstrapNetwork(ctx context.Context, request BootstrapNetworkRequest) (User, error) {
	return m.bootstrap(ctx, request.BootstrapRequest, request.Secret, true)
}

func (m *Manager) bootstrap(ctx context.Context, request BootstrapRequest, providedSecret []byte, network bool) (User, error) {
	if err := validateContext(ctx); err != nil {
		return User{}, err
	}
	metadata, err := m.normalizeAuditMetadata(ctx, request.Audit)
	if err != nil {
		return User{}, err
	}
	if err := validateUsername(request.Username); err != nil {
		if auditErr := m.RecordAuthenticationDenial(ctx, AuthenticationDenialRequest{Method: AuthMethodBootstrap, Reason: "bootstrap_request_rejected", Audit: metadata}); auditErr != nil {
			return User{}, auditErr
		}
		return User{}, err
	}
	if err := validatePasswordInput(request.Password); err != nil {
		if auditErr := m.RecordAuthenticationDenial(ctx, AuthenticationDenialRequest{Method: AuthMethodBootstrap, Reason: "bootstrap_request_rejected", Audit: metadata}); auditErr != nil {
			return User{}, auditErr
		}
		return User{}, err
	}
	m.bootstrapMu.Lock()
	defer m.bootstrapMu.Unlock()
	if m.bootstrapConsumed {
		if err := m.RecordAuthenticationDenial(ctx, AuthenticationDenialRequest{Method: AuthMethodBootstrap, Reason: "bootstrap_already_complete", Audit: metadata}); err != nil {
			return User{}, err
		}
		return User{}, ErrAlreadyInstalled
	}
	if network {
		if len(providedSecret) < hmacKeyLength || len(providedSecret) > maxBootstrapSecret || len(m.bootstrapMAC) != 32 {
			if state, stateErr := m.installState(ctx, m.db); stateErr == nil && state.InstalledAt != nil {
				if err := m.RecordAuthenticationDenial(ctx, AuthenticationDenialRequest{Method: AuthMethodBootstrap, Reason: "bootstrap_already_complete", Audit: metadata}); err != nil {
					return User{}, err
				}
				m.consumeBootstrapSecret()
				return User{}, ErrAlreadyInstalled
			}
			if err := m.RecordAuthenticationDenial(ctx, AuthenticationDenialRequest{Method: AuthMethodBootstrap, Reason: "bootstrap_secret_rejected", Audit: metadata}); err != nil {
				return User{}, err
			}
			return User{}, ErrBootstrapDenied
		}
		provided := keyedHMAC(m.keys.Audit, "bootstrap-config", providedSecret)
		if subtle.ConstantTimeCompare(provided, m.bootstrapMAC) != 1 {
			if state, stateErr := m.installState(ctx, m.db); stateErr == nil && state.InstalledAt != nil {
				if err := m.RecordAuthenticationDenial(ctx, AuthenticationDenialRequest{Method: AuthMethodBootstrap, Reason: "bootstrap_already_complete", Audit: metadata}); err != nil {
					return User{}, err
				}
				m.consumeBootstrapSecret()
				return User{}, ErrAlreadyInstalled
			}
			if err := m.RecordAuthenticationDenial(ctx, AuthenticationDenialRequest{Method: AuthMethodBootstrap, Reason: "bootstrap_secret_rejected", Audit: metadata}); err != nil {
				return User{}, err
			}
			return User{}, ErrBootstrapDenied
		}
	}
	m.mutationMu.Lock()
	defer m.mutationMu.Unlock()
	m.usageMu.Lock()
	defer m.usageMu.Unlock()
	if state, stateErr := m.installState(ctx, m.db); stateErr == nil && state.InstalledAt != nil {
		m.consumeBootstrapSecret()
		return User{}, ErrAlreadyInstalled
	} else if stateErr != nil && stateErr != ErrNotInstalled {
		return User{}, stateErr
	}
	encoded, err := m.password.Hash(ctx, request.Password)
	if err != nil {
		if ctx.Err() != nil {
			return User{}, ctx.Err()
		}
		return User{}, ErrInvalidInput
	}
	now := m.now()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, ErrInternal
	}
	defer rollback(tx)
	if _, err := m.ensureInstallStateTx(ctx, tx, now.UnixMicro()); err != nil {
		return User{}, err
	}
	if err := m.initializeAuditHead(ctx, tx, now); err != nil {
		return User{}, err
	}
	claim, err := tx.ExecContext(ctx, `UPDATE m1_install_state SET installed_at = ?, updated_at = ? WHERE id = 1 AND installed_at IS NULL`, now.UnixMicro(), now.UnixMicro())
	if err != nil {
		return User{}, ErrInternal
	}
	changed, err := claim.RowsAffected()
	if err != nil {
		return User{}, ErrInternal
	}
	if changed != 1 {
		m.consumeBootstrapSecret()
		return User{}, ErrAlreadyInstalled
	}
	var administrators int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_users WHERE role = 'admin'`).Scan(&administrators); err != nil {
		return User{}, ErrInternal
	}
	if administrators != 0 {
		return User{}, ErrAlreadyInstalled
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO m1_users (username, password_hash, reset_required, role, status, auth_version, created_at, updated_at) VALUES (?, ?, '0', 'admin', 'active', 1, ?, ?)`, request.Username, []byte(encoded), now.UnixMicro(), now.UnixMicro())
	if err != nil {
		return User{}, ErrInternal
	}
	userID, err := result.LastInsertId()
	if err != nil || userID <= 0 {
		return User{}, ErrInternal
	}
	user := User{ID: userID, Username: request.Username, Role: "admin", Status: "active", AuthVersion: 1, CreatedAt: now, UpdatedAt: now}
	projection := userAuthorityProjection{ID: userID, Username: request.Username, PasswordHash: []byte(encoded), Role: RoleAdmin, Status: UserStatusActive, AuthVersion: 1, CreatedAt: now.UnixMicro(), UpdatedAt: now.UnixMicro()}
	after := m.userAuthorityAuditState(projection)
	after["key_set_binding"] = m.keySetBinding()
	if err := m.appendAuditTx(ctx, tx, now, auditRecord{ActorUserID: &userID, AuthMethod: AuthMethodBootstrap, Metadata: metadata, Event: auditEvent{
		TargetType: "user", TargetID: fmt.Sprint(userID), Action: "install.bootstrap",
		Result: "success", Reason: "initial_administrator_created",
		After: after,
	}}); err != nil {
		return User{}, err
	}
	p1Active, err := p1SchemaActiveTx(ctx, tx)
	if err != nil {
		return User{}, err
	}
	if p1Active {
		digest, err := m.legacyTokenInventoryDigestTx(ctx, tx)
		if err != nil {
			return User{}, err
		}
		if err := m.appendDefaultP1AuthorityTx(ctx, tx, now, digest, auditRecord{ActorUserID: &userID, AuthMethod: AuthMethodBootstrap, Metadata: metadata}); err != nil {
			return User{}, err
		}
		if err := m.ensureStorageQuotaAccountTx(ctx, tx, userID, now.UnixMicro()); err != nil {
			return User{}, err
		}
	}
	contentActive, err := contentSchemaCleanTx(ctx, tx)
	if err != nil {
		return User{}, err
	}
	if contentActive {
		if err := m.initializeFreshContentAuthorityTx(ctx, tx, now, userID, metadata); err != nil {
			return User{}, err
		}
	}
	shareState, err := shareSchemaStateTx(ctx, tx)
	if err != nil {
		return User{}, err
	}
	switch shareState {
	case shareAuthoritySchemaAbsent:
	case shareAuthoritySchemaDirty:
		return User{}, ErrAuditIntegrity
	case shareAuthoritySchemaClean:
		if err := m.initializeFreshShareAuthorityTx(ctx, tx, now, userID, metadata); err != nil {
			return User{}, err
		}
	default:
		return User{}, ErrAuditIntegrity
	}
	if len(m.operatorHTTPListenerBinding) != 0 {
		listener, err := m.newHTTPListenerProjection(HTTPListenerDisabled, 1, now.UnixMicro())
		if err != nil {
			return User{}, err
		}
		if err := m.insertHTTPListenerProjectionTx(ctx, tx, listener); err != nil {
			return User{}, err
		}
		if err := m.appendHTTPListenerBindAuditTx(ctx, tx, now, listener); err != nil {
			return User{}, err
		}
	}
	if err := commit(tx); err != nil {
		return User{}, err
	}
	m.consumeBootstrapSecret()
	return user, nil
}

func (m *Manager) consumeBootstrapSecret() {
	m.bootstrapConsumed = true
	for i := range m.bootstrapMAC {
		m.bootstrapMAC[i] = 0
	}
	m.bootstrapMAC = nil
}

func (m *Manager) ensureInstallStateTx(ctx context.Context, tx *sql.Tx, now int64) (bool, error) {
	statement := `INSERT OR IGNORE INTO m1_install_state (id, installed_at, global_epoch, created_at, updated_at) VALUES (1, NULL, 0, ?, ?)`
	if m.dialect == migrate.MySQL {
		statement = `INSERT IGNORE INTO m1_install_state (id, installed_at, global_epoch, created_at, updated_at) VALUES (1, NULL, 0, ?, ?)`
	}
	result, err := tx.ExecContext(ctx, statement, now, now)
	if err != nil {
		return false, ErrInternal
	}
	changed, err := result.RowsAffected()
	if err != nil || changed < 0 || changed > 1 {
		return false, ErrInternal
	}
	return changed == 1, nil
}
