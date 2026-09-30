package authn

import (
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"go-file/internal/password"
)

func TestActorOwnershipScopeAdminAndStaleness(t *testing.T) {
	environment := newTestEnvironment(t, 6)
	admin := bootstrapAdmin(t, environment)
	adminSession := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	user, userPassword := addUser(t, environment, "alice", "user")
	other, otherPassword := addUser(t, environment, "bob", "user")
	userSession := beginAndLogin(t, environment, user.Username, userPassword, SourceWeb)
	otherSession := beginAndLogin(t, environment, other.Username, otherPassword, SourceWeb)

	userToken := createToken(t, environment, userSession.Session.Actor, "upload", []Scope{ScopeUpload}, nil)
	userTokenPrincipal := authenticateToken(t, environment, userToken.Token, ScopeUpload)
	if _, err := environment.manager.CreateToken(context.Background(), userTokenPrincipal.Actor, CreateTokenRequest{Name: "nested", Scopes: []Scope{ScopeUpload}, ExpiresAt: environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceAPI)}); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("token actor creation error = %v", err)
	}
	revocable := createToken(t, environment, userSession.Session.Actor, "revocable", []Scope{ScopeUpload}, nil)
	if err := environment.manager.RevokeToken(context.Background(), userTokenPrincipal.Actor, revocable.Metadata.ID, requestAudit(SourceAPI)); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("token actor revocation error = %v", err)
	}
	if err := environment.manager.RevokeToken(context.Background(), userSession.Session.Actor, createToken(t, environment, otherSession.Session.Actor, "other", []Scope{ScopeUpload}, nil).Metadata.ID, requestAudit(SourceWeb)); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("cross-user revoke error = %v", err)
	}
	if _, err := environment.manager.ChangePassword(context.Background(), userTokenPrincipal.Actor, ChangePasswordRequest{NewPassword: []byte("not from token actor"), Audit: requestAudit(SourceAPI)}); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("token password change error = %v", err)
	}
	if err := environment.manager.DisableUser(context.Background(), userSession.Session.Actor, UserMutationRequest{UserID: other.ID, Audit: requestAudit(SourceWeb)}); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("non-admin disable error = %v", err)
	}
	if _, err := environment.manager.InvalidateAllSessions(context.Background(), userSession.Session.Actor, requestAudit(SourceWeb)); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("non-admin global invalidation error = %v", err)
	}

	if err := environment.manager.RequirePasswordReset(context.Background(), adminSession.Session.Actor, UserMutationRequest{UserID: user.ID, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatalf("RequirePasswordReset() error = %v", err)
	}
	if _, err := environment.manager.AuthenticateSession(context.Background(), userSession.Cookie.Value, requestAudit(SourceWeb)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("reset-required session error = %v", err)
	}
	if _, err := environment.manager.AuthenticateToken(context.Background(), userToken.Token, requestAudit(SourceAPI)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("reset-required token error = %v", err)
	}
	if _, err := environment.manager.CreateToken(context.Background(), userSession.Session.Actor, CreateTokenRequest{Name: "stale", Scopes: []Scope{ScopeUpload}, ExpiresAt: environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb)}); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("stale session token creation error = %v", err)
	}
	resetPassword := []byte("alice reset secure password")
	if err := environment.manager.ResetPassword(context.Background(), adminSession.Session.Actor, ResetUserPasswordRequest{UserID: user.ID, NewPassword: resetPassword, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatalf("ResetPassword() error = %v", err)
	}
	if _, err := environment.manager.Login(context.Background(), LoginRequest{Username: user.Username, Password: resetPassword, Audit: requestAudit(SourceWeb)}); !errors.Is(err, ErrCSRF) {
		t.Fatalf("reset login without preauth error = %v", err)
	}
	beginAndLogin(t, environment, user.Username, resetPassword, SourceWeb)

	if err := environment.manager.DisableUser(context.Background(), adminSession.Session.Actor, UserMutationRequest{UserID: other.ID, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatalf("admin DisableUser() error = %v", err)
	}
	if _, err := environment.manager.CreateToken(context.Background(), otherSession.Session.Actor, CreateTokenRequest{Name: "disabled", Scopes: []Scope{ScopeUpload}, ExpiresAt: environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb)}); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("disabled actor creation error = %v", err)
	}
	_ = admin
}

func TestExpiredLegacyTokenActorOnSessionOnlyOperationIsRevoked(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	expires := environment.clock.Now().Add(time.Minute)
	token := createToken(t, environment, session.Session.Actor, "short", []Scope{ScopeUpload}, &expires)
	actor := authenticateToken(t, environment, token.Token, ScopeUpload).Actor

	environment.clock.Set(expires.Add(ClockSkew + time.Microsecond))
	if _, err := environment.manager.ListResources(context.Background(), actor, 0, 1); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("ListResources(expired token actor) error = %v, want ErrUnauthenticated", err)
	}
	var revoked int64
	if err := environment.db.QueryRow(`SELECT revoked_at FROM m1_api_tokens WHERE id = ?`, token.Metadata.ID).Scan(&revoked); err != nil || revoked == 0 {
		t.Fatalf("terminal token revoked_at = %d, %v", revoked, err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain() error = %v", err)
	}
}

func TestPasswordChangeTokenCreateRace(t *testing.T) {
	environment := newTestEnvironment(t, 8)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	start := make(chan struct{})
	results := make(chan error, 2)
	var wait sync.WaitGroup
	wait.Add(2)
	go func() {
		defer wait.Done()
		<-start
		_, err := environment.manager.ChangePassword(context.Background(), session.Session.Actor, ChangePasswordRequest{NewPassword: []byte("replacement secure password"), Audit: requestAudit(SourceWeb)})
		results <- err
	}()
	go func() {
		defer wait.Done()
		<-start
		_, err := environment.manager.CreateToken(context.Background(), session.Session.Actor, CreateTokenRequest{Name: "racing", Scopes: []Scope{ScopeUpload}, ExpiresAt: environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb)})
		results <- err
	}()
	close(start)
	wait.Wait()
	close(results)
	for err := range results {
		if err != nil && !errors.Is(err, ErrUnauthenticated) {
			t.Fatalf("race error = %v", err)
		}
	}
	var validTokens int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_api_tokens t JOIN m1_users u ON u.id = t.user_id WHERE t.revoked_at IS NULL AND t.auth_version = u.auth_version`).Scan(&validTokens); err != nil {
		t.Fatal(err)
	}
	if validTokens != 0 {
		t.Fatalf("valid racing tokens = %d, want 0", validTokens)
	}
}

func TestLastLoginAdministratorInvariant(t *testing.T) {
	operations := []struct {
		name  string
		apply func(*Manager, Actor, int64) error
	}{
		{name: "disable", apply: func(manager *Manager, actor Actor, userID int64) error {
			return manager.DisableUser(context.Background(), actor, UserMutationRequest{UserID: userID, Audit: requestAudit(SourceWeb)})
		}},
		{name: "demote", apply: func(manager *Manager, actor Actor, userID int64) error {
			_, err := manager.DemoteUser(context.Background(), actor, UserMutationRequest{UserID: userID, Audit: requestAudit(SourceWeb)})
			return err
		}},
		{name: "require password reset", apply: func(manager *Manager, actor Actor, userID int64) error {
			return manager.RequirePasswordReset(context.Background(), actor, UserMutationRequest{UserID: userID, Audit: requestAudit(SourceWeb)})
		}},
	}

	for _, operation := range operations {
		t.Run(operation.name+" self is blocked", func(t *testing.T) {
			environment := newTestEnvironment(t, 4)
			admin := bootstrapAdmin(t, environment)
			session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
			if err := operation.apply(environment.manager, session.Session.Actor, admin.ID); !errors.Is(err, ErrPermissionDenied) {
				t.Fatalf("operation error = %v, want ErrPermissionDenied", err)
			}
			assertLoginAdministratorCount(t, environment, 1)
			if _, err := environment.manager.AuthenticateSession(context.Background(), session.Cookie.Value, requestAudit(SourceWeb)); err != nil {
				t.Fatalf("blocked operation changed actor: %v", err)
			}
		})

		t.Run(operation.name+" self with backup succeeds", func(t *testing.T) {
			environment := newTestEnvironment(t, 4)
			admin := bootstrapAdmin(t, environment)
			addUser(t, environment, "backup-admin", RoleAdmin)
			session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
			if err := operation.apply(environment.manager, session.Session.Actor, admin.ID); err != nil {
				t.Fatalf("operation error = %v", err)
			}
			assertLoginAdministratorCount(t, environment, 1)
		})

		t.Run(operation.name+" concurrent self operations preserve one", func(t *testing.T) {
			environment := newTestEnvironment(t, 8)
			first := bootstrapAdmin(t, environment)
			second, secondPassword := addUser(t, environment, "second-admin", RoleAdmin)
			firstSession := beginAndLogin(t, environment, first.Username, testPassword, SourceWeb)
			secondSession := beginAndLogin(t, environment, second.Username, secondPassword, SourceWeb)
			otherManager := secondManager(t, environment)
			secondPrincipal, err := otherManager.AuthenticateSession(context.Background(), secondSession.Cookie.Value, requestAudit(SourceWeb))
			if err != nil {
				t.Fatalf("second manager AuthenticateSession() error = %v", err)
			}
			// Model separate processes: only the database invariant lock is shared.
			otherManager.mutationMu = &sync.Mutex{}
			otherManager.usageMu = &sync.Mutex{}

			start := make(chan struct{})
			results := make(chan error, 2)
			var wait sync.WaitGroup
			wait.Add(2)
			go func() {
				defer wait.Done()
				<-start
				results <- operation.apply(environment.manager, firstSession.Session.Actor, first.ID)
			}()
			go func() {
				defer wait.Done()
				<-start
				results <- operation.apply(otherManager, secondPrincipal.Actor, second.ID)
			}()
			close(start)
			wait.Wait()
			close(results)

			successes, rejected := 0, 0
			for err := range results {
				switch {
				case err == nil:
					successes++
				case errors.Is(err, ErrPermissionDenied), errors.Is(err, ErrInternal):
					rejected++
				default:
					t.Fatalf("concurrent operation error = %v", err)
				}
			}
			if successes != 1 || rejected != 1 {
				t.Fatalf("successes=%d rejected=%d, want 1/1", successes, rejected)
			}
			assertLoginAdministratorCount(t, environment, 1)
		})
	}
}

func TestSelfDemotionRotatesToUserSession(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	admin := bootstrapAdmin(t, environment)
	addUser(t, environment, "backup-admin", RoleAdmin)
	session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	replacement, err := environment.manager.DemoteUser(context.Background(), session.Session.Actor, UserMutationRequest{UserID: admin.ID, Audit: requestAudit(SourceWeb)})
	if err != nil {
		t.Fatalf("DemoteUser() error = %v", err)
	}
	if replacement.Session.Role != RoleUser || replacement.Session.AuthVersion != session.Session.AuthVersion+1 ||
		!replacement.Session.CreatedAt.Equal(session.Session.CreatedAt) || !replacement.Session.AbsoluteExpiresAt.Equal(session.Session.AbsoluteExpiresAt) {
		t.Fatalf("replacement session = %+v", replacement.Session)
	}
	if _, err := environment.manager.AuthenticateSession(context.Background(), session.Cookie.Value, requestAudit(SourceWeb)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("old administrator session error = %v", err)
	}
	principal, err := environment.manager.AuthenticateSession(context.Background(), replacement.Cookie.Value, requestAudit(SourceWeb))
	if err != nil || principal.Role != RoleUser {
		t.Fatalf("replacement principal = %+v, %v", principal, err)
	}
	if _, err := environment.manager.InvalidateAllSessions(context.Background(), replacement.Session.Actor, requestAudit(SourceWeb)); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("demoted actor retained administrator permission: %v", err)
	}
}

func TestChangePasswordHashesBeforeMutationLocksAndRevalidatesActor(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	reader := &blockingSaltReader{started: make(chan struct{}), release: make(chan struct{})}
	hasher, err := password.New(password.Options{Rand: reader})
	if err != nil {
		t.Fatal(err)
	}
	environment.manager.password = hasher

	passwordResult := make(chan error, 1)
	go func() {
		_, err := environment.manager.ChangePassword(context.Background(), session.Session.Actor, ChangePasswordRequest{NewPassword: []byte("replacement secure password"), Audit: requestAudit(SourceWeb)})
		passwordResult <- err
	}()
	select {
	case <-reader.started:
	case <-time.After(5 * time.Second):
		t.Fatal("password hashing did not start")
	}

	mutationResult := make(chan error, 1)
	go func() {
		_, err := environment.manager.InvalidateAllSessions(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
		mutationResult <- err
	}()
	select {
	case err := <-mutationResult:
		if err != nil {
			close(reader.release)
			t.Fatalf("concurrent mutation error = %v", err)
		}
	case <-time.After(5 * time.Second):
		close(reader.release)
		t.Fatal("password hashing held mutation locks")
	}
	close(reader.release)
	if err := <-passwordResult; !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("ChangePassword() error = %v, want ErrUnauthenticated after actor invalidation", err)
	}
}

func assertLoginAdministratorCount(t *testing.T, environment testEnvironment, expected int64) {
	t.Helper()
	var administrators int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_users WHERE status = 'active' AND role = 'admin' AND reset_required = 0`).Scan(&administrators); err != nil {
		t.Fatal(err)
	}
	if administrators != expected {
		t.Fatalf("login administrators = %d, want %d", administrators, expected)
	}
}

type blockingSaltReader struct {
	once    sync.Once
	started chan struct{}
	release chan struct{}
}

func (reader *blockingSaltReader) Read(value []byte) (int, error) {
	reader.once.Do(func() { close(reader.started) })
	<-reader.release
	for index := range value {
		value[index] = byte(index + 1)
	}
	return len(value), nil
}

var _ io.Reader = (*blockingSaltReader)(nil)

func TestRotationPreservesAbsoluteLifetime(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	bootstrapAdmin(t, environment)
	credentials := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	originalCreated := credentials.Session.CreatedAt
	originalAbsolute := credentials.Session.AbsoluteExpiresAt
	for i := 0; i < 5; i++ {
		environment.clock.Set(originalCreated.Add(time.Duration(i+1) * 10 * time.Minute))
		rotated, err := environment.manager.RotateSession(context.Background(), credentials.Session.Actor, requestAudit(SourceWeb))
		if err != nil {
			t.Fatalf("RotateSession(%d) error = %v", i, err)
		}
		if !rotated.Session.CreatedAt.Equal(originalCreated) || !rotated.Session.AbsoluteExpiresAt.Equal(originalAbsolute) || !rotated.Cookie.Expires.Equal(originalAbsolute) {
			t.Fatal("rotation reset creation or absolute expiry")
		}
		wantMaxAge := int(originalAbsolute.Sub(environment.clock.Now()) / time.Second)
		if rotated.Cookie.MaxAge != wantMaxAge {
			t.Fatalf("MaxAge = %d, want %d", rotated.Cookie.MaxAge, wantMaxAge)
		}
		credentials = rotated
	}
	for elapsed := 79 * time.Minute; elapsed < SessionAbsoluteLifetime-time.Minute; elapsed += 29 * time.Minute {
		environment.clock.Set(originalCreated.Add(elapsed))
		rotated, err := environment.manager.RotateSession(context.Background(), credentials.Session.Actor, requestAudit(SourceWeb))
		if err != nil {
			t.Fatalf("keepalive rotation at %v error = %v", elapsed, err)
		}
		if !rotated.Session.CreatedAt.Equal(originalCreated) || !rotated.Session.AbsoluteExpiresAt.Equal(originalAbsolute) {
			t.Fatal("keepalive rotation reset lifetime")
		}
		credentials = rotated
	}
	environment.clock.Set(originalAbsolute.Add(-time.Second))
	rotated, err := environment.manager.RotateSession(context.Background(), credentials.Session.Actor, requestAudit(SourceWeb))
	if err != nil || rotated.Cookie.MaxAge != 1 {
		t.Fatalf("near-expiry rotation = MaxAge %d, error %v", rotated.Cookie.MaxAge, err)
	}
	environment.clock.Set(originalAbsolute)
	if _, err := environment.manager.RotateSession(context.Background(), rotated.Session.Actor, requestAudit(SourceWeb)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("at-expiry rotation error = %v", err)
	}
}
