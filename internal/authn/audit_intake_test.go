package authn

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"go-file/internal/intake"
	"go-file/internal/migrate"
)

func TestAnchoredAuditDeletionRollbackOrderingAndActorImmutability(t *testing.T) {
	t.Run("actor survives user deletion", func(t *testing.T) {
		environment := newTestEnvironment(t, 3)
		bootstrapAdmin(t, environment)
		user, userPassword := addUser(t, environment, "delete-me", "user")
		session := beginAndLogin(t, environment, user.Username, userPassword, SourceWeb)
		if err := environment.manager.appendActorAudit(context.Background(), session.Session.Actor, requestAudit(SourceWeb), auditEvent{TargetType: "upload", TargetID: session.Session.Actor.OwnerID(), Action: "upload.rejected", Result: "denied", Reason: "invalid_request", After: map[string]interface{}{"owner_id": user.ID}}); err != nil {
			t.Fatal(err)
		}
		if _, err := environment.db.Exec(`DELETE FROM m1_users WHERE id = ?`, user.ID); err != nil {
			t.Fatalf("user deletion blocked by audit actor FK: %v", err)
		}
		var retained int64
		if err := environment.db.QueryRow(`SELECT actor_user_id FROM m1_audit_events WHERE action = 'upload.rejected'`).Scan(&retained); err != nil || retained != user.ID {
			t.Fatalf("retained actor = %d, %v", retained, err)
		}
		if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
			t.Fatalf("VerifyAuditChain() error = %v", err)
		}
	})

	tests := []struct {
		name   string
		tamper func(*testing.T, testEnvironment)
	}{
		{name: "full erasure", tamper: func(t *testing.T, environment testEnvironment) {
			_, _ = environment.db.Exec(`DELETE FROM m1_audit_events`)
			_, _ = environment.db.Exec(`DELETE FROM m1_audit_head`)
		}},
		{name: "head deletion", tamper: func(t *testing.T, environment testEnvironment) {
			_, _ = environment.db.Exec(`DELETE FROM m1_audit_head`)
		}},
		{name: "all event deletion", tamper: func(t *testing.T, environment testEnvironment) {
			_, _ = environment.db.Exec(`DELETE FROM m1_audit_events`)
		}},
		{name: "suffix truncation", tamper: func(t *testing.T, environment testEnvironment) {
			_, _ = environment.db.Exec(`DELETE FROM m1_audit_events WHERE event_id = (SELECT MAX(event_id) FROM m1_audit_events)`)
		}},
		{name: "head rollback without anchor", tamper: func(t *testing.T, environment testEnvironment) {
			_, _ = environment.db.Exec(`UPDATE m1_audit_head SET last_event_id = 1, last_event_hash = (SELECT event_hash FROM m1_audit_events WHERE event_id = 1) WHERE id = 1`)
		}},
		{name: "event ordering", tamper: func(t *testing.T, environment testEnvironment) {
			_, _ = environment.db.Exec(`UPDATE m1_audit_events SET event_id = 99 WHERE event_id = 2`)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			environment := newTestEnvironment(t, 3)
			bootstrapAdmin(t, environment)
			beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
			test.tamper(t, environment)
			if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("VerifyAuditChain() error = %v", err)
			}
			if _, err := environment.manager.EnsureInstallState(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("EnsureInstallState() error = %v", err)
			}
			if _, err := environment.manager.GlobalEpoch(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("GlobalEpoch() error = %v", err)
			}
		})
	}
}

func TestMiddleAuditTamperingIsDetectedByFullVerification(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	if _, err := environment.db.Exec(`UPDATE m1_audit_events SET reason = 'tampered' WHERE event_id = 1`); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.CreateToken(context.Background(), session.Session.Actor, CreateTokenRequest{Name: "bounded-append", Scopes: []Scope{ScopeUpload}, ExpiresAt: environment.clock.Now().Add(time.Hour), Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatalf("CreateToken() bounded append error = %v", err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("VerifyAuditChain() error = %v, want ErrAuditIntegrity", err)
	}
	if _, err := environment.manager.EnsureInstallState(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("EnsureInstallState() error = %v, want ErrAuditIntegrity", err)
	}
}

func TestHistoricalLegacyTokenCreationAuditRemainsVerifiable(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	token := createToken(t, environment, session.Session.Actor, "legacy-audit", []Scope{ScopeUpload}, nil)

	var eventID, occurred, authVersion int64
	var previousHash []byte
	if err := environment.db.QueryRow(`SELECT e.event_id, e.occurred_at, e.previous_hash, t.auth_version FROM m1_audit_events e JOIN m1_api_tokens t ON t.id = ? WHERE e.action = 'token.create' AND e.target_id = CAST(t.id AS TEXT)`, token.Metadata.ID).Scan(&eventID, &occurred, &previousHash, &authVersion); err != nil {
		t.Fatal(err)
	}
	actorID := session.Session.UserID
	record := auditRecord{
		ActorUserID: &actorID,
		AuthMethod:  AuthMethodSession,
		Metadata:    requestAudit(SourceWeb),
		Event: auditEvent{
			TargetType: "api_token", TargetID: fmt.Sprint(token.Metadata.ID), Action: "token.create", Result: "success", Reason: "api_token_created",
			After: map[string]interface{}{"scopes": string(ScopeUpload), "user_id": actorID, "auth_version": authVersion},
		},
	}
	_, _, legacyAfter, canonical, err := canonicalHistoricalAuditEvent(eventID, fromMicros(occurred), record)
	if err != nil {
		t.Fatalf("canonicalHistoricalAuditEvent() error = %v", err)
	}
	if _, _, _, _, err := canonicalAuditEvent(eventID, fromMicros(occurred), record); !errors.Is(err, ErrInvalidAuditEvent) {
		t.Fatalf("new-event validation accepted legacy schema: %v", err)
	}
	eventHash := keyedHMAC(environment.keys.Audit, "audit-event", previousHash, canonical)
	anchor := environment.manager.auditAnchor(eventID, eventHash)
	if _, err := environment.db.Exec(`UPDATE m1_audit_events SET after_json = ?, event_hash = ? WHERE event_id = ?`, legacyAfter, eventHash, eventID); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`UPDATE m1_audit_head SET last_event_hash = ?, anchor_hmac = ? WHERE id = 1`, eventHash, anchor); err != nil {
		t.Fatal(err)
	}
	if count, err := environment.manager.VerifyAuditChain(context.Background()); err != nil || count != eventID {
		t.Fatalf("VerifyAuditChain(legacy token.create) = %d, %v", count, err)
	}
}

func TestAuditZeroHeadRejectsRemainingEvents(t *testing.T) {
	environment := newTestEnvironment(t, 2)
	request := BootstrapNetworkRequest{BootstrapRequest: BootstrapRequest{Username: "admin", Password: testPassword, Audit: requestAudit(SourceWeb)}}
	if _, err := environment.manager.BootstrapNetwork(context.Background(), request); !errors.Is(err, ErrBootstrapDenied) {
		t.Fatalf("BootstrapNetwork() error = %v", err)
	}
	zero := make([]byte, 32)
	if _, err := environment.db.Exec(`UPDATE m1_audit_head SET last_event_id = 0, last_event_hash = ?, anchor_hmac = ? WHERE id = 1`, zero, environment.manager.auditAnchor(0, zero)); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("VerifyAuditChain(zero head with event) error = %v", err)
	}
}

func TestAuditAppendRejectsTamperedHeadOrTail(t *testing.T) {
	tests := []struct {
		name   string
		tamper func(*testing.T, testEnvironment)
	}{
		{name: "current tail content", tamper: func(t *testing.T, environment testEnvironment) {
			_, _ = environment.db.Exec(`UPDATE m1_audit_events SET reason = 'tampered' WHERE event_id = (SELECT MAX(event_id) FROM m1_audit_events)`)
		}},
		{name: "current tail hash", tamper: func(t *testing.T, environment testEnvironment) {
			_, _ = environment.db.Exec(`UPDATE m1_audit_events SET event_hash = zeroblob(32) WHERE event_id = (SELECT MAX(event_id) FROM m1_audit_events)`)
		}},
		{name: "head", tamper: func(t *testing.T, environment testEnvironment) {
			_, _ = environment.db.Exec(`UPDATE m1_audit_head SET last_event_hash = zeroblob(32) WHERE id = 1`)
		}},
		{name: "deleted suffix", tamper: func(t *testing.T, environment testEnvironment) {
			_, _ = environment.db.Exec(`DELETE FROM m1_audit_events WHERE event_id = (SELECT MAX(event_id) FROM m1_audit_events)`)
		}},
		{name: "all events deleted", tamper: func(t *testing.T, environment testEnvironment) {
			_, _ = environment.db.Exec(`DELETE FROM m1_audit_events`)
		}},
		{name: "full erasure", tamper: func(t *testing.T, environment testEnvironment) {
			_, _ = environment.db.Exec(`DELETE FROM m1_audit_events`)
			_, _ = environment.db.Exec(`DELETE FROM m1_audit_head`)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			environment := newTestEnvironment(t, 2)
			bootstrapAdmin(t, environment)
			seedAuditHistory(t, environment, 3)
			test.tamper(t, environment)
			tx, err := environment.db.BeginTx(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer rollback(tx)
			err = environment.manager.appendAuditTx(context.Background(), tx, environment.clock.Now(), recoveryAuditFixture("cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"))
			if !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("appendAuditTx() error = %v, want ErrAuditIntegrity", err)
			}
		})
	}
}

func TestAuthenticationRejectsTamperedCurrentAuditEvent(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	token := createToken(t, environment, session.Session.Actor, "tail-check", []Scope{ScopeUpload}, nil)
	if _, err := environment.db.Exec(`UPDATE m1_audit_events SET reason = 'tampered' WHERE event_id = (SELECT MAX(event_id) FROM m1_audit_events)`); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.AuthenticateSession(context.Background(), session.Cookie.Value, requestAudit(SourceWeb)); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("AuthenticateSession() error = %v, want ErrAuditIntegrity", err)
	}
	if _, err := environment.manager.AuthenticateToken(context.Background(), token.Token, requestAudit(SourceAPI), ScopeUpload); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("AuthenticateToken() error = %v, want ErrAuditIntegrity", err)
	}
}

func TestMalformedStoredTokenScopesAreAudited(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	token := createToken(t, environment, session.Session.Actor, "bad-scopes", []Scope{ScopeUpload}, nil)
	if _, err := environment.db.Exec(`UPDATE m1_api_tokens SET scopes = 'unknown' WHERE id = ?`, token.Metadata.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.AuthenticateToken(context.Background(), token.Token, requestAudit(SourceAPI), ScopeUpload); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("AuthenticateToken() error = %v, want ErrUnauthenticated", err)
	}
	var denied int
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'auth.denied' AND reason = 'scope_rejected'`).Scan(&denied); err != nil || denied != 1 {
		t.Fatalf("scope denial audit count = %d, %v; want 1", denied, err)
	}
}

func TestIntakeServiceSQLStoreCommitAuditFailureAndReconciliation(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	uploadToken := createToken(t, environment, session.Session.Actor, "upload", []Scope{ScopeUpload}, nil)
	principal := authenticateToken(t, environment, uploadToken.Token, ScopeUpload)
	bound, err := environment.manager.BindActor(context.Background(), principal.Actor, requestAudit(SourceAPI))
	if err != nil {
		t.Fatal(err)
	}
	service := newIntakeService(t, environment)
	payload := []byte("plain upload content\n")
	size := int64(len(payload))
	result, err := service.Upload(context.Background(), intake.Request{Principal: bound, OriginalFilename: "note.txt", DeclaredMIME: "text/plain", ExpectedSize: &size, Payload: bytes.NewReader(payload)})
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	var status string
	var artifactExpected int64
	var received int64
	var released int64
	if err := environment.db.QueryRow(`SELECT i.status, i.received_size, i.artifact_expected, q.released_at FROM m1_upload_intakes i JOIN m1_quota_reservations q ON q.intake_id = i.id WHERE i.storage_key = ?`, result.StorageKey).Scan(&status, &received, &artifactExpected, &released); err != nil {
		t.Fatal(err)
	}
	if status != "staged" || received != size || artifactExpected != 1 || released == 0 {
		t.Fatalf("intake state status=%q received=%d artifact_expected=%d released=%d", status, received, artifactExpected, released)
	}
	var commitAudits int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'upload.committed' AND target_id = ?`, result.StorageKey).Scan(&commitAudits); err != nil || commitAudits != 1 {
		t.Fatalf("commit audit count = %d, %v", commitAudits, err)
	}
	commitEvent := intake.AuditEvent{Action: intake.AuditCommitted, OwnerID: bound.OwnerID(), Principal: bound, StorageKey: result.StorageKey, Size: result.Size, SHA256: result.SHA256}
	if err := environment.manager.IntakeStore().CommitWithAudit(context.Background(), result, commitEvent); err != nil {
		t.Fatalf("idempotent CommitWithAudit() error = %v", err)
	}
	if err := environment.manager.IntakeStore().ConfirmCommit(context.Background(), result); err != nil {
		t.Fatalf("ConfirmCommit() error = %v", err)
	}
	wrongDurability := result
	if result.Durability == intake.DurabilityFileAndDirectorySynced {
		wrongDurability.Durability = intake.DurabilityFileSyncedDirectoryUnsupported
	} else {
		wrongDurability.Durability = intake.DurabilityFileAndDirectorySynced
	}
	if err := environment.manager.IntakeStore().ConfirmCommit(context.Background(), wrongDurability); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("ConfirmCommit(wrong durability) error = %v; want ErrAuditIntegrity", err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'upload.committed' AND target_id = ?`, result.StorageKey).Scan(&commitAudits); err != nil || commitAudits != 1 {
		t.Fatalf("reconciled commit audit count = %d, %v", commitAudits, err)
	}
}

func TestIntakeCommitAuditRollbackAndFailedUploadRelease(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	store := environment.manager.IntakeStore()
	storageKey := strings.Repeat("a", 64)
	reservation := intake.Reservation{StorageKey: storageKey, ArtifactID: intakeArtifactID(storageKey), OwnerID: bound.OwnerID(), Principal: bound, OriginalFilename: "a.txt", DeclaredMIME: "text/plain", ExpectedSize: 3}
	if err := store.Reserve(context.Background(), reservation, reservationAudit(reservation)); err != nil {
		t.Fatalf("Reserve() error = %v", err)
	}
	if err := store.ExpectArtifact(context.Background(), reservation); err != nil {
		t.Fatalf("ExpectArtifact() error = %v", err)
	}
	if _, err := environment.db.Exec(`CREATE TRIGGER reject_upload_audit BEFORE INSERT ON m1_audit_events WHEN NEW.action = 'upload.committed' BEGIN SELECT RAISE(ABORT, 'reject'); END`); err != nil {
		t.Fatal(err)
	}
	artifactIdentity := strings.Repeat("c", 48)
	if err := store.BindArtifact(context.Background(), intake.ArtifactBinding{StorageKey: storageKey, ArtifactID: reservation.ArtifactID, Identity: artifactIdentity}); err != nil {
		t.Fatalf("BindArtifact() error = %v", err)
	}
	result := intake.Result{StorageKey: storageKey, ArtifactIdentity: artifactIdentity, OwnerID: bound.OwnerID(), Principal: bound, OriginalFilename: "a.txt", MIME: "text/plain", Size: 3, SHA256: strings.Repeat("b", 64), Durability: intake.DurabilityFileSyncedDirectoryUnsupported}
	event := intake.AuditEvent{Action: intake.AuditCommitted, OwnerID: bound.OwnerID(), Principal: bound, StorageKey: storageKey, Size: 3, SHA256: result.SHA256}
	if err := store.CommitWithAudit(context.Background(), result, event); !errors.Is(err, intake.ErrCommitAborted) {
		t.Fatalf("CommitWithAudit() error = %v", err)
	}
	var status string
	var released interface{}
	if err := environment.db.QueryRow(`SELECT i.status, q.released_at FROM m1_upload_intakes i JOIN m1_quota_reservations q ON q.intake_id = i.id WHERE i.storage_key = ?`, storageKey).Scan(&status, &released); err != nil {
		t.Fatal(err)
	}
	if status != "reserved" || released != nil {
		t.Fatalf("commit rollback state status=%q released=%v", status, released)
	}
	_, _ = environment.db.Exec(`DROP TRIGGER reject_upload_audit`)

	service := newIntakeService(t, environment)
	declared := int64(10)
	_, uploadErr := service.Upload(context.Background(), intake.Request{Principal: bound, OriginalFilename: "short.txt", DeclaredMIME: "text/plain", ExpectedSize: &declared, Payload: bytes.NewReader([]byte("tiny"))})
	if uploadErr == nil {
		t.Fatal("short upload unexpectedly succeeded")
	}
	var failed, failedReleased int64
	if err := environment.db.QueryRow(`SELECT COUNT(*), COUNT(q.released_at) FROM m1_upload_intakes i JOIN m1_quota_reservations q ON q.intake_id = i.id WHERE i.status = 'failed'`).Scan(&failed, &failedReleased); err != nil {
		t.Fatal(err)
	}
	if failed == 0 || failedReleased != failed {
		t.Fatalf("failed intakes=%d released=%d", failed, failedReleased)
	}
	if err := migrate.VerifyLiveSchema(context.Background(), environment.db, migrate.SQLite); err != nil {
		t.Fatalf("VerifyLiveSchema(after bound upload failure) error = %v", err)
	}
}

func TestIntakeCommitCanceledBeforeTransactionIsAborted(t *testing.T) {
	environment := newTestEnvironment(t, 2)
	store := environment.manager.IntakeStore()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := store.CommitWithAudit(ctx, intake.Result{}, intake.AuditEvent{})
	if !errors.Is(err, intake.ErrCommitAborted) || errors.Is(err, intake.ErrCommitUnknown) {
		t.Fatalf("CommitWithAudit(canceled) error = %v; want known abort", err)
	}
}

func TestIntakeStartupRecoveryRollsBackWithSystemAudit(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "intake")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	capacity := intake.CapacityCheckerFunc(func(context.Context, string, string) (intake.Capacity, error) {
		return intake.Capacity{TotalBytes: 100 << 30, AvailableBytes: 90 << 30}, nil
	})
	crashService, err := intake.New(root, &panicCommitStore{Store: environment.manager.IntakeStore()}, capacity, environment.manager.IntakeAudit(), &intakeSequenceReader{}, intake.Options{})
	if err != nil {
		t.Fatal(err)
	}
	store := environment.manager.IntakeStore()
	payload := []byte("SQL recovery content\n")
	func() {
		defer func() {
			if recovered := recover(); recovered != panicCommitValue {
				t.Fatalf("recovered panic = %v; want simulated commit crash", recovered)
			}
		}()
		size := int64(len(payload))
		_, _ = crashService.Upload(context.Background(), intake.Request{Principal: bound, OriginalFilename: "recovered.txt", DeclaredMIME: "text/plain", ExpectedSize: &size, Payload: bytes.NewReader(payload)})
	}()
	if err := crashService.Close(); err != nil {
		t.Fatal(err)
	}
	var validKey string
	if err := environment.db.QueryRow(`SELECT storage_key FROM m1_upload_intakes WHERE status = 'reserved'`).Scan(&validKey); err != nil {
		t.Fatal(err)
	}
	missingKey := strings.Repeat("d", 64)
	reservation := intake.Reservation{
		StorageKey: missingKey, ArtifactID: intakeArtifactID(missingKey), OwnerID: bound.OwnerID(), Principal: bound,
		OriginalFilename: "recovered.txt", DeclaredMIME: "text/plain", ExpectedSize: 7,
	}
	if err := store.Reserve(context.Background(), reservation, reservationAudit(reservation)); err != nil {
		t.Fatalf("Reserve(%s) error = %v", missingKey, err)
	}
	service, err := intake.New(root, store, capacity, environment.manager.IntakeAudit(), &intakeSequenceReader{}, intake.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = service.Close() })
	if err := service.ReconcileStartup(context.Background()); runtime.GOOS == "windows" {
		if !errors.Is(err, intake.ErrPlacement) {
			t.Fatalf("first ReconcileStartup() error = %v; want fail-closed placement error", err)
		}
		if closeErr := service.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
		service, err = intake.New(root, store, capacity, environment.manager.IntakeAudit(), &intakeSequenceReader{}, intake.Options{})
		if err != nil {
			t.Fatalf("New(durability restart) error = %v", err)
		}
		if err := service.ReconcileStartup(context.Background()); err != nil {
			t.Fatalf("second ReconcileStartup() error = %v", err)
		}
	} else if err != nil {
		t.Fatalf("ReconcileStartup() error = %v", err)
	}
	var validStatus, missingStatus string
	var validReleased, missingReleased sql.NullInt64
	if err := environment.db.QueryRow(`SELECT i.status, q.released_at FROM m1_upload_intakes i JOIN m1_quota_reservations q ON q.intake_id = i.id WHERE i.storage_key = ?`, validKey).Scan(&validStatus, &validReleased); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT i.status, q.released_at FROM m1_upload_intakes i JOIN m1_quota_reservations q ON q.intake_id = i.id WHERE i.storage_key = ?`, missingKey).Scan(&missingStatus, &missingReleased); err != nil {
		t.Fatal(err)
	}
	if validStatus != "failed" || !validReleased.Valid || missingStatus != "failed" || !missingReleased.Valid {
		t.Fatalf("recovery state valid=%q/%v missing=%q/%v", validStatus, validReleased.Valid, missingStatus, missingReleased.Valid)
	}
	if _, err := os.Lstat(filepath.Join(root, intake.StagedDirectoryName, validKey)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("interrupted staged blob remains after rollback: %v", err)
	}
	var count int64
	var method, source string
	if err := environment.db.QueryRow(`SELECT COUNT(*), MIN(auth_method), MIN(source_channel) FROM m1_audit_events WHERE action = 'upload.recovery_rolled_back'`).Scan(&count, &method, &source); err != nil {
		t.Fatal(err)
	}
	if count != 2 || method != string(AuthMethodSystem) || source != string(SourceSystem) {
		t.Fatalf("recovery audit = count %d method %q source %q", count, method, source)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'upload.recovered'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("system commit audit count = %d, %v; want zero", count, err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain() after recovery error = %v", err)
	}
}

func TestIntakeFailureAndRecoveryAuditRollbackAtomically(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	store := environment.manager.IntakeStore()

	for _, test := range []struct {
		key    string
		action string
		apply  func(intake.Reservation) error
	}{
		{
			key: strings.Repeat("e", 64), action: "upload.failed",
			apply: func(reservation intake.Reservation) error {
				failure := intake.Failure{StorageKey: reservation.StorageKey, OwnerID: reservation.OwnerID, Principal: reservation.Principal, Reason: "request_failed"}
				event := intake.AuditEvent{Action: intake.AuditFailed, OwnerID: reservation.OwnerID, Principal: reservation.Principal, StorageKey: reservation.StorageKey, Reason: failure.Reason}
				return store.Fail(context.Background(), failure, event)
			},
		},
		{
			key: strings.Repeat("f", 64), action: "upload.recovery_rolled_back",
			apply: func(reservation intake.Reservation) error {
				return store.RollbackRecovery(context.Background(), intake.RecoveryRecord{StorageKey: reservation.StorageKey, ArtifactID: reservation.ArtifactID, OwnerID: reservation.OwnerID, OriginalFilename: reservation.OriginalFilename, DeclaredMIME: reservation.DeclaredMIME, ExpectedSize: reservation.ExpectedSize, Status: "reserved"})
			},
		},
	} {
		t.Run(test.action, func(t *testing.T) {
			reservation := intake.Reservation{StorageKey: test.key, ArtifactID: intakeArtifactID(test.key), OwnerID: bound.OwnerID(), Principal: bound, OriginalFilename: "atomic.txt", DeclaredMIME: "text/plain", ExpectedSize: 3}
			if err := store.Reserve(context.Background(), reservation, reservationAudit(reservation)); err != nil {
				t.Fatal(err)
			}
			triggerName := "reject_" + strings.ReplaceAll(test.action, ".", "_")
			if _, err := environment.db.Exec(`CREATE TRIGGER ` + triggerName + ` BEFORE INSERT ON m1_audit_events WHEN NEW.action = '` + test.action + `' BEGIN SELECT RAISE(ABORT, 'reject'); END`); err != nil {
				t.Fatal(err)
			}
			if err := test.apply(reservation); err == nil {
				t.Fatal("terminal transition unexpectedly succeeded")
			}
			if _, err := environment.db.Exec(`DROP TRIGGER ` + triggerName); err != nil {
				t.Fatal(err)
			}
			var status string
			var released sql.NullInt64
			if err := environment.db.QueryRow(`SELECT i.status, q.released_at FROM m1_upload_intakes i JOIN m1_quota_reservations q ON q.intake_id = i.id WHERE i.storage_key = ?`, reservation.StorageKey).Scan(&status, &released); err != nil {
				t.Fatal(err)
			}
			if status != "reserved" || released.Valid {
				t.Fatalf("audit rollback state status=%q released=%v", status, released.Valid)
			}
		})
	}
}

func TestIntakeCleanupPendingTransitionsAreAtomicAndIdempotent(t *testing.T) {
	environment := newTestEnvironment(t, 6)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	store := environment.manager.IntakeStore()

	for index, transition := range []string{"failure", "recovery"} {
		t.Run(transition, func(t *testing.T) {
			key := fmt.Sprintf("%064x", index+100)
			reservation := intake.Reservation{
				StorageKey: key, ArtifactID: intakeArtifactID(key), OwnerID: bound.OwnerID(), Principal: bound,
				OriginalFilename: transition + ".txt", DeclaredMIME: "text/plain", ExpectedSize: 3,
			}
			if err := store.Reserve(context.Background(), reservation, reservationAudit(reservation)); err != nil {
				t.Fatal(err)
			}
			if err := store.ExpectArtifact(context.Background(), reservation); err != nil {
				t.Fatal(err)
			}
			identity := strings.Repeat(fmt.Sprintf("%x", index+10), 48)
			if err := store.BindArtifact(context.Background(), intake.ArtifactBinding{StorageKey: key, ArtifactID: reservation.ArtifactID, Identity: identity}); err != nil {
				t.Fatal(err)
			}

			var original intake.RecoveryRecord
			if transition == "failure" {
				failure := intake.Failure{StorageKey: key, OwnerID: reservation.OwnerID, Principal: bound, Reason: "request_failed", ArtifactExpected: true, ArtifactIdentity: identity, CleanupPending: true}
				event := intake.AuditEvent{Action: intake.AuditFailed, OwnerID: reservation.OwnerID, Principal: bound, StorageKey: key, Reason: failure.Reason}
				if err := store.Fail(context.Background(), failure, event); err != nil {
					t.Fatal(err)
				}
				if err := store.Fail(context.Background(), failure, event); err != nil {
					t.Fatalf("idempotent Fail() error = %v", err)
				}
			} else {
				original = intake.RecoveryRecord{StorageKey: key, ArtifactID: reservation.ArtifactID, OwnerID: reservation.OwnerID, OriginalFilename: reservation.OriginalFilename, DeclaredMIME: reservation.DeclaredMIME, ExpectedSize: reservation.ExpectedSize, Status: "reserved", ArtifactExpected: true, ArtifactIdentity: identity, CleanupPending: true}
				if err := store.RollbackRecovery(context.Background(), original); err != nil {
					t.Fatal(err)
				}
				if err := store.RollbackRecovery(context.Background(), original); err != nil {
					t.Fatalf("idempotent cleanup-pending RollbackRecovery() error = %v", err)
				}
			}

			record, present, err := store.LookupRecovery(context.Background(), key)
			if err != nil || !present {
				t.Fatalf("LookupRecovery(cleanup pending) = %+v, %v, %v", record, present, err)
			}
			if record.Status != "failed" || !record.ArtifactExpected || !record.CleanupPending || record.ArtifactIdentity != identity {
				t.Fatalf("cleanup-pending record = %+v", record)
			}
			var status string
			var expected, released, failedAudits, recoveryAudits int64
			if err := environment.db.QueryRow(`SELECT i.status, i.artifact_expected, COUNT(q.released_at), (SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_id = i.storage_key AND a.action = 'upload.failed'), (SELECT COUNT(*) FROM m1_audit_events a WHERE a.target_id = i.storage_key AND a.action = 'upload.recovery_rolled_back') FROM m1_upload_intakes i JOIN m1_quota_reservations q ON q.intake_id = i.id WHERE i.storage_key = ? GROUP BY i.id`, key).Scan(&status, &expected, &released, &failedAudits, &recoveryAudits); err != nil {
				t.Fatal(err)
			}
			if status != "failed" || expected != 1 || released != 1 || failedAudits+recoveryAudits != 1 {
				t.Fatalf("pending SQL state status=%q expected=%d released=%d audits=%d/%d", status, expected, released, failedAudits, recoveryAudits)
			}
			if transition == "failure" && (failedAudits != 1 || recoveryAudits != 0) || transition == "recovery" && (failedAudits != 0 || recoveryAudits != 1) {
				t.Fatalf("pending audit actions failed=%d recovery=%d", failedAudits, recoveryAudits)
			}

			if err := store.RollbackRecovery(context.Background(), record); err != nil {
				t.Fatalf("RollbackRecovery(absence proof) error = %v", err)
			}
			if err := store.RollbackRecovery(context.Background(), record); err != nil {
				t.Fatalf("idempotent RollbackRecovery(absence proof) error = %v", err)
			}
			if err := environment.db.QueryRow(`SELECT artifact_expected FROM m1_upload_intakes WHERE storage_key = ?`, key).Scan(&expected); err != nil || expected != 0 {
				t.Fatalf("cleared artifact_expected = %d, %v; want 0", expected, err)
			}
			if _, present, err := store.LookupRecovery(context.Background(), key); err != nil || present {
				t.Fatalf("LookupRecovery(cleared) present=%v error=%v", present, err)
			}
		})
	}
	if err := migrate.VerifyLiveSchema(context.Background(), environment.db, migrate.SQLite); err != nil {
		t.Fatalf("VerifyLiveSchema() error = %v", err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain() error = %v", err)
	}
}

func TestIntakeFailureReplayRequiresExactTransition(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	store := environment.manager.IntakeStore()
	key := strings.Repeat("9", 64)
	reservation := intake.Reservation{
		StorageKey: key, ArtifactID: intakeArtifactID(key), OwnerID: bound.OwnerID(), Principal: bound,
		OriginalFilename: "replay.txt", DeclaredMIME: "text/plain", ExpectedSize: 3,
	}
	if err := store.Reserve(context.Background(), reservation, reservationAudit(reservation)); err != nil {
		t.Fatal(err)
	}
	if err := store.ExpectArtifact(context.Background(), reservation); err != nil {
		t.Fatal(err)
	}
	identity := strings.Repeat("a", 48)
	if err := store.BindArtifact(context.Background(), intake.ArtifactBinding{StorageKey: key, ArtifactID: reservation.ArtifactID, Identity: identity}); err != nil {
		t.Fatal(err)
	}
	failure := intake.Failure{StorageKey: key, OwnerID: reservation.OwnerID, Principal: bound, Reason: "request_failed", ArtifactExpected: true, ArtifactIdentity: identity}
	event := intake.AuditEvent{Action: intake.AuditFailed, OwnerID: reservation.OwnerID, Principal: bound, StorageKey: key, Reason: failure.Reason}
	if err := store.Fail(context.Background(), failure, event); err != nil {
		t.Fatal(err)
	}
	if err := store.Fail(context.Background(), failure, event); err != nil {
		t.Fatalf("exact Fail() replay error = %v", err)
	}

	changedPrecondition := failure
	changedPrecondition.ArtifactExpected = false
	if err := store.Fail(context.Background(), changedPrecondition, event); err == nil {
		t.Fatal("Fail() accepted a changed artifact precondition")
	}
	changedReason := failure
	changedReason.Reason = "size_mismatch"
	changedEvent := event
	changedEvent.Reason = changedReason.Reason
	if err := store.Fail(context.Background(), changedReason, changedEvent); err == nil {
		t.Fatal("Fail() accepted a changed failure reason")
	}
	var audits int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE target_id = ? AND action = 'upload.failed'`, key).Scan(&audits); err != nil || audits != 1 {
		t.Fatalf("failure audits = %d, %v; want 1", audits, err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain() error = %v", err)
	}
}

func TestIntakeCleanupPendingAllowsRecoveryIdentityBinding(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	store := environment.manager.IntakeStore()
	key := strings.Repeat("8", 64)
	reservation := intake.Reservation{
		StorageKey: key, ArtifactID: intakeArtifactID(key), OwnerID: bound.OwnerID(), Principal: bound,
		OriginalFilename: "reappeared.txt", DeclaredMIME: "text/plain", ExpectedSize: 0,
	}
	if err := store.Reserve(context.Background(), reservation, reservationAudit(reservation)); err != nil {
		t.Fatal(err)
	}
	if err := store.ExpectArtifact(context.Background(), reservation); err != nil {
		t.Fatal(err)
	}
	failure := intake.Failure{StorageKey: key, OwnerID: reservation.OwnerID, Principal: bound, Reason: "payload_io", ArtifactExpected: true, CleanupPending: true}
	event := intake.AuditEvent{Action: intake.AuditFailed, OwnerID: reservation.OwnerID, Principal: bound, StorageKey: key, Reason: failure.Reason}
	if err := store.Fail(context.Background(), failure, event); err != nil {
		t.Fatal(err)
	}
	identity := strings.Repeat("b", 48)
	if err := store.BindArtifact(context.Background(), intake.ArtifactBinding{StorageKey: key, ArtifactID: reservation.ArtifactID, Identity: identity}); err != nil {
		t.Fatalf("BindArtifact(cleanup pending) error = %v", err)
	}
	record, present, err := store.LookupRecovery(context.Background(), key)
	if err != nil || !present || record.Status != "failed" || !record.CleanupPending || record.ArtifactIdentity != identity {
		t.Fatalf("LookupRecovery() = %+v, %v, %v", record, present, err)
	}
	if err := store.RollbackRecovery(context.Background(), record); err != nil {
		t.Fatalf("RollbackRecovery() error = %v", err)
	}
}

func TestIntakeRecoveryPaginationCoversMixedStates(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	store := environment.manager.IntakeStore()
	want := make([]string, 0, 150)
	for index := 0; index < 150; index++ {
		key := fmt.Sprintf("%064x", index+1000)
		reservation := intake.Reservation{
			StorageKey: key, ArtifactID: intakeArtifactID(key), OwnerID: bound.OwnerID(), Principal: bound,
			OriginalFilename: fmt.Sprintf("page-%03d.txt", index), DeclaredMIME: "text/plain", ExpectedSize: 3,
		}
		if err := store.Reserve(context.Background(), reservation, reservationAudit(reservation)); err != nil {
			t.Fatalf("Reserve(%d) error = %v", index, err)
		}
		switch {
		case index%31 == 0:
			if err := store.ExpectArtifact(context.Background(), reservation); err != nil {
				t.Fatal(err)
			}
			identity := fmt.Sprintf("%048x", index+1)
			if err := store.BindArtifact(context.Background(), intake.ArtifactBinding{StorageKey: key, ArtifactID: reservation.ArtifactID, Identity: identity}); err != nil {
				t.Fatal(err)
			}
			result := intake.Result{StorageKey: key, ArtifactIdentity: identity, OwnerID: bound.OwnerID(), Principal: bound, OriginalFilename: reservation.OriginalFilename, MIME: reservation.DeclaredMIME, Size: reservation.ExpectedSize, SHA256: strings.Repeat("a", 64), Durability: intake.DurabilityFileAndDirectorySynced}
			event := intake.AuditEvent{Action: intake.AuditCommitted, OwnerID: bound.OwnerID(), Principal: bound, StorageKey: key, Size: result.Size, SHA256: result.SHA256}
			if err := store.CommitWithAudit(context.Background(), result, event); err != nil {
				t.Fatal(err)
			}
			want = append(want, key)
		case index%17 == 0:
			failure := intake.Failure{StorageKey: key, OwnerID: bound.OwnerID(), Principal: bound, Reason: "request_failed"}
			event := intake.AuditEvent{Action: intake.AuditFailed, OwnerID: bound.OwnerID(), Principal: bound, StorageKey: key, Reason: failure.Reason}
			if err := store.Fail(context.Background(), failure, event); err != nil {
				t.Fatal(err)
			}
		case index%11 == 0:
			if err := store.ExpectArtifact(context.Background(), reservation); err != nil {
				t.Fatal(err)
			}
			failure := intake.Failure{StorageKey: key, OwnerID: bound.OwnerID(), Principal: bound, Reason: "request_failed", ArtifactExpected: true, CleanupPending: true}
			event := intake.AuditEvent{Action: intake.AuditFailed, OwnerID: bound.OwnerID(), Principal: bound, StorageKey: key, Reason: failure.Reason}
			if err := store.Fail(context.Background(), failure, event); err != nil {
				t.Fatal(err)
			}
			want = append(want, key)
		default:
			want = append(want, key)
		}
	}

	got := make([]string, 0, len(want))
	query := intake.RecoveryQuery{IncludeStaged: true}
	for {
		records, err := store.ListRecovery(context.Background(), query)
		if err != nil {
			t.Fatalf("ListRecovery(after %q) error = %v", query.AfterStorageKey, err)
		}
		for _, record := range records {
			got = append(got, record.StorageKey)
		}
		if len(records) < intake.RecoveryBatchSize {
			break
		}
		query.AfterStorageKey = records[len(records)-1].StorageKey
	}
	match := len(got) == len(want)
	for index := 0; match && index < len(got); index++ {
		match = got[index] == want[index]
	}
	if !match {
		t.Fatalf("paginated recovery keys = %d, want %d; first mismatch in mixed-state ordering", len(got), len(want))
	}
	if len(got) <= intake.RecoveryBatchSize {
		t.Fatalf("paginated recovery returned %d records; test did not cross batch boundary", len(got))
	}
}

func TestIntakeReservationAuditRollsBackAtomically(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, "admin", testPassword, SourceWeb)
	bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`CREATE TRIGGER reject_upload_reserved BEFORE INSERT ON m1_audit_events WHEN NEW.action = 'upload.reserved' BEGIN SELECT RAISE(ABORT, 'reject'); END`); err != nil {
		t.Fatal(err)
	}
	reservation := intake.Reservation{
		StorageKey: strings.Repeat("9", 64), ArtifactID: strings.Repeat("8", 64), OwnerID: bound.OwnerID(), Principal: bound,
		OriginalFilename: "atomic.txt", DeclaredMIME: "text/plain", ExpectedSize: 3,
	}
	if err := environment.manager.IntakeStore().Reserve(context.Background(), reservation, reservationAudit(reservation)); err == nil {
		t.Fatal("Reserve() unexpectedly succeeded")
	}
	var intakes, quotas int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_upload_intakes WHERE storage_key = ?`, reservation.StorageKey).Scan(&intakes); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_quota_reservations`).Scan(&quotas); err != nil {
		t.Fatal(err)
	}
	if intakes != 0 || quotas != 0 {
		t.Fatalf("audit failure left intakes=%d quotas=%d", intakes, quotas)
	}
}

func newIntakeService(t *testing.T, environment testEnvironment) *intake.Service {
	t.Helper()
	root, err := os.MkdirTemp("", "authn-intake-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	capacity := intake.CapacityCheckerFunc(func(context.Context, string, string) (intake.Capacity, error) {
		return intake.Capacity{TotalBytes: 100 << 30, AvailableBytes: 90 << 30, TempBytes: 0}, nil
	})
	service, err := intake.New(root, environment.manager.IntakeStore(), capacity, environment.manager.IntakeAudit(), &intakeSequenceReader{}, intake.Options{})
	if err != nil {
		t.Fatalf("intake.New() error = %v", err)
	}
	t.Cleanup(func() { _ = service.Close() })
	return service
}

func reservationAudit(reservation intake.Reservation) intake.AuditEvent {
	return intake.AuditEvent{Action: intake.AuditReserved, OwnerID: reservation.OwnerID, Principal: reservation.Principal, StorageKey: reservation.StorageKey, Size: reservation.ExpectedSize}
}

func intakeArtifactID(storageKey string) string {
	digest := sha256.Sum256([]byte("artifact:" + storageKey))
	return hex.EncodeToString(digest[:])
}

const panicCommitValue = "simulated commit crash"

type panicCommitStore struct{ intake.Store }

func (*panicCommitStore) CommitWithAudit(context.Context, intake.Result, intake.AuditEvent) error {
	panic(panicCommitValue)
}

type intakeSequenceReader struct {
	mu   sync.Mutex
	next byte
}

func (reader *intakeSequenceReader) Read(value []byte) (int, error) {
	reader.mu.Lock()
	defer reader.mu.Unlock()
	for index := range value {
		value[index] = reader.next
	}
	reader.next++
	return len(value), nil
}

type randReader struct{}

func (randReader) Read(value []byte) (int, error) {
	for index := range value {
		value[index] = byte(index + 1)
	}
	return len(value), nil
}
