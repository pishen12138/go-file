package startup

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	"go-file/internal/authn"
	"go-file/internal/intake"
)

const (
	purgePollInterval = time.Minute
	purgeClaimLease   = 30 * time.Minute
)

type duePurgeAuthority interface {
	ClaimPurgeJob(context.Context, time.Duration) (authn.PurgeClaim, error)
	BeginPurge(context.Context, authn.PurgeClaim) error
	MarkPurgeReconcileRequired(context.Context, authn.PurgeClaim) error
	CompletePurge(context.Context, authn.PurgeClaim) error
}

type duePurgeWorker struct {
	healthy    func() bool
	healthLost func() <-chan struct{}
	authority  duePurgeAuthority
	storage    startupPurgeStorage
	clock      func() time.Time
	mu         sync.Mutex
	failOnce   sync.Once
	started    bool
	stopped    bool
	cancel     context.CancelFunc
	done       chan struct{}
	failures   chan error
	poll       <-chan time.Time
	err        error
}

func newDuePurgeWorker(healthy func() bool, healthLost func() <-chan struct{}, authority duePurgeAuthority, storage startupPurgeStorage, clock func() time.Time) *duePurgeWorker {
	return &duePurgeWorker{healthy: healthy, healthLost: healthLost, authority: authority, storage: storage, clock: clock, done: make(chan struct{}), failures: make(chan error, 1)}
}

func (worker *duePurgeWorker) Start() error {
	worker.mu.Lock()
	defer worker.mu.Unlock()
	if worker.stopped || worker.err != nil || !worker.healthy() {
		return authn.ErrServiceUnavailable
	}
	if !worker.started {
		ctx, cancel := context.WithCancel(context.Background())
		worker.cancel = cancel
		worker.started = true
		go worker.run(ctx)
	}
	return nil
}

func (worker *duePurgeWorker) Stop() {
	worker.mu.Lock()
	defer worker.mu.Unlock()
	if !worker.stopped {
		worker.stopped = true
		if worker.cancel != nil {
			worker.cancel()
		} else {
			close(worker.done)
		}
	}
}

func (worker *duePurgeWorker) Wait() { <-worker.done }

func (worker *duePurgeWorker) Err() error {
	worker.mu.Lock()
	defer worker.mu.Unlock()
	return worker.err
}

func (worker *duePurgeWorker) run(ctx context.Context) {
	defer close(worker.done)
	workerCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	if worker.healthLost != nil {
		if healthLost := worker.healthLost(); healthLost != nil {
			go func() {
				select {
				case <-healthLost:
					if ctx.Err() != nil {
						return
					}
					worker.fail(authn.ErrServiceUnavailable)
					cancel()
				case <-workerCtx.Done():
				}
			}()
		}
	}
	ticker := time.NewTicker(purgePollInterval)
	defer ticker.Stop()
	poll := worker.poll
	if poll == nil {
		poll = ticker.C
	}
	for {
		if !worker.healthy() {
			worker.fail(authn.ErrServiceUnavailable)
			return
		}
		if err := workerCtx.Err(); err != nil {
			return
		}
		claim, err := worker.authority.ClaimPurgeJob(workerCtx, purgeClaimLease)
		switch {
		case errors.Is(err, authn.ErrNotFound):
			select {
			case <-workerCtx.Done():
				if !worker.healthy() {
					worker.fail(authn.ErrServiceUnavailable)
				}
				return
			case <-poll:
				continue
			}
		case err != nil:
			if !worker.healthy() {
				worker.fail(authn.ErrServiceUnavailable)
			} else if workerCtx.Err() == nil {
				worker.fail(fmt.Errorf("claim due purge: %w", err))
			}
			return
		}
		if err := worker.purge(workerCtx, claim); err != nil {
			if !worker.healthy() {
				worker.fail(authn.ErrServiceUnavailable)
			} else if workerCtx.Err() == nil {
				worker.fail(err)
			}
			return
		}
	}
}

func (worker *duePurgeWorker) purge(ctx context.Context, claim authn.PurgeClaim) error {
	remaining := claim.ClaimExpiresAt.Sub(worker.clock())
	if remaining <= 0 {
		return errors.New("purge claim expired before intent")
	}
	jobCtx, cancel := context.WithTimeout(ctx, remaining)
	defer cancel()
	if !worker.healthy() {
		return authn.ErrServiceUnavailable
	}
	if err := worker.authority.BeginPurge(jobCtx, claim); err != nil {
		return fmt.Errorf("begin purge: %w", err)
	}
	// Intake checks jobCtx again after waiting for open readers, before unlink.
	if !worker.healthy() || jobCtx.Err() != nil {
		return errors.New("purge intent retained for startup reconciliation")
	}
	outcome, purgeErr := worker.storage.PurgeVerifiedBlob(jobCtx, intake.BlobDescriptor{
		StorageKey: claim.StorageKey, ArtifactID: claim.ArtifactID, ArtifactIdentity: claim.ArtifactIdentity,
		Size: claim.Size, SHA256: hex.EncodeToString(claim.SHA256),
	})
	if outcome == intake.PurgeUnknown {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		if err := worker.authority.MarkPurgeReconcileRequired(cleanupCtx, claim); err != nil {
			return errors.Join(purgeErr, fmt.Errorf("mark purge outcome unknown: %w", err))
		}
	}
	if purgeErr != nil {
		return fmt.Errorf("purge storage: %w", purgeErr)
	}
	if outcome != intake.PurgeDurablyRemoved {
		return fmt.Errorf("live purge did not durably remove blob (outcome %d)", outcome)
	}
	if jobCtx.Err() != nil || !worker.healthy() {
		return errors.New("purge deletion retained for startup reconciliation")
	}
	if err := worker.authority.CompletePurge(jobCtx, claim); err != nil {
		return fmt.Errorf("complete purge: %w", err)
	}
	return nil
}

func (worker *duePurgeWorker) fail(err error) {
	worker.failOnce.Do(func() {
		worker.mu.Lock()
		worker.err = err
		worker.mu.Unlock()
		worker.failures <- err
	})
}
