package authn

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"strconv"
	"testing"
	"time"

	"go-file/internal/migrate"
)

func TestLegacySealInitializesEmptyP1Authority(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	admin := bootstrapAdmin(t, environment)
	other, _ := addUser(t, environment, "legacy-p1-user", RoleUser)
	session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	legacyToken := createToken(t, environment, session.Session.Actor, "legacy-p1-token", []Scope{ScopeUpload}, nil)
	rewriteAuthorityHistoryAsLegacy(t, environment)
	activateEmptyP1Schema(t, environment)

	tx, err := environment.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	expectedDigest, err := environment.manager.legacyTokenInventoryDigestTx(context.Background(), tx)
	_ = tx.Rollback()
	if err != nil {
		t.Fatal(err)
	}

	maintenance, err := NewMaintenance(legacySealMaintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	defer maintenance.Close()
	newPassword := []byte("new P1 recovery administrator password")
	if err := maintenance.LegacySeal(context.Background(), admin.Username, newPassword); err != nil {
		t.Fatalf("LegacySeal(empty P1) error = %v", err)
	}
	if err := maintenance.VerifyRestoreComplete(context.Background()); err != nil {
		t.Fatalf("VerifyRestoreComplete(empty P1) error = %v", err)
	}

	var users, groups, memberships, overrides, v1Tokens, v2Tokens, scopes, authorities int64
	if err := environment.db.QueryRow(`SELECT (SELECT COUNT(*) FROM m1_users), (SELECT COUNT(*) FROM m3_groups), (SELECT COUNT(*) FROM m3_user_group_memberships), (SELECT COUNT(*) FROM m3_user_policy_overrides), (SELECT COUNT(*) FROM m1_api_tokens), (SELECT COUNT(*) FROM m3_api_tokens), (SELECT COUNT(*) FROM m3_api_token_scopes), (SELECT COUNT(*) FROM m3_api_token_authority)`).
		Scan(&users, &groups, &memberships, &overrides, &v1Tokens, &v2Tokens, &scopes, &authorities); err != nil {
		t.Fatal(err)
	}
	if users != 2 || groups != 2 || memberships != users || overrides != users || v1Tokens != 0 || v2Tokens != 0 || scopes != 0 || authorities != 1 {
		t.Fatalf("P1 seal cardinality users/groups/memberships/overrides/v1/v2/scopes/authority = %d/%d/%d/%d/%d/%d/%d/%d", users, groups, memberships, overrides, v1Tokens, v2Tokens, scopes, authorities)
	}
	var storedDigest, legacyState, v2State, authMethod, reason, requestID, source string
	var actor sql.NullInt64
	var transitionEvent, sealEvent int64
	if err := environment.db.QueryRow(`SELECT a.legacy_inventory_digest, a.legacy_v1_state, a.v2_state, e.event_id, e.actor_user_id, e.auth_method, e.reason, e.request_id, e.source_channel, (SELECT event_id FROM m1_audit_events WHERE action = 'operator.legacy_seal') FROM m3_api_token_authority a JOIN m1_audit_events e ON e.event_id = a.cutover_event_id WHERE a.id = 1`).
		Scan(&storedDigest, &legacyState, &v2State, &transitionEvent, &actor, &authMethod, &reason, &requestID, &source, &sealEvent); err != nil {
		t.Fatal(err)
	}
	if storedDigest != expectedDigest || legacyState != "disabled" || v2State != "enabled" || actor.Valid || authMethod != string(AuthMethodSystem) || reason != "legacy_api_token_authority_disabled" || requestID != p1AuthorityRequestID || source != string(SourceCLI) || transitionEvent <= 0 || sealEvent != transitionEvent+1 {
		t.Fatalf("P1 seal authority digest/state/event = %q/%s/%s/%d/%v/%s/%s/%s/%s/%d", storedDigest, legacyState, v2State, transitionEvent, actor, authMethod, reason, requestID, source, sealEvent)
	}
	var adminGroup, otherGroup string
	if err := environment.db.QueryRow(`SELECT g.system_key FROM m3_user_group_memberships m JOIN m3_groups g ON g.id = m.group_id WHERE m.user_id = ?`, admin.ID).Scan(&adminGroup); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT g.system_key FROM m3_user_group_memberships m JOIN m3_groups g ON g.id = m.group_id WHERE m.user_id = ?`, other.ID).Scan(&otherGroup); err != nil {
		t.Fatal(err)
	}
	if adminGroup != SystemGroupDefaultAdmin || otherGroup != SystemGroupDefaultUser {
		t.Fatalf("P1 seal groups admin/user = %q/%q", adminGroup, otherGroup)
	}
	if _, err := environment.manager.AuthenticateToken(context.Background(), legacyToken.Token, requestAudit(SourceAPI), ScopeUpload); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("AuthenticateToken(sealed legacy token) error = %v", err)
	}
	recovery, err := loginAttempt(environment, admin.Username, newPassword)
	if err != nil {
		t.Fatalf("Login(P1 recovery administrator) error = %v", err)
	}
	policy, err := environment.manager.ResolveEffectivePolicy(context.Background(), recovery.Session.Actor)
	if err != nil || policy.Group.SystemKey == nil || *policy.Group.SystemKey != SystemGroupDefaultAdmin {
		t.Fatalf("ResolveEffectivePolicy(P1 recovery administrator) = %+v, %v", policy, err)
	}
	if _, err := environment.manager.CreateTokenV2(context.Background(), recovery.Session.Actor, CreateTokenV2Request{
		Name: "post-seal-v2", Scopes: []TokenScope{TokenScopeUploadFile}, ExpiresAt: environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb),
	}); err != nil {
		t.Fatalf("CreateTokenV2(after P1 seal) error = %v", err)
	}
}

func TestLegacySealRejectsPartialP1Authority(t *testing.T) {
	environment := newTestEnvironment(t, 2)
	admin := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	legacyToken := createToken(t, environment, session.Session.Actor, "partial-p1-token", []Scope{ScopeUpload}, nil)
	rewriteAuthorityHistoryAsLegacy(t, environment)
	activateEmptyP1Schema(t, environment)
	now := environment.clock.Now().UnixMicro()
	if _, err := environment.db.Exec(`INSERT INTO m3_groups (system_key, name, status, policy_version, can_login, can_upload_web, can_upload_api, can_publish_public, can_create_private_share, can_share_folder, can_create_api_token, storage_quota_bytes, max_file_size_bytes, max_file_count, monthly_egress_bytes, download_bandwidth_bps, max_share_lifetime_seconds, max_share_downloads, created_at, updated_at) VALUES ('default_admin', 'Default administrators', 'active', 1, 1, 1, 1, 1, 1, 1, 1, 0, 0, 0, 0, 0, 0, 0, ?, ?)`, now, now); err != nil {
		t.Fatal(err)
	}
	var beforeHead int64
	var beforePassword []byte
	if err := environment.db.QueryRow(`SELECT last_event_id FROM m1_audit_head WHERE id = 1`).Scan(&beforeHead); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT password_hash FROM m1_users WHERE id = ?`, admin.ID).Scan(&beforePassword); err != nil {
		t.Fatal(err)
	}
	maintenance, err := NewMaintenance(legacySealMaintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	defer maintenance.Close()
	if err := maintenance.LegacySeal(context.Background(), admin.Username, []byte("new recovery administrator password")); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("LegacySeal(partial P1) error = %v, want ErrAuditIntegrity", err)
	}
	var afterHead, groups, tokens, seals int64
	var afterPassword []byte
	if err := environment.db.QueryRow(`SELECT last_event_id FROM m1_audit_head WHERE id = 1`).Scan(&afterHead); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT password_hash FROM m1_users WHERE id = ?`, admin.ID).Scan(&afterPassword); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT (SELECT COUNT(*) FROM m3_groups), (SELECT COUNT(*) FROM m1_api_tokens WHERE id = ?), (SELECT COUNT(*) FROM m1_audit_events WHERE action = 'operator.legacy_seal')`, legacyToken.Metadata.ID).Scan(&groups, &tokens, &seals); err != nil {
		t.Fatal(err)
	}
	if beforeHead != afterHead || !bytes.Equal(beforePassword, afterPassword) || groups != 1 || tokens != 1 || seals != 0 {
		t.Fatalf("partial P1 rejection mutated head/password/groups/tokens/seals = %d/%v/%d/%d/%d", afterHead-beforeHead, !bytes.Equal(beforePassword, afterPassword), groups, tokens, seals)
	}
}

func TestLegacySealUsesExistingP1Authority(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	admin := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	createToken(t, environment, session.Session.Actor, "transitioned-token", []Scope{ScopeUpload}, nil)
	rewriteAuthorityHistoryAsLegacy(t, environment)
	activateEmptyP1Schema(t, environment)
	tx, err := environment.db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := environment.manager.legacyTokenInventoryDigestTx(context.Background(), tx)
	if err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	record := auditRecord{AuthMethod: AuthMethodSystem, Metadata: AuditMetadata{RequestID: p1AuthorityRequestID, Source: SourceCLI}}
	if err := environment.manager.appendDefaultP1AuthorityTx(context.Background(), tx, environment.clock.Now(), digest, record); err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	maintenance, err := NewMaintenance(legacySealMaintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	defer maintenance.Close()
	if err := maintenance.LegacySeal(context.Background(), admin.Username, []byte("new transitioned recovery password")); err != nil {
		t.Fatalf("LegacySeal(existing P1) error = %v", err)
	}
	var groups, authorities, transitions, tokens int64
	if err := environment.db.QueryRow(`SELECT (SELECT COUNT(*) FROM m3_groups), (SELECT COUNT(*) FROM m3_api_token_authority), (SELECT COUNT(*) FROM m1_audit_events WHERE action = 'api_token_authority.transition'), (SELECT COUNT(*) FROM m1_api_tokens)`).Scan(&groups, &authorities, &transitions, &tokens); err != nil {
		t.Fatal(err)
	}
	if groups != 2 || authorities != 1 || transitions != 1 || tokens != 0 {
		t.Fatalf("existing P1 seal groups/authority/transitions/tokens = %d/%d/%d/%d", groups, authorities, transitions, tokens)
	}
	if err := maintenance.VerifyRestoreComplete(context.Background()); err != nil {
		t.Fatalf("VerifyRestoreComplete(existing P1) error = %v", err)
	}
}

func TestLegacySealEstablishesModernAuthorityAndInvalidatesLegacyCapabilities(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	admin := bootstrapAdmin(t, environment)
	other, otherPassword := addUser(t, environment, "legacy-user", RoleUser)
	adminSession := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	token := createToken(t, environment, adminSession.Session.Actor, "legacy-token", []Scope{ScopeUpload}, nil)
	resource := insertStagedResource(t, environment, admin.ID, 0x31)
	share, err := environment.manager.CreateShare(context.Background(), adminSession.Session.Actor, resource.ID, nil, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	rewriteAuthorityHistoryAsLegacy(t, environment)
	if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("VerifyAuditChain(unsealed legacy) error = %v, want ErrAuditIntegrity", err)
	}

	maintenance, err := NewMaintenance(legacySealMaintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	defer maintenance.Close()
	newAdminPassword := []byte("new recovery administrator password")
	if err := maintenance.LegacySeal(context.Background(), admin.Username, newAdminPassword); err != nil {
		t.Fatalf("LegacySeal() error = %v", err)
	}
	if err := maintenance.VerifyRestoreComplete(context.Background()); err != nil {
		t.Fatalf("VerifyRestoreComplete(sealed) error = %v", err)
	}

	var sessions, tokens int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_sessions`).Scan(&sessions); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_api_tokens`).Scan(&tokens); err != nil {
		t.Fatal(err)
	}
	var revoked sql.NullInt64
	if err := environment.db.QueryRow(`SELECT revoked_at FROM m2_resource_shares WHERE id = ?`, share.Metadata.ID).Scan(&revoked); err != nil {
		t.Fatal(err)
	}
	if sessions != 0 || tokens != 0 || !revoked.Valid {
		t.Fatalf("sealed capabilities sessions/tokens/share = %d/%d/%v", sessions, tokens, revoked)
	}
	if _, err := environment.manager.BindActor(context.Background(), adminSession.Session.Actor, requestAudit(SourceWeb)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("BindActor(legacy Session) error = %v, want ErrUnauthenticated", err)
	}
	if _, err := environment.manager.AuthenticateToken(context.Background(), token.Token, requestAudit(SourceAPI), ScopeUpload); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("AuthenticateToken(legacy token) error = %v, want ErrUnauthenticated", err)
	}
	if _, err := environment.manager.ResolveShare(context.Background(), share.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ResolveShare(legacy Share) error = %v, want ErrNotFound", err)
	}

	if _, err := loginAttempt(environment, admin.Username, testPassword); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("Login(old administrator password) error = %v, want ErrInvalidCredentials", err)
	}
	recoverySession, err := loginAttempt(environment, admin.Username, newAdminPassword)
	if err != nil {
		t.Fatalf("Login(recovery password) error = %v", err)
	}
	if _, err := loginAttempt(environment, other.Username, otherPassword); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("Login(old ordinary-user password) error = %v, want ErrInvalidCredentials", err)
	}
	replacement := []byte("replacement ordinary-user password")
	if err := environment.manager.ResetPassword(context.Background(), recoverySession.Session.Actor, ResetUserPasswordRequest{UserID: other.ID, NewPassword: replacement, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatalf("ResetPassword(after seal) error = %v", err)
	}
	if _, err := loginAttempt(environment, other.Username, replacement); err != nil {
		t.Fatalf("Login(reset ordinary user) error = %v", err)
	}
	if _, err := environment.manager.CreateUser(context.Background(), recoverySession.Session.Actor, CreateUserRequest{Username: "post-seal-user", Password: []byte("post seal user password"), Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatalf("CreateUser(after seal) error = %v", err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain(after ordinary transitions) error = %v", err)
	}

	var headBefore, headAfter int64
	if err := environment.db.QueryRow(`SELECT last_event_id FROM m1_audit_head WHERE id = 1`).Scan(&headBefore); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.LegacySeal(context.Background(), admin.Username, newAdminPassword); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("LegacySeal(repeated) error = %v, want ErrAuditIntegrity", err)
	}
	if err := environment.db.QueryRow(`SELECT last_event_id FROM m1_audit_head WHERE id = 1`).Scan(&headAfter); err != nil || headAfter != headBefore {
		t.Fatalf("repeated seal changed audit head %d -> %d, error %v", headBefore, headAfter, err)
	}
	repeated, err := NewMaintenance(legacySealMaintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	defer repeated.Close()
	if err := repeated.LegacySeal(context.Background(), admin.Username, newAdminPassword); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("LegacySeal(new-process repeat) error = %v, want ErrAuditIntegrity", err)
	}
}

func TestLegacySealFailsClosedBeforeMutation(t *testing.T) {
	tests := []struct {
		name   string
		legacy bool
		mutate func(testEnvironment, *Maintenance)
	}{
		{name: "modern installation is not a legacy candidate"},
		{name: "tampered audit event", legacy: true, mutate: func(environment testEnvironment, _ *Maintenance) {
			_, _ = environment.db.Exec(`UPDATE m1_audit_events SET event_hash = ? WHERE event_id = 1`, bytes.Repeat([]byte{0x91}, sha256.Size))
		}},
		{name: "wrong audit key", legacy: true, mutate: func(_ testEnvironment, maintenance *Maintenance) {
			maintenance.manager.keys.Audit.Material[0] ^= 0xff
		}},
		{name: "unknown recovery administrator", legacy: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			environment := newTestEnvironment(t, 2)
			admin := bootstrapAdmin(t, environment)
			if test.legacy {
				rewriteAuthorityHistoryAsLegacy(t, environment)
			}
			maintenance, err := NewMaintenance(legacySealMaintenanceOptions(environment))
			if err != nil {
				t.Fatal(err)
			}
			defer maintenance.Close()
			if test.mutate != nil {
				test.mutate(environment, maintenance)
			}
			username := admin.Username
			if test.name == "unknown recovery administrator" {
				username = "missing-admin"
			}
			var beforeHash []byte
			if err := environment.db.QueryRow(`SELECT password_hash FROM m1_users WHERE id = ?`, admin.ID).Scan(&beforeHash); err != nil {
				t.Fatal(err)
			}
			if err := maintenance.LegacySeal(context.Background(), username, []byte("new recovery administrator password")); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("LegacySeal() error = %v, want ErrAuditIntegrity", err)
			}
			var afterHash []byte
			var seals int64
			if err := environment.db.QueryRow(`SELECT password_hash FROM m1_users WHERE id = ?`, admin.ID).Scan(&afterHash); err != nil {
				t.Fatal(err)
			}
			if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'operator.legacy_seal'`).Scan(&seals); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(beforeHash, afterHash) || seals != 0 {
				t.Fatalf("failed seal mutated authority: password changed=%v seal events=%d", !bytes.Equal(beforeHash, afterHash), seals)
			}
		})
	}
}

func TestLegacySealSelectsOnlyAuthenticatedActiveAdministrator(t *testing.T) {
	t.Run("modern authority-bound administrator", func(t *testing.T) {
		environment := newTestEnvironment(t, 4)
		bootstrap := bootstrapAdmin(t, environment)
		recovery, _ := addUser(t, environment, "recovery-admin", RoleAdmin)
		rewriteAuthorityHistoryAsLegacy(t, environment)
		maintenance, err := NewMaintenance(legacySealMaintenanceOptions(environment))
		if err != nil {
			t.Fatal(err)
		}
		defer maintenance.Close()
		if err := maintenance.LegacySeal(context.Background(), recovery.Username, []byte("new recovery administrator password")); err != nil {
			t.Fatalf("LegacySeal(second administrator) error = %v", err)
		}
		var bootstrapRole string
		var bootstrapReset int64
		if err := environment.db.QueryRow(`SELECT role, reset_required FROM m1_users WHERE id = ?`, bootstrap.ID).Scan(&bootstrapRole, &bootstrapReset); err != nil {
			t.Fatal(err)
		}
		var recoveryRole, recoveryStatus string
		var recoveryReset int64
		if err := environment.db.QueryRow(`SELECT role, status, reset_required FROM m1_users WHERE id = ?`, recovery.ID).Scan(&recoveryRole, &recoveryStatus, &recoveryReset); err != nil {
			t.Fatal(err)
		}
		if bootstrapRole != RoleUser || bootstrapReset != 1 || recoveryRole != RoleAdmin || recoveryStatus != UserStatusActive || recoveryReset != 0 {
			t.Fatalf("sealed roles bootstrap=%s/%d recovery=%s/%s/%d", bootstrapRole, bootstrapReset, recoveryRole, recoveryStatus, recoveryReset)
		}
		if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
			t.Fatalf("VerifyAuditChain(second administrator) error = %v", err)
		}
	})

	t.Run("unbound role field cannot mint administrator", func(t *testing.T) {
		environment := newTestEnvironment(t, 2)
		bootstrapAdmin(t, environment)
		user, _ := addUser(t, environment, "unbound-admin", RoleUser)
		rewriteAuthorityHistoryAsLegacy(t, environment)
		if _, err := environment.db.Exec(`UPDATE m1_users SET role = 'admin' WHERE id = ?`, user.ID); err != nil {
			t.Fatal(err)
		}
		maintenance, err := NewMaintenance(legacySealMaintenanceOptions(environment))
		if err != nil {
			t.Fatal(err)
		}
		defer maintenance.Close()
		if err := maintenance.LegacySeal(context.Background(), user.Username, []byte("new recovery administrator password")); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("LegacySeal(unbound role) error = %v, want ErrAuditIntegrity", err)
		}
		var seals int64
		if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'operator.legacy_seal'`).Scan(&seals); err != nil || seals != 0 {
			t.Fatalf("unbound role seal events = %d, %v; want 0", seals, err)
		}
	})
}

func TestLegacySealDoesNotReviveBootstrapAdministrator(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(testEnvironment, User, Actor) error
		tamper string
	}{
		{
			name: "demoted",
			mutate: func(environment testEnvironment, bootstrap User, actor Actor) error {
				_, err := environment.manager.DemoteUser(context.Background(), actor, UserMutationRequest{UserID: bootstrap.ID, Audit: requestAudit(SourceWeb)})
				return err
			},
			tamper: `UPDATE m1_users SET role = 'admin' WHERE id = ?`,
		},
		{
			name: "disabled",
			mutate: func(environment testEnvironment, bootstrap User, actor Actor) error {
				return environment.manager.DisableUser(context.Background(), actor, UserMutationRequest{UserID: bootstrap.ID, Audit: requestAudit(SourceWeb)})
			},
			tamper: `UPDATE m1_users SET status = 'active' WHERE id = ?`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			environment := newTestEnvironment(t, 4)
			bootstrap := bootstrapAdmin(t, environment)
			backup, backupPassword := addUser(t, environment, "backup-admin", RoleAdmin)
			backupSession := beginAndLogin(t, environment, backup.Username, backupPassword, SourceWeb)
			if err := test.mutate(environment, bootstrap, backupSession.Session.Actor); err != nil {
				t.Fatalf("authenticated bootstrap transition error = %v", err)
			}
			rewriteAuthorityHistoryAsLegacy(t, environment)
			if _, err := environment.db.Exec(test.tamper, bootstrap.ID); err != nil {
				t.Fatal(err)
			}
			maintenance, err := NewMaintenance(legacySealMaintenanceOptions(environment))
			if err != nil {
				t.Fatal(err)
			}
			defer maintenance.Close()
			if err := maintenance.LegacySeal(context.Background(), bootstrap.Username, []byte("new recovery administrator password")); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("LegacySeal(%s bootstrap) error = %v, want ErrAuditIntegrity", test.name, err)
			}
			var seals int64
			if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'operator.legacy_seal'`).Scan(&seals); err != nil || seals != 0 {
				t.Fatalf("%s bootstrap seal events = %d, %v; want 0", test.name, seals, err)
			}
		})
	}
}

func legacySealMaintenanceOptions(environment testEnvironment) MaintenanceOptions {
	options := maintenanceOptions(environment)
	options.Random = randReader{}
	options.PasswordHasher = environment.manager.password
	return options
}

func loginAttempt(environment testEnvironment, username string, passwordValue []byte) (SessionCredentials, error) {
	metadata := requestAudit(SourceWeb)
	preauth, err := environment.manager.BeginLogin(context.Background(), metadata)
	if err != nil {
		return SessionCredentials{}, err
	}
	return environment.manager.Login(context.Background(), LoginRequest{
		Username: username, Password: passwordValue, PreAuthCookie: preauth.Cookie.Value, PreAuthCSRF: preauth.CSRFToken, Audit: metadata,
	})
}

func rewriteAuthorityHistoryAsLegacy(t *testing.T, environment testEnvironment) {
	t.Helper()
	type event struct {
		id         int64
		occurred   int64
		actor      sql.NullInt64
		method     string
		targetType string
		targetID   string
		action     string
		result     string
		reason     string
		requestID  string
		source     string
		before     map[string]interface{}
		after      map[string]interface{}
	}
	tx, err := environment.db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer rollback(tx)
	rows, err := tx.Query(`SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json FROM m1_audit_events ORDER BY event_id`)
	if err != nil {
		t.Fatal(err)
	}
	events := make([]event, 0)
	for rows.Next() {
		var item event
		var beforeJSON, afterJSON string
		if err := rows.Scan(&item.id, &item.occurred, &item.actor, &item.method, &item.targetType, &item.targetID, &item.action, &item.result, &item.reason, &item.requestID, &item.source, &beforeJSON, &afterJSON); err != nil ||
			decodeCanonicalObject(beforeJSON, &item.before) != nil || decodeCanonicalObject(afterJSON, &item.after) != nil {
			_ = rows.Close()
			t.Fatalf("read audit event for legacy rewrite: %v", err)
		}
		events = append(events, item)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		t.Fatal(err)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	previous := make([]byte, sha256.Size)
	var lastID, lastOccurred int64
	var lastHash []byte
	for _, item := range events {
		var actor *int64
		if item.actor.Valid {
			value := item.actor.Int64
			actor = &value
		}
		record := auditRecord{ActorUserID: actor, AuthMethod: AuthMethod(item.method), Metadata: AuditMetadata{RequestID: item.requestID, Source: Source(item.source)}, Event: auditEvent{
			TargetType: item.targetType, TargetID: item.targetID, Action: item.action, Result: item.result, Reason: item.reason, Before: item.before, After: item.after,
		}}
		switch item.action {
		case "install.bootstrap":
			username, _ := auditStringField(item.after, "username")
			role, _ := auditStringField(item.after, "role")
			status, _ := auditStringField(item.after, "status")
			record.Event.After = map[string]interface{}{"role": role, "status": status, "username": username}
		case "session.login":
			userID, userOK := auditIntegerField(item.after, "user_id")
			preauthID, preauthOK := auditIntegerField(item.after, "preauth_session_id")
			if !preauthOK {
				preauthID, preauthOK = auditPositiveDecimal(item.targetID)
			}
			if !userOK || !preauthOK || preauthID <= 0 {
				t.Fatalf("session.login %d lacks a valid legacy bridge", item.id)
			}
			record.Event.After = map[string]interface{}{"preauth_session_id": preauthID, "user_id": userID}
		case "token.create":
			userID, _ := auditIntegerField(item.after, "user_id")
			authVersion, _ := auditIntegerField(item.after, "auth_version")
			scopes, _ := auditStringField(item.after, "scopes")
			record.Event.After = map[string]interface{}{"auth_version": authVersion, "scopes": scopes, "user_id": userID}
		}
		_, beforeJSON, afterJSON, canonical, err := canonicalHistoricalAuditEvent(item.id, fromMicros(item.occurred), record)
		if err != nil {
			t.Fatalf("canonical legacy event %d/%s: %v", item.id, item.action, err)
		}
		eventHash := keyedHMAC(environment.keys.Audit, "audit-event", previous, canonical)
		if _, err := tx.Exec(`UPDATE m1_audit_events SET before_json = ?, after_json = ?, previous_hash = ?, event_hash = ? WHERE event_id = ?`, beforeJSON, afterJSON, previous, eventHash, item.id); err != nil {
			t.Fatal(err)
		}
		previous = eventHash
		lastID, lastOccurred, lastHash = item.id, item.occurred, eventHash
	}
	if lastID <= 0 {
		t.Fatal("legacy fixture has no audit events")
	}
	if _, err := tx.Exec(`UPDATE m1_audit_head SET last_event_id = ?, last_event_hash = ?, anchor_hmac = ?, updated_at = ? WHERE id = 1`, lastID, lastHash, environment.manager.auditAnchor(lastID, lastHash), lastOccurred); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func activateEmptyP1Schema(t *testing.T, environment testEnvironment) {
	t.Helper()
	migration := migrate.Catalog()[6]
	statements, err := migration.Statements(migrate.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := environment.db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, statement := range statements {
		if _, err := tx.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	checksum, err := migration.Checksum(migrate.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`INSERT INTO schema_migrations (version, name, checksum, dirty, applied_at) VALUES (?, ?, ?, 0, ?)`, migration.Version(), migration.Name(), checksum, migration.Version()); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func TestLegacySealEventIDsRemainCanonicalDecimal(t *testing.T) {
	environment := newTestEnvironment(t, 2)
	admin := bootstrapAdmin(t, environment)
	rewriteAuthorityHistoryAsLegacy(t, environment)
	maintenance, err := NewMaintenance(legacySealMaintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	defer maintenance.Close()
	if err := maintenance.LegacySeal(context.Background(), admin.Username, []byte("new recovery administrator password")); err != nil {
		t.Fatal(err)
	}
	var targetID string
	if err := environment.db.QueryRow(`SELECT target_id FROM m1_audit_events WHERE action = 'user.authority_seal'`).Scan(&targetID); err != nil {
		t.Fatal(err)
	}
	if targetID != strconv.FormatInt(admin.ID, 10) {
		t.Fatalf("authority seal target ID = %q, want %d", targetID, admin.ID)
	}
}
