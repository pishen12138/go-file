// Package intake provides a private, streaming upload intake service.
// It does not register routes or expose files for serving.
package intake

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// HardMaxFileSize is the package-level ceiling. Configuration can only
	// lower it.
	HardMaxFileSize int64 = 2 << 30
	// RequestMetadataAllowance is the amount an HTTP adapter may allow above
	// its configured file limit for multipart framing and request metadata.
	RequestMetadataAllowance int64 = 1 << 20

	DefaultMaxConcurrentPerOwner = 4
	DefaultMaxConcurrentUploads  = 16
	MinimumFreeBytes             = uint64(2 << 30)
	TempDirectoryName            = "temp"
	StagedDirectoryName          = "staged"
	RecoveryBatchSize            = 128
	rootMarkerName               = ".gfp-intake-v1"
	rootLeaseName                = ".gfp-intake.lock"
	rootMarkerContents           = "go-file private intake v1\n"
	probeSourceName              = ".gfp-capability-source"
	probeConflictName            = ".gfp-capability-conflict"
	probeTargetName              = ".gfp-capability-target"

	keyBytes       = 32
	keyAttempts    = 8
	streamBuffer   = 32 * 1024
	sniffBytes     = 512
	maxFilenameLen = 1024
)

var (
	ErrNilContext              = errors.New("intake: nil context")
	ErrUnauthenticated         = errors.New("intake: authenticated owner is required")
	ErrInvalidRequest          = errors.New("intake: invalid request")
	ErrExpectedSize            = errors.New("intake: expected size is required")
	ErrSizeMismatch            = errors.New("intake: payload size does not match expected size")
	ErrFileTooLarge            = errors.New("intake: file exceeds maximum size")
	ErrTooManyConcurrent       = errors.New("intake: upload concurrency limit reached")
	ErrCapacity                = errors.New("intake: insufficient storage capacity")
	ErrActiveContent           = errors.New("intake: active content is not allowed")
	ErrTypeMismatch            = errors.New("intake: filename extension, MIME, and content do not match")
	ErrUnsafeStorage           = errors.New("intake: unsafe storage path")
	ErrInvalidOptions          = errors.New("intake: invalid options")
	ErrKeyGeneration           = errors.New("intake: storage key generation failed")
	ErrKeyConflict             = errors.New("intake: storage key is already reserved")
	ErrReserveUnknown          = errors.New("intake: reservation outcome is unknown")
	ErrStore                   = errors.New("intake: store operation failed")
	ErrCommitAborted           = errors.New("intake: commit transaction was rolled back")
	ErrCommitUnknown           = errors.New("intake: commit outcome is unknown")
	ErrAudit                   = errors.New("intake: audit operation failed")
	ErrPayloadIO               = errors.New("intake: payload I/O failed")
	ErrPlacement               = errors.New("intake: file placement failed")
	ErrVerification            = errors.New("intake: staged file verification failed")
	errArtifactIdentityMissing = errors.New("intake: artifact identity is missing")
)

// Principal is trusted authentication context supplied by the caller. Intake
// deliberately does not depend on an authentication package. Store
// implementations may revalidate this opaque value in their transaction.
type Principal interface {
	OwnerID() string
	AuthMethod() string
	RequestSource() string
}

// Options configures intake limits. Zero values select package defaults.
// MaxFileSize and concurrency settings may lower, but never raise, the hard
// package limits.
type Options struct {
	MaxFileSize           int64
	MaxConcurrentPerOwner int
	MaxConcurrentUploads  int
}

// Request describes one authenticated upload. ExpectedSize is a pointer so
// an omitted size is distinguishable from an explicitly declared empty file.
// OriginalFilename is retained as metadata and never used to build a path.
type Request struct {
	Principal        Principal
	OriginalFilename string
	DeclaredMIME     string
	ExpectedSize     *int64
	Payload          io.Reader
}

// Reservation is atomically persisted before payload bytes are read. Its
// generated StorageKey makes an interrupted intake discoverable and
// reconcilable without relying on the original filename.
type Reservation struct {
	StorageKey       string
	ArtifactID       string
	OwnerID          string
	Principal        Principal
	OriginalFilename string
	DeclaredMIME     string
	ExpectedSize     int64
}

// Result describes a verified blob in the private staged directory.
// SHA256 is lowercase hexadecimal over the actual payload bytes.
type Result struct {
	StorageKey       string
	OwnerID          string
	Principal        Principal
	OriginalFilename string
	MIME             string
	Size             int64
	SHA256           string
	Durability       Durability
}

// Failure describes an idempotent failed-state transition.
type Failure struct {
	StorageKey string
	OwnerID    string
	Principal  Principal
	Reason     string
}

// RecoveryRecord is durable intake state discovered after a process restart.
// Recovery never relies on the original credential.
type RecoveryRecord struct {
	StorageKey       string
	ArtifactID       string
	OwnerID          string
	OriginalFilename string
	DeclaredMIME     string
	ExpectedSize     int64
	ReceivedSize     int64
	SHA256           string
	Status           string
}

// RecoveryQuery pages startup recovery. IncludeStaged also returns committed
// metadata so startup can reject unexplained staged files.
type RecoveryQuery struct {
	IncludeStaged   bool
	AfterStorageKey string
}

// Durability reports which placement barriers completed before metadata was
// committed. Windows directory synchronization is reported as unsupported
// rather than overstated.
type Durability string

const (
	DurabilityFileAndDirectorySynced         Durability = "file_and_directory_synced"
	DurabilityFileSyncedDirectoryUnsupported Durability = "file_synced_directory_unsupported"
)

// CommitUnknownError preserves the exact reconciler input when a commit may
// or may not have completed. Upload also returns Result alongside this error.
type CommitUnknownError struct {
	Result Result
	Cause  error
}

func (e *CommitUnknownError) Error() string {
	return fmt.Sprintf("%s for storage key %s: %v", ErrCommitUnknown, e.Result.StorageKey, e.Cause)
}

func (e *CommitUnknownError) Unwrap() error {
	return e.Cause
}

func (e *CommitUnknownError) Is(target error) bool {
	return target == ErrCommitUnknown || errors.Is(e.Cause, target)
}

// Store is the recoverable metadata and quota boundary. Reserve must
// atomically create a reserved state and reserve ExpectedSize quota.
// CommitWithAudit must atomically consume that reservation, record Result, and
// persist the supplied audit event in one transaction. It returns an error
// matching ErrCommitAborted only when rollback is certain; all other errors
// are treated as unknown outcomes. Fail atomically marks a reservation failed,
// releases it, and persists its audit event, and must be idempotent.
//
// A Reserve error other than ErrReserveUnknown must have no side effects.
// ErrKeyConflict asks the service to generate another key. ConfirmCommit is
// read-only and may only confirm a commit performed by CommitWithAudit.
// RollbackRecovery resolves process-death artifacts without committing them.
type Store interface {
	Reserve(context.Context, Reservation, AuditEvent) error
	CommitWithAudit(context.Context, Result, AuditEvent) error
	Fail(context.Context, Failure, AuditEvent) error
	ListRecovery(context.Context, RecoveryQuery) ([]RecoveryRecord, error)
	LookupRecovery(context.Context, string) (RecoveryRecord, bool, error)
	ConfirmCommit(context.Context, Result) error
	RollbackRecovery(context.Context, RecoveryRecord) error
}

// Capacity is a same-filesystem snapshot. TempBytes is current space used by
// the private temp directory. Set InodesAvailable when inode counts are
// meaningful on the target filesystem.
type Capacity struct {
	TotalBytes      uint64
	AvailableBytes  uint64
	TempBytes       uint64
	TotalInodes     uint64
	AvailableInodes uint64
	InodesAvailable bool
}

// CapacityChecker reports capacity for the filesystem containing root and
// tempDir. The service applies its fixed watermarks to the returned snapshot.
type CapacityChecker interface {
	Capacity(context.Context, string, string) (Capacity, error)
}

// CapacityCheckerFunc adapts a function to CapacityChecker.
type CapacityCheckerFunc func(context.Context, string, string) (Capacity, error)

func (f CapacityCheckerFunc) Capacity(ctx context.Context, root, tempDir string) (Capacity, error) {
	return f(ctx, root, tempDir)
}

type AuditAction string

const (
	AuditReserved  AuditAction = "upload_reserved"
	AuditCommitted AuditAction = "upload_committed"
	AuditFailed    AuditAction = "upload_failed"
	AuditRejected  AuditAction = "upload_rejected"
)

// AuditEvent contains lifecycle facts suitable for a durable audit sink.
// Reservation, commit, and failure events are owned by Store transactions;
// Service uses Audit directly only for rejected requests.
type AuditEvent struct {
	Action     AuditAction
	OwnerID    string
	Principal  Principal
	StorageKey string
	Size       int64
	SHA256     string
	Reason     string
}

type Audit interface {
	Record(context.Context, AuditEvent) error
}

// AuditFunc adapts a function to Audit.
type AuditFunc func(context.Context, AuditEvent) error

func (f AuditFunc) Record(ctx context.Context, event AuditEvent) error {
	return f(ctx, event)
}

// Service coordinates private upload intake. It is safe for concurrent use
// when its injected dependencies are safe for concurrent use. Access to the
// injected key reader is serialized by Service.
type Service struct {
	root        string
	tempDir     string
	stagedDir   string
	store       Store
	capacity    CapacityChecker
	audit       Audit
	keyReader   io.Reader
	maxFileSize int64
	ownerMax    int
	globalSlots chan struct{}

	activityMu    sync.RWMutex
	lifecycleMu   sync.Mutex
	transitionMu  sync.Mutex
	uploadStarted bool
	unavailable   atomic.Bool
	keyMu         sync.Mutex
	ownersMu      sync.Mutex
	owners        map[string]int
	capacityMu    sync.Mutex
	pending       uint64
	pendingFiles  uint64
	lease         *os.File
	closeOnce     sync.Once
	closeErr      error
}

// New creates a private intake rooted at root. Root must already be an empty
// private directory or contain this package's marker and allowlisted layout;
// neither it nor any parent may be a symlink. Private temp and staged
// directories are created with mode 0700 on POSIX and a rename probe verifies
// same-filesystem placement. Windows reparse points are rejected, but Go mode
// bits are not represented as a Windows ACL guarantee.
func New(root string, store Store, capacity CapacityChecker, audit Audit, keyReader io.Reader, options Options) (_ *Service, err error) {
	if store == nil || capacity == nil || audit == nil || keyReader == nil {
		return nil, fmt.Errorf("%w: store, capacity checker, audit, and key reader are required", ErrInvalidOptions)
	}
	if options.MaxFileSize == 0 {
		options.MaxFileSize = HardMaxFileSize
	}
	if options.MaxConcurrentPerOwner == 0 {
		options.MaxConcurrentPerOwner = DefaultMaxConcurrentPerOwner
	}
	if options.MaxConcurrentUploads == 0 {
		options.MaxConcurrentUploads = DefaultMaxConcurrentUploads
	}
	if options.MaxFileSize < 1 || options.MaxFileSize > HardMaxFileSize {
		return nil, fmt.Errorf("%w: max file size must be between 1 and %d", ErrInvalidOptions, HardMaxFileSize)
	}
	if options.MaxConcurrentPerOwner < 1 || options.MaxConcurrentPerOwner > DefaultMaxConcurrentPerOwner {
		return nil, fmt.Errorf("%w: per-owner concurrency must be between 1 and %d", ErrInvalidOptions, DefaultMaxConcurrentPerOwner)
	}
	if options.MaxConcurrentUploads < 1 || options.MaxConcurrentUploads > DefaultMaxConcurrentUploads || options.MaxConcurrentUploads < options.MaxConcurrentPerOwner {
		return nil, fmt.Errorf("%w: global concurrency must be between per-owner concurrency and %d", ErrInvalidOptions, DefaultMaxConcurrentUploads)
	}
	if root == "" {
		return nil, fmt.Errorf("%w: root is required", ErrUnsafeStorage)
	}

	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, classified(ErrUnsafeStorage, "resolve root", err)
	}
	if err := validateDirectoryAndParents(absRoot); err != nil {
		return nil, err
	}
	if filepath.Dir(absRoot) == absRoot {
		return nil, fmt.Errorf("%w: filesystem root cannot be used for intake", ErrUnsafeStorage)
	}
	rootInfo, err := os.Lstat(absRoot)
	if err != nil {
		return nil, classified(ErrUnsafeStorage, "inspect private root", err)
	}
	if runtime.GOOS != "windows" && rootInfo.Mode().Perm() != 0700 {
		return nil, fmt.Errorf("%w: private root mode is %04o, want 0700", ErrUnsafeStorage, rootInfo.Mode().Perm())
	}
	if err := validatePrivatePathOwner(absRoot, true); err != nil {
		return nil, err
	}
	initialEntries, err := readBoundedRootEntries(absRoot)
	if err != nil {
		return nil, err
	}
	freshRoot := len(initialEntries) == 0
	rollbackFreshRoot := false
	defer func() {
		if !rollbackFreshRoot {
			return
		}
		if cleanupErr := cleanupFreshIntakeRoot(absRoot); cleanupErr != nil {
			err = secondary(err, "remove failed intake initialization", cleanupErr)
		}
	}()
	if err := prepareIntakeRoot(absRoot); err != nil {
		return nil, err
	}
	lease, err := acquireRootLease(absRoot)
	if err != nil {
		return nil, classified(ErrUnsafeStorage, "acquire exclusive intake lease", err)
	}
	rollbackFreshRoot = freshRoot
	keepLease := false
	defer func() {
		if !keepLease {
			_ = releaseRootLease(lease)
		}
	}()
	if _, err := syncStagedDirectory(absRoot); err != nil {
		return nil, classified(ErrUnsafeStorage, "sync intake root", err)
	}

	tempDir := filepath.Join(absRoot, TempDirectoryName)
	stagedDir := filepath.Join(absRoot, StagedDirectoryName)
	if err := makePrivateDirectory(tempDir); err != nil {
		return nil, err
	}
	if err := makePrivateDirectory(stagedDir); err != nil {
		return nil, err
	}
	if err := validateStorageDirectories(absRoot, tempDir, stagedDir); err != nil {
		return nil, err
	}
	if err := verifyRootLease(absRoot, lease); err != nil {
		return nil, classified(ErrUnsafeStorage, "verify intake lease identity", err)
	}
	if err := validatePlacementDirectories(tempDir, stagedDir); err != nil {
		return nil, err
	}
	for _, directory := range []string{tempDir, stagedDir, absRoot} {
		if _, err := syncStagedDirectory(directory); err != nil {
			return nil, classified(ErrUnsafeStorage, "sync intake layout", err)
		}
	}
	if err := probeStorageCapabilities(tempDir, stagedDir); err != nil {
		return nil, classified(ErrUnsafeStorage, "probe storage capabilities", err)
	}

	service := &Service{
		root:        absRoot,
		tempDir:     tempDir,
		stagedDir:   stagedDir,
		store:       store,
		capacity:    capacity,
		audit:       audit,
		keyReader:   keyReader,
		maxFileSize: options.MaxFileSize,
		ownerMax:    options.MaxConcurrentPerOwner,
		globalSlots: make(chan struct{}, options.MaxConcurrentUploads),
		owners:      make(map[string]int),
		lease:       lease,
	}
	keepLease = true
	rollbackFreshRoot = false
	return service, nil
}

// Upload streams, validates, stages, verifies, and commits one private blob.
func (s *Service) Upload(ctx context.Context, request Request) (Result, error) {
	s.activityMu.RLock()
	defer s.activityMu.RUnlock()
	if s.lease == nil {
		return Result{}, fmt.Errorf("%w: service is closed", ErrUnsafeStorage)
	}
	if ctx == nil {
		return Result{}, ErrNilContext
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if s.unavailable.Load() {
		return Result{}, fmt.Errorf("%w: intake requires restart", ErrUnsafeStorage)
	}
	s.lifecycleMu.Lock()
	s.uploadStarted = true
	s.lifecycleMu.Unlock()
	ownerID, err := validatePrincipal(request.Principal)
	if err != nil {
		return Result{}, s.reject(ctx, request, ErrUnauthenticated)
	}
	if request.ExpectedSize == nil {
		return Result{}, s.reject(ctx, request, ErrExpectedSize)
	}
	expected := *request.ExpectedSize
	if expected < 0 {
		return Result{}, s.reject(ctx, request, fmt.Errorf("%w: expected size must not be negative", ErrInvalidRequest))
	}
	if expected > s.maxFileSize {
		return Result{}, s.reject(ctx, request, ErrFileTooLarge)
	}
	if request.Payload == nil {
		return Result{}, s.reject(ctx, request, fmt.Errorf("%w: payload is required", ErrInvalidRequest))
	}
	if request.OriginalFilename == "" || len(request.OriginalFilename) > maxFilenameLen || strings.IndexByte(request.OriginalFilename, 0) >= 0 {
		return Result{}, s.reject(ctx, request, fmt.Errorf("%w: original filename is invalid", ErrInvalidRequest))
	}

	declaredMIME, err := normalizeDeclaredMIME(request.DeclaredMIME)
	if err != nil {
		return Result{}, s.reject(ctx, request, err)
	}
	request.DeclaredMIME = declaredMIME

	if !s.acquireGlobal() {
		return Result{}, s.reject(ctx, request, ErrTooManyConcurrent)
	}
	defer s.releaseGlobal()
	if !s.acquireOwner(ownerID) {
		return Result{}, s.reject(ctx, request, ErrTooManyConcurrent)
	}
	defer s.releaseOwner(ownerID)

	if err := s.validateStorage(); err != nil {
		return Result{}, s.reject(ctx, request, err)
	}
	if err := s.acquireCapacity(ctx, uint64(expected)); err != nil {
		return Result{}, s.reject(ctx, request, err)
	}
	defer s.releaseCapacity(uint64(expected))

	var reservation Reservation
	err = s.withTransition(func() error {
		if s.unavailable.Load() {
			return s.unavailableError()
		}
		var reserveErr error
		reservation, reserveErr = s.reserve(ctx, request, ownerID, declaredMIME, expected)
		if errors.Is(reserveErr, ErrReserveUnknown) {
			s.unavailable.Store(true)
		}
		return reserveErr
	})
	if err != nil {
		return Result{}, s.reject(ctx, request, err)
	}
	return s.completeReservedUpload(ctx, request, ownerID, declaredMIME, expected, reservation)
}

func (s *Service) completeReservedUpload(ctx context.Context, request Request, ownerID, declaredMIME string, expected int64, reservation Reservation) (result Result, err error) {
	completed := false
	defer func() {
		if completed {
			return
		}
		recovered := recover()
		s.unavailable.Store(true)
		panic(recovered)
	}()
	result, err = func() (Result, error) {
		tempPath := filepath.Join(s.tempDir, reservation.StorageKey+".upload")
		stagedPath := filepath.Join(s.stagedDir, reservation.StorageKey)

		s.transitionMu.Lock()
		if s.unavailable.Load() {
			s.transitionMu.Unlock()
			return Result{}, s.failWithoutCleanup(reservation, s.unavailableError())
		}
		tempFile, err := openExclusivePrivate(tempPath)
		if err != nil {
			s.unavailable.Store(true)
			s.transitionMu.Unlock()
			return Result{}, s.failWithoutCleanup(reservation, classified(ErrPayloadIO, "create exclusive temp file", err))
		}
		s.transitionMu.Unlock()
		closed := false
		closeTemp := func() error {
			if closed {
				return nil
			}
			closed = true
			return tempFile.Close()
		}
		defer closeTemp()

		if err := bindPrivateArtifact(tempFile, reservation.ArtifactID); err != nil {
			return Result{}, s.compensateUnboundAfterClose(reservation, tempPath, closeTemp, classified(ErrUnsafeStorage, "bind temp artifact ownership", err))
		}
		if err := tempFile.Chmod(0600); err != nil {
			return Result{}, s.compensateAfterClose(reservation, tempPath, "", closeTemp, classified(ErrPayloadIO, "set temp mode", err))
		}
		if err := verifyPrivateRegularFile(tempFile); err != nil {
			return Result{}, s.compensateAfterClose(reservation, tempPath, "", closeTemp, err)
		}

		input := io.LimitReader(contextReader{ctx: ctx, reader: request.Payload}, expected+1)
		buffered := bufio.NewReaderSize(input, sniffBytes)
		peekSize := int64(sniffBytes)
		if expected+1 < peekSize {
			peekSize = expected + 1
		}
		prefix, peekErr := buffered.Peek(int(peekSize))
		if peekErr != nil && !errors.Is(peekErr, io.EOF) {
			return Result{}, s.compensateAfterClose(reservation, tempPath, "", closeTemp, classified(ErrPayloadIO, "read sniff prefix", peekErr))
		}
		validator, err := validateType(request.OriginalFilename, declaredMIME, prefix)
		if err != nil {
			return Result{}, s.compensateAfterClose(reservation, tempPath, "", closeTemp, err)
		}

		hasher := sha256.New()
		limited := &io.LimitedReader{R: buffered, N: expected + 1}
		written, copyErr := io.CopyBuffer(io.MultiWriter(tempFile, hasher, validator), limited, make([]byte, streamBuffer))
		if copyErr != nil {
			if errors.Is(copyErr, ErrActiveContent) || errors.Is(copyErr, ErrTypeMismatch) {
				return Result{}, s.compensateAfterClose(reservation, tempPath, "", closeTemp, copyErr)
			}
			return Result{}, s.compensateAfterClose(reservation, tempPath, "", closeTemp, classified(ErrPayloadIO, "stream payload", copyErr))
		}
		if err := validator.Finalize(); err != nil {
			return Result{}, s.compensateAfterClose(reservation, tempPath, "", closeTemp, err)
		}
		if written != expected {
			sizeErr := ErrSizeMismatch
			if written > s.maxFileSize {
				sizeErr = ErrFileTooLarge
			}
			return Result{}, s.compensateAfterClose(reservation, tempPath, "", closeTemp, sizeErr)
		}
		if err := tempFile.Sync(); err != nil {
			return Result{}, s.compensateAfterClose(reservation, tempPath, "", closeTemp, classified(ErrPayloadIO, "sync temp file", err))
		}
		if err := closeTemp(); err != nil {
			return Result{}, s.compensate(reservation, tempPath, "", classified(ErrPayloadIO, "close temp file", err))
		}

		checksum := hex.EncodeToString(hasher.Sum(nil))
		s.transitionMu.Lock()
		if s.unavailable.Load() {
			s.transitionMu.Unlock()
			return Result{}, s.compensate(reservation, tempPath, "", s.unavailableError())
		}
		if err := s.validateStorage(); err != nil {
			s.unavailable.Store(true)
			s.transitionMu.Unlock()
			return Result{}, s.compensate(reservation, tempPath, "", err)
		}
		if _, err := os.Lstat(stagedPath); err == nil {
			s.unavailable.Store(true)
			s.transitionMu.Unlock()
			return Result{}, s.preservePlacementConflict(reservation, tempPath, fmt.Errorf("%w: generated staged path already exists", ErrPlacement))
		} else if !errors.Is(err, os.ErrNotExist) {
			s.unavailable.Store(true)
			s.transitionMu.Unlock()
			return Result{}, s.preservePlacementConflict(reservation, tempPath, classified(ErrPlacement, "inspect staged path", err))
		}
		if err := renameExclusive(tempPath, stagedPath); err != nil {
			s.unavailable.Store(true)
			s.transitionMu.Unlock()
			return Result{}, s.preservePlacementConflict(reservation, tempPath, classified(ErrPlacement, "atomic rename", err))
		}

		if err := verifyPlacedFile(stagedPath, reservation.ArtifactID, expected, checksum); err != nil {
			s.unavailable.Store(true)
			s.transitionMu.Unlock()
			return Result{}, s.compensate(reservation, tempPath, stagedPath, err)
		}
		durability, err := syncStagedDirectory(s.stagedDir)
		if err != nil {
			s.unavailable.Store(true)
			s.transitionMu.Unlock()
			return Result{}, s.compensate(reservation, tempPath, stagedPath, classified(ErrPlacement, "sync staged directory", err))
		}
		if _, err := syncStagedDirectory(s.tempDir); err != nil {
			s.unavailable.Store(true)
			s.transitionMu.Unlock()
			return Result{}, s.compensate(reservation, tempPath, stagedPath, classified(ErrPlacement, "sync temp directory after placement", err))
		}
		s.transitionMu.Unlock()

		result := Result{
			StorageKey:       reservation.StorageKey,
			OwnerID:          ownerID,
			Principal:        request.Principal,
			OriginalFilename: request.OriginalFilename,
			MIME:             declaredMIME,
			Size:             expected,
			SHA256:           checksum,
			Durability:       durability,
		}
		commitEvent := AuditEvent{
			Action: AuditCommitted, OwnerID: result.OwnerID,
			Principal: result.Principal, StorageKey: result.StorageKey,
			Size: result.Size, SHA256: result.SHA256,
		}
		commitErr := s.withTransition(func() error {
			if s.unavailable.Load() {
				return s.unavailableError()
			}
			return s.store.CommitWithAudit(ctx, result, commitEvent)
		})
		if commitErr != nil {
			err := commitErr
			if errors.Is(err, ErrCommitAborted) {
				primary := classified(ErrStore, "commit transaction rolled back", err)
				return Result{}, s.compensate(reservation, tempPath, stagedPath, primary)
			}
			if errors.Is(err, ErrUnsafeStorage) {
				return Result{}, s.compensate(reservation, tempPath, stagedPath, err)
			}
			recoveryCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			recoveryErr := s.withTransition(func() error { return s.store.ConfirmCommit(recoveryCtx, result) })
			if recoveryErr == nil {
				return result, nil
			}
			s.transitionMu.Lock()
			s.unavailable.Store(true)
			s.transitionMu.Unlock()
			return result, &CommitUnknownError{Result: result, Cause: err}
		}

		return result, nil
	}()
	completed = true
	return result, err
}

// ReconcileStartup rolls back every interrupted reservation and verifies that
// each committed private staged entry has matching durable metadata. It must
// run before the HTTP listener is acquired and never commits an upload.
func (s *Service) ReconcileStartup(ctx context.Context) error {
	s.activityMu.Lock()
	defer s.activityMu.Unlock()
	if s.lease == nil {
		return fmt.Errorf("%w: service is closed", ErrUnsafeStorage)
	}
	s.lifecycleMu.Lock()
	uploadStarted := s.uploadStarted
	s.lifecycleMu.Unlock()
	if uploadStarted {
		return fmt.Errorf("%w: startup reconciliation cannot run after upload activity", ErrInvalidRequest)
	}
	return s.withTransition(func() error {
		if s.unavailable.Load() {
			return s.unavailableError()
		}
		return s.reconcile(ctx, RecoveryQuery{IncludeStaged: true})
	})
}

func (s *Service) reconcile(ctx context.Context, query RecoveryQuery) error {
	if ctx == nil {
		return ErrNilContext
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.validateStorage(); err != nil {
		return err
	}
	for {
		records, err := s.store.ListRecovery(ctx, query)
		if err != nil {
			return classified(ErrStore, "list recovery state", err)
		}
		for _, record := range records {
			if err := validateRecoveryRecord(record); err != nil {
				return err
			}
			stagedPath := filepath.Join(s.stagedDir, record.StorageKey)
			if record.Status == "staged" {
				if err := verifyPlacedFile(stagedPath, record.ArtifactID, record.ExpectedSize, record.SHA256); err != nil {
					return err
				}
				continue
			}

			tempPath := filepath.Join(s.tempDir, record.StorageKey+".upload")
			if err := removePrivateEntry(tempPath, s.tempDir, record.ArtifactID, true); err != nil {
				return classified(ErrPlacement, "durably remove interrupted temp upload", err)
			}
			if err := removePrivateEntry(stagedPath, s.stagedDir, record.ArtifactID, false); err != nil {
				return classified(ErrPlacement, "durably remove interrupted staged upload", err)
			}
			if err := s.store.RollbackRecovery(ctx, record); err != nil {
				return classified(ErrStore, "roll back interrupted upload", err)
			}
		}
		if len(records) < RecoveryBatchSize {
			break
		}
		query.AfterStorageKey = records[len(records)-1].StorageKey
	}
	if err := s.inspectStagedEntries(ctx); err != nil {
		return err
	}
	return cleanTempEntries(s.tempDir)
}

func (s *Service) validateStorage() error {
	if err := verifyRootLease(s.root, s.lease); err != nil {
		return classified(ErrUnsafeStorage, "verify intake lease identity", err)
	}
	return validateStorageDirectories(s.root, s.tempDir, s.stagedDir)
}

func validateRecoveryRecord(record RecoveryRecord) error {
	if len(record.StorageKey) != keyBytes*2 || strings.ToLower(record.StorageKey) != record.StorageKey {
		return fmt.Errorf("%w: invalid durable storage key", ErrStore)
	}
	if decoded, err := hex.DecodeString(record.StorageKey); err != nil || len(decoded) != keyBytes {
		return fmt.Errorf("%w: invalid durable storage key", ErrStore)
	}
	if len(record.ArtifactID) != keyBytes*2 || strings.ToLower(record.ArtifactID) != record.ArtifactID || record.ArtifactID == record.StorageKey {
		return fmt.Errorf("%w: invalid durable artifact identity", ErrStore)
	}
	if decoded, err := hex.DecodeString(record.ArtifactID); err != nil || len(decoded) != keyBytes {
		return fmt.Errorf("%w: invalid durable artifact identity", ErrStore)
	}
	if record.ExpectedSize < 0 || record.OriginalFilename == "" || record.DeclaredMIME == "" || (record.Status != "reserved" && record.Status != "staged") {
		return fmt.Errorf("%w: invalid durable recovery record", ErrStore)
	}
	if record.Status == "staged" {
		checksum, err := hex.DecodeString(record.SHA256)
		if record.ReceivedSize != record.ExpectedSize || err != nil || len(checksum) != sha256.Size || strings.ToLower(record.SHA256) != record.SHA256 {
			return fmt.Errorf("%w: invalid durable staged metadata", ErrStore)
		}
	}
	return nil
}

func (s *Service) inspectStagedEntries(ctx context.Context) error {
	directory, err := os.Open(s.stagedDir)
	if err != nil {
		return classified(ErrUnsafeStorage, "open staged directory", err)
	}
	defer directory.Close()
	for {
		entries, err := directory.ReadDir(RecoveryBatchSize)
		if err != nil && !errors.Is(err, io.EOF) {
			return classified(ErrUnsafeStorage, "list staged directory", err)
		}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			record, found, lookupErr := s.store.LookupRecovery(ctx, entry.Name())
			if lookupErr != nil {
				return classified(ErrStore, "lookup staged recovery state", lookupErr)
			}
			if !found || record.Status != "staged" {
				return fmt.Errorf("%w: unexplained staged entry", ErrUnsafeStorage)
			}
			if err := validateRecoveryRecord(record); err != nil {
				return err
			}
			if err := verifyPlacedFile(filepath.Join(s.stagedDir, entry.Name()), record.ArtifactID, record.ExpectedSize, record.SHA256); err != nil {
				return err
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
	}
}

func cleanTempEntries(directory string) error {
	handle, err := os.Open(directory)
	if err != nil {
		return classified(ErrUnsafeStorage, "open temp directory", err)
	}
	defer handle.Close()
	for {
		entries, err := handle.ReadDir(RecoveryBatchSize)
		if err != nil && !errors.Is(err, io.EOF) {
			return classified(ErrUnsafeStorage, "list temp directory", err)
		}
		for range entries {
			return fmt.Errorf("%w: unexplained temp entry", ErrUnsafeStorage)
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
	}
}

func (s *Service) reserve(ctx context.Context, request Request, ownerID, declaredMIME string, expected int64) (Reservation, error) {
	for attempt := 0; attempt < keyAttempts; attempt++ {
		key, err := s.generateKey()
		if err != nil {
			return Reservation{}, err
		}
		artifactID, err := s.generateKey()
		if err != nil {
			return Reservation{}, err
		}
		if artifactID == key {
			continue
		}
		reservation := Reservation{
			StorageKey:       key,
			ArtifactID:       artifactID,
			OwnerID:          ownerID,
			Principal:        request.Principal,
			OriginalFilename: request.OriginalFilename,
			DeclaredMIME:     declaredMIME,
			ExpectedSize:     expected,
		}
		event := AuditEvent{Action: AuditReserved, OwnerID: ownerID, Principal: request.Principal, StorageKey: key, Size: expected}
		err = s.store.Reserve(ctx, reservation, event)
		if err == nil {
			return reservation, nil
		}
		if !errors.Is(err, ErrKeyConflict) {
			return Reservation{}, classified(ErrStore, "reserve", err)
		}
	}
	return Reservation{}, fmt.Errorf("%w: too many generated key conflicts", ErrKeyGeneration)
}

func (s *Service) generateKey() (string, error) {
	bytes := make([]byte, keyBytes)
	s.keyMu.Lock()
	_, err := io.ReadFull(s.keyReader, bytes)
	s.keyMu.Unlock()
	if err != nil {
		return "", classified(ErrKeyGeneration, "read key material", err)
	}
	return hex.EncodeToString(bytes), nil
}

func (s *Service) acquireOwner(ownerID string) bool {
	s.ownersMu.Lock()
	defer s.ownersMu.Unlock()
	if s.owners[ownerID] >= s.ownerMax {
		return false
	}
	s.owners[ownerID]++
	return true
}

func (s *Service) releaseOwner(ownerID string) {
	s.ownersMu.Lock()
	defer s.ownersMu.Unlock()
	s.owners[ownerID]--
	if s.owners[ownerID] == 0 {
		delete(s.owners, ownerID)
	}
}

func (s *Service) acquireGlobal() bool {
	select {
	case s.globalSlots <- struct{}{}:
		return true
	default:
		return false
	}
}

func (s *Service) releaseGlobal() { <-s.globalSlots }

func (s *Service) acquireCapacity(ctx context.Context, expected uint64) error {
	s.capacityMu.Lock()
	defer s.capacityMu.Unlock()

	capacity, err := s.capacity.Capacity(ctx, s.root, s.tempDir)
	if err != nil {
		return classified(ErrCapacity, "check filesystem", err)
	}
	if expected > ^uint64(0)-s.pending {
		return fmt.Errorf("%w: projected upload size overflow", ErrCapacity)
	}
	if s.pendingFiles == ^uint64(0) {
		return fmt.Errorf("%w: projected upload count overflow", ErrCapacity)
	}
	projected := expected + s.pending
	projectedFiles := s.pendingFiles + 1
	if err := enforceCapacity(capacity, projected, projectedFiles); err != nil {
		return err
	}
	s.pending += expected
	s.pendingFiles++
	return nil
}

func (s *Service) releaseCapacity(expected uint64) {
	s.capacityMu.Lock()
	if expected <= s.pending {
		s.pending -= expected
	} else {
		s.pending = 0
	}
	if s.pendingFiles > 0 {
		s.pendingFiles--
	}
	s.capacityMu.Unlock()
}

func enforceCapacity(capacity Capacity, projectedBytes, projectedFiles uint64) error {
	if capacity.TotalBytes == 0 || capacity.AvailableBytes > capacity.TotalBytes {
		return fmt.Errorf("%w: invalid byte capacity snapshot", ErrCapacity)
	}
	if projectedBytes > capacity.AvailableBytes {
		return fmt.Errorf("%w: upload exceeds available bytes", ErrCapacity)
	}
	minimumFree := ceilFraction(capacity.TotalBytes, 10)
	if minimumFree < MinimumFreeBytes {
		minimumFree = MinimumFreeBytes
	}
	if capacity.AvailableBytes-projectedBytes < minimumFree {
		return fmt.Errorf("%w: remaining bytes would be below watermark", ErrCapacity)
	}

	tempLimit := ceilFraction(capacity.TotalBytes, 10)
	if capacity.TempBytes >= tempLimit || projectedBytes >= tempLimit-capacity.TempBytes {
		return fmt.Errorf("%w: temp use would reach ten percent", ErrCapacity)
	}

	if capacity.InodesAvailable {
		if capacity.TotalInodes == 0 || capacity.AvailableInodes > capacity.TotalInodes {
			return fmt.Errorf("%w: invalid inode capacity snapshot", ErrCapacity)
		}
		if projectedFiles > capacity.AvailableInodes || capacity.AvailableInodes-projectedFiles < ceilFraction(capacity.TotalInodes, 20) {
			return fmt.Errorf("%w: remaining inodes would be below five percent", ErrCapacity)
		}
	}
	return nil
}

func ceilFraction(value, divisor uint64) uint64 {
	quotient := value / divisor
	if value%divisor != 0 {
		quotient++
	}
	return quotient
}

func (s *Service) compensateAfterClose(reservation Reservation, tempPath, stagedPath string, closeFile func() error, primary error) error {
	if err := closeFile(); err != nil {
		primary = secondary(primary, "close temp file", err)
	}
	return s.compensate(reservation, tempPath, stagedPath, primary)
}

func (s *Service) compensateUnboundAfterClose(reservation Reservation, tempPath string, closeFile func() error, primary error) error {
	if err := closeFile(); err != nil {
		primary = secondary(primary, "close unbound temp file", err)
	}
	if err := removePrivateEntry(tempPath, s.tempDir, "", true); err != nil {
		s.transitionMu.Lock()
		s.unavailable.Store(true)
		s.transitionMu.Unlock()
		return secondary(primary, "durably remove unbound temp file", err)
	}
	return s.failWithoutCleanup(reservation, primary)
}

func (s *Service) compensate(reservation Reservation, tempPath, stagedPath string, primary error) error {
	s.transitionMu.Lock()
	defer s.transitionMu.Unlock()
	cleanupOK := true
	if err := removePrivateEntry(tempPath, s.tempDir, reservation.ArtifactID, false); err != nil {
		primary = secondary(primary, "durably remove temp file", err)
		cleanupOK = false
	}
	if err := removePrivateEntry(stagedPath, s.stagedDir, reservation.ArtifactID, false); err != nil {
		primary = secondary(primary, "durably remove staged file", err)
		cleanupOK = false
	}
	if !cleanupOK {
		s.unavailable.Store(true)
		return primary
	}

	ctx := context.Background()
	failure := Failure{
		StorageKey: reservation.StorageKey,
		OwnerID:    reservation.OwnerID,
		Principal:  reservation.Principal,
		Reason:     stableFailureReason(primary),
	}
	event := AuditEvent{Action: AuditFailed, OwnerID: failure.OwnerID, Principal: failure.Principal, StorageKey: failure.StorageKey, Reason: failure.Reason}
	if err := s.callStoreLocked(func() error { return s.store.Fail(ctx, failure, event) }); err != nil {
		s.unavailable.Store(true)
		primary = secondary(primary, "mark failed and release reservation", err)
	}
	return primary
}

func (s *Service) preservePlacementConflict(reservation Reservation, tempPath string, primary error) error {
	if err := removePrivateEntry(tempPath, s.tempDir, reservation.ArtifactID, false); err != nil {
		return secondary(primary, "durably remove temp file", err)
	}
	return s.failWithoutCleanup(reservation, primary)
}

func (s *Service) failWithoutCleanup(reservation Reservation, primary error) error {
	failure := Failure{StorageKey: reservation.StorageKey, OwnerID: reservation.OwnerID, Principal: reservation.Principal, Reason: stableFailureReason(primary)}
	event := AuditEvent{Action: AuditFailed, OwnerID: failure.OwnerID, Principal: failure.Principal, StorageKey: failure.StorageKey, Reason: failure.Reason}
	s.transitionMu.Lock()
	defer s.transitionMu.Unlock()
	if err := s.callStoreLocked(func() error { return s.store.Fail(context.Background(), failure, event) }); err != nil {
		s.unavailable.Store(true)
		primary = secondary(primary, "mark failed and release reservation", err)
	}
	return primary
}

func (s *Service) withTransition(operation func() error) (err error) {
	s.transitionMu.Lock()
	defer s.transitionMu.Unlock()
	return s.callStoreLocked(operation)
}

// callStoreLocked is used only while transitionMu is held.
func (s *Service) callStoreLocked(operation func() error) (err error) {
	completed := false
	defer func() {
		if completed {
			return
		}
		recovered := recover()
		s.unavailable.Store(true)
		panic(recovered)
	}()
	err = operation()
	completed = true
	return err
}

func (s *Service) unavailableError() error {
	return fmt.Errorf("%w: intake requires restart", ErrUnsafeStorage)
}

// Close waits for active uploads and releases this process's exclusive root
// lease. It is idempotent.
func (s *Service) Close() error {
	if s == nil {
		return nil
	}
	s.closeOnce.Do(func() {
		s.activityMu.Lock()
		defer s.activityMu.Unlock()
		s.closeErr = releaseRootLease(s.lease)
		s.lease = nil
	})
	return s.closeErr
}

func (s *Service) reject(ctx context.Context, request Request, primary error) error {
	if err := s.recordRejection(ctx, request.Principal, primary); err != nil {
		return secondary(primary, "record rejection audit", err)
	}
	return primary
}

// RecordRejection records a request rejected by a transport adapter after it
// has authenticated the same package-owned principal used by Upload.
func (s *Service) RecordRejection(ctx context.Context, principal Principal, reason error) error {
	s.activityMu.RLock()
	defer s.activityMu.RUnlock()
	if s.lease == nil || s.unavailable.Load() {
		return s.unavailableError()
	}
	if ctx == nil {
		return ErrNilContext
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := validatePrincipal(principal); err != nil {
		return err
	}
	if !errors.Is(reason, ErrExpectedSize) && !errors.Is(reason, ErrFileTooLarge) && !errors.Is(reason, ErrTypeMismatch) && !errors.Is(reason, ErrInvalidRequest) {
		return ErrInvalidRequest
	}
	return s.recordRejection(ctx, principal, reason)
}

func (s *Service) recordRejection(ctx context.Context, principal Principal, reason error) error {
	ownerID := ""
	if principal != nil {
		ownerID = principal.OwnerID()
	}
	return s.audit.Record(ctx, AuditEvent{
		Action: AuditRejected, OwnerID: ownerID, Principal: principal,
		Reason: stableFailureReason(reason),
	})
}

func validatePrincipal(principal Principal) (string, error) {
	if principal == nil {
		return "", ErrUnauthenticated
	}
	ownerID := principal.OwnerID()
	if ownerID == "" || strings.TrimSpace(ownerID) != ownerID || strings.TrimSpace(principal.AuthMethod()) == "" || strings.TrimSpace(principal.RequestSource()) == "" {
		return "", ErrUnauthenticated
	}
	return ownerID, nil
}

func (s *Service) record(ctx context.Context, event AuditEvent) error {
	if err := s.audit.Record(ctx, event); err != nil {
		return classified(ErrAudit, string(event.Action), err)
	}
	return nil
}

func validateStorageDirectories(root, tempDir, stagedDir string) error {
	if err := validateDirectoryAndParents(root); err != nil {
		return err
	}
	if err := validateIntakeRootLayout(root); err != nil {
		return err
	}
	rootInfo, err := os.Lstat(root)
	if err != nil {
		return classified(ErrUnsafeStorage, "inspect private root", err)
	}
	if runtime.GOOS != "windows" && rootInfo.Mode().Perm() != 0700 {
		return fmt.Errorf("%w: private root mode is %04o, want 0700", ErrUnsafeStorage, rootInfo.Mode().Perm())
	}
	if err := validatePrivatePathOwner(root, true); err != nil {
		return err
	}
	for _, directory := range []string{tempDir, stagedDir} {
		if err := validatePlatformPath(directory); err != nil {
			return err
		}
		info, err := os.Lstat(directory)
		if err != nil {
			return classified(ErrUnsafeStorage, "inspect private directory", err)
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("%w: private path is not a real directory", ErrUnsafeStorage)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm() != 0700 {
			return fmt.Errorf("%w: private directory mode is %04o, want 0700", ErrUnsafeStorage, info.Mode().Perm())
		}
		if err := validatePrivatePathOwner(directory, true); err != nil {
			return err
		}
	}
	return nil
}

func prepareIntakeRoot(root string) error {
	entries, err := readBoundedRootEntries(root)
	if err != nil {
		return classified(ErrUnsafeStorage, "list private root", err)
	}
	markerPath := filepath.Join(root, rootMarkerName)
	markerPresent := false
	for _, entry := range entries {
		if entry.Name() == rootMarkerName {
			markerPresent = true
			break
		}
	}
	if !markerPresent {
		if len(entries) != 0 {
			return fmt.Errorf("%w: unmarked intake root is not empty", ErrUnsafeStorage)
		}
		marker, err := os.OpenFile(markerPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return classified(ErrUnsafeStorage, "create intake root marker", err)
		}
		if _, err := io.WriteString(marker, rootMarkerContents); err != nil {
			marker.Close()
			_ = os.Remove(markerPath)
			return classified(ErrUnsafeStorage, "write intake root marker", err)
		}
		if err := marker.Sync(); err != nil {
			marker.Close()
			_ = os.Remove(markerPath)
			return classified(ErrUnsafeStorage, "sync intake root marker", err)
		}
		if err := marker.Close(); err != nil {
			_ = os.Remove(markerPath)
			return classified(ErrUnsafeStorage, "close intake root marker", err)
		}
	}
	leasePath := filepath.Join(root, rootLeaseName)
	if _, err := os.Lstat(leasePath); errors.Is(err, os.ErrNotExist) {
		lease, createErr := os.OpenFile(leasePath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if createErr != nil {
			return classified(ErrUnsafeStorage, "create intake root lease file", createErr)
		}
		if syncErr := lease.Sync(); syncErr != nil {
			_ = lease.Close()
			_ = os.Remove(leasePath)
			return classified(ErrUnsafeStorage, "sync intake root lease file", syncErr)
		}
		if closeErr := lease.Close(); closeErr != nil {
			_ = os.Remove(leasePath)
			return classified(ErrUnsafeStorage, "close intake root lease file", closeErr)
		}
	} else if err != nil {
		return classified(ErrUnsafeStorage, "inspect intake root lease file", err)
	}
	return validateIntakeRootMarker(markerPath)
}

func validateIntakeRootLayout(root string) error {
	entries, err := readBoundedRootEntries(root)
	if err != nil {
		return classified(ErrUnsafeStorage, "list private root", err)
	}
	allowed := map[string]bool{rootMarkerName: true, rootLeaseName: true, TempDirectoryName: true, StagedDirectoryName: true}
	for _, entry := range entries {
		if !allowed[entry.Name()] {
			return fmt.Errorf("%w: unexplained intake root entry", ErrUnsafeStorage)
		}
	}
	if err := validateIntakeRootMarker(filepath.Join(root, rootMarkerName)); err != nil {
		return err
	}
	return validateIntakeRootLeaseFile(filepath.Join(root, rootLeaseName))
}

func readBoundedRootEntries(root string) ([]os.DirEntry, error) {
	directory, err := os.Open(root)
	if err != nil {
		return nil, classified(ErrUnsafeStorage, "open private root", err)
	}
	defer directory.Close()
	entries, err := directory.ReadDir(5)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, classified(ErrUnsafeStorage, "list private root", err)
	}
	if len(entries) > 4 {
		return nil, fmt.Errorf("%w: too many intake root entries", ErrUnsafeStorage)
	}
	if err == nil {
		more, nextErr := directory.ReadDir(1)
		if nextErr != nil && !errors.Is(nextErr, io.EOF) {
			return nil, classified(ErrUnsafeStorage, "list private root", nextErr)
		}
		if len(more) != 0 {
			return nil, fmt.Errorf("%w: too many intake root entries", ErrUnsafeStorage)
		}
	}
	return entries, nil
}

func validateIntakeRootLeaseFile(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return classified(ErrUnsafeStorage, "inspect intake root lease file", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() || info.Size() != 0 || (runtime.GOOS != "windows" && info.Mode().Perm() != 0600) {
		return fmt.Errorf("%w: invalid intake root lease file", ErrUnsafeStorage)
	}
	return validatePrivatePathOwner(path, false)
}

func validateIntakeRootMarker(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return classified(ErrUnsafeStorage, "inspect intake root marker", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() || info.Size() != int64(len(rootMarkerContents)) || (runtime.GOOS != "windows" && info.Mode().Perm() != 0600) {
		return fmt.Errorf("%w: invalid intake root marker", ErrUnsafeStorage)
	}
	if err := validatePrivatePathOwner(path, false); err != nil {
		return err
	}
	contents, err := os.ReadFile(path)
	if err != nil {
		return classified(ErrUnsafeStorage, "read intake root marker", err)
	}
	if string(contents) != rootMarkerContents {
		return fmt.Errorf("%w: invalid intake root marker", ErrUnsafeStorage)
	}
	return nil
}

func validateDirectoryAndParents(directory string) error {
	info, err := os.Lstat(directory)
	if err != nil {
		return classified(ErrUnsafeStorage, "inspect root", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("%w: root must be a real directory", ErrUnsafeStorage)
	}

	current := directory
	for {
		if err := validatePlatformPath(current); err != nil {
			return err
		}
		info, err := os.Lstat(current)
		if err != nil {
			return classified(ErrUnsafeStorage, "inspect storage parent", err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: symlink in storage path", ErrUnsafeStorage)
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		current = parent
	}
	return nil
}

func makePrivateDirectory(path string) error {
	created := false
	if err := os.Mkdir(path, 0700); err == nil {
		created = true
	} else if !errors.Is(err, os.ErrExist) {
		return classified(ErrUnsafeStorage, "create private directory", err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		return classified(ErrUnsafeStorage, "inspect private directory", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("%w: private path is not a real directory", ErrUnsafeStorage)
	}
	if created && runtime.GOOS != "windows" && info.Mode().Perm() != 0700 {
		if err := os.Chmod(path, 0700); err != nil {
			return classified(ErrUnsafeStorage, "make directory private", err)
		}
		info, err = os.Lstat(path)
		if err != nil {
			return classified(ErrUnsafeStorage, "inspect private directory", err)
		}
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0700 {
		return fmt.Errorf("%w: private directory mode is %04o, want 0700", ErrUnsafeStorage, info.Mode().Perm())
	}
	return nil
}

func probeStorageCapabilities(tempDir, stagedDir string) (err error) {
	sourcePath := filepath.Join(tempDir, probeSourceName)
	conflictPath := filepath.Join(stagedDir, probeConflictName)
	targetPath := filepath.Join(stagedDir, probeTargetName)
	sourceOwned, conflictOwned, targetOwned := false, false, false
	defer func() {
		for _, entry := range []struct {
			path  string
			owned bool
		}{{sourcePath, sourceOwned}, {conflictPath, conflictOwned}, {targetPath, targetOwned}} {
			if !entry.owned {
				continue
			}
			if removeErr := os.Remove(entry.path); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
				err = secondary(err, "remove capability probe", removeErr)
			}
		}
		for _, directory := range []string{tempDir, stagedDir} {
			if _, syncErr := syncStagedDirectory(directory); syncErr != nil {
				err = secondary(err, "sync capability probe cleanup", syncErr)
			}
		}
	}()

	const sourceID = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const conflictID = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	if sourceOwned, err = createCapabilityProbe(sourcePath, sourceID); err != nil {
		return err
	}
	if conflictOwned, err = createCapabilityProbe(conflictPath, conflictID); err != nil {
		return err
	}
	if renameErr := renameExclusive(sourcePath, conflictPath); renameErr == nil {
		sourceOwned = false
		return errors.New("exclusive rename replaced an existing target")
	} else if !isExclusiveRenameConflict(renameErr) {
		return fmt.Errorf("exclusive rename conflict check: %w", renameErr)
	}
	if err = verifyCapabilityProbe(sourcePath, sourceID); err != nil {
		return err
	}
	if err = verifyCapabilityProbe(conflictPath, conflictID); err != nil {
		return err
	}
	if err = os.Remove(conflictPath); err != nil {
		return err
	}
	conflictOwned = false
	if _, err = syncStagedDirectory(stagedDir); err != nil {
		return err
	}
	if err = renameExclusive(sourcePath, targetPath); err != nil {
		return fmt.Errorf("exclusive rename placement: %w", err)
	}
	sourceOwned, targetOwned = false, true
	if err = verifyCapabilityProbe(targetPath, sourceID); err != nil {
		return err
	}
	for _, directory := range []string{tempDir, stagedDir} {
		if _, err = syncStagedDirectory(directory); err != nil {
			return err
		}
	}
	if err = os.Remove(targetPath); err != nil {
		return err
	}
	targetOwned = false
	return nil
}

func createCapabilityProbe(path, artifactID string) (created bool, err error) {
	file, err := openExclusivePrivate(path)
	if err != nil {
		return false, err
	}
	created = true
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			err = secondary(err, "close capability probe", closeErr)
		}
	}()
	if err := bindPrivateArtifact(file, artifactID); err != nil {
		return true, err
	}
	if err := verifyPrivateRegularFile(file); err != nil {
		return true, err
	}
	if err := verifyPrivateArtifact(file, artifactID); err != nil {
		return true, err
	}
	if err := file.Sync(); err != nil {
		return true, err
	}
	return true, nil
}

func verifyCapabilityProbe(path, artifactID string) error {
	file, err := openPrivateForVerification(path)
	if err != nil {
		return err
	}
	defer file.Close()
	if err := verifyPrivateRegularFile(file); err != nil {
		return err
	}
	return verifyPrivateArtifact(file, artifactID)
}

func cleanupFreshIntakeRoot(root string) error {
	var cleanupErr error
	for _, path := range []string{
		filepath.Join(root, TempDirectoryName),
		filepath.Join(root, StagedDirectoryName),
		filepath.Join(root, rootLeaseName),
		filepath.Join(root, rootMarkerName),
	} {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			cleanupErr = secondary(cleanupErr, "remove fresh intake entry", err)
		}
	}
	if _, err := syncStagedDirectory(root); err != nil {
		cleanupErr = secondary(cleanupErr, "sync fresh intake cleanup", err)
	}
	return cleanupErr
}

func verifyPrivateRegularFile(file *os.File) error {
	info, err := file.Stat()
	if err != nil {
		return classified(ErrPayloadIO, "inspect temp file", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%w: temp file is not regular", ErrUnsafeStorage)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		return fmt.Errorf("%w: temp file mode is %04o, want 0600", ErrUnsafeStorage, info.Mode().Perm())
	}
	if err := validatePrivateFileOwner(file); err != nil {
		return err
	}
	return nil
}

func verifyPlacedFile(path, artifactID string, expectedSize int64, expectedChecksum string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return classified(ErrVerification, "inspect staged file", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return fmt.Errorf("%w: staged path is not a regular file", ErrVerification)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		return fmt.Errorf("%w: staged mode is %04o, want 0600", ErrVerification, info.Mode().Perm())
	}
	if err := validatePrivatePathOwner(path, false); err != nil {
		return err
	}
	if info.Size() != expectedSize {
		return fmt.Errorf("%w: staged size changed", ErrVerification)
	}

	file, err := openPrivateForVerification(path)
	if err != nil {
		return classified(ErrVerification, "open staged file", err)
	}
	if err := verifyPrivateRegularFile(file); err != nil {
		_ = file.Close()
		return err
	}
	if err := verifyPrivateArtifact(file, artifactID); err != nil {
		_ = file.Close()
		return err
	}
	openedInfo, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return classified(ErrVerification, "inspect opened staged file", err)
	}
	if !os.SameFile(info, openedInfo) {
		_ = file.Close()
		return fmt.Errorf("%w: staged file identity changed", ErrUnsafeStorage)
	}
	hasher := sha256.New()
	actualSize, copyErr := io.CopyBuffer(hasher, file, make([]byte, streamBuffer))
	if copyErr != nil {
		file.Close()
		return classified(ErrVerification, "read staged file", copyErr)
	}
	if actualSize != expectedSize || hex.EncodeToString(hasher.Sum(nil)) != expectedChecksum {
		file.Close()
		return fmt.Errorf("%w: staged checksum or size changed", ErrVerification)
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return classified(ErrVerification, "sync staged file", err)
	}
	if err := file.Close(); err != nil {
		return classified(ErrVerification, "close staged file", err)
	}
	return nil
}

func stableFailureReason(err error) string {
	for _, candidate := range []struct {
		target error
		code   string
	}{
		{ErrUnauthenticated, "unauthenticated"},
		{ErrTooManyConcurrent, "concurrency_limit"},
		{ErrCapacity, "capacity_limit"},
		{ErrFileTooLarge, "file_too_large"},
		{ErrExpectedSize, "expected_size_required"},
		{ErrSizeMismatch, "size_mismatch"},
		{ErrActiveContent, "active_content"},
		{ErrTypeMismatch, "type_mismatch"},
		{ErrUnsafeStorage, "unsafe_storage"},
		{ErrPlacement, "placement_failure"},
		{ErrVerification, "verification_failure"},
		{ErrPayloadIO, "payload_io"},
		{ErrStore, "store_failure"},
		{ErrInvalidRequest, "invalid_request"},
	} {
		if errors.Is(err, candidate.target) {
			return candidate.code
		}
	}
	return "request_failed"
}

func removeIfExists(path string) error {
	if path == "" {
		return nil
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func removePrivateEntry(path, directory, artifactID string, allowUnboundEmpty bool) error {
	if path == "" {
		return nil
	}
	if filepath.Dir(path) != directory {
		return fmt.Errorf("%w: cleanup path escaped private directory", ErrUnsafeStorage)
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		_, err = syncStagedDirectory(directory)
		return err
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm() != 0600) {
		return fmt.Errorf("%w: cleanup target is not a private regular file", ErrUnsafeStorage)
	}
	if err := validatePrivatePathOwner(path, false); err != nil {
		return err
	}
	file, err := openPrivateForVerification(path)
	if err != nil {
		return err
	}
	if err := verifyPrivateRegularFile(file); err != nil {
		_ = file.Close()
		return err
	}
	if artifactID != "" {
		if err := verifyPrivateArtifact(file, artifactID); err != nil {
			if !allowUnboundEmpty || !errors.Is(err, errArtifactIdentityMissing) || info.Size() != 0 {
				_ = file.Close()
				return err
			}
		}
	} else if !allowUnboundEmpty || info.Size() != 0 {
		_ = file.Close()
		return fmt.Errorf("%w: cleanup target has no verified artifact identity", ErrUnsafeStorage)
	} else if err := verifyPrivateArtifact(file, ""); !errors.Is(err, errArtifactIdentityMissing) {
		_ = file.Close()
		if err == nil {
			return fmt.Errorf("%w: cleanup target has an unexpected artifact identity", ErrUnsafeStorage)
		}
		return err
	}
	openedInfo, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return err
	}
	if !os.SameFile(info, openedInfo) {
		_ = file.Close()
		return fmt.Errorf("%w: cleanup target identity changed", ErrUnsafeStorage)
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		if err == nil {
			return fmt.Errorf("%w: cleanup target still exists", ErrUnsafeStorage)
		}
		return err
	}
	if _, err := syncStagedDirectory(directory); err != nil {
		return err
	}
	return nil
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(buffer []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(buffer)
}

type classifiedError struct {
	kind      error
	operation string
	cause     error
}

func classified(kind error, operation string, cause error) error {
	return &classifiedError{kind: kind, operation: operation, cause: cause}
}

func (e *classifiedError) Error() string {
	return fmt.Sprintf("%s: %s: %v", e.kind, e.operation, e.cause)
}

func (e *classifiedError) Unwrap() error {
	return e.cause
}

func (e *classifiedError) Is(target error) bool {
	return target == e.kind || errors.Is(e.cause, target)
}

func secondary(primary error, operation string, err error) error {
	if err == nil {
		return primary
	}
	return &compensationError{primary: primary, operation: operation, secondary: err}
}

type compensationError struct {
	primary   error
	operation string
	secondary error
}

func (e *compensationError) Error() string {
	return fmt.Sprintf("%v; compensation %s: %v", e.primary, e.operation, e.secondary)
}

func (e *compensationError) Unwrap() error {
	return e.primary
}

func (e *compensationError) Is(target error) bool {
	return errors.Is(e.primary, target) || errors.Is(e.secondary, target)
}

func (e *compensationError) As(target interface{}) bool {
	return errors.As(e.primary, target) || errors.As(e.secondary, target)
}
