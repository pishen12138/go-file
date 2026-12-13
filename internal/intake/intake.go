// Package intake provides a private, streaming upload intake service.
// It does not register routes or expose files for serving.
package intake

import (
	"bytes"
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
	"unicode"
	"unicode/utf8"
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
	maxFilenameLen = 1024
	maxTitleRunes  = 255
	maxDescRunes   = 4096
	maxTagIDs      = 100
)

var (
	ErrNilContext               = errors.New("intake: nil context")
	ErrUnauthenticated          = errors.New("intake: authenticated owner is required")
	ErrInvalidRequest           = errors.New("intake: invalid request")
	ErrExpectedSize             = errors.New("intake: expected size is required")
	ErrSizeMismatch             = errors.New("intake: payload size does not match expected size")
	ErrFileTooLarge             = errors.New("intake: file exceeds maximum size")
	ErrTooManyConcurrent        = errors.New("intake: upload concurrency limit reached")
	ErrCapacity                 = errors.New("intake: insufficient storage capacity")
	ErrQuotaExceeded            = errors.New("intake: storage quota exceeded")
	ErrActiveContent            = errors.New("intake: active content is not allowed")
	ErrTypeMismatch             = errors.New("intake: filename extension, MIME, and content do not match")
	ErrParserLimit              = errors.New("intake: parser resource limit exceeded")
	ErrUnsafeStorage            = errors.New("intake: unsafe storage path")
	ErrInvalidOptions           = errors.New("intake: invalid options")
	ErrKeyGeneration            = errors.New("intake: storage key generation failed")
	ErrKeyConflict              = errors.New("intake: storage key is already reserved")
	ErrReserveUnknown           = errors.New("intake: reservation outcome is unknown")
	ErrExpectArtifactUnknown    = errors.New("intake: artifact expectation outcome is unknown")
	ErrBindArtifactUnknown      = errors.New("intake: artifact binding outcome is unknown")
	ErrRestoreRebindUnknown     = errors.New("intake: restored artifact rebind outcome is unknown")
	ErrStore                    = errors.New("intake: store operation failed")
	ErrCommitAborted            = errors.New("intake: commit transaction was rolled back")
	ErrCommitUnknown            = errors.New("intake: commit outcome is unknown")
	ErrAudit                    = errors.New("intake: audit operation failed")
	ErrPayloadIO                = errors.New("intake: payload I/O failed")
	ErrPlacement                = errors.New("intake: file placement failed")
	ErrVerification             = errors.New("intake: staged file verification failed")
	errArtifactIdentityMissing  = errors.New("intake: artifact identity is missing")
	errArtifactIdentityInvalid  = errors.New("intake: artifact identity is invalid")
	errCleanupDurabilityPending = errors.New("intake: cleanup durability requires restart confirmation")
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

// Metadata is logical resource metadata carried through intake without
// depending on an authentication or content package. FolderID zero means the
// owner's root Folder. TagIDs is canonical when strictly increasing.
type Metadata struct {
	FolderID    int64
	Title       string
	Description string
	TagIDs      []int64
	Text        bool
	Image       *ImageMetadata
	Derivative  *DerivativeMetadata
}

// ImageMetadata records image validation performed by a trusted adapter over
// the complete source bytes. It is not accepted from public request parsing.
type ImageMetadata struct {
	DetectedMIME string
	Publish      bool
}

// DerivativeMetadata identifies an internal generated artifact. It is not
// accepted from public request parsing.
type DerivativeMetadata struct {
	ResourceID       int64
	Kind             string
	GeneratorVersion int64
	Width            int64
	Height           int64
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
	Metadata         Metadata
	Validate         func(context.Context, []byte) error
}

// Reservation is atomically persisted before payload bytes are read. Its
// generated StorageKey makes an interrupted intake discoverable and
// reconcilable without relying on the original filename.
type Reservation struct {
	StorageKey       string
	ArtifactID       string
	ArtifactIdentity string
	OwnerID          string
	Principal        Principal
	OriginalFilename string
	DeclaredMIME     string
	ExpectedSize     int64
	Metadata         Metadata
}

// Result describes a verified blob in the private staged directory.
// SHA256 is lowercase hexadecimal over the actual payload bytes.
type Result struct {
	ResourceID       int64
	StorageKey       string
	ArtifactIdentity string
	OwnerID          string
	Principal        Principal
	OriginalFilename string
	MIME             string
	Size             int64
	SHA256           string
	Durability       Durability
	Metadata         Metadata
}

// BlobDescriptor identifies a committed private blob without exposing its
// filesystem path.
type BlobDescriptor struct {
	StorageKey       string
	ArtifactID       string
	ArtifactIdentity string
	Size             int64
	SHA256           string
}

// VerifiedBlob is a fully verified private blob. Close releases the service
// activity lock retained for the lifetime of the read.
type VerifiedBlob interface {
	Read([]byte) (int, error)
	Close() error
	Size() int64
}

// Failure describes an idempotent failed-state transition.
type Failure struct {
	StorageKey       string
	OwnerID          string
	Principal        Principal
	Reason           string
	ArtifactExpected bool
	ArtifactIdentity string
	CleanupPending   bool
	Metadata         Metadata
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
	ArtifactExpected bool
	ArtifactIdentity string
	CleanupPending   bool
	Metadata         Metadata
}

// ArtifactBinding durably associates an expected artifact with the native
// filesystem identity captured from its retained handle.
type ArtifactBinding struct {
	StorageKey string
	ArtifactID string
	Identity   string
}

// RestoreArtifactRecord is authoritative committed metadata used only by the
// offline restore reconciler. PriorIdentity is the native identity captured
// before backup; ordinary startup never replaces it.
type RestoreArtifactRecord struct {
	ResourceID    int64
	Derivative    bool
	OwnerID       int64
	StorageKey    string
	ArtifactID    string
	PriorIdentity string
	Size          int64
	SHA256        string
}

// RestoreArtifactBinding compare-and-swaps one verified restored artifact to
// the native identity captured from its retained post-restore file handle.
type RestoreArtifactBinding struct {
	RestoreArtifactRecord
	NewIdentity    string
	MarkerRestored bool
	PrepareEventID int64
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
// CommitWithAudit must atomically consume that reservation, record Result,
// create its resource, and persist the supplied audit event in one transaction.
// It returns the resource ID whenever known and an error matching
// ErrCommitAborted only when rollback is certain; all other errors are treated
// as unknown outcomes. Fail atomically marks a reservation failed, releases it,
// and persists its audit event, and must be idempotent.
//
// ExpectArtifact durably records that file creation may be attempted and must
// complete before the first creating filesystem operation. A Reserve error
// other than ErrReserveUnknown, and an ExpectArtifact error other than
// ErrExpectArtifactUnknown, must have no side effects.
// ErrKeyConflict asks the service to generate another key. ConfirmCommit is
// read-only and may only confirm a commit performed by CommitWithAudit.
// RollbackRecovery resolves process-death artifacts without committing them.
type Store interface {
	Reserve(context.Context, Reservation, AuditEvent) error
	ExpectArtifact(context.Context, Reservation) error
	BindArtifact(context.Context, ArtifactBinding) error
	CommitWithAudit(context.Context, Result, AuditEvent) (int64, error)
	Fail(context.Context, Failure, AuditEvent) error
	ListRecovery(context.Context, RecoveryQuery) ([]RecoveryRecord, error)
	LookupRecovery(context.Context, string) (RecoveryRecord, bool, error)
	ConfirmCommit(context.Context, Result) error
	RollbackRecovery(context.Context, RecoveryRecord) error
}

// RestoreStore extends Store with the narrow metadata operations needed by an
// offline, operator-invoked restore. Implementations must list every committed
// artifact, reject descriptor drift, and update identities with an exact
// prior-value compare-and-swap.
type RestoreStore interface {
	Store
	ListRestoreArtifacts(context.Context, string) ([]RestoreArtifactRecord, error)
	LookupRestoreArtifact(context.Context, string) (RestoreArtifactRecord, bool, error)
	PrepareRestoreArtifact(context.Context, RestoreArtifactBinding) (RestoreArtifactBinding, bool, error)
	CommitRestoreArtifact(context.Context, RestoreArtifactBinding) error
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

	activityMu            sync.RWMutex
	lifecycleMu           sync.Mutex
	transitionMu          sync.Mutex
	uploadStarted         bool
	unavailable           atomic.Bool
	keyMu                 sync.Mutex
	ownersMu              sync.Mutex
	owners                map[string]int
	capacityMu            sync.Mutex
	pending               uint64
	pendingFiles          uint64
	lease                 *os.File
	rootStorage           *privateDirectory
	tempStorage           *privateDirectory
	stagedStorage         *privateDirectory
	payloadWriter         func(io.Writer) io.Writer
	syncArtifact          func(*os.File) error
	syncPayload           func(*os.File) error
	beforePlacement       func()
	beforeCommit          func()
	beforeRecoveryRemoval func()
	closeOnce             sync.Once
	closeErr              error
}

// New creates a private intake rooted at root. Root must already be an empty
// private directory or contain this package's marker and allowlisted layout;
// neither it nor any parent may be a symlink. Private temp and staged
// directories are created with mode 0700 on POSIX and a protected service-only
// DACL on Windows. A rename probe verifies same-filesystem placement.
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
	rootStorage, err := openPrivateRoot(absRoot)
	if err != nil {
		return nil, classified(ErrUnsafeStorage, "retain intake root before protection", err)
	}
	keepRoot := false
	defer func() {
		if !keepRoot {
			_ = rootStorage.Close()
		}
	}()
	if err := securePrivateDirectory(rootStorage.file); err != nil {
		return nil, err
	}
	if err := rootStorage.VerifyPath(); err != nil {
		return nil, classified(ErrUnsafeStorage, "verify protected intake root", err)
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
		_ = rootStorage.Close()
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
	tempStorage, err := openPrivateDirectory(rootStorage.file, tempDir, TempDirectoryName)
	if err != nil {
		return nil, classified(ErrUnsafeStorage, "retain temp directory", err)
	}
	defer func() {
		if !keepLease {
			_ = tempStorage.Close()
		}
	}()
	stagedStorage, err := openPrivateDirectory(rootStorage.file, stagedDir, StagedDirectoryName)
	if err != nil {
		return nil, classified(ErrUnsafeStorage, "retain staged directory", err)
	}
	defer func() {
		if !keepLease {
			_ = stagedStorage.Close()
		}
	}()
	if err := validatePlacementDirectoryHandles(tempStorage, stagedStorage); err != nil {
		return nil, err
	}
	if err := probeStorageCapabilities(tempStorage, stagedStorage); err != nil {
		return nil, classified(ErrUnsafeStorage, "probe storage capabilities", err)
	}

	service := &Service{
		root:                  absRoot,
		tempDir:               tempDir,
		stagedDir:             stagedDir,
		store:                 store,
		capacity:              capacity,
		audit:                 audit,
		keyReader:             keyReader,
		maxFileSize:           options.MaxFileSize,
		ownerMax:              options.MaxConcurrentPerOwner,
		globalSlots:           make(chan struct{}, options.MaxConcurrentUploads),
		owners:                make(map[string]int),
		lease:                 lease,
		rootStorage:           rootStorage,
		tempStorage:           tempStorage,
		stagedStorage:         stagedStorage,
		payloadWriter:         func(writer io.Writer) io.Writer { return writer },
		syncArtifact:          syncVerifiedPrivateFile,
		syncPayload:           func(file *os.File) error { return file.Sync() },
		beforePlacement:       func() {},
		beforeCommit:          func() {},
		beforeRecoveryRemoval: func() {},
	}
	keepLease = true
	keepRoot = true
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
	metadata, err := normalizeMetadata(request.Metadata)
	if err != nil {
		return Result{}, s.reject(ctx, request, err)
	}
	request.Metadata = metadata

	declaredMIME, err := normalizeDeclaredMIME(request.DeclaredMIME)
	if err != nil {
		return Result{}, s.reject(ctx, request, err)
	}
	request.DeclaredMIME = declaredMIME
	if request.Metadata.Text && expected > 1<<20 {
		return Result{}, s.reject(ctx, request, ErrFileTooLarge)
	}
	if request.Metadata.Text && declaredMIME != "text/plain" {
		return Result{}, s.reject(ctx, request, ErrInvalidRequest)
	}
	if request.Metadata.Image != nil && request.Metadata.Image.DetectedMIME != declaredMIME {
		return Result{}, s.reject(ctx, request, ErrTypeMismatch)
	}
	if request.Metadata.Image != nil && request.Validate == nil {
		return Result{}, s.reject(ctx, request, fmt.Errorf("%w: image validator is required", ErrInvalidRequest))
	}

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
		tempName := reservation.StorageKey + ".upload"
		stagedName := reservation.StorageKey

		var tempFile *os.File
		var preparationErr error
		artifactExpected := false
		func() {
			s.transitionMu.Lock()
			defer s.transitionMu.Unlock()
			if s.unavailable.Load() {
				preparationErr = s.unavailableError()
				return
			}
			if err := s.validateStorage(); err != nil {
				s.unavailable.Store(true)
				preparationErr = err
				return
			}
			if err := s.callStoreLocked(func() error { return s.store.ExpectArtifact(ctx, cloneReservation(reservation)) }); err != nil {
				preparationErr = classified(ErrStore, "persist artifact expectation", err)
				if errors.Is(err, ErrExpectArtifactUnknown) {
					s.unavailable.Store(true)
					artifactExpected = true
				}
				return
			}
			artifactExpected = true
			tempFile, preparationErr = s.tempStorage.OpenExclusive(tempName)
			if preparationErr != nil {
				s.unavailable.Store(true)
				preparationErr = classified(ErrPayloadIO, "create exclusive temp file", preparationErr)
			}
		}()
		if preparationErr != nil {
			if artifactExpected {
				return Result{}, preparationErr
			}
			return Result{}, s.failWithoutCleanup(reservation, preparationErr)
		}
		closed := false
		var tempGuard *privateArtifactGuard
		closeTemp := func() error {
			if closed {
				return nil
			}
			closed = true
			return closeVerifiedPrivateFile(tempFile, tempGuard)
		}
		defer closeTemp()

		tempGuard, err = bindAndRetainPrivateArtifact(tempFile, reservation.ArtifactID)
		if err != nil {
			return Result{}, s.compensateCreatedUnbound(reservation, tempName, tempFile, closeTemp, classified(ErrUnsafeStorage, "bind temp artifact ownership", err))
		}
		if err := tempFile.Chmod(0600); err != nil {
			return Result{}, s.compensateAfterClose(reservation, tempName, "", closeTemp, classified(ErrPayloadIO, "set temp mode", err))
		}
		if err := verifyPrivateRegularFile(tempFile); err != nil {
			return Result{}, s.compensateAfterClose(reservation, tempName, "", closeTemp, err)
		}
		identity, err := capturePrivateFileIdentity(tempFile)
		if err != nil {
			s.unavailable.Store(true)
			return Result{}, classified(ErrUnsafeStorage, "capture temp artifact identity", err)
		}
		reservation.ArtifactIdentity = identity.String()
		if err := s.syncArtifact(tempFile); err != nil {
			return Result{}, s.compensateUnpersistedBindingAfterClose(reservation, tempName, closeTemp, classified(ErrPayloadIO, "sync artifact binding", err))
		}
		bindErr := s.withTransition(func() error {
			return s.store.BindArtifact(ctx, ArtifactBinding{StorageKey: reservation.StorageKey, ArtifactID: reservation.ArtifactID, Identity: reservation.ArtifactIdentity})
		})
		if bindErr != nil {
			s.unavailable.Store(true)
			return Result{}, classified(ErrStore, "persist artifact identity", bindErr)
		}
		if err := lockPrivatePayload(tempFile); err != nil {
			return Result{}, s.compensateAfterClose(reservation, tempName, "", closeTemp, classified(ErrUnsafeStorage, "lock temp artifact", err))
		}

		input := io.LimitReader(contextReader{ctx: ctx, reader: request.Payload}, expected+1)
		hasher := sha256.New()
		validator := byteValidator{}
		writers := []io.Writer{s.payloadWriter(tempFile), hasher, validator}
		var validationBytes bytes.Buffer
		if request.Validate != nil || request.Metadata.Text {
			writers = append(writers, &validationBytes)
		}
		limited := &io.LimitedReader{R: input, N: expected + 1}
		var written int64
		copyErr := func() error {
			var err error
			written, err = io.CopyBuffer(io.MultiWriter(writers...), limited, make([]byte, streamBuffer))
			if err != nil {
				return err
			}
			return validator.Finalize()
		}()
		if copyErr != nil {
			if errors.Is(copyErr, ErrActiveContent) || errors.Is(copyErr, ErrTypeMismatch) || errors.Is(copyErr, ErrParserLimit) || errors.Is(copyErr, ErrInvalidRequest) || errors.Is(copyErr, ErrSizeMismatch) || errors.Is(copyErr, ErrFileTooLarge) {
				return Result{}, s.compensateAfterClose(reservation, tempName, "", closeTemp, copyErr)
			}
			return Result{}, s.compensateAfterClose(reservation, tempName, "", closeTemp, classified(ErrPayloadIO, "stream payload", copyErr))
		}
		if written != expected {
			sizeErr := ErrSizeMismatch
			if written > s.maxFileSize {
				sizeErr = ErrFileTooLarge
			}
			return Result{}, s.compensateAfterClose(reservation, tempName, "", closeTemp, sizeErr)
		}
		if request.Validate != nil {
			if err := request.Validate(ctx, validationBytes.Bytes()); err != nil {
				return Result{}, s.compensateAfterClose(reservation, tempName, "", closeTemp, err)
			}
		}
		if request.Metadata.Text && (!utf8.Valid(validationBytes.Bytes()) || bytes.IndexByte(validationBytes.Bytes(), 0) >= 0) {
			return Result{}, s.compensateAfterClose(reservation, tempName, "", closeTemp, ErrTypeMismatch)
		}
		if err := s.syncPayload(tempFile); err != nil {
			return Result{}, s.compensateAfterClose(reservation, tempName, "", closeTemp, classified(ErrPayloadIO, "sync temp file", err))
		}
		checksum := hex.EncodeToString(hasher.Sum(nil))
		s.transitionMu.Lock()
		if s.unavailable.Load() {
			s.transitionMu.Unlock()
			return Result{}, s.compensateAfterClose(reservation, tempName, "", closeTemp, s.unavailableError())
		}
		if err := s.validateStorage(); err != nil {
			s.unavailable.Store(true)
			s.transitionMu.Unlock()
			return Result{}, s.compensateAfterClose(reservation, tempName, "", closeTemp, err)
		}
		s.beforePlacement()
		if err := renameRetainedExclusive(tempFile, s.tempStorage, tempName, s.stagedStorage, stagedName); err != nil {
			s.unavailable.Store(true)
			s.transitionMu.Unlock()
			primary := classified(ErrPlacement, "atomic rename", err)
			if closeErr := closeTemp(); closeErr != nil {
				primary = secondary(primary, "close temp file after placement conflict", closeErr)
			}
			return Result{}, s.preservePlacementConflict(reservation, tempName, primary)
		}

		stagedFile, stagedGuard := tempFile, tempGuard
		closed = true
		if err := verifyOpenedPlacedFile(context.Background(), stagedFile, stagedGuard, reservation.ArtifactID, reservation.ArtifactIdentity, expected, checksum); err != nil {
			s.unavailable.Store(true)
			s.transitionMu.Unlock()
			_ = closeVerifiedPrivateFile(stagedFile, stagedGuard)
			return Result{}, s.compensate(reservation, tempName, stagedName, err)
		}
		if err := verifyPrivateEntryIdentity(s.stagedStorage, stagedName, stagedFile); err != nil {
			s.unavailable.Store(true)
			s.transitionMu.Unlock()
			_ = closeVerifiedPrivateFile(stagedFile, stagedGuard)
			return Result{}, s.compensate(reservation, tempName, stagedName, err)
		}
		stagedState, err := capturePrivateFileState(stagedFile)
		if err != nil {
			_ = closeVerifiedPrivateFile(stagedFile, stagedGuard)
			s.unavailable.Store(true)
			s.transitionMu.Unlock()
			return Result{}, s.compensate(reservation, tempName, stagedName, classified(ErrVerification, "capture staged file state", err))
		}
		stagedClosed := false
		closeStaged := func() error {
			if stagedClosed {
				return nil
			}
			stagedClosed = true
			return closeVerifiedPrivateFile(stagedFile, stagedGuard)
		}
		defer closeStaged()
		durability, err := s.stagedStorage.Sync()
		if err != nil {
			_ = closeStaged()
			s.unavailable.Store(true)
			s.transitionMu.Unlock()
			return Result{}, s.compensate(reservation, tempName, stagedName, classified(ErrPlacement, "sync staged directory", err))
		}
		if _, err := s.tempStorage.Sync(); err != nil {
			_ = closeStaged()
			s.unavailable.Store(true)
			s.transitionMu.Unlock()
			return Result{}, s.compensate(reservation, tempName, stagedName, classified(ErrPlacement, "sync temp directory after placement", err))
		}
		if err := s.validateStorage(); err != nil {
			_ = closeStaged()
			s.unavailable.Store(true)
			s.transitionMu.Unlock()
			return Result{}, s.compensate(reservation, tempName, stagedName, err)
		}
		s.transitionMu.Unlock()

		result := Result{
			StorageKey:       reservation.StorageKey,
			ArtifactIdentity: reservation.ArtifactIdentity,
			OwnerID:          ownerID,
			Principal:        request.Principal,
			OriginalFilename: request.OriginalFilename,
			MIME:             declaredMIME,
			Size:             expected,
			SHA256:           checksum,
			Durability:       durability,
			Metadata:         cloneMetadata(reservation.Metadata),
		}
		commitEvent := AuditEvent{
			Action: AuditCommitted, OwnerID: result.OwnerID,
			Principal: result.Principal, StorageKey: result.StorageKey,
			Size: result.Size, SHA256: result.SHA256,
		}
		var postCommitErr error
		storeCalled := false
		commitErr := s.withTransition(func() error {
			if s.unavailable.Load() {
				return s.unavailableError()
			}
			s.beforeCommit()
			if err := s.validateStorage(); err != nil {
				s.unavailable.Store(true)
				return err
			}
			if err := verifyPrivateEntryIdentity(s.stagedStorage, stagedName, stagedFile); err != nil {
				s.unavailable.Store(true)
				return classified(ErrUnsafeStorage, "verify staged identity before commit", err)
			}
			if err := verifyRetainedPrivateArtifact(stagedFile, stagedGuard, reservation.ArtifactID); err != nil {
				s.unavailable.Store(true)
				return classified(ErrUnsafeStorage, "verify staged artifact before commit", err)
			}
			if err := verifyPrivateFileState(stagedFile, stagedState); err != nil {
				s.unavailable.Store(true)
				return err
			}
			storeCalled = true
			resourceID, storeErr := s.store.CommitWithAudit(ctx, cloneResult(result), commitEvent)
			if resourceID > 0 {
				result.ResourceID = resourceID
			}
			if errors.Is(storeErr, ErrCommitAborted) {
				return storeErr
			}
			if err := s.validateStorage(); err != nil {
				postCommitErr = err
			} else if err := verifyPrivateEntryIdentity(s.stagedStorage, stagedName, stagedFile); err != nil {
				postCommitErr = classified(ErrUnsafeStorage, "verify staged identity after commit", err)
			} else if err := verifyRetainedPrivateArtifact(stagedFile, stagedGuard, reservation.ArtifactID); err != nil {
				postCommitErr = classified(ErrUnsafeStorage, "verify staged artifact after commit", err)
			} else if err := verifyPrivateFileContent(context.Background(), stagedFile, expected, checksum); err != nil {
				postCommitErr = err
			} else if err := verifyPrivateFileState(stagedFile, stagedState); err != nil {
				postCommitErr = err
			}
			if postCommitErr != nil {
				s.unavailable.Store(true)
			}
			return storeErr
		})
		if commitErr != nil {
			err := commitErr
			if !storeCalled {
				if closeErr := closeStaged(); closeErr != nil {
					err = secondary(err, "close verified staged file", closeErr)
				}
				return Result{}, s.compensate(reservation, tempName, stagedName, err)
			}
			if errors.Is(err, ErrCommitAborted) {
				if closeErr := closeStaged(); closeErr != nil {
					err = secondary(err, "close verified staged file", closeErr)
				}
				primary := classified(ErrStore, "commit transaction rolled back", err)
				return Result{}, s.compensate(reservation, tempName, stagedName, primary)
			}
			recoveryCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			recoveryErr := s.withTransition(func() error {
				if err := s.store.ConfirmCommit(recoveryCtx, cloneResult(result)); err != nil {
					return err
				}
				if err := s.validateStorage(); err != nil {
					return err
				}
				if err := verifyPrivateEntryIdentity(s.stagedStorage, stagedName, stagedFile); err != nil {
					return classified(ErrUnsafeStorage, "verify staged identity after commit confirmation", err)
				}
				if err := verifyRetainedPrivateArtifact(stagedFile, stagedGuard, reservation.ArtifactID); err != nil {
					return classified(ErrUnsafeStorage, "verify staged artifact after commit confirmation", err)
				}
				if err := verifyPrivateFileContent(context.Background(), stagedFile, expected, checksum); err != nil {
					return err
				}
				return verifyPrivateFileState(stagedFile, stagedState)
			})
			if recoveryErr == nil {
				if closeErr := closeStaged(); closeErr != nil {
					return result, &CommitUnknownError{Result: cloneResult(result), Cause: classified(ErrVerification, "close confirmed staged file", closeErr)}
				}
				if postCommitErr != nil {
					return result, &CommitUnknownError{Result: cloneResult(result), Cause: postCommitErr}
				}
				return result, nil
			}
			if postCommitErr != nil {
				err = secondary(err, "verify staged file after uncertain commit", postCommitErr)
			}
			if recoveryErr != nil {
				err = secondary(err, "confirm commit and staged integrity", recoveryErr)
			}
			if closeErr := closeStaged(); closeErr != nil {
				err = secondary(err, "close uncertain staged file", closeErr)
			}
			s.transitionMu.Lock()
			s.unavailable.Store(true)
			s.transitionMu.Unlock()
			return result, &CommitUnknownError{Result: cloneResult(result), Cause: err}
		}
		if result.ResourceID <= 0 {
			s.unavailable.Store(true)
			return result, &CommitUnknownError{Result: cloneResult(result), Cause: fmt.Errorf("%w: commit returned no resource ID", ErrStore)}
		}
		if postCommitErr != nil {
			if closeErr := closeStaged(); closeErr != nil {
				postCommitErr = secondary(postCommitErr, "close changed staged file", closeErr)
			}
			return result, &CommitUnknownError{Result: cloneResult(result), Cause: postCommitErr}
		}
		if err := closeStaged(); err != nil {
			s.unavailable.Store(true)
			return result, &CommitUnknownError{Result: cloneResult(result), Cause: classified(ErrVerification, "close verified staged file after commit", err)}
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
		return s.reconcile(ctx, RecoveryQuery{IncludeStaged: true}, false)
	})
}

// ReconcileRestoreRecovery rolls back interrupted reservations before an
// operator restore interval is opened. Committed staged artifacts are only
// inventoried here because restore preflight must authenticate their copied
// bytes and bind their new native identities.
func (s *Service) ReconcileRestoreRecovery(ctx context.Context) error {
	s.activityMu.Lock()
	defer s.activityMu.Unlock()
	if s.lease == nil {
		return fmt.Errorf("%w: service is closed", ErrUnsafeStorage)
	}
	s.lifecycleMu.Lock()
	uploadStarted := s.uploadStarted
	s.lifecycleMu.Unlock()
	if uploadStarted {
		return fmt.Errorf("%w: restore recovery cannot run after upload activity", ErrInvalidRequest)
	}
	return s.withTransition(func() error {
		if s.unavailable.Load() {
			return s.unavailableError()
		}
		return s.reconcile(ctx, RecoveryQuery{}, true)
	})
}

// RebindRestoredArtifacts verifies a complete restored artifact inventory and
// explicitly rebinds copied files to their new native identities. It is an
// offline operator operation: it must run with the same exclusive database and
// intake leases as startup, before a listener exists. Normal startup never
// invokes this method or adopts a changed identity.
func (s *Service) RebindRestoredArtifacts(ctx context.Context, store RestoreStore) error {
	if s == nil || store == nil {
		return fmt.Errorf("%w: restore store and service are required", ErrInvalidOptions)
	}
	s.activityMu.Lock()
	defer s.activityMu.Unlock()
	if s.lease == nil {
		return fmt.Errorf("%w: service is closed", ErrUnsafeStorage)
	}
	s.lifecycleMu.Lock()
	uploadStarted := s.uploadStarted
	s.lifecycleMu.Unlock()
	if uploadStarted {
		return fmt.Errorf("%w: restore rebind cannot run after upload activity", ErrInvalidRequest)
	}
	// BeginRestore invalidates the recovery capability used to construct this
	// offline service. All subsequent reconciliation uses the restore-bound
	// capability supplied here.
	s.store = store
	return s.withTransition(func() error {
		if s.unavailable.Load() {
			return s.unavailableError()
		}
		if ctx == nil {
			return ErrNilContext
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := s.preflightRestoredArtifacts(ctx, store, true); err != nil {
			return err
		}
		if err := s.rebindRestoredArtifacts(ctx, store); err != nil {
			return err
		}
		interrupted, err := store.ListRecovery(ctx, RecoveryQuery{})
		if err != nil {
			return classified(ErrStore, "verify restored recovery state", err)
		}
		if len(interrupted) != 0 {
			return fmt.Errorf("%w: interrupted recovery state appeared during restore", ErrStore)
		}
		// Re-run the ordinary reconciler after every rebind. This proves that
		// the resulting state satisfies the exact invariants used by startup.
		return s.reconcile(ctx, RecoveryQuery{IncludeStaged: true}, false)
	})
}

func (s *Service) preflightRestoredArtifacts(ctx context.Context, store RestoreStore, allowMissingMarker bool) error {
	if err := s.validateStorage(); err != nil {
		return err
	}
	after := ""
	for {
		records, err := store.ListRestoreArtifacts(ctx, after)
		if err != nil {
			return classified(ErrStore, "list restored artifacts", err)
		}
		for _, record := range records {
			if err := validateRestoreArtifactRecord(record); err != nil {
				return err
			}
			if err := s.inspectRestoredArtifact(ctx, record, allowMissingMarker); err != nil {
				return err
			}
		}
		if len(records) < RecoveryBatchSize {
			break
		}
		after = records[len(records)-1].StorageKey
	}
	if err := s.inspectRestoredStagedEntries(ctx, store); err != nil {
		return err
	}
	if err := cleanTempEntries(s.tempStorage); err != nil {
		return err
	}
	return s.validateStorage()
}

func (s *Service) inspectRestoredStagedEntries(ctx context.Context, store RestoreStore) error {
	directory, err := s.stagedStorage.OpenReader()
	if err != nil {
		return classified(ErrUnsafeStorage, "open restored staged directory", err)
	}
	defer directory.Close()
	for {
		entries, readErr := directory.ReadDir(RecoveryBatchSize)
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return classified(ErrUnsafeStorage, "list restored staged directory", readErr)
		}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !validArtifactKey(entry.Name()) {
				return fmt.Errorf("%w: unexplained restored staged entry", ErrUnsafeStorage)
			}
			record, found, lookupErr := store.LookupRestoreArtifact(ctx, entry.Name())
			if lookupErr != nil {
				return classified(ErrStore, "lookup restored staged artifact", lookupErr)
			}
			if !found || record.StorageKey != entry.Name() {
				return fmt.Errorf("%w: unexplained restored staged entry", ErrUnsafeStorage)
			}
			if err := validateRestoreArtifactRecord(record); err != nil {
				return err
			}
		}
		if errors.Is(readErr, io.EOF) {
			return nil
		}
	}
}

func (s *Service) inspectRestoredArtifact(ctx context.Context, record RestoreArtifactRecord, allowMissingMarker bool) (err error) {
	file, err := s.stagedStorage.OpenForVerification(record.StorageKey)
	if err != nil {
		return classified(ErrVerification, "open restored staged artifact", err)
	}
	defer func() { err = appendCloseError(err, "close restored staged artifact", file.Close()) }()
	if err := verifyPrivateRegularFile(file); err != nil {
		return err
	}
	state, err := capturePrivateFileState(file)
	if err != nil {
		return classified(ErrVerification, "capture restored staged state", err)
	}
	markerErr := verifyPrivateArtifact(file, record.ArtifactID)
	if markerErr != nil && (!allowMissingMarker || !errors.Is(markerErr, errArtifactIdentityMissing)) {
		return markerErr
	}
	if err := verifyRestoredArtifactBytes(ctx, file, record.Size, record.SHA256); err != nil {
		return err
	}
	if err := verifyPrivateFileState(file, state); err != nil {
		return err
	}
	return verifyPrivateEntryIdentity(s.stagedStorage, record.StorageKey, file)
}

func (s *Service) rebindRestoredArtifacts(ctx context.Context, store RestoreStore) error {
	after := ""
	for {
		records, err := store.ListRestoreArtifacts(ctx, after)
		if err != nil {
			return classified(ErrStore, "list restored artifacts for rebind", err)
		}
		for _, record := range records {
			if err := validateRestoreArtifactRecord(record); err != nil {
				return err
			}
			if err := s.rebindRestoredArtifact(ctx, store, record); err != nil {
				return err
			}
		}
		if len(records) < RecoveryBatchSize {
			return nil
		}
		after = records[len(records)-1].StorageKey
	}
}

func (s *Service) rebindRestoredArtifact(ctx context.Context, store RestoreStore, record RestoreArtifactRecord) (err error) {
	file, err := s.stagedStorage.OpenForVerification(record.StorageKey)
	if err != nil {
		return classified(ErrVerification, "open restored artifact for rebind", err)
	}
	var guard *privateArtifactGuard
	defer func() {
		err = appendCloseError(err, "close rebound staged artifact", closeVerifiedPrivateFile(file, guard))
	}()
	if err := verifyPrivateRegularFile(file); err != nil {
		return err
	}
	initialState, err := capturePrivateFileState(file)
	if err != nil {
		return classified(ErrVerification, "capture restored artifact state", err)
	}
	markerErr := verifyPrivateArtifact(file, record.ArtifactID)
	markerMissing := errors.Is(markerErr, errArtifactIdentityMissing)
	if markerErr != nil && !markerMissing {
		return markerErr
	}
	if err := verifyRestoredArtifactBytes(ctx, file, record.Size, record.SHA256); err != nil {
		return err
	}
	if err := verifyPrivateFileState(file, initialState); err != nil {
		return err
	}
	if err := verifyPrivateEntryIdentity(s.stagedStorage, record.StorageKey, file); err != nil {
		return err
	}
	identity, err := capturePrivateFileIdentity(file)
	if err != nil {
		return classified(ErrVerification, "capture proposed restored identity", err)
	}
	binding, needed, err := store.PrepareRestoreArtifact(ctx, RestoreArtifactBinding{
		RestoreArtifactRecord: record,
		NewIdentity:           identity.String(),
		MarkerRestored:        markerMissing,
	})
	if err != nil {
		return classified(ErrStore, "prepare restored artifact rebind", err)
	}
	if !needed {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := verifyPrivateFileState(file, initialState); err != nil {
		return err
	}
	if err := verifyPrivateEntryIdentity(s.stagedStorage, record.StorageKey, file); err != nil {
		return err
	}
	if binding.MarkerRestored && markerMissing {
		guard, err = createAndRetainPrivateArtifact(file, record.ArtifactID)
	} else {
		guard, err = retainPrivateArtifact(file, record.ArtifactID)
	}
	if err != nil {
		return err
	}
	if err := syncVerifiedPrivateFile(file); err != nil {
		return classified(ErrVerification, "sync restored artifact marker", err)
	}
	identity, err = capturePrivateFileIdentity(file)
	if err != nil {
		return classified(ErrVerification, "capture rebound artifact identity", err)
	}
	newIdentity := identity.String()
	stableState, err := capturePrivateFileState(file)
	if err != nil {
		return classified(ErrVerification, "capture rebound artifact state", err)
	}
	if err := verifyOpenedPlacedFile(context.Background(), file, guard, record.ArtifactID, newIdentity, record.Size, record.SHA256); err != nil {
		return err
	}
	if err := verifyPrivateFileState(file, stableState); err != nil {
		return err
	}
	if err := verifyPrivateEntryIdentity(s.stagedStorage, record.StorageKey, file); err != nil {
		return err
	}
	if binding.NewIdentity != newIdentity {
		return fmt.Errorf("%w: restored native identity changed after prepare", ErrUnsafeStorage)
	}
	if err := store.CommitRestoreArtifact(ctx, binding); err != nil {
		return classified(ErrStore, "commit restored artifact identity", err)
	}
	if err := verifyRetainedPrivateArtifact(file, guard, record.ArtifactID); err != nil {
		return err
	}
	if err := verifyPrivateFileState(file, stableState); err != nil {
		return err
	}
	return verifyPrivateEntryIdentity(s.stagedStorage, record.StorageKey, file)
}

func verifyRestoredArtifactBytes(ctx context.Context, file *os.File, expectedSize int64, expectedChecksum string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := file.Stat()
	if err != nil {
		return classified(ErrVerification, "inspect restored staged artifact", err)
	}
	if info.Size() != expectedSize {
		return fmt.Errorf("%w: restored staged size changed", ErrVerification)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return classified(ErrVerification, "rewind restored staged artifact", err)
	}
	hasher := sha256.New()
	actualSize, err := io.CopyBuffer(hasher, contextReader{ctx: ctx, reader: file}, make([]byte, streamBuffer))
	if err != nil {
		return classified(ErrVerification, "read restored staged artifact", err)
	}
	if actualSize != expectedSize || hex.EncodeToString(hasher.Sum(nil)) != expectedChecksum {
		return fmt.Errorf("%w: restored staged checksum or size changed", ErrVerification)
	}
	return nil
}

func validateRestoreArtifactRecord(record RestoreArtifactRecord) error {
	checksum, checksumErr := hex.DecodeString(record.SHA256)
	if record.ResourceID <= 0 || record.OwnerID <= 0 || !validArtifactKey(record.StorageKey) || !validArtifactKey(record.ArtifactID) || record.StorageKey == record.ArtifactID ||
		record.Size < 0 || checksumErr != nil || len(checksum) != sha256.Size || strings.ToLower(record.SHA256) != record.SHA256 {
		return fmt.Errorf("%w: invalid restored artifact metadata", ErrStore)
	}
	if record.PriorIdentity != "" {
		if err := validatePrivateFileIdentity(record.PriorIdentity); err != nil {
			return err
		}
	}
	return nil
}

func validArtifactKey(value string) bool {
	if len(value) != keyBytes*2 || strings.ToLower(value) != value {
		return false
	}
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == keyBytes
}

func (s *Service) reconcile(ctx context.Context, query RecoveryQuery, restoredCommitted bool) error {
	if ctx == nil {
		return ErrNilContext
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.validateStorage(); err != nil {
		return err
	}
	cleaned := make(map[string]struct{})
	for {
		records, err := s.store.ListRecovery(ctx, query)
		if err != nil {
			return classified(ErrStore, "list recovery state", err)
		}
		for _, record := range records {
			if err := validateRecoveryRecord(record); err != nil {
				return err
			}
			if record.Status == "staged" {
				file, guard, err := s.openVerifiedRecoveryFile(ctx, s.stagedStorage, record.StorageKey, &record)
				if err != nil {
					return err
				}
				if err := closeVerifiedPrivateFile(file, guard); err != nil {
					return classified(ErrVerification, "close recovered staged file", err)
				}
				continue
			}
			if !record.ArtifactExpected {
				continue
			}

			tempName := record.StorageKey + ".upload"
			candidates := []struct {
				directory         *privateDirectory
				name              string
				allowUnboundEmpty bool
				operation         string
			}{
				{s.tempStorage, tempName, true, "temp upload"},
				{s.tempStorage, privateRemovalName(tempName), true, "temp removal"},
				{s.stagedStorage, record.StorageKey, false, "staged upload"},
				{s.stagedStorage, privateRemovalName(record.StorageKey), false, "staged removal"},
			}
			present := make([]int, 0, 1)
			for index, candidate := range candidates {
				entryPresent, err := privateEntryPresent(candidate.directory, candidate.name)
				if err != nil {
					return classified(ErrPlacement, "inspect interrupted "+candidate.operation, err)
				}
				if entryPresent {
					present = append(present, index)
				}
			}
			if len(present) > 1 {
				return fmt.Errorf("%w: interrupted upload has multiple private entries", ErrUnsafeStorage)
			}
			cleanupProven := len(present) == 0
			if len(present) == 1 {
				candidate := candidates[present[0]]
				s.beforeRecoveryRemoval()
				removed, err := s.removeRecoveryEntry(ctx, candidate.directory, candidate.name, &record, candidate.allowUnboundEmpty)
				if err != nil {
					if errors.Is(err, errCleanupDurabilityPending) {
						s.unavailable.Store(true)
						if record.Status == "reserved" {
							pending := record
							pending.CleanupPending = true
							if rollbackErr := s.store.RollbackRecovery(ctx, pending); rollbackErr != nil {
								return classified(ErrStore, "record interrupted cleanup", rollbackErr)
							}
						}
					}
					return classified(ErrPlacement, "durably remove interrupted "+candidate.operation, err)
				}
				cleanupProven = removed
			}
			if cleanupProven {
				cleaned[record.StorageKey] = struct{}{}
			}
		}
		if len(records) < RecoveryBatchSize {
			break
		}
		query.AfterStorageKey = records[len(records)-1].StorageKey
	}
	var stagedErr error
	if restoredCommitted {
		stagedErr = s.inspectRestoreRecoveryStagedEntries(ctx)
	} else {
		stagedErr = s.inspectStagedEntries(ctx)
	}
	if stagedErr != nil {
		return stagedErr
	}
	if err := cleanTempEntries(s.tempStorage); err != nil {
		return err
	}
	if err := s.validateStorage(); err != nil {
		return err
	}

	query = RecoveryQuery{}
	for {
		records, err := s.store.ListRecovery(ctx, query)
		if err != nil {
			return classified(ErrStore, "list recovery state for rollback", err)
		}
		for _, record := range records {
			if err := validateRecoveryRecord(record); err != nil {
				return err
			}
			if record.Status != "reserved" && record.Status != "failed" {
				return fmt.Errorf("%w: rollback query returned unexpected state", ErrStore)
			}
			if record.ArtifactExpected {
				if _, ok := cleaned[record.StorageKey]; !ok {
					return fmt.Errorf("%w: expected artifact cleanup was not proven", ErrUnsafeStorage)
				}
			}
			if err := s.validateStorage(); err != nil {
				return err
			}
			if err := s.store.RollbackRecovery(ctx, record); err != nil {
				return classified(ErrStore, "roll back interrupted upload", err)
			}
		}
		if len(records) < RecoveryBatchSize {
			return nil
		}
		query.AfterStorageKey = records[len(records)-1].StorageKey
	}
}

func (s *Service) inspectRestoreRecoveryStagedEntries(ctx context.Context) error {
	directory, err := s.stagedStorage.OpenReader()
	if err != nil {
		return classified(ErrUnsafeStorage, "open restored staged directory", err)
	}
	defer directory.Close()
	for {
		entries, readErr := directory.ReadDir(RecoveryBatchSize)
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return classified(ErrUnsafeStorage, "list restored staged directory", readErr)
		}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !validArtifactKey(entry.Name()) {
				return fmt.Errorf("%w: unexplained restored staged entry", ErrUnsafeStorage)
			}
			record, found, lookupErr := s.store.LookupRecovery(ctx, entry.Name())
			if lookupErr != nil {
				return classified(ErrStore, "lookup restored staged recovery state", lookupErr)
			}
			if !found || record.Status != "staged" {
				return fmt.Errorf("%w: unexplained restored staged entry", ErrUnsafeStorage)
			}
			if err := validateRecoveryRecord(record); err != nil {
				return err
			}
		}
		if errors.Is(readErr, io.EOF) {
			return nil
		}
	}
}

func (s *Service) validateStorage() error {
	if err := verifyRootLease(s.root, s.lease); err != nil {
		return classified(ErrUnsafeStorage, "verify intake lease identity", err)
	}
	if err := validateStorageDirectories(s.root, s.tempDir, s.stagedDir); err != nil {
		return err
	}
	if err := s.rootStorage.VerifyPath(); err != nil {
		return classified(ErrUnsafeStorage, "verify retained intake root", err)
	}
	if err := s.tempStorage.VerifyPath(); err != nil {
		return classified(ErrUnsafeStorage, "verify retained temp directory", err)
	}
	if err := s.stagedStorage.VerifyPath(); err != nil {
		return classified(ErrUnsafeStorage, "verify retained staged directory", err)
	}
	return nil
}

// CheckReady performs a read-only validation of the retained private storage.
func (s *Service) CheckReady(ctx context.Context) error {
	if s == nil {
		return fmt.Errorf("%w: service is closed", ErrUnsafeStorage)
	}
	s.activityMu.RLock()
	defer s.activityMu.RUnlock()
	if ctx == nil {
		return ErrNilContext
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.lease == nil {
		return fmt.Errorf("%w: service is closed", ErrUnsafeStorage)
	}
	if s.unavailable.Load() {
		return s.unavailableError()
	}
	if err := s.validateStorage(); err != nil {
		return err
	}
	return nil
}

// OpenVerifiedBlob verifies the complete staged artifact before returning a
// reader. The service cannot close while the returned blob remains open.
func (s *Service) OpenVerifiedBlob(ctx context.Context, descriptor BlobDescriptor) (_ VerifiedBlob, err error) {
	if s == nil {
		return nil, fmt.Errorf("%w: service is closed", ErrUnsafeStorage)
	}
	s.activityMu.RLock()
	locked := true
	defer func() {
		if locked {
			s.activityMu.RUnlock()
		}
	}()
	if ctx == nil {
		return nil, ErrNilContext
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.lease == nil {
		return nil, fmt.Errorf("%w: service is closed", ErrUnsafeStorage)
	}
	if s.unavailable.Load() {
		return nil, s.unavailableError()
	}
	if err := validateBlobDescriptor(descriptor); err != nil {
		return nil, err
	}
	if err := s.validateStorage(); err != nil {
		s.unavailable.Store(true)
		return nil, fmt.Errorf("%w: storage validation failed", ErrUnsafeStorage)
	}
	file, guard, err := openVerifiedPlacedFile(context.Background(), s.stagedStorage, descriptor.StorageKey, descriptor.ArtifactID, descriptor.ArtifactIdentity, descriptor.Size, descriptor.SHA256)
	if err != nil {
		s.unavailable.Store(true)
		return nil, verifiedBlobMismatchError(err)
	}
	snapshot, err := snapshotVerifiedPrivateFile(file, descriptor.Size, descriptor.SHA256)
	if err != nil {
		s.unavailable.Store(true)
		_ = closeVerifiedPrivateFile(file, guard)
		return nil, fmt.Errorf("%w: create immutable verified blob snapshot", ErrVerification)
	}
	if snapshot != file {
		if err := closeVerifiedPrivateFile(file, guard); err != nil {
			s.unavailable.Store(true)
			_ = snapshot.Close()
			return nil, fmt.Errorf("%w: close mutable verified blob source", ErrVerification)
		}
		file, guard = snapshot, nil
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		s.unavailable.Store(true)
		_ = closeVerifiedPrivateFile(file, guard)
		return nil, fmt.Errorf("%w: rewind verified blob", ErrVerification)
	}
	blob := &verifiedBlob{file: file, guard: guard, size: descriptor.Size, unlock: s.activityMu.RUnlock}
	locked = false
	return blob, nil
}

func verifiedBlobMismatchError(err error) error {
	if errors.Is(err, ErrUnsafeStorage) {
		return fmt.Errorf("%w: verified blob mismatch", ErrUnsafeStorage)
	}
	return fmt.Errorf("%w: verified blob mismatch", ErrVerification)
}

func validateBlobDescriptor(descriptor BlobDescriptor) error {
	validKey := func(value string) bool {
		if len(value) != keyBytes*2 || strings.ToLower(value) != value {
			return false
		}
		decoded, err := hex.DecodeString(value)
		return err == nil && len(decoded) == keyBytes
	}
	checksum, checksumErr := hex.DecodeString(descriptor.SHA256)
	if !validKey(descriptor.StorageKey) || !validKey(descriptor.ArtifactID) || descriptor.StorageKey == descriptor.ArtifactID ||
		validatePrivateFileIdentity(descriptor.ArtifactIdentity) != nil || descriptor.Size < 0 || checksumErr != nil || len(checksum) != sha256.Size || strings.ToLower(descriptor.SHA256) != descriptor.SHA256 {
		return fmt.Errorf("%w: invalid blob descriptor", ErrInvalidRequest)
	}
	return nil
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
	if record.ExpectedSize < 0 || record.OriginalFilename == "" || record.DeclaredMIME == "" || (record.Status != "reserved" && record.Status != "staged" && record.Status != "failed") {
		return fmt.Errorf("%w: invalid durable recovery record", ErrStore)
	}
	if _, err := normalizeMetadata(record.Metadata); err != nil {
		return fmt.Errorf("%w: invalid durable recovery metadata", ErrStore)
	}
	if record.CleanupPending != (record.Status == "failed" && record.ArtifactExpected) {
		return fmt.Errorf("%w: invalid durable cleanup state", ErrStore)
	}
	if record.Status == "staged" {
		if !record.ArtifactExpected {
			return fmt.Errorf("%w: staged artifact was not durably expected", ErrStore)
		}
		checksum, err := hex.DecodeString(record.SHA256)
		if record.ReceivedSize != record.ExpectedSize || err != nil || len(checksum) != sha256.Size || strings.ToLower(record.SHA256) != record.SHA256 {
			return fmt.Errorf("%w: invalid durable staged metadata", ErrStore)
		}
	}
	if record.ArtifactIdentity != "" {
		if err := validatePrivateFileIdentity(record.ArtifactIdentity); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) openVerifiedRecoveryFile(ctx context.Context, directory *privateDirectory, name string, record *RecoveryRecord) (*os.File, *privateArtifactGuard, error) {
	file, err := directory.OpenForVerification(name)
	if err != nil {
		return nil, nil, classified(ErrVerification, "open recovered staged file", err)
	}
	guard, err := retainPrivateArtifact(file, record.ArtifactID)
	if err != nil {
		_ = file.Close()
		return nil, nil, err
	}
	identity := record.ArtifactIdentity
	if identity == "" {
		captured, err := capturePrivateFileIdentity(file)
		if err != nil {
			_ = closeVerifiedPrivateFile(file, guard)
			return nil, nil, classified(ErrVerification, "capture recovered staged identity", err)
		}
		identity = captured.String()
	}
	if err := verifyOpenedPlacedFile(context.Background(), file, guard, record.ArtifactID, identity, record.ExpectedSize, record.SHA256); err != nil {
		_ = closeVerifiedPrivateFile(file, guard)
		return nil, nil, err
	}
	if err := verifyPrivateEntryIdentity(directory, name, file); err != nil {
		_ = closeVerifiedPrivateFile(file, guard)
		return nil, nil, err
	}
	if record.ArtifactIdentity == "" {
		record.ArtifactIdentity = identity
		if err := s.store.BindArtifact(ctx, ArtifactBinding{StorageKey: record.StorageKey, ArtifactID: record.ArtifactID, Identity: record.ArtifactIdentity}); err != nil {
			_ = closeVerifiedPrivateFile(file, guard)
			return nil, nil, classified(ErrStore, "persist recovered staged identity", err)
		}
	}
	return file, guard, nil
}

func (s *Service) removeRecoveryEntry(ctx context.Context, directory *privateDirectory, name string, record *RecoveryRecord, allowUnboundEmpty bool) (bool, error) {
	file, err := directory.OpenForVerification(name)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := verifyPrivateRegularFile(file); err != nil {
		_ = file.Close()
		return false, err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return false, err
	}
	markerErr := verifyPrivateArtifact(file, record.ArtifactID)
	if markerErr != nil {
		if !allowUnboundEmpty || record.ArtifactIdentity != "" || !recoverableUnboundArtifactError(markerErr) || info.Size() != 0 {
			_ = file.Close()
			return false, markerErr
		}
	} else {
		identity, err := capturePrivateFileIdentity(file)
		if err != nil {
			_ = file.Close()
			return false, err
		}
		if record.ArtifactIdentity == "" {
			if err := s.syncArtifact(file); err != nil {
				_ = file.Close()
				return false, classified(ErrVerification, "sync recovered artifact binding", err)
			}
			if err := verifyPrivateArtifact(file, record.ArtifactID); err != nil {
				_ = file.Close()
				return false, err
			}
			boundIdentity := identity.String()
			if err := s.store.BindArtifact(ctx, ArtifactBinding{StorageKey: record.StorageKey, ArtifactID: record.ArtifactID, Identity: boundIdentity}); err != nil {
				_ = file.Close()
				return false, classified(ErrStore, "persist recovered artifact identity", err)
			}
			record.ArtifactIdentity = boundIdentity
		} else if !identity.matches(record.ArtifactIdentity) {
			_ = file.Close()
			return false, fmt.Errorf("%w: cleanup target native identity mismatch", ErrUnsafeStorage)
		}
	}
	return removeOpenedPrivateEntry(directory, name, file)
}

func privateEntryPresent(directory *privateDirectory, name string) (bool, error) {
	file, err := directory.OpenForInspection(name)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, file.Close()
}

func (s *Service) inspectStagedEntries(ctx context.Context) error {
	directory, err := s.stagedStorage.OpenReader()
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
			file, guard, err := s.openVerifiedRecoveryFile(ctx, s.stagedStorage, entry.Name(), &record)
			if err != nil {
				return err
			}
			if err := closeVerifiedPrivateFile(file, guard); err != nil {
				return classified(ErrVerification, "close inspected staged file", err)
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
	}
}

func cleanTempEntries(directory *privateDirectory) error {
	handle, err := directory.OpenReader()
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
			Metadata:         cloneMetadata(request.Metadata),
		}
		event := AuditEvent{Action: AuditReserved, OwnerID: ownerID, Principal: request.Principal, StorageKey: key, Size: expected}
		err = s.store.Reserve(ctx, cloneReservation(reservation), event)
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

func (s *Service) compensateAfterClose(reservation Reservation, tempName, stagedName string, closeFile func() error, primary error) error {
	if err := closeFile(); err != nil {
		primary = secondary(primary, "close temp file", err)
	}
	return s.compensate(reservation, tempName, stagedName, primary)
}

func (s *Service) compensateUnpersistedBindingAfterClose(reservation Reservation, tempName string, closeFile func() error, primary error) error {
	if err := closeFile(); err != nil {
		primary = secondary(primary, "close temp file", err)
	}
	s.transitionMu.Lock()
	defer s.transitionMu.Unlock()
	removed, err := removePrivateEntry(s.tempStorage, tempName, reservation.ArtifactID, reservation.ArtifactIdentity, false)
	cleanupPending := errors.Is(err, errCleanupDurabilityPending)
	if err != nil && !cleanupPending {
		s.unavailable.Store(true)
		return secondary(primary, "durably remove unpersisted artifact binding", err)
	}
	if !removed && !cleanupPending {
		s.unavailable.Store(true)
		return secondary(primary, "prove unpersisted artifact cleanup", fmt.Errorf("%w: expected artifact was not removed", ErrUnsafeStorage))
	}
	// The native identity was never stored, so the failure transition must still
	// match the reservation's empty database identity after cleanup is proven.
	reservation.ArtifactIdentity = ""
	return s.failLocked(reservation, true, cleanupPending, primary)
}

func (s *Service) compensateCreatedUnbound(reservation Reservation, tempName string, file *os.File, closeFile func() error, primary error) error {
	s.transitionMu.Lock()
	defer s.transitionMu.Unlock()
	info, inspectErr := file.Stat()
	if inspectErr != nil || !info.Mode().IsRegular() || info.Size() != 0 {
		if inspectErr != nil {
			primary = secondary(primary, "inspect created unbound temp file", inspectErr)
		} else {
			primary = secondary(primary, "inspect created unbound temp file", fmt.Errorf("%w: created unbound temp file changed", ErrUnsafeStorage))
		}
		s.unavailable.Store(true)
		return primary
	}
	if err := removeVerifiedPrivateFile(s.tempStorage, tempName, file); err != nil {
		s.unavailable.Store(true)
		return secondary(primary, "durably remove created unbound temp file", err)
	}
	if err := closeFile(); err != nil {
		s.unavailable.Store(true)
		return secondary(primary, "close removed unbound temp file", err)
	}
	durability, err := s.tempStorage.Sync()
	if err != nil {
		s.unavailable.Store(true)
		return secondary(primary, "sync unbound temp cleanup", err)
	}
	return s.failLocked(reservation, true, durability != DurabilityFileAndDirectorySynced, primary)
}

func (s *Service) compensate(reservation Reservation, tempName, stagedName string, primary error) error {
	s.transitionMu.Lock()
	defer s.transitionMu.Unlock()
	cleanupOK := true
	cleanupPending := false
	removed := 0
	if didRemove, err := removePrivateEntry(s.tempStorage, tempName, reservation.ArtifactID, reservation.ArtifactIdentity, false); err != nil {
		if errors.Is(err, errCleanupDurabilityPending) {
			removed++
			cleanupPending = true
		} else {
			primary = secondary(primary, "durably remove temp file", err)
			cleanupOK = false
		}
	} else if didRemove {
		removed++
	}
	if cleanupOK && removed == 0 {
		if didRemove, err := removePrivateEntry(s.stagedStorage, stagedName, reservation.ArtifactID, reservation.ArtifactIdentity, false); err != nil {
			if errors.Is(err, errCleanupDurabilityPending) {
				removed++
				cleanupPending = true
			} else {
				primary = secondary(primary, "durably remove staged file", err)
				cleanupOK = false
			}
		} else if didRemove {
			removed++
		}
	}
	if cleanupOK && removed != 1 {
		primary = secondary(primary, "prove artifact cleanup", fmt.Errorf("%w: expected artifact was not removed exactly once", ErrUnsafeStorage))
		cleanupOK = false
	}
	if !cleanupOK {
		s.unavailable.Store(true)
		return primary
	}

	return s.failLocked(reservation, true, cleanupPending, primary)
}

func (s *Service) preservePlacementConflict(reservation Reservation, tempName string, primary error) error {
	removed, err := removePrivateEntry(s.tempStorage, tempName, reservation.ArtifactID, reservation.ArtifactIdentity, false)
	if err != nil {
		if errors.Is(err, errCleanupDurabilityPending) {
			s.transitionMu.Lock()
			defer s.transitionMu.Unlock()
			return s.failLocked(reservation, true, true, primary)
		}
		return secondary(primary, "durably remove temp file", err)
	}
	if !removed {
		s.unavailable.Store(true)
		return secondary(primary, "prove artifact cleanup", fmt.Errorf("%w: expected temp artifact is missing", ErrUnsafeStorage))
	}
	s.transitionMu.Lock()
	defer s.transitionMu.Unlock()
	return s.failLocked(reservation, true, false, primary)
}

func (s *Service) failWithoutCleanup(reservation Reservation, primary error) error {
	s.transitionMu.Lock()
	defer s.transitionMu.Unlock()
	return s.failLocked(reservation, false, false, primary)
}

func (s *Service) failLocked(reservation Reservation, artifactExpected, cleanupPending bool, primary error) error {
	failure := Failure{StorageKey: reservation.StorageKey, OwnerID: reservation.OwnerID, Principal: reservation.Principal, Reason: stableFailureReason(primary), ArtifactExpected: artifactExpected, ArtifactIdentity: reservation.ArtifactIdentity, CleanupPending: cleanupPending, Metadata: cloneMetadata(reservation.Metadata)}
	event := AuditEvent{Action: AuditFailed, OwnerID: failure.OwnerID, Principal: failure.Principal, StorageKey: failure.StorageKey, Reason: failure.Reason}
	if err := s.callStoreLocked(func() error { return s.store.Fail(context.Background(), cloneFailure(failure), event) }); err != nil {
		s.unavailable.Store(true)
		primary = secondary(primary, "mark failed and release reservation", err)
	}
	if cleanupPending {
		s.unavailable.Store(true)
	}
	return primary
}

func normalizeMetadata(metadata Metadata) (Metadata, error) {
	if metadata.FolderID < 0 || len(metadata.TagIDs) > maxTagIDs || !validMetadataText(metadata.Title, maxTitleRunes) || !validMetadataText(metadata.Description, maxDescRunes) {
		return Metadata{}, fmt.Errorf("%w: upload metadata is invalid", ErrInvalidRequest)
	}
	if metadata.Image != nil && (metadata.Derivative != nil || !supportedImageMIME(metadata.Image.DetectedMIME)) || metadata.Text && (metadata.Image != nil || metadata.Derivative != nil) {
		return Metadata{}, fmt.Errorf("%w: image metadata is invalid", ErrInvalidRequest)
	}
	if metadata.Derivative != nil && (metadata.Image != nil || metadata.FolderID != 0 || metadata.Title != "" || metadata.Description != "" || len(metadata.TagIDs) != 0 || metadata.Derivative.ResourceID <= 0 || metadata.Derivative.Kind != "thumbnail" || metadata.Derivative.GeneratorVersion <= 0 || metadata.Derivative.Width < 1 || metadata.Derivative.Width > 256 || metadata.Derivative.Height < 1 || metadata.Derivative.Height > 256) {
		return Metadata{}, fmt.Errorf("%w: derivative metadata is invalid", ErrInvalidRequest)
	}
	metadata.TagIDs = append([]int64(nil), metadata.TagIDs...)
	if metadata.Image != nil {
		image := *metadata.Image
		metadata.Image = &image
	}
	if metadata.Derivative != nil {
		derivative := *metadata.Derivative
		metadata.Derivative = &derivative
	}
	for index, id := range metadata.TagIDs {
		if id <= 0 || index > 0 && id <= metadata.TagIDs[index-1] {
			return Metadata{}, fmt.Errorf("%w: tag IDs must be positive, sorted, and unique", ErrInvalidRequest)
		}
	}
	return metadata, nil
}

func validMetadataText(value string, maximum int) bool {
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) > maximum {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func cloneMetadata(metadata Metadata) Metadata {
	metadata.TagIDs = append([]int64(nil), metadata.TagIDs...)
	if metadata.Image != nil {
		image := *metadata.Image
		metadata.Image = &image
	}
	if metadata.Derivative != nil {
		derivative := *metadata.Derivative
		metadata.Derivative = &derivative
	}
	return metadata
}

func supportedImageMIME(value string) bool {
	switch value {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		return true
	default:
		return false
	}
}

func cloneReservation(reservation Reservation) Reservation {
	reservation.Metadata = cloneMetadata(reservation.Metadata)
	return reservation
}

func cloneResult(result Result) Result {
	result.Metadata = cloneMetadata(result.Metadata)
	return result
}

func cloneFailure(failure Failure) Failure {
	failure.Metadata = cloneMetadata(failure.Metadata)
	return failure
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
		if err := s.tempStorage.Close(); err != nil {
			s.closeErr = appendCloseError(s.closeErr, "close retained temp directory", err)
		}
		if err := s.stagedStorage.Close(); err != nil {
			s.closeErr = appendCloseError(s.closeErr, "close retained staged directory", err)
		}
		if err := s.rootStorage.Close(); err != nil {
			s.closeErr = appendCloseError(s.closeErr, "close retained intake root", err)
		}
		if err := releaseRootLease(s.lease); err != nil {
			s.closeErr = appendCloseError(s.closeErr, "release root lease", err)
		}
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
		marker, err := openExclusivePrivate(markerPath)
		if err != nil {
			return classified(ErrUnsafeStorage, "create intake root marker", err)
		}
		if err := securePrivatePath(markerPath, false); err != nil {
			marker.Close()
			_ = os.Remove(markerPath)
			return classified(ErrUnsafeStorage, "secure intake root marker", err)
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
		lease, createErr := openExclusivePrivate(leasePath)
		if createErr != nil {
			return classified(ErrUnsafeStorage, "create intake root lease file", createErr)
		}
		if secureErr := securePrivatePath(leasePath, false); secureErr != nil {
			_ = lease.Close()
			_ = os.Remove(leasePath)
			return classified(ErrUnsafeStorage, "secure intake root lease file", secureErr)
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
	if err := securePrivatePath(markerPath, false); err != nil {
		return err
	}
	if err := securePrivatePath(leasePath, false); err != nil {
		return err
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
	created, err := makePrivateDirectoryPlatform(path)
	if err != nil && !errors.Is(err, os.ErrExist) {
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
	return securePrivatePath(path, true)
}

func probeStorageCapabilities(tempDir, stagedDir *privateDirectory) (err error) {
	const sourceID = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const conflictID = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	if err := recoverCapabilityProbes(tempDir, stagedDir, sourceID, conflictID); err != nil {
		return err
	}
	sourceOwned, conflictOwned, targetOwned := false, false, false
	defer func() {
		for _, entry := range []struct {
			directory *privateDirectory
			name      string
			owned     bool
		}{{tempDir, probeSourceName, sourceOwned}, {stagedDir, probeConflictName, conflictOwned}, {stagedDir, probeTargetName, targetOwned}} {
			if !entry.owned {
				continue
			}
			if removeErr := entry.directory.Remove(entry.name); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
				err = secondary(err, "remove capability probe", removeErr)
			}
		}
		for _, directory := range []*privateDirectory{tempDir, stagedDir} {
			if _, syncErr := directory.Sync(); syncErr != nil {
				err = secondary(err, "sync capability probe cleanup", syncErr)
			}
		}
	}()

	if sourceOwned, err = createCapabilityProbe(tempDir, probeSourceName, sourceID); err != nil {
		return err
	}
	if conflictOwned, err = createCapabilityProbe(stagedDir, probeConflictName, conflictID); err != nil {
		return err
	}
	if renameErr := renameCapabilityProbe(tempDir, probeSourceName, stagedDir, probeConflictName); renameErr == nil {
		sourceOwned = false
		return errors.New("exclusive rename replaced an existing target")
	} else if !isExclusiveRenameConflict(renameErr) {
		return fmt.Errorf("exclusive rename conflict check: %w", renameErr)
	}
	if err = verifyCapabilityProbe(tempDir, probeSourceName, sourceID); err != nil {
		return err
	}
	if err = verifyCapabilityProbe(stagedDir, probeConflictName, conflictID); err != nil {
		return err
	}
	if err = stagedDir.Remove(probeConflictName); err != nil {
		return err
	}
	conflictOwned = false
	if _, err = stagedDir.Sync(); err != nil {
		return err
	}
	if err = renameCapabilityProbe(tempDir, probeSourceName, stagedDir, probeTargetName); err != nil {
		return fmt.Errorf("exclusive rename placement: %w", err)
	}
	sourceOwned, targetOwned = false, true
	if err = verifyCapabilityProbe(stagedDir, probeTargetName, sourceID); err != nil {
		return err
	}
	for _, directory := range []*privateDirectory{tempDir, stagedDir} {
		if _, err = directory.Sync(); err != nil {
			return err
		}
	}
	if err = stagedDir.Remove(probeTargetName); err != nil {
		return err
	}
	targetOwned = false
	return nil
}

func recoverCapabilityProbes(tempDir, stagedDir *privateDirectory, sourceID, conflictID string) error {
	for _, probe := range []struct {
		directory  *privateDirectory
		name       string
		artifactID string
	}{
		{tempDir, probeSourceName, sourceID},
		{stagedDir, probeConflictName, conflictID},
		{stagedDir, probeTargetName, sourceID},
	} {
		file, err := probe.directory.OpenForVerification(probe.name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("open stale capability probe %s: %w", probe.name, err)
		}
		if err := verifyPrivateRegularFile(file); err != nil {
			_ = file.Close()
			return fmt.Errorf("verify stale capability probe %s: %w", probe.name, err)
		}
		info, err := file.Stat()
		if err != nil {
			_ = file.Close()
			return err
		}
		markerErr := verifyPrivateArtifact(file, probe.artifactID)
		if markerErr != nil && (!recoverableUnboundArtifactError(markerErr) || info.Size() != 0) {
			_ = file.Close()
			return fmt.Errorf("%w: reserved capability probe name contains an unknown artifact", ErrUnsafeStorage)
		}
		if _, err := removeOpenedPrivateEntryWithDurability(probe.directory, probe.name, file, true); err != nil {
			return fmt.Errorf("remove stale capability probe %s: %w", probe.name, err)
		}
	}
	return nil
}

func renameCapabilityProbe(source *privateDirectory, sourceName string, target *privateDirectory, targetName string) error {
	file, err := source.OpenForVerification(sourceName)
	if err != nil {
		return fmt.Errorf("open retained rename source: %w", err)
	}
	renameErr := renameRetainedExclusive(file, source, sourceName, target, targetName)
	closeErr := file.Close()
	if renameErr != nil {
		return fmt.Errorf("rename retained source: %w", renameErr)
	}
	return closeErr
}

func createCapabilityProbe(directory *privateDirectory, name, artifactID string) (created bool, err error) {
	file, err := directory.OpenExclusive(name)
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

func verifyCapabilityProbe(directory *privateDirectory, name, artifactID string) error {
	file, err := directory.OpenForVerification(name)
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
	} {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			cleanupErr = secondary(cleanupErr, "remove fresh intake entry", err)
		}
	}
	if cleanupErr != nil {
		return cleanupErr
	}
	for _, path := range []string{
		filepath.Join(root, rootLeaseName),
		filepath.Join(root, rootMarkerName),
	} {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			cleanupErr = secondary(cleanupErr, "remove fresh intake metadata", err)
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

func openVerifiedPlacedFile(ctx context.Context, directory *privateDirectory, name, artifactID, artifactIdentity string, expectedSize int64, expectedChecksum string) (*os.File, *privateArtifactGuard, error) {
	file, err := directory.OpenForVerification(name)
	if err != nil {
		return nil, nil, classified(ErrVerification, "open staged file", err)
	}
	guard, err := retainPrivateArtifact(file, artifactID)
	if err != nil {
		_ = file.Close()
		return nil, nil, err
	}
	if err := verifyOpenedPlacedFile(ctx, file, guard, artifactID, artifactIdentity, expectedSize, expectedChecksum); err != nil {
		_ = closeVerifiedPrivateFile(file, guard)
		return nil, nil, err
	}
	if err := verifyPrivateEntryIdentity(directory, name, file); err != nil {
		_ = closeVerifiedPrivateFile(file, guard)
		return nil, nil, err
	}
	return file, guard, nil
}

func verifyPrivateFileState(file *os.File, expected privateFileState) error {
	actual, err := capturePrivateFileState(file)
	if err != nil {
		return classified(ErrVerification, "inspect staged file state", err)
	}
	if actual != expected {
		return fmt.Errorf("%w: staged file state changed", ErrVerification)
	}
	return nil
}

func verifyOpenedPlacedFile(ctx context.Context, file *os.File, guard *privateArtifactGuard, artifactID, artifactIdentity string, expectedSize int64, expectedChecksum string) error {
	if err := verifyPrivateRegularFile(file); err != nil {
		return err
	}
	if err := verifyRetainedPrivateArtifact(file, guard, artifactID); err != nil {
		return err
	}
	identity, err := capturePrivateFileIdentity(file)
	if err != nil {
		return classified(ErrVerification, "capture staged artifact identity", err)
	}
	if artifactIdentity == "" || !identity.matches(artifactIdentity) {
		return fmt.Errorf("%w: staged native identity changed", ErrUnsafeStorage)
	}
	if err := verifyPrivateFileContent(ctx, file, expectedSize, expectedChecksum); err != nil {
		return err
	}
	if err := syncVerifiedPrivateFile(file); err != nil {
		return classified(ErrVerification, "sync staged file", err)
	}
	return nil
}

func verifyPrivateFileContent(ctx context.Context, file *os.File, expectedSize int64, expectedChecksum string) error {
	info, err := file.Stat()
	if err != nil {
		return classified(ErrVerification, "inspect opened staged file", err)
	}
	if info.Size() != expectedSize {
		return fmt.Errorf("%w: staged size changed", ErrVerification)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return classified(ErrVerification, "rewind staged file", err)
	}
	hasher := sha256.New()
	actualSize, copyErr := io.CopyBuffer(hasher, contextReader{ctx: ctx, reader: file}, make([]byte, streamBuffer))
	if copyErr != nil {
		return classified(ErrVerification, "read staged file", copyErr)
	}
	if actualSize != expectedSize || hex.EncodeToString(hasher.Sum(nil)) != expectedChecksum {
		return fmt.Errorf("%w: staged checksum or size changed", ErrVerification)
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
		{ErrQuotaExceeded, "quota_exceeded"},
		{ErrFileTooLarge, "file_too_large"},
		{ErrExpectedSize, "expected_size_required"},
		{ErrSizeMismatch, "size_mismatch"},
		{ErrActiveContent, "active_content"},
		{ErrTypeMismatch, "type_mismatch"},
		{ErrParserLimit, "parser_limit"},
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

func removePrivateEntry(directory *privateDirectory, name, artifactID, artifactIdentity string, allowUnboundEmpty bool) (bool, error) {
	if name == "" {
		return false, nil
	}
	file, err := directory.OpenForVerification(name)
	if errors.Is(err, os.ErrNotExist) {
		_, err = directory.Sync()
		return false, err
	}
	if err != nil {
		return false, classified(ErrUnsafeStorage, "open cleanup target", err)
	}
	if err := verifyPrivateRegularFile(file); err != nil {
		_ = file.Close()
		return false, err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return false, err
	}
	if artifactID != "" {
		if err := verifyPrivateArtifact(file, artifactID); err != nil {
			if !allowUnboundEmpty || !errors.Is(err, errArtifactIdentityMissing) || info.Size() != 0 {
				_ = file.Close()
				return false, err
			}
		}
	} else if !allowUnboundEmpty || info.Size() != 0 {
		_ = file.Close()
		return false, fmt.Errorf("%w: cleanup target has no verified artifact identity", ErrUnsafeStorage)
	} else if err := verifyPrivateArtifact(file, ""); !errors.Is(err, errArtifactIdentityMissing) {
		_ = file.Close()
		if err == nil {
			return false, fmt.Errorf("%w: cleanup target has an unexpected artifact identity", ErrUnsafeStorage)
		}
		return false, err
	}
	if artifactIdentity != "" {
		identity, err := capturePrivateFileIdentity(file)
		if err != nil {
			_ = file.Close()
			return false, err
		}
		if !identity.matches(artifactIdentity) {
			_ = file.Close()
			return false, fmt.Errorf("%w: cleanup target native identity mismatch", ErrUnsafeStorage)
		}
	} else if artifactID != "" {
		_ = file.Close()
		return false, fmt.Errorf("%w: cleanup target has no durable native identity", ErrUnsafeStorage)
	}
	return removeOpenedPrivateEntry(directory, name, file)
}

func removeOpenedPrivateEntry(directory *privateDirectory, name string, file *os.File) (bool, error) {
	return removeOpenedPrivateEntryWithDurability(directory, name, file, true)
}

func removeOpenedPrivateEntryWithDurability(directory *privateDirectory, name string, file *os.File, requireDurableNamespace bool) (bool, error) {
	if err := removeVerifiedPrivateFile(directory, name, file); err != nil {
		_ = file.Close()
		return false, err
	}
	if err := file.Close(); err != nil {
		return false, err
	}
	if current, err := directory.OpenForVerification(name); err == nil {
		_ = current.Close()
		return false, fmt.Errorf("%w: cleanup target still exists", ErrUnsafeStorage)
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	durability, err := directory.Sync()
	if err != nil {
		return false, err
	}
	if requireDurableNamespace && durability != DurabilityFileAndDirectorySynced {
		return false, errCleanupDurabilityPending
	}
	return true, nil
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

func appendCloseError(primary error, operation string, err error) error {
	if err == nil {
		return primary
	}
	if primary == nil {
		return fmt.Errorf("%s: %w", operation, err)
	}
	return secondary(primary, operation, err)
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
