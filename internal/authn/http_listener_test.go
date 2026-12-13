package authn

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"sync"
	"testing"

	"go-file/internal/migrate"
	"go-file/internal/password"

	"golang.org/x/crypto/bcrypt"
)

const testHTTPListenerAddress = "127.0.0.1:3000"

func newHTTPListenerTestEnvironment(t *testing.T, connections int, address string) testEnvironment {
	return newHTTPListenerTestEnvironmentAtVersion(t, connections, address, 6)
}

func newHTTPListenerTestEnvironmentAtVersion(t *testing.T, connections int, address string, version int) testEnvironment {
	t.Helper()
	environment := newTestEnvironmentAtVersion(t, connections, version)
	if err := environment.manager.Close(); err != nil {
		t.Fatal(err)
	}
	hasher, err := password.New(password.Options{MaxConcurrency: 32, Rand: rand.Reader})
	if err != nil {
		t.Fatal(err)
	}
	manager, err := New(Options{
		DB: environment.db, Dialect: migrate.SQLite, Clock: environment.clock.Now, Random: rand.Reader,
		PasswordHasher: hasher, Keys: environment.keys, ShareHMACKey: environment.shareKey, BootstrapSecret: environment.secret,
		OperatorHTTPListener: &OperatorHTTPListenerConfig{Network: "tcp", Address: address},
	})
	if err != nil {
		t.Fatalf("New(listener manager) error = %v", err)
	}
	environment.manager = manager
	t.Cleanup(func() { _ = manager.Close() })
	return environment
}

func TestFreshV10HTTPListenerBootstrapPreservesShareAuthority(t *testing.T) {
	environment := newHTTPListenerTestEnvironmentAtVersion(t, 4, testHTTPListenerAddress, 10)
	bootstrapAdmin(t, environment)
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain(fresh v10 listener) error = %v", err)
	}
	if err := environment.manager.ReconcileResources(context.Background()); err != nil {
		t.Fatalf("ReconcileResources(fresh v10 listener) error = %v", err)
	}
}

func TestOperatorHTTPListenerOptionsRequireCanonicalTCPAuthority(t *testing.T) {
	tests := []OperatorHTTPListenerConfig{
		{Network: "udp", Address: testHTTPListenerAddress},
		{Network: "tcp", Address: "localhost:3000"},
		{Network: "tcp", Address: "127.0.0.1:03000"},
		{Network: "tcp", Address: "127.0.0.1:0"},
		{Network: "tcp", Address: "0:0:0:0:0:0:0:1:3000"},
		{Network: "tcp", Address: "[0:0:0:0:0:0:0:1]:3000"},
	}
	for _, config := range tests {
		t.Run(config.Network+"/"+config.Address, func(t *testing.T) {
			environment := newTestEnvironment(t, 1)
			_, err := New(Options{
				DB: environment.db, Dialect: migrate.SQLite, Clock: environment.clock.Now, Random: rand.Reader,
				PasswordHasher: environment.manager.password, Keys: environment.keys, ShareHMACKey: environment.shareKey,
				BootstrapSecret: environment.secret, OperatorHTTPListener: &config,
			})
			if !errors.Is(err, ErrInvalidOptions) {
				t.Fatalf("New(%#v) error = %v, want ErrInvalidOptions", config, err)
			}
		})
	}
}

func TestHTTPListenerBootstrapCreatesAuthenticatedDisabledProjection(t *testing.T) {
	environment := newHTTPListenerTestEnvironment(t, 4, testHTTPListenerAddress)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)

	state, err := environment.manager.HTTPListenerControlState(context.Background(), session.Session.Actor)
	if err != nil {
		t.Fatalf("HTTPListenerControlState() error = %v", err)
	}
	expectedOperator := keyedHMAC(environment.keys.Audit, "operator-http-listener-v1", []byte("tcp"), []byte(testHTTPListenerAddress))
	if state.ContractVersion != HTTPListenerContractVersion || state.DesiredState != HTTPListenerDisabled || state.StateVersion != 1 || state.UpdatedAt != environment.clock.Now() || state.OperatorBinding != hex.EncodeToString(expectedOperator) {
		t.Fatalf("initial state = %#v", state)
	}
	projection, err := environment.manager.readHTTPListenerProjection(context.Background(), environment.db)
	if err != nil {
		t.Fatal(err)
	}
	if subtleCompare(projection.OperatorBinding, expectedOperator) == false || subtleCompare(projection.ProjectionBinding, environment.manager.httpListenerProjectionBinding(projection)) == false {
		t.Fatal("durable listener bindings do not match the configured authority")
	}
	var bindEvents, plaintextEvents int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'listener.http.bind'`).Scan(&bindEvents); err != nil || bindEvents != 1 {
		t.Fatalf("bind event count = %d, %v", bindEvents, err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE instr(before_json, ?) > 0 OR instr(after_json, ?) > 0`, testHTTPListenerAddress, testHTTPListenerAddress).Scan(&plaintextEvents); err != nil || plaintextEvents != 0 {
		t.Fatalf("plaintext listener address audit count = %d, %v", plaintextEvents, err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain() error = %v", err)
	}
}

func subtleCompare(left, right []byte) bool {
	return len(left) == len(right) && bytes.Equal(left, right)
}

func TestHTTPListenerStateRequiresAdminWebSession(t *testing.T) {
	environment := newHTTPListenerTestEnvironment(t, 6, testHTTPListenerAddress)
	admin := bootstrapAdmin(t, environment)
	adminSession := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	user, userPassword := addUser(t, environment, "listener-user", RoleUser)
	userSession := beginAndLogin(t, environment, user.Username, userPassword, SourceWeb)
	token := createToken(t, environment, adminSession.Session.Actor, "listener-admin-token", []Scope{ScopeUpload}, nil)
	tokenPrincipal, err := environment.manager.AuthenticateToken(context.Background(), token.Token, requestAudit(SourceAPI), ScopeUpload)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := environment.manager.HTTPListenerControlState(context.Background(), Actor{}); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("anonymous state error = %v", err)
	}
	if _, err := environment.manager.HTTPListenerControlState(context.Background(), userSession.Session.Actor); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("ordinary user state error = %v", err)
	}
	if _, err := environment.manager.HTTPListenerControlState(context.Background(), tokenPrincipal.Actor); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("token state error = %v", err)
	}
	if _, err := environment.manager.HTTPListenerControlState(context.Background(), adminSession.Session.Actor); err != nil {
		t.Fatalf("admin state error = %v", err)
	}
}

func TestSetHTTPListenerControlReauthCASAndSessionRotation(t *testing.T) {
	environment := newHTTPListenerTestEnvironment(t, 8, testHTTPListenerAddress)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	ctx := context.Background()
	countEvents := func() int64 {
		var count int64
		if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events`).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}
	initialEvents := countEvents()
	enable := HTTPListenerControlRequest{DesiredState: HTTPListenerEnabled, ExpectedVersion: 1, CurrentPassword: []byte("incorrect password"), RiskConfirmation: HTTPListenerEnableRiskConfirmation, Audit: requestAudit(SourceWeb)}
	if _, err := environment.manager.SetHTTPListenerControl(ctx, session.Session.Actor, enable); !errors.Is(err, ErrReauthenticationFailed) {
		t.Fatalf("wrong password error = %v", err)
	}
	state, err := environment.manager.HTTPListenerControlState(ctx, session.Session.Actor)
	if err != nil || state.StateVersion != 1 || state.DesiredState != HTTPListenerDisabled || countEvents() != initialEvents {
		t.Fatalf("wrong password changed state/audit = %#v, %v, events %d/%d", state, err, countEvents(), initialEvents)
	}

	enable.CurrentPassword = testPassword
	enable.RiskConfirmation = HTTPListenerDisableRiskConfirmation
	if _, err := environment.manager.SetHTTPListenerControl(ctx, session.Session.Actor, enable); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("risk mismatch error = %v", err)
	}
	enable.RiskConfirmation = HTTPListenerEnableRiskConfirmation
	enable.ExpectedVersion = 2
	if _, err := environment.manager.SetHTTPListenerControl(ctx, session.Session.Actor, enable); !errors.Is(err, ErrNoChange) {
		t.Fatalf("stale expected version error = %v", err)
	}
	noChange := HTTPListenerControlRequest{DesiredState: HTTPListenerDisabled, ExpectedVersion: 1, CurrentPassword: testPassword, RiskConfirmation: HTTPListenerDisableRiskConfirmation, Audit: requestAudit(SourceWeb)}
	if _, err := environment.manager.SetHTTPListenerControl(ctx, session.Session.Actor, noChange); !errors.Is(err, ErrNoChange) {
		t.Fatalf("no-op error = %v", err)
	}

	enable.ExpectedVersion = 1
	enabled, err := environment.manager.SetHTTPListenerControl(ctx, session.Session.Actor, enable)
	if err != nil {
		t.Fatalf("enable error = %v", err)
	}
	if enabled.State.DesiredState != HTTPListenerEnabled || enabled.State.StateVersion != 2 || enabled.SessionCredentials.Credential == "" || enabled.SessionCredentials.Session.SessionID == session.Session.SessionID {
		t.Fatalf("enable result = %#v", enabled)
	}
	if _, err := environment.manager.AuthenticateSession(ctx, session.Credential, requestAudit(SourceWeb)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("old session authentication error = %v", err)
	}
	if _, err := environment.manager.AuthenticateSession(ctx, enabled.SessionCredentials.Credential, requestAudit(SourceWeb)); err != nil {
		t.Fatalf("rotated session authentication error = %v", err)
	}

	disable := HTTPListenerControlRequest{DesiredState: HTTPListenerDisabled, ExpectedVersion: 2, CurrentPassword: testPassword, RiskConfirmation: HTTPListenerDisableRiskConfirmation, Audit: requestAudit(SourceWeb)}
	disabled, err := environment.manager.SetHTTPListenerControl(ctx, enabled.SessionCredentials.Session.Actor, disable)
	if err != nil {
		t.Fatalf("disable error = %v", err)
	}
	if disabled.State.DesiredState != HTTPListenerDisabled || disabled.State.StateVersion != 3 || disabled.SessionCredentials.Session.SessionID == enabled.SessionCredentials.Session.SessionID {
		t.Fatalf("disable result = %#v", disabled)
	}
	var enables, disables, rotations, plaintextEvents int64
	if err := environment.db.QueryRow(`SELECT
		SUM(CASE WHEN action = 'listener.http.enable' THEN 1 ELSE 0 END),
		SUM(CASE WHEN action = 'listener.http.disable' THEN 1 ELSE 0 END),
		SUM(CASE WHEN action = 'session.rotate' THEN 1 ELSE 0 END),
		SUM(CASE WHEN instr(before_json, ?) > 0 OR instr(after_json, ?) > 0 THEN 1 ELSE 0 END)
		FROM m1_audit_events`, testHTTPListenerAddress, testHTTPListenerAddress).Scan(&enables, &disables, &rotations, &plaintextEvents); err != nil {
		t.Fatal(err)
	}
	if enables != 1 || disables != 1 || rotations != 2 || plaintextEvents != 0 {
		t.Fatalf("listener audit counts = enable %d disable %d rotate %d plaintext %d", enables, disables, rotations, plaintextEvents)
	}
	if _, err := environment.manager.VerifyAuditChain(ctx); err != nil {
		t.Fatalf("VerifyAuditChain() error = %v", err)
	}
}

func TestSetHTTPListenerControlConcurrentCASHasSingleWinner(t *testing.T) {
	environment := newHTTPListenerTestEnvironment(t, 16, testHTTPListenerAddress)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	request := HTTPListenerControlRequest{DesiredState: HTTPListenerEnabled, ExpectedVersion: 1, CurrentPassword: testPassword, RiskConfirmation: HTTPListenerEnableRiskConfirmation, Audit: requestAudit(SourceWeb)}
	start := make(chan struct{})
	type outcome struct {
		result HTTPListenerControlResult
		err    error
	}
	outcomes := make(chan outcome, 2)
	var wait sync.WaitGroup
	for index := 0; index < 2; index++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			result, err := environment.manager.SetHTTPListenerControl(context.Background(), session.Session.Actor, request)
			outcomes <- outcome{result: result, err: err}
		}()
	}
	close(start)
	wait.Wait()
	close(outcomes)
	winners := 0
	var winner HTTPListenerControlResult
	for outcome := range outcomes {
		if outcome.err == nil {
			winners++
			winner = outcome.result
			continue
		}
		if !errors.Is(outcome.err, ErrUnauthenticated) && !errors.Is(outcome.err, ErrInvalidInput) {
			t.Fatalf("loser error = %v", outcome.err)
		}
	}
	if winners != 1 || winner.State.StateVersion != 2 {
		t.Fatalf("concurrent winners = %d, result %#v", winners, winner)
	}
	var enableEvents int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'listener.http.enable'`).Scan(&enableEvents); err != nil || enableEvents != 1 {
		t.Fatalf("enable event count = %d, %v", enableEvents, err)
	}
}

func TestHTTPListenerProjectionAndAuditTamperFailClosed(t *testing.T) {
	tests := []struct {
		name   string
		tamper func(testEnvironment) error
	}{
		{name: "desired state", tamper: func(environment testEnvironment) error {
			_, err := environment.db.Exec(`UPDATE m1_http_listener_control SET desired_state = 'enabled' WHERE id = 1`)
			return err
		}},
		{name: "state version", tamper: func(environment testEnvironment) error {
			_, err := environment.db.Exec(`UPDATE m1_http_listener_control SET state_version = state_version + 1 WHERE id = 1`)
			return err
		}},
		{name: "operator binding", tamper: func(environment testEnvironment) error {
			_, err := environment.db.Exec(`UPDATE m1_http_listener_control SET operator_binding = ? WHERE id = 1`, bytes.Repeat([]byte{0x71}, 32))
			return err
		}},
		{name: "projection binding", tamper: func(environment testEnvironment) error {
			_, err := environment.db.Exec(`UPDATE m1_http_listener_control SET projection_binding = ? WHERE id = 1`, bytes.Repeat([]byte{0x72}, 32))
			return err
		}},
		{name: "updated at", tamper: func(environment testEnvironment) error {
			_, err := environment.db.Exec(`UPDATE m1_http_listener_control SET updated_at = updated_at + 1 WHERE id = 1`)
			return err
		}},
		{name: "row erased", tamper: func(environment testEnvironment) error {
			_, err := environment.db.Exec(`DELETE FROM m1_http_listener_control WHERE id = 1`)
			return err
		}},
		{name: "audit event", tamper: func(environment testEnvironment) error {
			_, err := environment.db.Exec(`UPDATE m1_audit_events SET after_json = '{}' WHERE action = 'listener.http.bind'`)
			return err
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			environment := newHTTPListenerTestEnvironment(t, 3, testHTTPListenerAddress)
			bootstrapAdmin(t, environment)
			if err := test.tamper(environment); err != nil {
				t.Fatal(err)
			}
			if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("VerifyAuditChain(tampered) error = %v", err)
			}
			if _, err := environment.manager.EnsureHTTPListenerControl(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("EnsureHTTPListenerControl(tampered) error = %v", err)
			}
		})
	}
}

func TestHTTPListenerReplayRejectsRechainedSemanticTamper(t *testing.T) {
	environment := newHTTPListenerTestEnvironment(t, 4, testHTTPListenerAddress)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	if _, err := environment.manager.SetHTTPListenerControl(context.Background(), session.Session.Actor, HTTPListenerControlRequest{
		DesiredState: HTTPListenerEnabled, ExpectedVersion: 1, CurrentPassword: testPassword,
		RiskConfirmation: HTTPListenerEnableRiskConfirmation, Audit: requestAudit(SourceWeb),
	}); err != nil {
		t.Fatal(err)
	}
	tx, err := environment.db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	rewriteAuditHistoryTx(t, environment, tx, func(record *auditRecord) {
		if record.Event.Action == "listener.http.enable" {
			record.Event.Before["updated_at"] = int64(1)
		}
	})
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("VerifyAuditChain(rechained semantic tamper) error = %v", err)
	}
}

func TestSetHTTPListenerControlRehashesLegacyPasswordInMutation(t *testing.T) {
	environment := newHTTPListenerTestEnvironment(t, 4, testHTTPListenerAddress)
	user := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, user.Username, testPassword, SourceWeb)
	legacy, err := bcrypt.GenerateFromPassword(testPassword, 12)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := environment.db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`UPDATE m1_users SET password_hash = ? WHERE id = ?`, legacy, user.ID); err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	projection, err := readUserAuthorityProjection(context.Background(), tx, user.ID)
	if err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	rewriteAuditHistoryTx(t, environment, tx, func(record *auditRecord) {
		if record.Event.Action == "install.bootstrap" {
			record.Event.After = environment.manager.userAuthorityAuditState(projection)
			record.Event.After["key_set_binding"] = environment.manager.keySetBinding()
		}
	})
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain(legacy verifier) error = %v", err)
	}
	if _, err := environment.manager.SetHTTPListenerControl(context.Background(), session.Session.Actor, HTTPListenerControlRequest{
		DesiredState: HTTPListenerEnabled, ExpectedVersion: 1, CurrentPassword: testPassword,
		RiskConfirmation: HTTPListenerEnableRiskConfirmation, Audit: requestAudit(SourceWeb),
	}); err != nil {
		t.Fatalf("SetHTTPListenerControl(legacy verifier) error = %v", err)
	}
	var encoded string
	var rehashEvents int64
	if err := environment.db.QueryRow(`SELECT password_hash FROM m1_users WHERE id = ?`, user.ID).Scan(&encoded); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'user.password.rehash'`).Scan(&rehashEvents); err != nil {
		t.Fatal(err)
	}
	if len(encoded) < len("$argon2id$") || encoded[:len("$argon2id$")] != "$argon2id$" || rehashEvents != 1 {
		t.Fatalf("rehash state = %q, events %d", encoded, rehashEvents)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain(rehashed listener mutation) error = %v", err)
	}
}

type httpListenerAuditHistoryItem struct {
	eventID  int64
	occurred int64
	record   auditRecord
}

func rewriteAuditHistoryTx(t *testing.T, environment testEnvironment, tx *sql.Tx, mutate func(*auditRecord)) {
	rewriteAuditHistoryAtTx(t, environment, tx, func(_ *int64, record *auditRecord) { mutate(record) })
}

func rewriteAuditHistoryAtTx(t *testing.T, environment testEnvironment, tx *sql.Tx, mutate func(*int64, *auditRecord)) {
	t.Helper()
	rows, err := tx.Query(`SELECT event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash FROM m1_audit_events ORDER BY event_id`)
	if err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	var history []httpListenerAuditHistoryItem
	for rows.Next() {
		eventID, occurred, _, _, record, err := environment.manager.verifyStoredAuditEventRowAt(rows)
		if err != nil {
			_ = rows.Close()
			_ = tx.Rollback()
			t.Fatal(err)
		}
		history = append(history, httpListenerAuditHistoryItem{eventID: eventID, occurred: occurred, record: record})
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		_ = tx.Rollback()
		t.Fatal(err)
	}
	if err := rows.Close(); err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	for index := range history {
		mutate(&history[index].occurred, &history[index].record)
	}
	previous := make([]byte, sha256.Size)
	var lastID, lastOccurred int64
	var lastHash []byte
	for _, item := range history {
		stored, beforeJSON, afterJSON, canonical, err := canonicalHistoricalAuditEvent(item.eventID, fromMicros(item.occurred), item.record)
		if err != nil {
			_ = tx.Rollback()
			t.Fatalf("canonical audit event %d/%s: %v", item.eventID, item.record.Event.Action, err)
		}
		eventHash := keyedHMAC(environment.keys.Audit, "audit-event", previous, canonical)
		if _, err := tx.Exec(`UPDATE m1_audit_events SET occurred_at = ?, actor_user_id = ?, auth_method = ?, target_type = ?, target_id = ?, action = ?, result = ?, reason = ?, request_id = ?, source_channel = ?, before_json = ?, after_json = ?, previous_hash = ?, event_hash = ? WHERE event_id = ?`,
			stored.OccurredAt, stored.ActorUserID, stored.AuthMethod, stored.TargetType, stored.TargetID, stored.Action, stored.Result, stored.Reason,
			stored.RequestID, stored.Source, beforeJSON, afterJSON, previous, eventHash, item.eventID); err != nil {
			_ = tx.Rollback()
			t.Fatal(err)
		}
		previous = eventHash
		lastID, lastOccurred, lastHash = item.eventID, item.occurred, eventHash
	}
	if lastID <= 0 || len(lastHash) != sha256.Size {
		_ = tx.Rollback()
		t.Fatal("audit history is empty")
	}
	if _, err := tx.Exec(`UPDATE m1_audit_head SET last_event_id = ?, last_event_hash = ?, anchor_hmac = ?, updated_at = ? WHERE id = 1`, lastID, lastHash, environment.manager.auditAnchor(lastID, lastHash), lastOccurred); err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
}

func TestEnsureHTTPListenerControlUpgradeAndOperatorMismatch(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	if err := environment.manager.Close(); err != nil {
		t.Fatal(err)
	}
	newManager := func(address string) *Manager {
		hasher, err := password.New(password.Options{MaxConcurrency: 32, Rand: rand.Reader})
		if err != nil {
			t.Fatal(err)
		}
		manager, err := New(Options{
			DB: environment.db, Dialect: migrate.SQLite, Clock: environment.clock.Now, Random: rand.Reader,
			PasswordHasher: hasher, Keys: environment.keys, ShareHMACKey: environment.shareKey,
			OperatorHTTPListener: &OperatorHTTPListenerConfig{Network: "tcp", Address: address},
		})
		if err != nil {
			t.Fatalf("New(%q) error = %v", address, err)
		}
		return manager
	}
	manager := newManager(testHTTPListenerAddress)
	state, err := manager.EnsureHTTPListenerControl(context.Background())
	if err != nil || state.DesiredState != HTTPListenerDisabled || state.StateVersion != 1 {
		t.Fatalf("EnsureHTTPListenerControl(upgrade) = %#v, %v", state, err)
	}
	if err := manager.Close(); err != nil {
		t.Fatal(err)
	}
	mismatch := newManager("127.0.0.1:3001")
	defer mismatch.Close()
	if _, err := mismatch.EnsureHTTPListenerControl(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("EnsureHTTPListenerControl(mismatch) error = %v", err)
	}
}

func TestRestoreForcesEnabledHTTPListenerDisabled(t *testing.T) {
	environment := newHTTPListenerTestEnvironment(t, 8, testHTTPListenerAddress)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	enabled, err := environment.manager.SetHTTPListenerControl(context.Background(), session.Session.Actor, HTTPListenerControlRequest{
		DesiredState: HTTPListenerEnabled, ExpectedVersion: 1, CurrentPassword: testPassword,
		RiskConfirmation: HTTPListenerEnableRiskConfirmation, Audit: requestAudit(SourceWeb),
	})
	if err != nil || enabled.State.DesiredState != HTTPListenerEnabled {
		t.Fatalf("enable = %#v, %v", enabled, err)
	}
	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	defer maintenance.Close()
	if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("maintenance VerifyAuditChain() error = %v", err)
	}
	if err := maintenance.BeginRestore(context.Background()); err != nil {
		t.Fatalf("BeginRestore() error = %v", err)
	}
	if err := maintenance.FinalizeRestore(context.Background(), "admin", []byte("new recovery password for restore")); err != nil {
		t.Fatalf("FinalizeRestore() error = %v", err)
	}
	state, err := environment.manager.EnsureHTTPListenerControl(context.Background())
	if err != nil || state.DesiredState != HTTPListenerDisabled || state.StateVersion != 3 {
		t.Fatalf("post-restore listener state = %#v, %v", state, err)
	}
	var restoreDisableID, finalizeID, restoreDisables int64
	if err := environment.db.QueryRow(`SELECT
		COALESCE(MAX(CASE WHEN action = 'listener.http.restore_disable' THEN event_id ELSE 0 END), 0),
		COALESCE(MAX(CASE WHEN action = 'operator.restore_finalize' THEN event_id ELSE 0 END), 0),
		SUM(CASE WHEN action = 'listener.http.restore_disable' THEN 1 ELSE 0 END)
		FROM m1_audit_events`).Scan(&restoreDisableID, &finalizeID, &restoreDisables); err != nil {
		t.Fatal(err)
	}
	if restoreDisables != 1 || restoreDisableID <= 0 || finalizeID <= restoreDisableID {
		t.Fatalf("restore listener audit order/count = disable %d finalize %d count %d", restoreDisableID, finalizeID, restoreDisables)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain(post-restore) error = %v", err)
	}
}
