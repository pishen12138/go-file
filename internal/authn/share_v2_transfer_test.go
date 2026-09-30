package authn

import (
	"context"
	"crypto/rand"
	"database/sql"
	"database/sql/driver"
	"errors"
	"sync"
	"testing"
	"time"

	"go-file/internal/migrate"

	"github.com/mattn/go-sqlite3"
)

const shareV2TransferCommitFaultDriverName = "authn-share-v2-transfer-commit-fault-sqlite3"

var shareV2TransferCommitFaults = &shareV2TransferCommitFaultController{}

func init() {
	sql.Register(shareV2TransferCommitFaultDriverName, &shareV2TransferCommitFaultDriver{Driver: &sqlite3.SQLiteDriver{}, faults: shareV2TransferCommitFaults})
}

type shareV2TransferCommitFaultMode uint8

const (
	shareV2TransferCommitNoFault shareV2TransferCommitFaultMode = iota
	shareV2TransferCommitAppliedError
	shareV2TransferCommitRolledBackError
	shareV2TransferCommitAppliedConfirmationUnavailable
)

type shareV2TransferCommitFaultController struct {
	mu                      sync.Mutex
	mode                    shareV2TransferCommitFaultMode
	confirmationUnavailable bool
	cancelRequest           context.CancelFunc
}

func (faults *shareV2TransferCommitFaultController) arm(mode shareV2TransferCommitFaultMode, cancel context.CancelFunc) {
	faults.mu.Lock()
	faults.mode = mode
	faults.confirmationUnavailable = false
	faults.cancelRequest = cancel
	faults.mu.Unlock()
}

func (faults *shareV2TransferCommitFaultController) begin() (shareV2TransferCommitFaultMode, error) {
	faults.mu.Lock()
	defer faults.mu.Unlock()
	if faults.confirmationUnavailable {
		faults.confirmationUnavailable = false
		return shareV2TransferCommitNoFault, errors.New("injected transfer confirmation failure")
	}
	mode := faults.mode
	faults.mode = shareV2TransferCommitNoFault
	return mode, nil
}

func (faults *shareV2TransferCommitFaultController) cancel() {
	faults.mu.Lock()
	cancel := faults.cancelRequest
	faults.cancelRequest = nil
	faults.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

type shareV2TransferCommitFaultDriver struct {
	driver.Driver
	faults *shareV2TransferCommitFaultController
}

func (faultDriver *shareV2TransferCommitFaultDriver) Open(name string) (driver.Conn, error) {
	connection, err := faultDriver.Driver.Open(name)
	if err != nil {
		return nil, err
	}
	return &shareV2TransferCommitFaultConn{Conn: connection, faults: faultDriver.faults}, nil
}

type shareV2TransferCommitFaultConn struct {
	driver.Conn
	faults *shareV2TransferCommitFaultController
}

func (connection *shareV2TransferCommitFaultConn) BeginTx(ctx context.Context, options driver.TxOptions) (driver.Tx, error) {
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
	return &shareV2TransferCommitFaultTx{Tx: transaction, faults: connection.faults, mode: mode}, nil
}

func (connection *shareV2TransferCommitFaultConn) ExecContext(ctx context.Context, query string, arguments []driver.NamedValue) (driver.Result, error) {
	executor, ok := connection.Conn.(driver.ExecerContext)
	if !ok {
		return nil, driver.ErrSkip
	}
	return executor.ExecContext(ctx, query, arguments)
}

func (connection *shareV2TransferCommitFaultConn) QueryContext(ctx context.Context, query string, arguments []driver.NamedValue) (driver.Rows, error) {
	queryer, ok := connection.Conn.(driver.QueryerContext)
	if !ok {
		return nil, driver.ErrSkip
	}
	return queryer.QueryContext(ctx, query, arguments)
}

type shareV2TransferCommitFaultTx struct {
	driver.Tx
	faults *shareV2TransferCommitFaultController
	mode   shareV2TransferCommitFaultMode
}

func (transaction *shareV2TransferCommitFaultTx) Commit() error {
	switch transaction.mode {
	case shareV2TransferCommitRolledBackError:
		if err := transaction.Tx.Rollback(); err != nil {
			return err
		}
		transaction.faults.cancel()
		return errors.New("injected transfer rollback reported as commit error")
	case shareV2TransferCommitAppliedError, shareV2TransferCommitAppliedConfirmationUnavailable:
		if err := transaction.Tx.Commit(); err != nil {
			return err
		}
		if transaction.mode == shareV2TransferCommitAppliedConfirmationUnavailable {
			transaction.faults.mu.Lock()
			transaction.faults.confirmationUnavailable = true
			transaction.faults.mu.Unlock()
		}
		transaction.faults.cancel()
		return errors.New("injected transfer commit response loss")
	default:
		return transaction.Tx.Commit()
	}
}

func TestShareV2TransferAttemptLifecycleAndOwnerRevokeGrandfather(t *testing.T) {
	fixture := newShareV2TestFixture(t)
	ctx := context.Background()
	manager := fixture.environment.manager
	lease, err := manager.RegisterRuntime(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lease.Close() })
	maximum := int64(2)
	created, err := manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, CreateShareV2Request{
		TargetType: ShareV2TargetResource, TargetID: fixture.resource.ID, ExpiresAt: fixture.environment.clock.Now().Add(time.Hour), MaxDownloads: &maximum, Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	probe, err := manager.ResolveShareV2Download(ctx, created.Token, 0)
	if err != nil || probe.AttemptID != "" || probe.ResourceID != fixture.resource.ID || probe.StorageKey != fixture.resource.StorageKey || probe.ArtifactID != fixture.resource.ArtifactID || probe.ArtifactIdentity != fixture.resource.ArtifactIdentity || probe.SizeBytes != fixture.resource.Size || probe.SHA256 != fixture.resource.SHA256 {
		t.Fatalf("ResolveShareV2Download() = %+v, %v", probe, err)
	}
	assertShareV2TransferLedger(t, fixture, created.Metadata.ID, 0, 0, 0, "")

	released, err := manager.AdmitShareV2Download(ctx, created.Token, 0)
	if err != nil || !validOpaqueID(released.AttemptID) {
		t.Fatalf("AdmitShareV2Download(release) = %+v, %v", released, err)
	}
	assertShareV2TransferLedger(t, fixture, created.Metadata.ID, 1, 0, 0, "admitted")
	if err := manager.ReleaseShareV2Download(ctx, released.AttemptID); err != nil {
		t.Fatalf("ReleaseShareV2Download() error = %v", err)
	}
	assertShareV2TransferLedger(t, fixture, created.Metadata.ID, 0, 0, 0, "released_prewrite")

	admitted, err := manager.AdmitShareV2Download(ctx, created.Token, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.RevokeShareV2(ctx, fixture.ownerSession.Session.Actor, RevokeShareV2Request{ShareID: created.Metadata.ID, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.CommitShareV2Download(ctx, admitted); err != nil {
		t.Fatalf("CommitShareV2Download(owner grandfather) error = %v", err)
	}
	assertShareV2TransferLedger(t, fixture, created.Metadata.ID, 0, 1, 1, "write_intent")
	if err := manager.SettleShareV2Download(ctx, admitted.AttemptID, ShareV2TransferCompleted); err != nil {
		t.Fatalf("SettleShareV2Download() error = %v", err)
	}
	assertShareV2TransferLedger(t, fixture, created.Metadata.ID, 0, 1, 1, "completed")
	if err := lease.Close(); err != nil {
		t.Fatalf("RuntimeLease.Close() error = %v", err)
	}
}

func TestShareV2TrafficReservationLifecycle(t *testing.T) {
	fixture := newShareV2TrafficTestFixture(t)
	ctx := context.Background()
	manager := fixture.environment.manager
	lease, err := manager.RegisterRuntime(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lease.Close() })
	maximum := int64(3)
	created, err := manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, CreateShareV2Request{
		TargetType: ShareV2TargetResource, TargetID: fixture.resource.ID, ExpiresAt: fixture.environment.clock.Now().Add(time.Hour), MaxDownloads: &maximum, Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}

	released, err := manager.AdmitShareV2Download(ctx, created.Token, 0)
	if err != nil {
		t.Fatal(err)
	}
	assertShareV2TrafficLedger(t, fixture, released.AttemptID, "admitted", "active", fixture.resource.Size, 0, 0, fixture.resource.Size)
	if err := manager.ReleaseShareV2Download(ctx, released.AttemptID); err != nil {
		t.Fatal(err)
	}
	assertShareV2TrafficLedger(t, fixture, released.AttemptID, "released_prewrite", "settled", fixture.resource.Size, 0, 0, 0)

	admitted, err := manager.AdmitShareV2Download(ctx, created.Token, 0)
	if err != nil {
		t.Fatal(err)
	}
	periodStart, periodEnd := trafficMonth(fixture.environment.clock.Now())
	var bucketStart, bucketEnd, policyVersion, limitBytes int64
	if err := fixture.environment.db.QueryRow(`SELECT period_start_utc, period_end_utc, policy_version, limit_bytes FROM transfer_buckets WHERE owner_user_id = ?`, fixture.owner.ID).Scan(&bucketStart, &bucketEnd, &policyVersion, &limitBytes); err != nil {
		t.Fatal(err)
	}
	if bucketStart != periodStart || bucketEnd != periodEnd || policyVersion <= 0 || limitBytes != fixture.resource.Size {
		t.Fatalf("bucket snapshot = period:%d/%d policy:%d limit:%d, want %d/%d positive/%d", bucketStart, bucketEnd, policyVersion, limitBytes, periodStart, periodEnd, fixture.resource.Size)
	}
	if _, err := manager.CommitShareV2Download(ctx, admitted); err != nil {
		t.Fatal(err)
	}
	assertShareV2TrafficLedger(t, fixture, admitted.AttemptID, "write_intent", "active", fixture.resource.Size, 0, 0, fixture.resource.Size)
	if err := manager.SettleShareV2Download(ctx, admitted.AttemptID, ShareV2TransferInterrupted, fixture.resource.Size+1); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("SettleShareV2Download(over reservation) error = %v, want ErrInvalidInput", err)
	}
	assertShareV2TrafficLedger(t, fixture, admitted.AttemptID, "write_intent", "active", fixture.resource.Size, 0, 0, fixture.resource.Size)
	if err := manager.SettleShareV2Download(ctx, admitted.AttemptID, ShareV2TransferInterrupted, 2); err != nil {
		t.Fatal(err)
	}
	assertShareV2TrafficLedger(t, fixture, admitted.AttemptID, "interrupted", "settled", fixture.resource.Size, 2, 2, 0)
	if _, err := manager.AdmitShareV2Download(ctx, created.Token, 0); !errors.Is(err, ErrTrafficQuotaExceeded) {
		t.Fatalf("AdmitShareV2Download(insufficient remainder) error = %v, want ErrTrafficQuotaExceeded", err)
	}
	assertShareV2TransferLedger(t, fixture, created.Metadata.ID, 0, 1, 1, "interrupted")
	var shareAttempts, trafficAttempts int64
	if err := fixture.environment.db.QueryRow(`SELECT (SELECT COUNT(*) FROM m6_transfer_attempts WHERE share_id = ?), (SELECT COUNT(*) FROM traffic_attempts WHERE owner_user_id = ?)`, created.Metadata.ID, fixture.owner.ID).Scan(&shareAttempts, &trafficAttempts); err != nil {
		t.Fatal(err)
	}
	if shareAttempts != 2 || trafficAttempts != 2 {
		t.Fatalf("attempts after denied admission = share:%d traffic:%d, want 2/2", shareAttempts, trafficAttempts)
	}
}

func TestShareV2TrafficAdmissionCommitReadback(t *testing.T) {
	fixture := newShareV2TrafficTestFixture(t)
	ctx := context.Background()
	maximum := int64(1)
	created, err := fixture.environment.manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, CreateShareV2Request{
		TargetType: ShareV2TargetResource, TargetID: fixture.resource.ID, ExpiresAt: fixture.environment.clock.Now().Add(time.Hour), MaxDownloads: &maximum, Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	manager, lease := newShareV2TransferFaultManager(t, fixture)
	operationCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	shareV2TransferCommitFaults.arm(shareV2TransferCommitAppliedError, cancel)
	descriptor, err := manager.AdmitShareV2Download(operationCtx, created.Token, 0)
	if err != nil {
		t.Fatalf("AdmitShareV2Download(commit response lost) error = %v", err)
	}
	if !errors.Is(operationCtx.Err(), context.Canceled) || !lease.Healthy() {
		t.Fatalf("readback result = context:%v healthy:%t", operationCtx.Err(), lease.Healthy())
	}
	assertShareV2TrafficLedger(t, fixture, descriptor.AttemptID, "admitted", "active", fixture.resource.Size, 0, 0, fixture.resource.Size)
	if err := manager.ReleaseShareV2Download(ctx, descriptor.AttemptID); err != nil {
		t.Fatal(err)
	}
}

func TestShareV2TransferSystemRevokeReleasesPrewrite(t *testing.T) {
	fixture := newShareV2TestFixture(t)
	ctx := context.Background()
	manager := fixture.environment.manager
	lease, err := manager.RegisterRuntime(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lease.Close() })
	maximum := int64(1)
	created, err := manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, CreateShareV2Request{
		TargetType: ShareV2TargetResource, TargetID: fixture.resource.ID, ExpiresAt: fixture.environment.clock.Now().Add(time.Hour), MaxDownloads: &maximum, Audit: requestAudit(SourceWeb),
	})
	if err != nil {
		t.Fatal(err)
	}
	admitted, err := manager.AdmitShareV2Download(ctx, created.Token, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.SetUserStatusP1(ctx, fixture.adminSession.Session.Actor, SetUserStatusRequest{UserID: fixture.owner.ID, Status: UserStatusDisabled, Audit: requestAudit(SourceWeb)}); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.CommitShareV2Download(ctx, admitted); !errors.Is(err, ErrNotFound) {
		t.Fatalf("CommitShareV2Download(account disable) error = %v, want ErrNotFound", err)
	}
	assertShareV2TransferLedger(t, fixture, created.Metadata.ID, 0, 0, 0, "released_prewrite")
	if err := lease.Close(); err != nil {
		t.Fatalf("RuntimeLease.Close() error = %v", err)
	}
}

func TestShareV2ConcurrentAdmissionReservesExactlyOne(t *testing.T) {
	fixture := newShareV2TestFixture(t)
	ctx := context.Background()
	manager := fixture.environment.manager
	lease, err := manager.RegisterRuntime(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lease.Close() })

	type admissionResult struct {
		descriptor ShareV2DownloadDescriptor
		err        error
	}
	for iteration := 0; iteration < 16; iteration++ {
		maximum := int64(1)
		created, err := manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, CreateShareV2Request{
			TargetType: ShareV2TargetResource, TargetID: fixture.resource.ID,
			ExpiresAt: fixture.environment.clock.Now().Add(time.Hour), MaxDownloads: &maximum, Audit: requestAudit(SourceWeb),
		})
		if err != nil {
			t.Fatal(err)
		}

		start := make(chan struct{})
		results := make(chan admissionResult, 2)
		var ready sync.WaitGroup
		ready.Add(2)
		for contender := 0; contender < 2; contender++ {
			go func() {
				ready.Done()
				<-start
				descriptor, err := manager.AdmitShareV2Download(ctx, created.Token, 0)
				results <- admissionResult{descriptor: descriptor, err: err}
			}()
		}
		ready.Wait()
		close(start)

		var winner ShareV2DownloadDescriptor
		successes, concealed := 0, 0
		for contender := 0; contender < 2; contender++ {
			result := <-results
			switch {
			case result.err == nil:
				successes++
				winner = result.descriptor
			case errors.Is(result.err, ErrNotFound):
				concealed++
			default:
				t.Fatalf("iteration %d admission error = %v", iteration, result.err)
			}
		}
		if successes != 1 || concealed != 1 || !validOpaqueID(winner.AttemptID) {
			t.Fatalf("iteration %d results = successes:%d not_found:%d winner:%+v", iteration, successes, concealed, winner)
		}
		assertShareV2TransferLedger(t, fixture, created.Metadata.ID, 1, 0, 0, "admitted")
		var attempts int64
		if err := fixture.environment.db.QueryRow(`SELECT COUNT(*) FROM m6_transfer_attempts WHERE share_id = ?`, created.Metadata.ID).Scan(&attempts); err != nil || attempts != 1 {
			t.Fatalf("iteration %d attempt count = %d, %v; want 1", iteration, attempts, err)
		}
		if err := manager.ReleaseShareV2Download(ctx, winner.AttemptID); err != nil {
			t.Fatalf("iteration %d ReleaseShareV2Download() error = %v", iteration, err)
		}
		assertShareV2TransferLedger(t, fixture, created.Metadata.ID, 0, 0, 0, "released_prewrite")
	}
}

func TestShareV2OwnerRevokeAndAdmissionLinearize(t *testing.T) {
	fixture := newShareV2TestFixture(t)
	ctx := context.Background()
	manager := fixture.environment.manager
	lease, err := manager.RegisterRuntime(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lease.Close() })

	type admissionResult struct {
		descriptor ShareV2DownloadDescriptor
		err        error
	}
	for iteration := 0; iteration < 24; iteration++ {
		maximum := int64(1)
		created, err := manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, CreateShareV2Request{
			TargetType: ShareV2TargetResource, TargetID: fixture.resource.ID,
			ExpiresAt: fixture.environment.clock.Now().Add(time.Hour), MaxDownloads: &maximum, Audit: requestAudit(SourceWeb),
		})
		if err != nil {
			t.Fatal(err)
		}

		start := make(chan struct{})
		admission := make(chan admissionResult, 1)
		revocation := make(chan error, 1)
		var ready sync.WaitGroup
		ready.Add(2)
		go func() {
			ready.Done()
			<-start
			descriptor, err := manager.AdmitShareV2Download(ctx, created.Token, 0)
			admission <- admissionResult{descriptor: descriptor, err: err}
		}()
		go func() {
			ready.Done()
			<-start
			_, err := manager.RevokeShareV2(ctx, fixture.ownerSession.Session.Actor, RevokeShareV2Request{ShareID: created.Metadata.ID, Audit: requestAudit(SourceWeb)})
			revocation <- err
		}()
		ready.Wait()
		close(start)

		admitted := <-admission
		if err := <-revocation; err != nil {
			t.Fatalf("iteration %d RevokeShareV2() error = %v", iteration, err)
		}
		switch {
		case admitted.err == nil:
			assertShareV2TransferLedger(t, fixture, created.Metadata.ID, 1, 0, 0, "admitted")
			committed, err := manager.CommitShareV2Download(ctx, admitted.descriptor)
			if err != nil {
				t.Fatalf("iteration %d CommitShareV2Download(owner grandfather) error = %v", iteration, err)
			}
			assertShareV2TransferLedger(t, fixture, created.Metadata.ID, 0, 1, 1, "write_intent")
			if err := manager.SettleShareV2Download(ctx, committed.AttemptID, ShareV2TransferCompleted); err != nil {
				t.Fatalf("iteration %d SettleShareV2Download() error = %v", iteration, err)
			}
			assertShareV2TransferLedger(t, fixture, created.Metadata.ID, 0, 1, 1, "completed")
		case errors.Is(admitted.err, ErrNotFound):
			assertShareV2TransferLedger(t, fixture, created.Metadata.ID, 0, 0, 0, "")
		default:
			t.Fatalf("iteration %d AdmitShareV2Download() error = %v", iteration, admitted.err)
		}
	}
}

func TestShareV2AdmittedAttemptDoesNotGrandfatherInvalidatedTarget(t *testing.T) {
	t.Run("expiry", func(t *testing.T) {
		fixture := newShareV2TestFixture(t)
		ctx := context.Background()
		manager := fixture.environment.manager
		lease, err := manager.RegisterRuntime(ctx)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = lease.Close() })
		maximum := int64(1)
		expiresAt := fixture.environment.clock.Now().Add(time.Microsecond)
		created, err := manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, CreateShareV2Request{
			TargetType: ShareV2TargetResource, TargetID: fixture.resource.ID, ExpiresAt: expiresAt, MaxDownloads: &maximum, Audit: requestAudit(SourceWeb),
		})
		if err != nil {
			t.Fatal(err)
		}
		admitted, err := manager.AdmitShareV2Download(ctx, created.Token, 0)
		if err != nil {
			t.Fatal(err)
		}
		fixture.environment.clock.Set(expiresAt)
		if _, err := manager.CommitShareV2Download(ctx, admitted); !errors.Is(err, ErrNotFound) {
			t.Fatalf("CommitShareV2Download(expired) error = %v, want ErrNotFound", err)
		}
		assertShareV2TransferLedger(t, fixture, created.Metadata.ID, 0, 0, 0, "released_prewrite")
	})

	t.Run("resource recycle", func(t *testing.T) {
		fixture := newShareV2TestFixture(t)
		ctx := context.Background()
		manager := fixture.environment.manager
		lease, err := manager.RegisterRuntime(ctx)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = lease.Close() })
		maximum := int64(1)
		created, err := manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, CreateShareV2Request{
			TargetType: ShareV2TargetResource, TargetID: fixture.resource.ID,
			ExpiresAt: fixture.environment.clock.Now().Add(time.Hour), MaxDownloads: &maximum, Audit: requestAudit(SourceWeb),
		})
		if err != nil {
			t.Fatal(err)
		}
		admitted, err := manager.AdmitShareV2Download(ctx, created.Token, 0)
		if err != nil {
			t.Fatal(err)
		}
		if err := manager.DeleteResource(ctx, fixture.ownerSession.Session.Actor, fixture.resource.ID, requestAudit(SourceWeb)); err != nil {
			t.Fatalf("DeleteResource() error = %v", err)
		}
		if _, err := manager.CommitShareV2Download(ctx, admitted); !errors.Is(err, ErrNotFound) {
			t.Fatalf("CommitShareV2Download(recycled) error = %v, want ErrNotFound", err)
		}
		assertShareV2TransferLedger(t, fixture, created.Metadata.ID, 0, 0, 0, "released_prewrite")
	})

	t.Run("folder member moved out", func(t *testing.T) {
		fixture := newShareV2TestFixture(t)
		ctx := context.Background()
		manager := fixture.environment.manager
		lease, err := manager.RegisterRuntime(ctx)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = lease.Close() })
		root, err := manager.GetRootFolder(ctx, fixture.ownerSession.Session.Actor)
		if err != nil {
			t.Fatal(err)
		}
		shared, err := manager.CreateFolder(ctx, fixture.ownerSession.Session.Actor, CreateFolderRequest{ParentFolderID: root.ID, Name: "shared", Audit: requestAudit(SourceWeb)})
		if err != nil {
			t.Fatal(err)
		}
		resource, err := manager.GetResourceV2(ctx, fixture.ownerSession.Session.Actor, fixture.resource.ID)
		if err != nil {
			t.Fatal(err)
		}
		resource, err = manager.ReplaceResourceV2(ctx, fixture.ownerSession.Session.Actor, ReplaceResourceV2Request{
			ResourceID: resource.ID, FolderID: shared.ID, Name: resource.Name, Title: resource.Title, Description: resource.Description, Audit: requestAudit(SourceWeb),
		})
		if err != nil {
			t.Fatal(err)
		}
		maximum := int64(1)
		created, err := manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, CreateShareV2Request{
			TargetType: ShareV2TargetFolder, TargetID: shared.ID,
			ExpiresAt: fixture.environment.clock.Now().Add(time.Hour), MaxDownloads: &maximum, Audit: requestAudit(SourceWeb),
		})
		if err != nil {
			t.Fatal(err)
		}
		admitted, err := manager.AdmitShareV2Download(ctx, created.Token, resource.ID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := manager.ReplaceResourceV2(ctx, fixture.ownerSession.Session.Actor, ReplaceResourceV2Request{
			ResourceID: resource.ID, FolderID: root.ID, Name: resource.Name, Title: resource.Title, Description: resource.Description, Audit: requestAudit(SourceWeb),
		}); err != nil {
			t.Fatalf("ReplaceResourceV2(move out) error = %v", err)
		}
		if _, err := manager.CommitShareV2Download(ctx, admitted); !errors.Is(err, ErrNotFound) {
			t.Fatalf("CommitShareV2Download(moved out) error = %v, want ErrNotFound", err)
		}
		assertShareV2TransferLedger(t, fixture, created.Metadata.ID, 0, 0, 0, "released_prewrite")
	})
}

func TestShareV2TransferClassifiesCommitOutcomes(t *testing.T) {
	stages := []string{"admission", "release", "write intent", "settlement"}
	faults := []struct {
		name      string
		mode      shareV2TransferCommitFaultMode
		want      error
		committed bool
		healthy   bool
	}{
		{name: "committed response lost", mode: shareV2TransferCommitAppliedError, committed: true, healthy: true},
		{name: "rolled back commit error", mode: shareV2TransferCommitRolledBackError, want: ErrInternal, healthy: true},
		{name: "confirmation unavailable", mode: shareV2TransferCommitAppliedConfirmationUnavailable, want: ErrServiceUnavailable, committed: true, healthy: false},
	}
	for _, stage := range stages {
		for _, fault := range faults {
			t.Run(stage+"/"+fault.name, func(t *testing.T) {
				fixture := newShareV2TestFixture(t)
				ctx := context.Background()
				maximum := int64(1)
				created, err := fixture.environment.manager.CreateShareV2(ctx, fixture.ownerSession.Session.Actor, CreateShareV2Request{
					TargetType: ShareV2TargetResource, TargetID: fixture.resource.ID,
					ExpiresAt: fixture.environment.clock.Now().Add(time.Hour), MaxDownloads: &maximum, Audit: requestAudit(SourceWeb),
				})
				if err != nil {
					t.Fatal(err)
				}
				manager, lease := newShareV2TransferFaultManager(t, fixture)
				var descriptor ShareV2DownloadDescriptor
				if stage != "admission" {
					descriptor, err = manager.AdmitShareV2Download(ctx, created.Token, 0)
					if err != nil {
						t.Fatal(err)
					}
				}
				if stage == "settlement" {
					descriptor, err = manager.CommitShareV2Download(ctx, descriptor)
					if err != nil {
						t.Fatal(err)
					}
				}

				operationCtx, cancel := context.WithCancel(ctx)
				defer cancel()
				shareV2TransferCommitFaults.arm(fault.mode, cancel)
				switch stage {
				case "admission":
					descriptor, err = manager.AdmitShareV2Download(operationCtx, created.Token, 0)
				case "release":
					err = manager.ReleaseShareV2Download(operationCtx, descriptor.AttemptID)
				case "write intent":
					descriptor, err = manager.CommitShareV2Download(operationCtx, descriptor)
				case "settlement":
					err = manager.SettleShareV2Download(operationCtx, descriptor.AttemptID, ShareV2TransferCompleted)
				}
				if !errors.Is(operationCtx.Err(), context.Canceled) {
					t.Fatalf("operation context error = %v, want context.Canceled", operationCtx.Err())
				}
				if fault.want == nil && err != nil || fault.want != nil && !errors.Is(err, fault.want) {
					t.Fatalf("%s error = %v, want %v", stage, err, fault.want)
				}
				if lease.Healthy() != fault.healthy {
					t.Fatalf("RuntimeLease.Healthy() = %t, want %t", lease.Healthy(), fault.healthy)
				}
				if !fault.healthy {
					if _, nextErr := manager.AdmitShareV2Download(context.Background(), created.Token, 0); !errors.Is(nextErr, ErrServiceUnavailable) {
						t.Fatalf("AdmitShareV2Download(after unknown) error = %v, want ErrServiceUnavailable", nextErr)
					}
				}

				reserved, consumed, downloads, state := shareV2TransferExpectedLedger(stage, fault.committed)
				assertShareV2TransferLedger(t, fixture, created.Metadata.ID, reserved, consumed, downloads, state)
			})
		}
	}
}

func newShareV2TransferFaultManager(t *testing.T, fixture shareV2TestFixture) (*Manager, *RuntimeLease) {
	t.Helper()
	faultDB, err := sql.Open(shareV2TransferCommitFaultDriverName, fixture.environment.dsn)
	if err != nil {
		t.Fatal(err)
	}
	// Readback must succeed after Commit releases the only pooled connection.
	faultDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = faultDB.Close() })
	manager, err := New(Options{
		DB: faultDB, Dialect: migrate.SQLite, Clock: fixture.environment.clock.Now, Random: rand.Reader,
		PasswordHasher: fixture.environment.manager.password, Keys: fixture.environment.keys, ShareHMACKey: fixture.environment.shareKey,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = manager.Close() })
	lease, err := manager.RegisterRuntime(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return manager, lease
}

func shareV2TransferExpectedLedger(stage string, committed bool) (reserved, consumed, downloads int64, state string) {
	switch stage {
	case "admission":
		if committed {
			return 1, 0, 0, "admitted"
		}
		return 0, 0, 0, ""
	case "release":
		if committed {
			return 0, 0, 0, "released_prewrite"
		}
		return 1, 0, 0, "admitted"
	case "write intent":
		if committed {
			return 0, 1, 1, "write_intent"
		}
		return 1, 0, 0, "admitted"
	case "settlement":
		if committed {
			return 0, 1, 1, "completed"
		}
		return 0, 1, 1, "write_intent"
	default:
		panic("unknown transfer stage")
	}
}

func assertShareV2TransferLedger(t *testing.T, fixture shareV2TestFixture, shareID, reserved, consumed, downloads int64, latestState string) {
	t.Helper()
	var gotReserved, gotConsumed, gotDownloads int64
	if err := fixture.environment.db.QueryRow(`SELECT p.reserved_downloads, p.consumed_downloads, c.download_count FROM m6_share_download_policies p JOIN m6_share_counters c ON c.share_id = p.share_id WHERE p.share_id = ?`, shareID).Scan(&gotReserved, &gotConsumed, &gotDownloads); err != nil {
		t.Fatal(err)
	}
	if gotReserved != reserved || gotConsumed != consumed || gotDownloads != downloads {
		t.Fatalf("Share ledger = reserved:%d consumed:%d downloads:%d, want %d/%d/%d", gotReserved, gotConsumed, gotDownloads, reserved, consumed, downloads)
	}
	var downloadEvents int64
	if err := fixture.environment.db.QueryRow(`SELECT COUNT(*) FROM m6_share_access_events WHERE share_id = ? AND kind = 'download'`, shareID).Scan(&downloadEvents); err != nil {
		t.Fatal(err)
	}
	if downloadEvents != downloads {
		t.Fatalf("download event count = %d, want %d", downloadEvents, downloads)
	}
	var attempts int64
	if err := fixture.environment.db.QueryRow(`SELECT COUNT(*) FROM m6_transfer_attempts WHERE share_id = ?`, shareID).Scan(&attempts); err != nil {
		t.Fatal(err)
	}
	if latestState == "" {
		if attempts != 0 {
			t.Fatalf("attempt count = %d, want 0", attempts)
		}
		return
	}
	var matching int64
	if err := fixture.environment.db.QueryRow(`SELECT COUNT(*) FROM m6_transfer_attempts WHERE share_id = ? AND state = ?`, shareID, latestState).Scan(&matching); err != nil || matching != 1 {
		t.Fatalf("attempts in state %q = %d, %v; want 1", latestState, matching, err)
	}
}

func newShareV2TrafficTestFixture(t *testing.T) shareV2TestFixture {
	t.Helper()
	environment := newTestEnvironmentAtVersion(t, 6, 12)
	admin := bootstrapAdmin(t, environment)
	owner, ownerPassword := addUser(t, environment, "share-v2-traffic-owner", RoleUser)
	adminSession := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	ownerSession := beginAndLogin(t, environment, owner.Username, ownerPassword, SourceWeb)
	resource := uploadAuditedResource(t, environment, newIntakeService(t, environment), ownerSession.Session.Actor, "share-v2-traffic.txt")
	var groupID int64
	if err := environment.db.QueryRow(`SELECT group_id FROM m3_user_group_memberships WHERE user_id = ?`, owner.ID).Scan(&groupID); err != nil {
		t.Fatal(err)
	}
	group, err := environment.manager.GetGroup(context.Background(), adminSession.Session.Actor, groupID)
	if err != nil {
		t.Fatal(err)
	}
	group.NumericLimits.MonthlyEgressBytes = resource.Size
	if _, err := environment.manager.ReplaceGroup(context.Background(), adminSession.Session.Actor, ReplaceGroupRequest{
		GroupID: group.ID, ExpectedPolicyVersion: group.PolicyVersion, Name: group.Name, Status: group.Status,
		Capabilities: group.Capabilities, NumericLimits: group.NumericLimits, Audit: requestAudit(SourceWeb),
	}); err != nil {
		t.Fatal(err)
	}
	return shareV2TestFixture{environment: environment, admin: admin, owner: owner, adminSession: adminSession, ownerSession: ownerSession, resource: resource}
}

func assertShareV2TrafficLedger(t *testing.T, fixture shareV2TestFixture, attemptID, attemptState, settlementState string, reservedBytes, actualBytes, committedBytes, bucketReservedBytes int64) {
	t.Helper()
	var trafficID, linkedID, gotAttemptState, gotSettlementState string
	var gotReserved, gotActual, gotCommitted, gotBucketReserved int64
	err := fixture.environment.db.QueryRow(`SELECT a.id, a.share_transfer_attempt_id, a.state, r.settlement_state, r.reserved_bytes, r.actual_bytes, b.committed_bytes, b.reserved_bytes FROM traffic_attempts a JOIN traffic_attempt_reservations r ON r.traffic_attempt_id = a.id JOIN transfer_buckets b ON b.owner_user_id = a.owner_user_id AND b.period_start_utc = r.period_start_utc WHERE a.id = ?`, attemptID).Scan(&trafficID, &linkedID, &gotAttemptState, &gotSettlementState, &gotReserved, &gotActual, &gotCommitted, &gotBucketReserved)
	if err != nil {
		t.Fatal(err)
	}
	if trafficID != attemptID || linkedID != attemptID || gotAttemptState != attemptState || gotSettlementState != settlementState || gotReserved != reservedBytes || gotActual != actualBytes || gotCommitted != committedBytes || gotBucketReserved != bucketReservedBytes {
		t.Fatalf("traffic ledger = id:%q linked:%q state:%s/%s bytes:%d/%d bucket:%d/%d", trafficID, linkedID, gotAttemptState, gotSettlementState, gotReserved, gotActual, gotCommitted, gotBucketReserved)
	}
}
