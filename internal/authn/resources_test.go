package authn

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go-file/internal/intake"
	"go-file/internal/migrate"

	"github.com/mattn/go-sqlite3"
)

const deleteCommitFaultDriverName = "authn-delete-commit-fault-sqlite3"

var deleteCommitFaults = &deleteCommitFaultController{}

func init() {
	sql.Register(deleteCommitFaultDriverName, &deleteCommitFaultDriver{Driver: &sqlite3.SQLiteDriver{}, faults: deleteCommitFaults})
}

type deleteCommitFaultMode uint8

const (
	deleteCommitNoFault deleteCommitFaultMode = iota
	deleteCommitAppliedError
	deleteCommitRolledBackError
	deleteCommitAppliedConfirmationUnavailable
)

type deleteCommitFaultController struct {
	mu                      sync.Mutex
	mode                    deleteCommitFaultMode
	confirmationUnavailable bool
}

func (faults *deleteCommitFaultController) arm(mode deleteCommitFaultMode) {
	faults.mu.Lock()
	faults.mode = mode
	faults.confirmationUnavailable = false
	faults.mu.Unlock()
}

func (faults *deleteCommitFaultController) begin() (deleteCommitFaultMode, error) {
	faults.mu.Lock()
	defer faults.mu.Unlock()
	if faults.confirmationUnavailable {
		faults.confirmationUnavailable = false
		return deleteCommitNoFault, errors.New("injected delete confirmation failure")
	}
	mode := faults.mode
	faults.mode = deleteCommitNoFault
	return mode, nil
}

type deleteCommitFaultDriver struct {
	driver.Driver
	faults *deleteCommitFaultController
}

func (faultDriver *deleteCommitFaultDriver) Open(name string) (driver.Conn, error) {
	connection, err := faultDriver.Driver.Open(name)
	if err != nil {
		return nil, err
	}
	return &deleteCommitFaultConn{Conn: connection, faults: faultDriver.faults}, nil
}

type deleteCommitFaultConn struct {
	driver.Conn
	faults *deleteCommitFaultController
}

func (connection *deleteCommitFaultConn) BeginTx(ctx context.Context, options driver.TxOptions) (driver.Tx, error) {
	mode, err := connection.faults.begin()
	if err != nil {
		return nil, err
	}
	beginner, ok := connection.Conn.(driver.ConnBeginTx)
	if !ok {
		return nil, driver.ErrSkip
	}
	transaction, err := beginner.BeginTx(ctx, options)
	if err != nil {
		return nil, err
	}
	return &deleteCommitFaultTx{Tx: transaction, faults: connection.faults, mode: mode}, nil
}

func (connection *deleteCommitFaultConn) ExecContext(ctx context.Context, query string, arguments []driver.NamedValue) (driver.Result, error) {
	executor, ok := connection.Conn.(driver.ExecerContext)
	if !ok {
		return nil, driver.ErrSkip
	}
	return executor.ExecContext(ctx, query, arguments)
}

func (connection *deleteCommitFaultConn) QueryContext(ctx context.Context, query string, arguments []driver.NamedValue) (driver.Rows, error) {
	queryer, ok := connection.Conn.(driver.QueryerContext)
	if !ok {
		return nil, driver.ErrSkip
	}
	return queryer.QueryContext(ctx, query, arguments)
}

type deleteCommitFaultTx struct {
	driver.Tx
	faults *deleteCommitFaultController
	mode   deleteCommitFaultMode
}

func (transaction *deleteCommitFaultTx) Commit() error {
	switch transaction.mode {
	case deleteCommitRolledBackError:
		if err := transaction.Tx.Rollback(); err != nil {
			return err
		}
		return errors.New("injected delete rollback reported as commit error")
	case deleteCommitAppliedError, deleteCommitAppliedConfirmationUnavailable:
		if err := transaction.Tx.Commit(); err != nil {
			return err
		}
		if transaction.mode == deleteCommitAppliedConfirmationUnavailable {
			transaction.faults.mu.Lock()
			transaction.faults.confirmationUnavailable = true
			transaction.faults.mu.Unlock()
		}
		return errors.New("injected delete commit response loss")
	default:
		return transaction.Tx.Commit()
	}
}

func TestResourceAccessPaginationAndSessionOnlyListing(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	admin := bootstrapAdmin(t, environment)
	owner, ownerPassword := addUser(t, environment, "resource-owner", RoleUser)
	other, otherPassword := addUser(t, environment, "other-owner", RoleUser)
	adminSession := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	ownerSession := beginAndLogin(t, environment, owner.Username, ownerPassword, SourceWeb)
	otherSession := beginAndLogin(t, environment, other.Username, otherPassword, SourceWeb)

	oldest := insertStagedResource(t, environment, owner.ID, 1)
	otherResource := insertStagedResource(t, environment, other.ID, 2)
	newest := insertStagedResource(t, environment, owner.ID, 3)

	page, err := environment.manager.ListResources(context.Background(), ownerSession.Session.Actor, 0, 1)
	if err != nil {
		t.Fatalf("ListResources(owner first page) error = %v", err)
	}
	if len(page.Resources) != 1 || page.Resources[0].ID != newest.ID || !page.HasMore || page.NextBeforeID != newest.ID {
		t.Fatalf("owner first page = %+v", page)
	}
	page, err = environment.manager.ListResources(context.Background(), ownerSession.Session.Actor, page.NextBeforeID, 1)
	if err != nil {
		t.Fatalf("ListResources(owner second page) error = %v", err)
	}
	if len(page.Resources) != 1 || page.Resources[0].ID != oldest.ID || page.HasMore || page.NextBeforeID != 0 {
		t.Fatalf("owner second page = %+v", page)
	}

	adminPage, err := environment.manager.ListResources(context.Background(), adminSession.Session.Actor, 0, 10)
	if err != nil {
		t.Fatalf("ListResources(admin) error = %v", err)
	}
	if got := resourceIDs(adminPage.Resources); fmt.Sprint(got) != fmt.Sprint([]int64{newest.ID, otherResource.ID, oldest.ID}) {
		t.Fatalf("admin resource IDs = %v", got)
	}

	resource, err := environment.manager.GetResource(context.Background(), ownerSession.Session.Actor, oldest.ID)
	if err != nil {
		t.Fatalf("GetResource(owner) error = %v", err)
	}
	if resource != oldest {
		t.Fatalf("GetResource(owner) = %+v, want %+v", resource, oldest)
	}
	encoded, err := json.Marshal(resource)
	if err != nil {
		t.Fatal(err)
	}
	for _, descriptor := range []string{resource.StorageKey, resource.ArtifactID, resource.ArtifactIdentity} {
		if bytes.Contains(encoded, []byte(descriptor)) {
			t.Fatalf("serialized resource exposes blob descriptor: %s", encoded)
		}
	}
	if _, err := environment.manager.GetResource(context.Background(), otherSession.Session.Actor, oldest.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetResource(non-owner) error = %v, want ErrNotFound", err)
	}
	if err := environment.manager.DeleteResource(context.Background(), otherSession.Session.Actor, oldest.ID, requestAudit(SourceWeb)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("DeleteResource(non-owner) error = %v, want ErrNotFound", err)
	}
	if resource, err := environment.manager.GetResource(context.Background(), adminSession.Session.Actor, otherResource.ID); err != nil || resource.ID != otherResource.ID {
		t.Fatalf("GetResource(admin) = %+v, %v", resource, err)
	}

	token := createToken(t, environment, ownerSession.Session.Actor, "resource-list", []Scope{ScopeUpload}, nil)
	tokenActor := authenticateToken(t, environment, token.Token, ScopeUpload).Actor
	if _, err := environment.manager.ListResources(context.Background(), tokenActor, 0, 10); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("ListResources(API token) error = %v, want ErrPermissionDenied", err)
	}
}

func TestSharePaginationAndCreationCaps(t *testing.T) {
	t.Run("cursor pagination", func(t *testing.T) {
		environment := newTestEnvironment(t, 4)
		owner := bootstrapAdmin(t, environment)
		session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
		resource := insertStagedResource(t, environment, owner.ID, 4)
		created := make([]ShareCredentials, 3)
		for index := range created {
			credentials, err := environment.manager.CreateShare(context.Background(), session.Session.Actor, resource.ID, nil, requestAudit(SourceWeb))
			if err != nil {
				t.Fatalf("CreateShare(%d) error = %v", index, err)
			}
			created[index] = credentials
		}

		first, err := environment.manager.ListShares(context.Background(), session.Session.Actor, resource.ID, 0, 2)
		if err != nil {
			t.Fatalf("ListShares(first) error = %v", err)
		}
		if got := shareIDs(first.Shares); fmt.Sprint(got) != fmt.Sprint([]int64{created[2].Metadata.ID, created[1].Metadata.ID}) || !first.HasMore || first.NextBeforeID != created[1].Metadata.ID {
			t.Fatalf("first Share page = %+v", first)
		}
		second, err := environment.manager.ListShares(context.Background(), session.Session.Actor, resource.ID, first.NextBeforeID, 2)
		if err != nil {
			t.Fatalf("ListShares(second) error = %v", err)
		}
		if got := shareIDs(second.Shares); fmt.Sprint(got) != fmt.Sprint([]int64{created[0].Metadata.ID}) || second.HasMore || second.NextBeforeID != 0 {
			t.Fatalf("second Share page = %+v", second)
		}
		for _, page := range []struct {
			before int64
			limit  int
		}{{before: -1, limit: 20}, {limit: 0}, {limit: maxResourcePageSize + 1}} {
			if _, err := environment.manager.ListShares(context.Background(), session.Session.Actor, resource.ID, page.before, page.limit); !errors.Is(err, ErrInvalidInput) {
				t.Errorf("ListShares(before=%d, limit=%d) error = %v, want ErrInvalidInput", page.before, page.limit, err)
			}
		}
	})

	t.Run("current cap is atomic", func(t *testing.T) {
		environment := newTestEnvironment(t, 4)
		owner := bootstrapAdmin(t, environment)
		session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
		resource := insertStagedResource(t, environment, owner.ID, 5)
		insertShareCapacityRows(t, environment, resource.ID, owner.ID, maxCurrentResourceShares-1, nil)

		start := make(chan struct{})
		errorsByCall := make(chan error, 2)
		var wait sync.WaitGroup
		for index := 0; index < 2; index++ {
			wait.Add(1)
			go func() {
				defer wait.Done()
				<-start
				_, err := environment.manager.CreateShare(context.Background(), session.Session.Actor, resource.ID, nil, requestAudit(SourceWeb))
				errorsByCall <- err
			}()
		}
		close(start)
		wait.Wait()
		close(errorsByCall)
		successes, capacityErrors := 0, 0
		for err := range errorsByCall {
			switch {
			case err == nil:
				successes++
			case errors.Is(err, ErrShareCapacity):
				capacityErrors++
			default:
				t.Fatalf("concurrent CreateShare() error = %v", err)
			}
		}
		var total, current int64
		if err := environment.db.QueryRow(`SELECT COUNT(*), SUM(CASE WHEN revoked_at IS NULL AND (expires_at IS NULL OR expires_at > ?) THEN 1 ELSE 0 END) FROM m2_resource_shares WHERE resource_id = ?`, environment.clock.Now().UnixMicro(), resource.ID).Scan(&total, &current); err != nil {
			t.Fatal(err)
		}
		if successes != 1 || capacityErrors != 1 || total != maxCurrentResourceShares || current != maxCurrentResourceShares {
			t.Fatalf("atomic cap results successes=%d capacity=%d total=%d current=%d", successes, capacityErrors, total, current)
		}
	})

	t.Run("expired rows do not consume current cap", func(t *testing.T) {
		environment := newTestEnvironment(t, 3)
		owner := bootstrapAdmin(t, environment)
		session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
		resource := insertStagedResource(t, environment, owner.ID, 6)
		expired := environment.clock.Now().Add(-time.Microsecond)
		insertShareCapacityRows(t, environment, resource.ID, owner.ID, maxCurrentResourceShares, &expired)
		if _, err := environment.manager.CreateShare(context.Background(), session.Session.Actor, resource.ID, nil, requestAudit(SourceWeb)); err != nil {
			t.Fatalf("CreateShare() with expired history error = %v", err)
		}
	})

	t.Run("historical cap", func(t *testing.T) {
		environment := newTestEnvironment(t, 3)
		owner := bootstrapAdmin(t, environment)
		session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
		resource := insertStagedResource(t, environment, owner.ID, 7)
		expired := environment.clock.Now().Add(-time.Microsecond)
		insertShareCapacityRows(t, environment, resource.ID, owner.ID, maxHistoricalResourceShares, &expired)
		if _, err := environment.manager.CreateShare(context.Background(), session.Session.Actor, resource.ID, nil, requestAudit(SourceWeb)); !errors.Is(err, ErrShareCapacity) {
			t.Fatalf("CreateShare() at historical cap error = %v, want ErrShareCapacity", err)
		}
	})
}

func TestDeleteResourceAuditFailureRollsBackResourceAndShares(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	resource := insertStagedResource(t, environment, owner.ID, 20)
	credentials, err := environment.manager.CreateShare(context.Background(), session.Session.Actor, resource.ID, nil, requestAudit(SourceWeb))
	if err != nil {
		t.Fatalf("CreateShare() error = %v", err)
	}
	if _, err := environment.db.Exec(`CREATE TRIGGER fail_resource_delete_audit BEFORE INSERT ON m1_audit_events WHEN NEW.action = 'resource.delete' BEGIN SELECT RAISE(ABORT, 'injected audit failure'); END`); err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); !errors.Is(err, ErrAudit) {
		t.Fatalf("DeleteResource() error = %v, want ErrAudit", err)
	}
	var status string
	var revoked sql.NullInt64
	if err := environment.db.QueryRow(`SELECT status FROM m2_resources WHERE id = ?`, resource.ID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT revoked_at FROM m2_resource_shares WHERE id = ?`, credentials.Metadata.ID).Scan(&revoked); err != nil {
		t.Fatal(err)
	}
	if status != ResourceStatusActive || revoked.Valid {
		t.Fatalf("failed audited delete persisted resource/share state = %q/%v", status, revoked)
	}
}

func TestDeleteResourceRejectsClockRollback(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	environment.clock.Set(environment.clock.Now().Add(time.Minute))
	resource := insertStagedResource(t, environment, owner.ID, 21)
	auditsBefore := auditEventCount(t, environment.db)

	environment.clock.Set(resource.CreatedAt.Add(-time.Microsecond))
	if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("DeleteResource(clock rollback) error = %v, want ErrAuditIntegrity", err)
	}

	var status string
	var deletedAt sql.NullInt64
	if err := environment.db.QueryRow(`SELECT status, deleted_at FROM m2_resources WHERE id = ?`, resource.ID).Scan(&status, &deletedAt); err != nil {
		t.Fatal(err)
	}
	if status != ResourceStatusActive || deletedAt.Valid {
		t.Fatalf("rejected delete persisted resource state = %q/%v", status, deletedAt)
	}
	if auditsAfter := auditEventCount(t, environment.db); auditsAfter != auditsBefore {
		t.Fatalf("rejected delete appended %d audit events", auditsAfter-auditsBefore)
	}
}

func TestAdministratorDeleteResourceHasAuditedAuthority(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	admin := bootstrapAdmin(t, environment)
	owner, ownerPassword := addUser(t, environment, "admin-delete-owner", RoleUser)
	replacement, replacementPassword := addUser(t, environment, "admin-delete-replacement", RoleAdmin)
	adminSession := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	ownerSession := beginAndLogin(t, environment, owner.Username, ownerPassword, SourceWeb)
	service := newIntakeService(t, environment)
	resource := uploadAuditedResource(t, environment, service, ownerSession.Session.Actor, "admin-delete.bin")

	if err := environment.manager.DeleteResource(context.Background(), adminSession.Session.Actor, resource.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatalf("DeleteResource(admin) error = %v", err)
	}
	var actorID int64
	if err := environment.db.QueryRow(`SELECT actor_user_id FROM m1_audit_events WHERE target_type = 'resource' AND target_id = ? AND action = 'resource.delete'`, strconv.FormatInt(resource.ID, 10)).Scan(&actorID); err != nil {
		t.Fatal(err)
	}
	if actorID != admin.ID || actorID == owner.ID {
		t.Fatalf("resource.delete actor = %d, want administrator %d", actorID, admin.ID)
	}
	replacementSession := beginAndLogin(t, environment, replacement.Username, replacementPassword, SourceWeb)
	if _, err := environment.manager.SetUserRole(context.Background(), replacementSession.Session.Actor, SetUserRoleRequest{UserID: admin.ID, Role: RoleUser, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatalf("SetUserRole(delete actor after event) error = %v", err)
	}
	if err := environment.manager.VerifyCommittedResourceProjection(context.Background()); err != nil {
		t.Fatalf("VerifyCommittedResourceProjection(historical admin delete) error = %v", err)
	}
}

func TestDeleteResourcePostMutationVerificationRollsBack(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	resource := insertStagedResource(t, environment, owner.ID, 22)
	auditsBefore := auditEventCount(t, environment.db)
	if _, err := environment.db.Exec(`CREATE TRIGGER corrupt_deleted_resource_projection AFTER INSERT ON m1_audit_events WHEN NEW.action = 'resource.delete' BEGIN UPDATE m2_resources SET updated_at = updated_at + 1 WHERE id = CAST(NEW.target_id AS INTEGER); END`); err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("DeleteResource(post-mutation mismatch) error = %v, want ErrAuditIntegrity", err)
	}
	var status string
	var deletedAt sql.NullInt64
	var updatedAt int64
	if err := environment.db.QueryRow(`SELECT status, deleted_at, updated_at FROM m2_resources WHERE id = ?`, resource.ID).Scan(&status, &deletedAt, &updatedAt); err != nil {
		t.Fatal(err)
	}
	if status != ResourceStatusActive || deletedAt.Valid || updatedAt != resource.UpdatedAt.UnixMicro() || auditEventCount(t, environment.db) != auditsBefore {
		t.Fatalf("post-verification rollback state status=%q deleted=%v updated=%d audit delta=%d", status, deletedAt, updatedAt, auditEventCount(t, environment.db)-auditsBefore)
	}
}

func TestDeleteResourceClassifiesCommitOutcomes(t *testing.T) {
	tests := []struct {
		name      string
		mode      deleteCommitFaultMode
		want      error
		committed bool
	}{
		{name: "committed response lost", mode: deleteCommitAppliedError, committed: true},
		{name: "rolled back commit error", mode: deleteCommitRolledBackError, want: ErrInternal},
		{name: "confirmation unavailable", mode: deleteCommitAppliedConfirmationUnavailable, want: ErrDeleteResourceUnknown, committed: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			environment := newTestEnvironmentAtVersion(t, 6, 8)
			owner := bootstrapAdmin(t, environment)
			session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
			service := newIntakeService(t, environment)
			resource := uploadAuditedResource(t, environment, service, session.Session.Actor, "commit-outcome.bin")
			share, err := environment.manager.CreateShare(context.Background(), session.Session.Actor, resource.ID, nil, requestAudit(SourceWeb))
			if err != nil {
				t.Fatal(err)
			}

			faultDB, err := sql.Open(deleteCommitFaultDriverName, environment.dsn)
			if err != nil {
				t.Fatal(err)
			}
			faultDB.SetMaxOpenConns(4)
			t.Cleanup(func() { _ = faultDB.Close() })
			faultManager, err := New(Options{
				DB: faultDB, Dialect: migrate.SQLite, Clock: environment.clock.Now, Random: rand.Reader,
				PasswordHasher: environment.manager.password, Keys: environment.keys, ShareHMACKey: environment.shareKey,
			})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = faultManager.Close() })
			principal, err := faultManager.AuthenticateSession(context.Background(), session.Cookie.Value, requestAudit(SourceWeb))
			if err != nil {
				t.Fatal(err)
			}

			deleteCommitFaults.arm(test.mode)
			err = faultManager.DeleteResource(context.Background(), principal.Actor, resource.ID, requestAudit(SourceWeb))
			if !errors.Is(err, test.want) || test.want == nil && err != nil {
				t.Fatalf("DeleteResource() error = %v, want %v", err, test.want)
			}
			if test.want != ErrDeleteResourceUnknown && errors.Is(err, ErrDeleteResourceUnknown) {
				t.Fatalf("DeleteResource() error = %v, unexpectedly unknown", err)
			}

			var status, contentState string
			var deletedAt, recycledAt, revokedAt sql.NullInt64
			if err := environment.db.QueryRow(`SELECT status, deleted_at FROM m2_resources WHERE id = ?`, resource.ID).Scan(&status, &deletedAt); err != nil {
				t.Fatal(err)
			}
			if err := environment.db.QueryRow(`SELECT state, recycled_at FROM m4_resources WHERE id = ?`, resource.ID).Scan(&contentState, &recycledAt); err != nil {
				t.Fatal(err)
			}
			if err := environment.db.QueryRow(`SELECT revoked_at FROM m2_resource_shares WHERE id = ?`, share.Metadata.ID).Scan(&revokedAt); err != nil {
				t.Fatal(err)
			}
			var deleteAudits, revokeAudits int64
			if err := environment.db.QueryRow(`SELECT
				(SELECT COUNT(*) FROM m1_audit_events WHERE target_type = 'resource' AND target_id = ? AND action = 'resource.delete'),
				(SELECT COUNT(*) FROM m1_audit_events WHERE target_type = 'share' AND target_id = ? AND action = 'share.revoke')`,
				strconv.FormatInt(resource.ID, 10), strconv.FormatInt(share.Metadata.ID, 10)).Scan(&deleteAudits, &revokeAudits); err != nil {
				t.Fatal(err)
			}
			if test.committed {
				if status != ResourceStatusDeleted || !deletedAt.Valid || contentState != "recycled" || !recycledAt.Valid || recycledAt.Int64 != deletedAt.Int64 ||
					!revokedAt.Valid || revokedAt.Int64 != deletedAt.Int64 || deleteAudits != 1 || revokeAudits != 1 {
					t.Fatalf("committed delete state m2=%q/%v m4=%q/%v share=%v audits=%d/%d", status, deletedAt, contentState, recycledAt, revokedAt, deleteAudits, revokeAudits)
				}
			} else if status != ResourceStatusActive || deletedAt.Valid || contentState != "active" || recycledAt.Valid || revokedAt.Valid || deleteAudits != 0 || revokeAudits != 0 {
				t.Fatalf("rolled-back delete state m2=%q/%v m4=%q/%v share=%v audits=%d/%d", status, deletedAt, contentState, recycledAt, revokedAt, deleteAudits, revokeAudits)
			}
			if !test.committed {
				tx, err := faultDB.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
				if err != nil {
					t.Fatal(err)
				}
				defer rollback(tx)
				before, err := faultManager.readResourceProjectionTx(context.Background(), tx, resource.ID)
				if err != nil {
					t.Fatal(err)
				}
				shares, err := faultManager.readShareProjectionsTx(context.Background(), tx, resource.ID, false)
				if err != nil {
					t.Fatal(err)
				}
				var unrelatedEventID int64
				if err := tx.QueryRow(`SELECT event_id FROM m1_audit_events WHERE action = 'install.bootstrap'`).Scan(&unrelatedEventID); err != nil {
					t.Fatal(err)
				}
				if err := tx.Rollback(); err != nil {
					t.Fatal(err)
				}
				if outcome := faultManager.confirmDeleteResourceOutcome(context.Background(), before, before, shares, validatedActor{}, requestAudit(SourceWeb), true, false, unrelatedEventID); outcome != deleteResourceUnknown {
					t.Fatalf("confirmation with unrelated audit event = %v, want unknown", outcome)
				}
			}
			if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
				t.Fatalf("VerifyAuditChain() error = %v", err)
			}
			if err := environment.manager.VerifyCommittedResourceProjection(context.Background()); err != nil {
				t.Fatalf("VerifyCommittedResourceProjection() error = %v", err)
			}
		})
	}
}

func TestResourceAuthorityTransitionInspectMismatchAndApply(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	service := newIntakeService(t, environment)
	resource := uploadAuditedResource(t, environment, service, session.Session.Actor, "transition.bin")

	active, err := environment.manager.CreateShare(context.Background(), session.Session.Actor, resource.ID, ptrTime(environment.clock.Now().Add(4*time.Hour)), requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	revoked, err := environment.manager.CreateShare(context.Background(), session.Session.Actor, resource.ID, nil, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.RevokeShare(context.Background(), session.Session.Actor, revoked.Metadata.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatal(err)
	}
	var originalRevokedAt int64
	if err := environment.db.QueryRow(`SELECT revoked_at FROM m2_resource_shares WHERE id = ?`, revoked.Metadata.ID).Scan(&originalRevokedAt); err != nil {
		t.Fatal(err)
	}
	expired, err := environment.manager.CreateShare(context.Background(), session.Session.Actor, resource.ID, ptrTime(environment.clock.Now().Add(time.Hour)), requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	environment.clock.Set(environment.clock.Now().Add(2 * time.Hour))
	appendResourceArtifactSeal(t, environment, resource)
	downgradeResourceAuthorityFixtureToV4(t, environment)

	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	defer maintenance.Close()
	inspect, err := maintenance.ResourceAuthorityTransitionOperation("")
	if err != nil {
		t.Fatal(err)
	}
	auditsBefore := auditEventCount(t, environment.db)
	digest, err := migrate.InspectResourceAuthorityTransition(context.Background(), environment.db, migrate.SQLite, inspect)
	if err != nil {
		t.Fatalf("InspectResourceAuthorityTransition() error = %v", err)
	}
	second, err := migrate.InspectResourceAuthorityTransition(context.Background(), environment.db, migrate.SQLite, inspect)
	if err != nil || second != digest || !validResourceAuthorityDigest(digest) {
		t.Fatalf("second inspection = %q, %v; want deterministic %q", second, err, digest)
	}
	assertV4TransitionUnchanged(t, environment, auditsBefore)

	mismatch, err := maintenance.ResourceAuthorityTransitionOperation(strings.Repeat("0", sha256.Size*2))
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate.ApplyResourceAuthorityTransition(context.Background(), environment.db, migrate.SQLite, mismatch); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("ApplyResourceAuthorityTransition(mismatch) error = %v, want ErrInvalidInput", err)
	}
	assertV4TransitionUnchanged(t, environment, auditsBefore)

	seal, err := maintenance.ResourceAuthorityTransitionOperation(digest)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate.ApplyResourceAuthorityTransition(context.Background(), environment.db, migrate.SQLite, seal); err != nil {
		t.Fatalf("ApplyResourceAuthorityTransition() error = %v", err)
	}
	if err := environment.manager.VerifyCommittedResourceProjection(context.Background()); err != nil {
		t.Fatalf("VerifyCommittedResourceProjection(transitioned) error = %v", err)
	}
	for name, credential := range map[string]ShareCredentials{"active": active, "revoked": revoked, "expired": expired} {
		if _, err := environment.manager.ResolveShare(context.Background(), credential.Token); !errors.Is(err, ErrNotFound) {
			t.Errorf("ResolveShare(%s legacy credential) error = %v, want ErrNotFound", name, err)
		}
	}
	if err := environment.manager.VerifyCommittedResourceProjection(context.Background()); err != nil {
		t.Fatalf("VerifyCommittedResourceProjection(after resolves) error = %v", err)
	}
	var activeRevoked, retainedRevoked, expiredRevoked sql.NullInt64
	if err := environment.db.QueryRow(`SELECT revoked_at FROM m2_resource_shares WHERE id = ?`, active.Metadata.ID).Scan(&activeRevoked); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT revoked_at FROM m2_resource_shares WHERE id = ?`, revoked.Metadata.ID).Scan(&retainedRevoked); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT revoked_at FROM m2_resource_shares WHERE id = ?`, expired.Metadata.ID).Scan(&expiredRevoked); err != nil {
		t.Fatal(err)
	}
	if !activeRevoked.Valid || !retainedRevoked.Valid || !expiredRevoked.Valid || retainedRevoked.Int64 != originalRevokedAt {
		t.Fatalf("transitioned Share revocations active=%v retained=%v expired=%v", activeRevoked, retainedRevoked, expiredRevoked)
	}
	if err := migrate.ApplyResourceAuthorityTransition(context.Background(), environment.db, migrate.SQLite, seal); !errors.Is(err, migrate.ErrResourceAuthorityTransitionComplete) {
		t.Fatalf("second ApplyResourceAuthorityTransition() error = %v, want complete", err)
	}
}

func TestResourceAuthorityTransitionAcceptsAuditedAdoption(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	service := newIntakeService(t, environment)
	resource := uploadAuditedResource(t, environment, service, session.Session.Actor, "adopted-transition.bin")
	rewriteResourceLifecycleTail(t, environment, resource, "resource.adopt")
	appendResourceArtifactSeal(t, environment, resource)
	downgradeResourceAuthorityFixtureToV4(t, environment)

	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	defer maintenance.Close()
	inspect, _ := maintenance.ResourceAuthorityTransitionOperation("")
	digest, err := migrate.InspectResourceAuthorityTransition(context.Background(), environment.db, migrate.SQLite, inspect)
	if err != nil {
		t.Fatalf("InspectResourceAuthorityTransition(adopt) error = %v", err)
	}
	seal, _ := maintenance.ResourceAuthorityTransitionOperation(digest)
	if err := migrate.ApplyResourceAuthorityTransition(context.Background(), environment.db, migrate.SQLite, seal); err != nil {
		t.Fatalf("ApplyResourceAuthorityTransition(adopt) error = %v", err)
	}
	if err := environment.manager.VerifyCommittedResourceProjection(context.Background()); err != nil {
		t.Fatalf("VerifyCommittedResourceProjection(adopt) error = %v", err)
	}
}

func TestResourceAuthorityTransitionRejectsArtifactBindingTamperWithoutMutation(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	resource := uploadAuditedResource(t, environment, newIntakeService(t, environment), session.Session.Actor, "artifact-tamper.bin")
	appendResourceArtifactSeal(t, environment, resource)
	downgradeResourceAuthorityFixtureToV4(t, environment)
	if _, err := environment.db.Exec(`UPDATE m1_upload_intakes SET artifact_identity = ? WHERE id = ?`, strings.Repeat("d", 48), resource.ID); err != nil {
		t.Fatal(err)
	}

	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	defer maintenance.Close()
	operation, err := maintenance.ResourceAuthorityTransitionOperation("")
	if err != nil {
		t.Fatal(err)
	}
	auditsBefore := auditEventCount(t, environment.db)
	if _, err := migrate.InspectResourceAuthorityTransition(context.Background(), environment.db, migrate.SQLite, operation); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("InspectResourceAuthorityTransition(artifact binding tamper) error = %v, want ErrAuditIntegrity", err)
	}
	assertV4TransitionUnchanged(t, environment, auditsBefore)
}

func appendResourceArtifactSeal(t *testing.T, environment testEnvironment, resource Resource) {
	t.Helper()
	tx, err := environment.db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer rollback(tx)
	record := intake.RestoreArtifactRecord{ResourceID: resource.ID, OwnerID: resource.OwnerID, StorageKey: resource.StorageKey, ArtifactID: resource.ArtifactID,
		PriorIdentity: resource.ArtifactIdentity, Size: resource.Size, SHA256: resource.SHA256}
	if err := environment.manager.appendAuditTx(context.Background(), tx, environment.clock.Now(), auditRecord{AuthMethod: AuthMethodSystem,
		Metadata: AuditMetadata{RequestID: "system-resource-sealer", Source: SourceSystem}, Event: auditEvent{
			TargetType: "resource", TargetID: strconv.FormatInt(resource.ID, 10), Action: "resource.seal", Result: "success", Reason: "resource_projection_authenticated",
			After: map[string]interface{}{"binding": hex.EncodeToString(environment.manager.resourceArtifactBinding(record))},
		}}); err != nil {
		t.Fatal(err)
	}
	if err := commit(tx); err != nil {
		t.Fatal(err)
	}
}

func TestShareLifecycleExpirationDeletionAndAuditRedaction(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	admin := bootstrapAdmin(t, environment)
	owner, ownerPassword := addUser(t, environment, "share-owner", RoleUser)
	other, otherPassword := addUser(t, environment, "share-other", RoleUser)
	adminSession := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	ownerSession := beginAndLogin(t, environment, owner.Username, ownerPassword, SourceWeb)
	otherSession := beginAndLogin(t, environment, other.Username, otherPassword, SourceWeb)
	resource := insertStagedResource(t, environment, owner.ID, 10)

	if _, err := environment.manager.CreateShare(context.Background(), otherSession.Session.Actor, resource.ID, nil, requestAudit(SourceWeb)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("CreateShare(non-owner) error = %v, want ErrNotFound", err)
	}
	expires := environment.clock.Now().Add(time.Hour)
	credentials, err := environment.manager.CreateShare(context.Background(), ownerSession.Session.Actor, resource.ID, &expires, requestAudit(SourceWeb))
	if err != nil {
		t.Fatalf("CreateShare(owner) error = %v", err)
	}
	if len(credentials.Token) != len(sharePrefix)+43 || !strings.HasPrefix(credentials.Token, sharePrefix) || credentials.Metadata.ResourceID != resource.ID || credentials.Metadata.ExpiresAt == nil || !credentials.Metadata.ExpiresAt.Equal(expires) {
		t.Fatalf("CreateShare() = %+v", credentials)
	}
	secret, err := parseShareToken(credentials.Token)
	if err != nil {
		t.Fatalf("parseShareToken(created token) error = %v", err)
	}
	var storedMAC []byte
	var keyID string
	if err := environment.db.QueryRow(`SELECT token_hmac, key_id FROM m2_resource_shares WHERE id = ?`, credentials.Metadata.ID).Scan(&storedMAC, &keyID); err != nil {
		t.Fatal(err)
	}
	if len(storedMAC) != 32 || keyID != shareHMACKeyID || !bytes.Equal(storedMAC, environment.manager.shareTokenHMAC(secret)) || bytes.Contains(storedMAC, []byte(credentials.Token)) {
		t.Fatalf("stored share credential = %x/%q", storedMAC, keyID)
	}

	page, err := environment.manager.ListShares(context.Background(), ownerSession.Session.Actor, resource.ID, 0, 20)
	if err != nil || len(page.Shares) != 1 || page.Shares[0].ID != credentials.Metadata.ID || page.Shares[0].RevokedAt != nil {
		t.Fatalf("ListShares(owner) = %+v, %v", page, err)
	}
	if _, err := environment.manager.ListShares(context.Background(), otherSession.Session.Actor, resource.ID, 0, 20); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ListShares(non-owner) error = %v, want ErrNotFound", err)
	}
	if resolved, err := environment.manager.ResolveShare(context.Background(), credentials.Token); err != nil || resolved != resource {
		t.Fatalf("ResolveShare(valid) = %+v, %v", resolved, err)
	}
	environment.clock.Set(credentials.Metadata.CreatedAt.Add(-time.Microsecond))
	if _, err := environment.manager.ResolveShare(context.Background(), credentials.Token); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("ResolveShare(clock rollback) error = %v, want ErrAuditIntegrity", err)
	}
	environment.clock.Set(credentials.Metadata.CreatedAt)

	beforeGuesses := auditEventCount(t, environment.db)
	invalidTokens := []string{"", credentials.Token + "=", "GFS_v1_" + credentials.Token[len(sharePrefix):], credentials.Token[:len(credentials.Token)-1] + differentBase64URL(credentials.Token[len(credentials.Token)-1])}
	for _, token := range invalidTokens {
		if _, err := environment.manager.ResolveShare(context.Background(), token); !errors.Is(err, ErrNotFound) {
			t.Errorf("ResolveShare(%q) error = %v, want ErrNotFound", token, err)
		}
	}
	if afterGuesses := auditEventCount(t, environment.db); afterGuesses != beforeGuesses {
		t.Fatalf("invalid guesses appended %d audit events", afterGuesses-beforeGuesses)
	}

	environment.clock.Set(expires.Add(-time.Microsecond))
	if _, err := environment.manager.ResolveShare(context.Background(), credentials.Token); err != nil {
		t.Fatalf("ResolveShare(one microsecond before expiry) error = %v", err)
	}
	environment.clock.Set(expires)
	if _, err := environment.manager.ResolveShare(context.Background(), credentials.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ResolveShare(at exact expiry) error = %v, want ErrNotFound", err)
	}
	environment.clock.Set(expires.Add(time.Microsecond))
	if _, err := environment.manager.ResolveShare(context.Background(), credentials.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ResolveShare(after expiry) error = %v, want ErrNotFound", err)
	}
	environment.clock.Set(expires.Add(-time.Hour))
	if err := environment.manager.RevokeShare(context.Background(), otherSession.Session.Actor, credentials.Metadata.ID, requestAudit(SourceWeb)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("RevokeShare(non-owner) error = %v, want ErrNotFound", err)
	}
	if err := environment.manager.RevokeShare(context.Background(), adminSession.Session.Actor, credentials.Metadata.ID, requestAudit(SourceWeb)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("RevokeShare(expired) error = %v, want ErrNotFound", err)
	}
	if _, err := environment.manager.ResolveShare(context.Background(), credentials.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ResolveShare(expired after clock rollback) error = %v, want ErrNotFound", err)
	}

	revokeCredentials, err := environment.manager.CreateShare(context.Background(), ownerSession.Session.Actor, resource.ID, nil, requestAudit(SourceWeb))
	if err != nil {
		t.Fatalf("CreateShare(for revocation) error = %v", err)
	}
	if err := environment.manager.RevokeShare(context.Background(), adminSession.Session.Actor, revokeCredentials.Metadata.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatalf("RevokeShare(admin) error = %v", err)
	}
	if err := environment.manager.RevokeShare(context.Background(), adminSession.Session.Actor, revokeCredentials.Metadata.ID, requestAudit(SourceWeb)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("RevokeShare(already revoked) error = %v, want ErrNotFound", err)
	}
	if _, err := environment.manager.ResolveShare(context.Background(), revokeCredentials.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ResolveShare(revoked) error = %v, want ErrNotFound", err)
	}

	deleteCredentials, err := environment.manager.CreateShare(context.Background(), ownerSession.Session.Actor, resource.ID, nil, requestAudit(SourceWeb))
	if err != nil {
		t.Fatalf("CreateShare(no expiry) error = %v", err)
	}
	deleteAt := environment.clock.Now()
	if err := environment.manager.DeleteResource(context.Background(), ownerSession.Session.Actor, resource.ID, requestAudit(SourceWeb)); err != nil {
		t.Fatalf("DeleteResource(owner) error = %v", err)
	}
	var status string
	var deletedAt sql.NullInt64
	var outstanding int64
	if err := environment.db.QueryRow(`SELECT status, deleted_at FROM m2_resources WHERE id = ?`, resource.ID).Scan(&status, &deletedAt); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m2_resource_shares WHERE resource_id = ? AND revoked_at IS NULL`, resource.ID).Scan(&outstanding); err != nil {
		t.Fatal(err)
	}
	if status != ResourceStatusDeleted || !deletedAt.Valid || deletedAt.Int64 != deleteAt.UnixMicro() || outstanding != 0 {
		t.Fatalf("deleted state = %q/%v, outstanding shares = %d", status, deletedAt, outstanding)
	}
	if _, err := environment.manager.GetResource(context.Background(), ownerSession.Session.Actor, resource.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetResource(deleted) error = %v, want ErrNotFound", err)
	}
	if _, err := environment.manager.ResolveShare(context.Background(), deleteCredentials.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ResolveShare(resource deleted) error = %v, want ErrNotFound", err)
	}
	if _, err := environment.manager.ListShares(context.Background(), ownerSession.Session.Actor, resource.ID, 0, 20); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ListShares(resource deleted) error = %v, want ErrNotFound", err)
	}

	assertResourceAuditRedaction(t, environment, resource, storedMAC, credentials.Token, revokeCredentials.Token, deleteCredentials.Token)
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain() error = %v", err)
	}
	if err := environment.manager.VerifyCommittedResourceProjection(context.Background()); err != nil {
		t.Fatalf("VerifyCommittedResourceProjection(deleted) error = %v", err)
	}
	if err := environment.manager.ReconcileResources(context.Background()); err != nil {
		t.Fatalf("ReconcileResources(deleted) error = %v", err)
	}
}

func TestShareHMACKeyValidationCloningAndResourceCreateSchema(t *testing.T) {
	environment := newTestEnvironment(t, 2)
	original := append([]byte(nil), environment.shareKey...)
	environment.shareKey[0] ^= 0xff
	if !bytes.Equal(environment.manager.shareHMACKey, original) {
		t.Fatal("Manager did not clone ShareHMACKey")
	}

	if err := validateShareHMACKey(nil, environment.keys); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("nil share key error = %v", err)
	}
	if err := validateShareHMACKey(make([]byte, 32), environment.keys); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("zero share key error = %v", err)
	}
	for name, key := range map[string]HMACKey{
		"sessions": environment.keys.Sessions,
		"tokens":   environment.keys.Tokens,
		"audit":    environment.keys.Audit,
		"csrf":     environment.keys.CSRF,
	} {
		t.Run(name, func(t *testing.T) {
			if err := validateShareHMACKey(key.Material, environment.keys); !errors.Is(err, ErrInvalidKey) {
				t.Fatalf("duplicate share key error = %v", err)
			}
		})
	}

	ownerID := int64(7)
	record := auditRecord{ActorUserID: &ownerID, AuthMethod: AuthMethodAPIToken, Metadata: requestAudit(SourceAPI), Event: auditEvent{
		TargetType: "resource", TargetID: "11", Action: "resource.create", Result: "success", Reason: "resource_created",
		After: map[string]interface{}{"binding": strings.Repeat("b", 64), "owner_id": ownerID, "size": int64(123), "sha256": strings.Repeat("a", 64)},
	}}
	if _, _, _, _, err := canonicalAuditEvent(1, time.Unix(1, 0), record); err != nil {
		t.Fatalf("canonicalAuditEvent(resource.create) error = %v", err)
	}
	record.Event.After["storage_key"] = strings.Repeat("b", 64)
	if _, _, _, _, err := canonicalAuditEvent(1, time.Unix(1, 0), record); !errors.Is(err, ErrInvalidAuditEvent) {
		t.Fatalf("resource.create with storage descriptor error = %v", err)
	}
}

func TestShareProjectionTamperingFailsClosed(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*testing.T, testEnvironment, Share, Resource, User)
	}{
		{name: "share ID", mutate: func(t *testing.T, environment testEnvironment, share Share, _ Resource, _ User) {
			_, err := environment.db.Exec(`UPDATE m2_resource_shares SET id = ? WHERE id = ?`, share.ID+100, share.ID)
			mustExec(t, err)
		}},
		{name: "resource ID", mutate: func(t *testing.T, environment testEnvironment, share Share, other Resource, _ User) {
			_, err := environment.db.Exec(`UPDATE m2_resource_shares SET resource_id = ? WHERE id = ?`, other.ID, share.ID)
			mustExec(t, err)
		}},
		{name: "creator", mutate: func(t *testing.T, environment testEnvironment, share Share, _ Resource, other User) {
			_, err := environment.db.Exec(`UPDATE m2_resource_shares SET creator_user_id = ? WHERE id = ?`, other.ID, share.ID)
			mustExec(t, err)
		}},
		{name: "token HMAC", mutate: func(t *testing.T, environment testEnvironment, share Share, _ Resource, _ User) {
			_, err := environment.db.Exec(`UPDATE m2_resource_shares SET token_hmac = ? WHERE id = ?`, bytes.Repeat([]byte{0xa4}, 32), share.ID)
			mustExec(t, err)
		}},
		{name: "key ID", mutate: func(t *testing.T, environment testEnvironment, share Share, _ Resource, _ User) {
			_, err := environment.db.Exec(`UPDATE m2_resource_shares SET key_id = 'share-hmac-v2' WHERE id = ?`, share.ID)
			mustExec(t, err)
		}},
		{name: "expiry", mutate: func(t *testing.T, environment testEnvironment, share Share, _ Resource, _ User) {
			_, err := environment.db.Exec(`UPDATE m2_resource_shares SET expires_at = NULL WHERE id = ?`, share.ID)
			mustExec(t, err)
		}},
		{name: "revocation", mutate: func(t *testing.T, environment testEnvironment, share Share, _ Resource, _ User) {
			revokedAt := environment.clock.Now().Add(time.Minute).UnixMicro()
			_, err := environment.db.Exec(`UPDATE m2_resource_shares SET revoked_at = ?, updated_at = ? WHERE id = ?`, revokedAt, revokedAt, share.ID)
			mustExec(t, err)
		}},
		{name: "created time", mutate: func(t *testing.T, environment testEnvironment, share Share, _ Resource, _ User) {
			createdAt := share.CreatedAt.Add(-time.Microsecond).UnixMicro()
			_, err := environment.db.Exec(`UPDATE m2_resource_shares SET created_at = ?, updated_at = ? WHERE id = ?`, createdAt, createdAt, share.ID)
			mustExec(t, err)
		}},
		{name: "updated time", mutate: func(t *testing.T, environment testEnvironment, share Share, _ Resource, _ User) {
			_, err := environment.db.Exec(`UPDATE m2_resource_shares SET updated_at = updated_at + 1 WHERE id = ?`, share.ID)
			mustExec(t, err)
		}},
		{name: "unrevoke", mutate: func(t *testing.T, environment testEnvironment, share Share, _ Resource, _ User) {
			_, err := environment.db.Exec(`UPDATE m2_resource_shares SET revoked_at = NULL, updated_at = created_at WHERE id = ?`, share.ID)
			mustExec(t, err)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			environment := newTestEnvironment(t, 4)
			owner := bootstrapAdmin(t, environment)
			session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
			otherUser, _ := addUser(t, environment, "share-projection-other", RoleUser)
			service := newIntakeService(t, environment)
			resource := uploadAuditedResource(t, environment, service, session.Session.Actor, "share-projection.bin")
			otherResource := uploadAuditedResource(t, environment, service, session.Session.Actor, "share-projection-other.bin")
			expiresAt := environment.clock.Now().Add(time.Hour)
			credentials, err := environment.manager.CreateShare(context.Background(), session.Session.Actor, resource.ID, &expiresAt, requestAudit(SourceWeb))
			if err != nil {
				t.Fatal(err)
			}
			if test.name == "unrevoke" {
				if err := environment.manager.RevokeShare(context.Background(), session.Session.Actor, credentials.Metadata.ID, requestAudit(SourceWeb)); err != nil {
					t.Fatal(err)
				}
			}
			test.mutate(t, environment, credentials.Metadata, otherResource, otherUser)

			if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
				t.Fatalf("audit chain changed with SQL projection tamper: %v", err)
			}
			if _, err := environment.manager.ResolveShare(context.Background(), credentials.Token); err == nil {
				t.Fatal("tampered Share remained anonymously resolvable")
			}
			if err := environment.manager.ReconcileResources(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("ReconcileResources() error = %v, want ErrAuditIntegrity", err)
			}
			if err := environment.manager.VerifyCommittedResourceProjection(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("VerifyCommittedResourceProjection() error = %v, want ErrAuditIntegrity", err)
			}
			maintenance, err := NewMaintenance(maintenanceOptions(environment))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
				t.Fatal(err)
			}
			if err := maintenance.BeginRestore(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("BeginRestore() error = %v, want ErrAuditIntegrity", err)
			}
			if _, err := maintenance.RestoreStore(); !errors.Is(err, ErrAuditIntegrity) {
				t.Fatalf("RestoreStore() error = %v, want ErrAuditIntegrity", err)
			}
		})
	}
}

func TestReconcileResourcesDisablesAndSealsLegacyShares(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	service := newIntakeService(t, environment)
	resource := uploadAuditedResource(t, environment, service, session.Session.Actor, "legacy-share.bin")
	expiresAt := environment.clock.Now().Add(time.Hour)
	credentials, err := environment.manager.CreateShare(context.Background(), session.Session.Actor, resource.ID, &expiresAt, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	rewriteShareCreateAsLegacyTail(t, environment, credentials.Metadata.ID, resource.ID, session.Session.UserID, expiresAt)
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatalf("VerifyAuditChain(legacy share) error = %v", err)
	}

	before := auditEventCount(t, environment.db)
	if err := environment.manager.ReconcileResources(context.Background()); err != nil {
		t.Fatalf("ReconcileResources(legacy share) error = %v", err)
	}
	var revoked sql.NullInt64
	if err := environment.db.QueryRow(`SELECT revoked_at FROM m2_resource_shares WHERE id = ?`, credentials.Metadata.ID).Scan(&revoked); err != nil {
		t.Fatal(err)
	}
	if !revoked.Valid {
		t.Fatal("legacy Share was not conservatively revoked")
	}
	if _, err := environment.manager.ResolveShare(context.Background(), credentials.Token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ResolveShare(legacy disabled) error = %v, want ErrNotFound", err)
	}
	if err := environment.manager.VerifyCommittedResourceProjection(context.Background()); err != nil {
		t.Fatalf("VerifyCommittedResourceProjection() error = %v", err)
	}
	if err := environment.manager.ReconcileResources(context.Background()); err != nil {
		t.Fatalf("second ReconcileResources() error = %v", err)
	}
	var disableEvents int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE target_type = 'share' AND target_id = ? AND action = 'share.legacy_disable'`, strconv.FormatInt(credentials.Metadata.ID, 10)).Scan(&disableEvents); err != nil {
		t.Fatal(err)
	}
	if disableEvents != 1 || auditEventCount(t, environment.db) != before+1 {
		t.Fatalf("legacy disable events/count = %d/%d", disableEvents, auditEventCount(t, environment.db))
	}
}

func TestReconcileResourcesRejectsUnauthenticatedLegacyMetadata(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	resource := insertLegacyStagedIntake(t, environment, owner.ID, 30)
	appendLegacyCommitAudit(t, environment, session.Session.Actor, resource)

	before := auditEventCount(t, environment.db)
	if err := environment.manager.ReconcileResources(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("ReconcileResources() error = %v, want ErrAuditIntegrity", err)
	}
	assertResourceWasNotAdopted(t, environment.db, resource.ID)
	if auditEventCount(t, environment.db) != before {
		t.Fatalf("failed reconciliation appended audit events: before=%d after=%d", before, auditEventCount(t, environment.db))
	}
}

func TestResourceArtifactIDTamperingFailsClosed(t *testing.T) {
	environment := newTestEnvironment(t, 4)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	resource := insertStagedResource(t, environment, owner.ID, 42)
	mutated := strings.Repeat("f", 64)
	if mutated == resource.StorageKey || mutated == resource.ArtifactID {
		t.Fatal("test artifact mutation is not distinct")
	}
	if _, err := environment.db.Exec(`UPDATE m1_upload_intakes SET artifact_id = ? WHERE id = ?`, mutated, resource.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.manager.GetResource(context.Background(), session.Session.Actor, resource.ID); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("GetResource(tampered artifact ID) error = %v, want ErrAuditIntegrity", err)
	}
	if err := environment.manager.VerifyCommittedResourceProjection(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("VerifyCommittedResourceProjection(tampered artifact ID) error = %v, want ErrAuditIntegrity", err)
	}
}

func TestResourceProjectionFieldTamperingFailsClosed(t *testing.T) {
	tests := []struct {
		name      string
		deleted   bool
		needsUser bool
		mutate    func(*testing.T, testEnvironment, Resource, User)
	}{
		{name: "original filename", mutate: func(t *testing.T, environment testEnvironment, resource Resource, _ User) {
			_, err := environment.db.Exec(`UPDATE m1_upload_intakes SET original_filename = 'tampered.bin' WHERE id = ?`, resource.ID)
			mustExec(t, err)
		}},
		{name: "content type", mutate: func(t *testing.T, environment testEnvironment, resource Resource, _ User) {
			_, err := environment.db.Exec(`UPDATE m1_upload_intakes SET content_type = 'text/html' WHERE id = ?`, resource.ID)
			mustExec(t, err)
		}},
		{name: "owner", needsUser: true, mutate: func(t *testing.T, environment testEnvironment, resource Resource, other User) {
			_, err := environment.db.Exec(`UPDATE m1_upload_intakes SET user_id = ? WHERE id = ?`, other.ID, resource.ID)
			mustExec(t, err)
			_, err = environment.db.Exec(`UPDATE m2_resources SET owner_id = ? WHERE id = ?`, other.ID, resource.ID)
			mustExec(t, err)
		}},
		{name: "storage key", mutate: func(t *testing.T, environment testEnvironment, resource Resource, _ User) {
			_, err := environment.db.Exec(`UPDATE m1_upload_intakes SET storage_key = ? WHERE id = ?`, strings.Repeat("e", 64), resource.ID)
			mustExec(t, err)
		}},
		{name: "artifact ID", mutate: func(t *testing.T, environment testEnvironment, resource Resource, _ User) {
			_, err := environment.db.Exec(`UPDATE m1_upload_intakes SET artifact_id = ? WHERE id = ?`, strings.Repeat("d", 64), resource.ID)
			mustExec(t, err)
		}},
		{name: "artifact identity", mutate: func(t *testing.T, environment testEnvironment, resource Resource, _ User) {
			_, err := environment.db.Exec(`UPDATE m1_upload_intakes SET artifact_identity = ? WHERE id = ?`, strings.Repeat("c", 48), resource.ID)
			mustExec(t, err)
		}},
		{name: "artifact size", mutate: func(t *testing.T, environment testEnvironment, resource Resource, _ User) {
			_, err := environment.db.Exec(`UPDATE m1_upload_intakes SET expected_size = expected_size + 1, received_size = received_size + 1 WHERE id = ?`, resource.ID)
			mustExec(t, err)
		}},
		{name: "artifact SHA256", mutate: func(t *testing.T, environment testEnvironment, resource Resource, _ User) {
			_, err := environment.db.Exec(`UPDATE m1_upload_intakes SET content_sha256 = ? WHERE id = ?`, bytes.Repeat([]byte{0xab}, sha256.Size), resource.ID)
			mustExec(t, err)
		}},
		{name: "intake status", mutate: func(t *testing.T, environment testEnvironment, resource Resource, _ User) {
			_, err := environment.db.Exec(`UPDATE m1_upload_intakes SET status = 'reserved' WHERE id = ?`, resource.ID)
			mustExec(t, err)
		}},
		{name: "artifact expected", mutate: func(t *testing.T, environment testEnvironment, resource Resource, _ User) {
			_, err := environment.db.Exec(`UPDATE m1_upload_intakes SET artifact_expected = '0' WHERE id = ?`, resource.ID)
			mustExec(t, err)
		}},
		{name: "resource status", mutate: func(t *testing.T, environment testEnvironment, resource Resource, _ User) {
			deleted := resource.CreatedAt.Add(time.Microsecond).UnixMicro()
			_, err := environment.db.Exec(`UPDATE m2_resources SET status = 'deleted', deleted_at = ?, updated_at = ? WHERE id = ?`, deleted, deleted, resource.ID)
			mustExec(t, err)
		}},
		{name: "created time", mutate: func(t *testing.T, environment testEnvironment, resource Resource, _ User) {
			_, err := environment.db.Exec(`UPDATE m2_resources SET created_at = created_at - 1, updated_at = updated_at - 1 WHERE id = ?`, resource.ID)
			mustExec(t, err)
		}},
		{name: "updated time", mutate: func(t *testing.T, environment testEnvironment, resource Resource, _ User) {
			_, err := environment.db.Exec(`UPDATE m2_resources SET updated_at = updated_at + 1 WHERE id = ?`, resource.ID)
			mustExec(t, err)
		}},
		{name: "deleted time", deleted: true, mutate: func(t *testing.T, environment testEnvironment, resource Resource, _ User) {
			_, err := environment.db.Exec(`UPDATE m2_resources SET deleted_at = deleted_at + 1, updated_at = updated_at + 1 WHERE id = ?`, resource.ID)
			mustExec(t, err)
		}},
		{name: "binding version marker", mutate: func(t *testing.T, environment testEnvironment, resource Resource, _ User) {
			_, err := environment.db.Exec(`DELETE FROM m2_resource_projection_versions WHERE resource_id = ?`, resource.ID)
			mustExec(t, err)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			environment := newTestEnvironment(t, 4)
			owner := bootstrapAdmin(t, environment)
			session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
			service := newIntakeService(t, environment)
			resource := uploadAuditedResource(t, environment, service, session.Session.Actor, "projection.bin")
			share, err := environment.manager.CreateShare(context.Background(), session.Session.Actor, resource.ID, nil, requestAudit(SourceWeb))
			if err != nil {
				t.Fatal(err)
			}
			var other User
			if test.needsUser {
				other, _ = addUser(t, environment, "projection-other", RoleUser)
			}
			if test.deleted {
				environment.clock.Set(environment.clock.Now().Add(time.Minute))
				if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, resource.ID, requestAudit(SourceWeb)); err != nil {
					t.Fatal(err)
				}
			}
			test.mutate(t, environment, resource, other)

			if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
				t.Fatalf("audit chain changed with SQL projection tamper: %v", err)
			}
			if _, err := environment.manager.GetResource(context.Background(), session.Session.Actor, resource.ID); !errors.Is(err, ErrAuditIntegrity) {
				t.Errorf("GetResource() error = %v, want ErrAuditIntegrity", err)
			}
			if _, err := environment.manager.ListResources(context.Background(), session.Session.Actor, 0, 20); !errors.Is(err, ErrAuditIntegrity) {
				t.Errorf("ListResources() error = %v, want ErrAuditIntegrity", err)
			}
			if _, err := environment.manager.ResolveShare(context.Background(), share.Token); !errors.Is(err, ErrAuditIntegrity) {
				t.Errorf("ResolveShare() error = %v, want ErrAuditIntegrity", err)
			}
			if err := environment.manager.ReconcileResources(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
				t.Errorf("ReconcileResources() error = %v, want ErrAuditIntegrity", err)
			}
		})
	}
}

func TestReconcileResourcesFailsClosedAndRollsBack(t *testing.T) {
	t.Run("missing commit audit", func(t *testing.T) {
		environment := newTestEnvironment(t, 2)
		owner := bootstrapAdmin(t, environment)
		resource := insertLegacyStagedIntake(t, environment, owner.ID, 31)
		if err := environment.manager.ReconcileResources(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("ReconcileResources() error = %v, want ErrAuditIntegrity", err)
		}
		assertResourceWasNotAdopted(t, environment.db, resource.ID)
	})

	t.Run("resource and intake rows removed", func(t *testing.T) {
		environment := newTestEnvironment(t, 3)
		owner := bootstrapAdmin(t, environment)
		session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
		resource := insertStagedResource(t, environment, owner.ID, 35)
		if _, err := environment.db.Exec(`DELETE FROM m2_resources WHERE id = ?`, resource.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := environment.db.Exec(`DELETE FROM m1_upload_intakes WHERE id = ?`, resource.ID); err != nil {
			t.Fatal(err)
		}
		if err := environment.manager.VerifyCommittedResourceProjection(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("VerifyCommittedResourceProjection(removed projection) error = %v, want ErrAuditIntegrity", err)
		}
		if _, err := environment.manager.ListResources(context.Background(), session.Session.Actor, 0, 20); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("ListResources(removed projection) error = %v, want ErrAuditIntegrity", err)
		}
		if err := environment.manager.ReconcileResources(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("ReconcileResources(removed projection) error = %v, want ErrAuditIntegrity", err)
		}
	})

	t.Run("legacy metadata is not accepted even when commit audit exists", func(t *testing.T) {
		environment := newTestEnvironment(t, 2)
		owner := bootstrapAdmin(t, environment)
		session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
		resource := insertLegacyStagedIntake(t, environment, owner.ID, 32)
		appendLegacyCommitAudit(t, environment, session.Session.Actor, resource)
		if err := environment.manager.ReconcileResources(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("ReconcileResources() error = %v, want ErrAuditIntegrity", err)
		}
		assertResourceWasNotAdopted(t, environment.db, resource.ID)
	})

	t.Run("deleted resource row cannot be revived by adoption", func(t *testing.T) {
		environment := newTestEnvironment(t, 4)
		owner := bootstrapAdmin(t, environment)
		session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
		bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
		if err != nil {
			t.Fatal(err)
		}
		service := newIntakeService(t, environment)
		payload := []byte("deleted resource must stay deleted")
		size := int64(len(payload))
		result, err := service.Upload(context.Background(), intake.Request{Principal: bound, OriginalFilename: "deleted.bin", DeclaredMIME: "application/octet-stream", ExpectedSize: &size, Payload: bytes.NewReader(payload)})
		if err != nil {
			t.Fatal(err)
		}
		if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, result.ResourceID, requestAudit(SourceWeb)); err != nil {
			t.Fatal(err)
		}
		if _, err := environment.db.Exec(`DELETE FROM m2_resources WHERE id = ?`, result.ResourceID); err != nil {
			t.Fatal(err)
		}
		if err := environment.manager.ReconcileResources(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
			t.Fatalf("ReconcileResources(deleted row removed) error = %v, want ErrAuditIntegrity", err)
		}
		assertResourceWasNotAdopted(t, environment.db, result.ResourceID)
	})
}

func TestBeginRestoreRollsBackLegacyReconciliationWhenMarkerFails(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	resource := insertLegacyStagedIntake(t, environment, owner.ID, 33)
	appendLegacyCommitAudit(t, environment, session.Session.Actor, resource)

	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.BeginRestore(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("BeginRestore() error = %v, want ErrAuditIntegrity", err)
	}
	assertResourceWasNotAdopted(t, environment.db, resource.ID)
	var restoreBegins int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'operator.restore_begin'`).Scan(&restoreBegins); err != nil {
		t.Fatal(err)
	}
	if restoreBegins != 0 {
		t.Fatalf("failed BeginRestore persisted %d restore markers", restoreBegins)
	}
	if err := maintenance.VerifyRestoreComplete(context.Background()); err != nil {
		t.Fatalf("VerifyRestoreComplete() after rollback error = %v", err)
	}
	if _, err := environment.manager.AuthenticateSession(context.Background(), session.Cookie.Value, requestAudit(SourceWeb)); err != nil {
		t.Fatalf("AuthenticateSession() after rollback error = %v", err)
	}
}

func TestBeginRestoreRejectsUnauthenticatedLegacyResource(t *testing.T) {
	environment := newTestEnvironment(t, 3)
	owner := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, owner.Username, testPassword, SourceWeb)
	resource := insertLegacyStagedIntake(t, environment, owner.ID, 34)
	appendLegacyCommitAudit(t, environment, session.Session.Actor, resource)

	maintenance, err := NewMaintenance(maintenanceOptions(environment))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := maintenance.VerifyAuditChain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := maintenance.BeginRestore(context.Background()); !errors.Is(err, ErrAuditIntegrity) {
		t.Fatalf("BeginRestore() error = %v, want ErrAuditIntegrity", err)
	}
	var resources, begins int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m2_resources WHERE id = ?`, resource.ID).Scan(&resources); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'operator.restore_begin'`).Scan(&begins); err != nil {
		t.Fatal(err)
	}
	if resources != 0 || begins != 0 {
		t.Fatalf("failed restore persisted resources=%d begin events=%d", resources, begins)
	}
}

func insertStagedResource(t *testing.T, environment testEnvironment, ownerID int64, seed byte) Resource {
	t.Helper()
	lookup := bytes.Repeat([]byte{seed + 0x10}, 16)
	storageKey := hex.EncodeToString(bytes.Repeat([]byte{seed + 0x20}, 32))
	artifactID := hex.EncodeToString(bytes.Repeat([]byte{seed + 0x40}, 32))
	identity := hex.EncodeToString(bytes.Repeat([]byte{seed + 0x60}, 24))
	checksum := bytes.Repeat([]byte{seed}, 32)
	size := int64(seed) + 100
	now := environment.clock.Now()
	result, err := environment.db.Exec(`INSERT INTO m1_upload_intakes (lookup_id, user_id, original_filename, storage_key, artifact_id, content_type, expected_size, received_size, content_sha256, status, expires_at, created_at, updated_at, artifact_expected, artifact_identity) VALUES (?, ?, ?, ?, ?, 'text/plain', ?, ?, ?, 'staged', NULL, ?, ?, 1, ?)`,
		lookup, ownerID, fmt.Sprintf("resource-%d.txt", seed), storageKey, artifactID, size, size, checksum, now.UnixMicro(), now.UnixMicro(), identity)
	if err != nil {
		t.Fatal(err)
	}
	id, err := result.LastInsertId()
	if err != nil || id <= 0 {
		t.Fatalf("intake LastInsertId() = %d, %v", id, err)
	}
	if _, err := environment.db.Exec(`INSERT INTO m2_resources (id, owner_id, status, deleted_at, created_at, updated_at) VALUES (?, ?, 'active', NULL, ?, ?)`, id, ownerID, now.UnixMicro(), now.UnixMicro()); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`INSERT INTO m2_resource_projection_versions (resource_id, binding_version) VALUES (?, ?)`, id, resourceBindingVersion); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`INSERT INTO m1_quota_reservations (intake_id, user_id, reserved_bytes, expires_at, released_at, created_at) VALUES (?, ?, ?, ?, ?, ?)`, id, ownerID, size, now.Add(time.Hour).UnixMicro(), now.UnixMicro(), now.UnixMicro()); err != nil {
		t.Fatal(err)
	}
	tx, err := environment.db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer rollback(tx)
	actorID := ownerID
	projection := resourceProjection{ResourceID: id, IntakeOwnerID: ownerID, OwnerID: ownerID, OriginalFilename: fmt.Sprintf("resource-%d.txt", seed), ContentType: "text/plain",
		StorageKey: storageKey, ArtifactID: artifactID, ArtifactIdentity: sql.NullString{String: identity, Valid: true}, ExpectedSize: size, ReceivedSize: size, SHA256: checksum,
		IntakeStatus: "staged", ArtifactExpected: 1, Status: ResourceStatusActive, CreatedAt: now.UnixMicro(), UpdatedAt: now.UnixMicro(), BindingVersion: sql.NullInt64{Int64: resourceBindingVersion, Valid: true}}
	for _, record := range []auditRecord{
		{ActorUserID: &actorID, AuthMethod: AuthMethodSession, Metadata: requestAudit(SourceWeb), Event: auditEvent{TargetType: "upload", TargetID: storageKey, Action: "upload.reserved", Result: "success", Reason: "upload_reservation_created", After: map[string]interface{}{"owner_id": ownerID, "storage_key": storageKey, "size": size}}},
		{ActorUserID: &actorID, AuthMethod: AuthMethodSession, Metadata: requestAudit(SourceWeb), Event: auditEvent{TargetType: "upload", TargetID: storageKey, Action: "upload.committed", Result: "success", Reason: "upload_committed", After: map[string]interface{}{"owner_id": ownerID, "size": size, "sha256": hex.EncodeToString(checksum), "durability": "file_and_directory_synced"}}},
		{ActorUserID: &actorID, AuthMethod: AuthMethodSession, Metadata: requestAudit(SourceWeb), Event: auditEvent{TargetType: "resource", TargetID: strconv.FormatInt(id, 10), Action: "resource.create", Result: "success", Reason: "resource_created", After: environment.manager.resourceCreateAuditState(projection)}},
	} {
		if err := environment.manager.appendAuditTx(context.Background(), tx, now, record); err != nil {
			t.Fatal(err)
		}
	}
	if err := commit(tx); err != nil {
		t.Fatal(err)
	}
	return Resource{
		ID: id, OwnerID: ownerID, OriginalFilename: fmt.Sprintf("resource-%d.txt", seed), ContentType: "text/plain", Size: size,
		SHA256: hex.EncodeToString(checksum), Status: ResourceStatusActive, CreatedAt: now, UpdatedAt: now,
		StorageKey: storageKey, ArtifactID: artifactID, ArtifactIdentity: identity,
	}
}

func insertLegacyStagedIntake(t *testing.T, environment testEnvironment, ownerID int64, seed byte) Resource {
	t.Helper()
	lookup := bytes.Repeat([]byte{seed + 0x10}, 16)
	storageKey := hex.EncodeToString(bytes.Repeat([]byte{seed + 0x20}, 32))
	artifactID := hex.EncodeToString(bytes.Repeat([]byte{seed + 0x40}, 32))
	identity := hex.EncodeToString(bytes.Repeat([]byte{seed + 0x60}, 24))
	checksum := bytes.Repeat([]byte{seed}, 32)
	size := int64(seed) + 100
	now := environment.clock.Now()
	result, err := environment.db.Exec(`INSERT INTO m1_upload_intakes (lookup_id, user_id, original_filename, storage_key, artifact_id, content_type, expected_size, received_size, content_sha256, status, expires_at, created_at, updated_at, artifact_expected, artifact_identity) VALUES (?, ?, ?, ?, ?, 'application/octet-stream', ?, ?, ?, 'staged', NULL, ?, ?, 1, ?)`,
		lookup, ownerID, fmt.Sprintf("legacy-%d.bin", seed), storageKey, artifactID, size, size, checksum, now.UnixMicro(), now.UnixMicro(), identity)
	if err != nil {
		t.Fatal(err)
	}
	id, err := result.LastInsertId()
	if err != nil || id <= 0 {
		t.Fatalf("legacy intake LastInsertId() = %d, %v", id, err)
	}
	return Resource{
		ID: id, OwnerID: ownerID, OriginalFilename: fmt.Sprintf("legacy-%d.bin", seed), ContentType: "application/octet-stream", Size: size,
		SHA256: hex.EncodeToString(checksum), Status: ResourceStatusActive, CreatedAt: now, UpdatedAt: now,
		StorageKey: storageKey, ArtifactID: artifactID, ArtifactIdentity: identity,
	}
}

func appendLegacyCommitAudit(t *testing.T, environment testEnvironment, actor Actor, resource Resource) {
	t.Helper()
	tx, err := environment.db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer rollback(tx)
	ownerID := resource.OwnerID
	record := auditRecord{ActorUserID: &ownerID, AuthMethod: AuthMethodSession, Metadata: requestAudit(SourceWeb), Event: auditEvent{
		TargetType: "upload", TargetID: resource.StorageKey, Action: "upload.committed", Result: "success", Reason: "upload_committed",
		After: map[string]interface{}{"owner_id": ownerID, "size": resource.Size, "sha256": resource.SHA256, "durability": "file_and_directory_synced"},
	}}
	if actor.OwnerID() != strconv.FormatInt(ownerID, 10) {
		t.Fatalf("legacy commit actor owner = %q, want %d", actor.OwnerID(), ownerID)
	}
	if err := environment.manager.appendAuditTx(context.Background(), tx, environment.clock.Now(), record); err != nil {
		t.Fatal(err)
	}
	if err := commit(tx); err != nil {
		t.Fatal(err)
	}
}

func assertResourceWasNotAdopted(t *testing.T, db *sql.DB, resourceID int64) {
	t.Helper()
	var resources, audits int64
	if err := db.QueryRow(`SELECT COUNT(*) FROM m2_resources WHERE id = ?`, resourceID).Scan(&resources); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'resource.adopt' AND target_id = ?`, strconv.FormatInt(resourceID, 10)).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if resources != 0 || audits != 0 {
		t.Fatalf("failed reconciliation persisted resources=%d audits=%d", resources, audits)
	}
}

func uploadAuditedResource(t *testing.T, environment testEnvironment, service *intake.Service, actor Actor, filename string) Resource {
	t.Helper()
	bound, err := environment.manager.BindActor(context.Background(), actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("audited resource for " + filename)
	size := int64(len(payload))
	result, err := service.Upload(context.Background(), intake.Request{Principal: bound, OriginalFilename: filename, DeclaredMIME: "application/octet-stream", ExpectedSize: &size, Payload: bytes.NewReader(payload)})
	if err != nil {
		t.Fatal(err)
	}
	resource, err := environment.manager.GetResource(context.Background(), actor, result.ResourceID)
	if err != nil {
		t.Fatal(err)
	}
	return resource
}

func rewriteShareCreateAsLegacyTail(t *testing.T, environment testEnvironment, shareID, resourceID, actorID int64, expiresAt time.Time) {
	t.Helper()
	var eventID, occurred int64
	var previousHash []byte
	if err := environment.db.QueryRow(`SELECT event_id, occurred_at, previous_hash FROM m1_audit_events WHERE target_type = 'share' AND target_id = ? AND action = 'share.create'`, strconv.FormatInt(shareID, 10)).Scan(&eventID, &occurred, &previousHash); err != nil {
		t.Fatal(err)
	}
	record := auditRecord{ActorUserID: &actorID, AuthMethod: AuthMethodSession, Metadata: requestAudit(SourceWeb), Event: auditEvent{
		TargetType: "share", TargetID: strconv.FormatInt(shareID, 10), Action: "share.create", Result: "success", Reason: "share_created",
		After: map[string]interface{}{"expires_at": expiresAt.UnixMicro(), "resource_id": resourceID},
	}}
	_, beforeJSON, afterJSON, canonical, err := canonicalHistoricalAuditEvent(eventID, fromMicros(occurred), record)
	if err != nil {
		t.Fatal(err)
	}
	eventHash := keyedHMAC(environment.keys.Audit, "audit-event", previousHash, canonical)
	anchor := environment.manager.auditAnchor(eventID, eventHash)
	if _, err := environment.db.Exec(`UPDATE m1_audit_events SET before_json = ?, after_json = ?, event_hash = ? WHERE event_id = ?`, beforeJSON, afterJSON, eventHash, eventID); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`UPDATE m1_audit_head SET last_event_hash = ?, anchor_hmac = ? WHERE id = 1 AND last_event_id = ?`, eventHash, anchor, eventID); err != nil {
		t.Fatal(err)
	}
}

func rewriteResourceLifecycleTail(t *testing.T, environment testEnvironment, resource Resource, action string) {
	t.Helper()
	var eventID, occurred int64
	var previousHash []byte
	if err := environment.db.QueryRow(`SELECT event_id, occurred_at, previous_hash FROM m1_audit_events WHERE target_type = 'resource' AND target_id = ? AND action = 'resource.create'`, strconv.FormatInt(resource.ID, 10)).Scan(&eventID, &occurred, &previousHash); err != nil {
		t.Fatal(err)
	}
	actorID := resource.OwnerID
	record := auditRecord{ActorUserID: &actorID, Event: auditEvent{TargetType: "resource", TargetID: strconv.FormatInt(resource.ID, 10), Result: "success"}}
	switch action {
	case "resource.create":
		record.AuthMethod = AuthMethodSession
		record.Metadata = requestAudit(SourceWeb)
		record.Event.Action = action
		record.Event.Reason = "resource_created"
		record.Event.After = map[string]interface{}{
			"binding": hex.EncodeToString(environment.manager.resourceArtifactBinding(intake.RestoreArtifactRecord{
				ResourceID: resource.ID, OwnerID: resource.OwnerID, StorageKey: resource.StorageKey, ArtifactID: resource.ArtifactID,
				PriorIdentity: resource.ArtifactIdentity, Size: resource.Size, SHA256: resource.SHA256,
			})),
			"owner_id": resource.OwnerID, "sha256": resource.SHA256, "size": resource.Size,
		}
	case "resource.adopt":
		record.AuthMethod = AuthMethodSystem
		record.Metadata = AuditMetadata{RequestID: "system-resource-reconciler", Source: SourceSystem}
		record.Event.Action = action
		record.Event.Reason = "resource_adopted"
		record.Event.After = map[string]interface{}{"owner_id": resource.OwnerID, "sha256": resource.SHA256, "size": resource.Size}
	default:
		t.Fatalf("unsupported lifecycle rewrite %q", action)
	}
	_, beforeJSON, afterJSON, canonical, err := canonicalHistoricalAuditEvent(eventID, fromMicros(occurred), record)
	if err != nil {
		t.Fatal(err)
	}
	eventHash := keyedHMAC(environment.keys.Audit, "audit-event", previousHash, canonical)
	anchor := environment.manager.auditAnchor(eventID, eventHash)
	result, err := environment.db.Exec(`UPDATE m1_audit_events SET auth_method = ?, action = ?, reason = ?, request_id = ?, source_channel = ?, before_json = ?, after_json = ?, event_hash = ? WHERE event_id = ?`,
		record.AuthMethod, record.Event.Action, record.Event.Reason, record.Metadata.RequestID, record.Metadata.Source, beforeJSON, afterJSON, eventHash, eventID)
	if err != nil {
		t.Fatal(err)
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 1 {
		t.Fatalf("lifecycle rewrite rows = %d, %v", changed, err)
	}
	if _, err := environment.db.Exec(`UPDATE m1_audit_head SET last_event_hash = ?, anchor_hmac = ? WHERE id = 1 AND last_event_id = ?`, eventHash, anchor, eventID); err != nil {
		t.Fatal(err)
	}
}

func downgradeResourceAuthorityFixtureToV4(t *testing.T, environment testEnvironment) {
	t.Helper()
	if _, err := environment.db.Exec(`DROP TABLE m1_http_listener_control`); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`DROP TABLE m2_resource_projection_versions`); err != nil {
		t.Fatal(err)
	}
	result, err := environment.db.Exec(`DELETE FROM schema_migrations WHERE version IN (5, 6)`)
	if err != nil {
		t.Fatal(err)
	}
	if changed, err := result.RowsAffected(); err != nil || changed != 2 {
		t.Fatalf("delete v5-v6 ledger rows = %d, %v", changed, err)
	}
	if err := migrate.VerifyCatalogPrefixSchema(context.Background(), environment.db, migrate.SQLite, 4); err != nil {
		t.Fatalf("VerifyCatalogPrefixSchema(v4 fixture) error = %v", err)
	}
}

func assertV4TransitionUnchanged(t *testing.T, environment testEnvironment, audits int64) {
	t.Helper()
	var migrations, markers int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&migrations); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'm2_resource_projection_versions'`).Scan(&markers); err != nil {
		t.Fatal(err)
	}
	if migrations != 4 || markers != 0 || auditEventCount(t, environment.db) != audits {
		t.Fatalf("rejected/inspected transition changed ledger=%d markers=%d audits=%d", migrations, markers, auditEventCount(t, environment.db)-audits)
	}
}

func ptrTime(value time.Time) *time.Time { return &value }

func mustExec(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func resourceIDs(resources []Resource) []int64 {
	ids := make([]int64, len(resources))
	for index := range resources {
		ids[index] = resources[index].ID
	}
	return ids
}

func shareIDs(shares []Share) []int64 {
	ids := make([]int64, len(shares))
	for index := range shares {
		ids[index] = shares[index].ID
	}
	return ids
}

func insertShareCapacityRows(t *testing.T, environment testEnvironment, resourceID, creatorID int64, count int, expiresAt *time.Time) {
	t.Helper()
	created := environment.clock.Now().Add(-2 * time.Hour)
	if expiresAt == nil {
		created = environment.clock.Now()
	}
	for index := 0; index < count; index++ {
		mac := sha256.Sum256([]byte(fmt.Sprintf("capacity-share-%d-%d", resourceID, index)))
		if _, err := environment.db.Exec(`INSERT INTO m2_resource_shares (resource_id, creator_user_id, token_hmac, key_id, expires_at, revoked_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, NULL, ?, ?)`,
			resourceID, creatorID, mac[:], shareHMACKeyID, nullableTimeMicros(expiresAt), created.UnixMicro(), created.UnixMicro()); err != nil {
			t.Fatalf("insert Share capacity row %d: %v", index, err)
		}
	}
}

func auditEventCount(t *testing.T, db *sql.DB) int64 {
	t.Helper()
	var count int64
	if err := db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func differentBase64URL(value byte) string {
	if value != 'A' {
		return "A"
	}
	return "B"
}

func assertResourceAuditRedaction(t *testing.T, environment testEnvironment, resource Resource, storedMAC []byte, tokens ...string) {
	t.Helper()
	rows, err := environment.db.Query(`SELECT before_json, after_json FROM m1_audit_events WHERE action IN ('resource.delete', 'share.create', 'share.expire', 'share.revoke')`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var before, after string
		if err := rows.Scan(&before, &after); err != nil {
			t.Fatal(err)
		}
		payload := before + after
		forbiddenValues := append(append([]string(nil), tokens...), hex.EncodeToString(storedMAC), resource.StorageKey, resource.ArtifactID, resource.ArtifactIdentity)
		for _, forbidden := range forbiddenValues {
			if forbidden != "" && strings.Contains(payload, forbidden) {
				t.Fatalf("mutation audit contains forbidden value %q: %s", forbidden, payload)
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}
