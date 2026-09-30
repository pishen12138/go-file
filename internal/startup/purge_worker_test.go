package startup

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go-file/internal/authn"
	"go-file/internal/intake"
)

type duePurgeAuthorityFake struct {
	claim    func(context.Context) (authn.PurgeClaim, error)
	begin    func(context.Context) error
	mark     func(context.Context) error
	complete func(context.Context) error
}

func (f duePurgeAuthorityFake) ClaimPurgeJob(ctx context.Context, _ time.Duration) (authn.PurgeClaim, error) {
	return f.claim(ctx)
}
func (f duePurgeAuthorityFake) BeginPurge(ctx context.Context, _ authn.PurgeClaim) error {
	return f.begin(ctx)
}
func (f duePurgeAuthorityFake) MarkPurgeReconcileRequired(ctx context.Context, _ authn.PurgeClaim) error {
	return f.mark(ctx)
}
func (f duePurgeAuthorityFake) CompletePurge(ctx context.Context, _ authn.PurgeClaim) error {
	return f.complete(ctx)
}

type duePurgeStorageFake func(context.Context) (intake.PurgeOutcome, error)

func (f duePurgeStorageFake) PurgeVerifiedBlob(ctx context.Context, _ intake.BlobDescriptor) (intake.PurgeOutcome, error) {
	return f(ctx)
}

type purgeCloser func() error

func (f purgeCloser) Close() error { return f() }

func TestDuePurgeFlowFailClosed(t *testing.T) {
	now := time.Now()
	claim := authn.PurgeClaim{ClaimExpiresAt: now.Add(time.Minute)}
	storageError := errors.New("storage failed")
	for _, test := range []struct {
		name             string
		outcome          intake.PurgeOutcome
		purgeErr         error
		cancel           bool
		beginErr         error
		completeErr      error
		markErr          error
		cancelAfterBegin bool
		wantMark         int
		wantDone         int
		wantPurge        int
		wantErr          bool
	}{
		{name: "durable removal", outcome: intake.PurgeDurablyRemoved, wantDone: 1, wantPurge: 1},
		{name: "already absent is not live success", outcome: intake.PurgeAlreadyAbsent, wantPurge: 1, wantErr: true},
		{name: "storage error", outcome: intake.PurgeNotRemoved, purgeErr: storageError, wantPurge: 1, wantErr: true},
		{name: "unknown uses independent cleanup", outcome: intake.PurgeUnknown, purgeErr: storageError, cancel: true, wantPurge: 1, wantMark: 1, wantErr: true},
		{name: "intent failure prevents delete", beginErr: storageError, wantErr: true},
		{name: "canceled after intent retains intent", cancelAfterBegin: true, wantErr: true},
		{name: "completion uncertainty stops", outcome: intake.PurgeDurablyRemoved, completeErr: storageError, wantPurge: 1, wantDone: 1, wantErr: true},
		{name: "unknown mark uncertainty stops", outcome: intake.PurgeUnknown, purgeErr: storageError, markErr: storageError, wantPurge: 1, wantMark: 1, wantErr: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			purges, marks, completes := 0, 0, 0
			authority := duePurgeAuthorityFake{
				begin: func(context.Context) error {
					if test.cancelAfterBegin {
						cancel()
					}
					return test.beginErr
				},
				mark: func(markCtx context.Context) error {
					marks++
					if markCtx.Err() != nil {
						t.Fatal("cleanup used canceled context")
					}
					return test.markErr
				},
				complete: func(context.Context) error { completes++; return test.completeErr },
			}
			worker := newDuePurgeWorker(func() bool { return true }, nil, authority, duePurgeStorageFake(func(context.Context) (intake.PurgeOutcome, error) {
				purges++
				if test.cancel {
					cancel()
				}
				return test.outcome, test.purgeErr
			}), time.Now)
			err := worker.purge(ctx, claim)
			if (err != nil) != test.wantErr || marks != test.wantMark || completes != test.wantDone || purges != test.wantPurge {
				t.Fatalf("purge() = %v, marks=%d completes=%d storage=%d", err, marks, completes, purges)
			}
		})
	}
}

func TestDuePurgeIdlePollAndExpiredClaim(t *testing.T) {
	noLease := newDuePurgeWorker(func() bool { return false }, nil, nil, nil, time.Now)
	if err := noLease.Start(); !errors.Is(err, authn.ErrServiceUnavailable) {
		t.Fatalf("Start(without healthy lease) = %v", err)
	}
	noLease.Stop()
	noLease.Wait()

	polls := make(chan time.Time)
	called := make(chan struct{}, 2)
	worker := newDuePurgeWorker(func() bool { return true }, nil, duePurgeAuthorityFake{
		claim: func(context.Context) (authn.PurgeClaim, error) {
			called <- struct{}{}
			return authn.PurgeClaim{}, authn.ErrNotFound
		},
	}, nil, time.Now)
	worker.poll = polls
	if err := worker.Start(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-called:
	case <-time.After(time.Second):
		t.Fatal("first claim not checked")
	}
	select {
	case <-called:
		t.Fatal("busy-looped after not found")
	default:
	}
	polls <- time.Now()
	select {
	case <-called:
	case <-time.After(time.Second):
		t.Fatal("poll did not retry")
	}
	worker.Stop()
	worker.Wait()
	if err := worker.Err(); err != nil {
		t.Fatal(err)
	}

	worker = newDuePurgeWorker(func() bool { return true }, nil, duePurgeAuthorityFake{
		begin: func(context.Context) error { t.Fatal("expired claim entered intent"); return nil },
	}, nil, time.Now)
	if err := worker.purge(context.Background(), authn.PurgeClaim{ClaimExpiresAt: time.Now().Add(-time.Second)}); err == nil {
		t.Fatal("expired claim accepted")
	}
}

func TestDuePurgeStopJoinsBeforeRuntimeResourcesClose(t *testing.T) {
	authorityCloser := &trackedAuthorityCloser{closed: make(chan struct{})}
	runtime := &Runtime{authority: authorityCloser}
	entered := make(chan struct{})
	finished := make(chan struct{})
	var claims atomic.Int32
	runtime.runtimeLease = purgeCloser(func() error {
		select {
		case <-finished:
		default:
			t.Error("runtime lease released before worker finished")
		}
		select {
		case <-authorityCloser.closed:
			t.Error("authority released before runtime lease")
		default:
		}
		return nil
	})
	runtime.purgeWorker = newDuePurgeWorker(func() bool { return true }, nil, duePurgeAuthorityFake{
		claim: func(context.Context) (authn.PurgeClaim, error) {
			claims.Add(1)
			return authn.PurgeClaim{ClaimExpiresAt: time.Now().Add(time.Minute)}, nil
		},
		begin:    func(context.Context) error { return nil },
		mark:     func(context.Context) error { return nil },
		complete: func(context.Context) error { return nil },
	}, duePurgeStorageFake(func(ctx context.Context) (intake.PurgeOutcome, error) {
		close(entered)
		<-ctx.Done()
		select {
		case <-authorityCloser.closed:
			t.Error("authority closed while worker active")
		default:
		}
		close(finished)
		return intake.PurgeNotRemoved, ctx.Err()
	}), time.Now)
	if err := runtime.purgeWorker.Start(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("worker did not start")
	}
	if err := runtime.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-finished:
	default:
		t.Fatal("worker not joined before resources closed")
	}
	if claims.Load() != 1 {
		t.Fatalf("claims = %d, want 1", claims.Load())
	}
	select {
	case <-authorityCloser.closed:
	default:
		t.Fatal("authority not closed after worker joined")
	}
}

func TestDuePurgeFailureStopsServe(t *testing.T) {
	db, err := sql.Open("mysql", "user:pass@tcp(127.0.0.1:1)/test")
	if err != nil {
		t.Fatal(err)
	}
	listener := newBlockingListener()
	server := newHTTPServer("127.0.0.1:0", newRequestTracker(nil))
	runtime := &Runtime{Server: server, db: db, endpoints: []runtimeServer{{server: server, listener: newOnceListener(listener)}}, startPurgeWorker: true}
	broken := errors.New("claim failed")
	runtime.purgeWorker = newDuePurgeWorker(func() bool { return true }, nil, duePurgeAuthorityFake{
		claim: func(context.Context) (authn.PurgeClaim, error) { return authn.PurgeClaim{}, broken },
	}, nil, time.Now)
	if err := runtime.Serve(context.Background()); !errors.Is(err, broken) {
		t.Fatalf("Serve() error = %v, want claim failure", err)
	}
	if runtime.purgeWorker.Err() == nil || !strings.Contains(runtime.purgeWorker.Err().Error(), "claim") {
		t.Fatal("worker failure not retained")
	}
	if err := runtime.db.Ping(); err == nil {
		t.Fatal("database remains open after failure")
	}
}

func TestDuePurgeLeaseLossCancelsCurrentJob(t *testing.T) {
	var healthy atomic.Bool
	healthy.Store(true)
	healthLost := make(chan struct{})
	entered := make(chan struct{})
	worker := newDuePurgeWorker(healthy.Load, func() <-chan struct{} { return healthLost }, duePurgeAuthorityFake{
		claim: func(context.Context) (authn.PurgeClaim, error) {
			return authn.PurgeClaim{ClaimExpiresAt: time.Now().Add(time.Minute)}, nil
		},
		begin: func(context.Context) error { return nil },
	}, duePurgeStorageFake(func(ctx context.Context) (intake.PurgeOutcome, error) {
		close(entered)
		<-ctx.Done()
		return intake.PurgeNotRemoved, ctx.Err()
	}), time.Now)
	if err := worker.Start(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("worker did not enter purge")
	}
	healthy.Store(false)
	close(healthLost)
	worker.Wait()
	if !errors.Is(worker.Err(), authn.ErrServiceUnavailable) {
		t.Fatalf("worker error = %v, want ErrServiceUnavailable", worker.Err())
	}
	select {
	case err := <-worker.failures:
		if !errors.Is(err, authn.ErrServiceUnavailable) {
			t.Fatalf("worker failure = %v, want ErrServiceUnavailable", err)
		}
	default:
		t.Fatal("lease loss did not report worker failure")
	}
}

func TestDuePurgeDrainTimeoutJoinsBeforeResourceRelease(t *testing.T) {
	authorityCloser := &trackedAuthorityCloser{closed: make(chan struct{})}
	entered := make(chan struct{})
	release := make(chan struct{})
	runtime := &Runtime{authority: authorityCloser, drainTimeout: 20 * time.Millisecond}
	runtime.requests = newRequestTracker(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		close(entered)
		<-release
	}))
	runtime.purgeWorker = newDuePurgeWorker(func() bool { return true }, nil, duePurgeAuthorityFake{
		claim: func(ctx context.Context) (authn.PurgeClaim, error) {
			<-ctx.Done()
			return authn.PurgeClaim{}, ctx.Err()
		},
	}, nil, time.Now)
	if err := runtime.purgeWorker.Start(); err != nil {
		t.Fatal(err)
	}
	go runtime.requests.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("request did not start")
	}
	if err := runtime.Close(); !errors.Is(err, errRequestDrainTimeout) {
		t.Fatalf("Close() = %v", err)
	}
	select {
	case <-authorityCloser.closed:
		t.Fatal("resource released before request drained")
	default:
	}
	close(release)
	select {
	case <-authorityCloser.closed:
	case <-time.After(time.Second):
		t.Fatal("resource not released")
	}
	select {
	case <-runtime.purgeWorker.done:
	default:
		t.Fatal("resource released before worker stopped")
	}
}
