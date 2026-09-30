package authn

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"go-file/internal/intake"
	"go-file/internal/migrate"
)

func TestValidateP1AuditSchemaRejectsMalformedState(t *testing.T) {
	actorID := int64(7)
	metadata := AuditMetadata{RequestID: "p1-schema-test", Source: SourceWeb}
	groupState := map[string]interface{}{
		"binding": strings.Repeat("a", 64), "created_at": int64(1), "policy_version": int64(1),
		"status": GroupStatusActive, "updated_at": int64(1),
	}
	validGroup := auditRecord{ActorUserID: &actorID, AuthMethod: AuthMethodSession, Metadata: metadata, Event: auditEvent{
		TargetType: "group", TargetID: "1", Action: "group.create", Result: "success", Reason: "group_created", After: groupState,
	}}
	if !validateP1AuditSchema(validGroup) {
		t.Fatal("valid Group state was rejected")
	}
	invalidGroup := validGroup
	invalidGroup.Event.After = cloneAuditState(groupState)
	invalidGroup.Event.After["policy_version"] = "1"
	if validateP1AuditSchema(invalidGroup) {
		t.Fatal("string Group policy_version was accepted")
	}

	tokenBefore := map[string]interface{}{
		"auth_version": int64(2), "binding": strings.Repeat("b", 64), "created_at": int64(1),
		"expires_at": int64(1) + time.Hour.Microseconds(), "last_used_at": nil, "revoked_at": nil,
		"scopes": "publish:public,upload:file", "user_id": actorID,
	}
	validCreate := auditRecord{ActorUserID: &actorID, AuthMethod: AuthMethodSession, Metadata: metadata, Event: auditEvent{
		TargetType: "credential_v2", TargetID: "9", Action: "credential_v2.create", Result: "success",
		Reason: "api_credential_v2_created", After: tokenBefore,
	}}
	if !validateP1AuditSchema(validCreate) {
		t.Fatal("valid Token v2 create state was rejected")
	}
	invalidScopes := validCreate
	invalidScopes.Event.After = cloneAuditState(tokenBefore)
	invalidScopes.Event.After["scopes"] = "upload:file,publish:public"
	if validateP1AuditSchema(invalidScopes) {
		t.Fatal("non-canonical Token v2 scopes were accepted")
	}

	tokenAfter := cloneAuditState(tokenBefore)
	tokenAfter["binding"] = strings.Repeat("c", 64)
	tokenAfter["revoked_at"] = int64(2)
	missingActor := auditRecord{AuthMethod: AuthMethodSession, Metadata: metadata, Event: auditEvent{
		TargetType: "credential_v2", TargetID: "9", Action: "credential_v2.revoke", Result: "success",
		Reason: "api_credential_v2_revoked", Before: tokenBefore, After: tokenAfter,
	}}
	if validateP1AuditSchema(missingActor) {
		t.Fatal("Token v2 self-revocation without an actor was accepted")
	}
}

func TestCanonicalTokenV2ExpiryUsesStoredPrecision(t *testing.T) {
	now := time.Unix(1_700_000_000, 500).UTC()
	for _, requested := range []time.Time{time.Time{}, now.Add(400 * time.Nanosecond), now.Add(-time.Nanosecond), now.Add(TokenMaxLifetime + time.Microsecond)} {
		if _, err := canonicalTokenV2Expiry(now, requested); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("canonicalTokenV2Expiry(%v) error = %v, want ErrInvalidInput", requested, err)
		}
	}
	expires, err := canonicalTokenV2Expiry(now, now.Add(TokenMaxLifetime))
	if err != nil {
		t.Fatalf("canonicalTokenV2Expiry(exact maximum) error = %v", err)
	}
	created := fromMicros(now.UnixMicro())
	if expires != created.Add(TokenMaxLifetime) {
		t.Fatalf("canonical expiry = %v, want %v", expires, created.Add(TokenMaxLifetime))
	}
}

func cloneAuditState(value map[string]interface{}) map[string]interface{} {
	clone := make(map[string]interface{}, len(value))
	for name, item := range value {
		clone[name] = item
	}
	return clone
}

func TestP1FreshBootstrapEstablishesAuthority(t *testing.T) {
	environment := newP1TestEnvironment(t, 4)
	admin := bootstrapAdmin(t, environment)

	var firstAction string
	if err := environment.db.QueryRow(`SELECT action FROM m1_audit_events ORDER BY event_id LIMIT 1`).Scan(&firstAction); err != nil {
		t.Fatal(err)
	}
	if firstAction != "install.bootstrap" {
		t.Fatalf("first audit action = %q, want install.bootstrap", firstAction)
	}
	var groups, memberships, overrides, authorities int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m3_groups`).Scan(&groups); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m3_user_group_memberships WHERE user_id = ?`, admin.ID).Scan(&memberships); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m3_user_policy_overrides WHERE user_id = ?`, admin.ID).Scan(&overrides); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m3_api_token_authority WHERE legacy_v1_state = 'disabled' AND v2_state = 'enabled'`).Scan(&authorities); err != nil {
		t.Fatal(err)
	}
	if groups != 2 || memberships != 1 || overrides != 1 || authorities != 1 {
		t.Fatalf("P1 bootstrap cardinality groups=%d memberships=%d overrides=%d authorities=%d", groups, memberships, overrides, authorities)
	}

	session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	policy, err := environment.manager.ResolveEffectivePolicy(context.Background(), session.Session.Actor)
	if err != nil {
		t.Fatalf("ResolveEffectivePolicy() error = %v", err)
	}
	if policy.UserID != admin.ID || policy.Group.SystemKey == nil || *policy.Group.SystemKey != SystemGroupDefaultAdmin ||
		policy.Group.Status != GroupStatusActive || policy.OverridePolicyVersion != 1 || policy.Capabilities != allPolicyCapabilities() {
		t.Fatalf("fresh administrator policy = %+v", policy)
	}
	if policy.NumericLimits.MaxFileSizeBytes != intake.HardMaxFileSize || policy.NumericLimits.MaxShareLifetimeSeconds != MaxShareLifetimeSeconds ||
		policy.SystemHardLimits.MaxFileSizeBytes != intake.HardMaxFileSize || policy.SystemHardLimits.MaxShareLifetimeSeconds != MaxShareLifetimeSeconds {
		t.Fatalf("fresh system limits = effective %+v hard %+v", policy.NumericLimits, policy.SystemHardLimits)
	}
	if _, err := environment.manager.CreateToken(context.Background(), session.Session.Actor, CreateTokenRequest{
		Name: "legacy", Scopes: []Scope{ScopeUpload}, ExpiresAt: environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb),
	}); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("CreateToken(v1 after cutoff) error = %v, want ErrPermissionDenied", err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain() error = %v", err)
	}
}

func TestP1PolicyCASAndLastAdministratorProtection(t *testing.T) {
	environment := newP1TestEnvironment(t, 4)
	admin := bootstrapAdmin(t, environment)
	adminSession := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)

	group, err := environment.manager.CreateGroup(context.Background(), adminSession.Session.Actor, CreateGroupRequest{
		Name: "Limited users", Status: GroupStatusActive, Capabilities: allPolicyCapabilities(),
		NumericLimits: PolicyLimits{MaxFileSizeBytes: 4096}, Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatalf("CreateGroup() error = %v", err)
	}
	user, err := environment.manager.CreateUserInGroup(context.Background(), adminSession.Session.Actor, CreateUserRequest{
		Username: "limited-user", Password: []byte("limited user secure password"), GroupID: group.ID, Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatalf("CreateUserInGroup() error = %v", err)
	}
	userSession := beginAndLogin(t, environment, user.Username, []byte("limited user secure password"), SourceWeb)
	policy, err := environment.manager.ResolveEffectivePolicy(context.Background(), userSession.Session.Actor)
	if err != nil || policy.Group.ID != group.ID || policy.NumericLimits.MaxFileSizeBytes != 4096 {
		t.Fatalf("inherited policy = %+v, %v", policy, err)
	}

	canUpload := false
	maxFileSize := int64(1024)
	override, err := environment.manager.ReplaceUserPolicyOverride(context.Background(), adminSession.Session.Actor, ReplaceUserPolicyOverrideRequest{
		UserID: user.ID, ExpectedPolicyVersion: 1,
		Capabilities:  NullablePolicyCapabilities{CanUploadWeb: &canUpload},
		NumericLimits: NullablePolicyLimits{MaxFileSizeBytes: &maxFileSize}, Audit: requestAudit(SourceWeb),
	})
	if err != nil || override.PolicyVersion != 2 {
		t.Fatalf("ReplaceUserPolicyOverride() = %+v, %v", override, err)
	}
	if _, err := environment.manager.ReplaceUserPolicyOverride(context.Background(), adminSession.Session.Actor, ReplaceUserPolicyOverrideRequest{
		UserID: user.ID, ExpectedPolicyVersion: 1, Audit: requestAudit(SourceWeb),
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale ReplaceUserPolicyOverride() error = %v, want ErrConflict", err)
	}
	policy, err = environment.manager.ResolveEffectivePolicy(context.Background(), userSession.Session.Actor)
	if err != nil || policy.Capabilities.CanUploadWeb || policy.NumericLimits.MaxFileSizeBytes != maxFileSize || policy.OverridePolicyVersion != 2 {
		t.Fatalf("overridden policy = %+v, %v", policy, err)
	}
	if _, err := environment.manager.AuthorizeWebUpload(context.Background(), userSession.Session.Actor, 1); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("AuthorizeWebUpload(disabled) error = %v, want ErrPermissionDenied", err)
	}

	adminPolicy, err := environment.manager.ResolveEffectivePolicy(context.Background(), adminSession.Session.Actor)
	if err != nil {
		t.Fatal(err)
	}
	adminGroup, err := environment.manager.GetGroup(context.Background(), adminSession.Session.Actor, adminPolicy.Group.ID)
	if err != nil {
		t.Fatal(err)
	}
	disabled := adminGroup
	disabled.Capabilities.CanLogin = false
	if _, err := environment.manager.ReplaceGroup(context.Background(), adminSession.Session.Actor, ReplaceGroupRequest{
		GroupID: adminGroup.ID, ExpectedPolicyVersion: adminGroup.PolicyVersion, Name: disabled.Name, Status: disabled.Status,
		Capabilities: disabled.Capabilities, NumericLimits: disabled.NumericLimits, Audit: requestAudit(SourceWeb),
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("ReplaceGroup(last administrator login) error = %v, want ErrConflict", err)
	}
	current, err := environment.manager.GetGroup(context.Background(), adminSession.Session.Actor, adminGroup.ID)
	if err != nil || current.PolicyVersion != adminGroup.PolicyVersion || !current.Capabilities.CanLogin {
		t.Fatalf("rejected administrator Group mutation persisted: %+v, %v", current, err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain() error = %v", err)
	}
}

func TestP1TokenV2LifecycleAndScopeAuthority(t *testing.T) {
	environment := newP1TestEnvironment(t, 4)
	admin := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)

	if _, err := environment.manager.CreateTokenV2(context.Background(), session.Session.Actor, CreateTokenV2Request{
		Name: "duplicate", Scopes: []TokenScope{TokenScopeUploadFile, TokenScopeUploadFile},
		ExpiresAt: environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb),
	}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("CreateTokenV2(duplicate scope) error = %v, want ErrInvalidInput", err)
	}
	if _, err := environment.manager.CreateTokenV2(context.Background(), session.Session.Actor, CreateTokenV2Request{
		Name: "too-long", Scopes: []TokenScope{TokenScopeUploadFile},
		ExpiresAt: environment.clock.Now().Add(TokenMaxLifetime + time.Microsecond), Audit: requestAudit(SourceWeb),
	}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("CreateTokenV2(long expiry) error = %v, want ErrInvalidInput", err)
	}

	credentials, err := environment.manager.CreateTokenV2(context.Background(), session.Session.Actor, CreateTokenV2Request{
		Name: "automation", Scopes: []TokenScope{TokenScopeUploadFile, TokenScopePublishPublic},
		ExpiresAt: environment.clock.Now().Add(24 * time.Hour), Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatalf("CreateTokenV2() error = %v", err)
	}
	if !strings.HasPrefix(credentials.Secret, tokenV2Prefix) || len(credentials.Metadata.Scopes) != 2 || credentials.Metadata.Scopes[0] != TokenScopePublishPublic || credentials.Metadata.Scopes[1] != TokenScopeUploadFile {
		t.Fatalf("Token v2 credentials = %+v", credentials)
	}
	rows, err := environment.db.Query(`SELECT scope FROM m3_api_token_scopes WHERE token_id = ? ORDER BY CASE scope WHEN 'publish:public' THEN 1 WHEN 'upload:file' THEN 2 WHEN 'upload:image' THEN 3 ELSE 4 END`, credentials.Metadata.ID)
	if err != nil {
		t.Fatal(err)
	}
	var storedScopes []string
	for rows.Next() {
		var scope string
		if err := rows.Scan(&scope); err != nil {
			_ = rows.Close()
			t.Fatal(err)
		}
		storedScopes = append(storedScopes, scope)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		t.Fatal(err)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	if strings.Join(storedScopes, ",") != "publish:public,upload:file" {
		t.Fatalf("stored Token v2 scopes = %v", storedScopes)
	}
	principal, err := environment.manager.AuthenticateTokenV2(context.Background(), credentials.Secret, requestAudit(SourceAPI), TokenScopeUploadFile)
	if err != nil || principal.TokenID != credentials.Metadata.ID || principal.UserID != admin.ID {
		t.Fatalf("AuthenticateTokenV2() = %+v, %v", principal, err)
	}
	if _, err := environment.manager.AuthorizeCapability(context.Background(), principal.Actor, CapabilityUploadAPI); err != nil {
		t.Fatalf("AuthorizeCapability(upload API) error = %v", err)
	}
	if _, err := environment.manager.AuthorizeCapability(context.Background(), principal.Actor, CapabilityCreatePrivateShare); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("AuthorizeCapability(scope-incompatible) error = %v, want ErrPermissionDenied", err)
	}
	if _, err := environment.manager.ResolveEffectivePolicy(context.Background(), principal.Actor); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("ResolveEffectivePolicy(Bearer) error = %v, want ErrUnauthenticated", err)
	}
	if _, err := environment.manager.ListTokensV2(context.Background(), principal.Actor, PageRequest{}); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("ListTokensV2(Bearer) error = %v, want ErrUnauthenticated", err)
	}
	page, err := environment.manager.ListTokensV2(context.Background(), session.Session.Actor, PageRequest{})
	if err != nil || len(page.Tokens) != 1 || page.Tokens[0].ID != credentials.Metadata.ID {
		t.Fatalf("ListTokensV2() = %+v, %v", page, err)
	}
	if err := environment.manager.RevokeTokenV2(context.Background(), session.Session.Actor, RevokeTokenV2Request{TokenID: credentials.Metadata.ID, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatalf("RevokeTokenV2() error = %v", err)
	}
	if err := environment.manager.RevokeTokenV2(context.Background(), session.Session.Actor, RevokeTokenV2Request{TokenID: credentials.Metadata.ID, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatalf("idempotent RevokeTokenV2() error = %v", err)
	}
	if _, err := environment.manager.AuthenticateTokenV2(context.Background(), credentials.Secret, requestAudit(SourceAPI)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("AuthenticateTokenV2(revoked) error = %v, want ErrUnauthenticated", err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain() error = %v", err)
	}
}

func TestAuthenticateTokenV2PolicyDenials(t *testing.T) {
	environment := newP1TestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	adminSession := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	var userGroupID int64
	if err := environment.db.QueryRow(`SELECT id FROM m3_groups WHERE system_key = 'default_user'`).Scan(&userGroupID); err != nil {
		t.Fatal(err)
	}
	userPassword := []byte("token policy user secure password")
	user, err := environment.manager.CreateUserInGroup(context.Background(), adminSession.Session.Actor, CreateUserRequest{
		Username: "token-policy-user", Password: userPassword, GroupID: userGroupID, Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	userSession := beginAndLogin(t, environment, user.Username, userPassword, SourceWeb)
	token, err := environment.manager.CreateTokenV2(context.Background(), userSession.Session.Actor, CreateTokenV2Request{
		Name: "policy token", Scopes: []TokenScope{TokenScopeUploadFile}, ExpiresAt: environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.AuthenticateTokenV2(context.Background(), token.Secret, requestAudit(SourceAPI)); err != nil {
		t.Fatalf("AuthenticateTokenV2(baseline) error = %v", err)
	}
	policyContext, cancelPolicy := context.WithCancel(context.Background())
	clock := environment.manager.clock
	environment.manager.clock = func() time.Time {
		cancelPolicy()
		return clock()
	}
	_, policyErr := environment.manager.AuthenticateTokenV2(policyContext, token.Secret, requestAudit(SourceAPI))
	environment.manager.clock = clock
	if !errors.Is(policyErr, ErrInternal) {
		t.Fatalf("AuthenticateTokenV2(effective policy failure) error = %v, want ErrInternal", policyErr)
	}

	group, err := environment.manager.GetGroup(context.Background(), adminSession.Session.Actor, userGroupID)
	if err != nil {
		t.Fatal(err)
	}
	disabled, err := environment.manager.ReplaceGroup(context.Background(), adminSession.Session.Actor, ReplaceGroupRequest{
		GroupID: group.ID, ExpectedPolicyVersion: group.PolicyVersion, Name: group.Name, Status: GroupStatusDisabled,
		Capabilities: group.Capabilities, NumericLimits: group.NumericLimits, Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.AuthenticateTokenV2(context.Background(), token.Secret, requestAudit(SourceAPI)); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("AuthenticateTokenV2(disabled Group) error = %v, want ErrPermissionDenied", err)
	}
	group, err = environment.manager.ReplaceGroup(context.Background(), adminSession.Session.Actor, ReplaceGroupRequest{
		GroupID: disabled.ID, ExpectedPolicyVersion: disabled.PolicyVersion, Name: disabled.Name, Status: GroupStatusActive,
		Capabilities: disabled.Capabilities, NumericLimits: disabled.NumericLimits, Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.AuthenticateTokenV2(context.Background(), token.Secret, requestAudit(SourceAPI)); err != nil {
		t.Fatalf("AuthenticateTokenV2(restored Group) error = %v", err)
	}

	canLogin := false
	if _, err := environment.manager.ReplaceUserPolicyOverride(context.Background(), adminSession.Session.Actor, ReplaceUserPolicyOverrideRequest{
		UserID: user.ID, ExpectedPolicyVersion: 1, Capabilities: NullablePolicyCapabilities{CanLogin: &canLogin}, Audit: requestAudit(SourceWeb),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.AuthenticateTokenV2(context.Background(), token.Secret, requestAudit(SourceAPI)); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("AuthenticateTokenV2(effective can_login=false) error = %v, want ErrPermissionDenied", err)
	}
	environment.clock.Set(environment.clock.Now().Add(2 * time.Hour))
	if _, err := environment.manager.AuthenticateTokenV2(context.Background(), token.Secret, requestAudit(SourceAPI)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("AuthenticateTokenV2(expired with denied policy) error = %v, want ErrUnauthenticated", err)
	}
}

func TestP1TokenV2ScopeTamperFailsClosed(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*sql.DB, int64) error
	}{
		{
			name: "delete",
			mutate: func(db *sql.DB, tokenID int64) error {
				_, err := db.Exec(`DELETE FROM m3_api_token_scopes WHERE token_id = ? AND scope = 'upload:file'`, tokenID)
				return err
			},
		},
		{
			name: "replace",
			mutate: func(db *sql.DB, tokenID int64) error {
				_, err := db.Exec(`UPDATE m3_api_token_scopes SET scope = 'upload:image' WHERE token_id = ? AND scope = 'upload:file'`, tokenID)
				return err
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			environment := newP1TestEnvironment(t, 4)
			admin := bootstrapAdmin(t, environment)
			session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
			credentials, err := environment.manager.CreateTokenV2(context.Background(), session.Session.Actor, CreateTokenV2Request{
				Name: "tamper target", Scopes: []TokenScope{TokenScopeUploadFile, TokenScopePublishPublic},
				ExpiresAt: environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb),
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := test.mutate(environment.db, credentials.Metadata.ID); err != nil {
				t.Fatal(err)
			}
			if _, err := environment.manager.AuthenticateTokenV2(context.Background(), credentials.Secret, requestAudit(SourceAPI)); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("AuthenticateTokenV2(scope %s) error = %v, want ErrAuditIntegrity", test.name, err)
			}
			if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("VerifyAuditChain(scope %s) error = %v, want ErrAuditIntegrity", test.name, err)
			}
		})
	}
}

func TestP1LegacyTokenAuthorityTransitionCutsOffV1(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	admin := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	legacy := createToken(t, environment, session.Session.Actor, "legacy", []Scope{ScopeUpload}, nil)
	if _, err := environment.manager.AuthenticateToken(context.Background(), legacy.Token, requestAudit(SourceAPI), ScopeUpload); err != nil {
		t.Fatalf("AuthenticateToken(before transition) error = %v", err)
	}
	var beforeLastUse sql.NullInt64
	if err := environment.db.QueryRow(`SELECT last_used_at FROM m1_api_tokens WHERE id = ?`, legacy.Metadata.ID).Scan(&beforeLastUse); err != nil {
		t.Fatal(err)
	}

	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	digest, err := migrate.InspectLegacyTokenAuthorityTransition(context.Background(), environment.db, migrate.SQLite, maintenance.LegacyTokenAuthorityTransitionOperation(""))
	if err != nil {
		t.Fatalf("InspectLegacyTokenAuthorityTransition() error = %v", err)
	}
	if err := migrate.ApplyLegacyTokenAuthorityTransition(context.Background(), environment.db, migrate.SQLite, maintenance.LegacyTokenAuthorityTransitionOperation(digest)); err != nil {
		t.Fatalf("ApplyLegacyTokenAuthorityTransition() error = %v", err)
	}
	if _, err := environment.manager.AuthenticateToken(context.Background(), legacy.Token, requestAudit(SourceAPI), ScopeUpload); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("AuthenticateToken(after transition) error = %v, want ErrUnauthenticated", err)
	}
	var afterLastUse sql.NullInt64
	if err := environment.db.QueryRow(`SELECT last_used_at FROM m1_api_tokens WHERE id = ?`, legacy.Metadata.ID).Scan(&afterLastUse); err != nil {
		t.Fatal(err)
	}
	if beforeLastUse != afterLastUse {
		t.Fatalf("v1 last_used_at changed after cutoff: before=%v after=%v", beforeLastUse, afterLastUse)
	}
	policy, err := environment.manager.ResolveEffectivePolicy(context.Background(), session.Session.Actor)
	if err != nil || policy.Group.SystemKey == nil || *policy.Group.SystemKey != SystemGroupDefaultAdmin {
		t.Fatalf("transitioned Session policy = %+v, %v", policy, err)
	}
	if _, err := environment.manager.CreateTokenV2(context.Background(), session.Session.Actor, CreateTokenV2Request{
		Name: "replacement", Scopes: []TokenScope{TokenScopeUploadFile},
		ExpiresAt: environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb),
	}); err != nil {
		t.Fatalf("CreateTokenV2(after transition) error = %v", err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain() error = %v", err)
	}
}

func TestP1GroupPolicyDoesNotRevokeSharesButAccountDisableDoes(t *testing.T) {
	environment := newP1TestEnvironment(t, 4)
	admin := bootstrapAdmin(t, environment)
	adminSession := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	var userGroupID int64
	if err := environment.db.QueryRow(`SELECT id FROM m3_groups WHERE system_key = 'default_user'`).Scan(&userGroupID); err != nil {
		t.Fatal(err)
	}
	userPassword := []byte("share owner secure password")
	user, err := environment.manager.CreateUserInGroup(context.Background(), adminSession.Session.Actor, CreateUserRequest{
		Username: "share-owner", Password: userPassword, GroupID: userGroupID, Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	userSession := beginAndLogin(t, environment, user.Username, userPassword, SourceWeb)
	resource := insertStagedResource(t, environment, user.ID, 50)
	share, err := environment.manager.CreateShare(context.Background(), userSession.Session.Actor, resource.ID, nil, requestAudit(SourceWeb))
	if err != nil {
		t.Fatalf("CreateShare() error = %v", err)
	}

	group, err := environment.manager.GetGroup(context.Background(), adminSession.Session.Actor, userGroupID)
	if err != nil {
		t.Fatal(err)
	}
	group.Capabilities.CanCreatePrivateShare = false
	group, err = environment.manager.ReplaceGroup(context.Background(), adminSession.Session.Actor, ReplaceGroupRequest{
		GroupID: group.ID, ExpectedPolicyVersion: group.PolicyVersion, Name: group.Name, Status: group.Status,
		Capabilities: group.Capabilities, NumericLimits: group.NumericLimits, Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.CreateShare(context.Background(), userSession.Session.Actor, resource.ID, nil, requestAudit(SourceWeb)); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("CreateShare(policy denied) error = %v, want ErrPermissionDenied", err)
	}
	if resolved, err := environment.manager.ResolveShare(context.Background(), share.Token); err != nil || resolved.ID != resource.ID {
		t.Fatalf("ResolveShare(after capability tightening) = %+v, %v", resolved, err)
	}

	group, err = environment.manager.ReplaceGroup(context.Background(), adminSession.Session.Actor, ReplaceGroupRequest{
		GroupID: group.ID, ExpectedPolicyVersion: group.PolicyVersion, Name: group.Name, Status: GroupStatusDisabled,
		Capabilities: group.Capabilities, NumericLimits: group.NumericLimits, Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	var denials []AuthenticationDenialRequest
	environment.manager.denialSink = func(request AuthenticationDenialRequest) {
		denials = append(denials, request)
	}
	denialTime := environment.clock.Now().Add(environment.manager.sessionLastUseWriteInterval())
	environment.clock.Set(denialTime)
	if _, err := environment.manager.AuthenticateSession(context.Background(), userSession.Cookie.Value, requestAudit(SourceWeb)); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("AuthenticateSession(disabled Group) error = %v, want ErrPermissionDenied", err)
	}
	assertP1SessionPolicyDenialState(t, environment, userSession.Session.SessionID, userSession.Session.LastSeenAt, denials)
	if _, err := environment.manager.ResolveShare(context.Background(), share.Token); err != nil {
		t.Fatalf("ResolveShare(disabled Group) error = %v", err)
	}
	group.Status = GroupStatusActive
	group.Capabilities.CanCreatePrivateShare = true
	group, err = environment.manager.ReplaceGroup(context.Background(), adminSession.Session.Actor, ReplaceGroupRequest{
		GroupID: group.ID, ExpectedPolicyVersion: group.PolicyVersion, Name: group.Name, Status: group.Status,
		Capabilities: group.Capabilities, NumericLimits: group.NumericLimits, Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	restoredPrincipal, err := environment.manager.AuthenticateSession(context.Background(), userSession.Cookie.Value, requestAudit(SourceWeb))
	if err != nil {
		t.Fatalf("AuthenticateSession(restored Group) error = %v", err)
	}

	canLogin := false
	override, err := environment.manager.ReplaceUserPolicyOverride(context.Background(), adminSession.Session.Actor, ReplaceUserPolicyOverrideRequest{
		UserID: user.ID, ExpectedPolicyVersion: 1, Capabilities: NullablePolicyCapabilities{CanLogin: &canLogin}, Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	environment.clock.Set(environment.clock.Now().Add(environment.manager.sessionLastUseWriteInterval()))
	if _, err := environment.manager.AuthenticateSession(context.Background(), userSession.Cookie.Value, requestAudit(SourceWeb)); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("AuthenticateSession(effective can_login=false) error = %v, want ErrPermissionDenied", err)
	}
	assertP1SessionPolicyDenialState(t, environment, userSession.Session.SessionID, restoredPrincipal.LastSeenAt, denials)
	canLogin = true
	if _, err := environment.manager.ReplaceUserPolicyOverride(context.Background(), adminSession.Session.Actor, ReplaceUserPolicyOverrideRequest{
		UserID: user.ID, ExpectedPolicyVersion: override.PolicyVersion, Capabilities: NullablePolicyCapabilities{CanLogin: &canLogin}, Audit: requestAudit(SourceWeb),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.AuthenticateSession(context.Background(), userSession.Cookie.Value, requestAudit(SourceWeb)); err != nil {
		t.Fatalf("AuthenticateSession(restored can_login) error = %v", err)
	}

	if _, err := environment.manager.SetUserStatus(context.Background(), adminSession.Session.Actor, SetUserStatusRequest{
		UserID: user.ID, Status: UserStatusDisabled, Audit: requestAudit(SourceWeb),
	}); err != nil {
		t.Fatalf("SetUserStatus(disabled) error = %v", err)
	}
	if _, err := environment.manager.ResolveShare(context.Background(), share.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ResolveShare(disabled account) error = %v, want ErrNotFound", err)
	}
	if _, err := environment.manager.SetUserStatus(context.Background(), adminSession.Session.Actor, SetUserStatusRequest{
		UserID: user.ID, Status: UserStatusActive, Audit: requestAudit(SourceWeb),
	}); err != nil {
		t.Fatalf("SetUserStatus(active) error = %v", err)
	}
	if _, err := environment.manager.ResolveShare(context.Background(), share.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ResolveShare(re-enabled account) error = %v, want ErrNotFound", err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain() error = %v", err)
	}
}

func assertP1SessionPolicyDenialState(t *testing.T, environment testEnvironment, sessionID int64, expectedLastSeen time.Time, denials []AuthenticationDenialRequest) {
	t.Helper()
	var revoked sql.NullInt64
	var lastSeen int64
	if err := environment.db.QueryRow(`SELECT revoked_at, last_seen_at FROM m1_sessions WHERE id = ?`, sessionID).Scan(&revoked, &lastSeen); err != nil {
		t.Fatal(err)
	}
	if revoked.Valid || lastSeen != expectedLastSeen.UnixMicro() {
		t.Fatalf("policy-denied Session state revoked_at=%v last_seen_at=%d, want NULL/%d", revoked, lastSeen, expectedLastSeen.UnixMicro())
	}
	if len(denials) != 0 {
		t.Fatalf("policy-denied Session emitted authentication denials: %+v", denials)
	}
}

func TestP1GetUserAndStatusSummaryAreAuthoritative(t *testing.T) {
	environment := newP1TestEnvironment(t, 4)
	admin := bootstrapAdmin(t, environment)
	adminSession := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	var userGroupID int64
	if err := environment.db.QueryRow(`SELECT id FROM m3_groups WHERE system_key = 'default_user'`).Scan(&userGroupID); err != nil {
		t.Fatal(err)
	}
	userPassword := []byte("status target secure password")
	user, err := environment.manager.CreateUserInGroup(context.Background(), adminSession.Session.Actor, CreateUserRequest{
		Username: "status-target", Password: userPassword, GroupID: userGroupID, Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	userSession := beginAndLogin(t, environment, user.Username, userPassword, SourceWeb)
	token, err := environment.manager.CreateTokenV2(context.Background(), userSession.Session.Actor, CreateTokenV2Request{
		Name: "status-target-token", Scopes: []TokenScope{TokenScopeUploadFile},
		ExpiresAt: environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	resource := insertStagedResource(t, environment, user.ID, 64)
	share, err := environment.manager.CreateShare(context.Background(), userSession.Session.Actor, resource.ID, nil, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	var authVersionBefore int64
	if err := environment.db.QueryRow(`SELECT auth_version FROM m1_users WHERE id = ?`, user.ID).Scan(&authVersionBefore); err != nil {
		t.Fatal(err)
	}

	before, err := environment.manager.GetUser(context.Background(), adminSession.Session.Actor, user.ID)
	if err != nil {
		t.Fatalf("GetUser() error = %v", err)
	}
	if !reflect.DeepEqual(before, user) {
		t.Fatalf("GetUser() = %+v, want %+v", before, user)
	}
	if _, err := environment.manager.GetUser(context.Background(), adminSession.Session.Actor, int64(^uint64(0)>>1)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetUser(missing MaxInt64) error = %v, want ErrNotFound", err)
	}
	if _, err := environment.manager.GetUser(context.Background(), userSession.Session.Actor, user.ID); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("GetUser(non-admin) error = %v, want ErrPermissionDenied", err)
	}
	tokenPrincipal, err := environment.manager.AuthenticateTokenV2(context.Background(), token.Secret, requestAudit(SourceAPI))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.GetUser(context.Background(), tokenPrincipal.Actor, user.ID); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("GetUser(API token) error = %v, want ErrUnauthenticated", err)
	}

	updatedAt := environment.clock.Now().Add(2 * time.Second)
	environment.clock.Set(updatedAt)
	after, err := environment.manager.SetUserStatusP1(context.Background(), adminSession.Session.Actor, SetUserStatusRequest{
		UserID: user.ID, Status: UserStatusDisabled, Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatalf("SetUserStatusP1() error = %v", err)
	}
	if after.ID != before.ID || after.Username != before.Username || after.Role != before.Role || after.Status != UserStatusDisabled ||
		!reflect.DeepEqual(after.Group, before.Group) || !after.CreatedAt.Equal(before.CreatedAt) || !after.UpdatedAt.Equal(fromMicros(updatedAt.UnixMicro())) {
		t.Fatalf("SetUserStatusP1() = %+v, before %+v", after, before)
	}
	authoritative, err := environment.manager.GetUser(context.Background(), adminSession.Session.Actor, user.ID)
	if err != nil || !reflect.DeepEqual(authoritative, after) {
		t.Fatalf("GetUser(after status) = %+v, %v; want %+v", authoritative, err, after)
	}
	if _, err := environment.manager.AuthenticateSession(context.Background(), userSession.Credential, requestAudit(SourceWeb)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("AuthenticateSession(after status) error = %v, want ErrUnauthenticated", err)
	}
	if _, err := environment.manager.AuthenticateTokenV2(context.Background(), token.Secret, requestAudit(SourceAPI)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("AuthenticateTokenV2(after status) error = %v, want ErrUnauthenticated", err)
	}
	if _, err := environment.manager.ResolveShare(context.Background(), share.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ResolveShare(after status) error = %v, want ErrNotFound", err)
	}
	var authVersionAfter int64
	if err := environment.db.QueryRow(`SELECT auth_version FROM m1_users WHERE id = ?`, user.ID).Scan(&authVersionAfter); err != nil {
		t.Fatal(err)
	}
	if authVersionAfter != authVersionBefore+1 {
		t.Fatalf("status auth_version = %d, want %d", authVersionAfter, authVersionBefore+1)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain() error = %v", err)
	}
}

func TestP1SelfDisableReturnsTransactionSummary(t *testing.T) {
	environment := newP1TestEnvironment(t, 4)
	admin := bootstrapAdmin(t, environment)
	adminSession := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	before, err := environment.manager.GetUser(context.Background(), adminSession.Session.Actor, admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.SetUserStatusP1(context.Background(), adminSession.Session.Actor, SetUserStatusRequest{
		UserID: admin.ID, Status: UserStatusDisabled, Audit: requestAudit(SourceWeb),
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("SetUserStatusP1(last administrator) error = %v, want ErrConflict", err)
	}
	unchanged, err := environment.manager.GetUser(context.Background(), adminSession.Session.Actor, admin.ID)
	if err != nil || !reflect.DeepEqual(unchanged, before) {
		t.Fatalf("last administrator rejection persisted: %+v, %v; want %+v", unchanged, err, before)
	}
	second, secondPassword := addUser(t, environment, "second-admin", RoleAdmin)
	if second.ID == admin.ID || len(secondPassword) == 0 {
		t.Fatal("second administrator was not created")
	}
	updatedAt := environment.clock.Now().Add(time.Second)
	environment.clock.Set(updatedAt)
	after, err := environment.manager.SetUserStatusP1(context.Background(), adminSession.Session.Actor, SetUserStatusRequest{
		UserID: admin.ID, Status: UserStatusDisabled, Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatalf("SetUserStatusP1(self-disable) error = %v", err)
	}
	if after.ID != admin.ID || after.Status != UserStatusDisabled || !reflect.DeepEqual(after.Group, before.Group) ||
		!after.CreatedAt.Equal(before.CreatedAt) || !after.UpdatedAt.Equal(fromMicros(updatedAt.UnixMicro())) {
		t.Fatalf("self-disable summary = %+v, before %+v", after, before)
	}
	if _, err := environment.manager.GetUser(context.Background(), adminSession.Session.Actor, admin.ID); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("GetUser(old self-disabled actor) error = %v, want ErrUnauthenticated", err)
	}
	if _, err := environment.manager.AuthenticateSession(context.Background(), adminSession.Credential, requestAudit(SourceWeb)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("AuthenticateSession(self-disabled actor) error = %v, want ErrUnauthenticated", err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain() error = %v", err)
	}
}
