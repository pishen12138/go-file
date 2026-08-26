//go:build linux

package backupartifact

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"golang.org/x/sys/unix"
)

const (
	referenceBackendSchema       = "GFP_BACKUP_REFERENCE_BACKEND_V2"
	legacyReferenceBackendSchema = "GFP_BACKUP_REFERENCE_BACKEND_V1"
)

const (
	commitIntentSchema = "GFP_BACKUP_REFERENCE_COMMIT_INTENT_V1"
	commitIntentSuffix = ".intent.json"
	commitFinalSuffix  = ".final.json"
	claimRecordSchema  = "GFP_BACKUP_REFERENCE_CLAIM_RECORD_V1"
)

var artifactMembers = []string{"ciphertext.age", "create-request.json", "envelope.json", "policy.json", "receipt.json", "signature.json"}

var (
	renameNoReplace         = unix.Renameat2
	abortUnlinkAt           = unix.Unlinkat
	abortFsync              = unix.Fsync
	journalFsync            = unix.Fsync
	claimFsync              = unix.Fsync
	journalRenameNoReplace  = unix.Renameat2
	claimLinkCreateOnly     = linkAnonymousFileAt
	anonymousLinkAt         = unix.Linkat
	finalizeCommitJournal   = finalizeCommitJournalAt
	errCreateCleanupUnknown = errors.New("backupartifact: create-only file cleanup outcome is unknown")
	errClaimClosure         = errors.New("backupartifact: reference claim closure is invalid")
	errReconcileInput       = errors.New("backupartifact: reconciliation input does not match the finalized artifact")
)

type referenceBackendConfig struct {
	BackendID         string `json:"backend_id"`
	BackendKind       string `json:"backend_kind"`
	ClaimOnce         bool   `json:"claim_once"`
	CreateOnly        bool   `json:"create_only"`
	ImmutableReadback bool   `json:"immutable_readback"`
	OffHost           bool   `json:"off_host"`
	ProductionCapable bool   `json:"production_capable"`
	Schema            string `json:"schema"`
}

type commitIntentRecord struct {
	ArtifactDevice      uint64 `json:"artifact_device"`
	ArtifactID          string `json:"artifact_id"`
	ArtifactInode       uint64 `json:"artifact_inode"`
	CreateRequestSHA256 string `json:"create_request_sha256"`
	PolicySHA256        string `json:"policy_sha256"`
	ReceiptSHA256       string `json:"receipt_sha256"`
	Schema              string `json:"schema"`
	StageID             string `json:"stage_id"`
	StorageRevision     string `json:"storage_revision"`
}

type referenceClaimRecord struct {
	Claim            string `json:"claim"`
	ReadbackRequest  string `json:"readback_request"`
	ReadbackResponse string `json:"readback_response"`
	Schema           string `json:"schema"`
}

type pinnedArtifactMember struct {
	name   string
	file   *os.File
	before unix.Stat_t
}

type ReferenceBackend struct {
	mu                    sync.Mutex
	operationMu           sync.Mutex
	rootFD                int
	config                referenceBackendConfig
	unknownErr            error
	reconcileCommitIntent string
	reconcileIntent       commitIntentRecord
	reconcilePending      bool
	legacyReadbackOnly    bool
}

type referenceCreateSession struct {
	backend       *ReferenceBackend
	artifactID    string
	createRequest []byte
	stageID       string
	rootFD        int
	stagingFD     int
	artifactsFD   int
	commitsFD     int
	commitStageFD int
	stageFD       int
	ciphertext    *os.File
	written       uint64
	closed        bool
	commitIntent  string
	intentBytes   []byte
	commitStarted bool
	committed     bool
	finalized     bool
	aborted       bool
	abortErr      error
	released      bool
}

func InitReferenceBackend(root, backendID string) (*ReferenceBackend, error) {
	if !canonicalAbsolutePath(root) || !validID(backendID) || !safeMember(filepath.Base(root)) || !safeLinuxAncestors(filepath.Dir(root)) {
		return nil, ErrUnsafePath
	}
	parentFD, err := openSecureDirectory(filepath.Dir(root))
	if err != nil {
		return nil, err
	}
	defer unix.Close(parentFD)
	rootName := filepath.Base(root)
	if err := unix.Mkdirat(parentFD, rootName, 0o700); err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil, ErrArtifactExists
		}
		return nil, fmt.Errorf("backupartifact: initialize reference backend: %w", err)
	}
	rootFD, err := openDirectoryAt(parentFD, rootName)
	if err != nil {
		_ = unix.Unlinkat(parentFD, rootName, unix.AT_REMOVEDIR)
		return nil, err
	}
	if err := unix.Flock(rootFD, unix.LOCK_EX); err != nil {
		unix.Close(rootFD)
		_ = unix.Unlinkat(parentFD, rootName, unix.AT_REMOVEDIR)
		return nil, fmt.Errorf("backupartifact: lock initialized reference backend: %w", err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			cleanupNewRoot(parentFD, rootFD, rootName)
		}
	}()
	for _, name := range []string{".claim-staging", ".commit-staging", ".staging", "artifacts", "claims", "commits"} {
		if err := unix.Mkdirat(rootFD, name, 0o700); err != nil {
			return nil, fmt.Errorf("backupartifact: initialize reference backend: %w", err)
		}
	}
	config := referenceBackendConfig{
		BackendID: backendID, BackendKind: "reference-filesystem", ClaimOnce: true, CreateOnly: true,
		ImmutableReadback: true, OffHost: false, ProductionCapable: false, Schema: referenceBackendSchema,
	}
	configBytes, err := json.Marshal(config)
	if err != nil {
		return nil, err
	}
	if err := writeCreateOnlyAt(rootFD, "backend.json", configBytes); err != nil {
		return nil, err
	}
	if err := unix.Fsync(rootFD); err != nil {
		return nil, fmt.Errorf("backupartifact: synchronize reference backend: %w", err)
	}
	if err := unix.Fsync(parentFD); err != nil {
		return nil, fmt.Errorf("backupartifact: synchronize reference backend parent: %w", err)
	}
	cleanup = false
	return &ReferenceBackend{rootFD: rootFD, config: config}, nil
}

func OpenReferenceBackend(root string) (*ReferenceBackend, error) {
	return openReferenceBackend(root, "", "")
}

func ProbeReferenceBackendUnknown(root string) error {
	if !canonicalAbsolutePath(root) || !safeLinuxAncestors(filepath.Dir(root)) {
		return ErrUnsafePath
	}
	rootFD, err := openSecureDirectory(root)
	if err != nil {
		return err
	}
	defer unix.Close(rootFD)
	if err := unix.Flock(rootFD, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		if errors.Is(err, unix.EWOULDBLOCK) || errors.Is(err, unix.EAGAIN) {
			return ErrBackendBusy
		}
		return fmt.Errorf("backupartifact: lock reference backend probe: %w", err)
	}
	rawCommit := probeCommitUnknownAt(rootFD)
	stagingUnknown := probeNonemptyDirectoryAt(rootFD, ".staging", ErrStagingUnknown)
	claimUnknown := probeNonemptyDirectoryAt(rootFD, ".claim-staging", ErrClaimUnknown)
	rawUnknown := errors.Join(rawCommit, stagingUnknown, claimUnknown)
	configBytes, err := readSmallFileAt(rootFD, "backend.json")
	if err != nil {
		return errors.Join(rawUnknown, err)
	}
	var config referenceBackendConfig
	if err := decodeCanonical(configBytes, &config); err != nil || config.Schema != referenceBackendSchema && config.Schema != legacyReferenceBackendSchema || !validID(config.BackendID) ||
		config.BackendKind != "reference-filesystem" || !config.CreateOnly || !config.ImmutableReadback || !config.ClaimOnce || config.OffHost || config.ProductionCapable {
		return errors.Join(rawUnknown, ErrInvalidRecord)
	}
	expectedRoot := []string{".claim-staging", ".commit-staging", ".staging", "artifacts", "backend.json", "claims", "commits"}
	if config.Schema == legacyReferenceBackendSchema {
		expectedRoot = []string{".claim-staging", ".staging", "artifacts", "backend.json", "claims"}
		return errors.Join(stagingUnknown, claimUnknown, exactMembersAt(rootFD, expectedRoot))
	}
	rootClosureErr := exactMembersAt(rootFD, expectedRoot)
	_, _, pendingCommit, journalErr := classifyCommitJournalAtMode(rootFD, "", config.BackendID, false)
	commitUnknown := probeNonemptyDirectoryAt(rootFD, ".commit-staging", ErrCommitUnknown)
	if pendingCommit || journalErr != nil {
		commitUnknown = errors.Join(commitUnknown, ErrCommitUnknown, journalErr)
	}
	claimsFD, claimsErr := openDirectoryAt(rootFD, "claims")
	if claimsErr == nil {
		claimsErr = errors.Join(validateReferenceClaimsAt(rootFD, claimsFD, config.BackendID), unix.Close(claimsFD))
	}
	return errors.Join(commitUnknown, stagingUnknown, claimUnknown, rootClosureErr, claimsErr)
}

func ValidateReferenceBackendForCreate(ctx context.Context, root string) (BackendCapabilities, error) {
	if err := contextError(ctx); err != nil {
		return BackendCapabilities{}, err
	}
	backend, err := OpenReferenceBackend(root)
	if err != nil {
		return BackendCapabilities{}, err
	}
	defer backend.Close()
	if backend.config.Schema != referenceBackendSchema {
		return BackendCapabilities{}, ErrReferenceOnly
	}
	return backend.Capabilities(ctx)
}

func openReferenceBackend(root, reconcileArtifactID, reconcilePolicySHA256 string) (*ReferenceBackend, error) {
	if !canonicalAbsolutePath(root) || !safeLinuxAncestors(filepath.Dir(root)) {
		return nil, ErrUnsafePath
	}
	rootFD, err := openSecureDirectory(root)
	if err != nil {
		return nil, err
	}
	keepOpen := false
	defer func() {
		if !keepOpen {
			_ = unix.Close(rootFD)
		}
	}()
	if err := unix.Flock(rootFD, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		if errors.Is(err, unix.EWOULDBLOCK) || errors.Is(err, unix.EAGAIN) {
			return nil, ErrBackendBusy
		}
		return nil, fmt.Errorf("backupartifact: lock reference backend: %w", err)
	}
	preflightCommit := probeCommitUnknownAt(rootFD)
	preflightStaging := probeNonemptyDirectoryAt(rootFD, ".staging", ErrStagingUnknown)
	preflightClaim := probeNonemptyDirectoryAt(rootFD, ".claim-staging", ErrClaimUnknown)
	preflightUnknown := errors.Join(preflightCommit, preflightStaging, preflightClaim)
	configBytes, err := readSmallFileAt(rootFD, "backend.json")
	if err != nil {
		return nil, errors.Join(preflightUnknown, err)
	}
	var config referenceBackendConfig
	if err := decodeCanonical(configBytes, &config); err != nil || config.Schema != referenceBackendSchema && config.Schema != legacyReferenceBackendSchema || !validID(config.BackendID) ||
		config.BackendKind != "reference-filesystem" || !config.CreateOnly || !config.ImmutableReadback || !config.ClaimOnce || config.OffHost || config.ProductionCapable {
		return nil, errors.Join(preflightUnknown, ErrInvalidRecord)
	}
	legacyReadbackOnly := config.Schema == legacyReferenceBackendSchema
	expectedRoot := []string{".claim-staging", ".commit-staging", ".staging", "artifacts", "backend.json", "claims", "commits"}
	if legacyReadbackOnly {
		expectedRoot = []string{".claim-staging", ".staging", "artifacts", "backend.json", "claims"}
	}
	if err := exactMembersAt(rootFD, expectedRoot); err != nil {
		return nil, errors.Join(preflightUnknown, err)
	}
	commitIntent := ""
	var reconcileIntent commitIntentRecord
	pendingCommit := false
	if legacyReadbackOnly {
		if reconcileArtifactID != "" {
			return nil, errors.Join(preflightUnknown, ErrReferenceOnly)
		}
	} else {
		if reconcileArtifactID != "" {
			if !validHash(reconcilePolicySHA256) {
				return nil, errors.Join(preflightUnknown, ErrInvalidRecord)
			}
			if err := validateReconcileAttemptPolicyAt(rootFD, reconcileArtifactID, config.BackendID, reconcilePolicySHA256); err != nil {
				if errors.Is(err, errReconcileInput) {
					return nil, errors.Join(preflightStaging, preflightClaim, ErrArtifactTampered, err)
				}
				return nil, errors.Join(preflightUnknown, ErrCommitUnknown, err)
			}
			if err := recoverStagedCommitIntentAt(rootFD, reconcileArtifactID, config.BackendID); err != nil {
				return nil, errors.Join(preflightUnknown, ErrCommitUnknown, err)
			}
		}
		commitIntent, reconcileIntent, pendingCommit, err = classifyCommitJournalAt(rootFD, reconcileArtifactID, config.BackendID)
		if err != nil {
			if errors.Is(err, errClaimClosure) {
				return nil, errors.Join(preflightStaging, preflightClaim, err)
			}
			return nil, errors.Join(preflightUnknown, ErrCommitUnknown, err)
		}
		preflightUnknown = errors.Join(preflightStaging, preflightClaim)
	}
	pendingCommitErr := error(nil)
	if pendingCommit {
		pendingCommitErr = ErrCommitUnknown
		preflightUnknown = preflightClaim
	}
	reconcileFinalSource := false
	if !legacyReadbackOnly {
		commitStagingFD, err := openDirectoryAt(rootFD, ".commit-staging")
		if err != nil {
			return nil, errors.Join(preflightUnknown, pendingCommitErr, ErrCommitUnknown, err)
		}
		expectedCommitStaging := []string(nil)
		if reconcileArtifactID != "" && commitIntent != "" {
			finalStageName := reconcileIntent.StageID + commitFinalSuffix
			if absent, absentErr := absentAt(commitStagingFD, finalStageName); absentErr != nil {
				unix.Close(commitStagingFD)
				return nil, errors.Join(preflightUnknown, pendingCommitErr, ErrCommitUnknown, absentErr)
			} else if !absent {
				expectedCommitStaging = []string{finalStageName}
				reconcileFinalSource = true
			}
		}
		if err := exactMembersAt(commitStagingFD, expectedCommitStaging); err != nil {
			unix.Close(commitStagingFD)
			return nil, errors.Join(preflightUnknown, pendingCommitErr, ErrCommitUnknown, err)
		}
		commitStagingSyncErr := journalFsync(commitStagingFD)
		commitStagingAfterErr := exactMembersAt(commitStagingFD, expectedCommitStaging)
		commitStagingCloseErr := unix.Close(commitStagingFD)
		if commitStagingSyncErr != nil || commitStagingAfterErr != nil || commitStagingCloseErr != nil {
			return nil, errors.Join(preflightUnknown, pendingCommitErr, ErrCommitUnknown, commitStagingSyncErr, commitStagingAfterErr, commitStagingCloseErr)
		}
	}
	stagingFD, err := openDirectoryAt(rootFD, ".staging")
	if err != nil {
		return nil, errors.Join(preflightUnknown, err)
	}
	expectedStaging := []string(nil)
	if reconcileArtifactID != "" && pendingCommit {
		stageAbsent, stageErr := absentAt(stagingFD, reconcileIntent.StageID)
		if stageErr != nil {
			unix.Close(stagingFD)
			return nil, errors.Join(preflightUnknown, ErrCommitUnknown, stageErr)
		}
		if !stageAbsent {
			expectedStaging = []string{reconcileIntent.StageID}
		}
	}
	if err := exactMembersAt(stagingFD, expectedStaging); err != nil {
		unix.Close(stagingFD)
		if pendingCommit {
			return nil, errors.Join(preflightUnknown, ErrCommitUnknown, ErrStagingUnknown, err)
		}
		return nil, errors.Join(preflightUnknown, ErrStagingUnknown, err)
	}
	stagingSyncErr := unix.Fsync(stagingFD)
	stagingAfterErr := exactMembersAt(stagingFD, expectedStaging)
	if stagingSyncErr != nil || stagingAfterErr != nil {
		unix.Close(stagingFD)
		if pendingCommit {
			return nil, errors.Join(preflightUnknown, ErrCommitUnknown, ErrStagingUnknown, stagingSyncErr, stagingAfterErr)
		}
		return nil, errors.Join(preflightUnknown, ErrStagingUnknown, stagingSyncErr, stagingAfterErr)
	}
	claimStagingFD, err := openDirectoryAt(rootFD, ".claim-staging")
	if err != nil {
		unix.Close(stagingFD)
		return nil, errors.Join(preflightUnknown, pendingCommitErr, ErrClaimUnknown, err)
	}
	if err := exactMembersAt(claimStagingFD, nil); err != nil {
		unix.Close(stagingFD)
		unix.Close(claimStagingFD)
		return nil, errors.Join(preflightUnknown, pendingCommitErr, ErrClaimUnknown, err)
	}
	claimsFD, err := openDirectoryAt(rootFD, "claims")
	if err != nil {
		unix.Close(stagingFD)
		unix.Close(claimStagingFD)
		return nil, errors.Join(preflightUnknown, pendingCommitErr, ErrClaimUnknown, err)
	}
	claimsBefore, beforeErr := privateDirectorySnapshotAt(claimsFD)
	claimsSyncErr := claimFsync(claimsFD)
	claimStagingSyncErr := error(nil)
	if claimsSyncErr == nil {
		claimStagingSyncErr = claimFsync(claimStagingFD)
	}
	claimValidationErr := error(nil)
	if !legacyReadbackOnly {
		claimValidationErr = validateReferenceClaimsAt(rootFD, claimsFD, config.BackendID)
	}
	claimStagingAfterErr := exactMembersAt(claimStagingFD, nil)
	claimsAfter, afterErr := privateDirectorySnapshotAt(claimsFD)
	claimCloseErr := errors.Join(unix.Close(claimsFD), unix.Close(claimStagingFD))
	if beforeErr != nil || claimStagingSyncErr != nil || claimsSyncErr != nil || claimValidationErr != nil || claimStagingAfterErr != nil || afterErr != nil || claimCloseErr != nil || !equalStringMaps(claimsBefore, claimsAfter) {
		unix.Close(stagingFD)
		if claimValidationErr != nil && claimStagingSyncErr == nil && claimsSyncErr == nil && claimStagingAfterErr == nil && afterErr == nil && claimCloseErr == nil && equalStringMaps(claimsBefore, claimsAfter) {
			return nil, errors.Join(preflightUnknown, pendingCommitErr, claimValidationErr)
		}
		return nil, errors.Join(preflightUnknown, pendingCommitErr, ErrClaimUnknown, ErrArtifactTampered, beforeErr, claimStagingSyncErr, claimsSyncErr, claimValidationErr, claimStagingAfterErr, afterErr, claimCloseErr)
	}
	if pendingCommit && reconcileArtifactID == "" {
		unix.Close(stagingFD)
		return nil, errors.Join(preflightUnknown, ErrCommitUnknown)
	}
	if reconcileArtifactID != "" && commitIntent == "" {
		unix.Close(stagingFD)
		return nil, errors.Join(preflightUnknown, ErrCommitUnknown)
	}
	if reconcileArtifactID != "" && pendingCommit {
		if err := recoverPendingPublicationAt(rootFD, stagingFD, reconcileIntent, config.BackendID); err != nil {
			unix.Close(stagingFD)
			return nil, errors.Join(preflightUnknown, ErrCommitUnknown, err)
		}
	}
	if err := unix.Close(stagingFD); err != nil {
		return nil, errors.Join(preflightUnknown, err)
	}
	for _, name := range []string{"artifacts"} {
		fd, err := openDirectoryAt(rootFD, name)
		if err != nil {
			return nil, errors.Join(preflightUnknown, err)
		}
		if err := unix.Close(fd); err != nil {
			return nil, errors.Join(preflightUnknown, err)
		}
	}
	keepOpen = true
	return &ReferenceBackend{
		rootFD: rootFD, config: config, reconcileCommitIntent: commitIntent, reconcileIntent: reconcileIntent,
		reconcilePending:   pendingCommit || reconcileFinalSource,
		legacyReadbackOnly: legacyReadbackOnly,
	}, nil
}

func probeNonemptyDirectoryAt(rootFD int, name string, unknown error) error {
	fd, err := openDirectoryAt(rootFD, name)
	if errors.Is(err, unix.ENOENT) {
		return nil
	}
	if err != nil {
		return errors.Join(unknown, err)
	}
	defer unix.Close(fd)
	entries, err := directoryEntriesAt(fd)
	if err != nil || len(entries) != 0 {
		return errors.Join(unknown, err)
	}
	return nil
}

func probeCommitUnknownAt(rootFD int) error {
	commitsFD, err := openDirectoryAt(rootFD, "commits")
	if err != nil && !errors.Is(err, unix.ENOENT) {
		return errors.Join(ErrCommitUnknown, err)
	}
	if err == nil {
		defer unix.Close(commitsFD)
		entries, readErr := directoryEntriesAt(commitsFD)
		if readErr != nil {
			return errors.Join(ErrCommitUnknown, readErr)
		}
		if len(entries) != 0 {
			// Until the full V2 classifier has authenticated every pair, any visible
			// journal is conservatively unknown. This also prevents config downgrade
			// or corruption from hiding durable V2 evidence.
			return ErrCommitUnknown
		}
	}
	commitStagingFD, err := openDirectoryAt(rootFD, ".commit-staging")
	if errors.Is(err, unix.ENOENT) {
		return nil
	}
	if err != nil {
		return errors.Join(ErrCommitUnknown, err)
	}
	defer unix.Close(commitStagingFD)
	staged, err := directoryEntriesAt(commitStagingFD)
	if err != nil || len(staged) != 0 {
		return errors.Join(ErrCommitUnknown, err)
	}
	return nil
}

func ReconcileReferenceCommit(ctx context.Context, root string, expectedPolicy, registryBytes []byte, identity *X25519Identity) (VerifyResult, error) {
	preflightErr := ProbeReferenceBackendUnknown(root)
	if preflightErr != nil && !referenceUnknownOnly(preflightErr) {
		return VerifyResult{}, preflightErr
	}
	if ctx == nil {
		return VerifyResult{}, errors.Join(preflightErr, ErrInvalidRecord)
	}
	if err := contextError(ctx); err != nil {
		return VerifyResult{}, errors.Join(preflightErr, err)
	}
	policy, err := DecodePolicy(expectedPolicy)
	if err != nil {
		return VerifyResult{}, errors.Join(preflightErr, err)
	}
	registry, err := DecodeKeyRegistry(registryBytes)
	if err != nil {
		return VerifyResult{}, errors.Join(preflightErr, err)
	}
	if _, err := policyRecipients(policy, registry, false); err != nil {
		return VerifyResult{}, errors.Join(preflightErr, err)
	}
	if _, err := registrySigningPublicKey(registry, policy.SigningKeyID); err != nil {
		return VerifyResult{}, errors.Join(preflightErr, err)
	}
	if err := validateIdentity(policy, registry, identity); err != nil {
		return VerifyResult{}, errors.Join(preflightErr, err)
	}
	if errors.Is(preflightErr, ErrClaimUnknown) {
		return VerifyResult{}, preflightErr
	}
	backend, err := openReferenceBackend(root, policy.ArtifactID, HashCanonical(expectedPolicy))
	if err != nil {
		return VerifyResult{}, errors.Join(preflightErr, err)
	}
	defer backend.Close()
	service, err := NewService(backend, registryBytes)
	if err != nil {
		if backend.reconcilePending {
			return VerifyResult{}, errors.Join(preflightErr, ErrCommitUnknown, err)
		}
		return VerifyResult{}, errors.Join(preflightErr, err)
	}
	verified, err := service.Check(ctx, expectedPolicy, identity)
	if err != nil {
		if backend.reconcilePending {
			return VerifyResult{}, errors.Join(preflightErr, ErrCommitUnknown, err)
		}
		return VerifyResult{}, errors.Join(preflightErr, err)
	}
	return verified, nil
}

func referenceUnknownOnly(err error) bool {
	if err == nil || err == ErrCommitUnknown || err == ErrStagingUnknown || err == ErrClaimUnknown {
		return true
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		for _, nested := range joined.Unwrap() {
			if !referenceUnknownOnly(nested) {
				return false
			}
		}
		return true
	}
	return false
}

func (*ReferenceBackend) backupArtifactBackend() {}

func (backend *ReferenceBackend) Close() error {
	if backend == nil {
		return nil
	}
	if !backend.operationMu.TryLock() {
		return ErrBackendBusy
	}
	defer backend.operationMu.Unlock()
	backend.mu.Lock()
	defer backend.mu.Unlock()
	if backend.rootFD < 0 {
		return nil
	}
	err := unix.Close(backend.rootFD)
	backend.rootFD = -1
	return err
}

func (backend *ReferenceBackend) startOperation() (int, error) {
	if backend == nil || !backend.operationMu.TryLock() {
		return -1, ErrBackendBusy
	}
	rootFD, err := backend.duplicateRoot()
	if err != nil {
		backend.operationMu.Unlock()
		return -1, err
	}
	return rootFD, nil
}

func (backend *ReferenceBackend) finishOperation() {
	backend.operationMu.Unlock()
}

func (backend *ReferenceBackend) duplicateRoot() (int, error) {
	backend.mu.Lock()
	defer backend.mu.Unlock()
	if backend.unknownErr != nil {
		return -1, backend.unknownErr
	}
	if backend.rootFD < 0 {
		return -1, os.ErrClosed
	}
	fd, err := unix.FcntlInt(uintptr(backend.rootFD), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return -1, err
	}
	if err := validatePrivateDirectoryFD(fd); err != nil {
		unix.Close(fd)
		return -1, err
	}
	return fd, nil
}

func (backend *ReferenceBackend) markUnknown(err error) {
	backend.mu.Lock()
	defer backend.mu.Unlock()
	if backend.unknownErr == nil {
		backend.unknownErr = err
	}
}

func (backend *ReferenceBackend) Capabilities(ctx context.Context) (BackendCapabilities, error) {
	if err := contextError(ctx); err != nil {
		return BackendCapabilities{}, err
	}
	rootFD, err := backend.startOperation()
	if err != nil {
		return BackendCapabilities{}, err
	}
	defer backend.finishOperation()
	unix.Close(rootFD)
	return BackendCapabilities{
		BackendID: backend.config.BackendID, BackendKind: backend.config.BackendKind,
		CreateOnly: true, ImmutableReadback: true, ClaimOnce: true, OffHost: false, ProductionCapable: false,
	}, nil
}

func (backend *ReferenceBackend) BeginCreate(ctx context.Context, requestBytes []byte) (sessionResult CreateSession, readyResult []byte, resultErr error) {
	if err := contextError(ctx); err != nil {
		return nil, nil, err
	}
	request, err := decodeCreateRequest(requestBytes)
	if err != nil || request.BackendID != backend.config.BackendID {
		return nil, nil, ErrInvalidRecord
	}
	if backend.legacyReadbackOnly {
		return nil, nil, ErrReferenceOnly
	}
	if backend.reconcileCommitIntent != "" {
		return nil, nil, ErrCommitUnknown
	}
	rootFD, err := backend.startOperation()
	if err != nil {
		return nil, nil, err
	}
	operationOwned := true
	defer func() {
		if operationOwned {
			backend.finishOperation()
		}
	}()
	stagingFD, err := openDirectoryAt(rootFD, ".staging")
	if err != nil {
		unix.Close(rootFD)
		return nil, nil, err
	}
	artifactsFD, err := openDirectoryAt(rootFD, "artifacts")
	if err != nil {
		unix.Close(stagingFD)
		unix.Close(rootFD)
		return nil, nil, err
	}
	commitsFD, err := openDirectoryAt(rootFD, "commits")
	if err != nil {
		closeFDs(artifactsFD, stagingFD, rootFD)
		return nil, nil, err
	}
	commitStageFD, err := openDirectoryAt(rootFD, ".commit-staging")
	if err != nil {
		closeFDs(commitsFD, artifactsFD, stagingFD, rootFD)
		return nil, nil, err
	}
	if existsAt(artifactsFD, request.ArtifactID) {
		closeFDs(commitStageFD, commitsFD, artifactsFD, stagingFD, rootFD)
		return nil, nil, ErrArtifactExists
	}
	claimsFD, err := openDirectoryAt(rootFD, "claims")
	if err != nil {
		closeFDs(commitStageFD, commitsFD, artifactsFD, stagingFD, rootFD)
		return nil, nil, err
	}
	if existsAt(claimsFD, request.ArtifactID+".json") {
		closeFDs(claimsFD, commitStageFD, commitsFD, artifactsFD, stagingFD, rootFD)
		return nil, nil, ErrArtifactExists
	}
	if err := unix.Close(claimsFD); err != nil {
		closeFDs(commitStageFD, commitsFD, artifactsFD, stagingFD, rootFD)
		return nil, nil, err
	}
	stageID, err := randomID()
	if err != nil {
		closeFDs(commitStageFD, commitsFD, artifactsFD, stagingFD, rootFD)
		return nil, nil, err
	}
	if err := unix.Mkdirat(stagingFD, stageID, 0o700); err != nil {
		closeFDs(commitStageFD, commitsFD, artifactsFD, stagingFD, rootFD)
		return nil, nil, fmt.Errorf("backupartifact: create staging directory: %w", err)
	}
	stageFD, err := openDirectoryAt(stagingFD, stageID)
	if err != nil {
		cleanupErr := removeEmptyArtifactStage(stagingFD, stageID)
		closeFDs(commitStageFD, commitsFD, artifactsFD, stagingFD, rootFD)
		if cleanupErr != nil {
			backend.markUnknown(ErrStagingUnknown)
			return nil, nil, errors.Join(ErrStagingUnknown, err, cleanupErr)
		}
		return nil, nil, err
	}
	ciphertextFD, err := openCreateOnlyFileAt(stageFD, "ciphertext.age")
	if err != nil {
		closeFDs(stageFD)
		cleanupErr := removeEmptyArtifactStage(stagingFD, stageID)
		closeFDs(commitStageFD, commitsFD, artifactsFD, stagingFD, rootFD)
		if cleanupErr != nil {
			backend.markUnknown(ErrStagingUnknown)
			return nil, nil, errors.Join(ErrStagingUnknown, err, cleanupErr)
		}
		return nil, nil, err
	}
	session := &referenceCreateSession{
		backend: backend, artifactID: request.ArtifactID, createRequest: append([]byte(nil), requestBytes...), stageID: stageID,
		rootFD: rootFD, stagingFD: stagingFD, artifactsFD: artifactsFD, commitsFD: commitsFD, commitStageFD: commitStageFD, stageFD: stageFD,
		ciphertext: os.NewFile(uintptr(ciphertextFD), "ciphertext.age"),
	}
	operationOwned = false
	readyBytes, err := encodeCreateReady(CreateReady{
		ArtifactID: request.ArtifactID, BackendID: backend.config.BackendID, ProductionCapable: false,
		RequestSHA256: HashCanonical(requestBytes), Schema: CreateReadySchema, StageID: stageID,
	})
	if err != nil {
		if abortErr := session.Abort(); abortErr != nil {
			return nil, nil, errors.Join(abortErr, err)
		}
		return nil, nil, err
	}
	if err := unix.Fsync(stageFD); err != nil {
		if abortErr := session.Abort(); abortErr != nil {
			return nil, nil, errors.Join(abortErr, err)
		}
		return nil, nil, fmt.Errorf("backupartifact: synchronize staging contents: %w", err)
	}
	if err := unix.Fsync(stagingFD); err != nil {
		if abortErr := session.Abort(); abortErr != nil {
			return nil, nil, errors.Join(abortErr, err)
		}
		return nil, nil, fmt.Errorf("backupartifact: synchronize staging creation: %w", err)
	}
	return session, readyBytes, nil
}

func (session *referenceCreateSession) Write(data []byte) (int, error) {
	if session == nil || session.closed || session.ciphertext == nil {
		return 0, os.ErrClosed
	}
	remaining := uint64(maxArtifactCiphertextBytes) - session.written
	if uint64(len(data)) > remaining {
		return 0, ErrArtifactTampered
	}
	written, err := session.ciphertext.Write(data)
	session.written += uint64(written)
	return written, err
}

func (session *referenceCreateSession) Close() error {
	if session == nil || session.closed {
		return nil
	}
	session.closed = true
	if err := session.ciphertext.Sync(); err != nil {
		return errors.Join(err, session.ciphertext.Close())
	}
	return session.ciphertext.Close()
}

func (session *referenceCreateSession) Abort() error {
	if session == nil {
		return nil
	}
	if session.commitStarted || session.committed {
		session.backend.markUnknown(ErrCommitUnknown)
		session.releaseHandles()
		return ErrCommitUnknown
	}
	if session.aborted {
		return nil
	}
	if session.abortErr != nil {
		return session.abortErr
	}
	if session.rootFD < 0 {
		session.abortErr = ErrStagingUnknown
		return session.abortErr
	}
	var cleanupErr error
	if !session.closed && session.ciphertext != nil {
		_ = session.ciphertext.Close()
		session.closed = true
	}
	for _, member := range artifactMembers {
		if err := abortUnlinkAt(session.stageFD, member, 0); err != nil && !errors.Is(err, unix.ENOENT) {
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("remove staging member %s: %w", member, err))
		}
	}
	removeErr := abortUnlinkAt(session.stagingFD, session.stageID, unix.AT_REMOVEDIR)
	if removeErr != nil {
		cleanupErr = errors.Join(cleanupErr, fmt.Errorf("remove staging directory: %w", removeErr))
	}
	stageAbsent, stageProofErr := absentAt(session.stagingFD, session.stageID)
	intentAbsent, intentProofErr := absentAt(session.commitsFD, session.stageID+commitIntentSuffix)
	stagingSyncErr := abortFsync(session.stagingFD)
	commitsSyncErr := abortFsync(session.commitsFD)
	if stageProofErr != nil || intentProofErr != nil || stagingSyncErr != nil || commitsSyncErr != nil {
		cleanupErr = errors.Join(cleanupErr, stageProofErr, intentProofErr, stagingSyncErr, commitsSyncErr)
	}
	if !stageAbsent || !intentAbsent {
		cleanupErr = errors.Join(cleanupErr, ErrArtifactTampered)
	}
	if stageAbsent && intentAbsent && stageProofErr == nil && intentProofErr == nil && stagingSyncErr == nil && commitsSyncErr == nil {
		// Parent synchronization plus path absence supersedes member-level
		// cleanup acknowledgement errors.
		cleanupErr = nil
	}
	if cleanupErr != nil {
		session.abortErr = errors.Join(ErrStagingUnknown, cleanupErr)
		session.backend.markUnknown(ErrStagingUnknown)
		session.releaseHandles()
		return session.abortErr
	}
	session.releaseHandles()
	session.aborted = true
	return nil
}

func (session *referenceCreateSession) Commit(ctx context.Context, policyBytes, envelopeBytes, signatureBytes []byte) ([]byte, error) {
	if session == nil || !session.closed || session.committed {
		return nil, ErrInvalidRecord
	}
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	policy, err := DecodePolicy(policyBytes)
	if err != nil || policy.ArtifactID != session.artifactID {
		return nil, ErrInvalidRecord
	}
	envelope, err := decodeEnvelope(envelopeBytes)
	if err != nil {
		return nil, err
	}
	signature, err := decodeSignature(signatureBytes)
	if err != nil {
		return nil, err
	}
	request, err := decodeCreateRequest(session.createRequest)
	if err != nil || request.ArtifactID != policy.ArtifactID || request.PolicySHA256 != HashCanonical(policyBytes) ||
		envelope.ArtifactID != policy.ArtifactID || envelope.PolicySHA256 != HashCanonical(policyBytes) || envelope.PayloadSHA256 != policy.PayloadSHA256 || envelope.PayloadSize != policy.PayloadSize ||
		signature.EnvelopeSHA256 != HashCanonical(envelopeBytes) || signature.KeyID != policy.SigningKeyID {
		return nil, ErrArtifactTampered
	}
	digest, size, err := hashFileAt(session.stageFD, "ciphertext.age")
	if err != nil || digest != envelope.CiphertextSHA256 || size != envelope.CiphertextSize || size != session.written {
		return nil, ErrArtifactTampered
	}
	for name, data := range map[string][]byte{
		"create-request.json": session.createRequest, "policy.json": policyBytes, "envelope.json": envelopeBytes, "signature.json": signatureBytes,
	} {
		if err := writeCreateOnlyAt(session.stageFD, name, data); err != nil {
			return nil, err
		}
	}
	receipt := StorageReceipt{
		ArtifactID: policy.ArtifactID, BackendID: session.backend.config.BackendID, BackendKind: "reference-filesystem",
		CiphertextSHA256: digest, CiphertextSize: size, CreateRequestSHA256: HashCanonical(session.createRequest),
		EnvelopeSHA256: HashCanonical(envelopeBytes), PolicySHA256: HashCanonical(policyBytes), ProductionCapable: false,
		Schema: ReceiptSchema, SignatureSHA256: HashCanonical(signatureBytes),
		StorageRevision: hashParts(session.createRequest, policyBytes, envelopeBytes, signatureBytes, []byte(digest)),
	}
	receiptBytes, err := encodeReceipt(receipt)
	if err != nil {
		return nil, err
	}
	if err := writeCreateOnlyAt(session.stageFD, "receipt.json", receiptBytes); err != nil {
		return nil, err
	}
	if err := exactMembersAt(session.stageFD, artifactMembers); err != nil {
		return nil, err
	}
	if err := unix.Fsync(session.stageFD); err != nil {
		return nil, fmt.Errorf("backupartifact: synchronize staging directory: %w", err)
	}
	intent := commitIntentRecord{
		ArtifactID: session.artifactID, CreateRequestSHA256: HashCanonical(session.createRequest), PolicySHA256: HashCanonical(policyBytes),
		ReceiptSHA256: HashCanonical(receiptBytes), Schema: commitIntentSchema, StageID: session.stageID, StorageRevision: receipt.StorageRevision,
	}
	var stageStat unix.Stat_t
	if err := unix.Fstat(session.stageFD, &stageStat); err != nil || stageStat.Dev == 0 || stageStat.Ino == 0 {
		return nil, ErrArtifactTampered
	}
	intent.ArtifactDevice = uint64(stageStat.Dev)
	intent.ArtifactInode = stageStat.Ino
	intentBytes, err := json.Marshal(intent)
	if err != nil {
		return nil, err
	}
	session.commitIntent = session.stageID + commitIntentSuffix
	session.intentBytes = append([]byte(nil), intentBytes...)
	session.commitStarted = true
	if err := publishCommitIntentAt(session.commitStageFD, session.commitsFD, session.commitIntent, intentBytes); err != nil {
		return nil, session.commitUnknown(fmt.Errorf("persist commit intent: %w", err))
	}
	if err := renameNoReplace(session.stagingFD, session.stageID, session.artifactsFD, session.artifactID, unix.RENAME_NOREPLACE); err != nil {
		return nil, session.commitUnknown(fmt.Errorf("publish artifact: %w", err))
	}
	session.committed = true
	var syncErr error
	destinationSyncErr, sourceSyncErr := syncRenameParents(session.artifactsFD, session.stagingFD, unix.Fsync)
	if destinationSyncErr != nil {
		syncErr = errors.Join(syncErr, fmt.Errorf("synchronize artifact destination: %w", destinationSyncErr))
	}
	if sourceSyncErr != nil {
		syncErr = errors.Join(syncErr, fmt.Errorf("synchronize artifact staging parent: %w", sourceSyncErr))
	}
	_, validationErr := validateArtifactAt(session.artifactsFD, intent, session.backend.config.BackendID)
	sourceAbsent, absenceErr := absentAt(session.stagingFD, session.stageID)
	if validationErr != nil || absenceErr != nil || !sourceAbsent {
		syncErr = errors.Join(syncErr, ErrArtifactTampered, validationErr, absenceErr)
	}
	if syncErr != nil {
		return nil, session.commitUnknown(syncErr)
	}
	return receiptBytes, nil
}

func (session *referenceCreateSession) FinalizeCommit(valid bool) error {
	if session == nil || !session.committed || session.finalized || session.released || session.commitIntent == "" {
		return ErrInvalidRecord
	}
	if !valid {
		return session.commitUnknown(ErrArtifactTampered)
	}
	intentBytes, err := readSmallFileAt(session.commitsFD, session.commitIntent)
	if err != nil || !equalBytes(intentBytes, session.intentBytes) {
		return session.commitUnknown(errors.Join(ErrArtifactTampered, err))
	}
	session.finalized = true
	session.backend.markUnknown(ErrCommitUnknown)
	session.releaseHandles()
	return nil
}

func (session *referenceCreateSession) commitUnknown(err error) error {
	session.backend.markUnknown(ErrCommitUnknown)
	session.releaseHandles()
	return errors.Join(ErrCommitUnknown, err)
}

func (session *referenceCreateSession) releaseHandles() {
	if session == nil || session.released {
		return
	}
	session.released = true
	closeFDs(session.stageFD, session.commitStageFD, session.commitsFD, session.artifactsFD, session.stagingFD, session.rootFD)
	session.stageFD = -1
	session.commitsFD = -1
	session.commitStageFD = -1
	session.artifactsFD = -1
	session.stagingFD = -1
	session.rootFD = -1
	session.backend.finishOperation()
}

func (backend *ReferenceBackend) Readback(ctx context.Context, requestBytes []byte) (readbackResult Readback, resultErr error) {
	if err := contextError(ctx); err != nil {
		return Readback{}, err
	}
	request, err := decodeReadbackRequest(requestBytes)
	if err != nil || request.BackendID != backend.config.BackendID {
		return Readback{}, ErrInvalidRecord
	}
	rootFD, err := backend.startOperation()
	if err != nil {
		return Readback{}, err
	}
	operationOwned := true
	defer func() {
		if operationOwned {
			backend.finishOperation()
		}
	}()
	artifactsFD, err := openDirectoryAt(rootFD, "artifacts")
	if err != nil {
		unix.Close(rootFD)
		return Readback{}, err
	}
	artifactFD, err := openDirectoryAt(artifactsFD, request.ArtifactID)
	if err != nil {
		closeFDs(artifactsFD, rootFD)
		if errors.Is(err, unix.ENOENT) {
			return Readback{}, ErrArtifactNotFound
		}
		return Readback{}, err
	}
	var artifactStat unix.Stat_t
	if err := unix.Fstat(artifactFD, &artifactStat); err != nil {
		closeFDs(artifactFD, artifactsFD, rootFD)
		return Readback{}, ErrArtifactTampered
	}
	if err := exactMembersAt(artifactFD, artifactMembers); err != nil {
		closeFDs(artifactFD, artifactsFD, rootFD)
		return Readback{}, err
	}
	createRequest, err := readSmallFileAt(artifactFD, "create-request.json")
	if err != nil {
		closeFDs(artifactFD, artifactsFD, rootFD)
		return Readback{}, err
	}
	policyBytes, err := readSmallFileAt(artifactFD, "policy.json")
	if err != nil {
		closeFDs(artifactFD, artifactsFD, rootFD)
		return Readback{}, err
	}
	envelopeBytes, err := readSmallFileAt(artifactFD, "envelope.json")
	if err != nil {
		closeFDs(artifactFD, artifactsFD, rootFD)
		return Readback{}, err
	}
	signatureBytes, err := readSmallFileAt(artifactFD, "signature.json")
	if err != nil {
		closeFDs(artifactFD, artifactsFD, rootFD)
		return Readback{}, err
	}
	receiptBytes, err := readSmallFileAt(artifactFD, "receipt.json")
	if err != nil {
		closeFDs(artifactFD, artifactsFD, rootFD)
		return Readback{}, err
	}
	policy, policyErr := DecodePolicy(policyBytes)
	envelope, envelopeErr := decodeEnvelope(envelopeBytes)
	signature, signatureErr := decodeSignature(signatureBytes)
	receipt, receiptErr := decodeReceipt(receiptBytes)
	storedRequest, createErr := decodeCreateRequest(createRequest)
	if policyErr != nil || envelopeErr != nil || signatureErr != nil || receiptErr != nil || createErr != nil ||
		policy.ArtifactID != request.ArtifactID || request.PolicySHA256 != HashCanonical(policyBytes) ||
		storedRequest.ArtifactID != request.ArtifactID || storedRequest.BackendID != backend.config.BackendID || storedRequest.PolicySHA256 != HashCanonical(policyBytes) ||
		envelope.ArtifactID != policy.ArtifactID || envelope.PolicySHA256 != HashCanonical(policyBytes) || envelope.PayloadSHA256 != policy.PayloadSHA256 || envelope.PayloadSize != policy.PayloadSize ||
		signature.EnvelopeSHA256 != HashCanonical(envelopeBytes) || signature.KeyID != policy.SigningKeyID ||
		receipt.ArtifactID != request.ArtifactID || receipt.BackendID != backend.config.BackendID || receipt.BackendKind != backend.config.BackendKind || receipt.ProductionCapable || receipt.CreateRequestSHA256 != HashCanonical(createRequest) ||
		receipt.EnvelopeSHA256 != HashCanonical(envelopeBytes) || receipt.PolicySHA256 != HashCanonical(policyBytes) || receipt.SignatureSHA256 != HashCanonical(signatureBytes) ||
		receipt.CiphertextSHA256 != envelope.CiphertextSHA256 || receipt.CiphertextSize != envelope.CiphertextSize ||
		receipt.StorageRevision != hashParts(createRequest, policyBytes, envelopeBytes, signatureBytes, []byte(receipt.CiphertextSHA256)) {
		closeFDs(artifactFD, artifactsFD, rootFD)
		return Readback{}, ErrArtifactTampered
	}
	ciphertextFD, stat, err := openPrivateFileAt(artifactFD, "ciphertext.age", 0)
	if err != nil || stat.Size <= 0 || uint64(stat.Size) != envelope.CiphertextSize || uint64(stat.Size) != receipt.CiphertextSize {
		if err == nil {
			unix.Close(ciphertextFD)
		}
		closeFDs(artifactFD, artifactsFD, rootFD)
		return Readback{}, ErrArtifactTampered
	}
	claimsFD, err := openDirectoryAt(rootFD, "claims")
	if err != nil {
		unix.Close(ciphertextFD)
		closeFDs(artifactFD, artifactsFD, rootFD)
		return Readback{}, err
	}
	responseBytes, err := encodeReadbackResponse(ReadbackResponse{
		ArtifactID: request.ArtifactID, BackendID: backend.config.BackendID, ProductionCapable: false,
		ReceiptSHA256: HashCanonical(receiptBytes), RequestSHA256: HashCanonical(requestBytes), Schema: ReadbackResponseSchema,
		StorageRevision: receipt.StorageRevision,
	})
	if err != nil {
		unix.Close(ciphertextFD)
		closeFDs(claimsFD, artifactFD, artifactsFD, rootFD)
		return Readback{}, err
	}
	closeFDs(artifactsFD)
	var closeClaims sync.Once
	closeClaimsFD := func() error {
		closeClaims.Do(func() {
			closeFDs(claimsFD, artifactFD, rootFD)
			backend.finishOperation()
		})
		return nil
	}
	finalizeRead := func() error {
		var ciphertextAfter, artifactAfter unix.Stat_t
		if err := unix.Fstat(ciphertextFD, &ciphertextAfter); err != nil || !sameLinuxFile(stat, ciphertextAfter) || hasLinuxACL(ciphertextFD) ||
			unix.Fstat(artifactFD, &artifactAfter) != nil || !sameLinuxFile(artifactStat, artifactAfter) || hasLinuxACL(artifactFD) || exactMembersAt(artifactFD, artifactMembers) != nil {
			return ErrArtifactTampered
		}
		for name, expected := range map[string][]byte{
			"create-request.json": createRequest, "policy.json": policyBytes, "envelope.json": envelopeBytes,
			"signature.json": signatureBytes, "receipt.json": receiptBytes,
		} {
			actual, err := readSmallFileAt(artifactFD, name)
			if err != nil || !equalBytes(actual, expected) {
				return ErrArtifactTampered
			}
		}
		if backend.reconcilePending {
			if err := backend.finalizeReconciledCommit(rootFD, artifactFD, artifactStat, createRequest, policyBytes, receiptBytes); err != nil {
				backend.markUnknown(ErrCommitUnknown)
				return err
			}
		}
		return nil
	}
	claim := func(claimCtx context.Context, claimBytes []byte) ([]byte, error) {
		if err := contextError(claimCtx); err != nil {
			return nil, err
		}
		var claim Claim
		if err := decodeCanonical(claimBytes, &claim); err != nil {
			return nil, err
		}
		if err := claim.validate(); err != nil || claim.ArtifactID != request.ArtifactID || claim.BackendID != backend.config.BackendID ||
			claim.ReadbackResponseSHA256 != HashCanonical(responseBytes) || claim.ReceiptSHA256 != HashCanonical(receiptBytes) ||
			claim.RegistrySHA256 != request.RegistrySHA256 || claim.StorageRevision != receipt.StorageRevision || !policyHasRecipient(policy, claim.IdentityKeyID) {
			return nil, ErrArtifactTampered
		}
		claimResponse, err := encodeClaimResponse(ClaimResponse{
			ArtifactID: claim.ArtifactID, BackendID: backend.config.BackendID, ClaimID: claim.ClaimID, ProductionCapable: false,
			RequestSHA256: HashCanonical(claimBytes), Schema: ClaimResponseSchema, StorageRevision: receipt.StorageRevision,
		})
		if err != nil {
			return nil, err
		}
		if err := publishClaim(claimsFD, claim, claimBytes, requestBytes, responseBytes, backend.legacyReadbackOnly); err != nil {
			if errors.Is(err, ErrClaimUnknown) {
				backend.markUnknown(ErrClaimUnknown)
			}
			return nil, err
		}
		return claimResponse, nil
	}
	readback := Readback{
		CreateRequest: createRequest, Policy: policyBytes, Envelope: envelopeBytes, Signature: signatureBytes,
		Receipt: receiptBytes, Response: responseBytes, Ciphertext: os.NewFile(uintptr(ciphertextFD), "ciphertext.age"),
		claimOnce: claim, finalizeRead: finalizeRead, closeResource: closeClaimsFD,
		markClaimUnknown: func() { backend.markUnknown(ErrClaimUnknown) },
	}
	readback.initializeClose()
	operationOwned = false
	return readback, nil
}

func openSecureDirectory(path string) (int, error) {
	how := &unix.OpenHow{
		Flags:   uint64(unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC),
		Resolve: unix.RESOLVE_NO_MAGICLINKS | unix.RESOLVE_NO_SYMLINKS,
	}
	fd, err := unix.Openat2(unix.AT_FDCWD, path, how)
	if err != nil {
		return -1, ErrUnsafePath
	}
	if err := validatePrivateDirectoryFD(fd); err != nil {
		unix.Close(fd)
		return -1, err
	}
	return fd, nil
}

func openDirectoryAt(parentFD int, name string) (int, error) {
	if !safeMember(name) {
		return -1, ErrUnsafePath
	}
	how := &unix.OpenHow{
		Flags:   uint64(unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC),
		Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_MAGICLINKS | unix.RESOLVE_NO_SYMLINKS,
	}
	fd, err := unix.Openat2(parentFD, name, how)
	if err != nil {
		return -1, err
	}
	if err := validatePrivateDirectoryFD(fd); err != nil {
		unix.Close(fd)
		return -1, err
	}
	return fd, nil
}

func openCreateOnlyFileAt(parentFD int, name string) (int, error) {
	if !safeMember(name) {
		return -1, ErrUnsafePath
	}
	fd, err := unix.Openat(parentFD, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o600)
	if errors.Is(err, unix.EEXIST) {
		return -1, ErrArtifactExists
	}
	if err != nil {
		return -1, err
	}
	if err := unix.Fchmod(fd, 0o600); err != nil {
		closeErr := unix.Close(fd)
		unlinkErr := unix.Unlinkat(parentFD, name, 0)
		syncErr := unix.Fsync(parentFD)
		if unlinkErr != nil || syncErr != nil {
			return -1, errors.Join(errCreateCleanupUnknown, err, closeErr, unlinkErr, syncErr)
		}
		return -1, errors.Join(err, closeErr)
	}
	return fd, nil
}

func openPrivateFileAt(parentFD int, name string, maximum int64) (int, unix.Stat_t, error) {
	if !safeMember(name) {
		return -1, unix.Stat_t{}, ErrUnsafePath
	}
	how := &unix.OpenHow{
		Flags:   uint64(unix.O_RDONLY | unix.O_NOFOLLOW | unix.O_CLOEXEC | unix.O_NONBLOCK),
		Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_MAGICLINKS | unix.RESOLVE_NO_SYMLINKS,
	}
	fd, err := unix.Openat2(parentFD, name, how)
	if err != nil {
		return -1, unix.Stat_t{}, err
	}
	var stat unix.Stat_t
	if err := unix.Fstat(fd, &stat); err != nil || stat.Mode&unix.S_IFMT != unix.S_IFREG || stat.Uid != uint32(os.Geteuid()) || stat.Gid != uint32(os.Getegid()) || stat.Nlink != 1 || stat.Mode&0o7777 != 0o600 || stat.Size <= 0 || maximum > 0 && stat.Size > maximum || hasLinuxACL(fd) {
		unix.Close(fd)
		return -1, unix.Stat_t{}, ErrUnsafePath
	}
	return fd, stat, nil
}

func writeCreateOnlyAt(parentFD int, name string, data []byte) (resultErr error) {
	fd, err := openCreateOnlyFileAt(parentFD, name)
	if err != nil {
		return err
	}
	file := os.NewFile(uintptr(fd), name)
	defer func() {
		if resultErr == nil {
			return
		}
		closeErr := file.Close()
		unlinkErr := unix.Unlinkat(parentFD, name, 0)
		syncErr := unix.Fsync(parentFD)
		if unlinkErr != nil || syncErr != nil {
			resultErr = errors.Join(errCreateCleanupUnknown, resultErr, closeErr, unlinkErr, syncErr)
		}
	}()
	if _, err := file.Write(data); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return nil
}

func readSmallFileAt(parentFD int, name string) ([]byte, error) {
	fd, before, err := openPrivateFileAt(parentFD, name, maxRecordBytes)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), name)
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxRecordBytes+1))
	var after unix.Stat_t
	if err != nil || len(data) == 0 || len(data) > maxRecordBytes || unix.Fstat(fd, &after) != nil || !sameLinuxFile(before, after) || hasLinuxACL(fd) {
		return nil, ErrArtifactTampered
	}
	return data, nil
}

func hashFileAt(parentFD int, name string) (string, uint64, error) {
	fd, before, err := openPrivateFileAt(parentFD, name, 0)
	if err != nil {
		return "", 0, err
	}
	file := os.NewFile(uintptr(fd), name)
	defer file.Close()
	hash := sha256.New()
	written, err := io.Copy(hash, file)
	var after unix.Stat_t
	if err != nil || written <= 0 || unix.Fstat(fd, &after) != nil || !sameLinuxFile(before, after) || hasLinuxACL(fd) {
		return "", 0, ErrArtifactTampered
	}
	return hex.EncodeToString(hash.Sum(nil)), uint64(written), nil
}

func exactMembersAt(directoryFD int, expected []string) error {
	duplicateFD, err := unix.Openat(directoryFD, ".", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	if err := validatePrivateDirectoryFD(duplicateFD); err != nil {
		unix.Close(duplicateFD)
		return err
	}
	directory := os.NewFile(uintptr(duplicateFD), "directory")
	entries, err := directory.ReadDir(-1)
	directory.Close()
	if err != nil {
		return err
	}
	actual := make([]string, len(entries))
	for index, entry := range entries {
		actual[index] = entry.Name()
	}
	sort.Strings(actual)
	want := append([]string(nil), expected...)
	sort.Strings(want)
	if strings.Join(actual, "\n") != strings.Join(want, "\n") {
		return ErrArtifactTampered
	}
	return nil
}

func classifyCommitJournalAt(rootFD int, reconcileArtifactID, backendID string) (string, commitIntentRecord, bool, error) {
	return classifyCommitJournalAtMode(rootFD, reconcileArtifactID, backendID, true)
}

func classifyCommitJournalAtMode(rootFD int, reconcileArtifactID, backendID string, synchronize bool) (string, commitIntentRecord, bool, error) {
	if reconcileArtifactID != "" && !validID(reconcileArtifactID) || !validID(backendID) {
		return "", commitIntentRecord{}, false, ErrInvalidRecord
	}
	commitsFD, err := openDirectoryAt(rootFD, "commits")
	if err != nil {
		return "", commitIntentRecord{}, false, err
	}
	defer unix.Close(commitsFD)
	if synchronize {
		if err := journalFsync(commitsFD); err != nil {
			return "", commitIntentRecord{}, false, fmt.Errorf("synchronize commit journal: %w", err)
		}
	}
	entries, err := directoryEntriesAt(commitsFD)
	if err != nil {
		return "", commitIntentRecord{}, false, err
	}
	records := make(map[string]commitIntentRecord, len(entries))
	bytesByName := make(map[string][]byte, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		stageID := strings.TrimSuffix(strings.TrimSuffix(name, commitIntentSuffix), commitFinalSuffix)
		if !validID(stageID) || name != stageID+commitIntentSuffix && name != stageID+commitFinalSuffix {
			return "", commitIntentRecord{}, false, ErrArtifactTampered
		}
		data, err := readSmallFileAt(commitsFD, name)
		var record commitIntentRecord
		if err != nil || decodeCanonical(data, &record) != nil || record.Schema != commitIntentSchema || record.StageID != stageID ||
			record.ArtifactDevice == 0 || record.ArtifactInode == 0 || !validID(record.ArtifactID) || !validHash(record.CreateRequestSHA256) || !validHash(record.PolicySHA256) ||
			!validHash(record.ReceiptSHA256) || !validHash(record.StorageRevision) {
			return "", commitIntentRecord{}, false, errors.Join(ErrArtifactTampered, err)
		}
		records[name] = record
		bytesByName[name] = data
	}
	byArtifact := make(map[string]string)
	byStorageObject := make(map[string]string)
	pendingName := ""
	var pendingIntent commitIntentRecord
	for name, record := range records {
		if !strings.HasSuffix(name, commitIntentSuffix) {
			continue
		}
		if prior := byArtifact[record.ArtifactID]; prior != "" && prior != record.StageID {
			return "", commitIntentRecord{}, false, ErrArtifactTampered
		}
		storageObject := fmt.Sprintf("%d:%d", record.ArtifactDevice, record.ArtifactInode)
		if prior := byStorageObject[storageObject]; prior != "" && prior != record.StageID {
			return "", commitIntentRecord{}, false, ErrArtifactTampered
		}
		byArtifact[record.ArtifactID] = record.StageID
		byStorageObject[storageObject] = record.StageID
		finalName := record.StageID + commitFinalSuffix
		if final, exists := records[finalName]; exists {
			if final != record || !equalBytes(bytesByName[finalName], bytesByName[name]) {
				return "", commitIntentRecord{}, false, ErrArtifactTampered
			}
			continue
		}
		if pendingName != "" {
			return "", commitIntentRecord{}, true, ErrCommitUnknown
		}
		pendingName = name
		pendingIntent = record
	}
	for name, record := range records {
		if strings.HasSuffix(name, commitFinalSuffix) {
			if _, exists := records[record.StageID+commitIntentSuffix]; !exists {
				return "", commitIntentRecord{}, false, ErrArtifactTampered
			}
		}
	}
	artifactsFD, err := openDirectoryAt(rootFD, "artifacts")
	if err != nil {
		return "", commitIntentRecord{}, pendingName != "", err
	}
	defer unix.Close(artifactsFD)
	artifactEntries, err := directoryEntriesAt(artifactsFD)
	if err != nil {
		return "", commitIntentRecord{}, pendingName != "", err
	}
	artifactNames := make(map[string]struct{}, len(artifactEntries))
	for _, entry := range artifactEntries {
		if !validID(entry.Name()) {
			return "", commitIntentRecord{}, pendingName != "", ErrArtifactTampered
		}
		artifactNames[entry.Name()] = struct{}{}
		if byArtifact[entry.Name()] == "" {
			return "", commitIntentRecord{}, pendingName != "", ErrArtifactTampered
		}
	}
	for name, record := range records {
		if !strings.HasSuffix(name, commitIntentSuffix) {
			continue
		}
		_, artifactExists := artifactNames[record.ArtifactID]
		_, finalized := records[record.StageID+commitFinalSuffix]
		if finalized {
			if !artifactExists {
				return "", commitIntentRecord{}, pendingName != "", ErrArtifactTampered
			}
			if _, err := validateJournalArtifactAt(rootFD, record, backendID); err != nil {
				return "", commitIntentRecord{}, pendingName != "", err
			}
		} else if artifactExists && pendingName != name {
			return "", commitIntentRecord{}, true, ErrCommitUnknown
		}
	}
	if reconcileArtifactID != "" {
		stageID := byArtifact[reconcileArtifactID]
		if stageID == "" {
			return "", commitIntentRecord{}, pendingName != "", ErrCommitUnknown
		}
		selectedName := stageID + commitIntentSuffix
		if pendingName != "" && pendingName != selectedName {
			return "", commitIntentRecord{}, true, ErrCommitUnknown
		}
		selected := records[selectedName]
		return selectedName, selected, pendingName != "", nil
	}
	return pendingName, pendingIntent, pendingName != "", nil
}

func validateReconcileAttemptPolicyAt(rootFD int, artifactID, backendID, policySHA256 string) error {
	_, _, otherPending, err := classifyCommitJournalAtMode(rootFD, "", backendID, false)
	if err != nil {
		return errors.Join(ErrArtifactTampered, err)
	}
	stagingFD, err := openDirectoryAt(rootFD, ".staging")
	if err != nil {
		return err
	}
	defer unix.Close(stagingFD)
	commitStagingFD, err := openDirectoryAt(rootFD, ".commit-staging")
	if err != nil {
		return err
	}
	defer unix.Close(commitStagingFD)
	artifactsFD, err := openDirectoryAt(rootFD, "artifacts")
	if err != nil {
		return err
	}
	defer unix.Close(artifactsFD)
	commitStagingEntries, err := directoryEntriesAt(commitStagingFD)
	if err != nil || len(commitStagingEntries) > 1 {
		return errors.Join(ErrArtifactTampered, err)
	}
	intentName, published, pending, publishedErr := classifyCommitJournalAtMode(rootFD, artifactID, backendID, false)
	if publishedErr == nil {
		if intentName == "" || published.ArtifactID != artifactID {
			return ErrArtifactTampered
		}
		if published.PolicySHA256 != policySHA256 {
			if !pending && len(commitStagingEntries) == 0 {
				return errors.Join(ErrArtifactTampered, errReconcileInput)
			}
			return ErrArtifactTampered
		}
		if len(commitStagingEntries) == 1 {
			name := commitStagingEntries[0].Name()
			if name != published.StageID+commitIntentSuffix && name != published.StageID+commitFinalSuffix {
				return ErrArtifactTampered
			}
		}
		stageAbsent, stageErr := absentAt(stagingFD, published.StageID)
		artifactAbsent, artifactErr := absentAt(artifactsFD, artifactID)
		if stageErr != nil || artifactErr != nil || stageAbsent == artifactAbsent || !pending && !stageAbsent {
			return errors.Join(ErrArtifactTampered, stageErr, artifactErr)
		}
		if !stageAbsent && len(commitStagingEntries) == 1 && commitStagingEntries[0].Name() != published.StageID+commitIntentSuffix {
			return ErrArtifactTampered
		}
		if stageAbsent {
			if err := exactMembersAt(stagingFD, nil); err != nil {
				return errors.Join(ErrArtifactTampered, err)
			}
			if _, err := validateArtifactAt(artifactsFD, published, backendID); err != nil {
				return err
			}
		} else {
			if err := exactMembersAt(stagingFD, []string{published.StageID}); err != nil {
				return errors.Join(ErrArtifactTampered, err)
			}
			if _, err := validateArtifactDirectoryAt(stagingFD, published.StageID, published, backendID); err != nil {
				return err
			}
		}
		return nil
	}
	if !errors.Is(publishedErr, ErrCommitUnknown) || otherPending {
		return errors.Join(ErrArtifactTampered, publishedErr)
	}
	var record commitIntentRecord
	if len(commitStagingEntries) == 1 {
		name := commitStagingEntries[0].Name()
		stageID := strings.TrimSuffix(name, commitIntentSuffix)
		if !validID(stageID) || name != stageID+commitIntentSuffix {
			return ErrArtifactTampered
		}
		stageAbsent, stageErr := absentAt(stagingFD, stageID)
		artifactAbsent, artifactErr := absentAt(artifactsFD, artifactID)
		if stageErr != nil || artifactErr != nil || stageAbsent || !artifactAbsent {
			return errors.Join(ErrArtifactTampered, stageErr, artifactErr)
		}
		if err := exactMembersAt(stagingFD, []string{stageID}); err != nil {
			return errors.Join(ErrArtifactTampered, err)
		}
		record, _, err = deriveCommitIntentAt(stagingFD, stageID, stageID, backendID)
	} else {
		stagingEntries, entriesErr := directoryEntriesAt(stagingFD)
		if entriesErr != nil || len(stagingEntries) != 1 || !validID(stagingEntries[0].Name()) {
			return errors.Join(ErrArtifactTampered, entriesErr)
		}
		stageID := stagingEntries[0].Name()
		artifactAbsent, artifactErr := absentAt(artifactsFD, artifactID)
		if artifactErr != nil || !artifactAbsent {
			return errors.Join(ErrArtifactTampered, artifactErr)
		}
		record, _, err = deriveCommitIntentAt(stagingFD, stageID, stageID, backendID)
	}
	if err != nil || record.ArtifactID != artifactID || record.PolicySHA256 != policySHA256 {
		return errors.Join(ErrArtifactTampered, err)
	}
	return nil
}

func recoverStagedCommitIntentAt(rootFD int, artifactID, backendID string) error {
	stagingFD, err := openDirectoryAt(rootFD, ".staging")
	if err != nil {
		return err
	}
	defer unix.Close(stagingFD)
	commitStagingFD, err := openDirectoryAt(rootFD, ".commit-staging")
	if err != nil {
		return err
	}
	defer unix.Close(commitStagingFD)
	commitsFD, err := openDirectoryAt(rootFD, "commits")
	if err != nil {
		return err
	}
	defer unix.Close(commitsFD)
	artifactsFD, err := openDirectoryAt(rootFD, "artifacts")
	if err != nil {
		return err
	}
	defer unix.Close(artifactsFD)
	commitStagingEntries, err := directoryEntriesAt(commitStagingFD)
	if err != nil {
		return errors.Join(ErrArtifactTampered, err)
	}
	stagedIntentName := ""
	for _, entry := range commitStagingEntries {
		if !strings.HasSuffix(entry.Name(), commitIntentSuffix) {
			continue
		}
		stageID := strings.TrimSuffix(entry.Name(), commitIntentSuffix)
		if stagedIntentName != "" || !validID(stageID) {
			return ErrArtifactTampered
		}
		stagedIntentName = entry.Name()
	}
	if stagedIntentName != "" {
		stageID := strings.TrimSuffix(stagedIntentName, commitIntentSuffix)
		var record commitIntentRecord
		var intentBytes []byte
		if !existsAt(stagingFD, stageID) {
			record, intentBytes, err = deriveCommitIntentAt(artifactsFD, artifactID, stageID, backendID)
		} else {
			record, intentBytes, err = deriveCommitIntentAt(stagingFD, stageID, stageID, backendID)
		}
		if err != nil || record.ArtifactID != artifactID {
			return errors.Join(ErrArtifactTampered, err)
		}
		return publishCommitIntentAt(commitStagingFD, commitsFD, stagedIntentName, intentBytes)
	}
	entries, err := directoryEntriesAt(stagingFD)
	if err != nil {
		return errors.Join(ErrArtifactTampered, err)
	}
	if len(entries) == 0 {
		return nil
	}
	if len(entries) != 1 || !validID(entries[0].Name()) {
		return ErrArtifactTampered
	}
	stageID := entries[0].Name()
	record, intentBytes, err := deriveCommitIntentAt(stagingFD, stageID, stageID, backendID)
	if err != nil || record.ArtifactID != artifactID {
		return errors.Join(ErrArtifactTampered, err)
	}
	return publishCommitIntentAt(commitStagingFD, commitsFD, stageID+commitIntentSuffix, intentBytes)
}

func deriveCommitIntentAt(parentFD int, name, stageID, backendID string) (commitIntentRecord, []byte, error) {
	artifactFD, err := openDirectoryAt(parentFD, name)
	if err != nil {
		return commitIntentRecord{}, nil, err
	}
	var stat unix.Stat_t
	statErr := unix.Fstat(artifactFD, &stat)
	createRequest, requestErr := readSmallFileAt(artifactFD, "create-request.json")
	policyBytes, policyErr := readSmallFileAt(artifactFD, "policy.json")
	receiptBytes, receiptReadErr := readSmallFileAt(artifactFD, "receipt.json")
	closeErr := unix.Close(artifactFD)
	request, requestDecodeErr := decodeCreateRequest(createRequest)
	receipt, receiptDecodeErr := decodeReceipt(receiptBytes)
	if statErr != nil || requestErr != nil || policyErr != nil || receiptReadErr != nil || closeErr != nil || requestDecodeErr != nil || receiptDecodeErr != nil ||
		stat.Dev == 0 || stat.Ino == 0 || request.BackendID != backendID || request.ArtifactID != receipt.ArtifactID || !validID(name) || !validID(stageID) {
		return commitIntentRecord{}, nil, errors.Join(ErrArtifactTampered, statErr, requestErr, policyErr, receiptReadErr, closeErr, requestDecodeErr, receiptDecodeErr)
	}
	record := commitIntentRecord{
		ArtifactDevice: uint64(stat.Dev), ArtifactID: request.ArtifactID, ArtifactInode: stat.Ino,
		CreateRequestSHA256: HashCanonical(createRequest), PolicySHA256: HashCanonical(policyBytes), ReceiptSHA256: HashCanonical(receiptBytes),
		Schema: commitIntentSchema, StageID: stageID, StorageRevision: receipt.StorageRevision,
	}
	if _, err := validateArtifactDirectoryAt(parentFD, name, record, backendID); err != nil {
		return commitIntentRecord{}, nil, err
	}
	intentBytes, err := json.Marshal(record)
	return record, intentBytes, err
}

func publishCommitIntentAt(stagingFD, commitsFD int, name string, expected []byte) error {
	if !strings.HasSuffix(name, commitIntentSuffix) {
		return ErrArtifactTampered
	}
	if actual, err := readSmallFileAt(commitsFD, name); err == nil {
		if !equalBytes(actual, expected) {
			return ErrArtifactTampered
		}
		return convergeStagedRecordAt(stagingFD, commitsFD, name, expected)
	} else if !errors.Is(err, unix.ENOENT) {
		return errors.Join(ErrCommitUnknown, err)
	}
	if staged, err := readSmallFileAt(stagingFD, name); err == nil {
		if !equalBytes(staged, expected) {
			removeErr := unix.Unlinkat(stagingFD, name, 0)
			syncErr := journalFsync(stagingFD)
			if removeErr != nil || syncErr != nil {
				return errors.Join(ErrCommitUnknown, removeErr, syncErr)
			}
		}
	} else if !errors.Is(err, unix.ENOENT) && !errors.Is(err, ErrUnsafePath) {
		return errors.Join(ErrCommitUnknown, err)
	} else if errors.Is(err, ErrUnsafePath) {
		removeErr := unix.Unlinkat(stagingFD, name, 0)
		syncErr := journalFsync(stagingFD)
		if removeErr != nil || syncErr != nil {
			return errors.Join(ErrCommitUnknown, removeErr, syncErr)
		}
	}
	if absent, err := absentAt(stagingFD, name); err != nil {
		return errors.Join(ErrCommitUnknown, err)
	} else if absent {
		if err := writeCreateOnlyAt(stagingFD, name, expected); err != nil {
			return errors.Join(ErrCommitUnknown, err)
		}
	}
	if err := journalFsync(stagingFD); err != nil {
		return errors.Join(ErrCommitUnknown, err)
	}
	_ = journalRenameNoReplace(stagingFD, name, commitsFD, name, unix.RENAME_NOREPLACE)
	return convergeStagedRecordAt(stagingFD, commitsFD, name, expected)
}

func convergeStagedRecordAt(stagingFD, destinationFD int, name string, expected []byte) error {
	destinationSyncErr := journalFsync(destinationFD)
	if destinationSyncErr != nil {
		return errors.Join(ErrCommitUnknown, destinationSyncErr)
	}
	actual, readErr := readSmallFileAt(destinationFD, name)
	stagedAbsent, absentErr := absentAt(stagingFD, name)
	if readErr != nil || !equalBytes(actual, expected) || absentErr != nil {
		return errors.Join(ErrCommitUnknown, ErrArtifactTampered, readErr, absentErr)
	}
	var removeErr error
	if !stagedAbsent {
		removeErr = unix.Unlinkat(stagingFD, name, 0)
	}
	sourceSyncErr := journalFsync(stagingFD)
	actual, readErr = readSmallFileAt(destinationFD, name)
	stagedAbsent, absentErr = absentAt(stagingFD, name)
	if removeErr == nil && sourceSyncErr == nil && readErr == nil && equalBytes(actual, expected) && stagedAbsent && absentErr == nil {
		return nil
	}
	return errors.Join(ErrCommitUnknown, removeErr, sourceSyncErr, readErr, absentErr)
}

func (backend *ReferenceBackend) finalizeReconciledCommit(rootFD, artifactFD int, artifactStat unix.Stat_t, createRequest, policyBytes, receiptBytes []byte) error {
	intent := backend.reconcileIntent
	if backend.reconcileCommitIntent == "" || intent.CreateRequestSHA256 != HashCanonical(createRequest) ||
		intent.PolicySHA256 != HashCanonical(policyBytes) || intent.ReceiptSHA256 != HashCanonical(receiptBytes) {
		return errors.Join(ErrCommitUnknown, ErrArtifactTampered)
	}
	receipt, err := decodeReceipt(receiptBytes)
	if err != nil || receipt.ArtifactID != intent.ArtifactID || receipt.StorageRevision != intent.StorageRevision {
		return errors.Join(ErrCommitUnknown, ErrArtifactTampered, err)
	}
	artifactsFD, err := openDirectoryAt(rootFD, "artifacts")
	if err != nil {
		return errors.Join(ErrCommitUnknown, err)
	}
	defer unix.Close(artifactsFD)
	current, err := validateArtifactAt(artifactsFD, intent, backend.config.BackendID)
	if err != nil || !sameLinuxFile(artifactStat, current) {
		return errors.Join(ErrCommitUnknown, ErrArtifactTampered, err)
	}
	if err := unix.Fsync(artifactFD); err != nil {
		return errors.Join(ErrCommitUnknown, err)
	}
	if err := unix.Fsync(artifactsFD); err != nil {
		return errors.Join(ErrCommitUnknown, err)
	}
	commitsFD, err := openDirectoryAt(rootFD, "commits")
	if err != nil {
		return errors.Join(ErrCommitUnknown, err)
	}
	defer unix.Close(commitsFD)
	intentBytes, err := readSmallFileAt(commitsFD, backend.reconcileCommitIntent)
	var actual commitIntentRecord
	if err != nil || decodeCanonical(intentBytes, &actual) != nil || actual != intent {
		return errors.Join(ErrCommitUnknown, ErrArtifactTampered, err)
	}
	if err := finalizeCommitJournal(rootFD, commitsFD, backend.reconcileCommitIntent, intentBytes); err != nil {
		return errors.Join(ErrCommitUnknown, err)
	}
	after, err := validateArtifactAt(artifactsFD, intent, backend.config.BackendID)
	if err != nil || !sameLinuxFile(current, after) {
		return errors.Join(ErrCommitUnknown, ErrArtifactTampered, err)
	}
	stagingFD, err := openDirectoryAt(rootFD, ".staging")
	if err != nil {
		return errors.Join(ErrCommitUnknown, err)
	}
	stagingSyncErr := unix.Fsync(stagingFD)
	sourceAbsent, absenceErr := absentAt(stagingFD, intent.StageID)
	stagingCloseErr := unix.Close(stagingFD)
	if stagingSyncErr != nil || absenceErr != nil || !sourceAbsent || stagingCloseErr != nil {
		return errors.Join(ErrCommitUnknown, ErrArtifactTampered, stagingSyncErr, absenceErr, stagingCloseErr)
	}
	backend.reconcileCommitIntent = ""
	backend.reconcileIntent = commitIntentRecord{}
	backend.reconcilePending = false
	return nil
}

func validateJournalArtifactAt(rootFD int, record commitIntentRecord, backendID string) (unix.Stat_t, error) {
	artifactsFD, err := openDirectoryAt(rootFD, "artifacts")
	if err != nil {
		return unix.Stat_t{}, err
	}
	defer unix.Close(artifactsFD)
	return validateArtifactAt(artifactsFD, record, backendID)
}

func readJournalArtifactPolicyAt(rootFD int, record commitIntentRecord) (Policy, error) {
	artifactsFD, err := openDirectoryAt(rootFD, "artifacts")
	if err != nil {
		return Policy{}, err
	}
	defer unix.Close(artifactsFD)
	artifactFD, err := openDirectoryAt(artifactsFD, record.ArtifactID)
	if err != nil {
		return Policy{}, err
	}
	defer unix.Close(artifactFD)
	policyBytes, err := readSmallFileAt(artifactFD, "policy.json")
	if err != nil || HashCanonical(policyBytes) != record.PolicySHA256 {
		return Policy{}, errors.Join(ErrArtifactTampered, err)
	}
	policy, err := DecodePolicy(policyBytes)
	if err != nil || policy.ArtifactID != record.ArtifactID {
		return Policy{}, errors.Join(ErrArtifactTampered, err)
	}
	return policy, nil
}

func validateReferenceClaimsAt(rootFD, claimsFD int, backendID string) error {
	entries, err := directoryEntriesAt(claimsFD)
	if err != nil {
		return errors.Join(errClaimClosure, ErrArtifactTampered, err)
	}
	if len(entries) == 0 {
		return nil
	}
	commitsFD, err := openDirectoryAt(rootFD, "commits")
	if err != nil {
		return errors.Join(errClaimClosure, ErrArtifactTampered, err)
	}
	defer unix.Close(commitsFD)
	commitEntries, err := directoryEntriesAt(commitsFD)
	if err != nil {
		return errors.Join(errClaimClosure, ErrArtifactTampered, err)
	}
	finalized := make(map[string]commitIntentRecord)
	for _, entry := range commitEntries {
		name := entry.Name()
		if !strings.HasSuffix(name, commitIntentSuffix) {
			continue
		}
		stageID := strings.TrimSuffix(name, commitIntentSuffix)
		intentBytes, readErr := readSmallFileAt(commitsFD, name)
		finalBytes, finalErr := readSmallFileAt(commitsFD, stageID+commitFinalSuffix)
		var intent commitIntentRecord
		decodeErr := decodeCanonical(intentBytes, &intent)
		if readErr != nil || finalErr != nil || decodeErr != nil || intent.Schema != commitIntentSchema || intent.StageID != stageID || !equalBytes(intentBytes, finalBytes) {
			continue
		}
		finalized[intent.ArtifactID] = intent
	}
	for _, entry := range entries {
		name := entry.Name()
		artifactID := strings.TrimSuffix(name, ".json")
		data, readErr := readSmallFileAt(claimsFD, name)
		claim, request, response, decodeErr := decodeReferenceClaimRecord(data)
		intent, finalExists := finalized[artifactID]
		policy, policyErr := readJournalArtifactPolicyAt(rootFD, intent)
		if !validID(artifactID) || name != artifactID+".json" || readErr != nil || decodeErr != nil || !finalExists || policyErr != nil ||
			claim.ArtifactID != artifactID || claim.BackendID != backendID || claim.ReceiptSHA256 != intent.ReceiptSHA256 || claim.StorageRevision != intent.StorageRevision ||
			request.PolicySHA256 != intent.PolicySHA256 || response.ReceiptSHA256 != intent.ReceiptSHA256 || response.StorageRevision != intent.StorageRevision || !policyHasRecipient(policy, claim.IdentityKeyID) {
			return errors.Join(errClaimClosure, ErrArtifactTampered, readErr, decodeErr, policyErr)
		}
	}
	return nil
}

func validateArtifactAt(artifactsFD int, record commitIntentRecord, backendID string) (unix.Stat_t, error) {
	return validateArtifactDirectoryAt(artifactsFD, record.ArtifactID, record, backendID)
}

func validateArtifactDirectoryAt(parentFD int, name string, record commitIntentRecord, backendID string) (unix.Stat_t, error) {
	artifactFD, err := openDirectoryAt(parentFD, name)
	if err != nil {
		return unix.Stat_t{}, errors.Join(ErrArtifactTampered, err)
	}
	defer unix.Close(artifactFD)
	var before unix.Stat_t
	if err := unix.Fstat(artifactFD, &before); err != nil || uint64(before.Dev) != record.ArtifactDevice || before.Ino != record.ArtifactInode || exactMembersAt(artifactFD, artifactMembers) != nil {
		return unix.Stat_t{}, errors.Join(ErrArtifactTampered, err)
	}
	members, err := openPinnedArtifactMembers(artifactFD)
	if err != nil {
		return unix.Stat_t{}, errors.Join(ErrArtifactTampered, err)
	}
	defer closePinnedArtifactMembers(members)
	createRequest, requestReadErr := readPinnedSmallFile(members["create-request.json"])
	policyBytes, policyReadErr := readPinnedSmallFile(members["policy.json"])
	envelopeBytes, envelopeReadErr := readPinnedSmallFile(members["envelope.json"])
	signatureBytes, signatureReadErr := readPinnedSmallFile(members["signature.json"])
	receiptBytes, receiptReadErr := readPinnedSmallFile(members["receipt.json"])
	request, requestErr := decodeCreateRequest(createRequest)
	policy, policyErr := DecodePolicy(policyBytes)
	envelope, envelopeErr := decodeEnvelope(envelopeBytes)
	signature, signatureErr := decodeSignature(signatureBytes)
	receipt, receiptErr := decodeReceipt(receiptBytes)
	digest, size, ciphertextErr := hashPinnedFile(members["ciphertext.age"])
	membersErr := validatePinnedArtifactMembers(artifactFD, members)
	var after, pathStat unix.Stat_t
	pathErr := unix.Fstatat(parentFD, name, &pathStat, unix.AT_SYMLINK_NOFOLLOW)
	if statErr := unix.Fstat(artifactFD, &after); requestReadErr != nil || policyReadErr != nil || envelopeReadErr != nil || signatureReadErr != nil || receiptReadErr != nil || requestErr != nil || policyErr != nil || envelopeErr != nil || signatureErr != nil || receiptErr != nil || ciphertextErr != nil || membersErr != nil || statErr != nil || pathErr != nil ||
		!sameLinuxFile(before, after) || !sameLinuxFile(after, pathStat) || exactMembersAt(artifactFD, artifactMembers) != nil ||
		HashCanonical(createRequest) != record.CreateRequestSHA256 || HashCanonical(policyBytes) != record.PolicySHA256 || HashCanonical(receiptBytes) != record.ReceiptSHA256 ||
		request.ArtifactID != record.ArtifactID || request.BackendID != backendID || request.PolicySHA256 != HashCanonical(policyBytes) || policy.ArtifactID != record.ArtifactID ||
		envelope.ArtifactID != record.ArtifactID || envelope.PolicySHA256 != HashCanonical(policyBytes) || envelope.PayloadSHA256 != policy.PayloadSHA256 || envelope.PayloadSize != policy.PayloadSize ||
		signature.EnvelopeSHA256 != HashCanonical(envelopeBytes) || signature.KeyID != policy.SigningKeyID ||
		receipt.ArtifactID != record.ArtifactID || receipt.BackendID != backendID || receipt.BackendKind != "reference-filesystem" || receipt.ProductionCapable ||
		receipt.CreateRequestSHA256 != HashCanonical(createRequest) || receipt.PolicySHA256 != HashCanonical(policyBytes) || receipt.EnvelopeSHA256 != HashCanonical(envelopeBytes) || receipt.SignatureSHA256 != HashCanonical(signatureBytes) ||
		receipt.CiphertextSHA256 != digest || receipt.CiphertextSize != size || envelope.CiphertextSHA256 != digest || envelope.CiphertextSize != size || receipt.StorageRevision != record.StorageRevision ||
		receipt.StorageRevision != hashParts(createRequest, policyBytes, envelopeBytes, signatureBytes, []byte(digest)) {
		return unix.Stat_t{}, errors.Join(ErrArtifactTampered, requestReadErr, policyReadErr, envelopeReadErr, signatureReadErr, receiptReadErr, requestErr, policyErr, envelopeErr, signatureErr, receiptErr, ciphertextErr, membersErr, statErr, pathErr)
	}
	return after, nil
}

func recoverPendingPublicationAt(rootFD, stagingFD int, record commitIntentRecord, backendID string) error {
	artifactsFD, err := openDirectoryAt(rootFD, "artifacts")
	if err != nil {
		return err
	}
	defer unix.Close(artifactsFD)
	stageAbsent, stageErr := absentAt(stagingFD, record.StageID)
	artifactAbsent, artifactErr := absentAt(artifactsFD, record.ArtifactID)
	if stageErr != nil || artifactErr != nil || stageAbsent == artifactAbsent {
		return errors.Join(ErrArtifactTampered, stageErr, artifactErr)
	}
	if stageAbsent {
		before, err := validateArtifactAt(artifactsFD, record, backendID)
		if err != nil {
			return err
		}
		destinationSyncErr, sourceSyncErr := syncRenameParents(artifactsFD, stagingFD, unix.Fsync)
		stillAbsent, absentErr := absentAt(stagingFD, record.StageID)
		after, validationErr := validateArtifactAt(artifactsFD, record, backendID)
		if sourceSyncErr != nil || destinationSyncErr != nil || absentErr != nil || !stillAbsent || validationErr != nil || !sameLinuxFile(before, after) {
			return errors.Join(ErrCommitUnknown, ErrArtifactTampered, sourceSyncErr, destinationSyncErr, absentErr, validationErr)
		}
		return nil
	}
	if _, err := validateArtifactDirectoryAt(stagingFD, record.StageID, record, backendID); err != nil {
		return err
	}
	stageFD, err := openDirectoryAt(stagingFD, record.StageID)
	if err != nil {
		return err
	}
	stageSyncErr := unix.Fsync(stageFD)
	closeErr := unix.Close(stageFD)
	stagingSyncErr := unix.Fsync(stagingFD)
	if err := errors.Join(stageSyncErr, closeErr, stagingSyncErr); err != nil {
		return errors.Join(ErrCommitUnknown, err)
	}
	if err := renameNoReplace(stagingFD, record.StageID, artifactsFD, record.ArtifactID, unix.RENAME_NOREPLACE); err != nil {
		return fmt.Errorf("publish reconciled artifact: %w", err)
	}
	destinationSyncErr, sourceSyncErr := syncRenameParents(artifactsFD, stagingFD, unix.Fsync)
	if err := errors.Join(destinationSyncErr, sourceSyncErr); err != nil {
		return fmt.Errorf("synchronize reconciled artifact: %w", err)
	}
	sourceAbsent, absenceErr := absentAt(stagingFD, record.StageID)
	if _, err := validateArtifactAt(artifactsFD, record, backendID); err != nil || absenceErr != nil || !sourceAbsent {
		return errors.Join(ErrCommitUnknown, ErrArtifactTampered, err, absenceErr)
	}
	return nil
}

func openPinnedArtifactMembers(artifactFD int) (map[string]*pinnedArtifactMember, error) {
	members := make(map[string]*pinnedArtifactMember, len(artifactMembers))
	for _, name := range artifactMembers {
		maximum := int64(maxRecordBytes)
		if name == "ciphertext.age" {
			maximum = 0
		}
		fd, before, err := openPrivateFileAt(artifactFD, name, maximum)
		if err != nil {
			closePinnedArtifactMembers(members)
			return nil, err
		}
		members[name] = &pinnedArtifactMember{name: name, file: os.NewFile(uintptr(fd), name), before: before}
	}
	return members, nil
}

func readPinnedSmallFile(member *pinnedArtifactMember) ([]byte, error) {
	if member == nil || member.file == nil || member.name == "ciphertext.age" {
		return nil, ErrArtifactTampered
	}
	data, err := io.ReadAll(io.LimitReader(member.file, maxRecordBytes+1))
	if err != nil || len(data) == 0 || len(data) > maxRecordBytes {
		return nil, errors.Join(ErrArtifactTampered, err)
	}
	return data, nil
}

func hashPinnedFile(member *pinnedArtifactMember) (string, uint64, error) {
	if member == nil || member.file == nil || member.name != "ciphertext.age" {
		return "", 0, ErrArtifactTampered
	}
	hash := sha256.New()
	written, err := io.Copy(hash, io.LimitReader(member.file, int64(maxArtifactCiphertextBytes)+1))
	if err != nil || written <= 0 || uint64(written) > maxArtifactCiphertextBytes {
		return "", 0, errors.Join(ErrArtifactTampered, err)
	}
	return hex.EncodeToString(hash.Sum(nil)), uint64(written), nil
}

func validatePinnedArtifactMembers(artifactFD int, members map[string]*pinnedArtifactMember) error {
	for _, name := range artifactMembers {
		member := members[name]
		if member == nil || member.file == nil {
			return ErrArtifactTampered
		}
		var after, pathStat unix.Stat_t
		if err := unix.Fstat(int(member.file.Fd()), &after); err != nil || unix.Fstatat(artifactFD, name, &pathStat, unix.AT_SYMLINK_NOFOLLOW) != nil ||
			!sameLinuxFile(member.before, after) || !sameLinuxFile(after, pathStat) || hasLinuxACL(int(member.file.Fd())) {
			return errors.Join(ErrArtifactTampered, err)
		}
	}
	return nil
}

func closePinnedArtifactMembers(members map[string]*pinnedArtifactMember) {
	for _, member := range members {
		if member != nil && member.file != nil {
			_ = member.file.Close()
		}
	}
}

func finalizeCommitJournalAt(rootFD, commitsFD int, intentName string, intentBytes []byte) error {
	stageID := strings.TrimSuffix(intentName, commitIntentSuffix)
	if !validID(stageID) || intentName != stageID+commitIntentSuffix {
		return ErrArtifactTampered
	}
	finalName := stageID + commitFinalSuffix
	if finalBytes, err := readSmallFileAt(commitsFD, finalName); err == nil {
		if !equalBytes(finalBytes, intentBytes) {
			return ErrArtifactTampered
		}
		stagingFD, openErr := openDirectoryAt(rootFD, ".commit-staging")
		if openErr != nil {
			return openErr
		}
		defer unix.Close(stagingFD)
		return convergeStagedRecordAt(stagingFD, commitsFD, finalName, intentBytes)
	} else if !errors.Is(err, unix.ENOENT) {
		return errors.Join(ErrArtifactTampered, err)
	}
	stagingFD, err := openDirectoryAt(rootFD, ".commit-staging")
	if err != nil {
		return err
	}
	defer unix.Close(stagingFD)
	if err := exactMembersAt(stagingFD, nil); err != nil {
		if exactMembersAt(stagingFD, []string{finalName}) != nil {
			return errors.Join(ErrArtifactTampered, err)
		}
		removeErr := unix.Unlinkat(stagingFD, finalName, 0)
		syncErr := journalFsync(stagingFD)
		if removeErr != nil || syncErr != nil {
			return errors.Join(ErrCommitUnknown, removeErr, syncErr)
		}
	}
	if err := writeCreateOnlyAt(stagingFD, finalName, intentBytes); err != nil {
		return fmt.Errorf("stage finalized commit: %w", err)
	}
	if err := journalFsync(stagingFD); err != nil {
		return fmt.Errorf("synchronize staged finalized commit: %w", err)
	}
	_ = renameNoReplace(stagingFD, finalName, commitsFD, finalName, unix.RENAME_NOREPLACE)
	return convergeStagedRecordAt(stagingFD, commitsFD, finalName, intentBytes)
}

func absentAt(parentFD int, name string) (bool, error) {
	var stat unix.Stat_t
	err := unix.Fstatat(parentFD, name, &stat, unix.AT_SYMLINK_NOFOLLOW)
	if errors.Is(err, unix.ENOENT) {
		return true, nil
	}
	return false, err
}

func syncRenameParents(destinationFD, sourceFD int, syncDirectory func(int) error) (destinationErr, sourceErr error) {
	destinationErr = syncDirectory(destinationFD)
	if destinationErr == nil {
		sourceErr = syncDirectory(sourceFD)
	}
	return destinationErr, sourceErr
}

func directoryEntriesAt(directoryFD int) ([]os.DirEntry, error) {
	duplicateFD, err := unix.Openat(directoryFD, ".", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	directory := os.NewFile(uintptr(duplicateFD), "directory")
	entries, err := directory.ReadDir(-1)
	closeErr := directory.Close()
	return entries, errors.Join(err, closeErr)
}

func privateDirectorySnapshotAt(directoryFD int) (map[string]string, error) {
	entries, err := directoryEntriesAt(directoryFD)
	if err != nil {
		return nil, err
	}
	snapshot := make(map[string]string, len(entries))
	for _, entry := range entries {
		if !safeMember(entry.Name()) {
			return nil, ErrArtifactTampered
		}
		data, err := readSmallFileAt(directoryFD, entry.Name())
		if err != nil {
			return nil, err
		}
		snapshot[entry.Name()] = HashCanonical(data)
	}
	return snapshot, nil
}

func equalStringMaps(left, right map[string]string) bool {
	if len(left) != len(right) {
		return false
	}
	for key, value := range left {
		if right[key] != value {
			return false
		}
	}
	return true
}

func validatePrivateDirectoryFD(fd int) error {
	var stat unix.Stat_t
	if err := unix.Fstat(fd, &stat); err != nil || stat.Mode&unix.S_IFMT != unix.S_IFDIR || stat.Uid != uint32(os.Geteuid()) || stat.Gid != uint32(os.Getegid()) || stat.Mode&0o7777 != 0o700 || hasLinuxACL(fd) {
		return ErrUnsafePath
	}
	return nil
}

func safeLinuxAncestors(path string) bool {
	for current := path; ; current = filepath.Dir(current) {
		fd, err := unix.Open(current, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if err != nil {
			return false
		}
		var stat unix.Stat_t
		statErr := unix.Fstat(fd, &stat)
		acl := hasLinuxACL(fd)
		unix.Close(fd)
		ownerOK := stat.Uid == 0 && stat.Gid == 0 || stat.Uid == uint32(os.Geteuid()) && stat.Gid == uint32(os.Getegid())
		stickyRoot := stat.Uid == 0 && stat.Gid == 0 && stat.Mode&unix.S_ISVTX != 0
		if statErr != nil || acl || stat.Mode&unix.S_IFMT != unix.S_IFDIR || !ownerOK || stat.Mode&0o022 != 0 && !stickyRoot {
			return false
		}
		next := filepath.Dir(current)
		if next == current {
			return true
		}
	}
}

func hasLinuxACL(fd int) bool {
	for _, name := range []string{"system.posix_acl_access", "system.posix_acl_default"} {
		_, err := unix.Fgetxattr(fd, name, nil)
		if err == nil || !errors.Is(err, unix.ENODATA) && !errors.Is(err, unix.ENOTSUP) && !errors.Is(err, unix.EOPNOTSUPP) {
			return true
		}
	}
	return false
}

func sameLinuxFile(left, right unix.Stat_t) bool {
	return left.Dev == right.Dev && left.Ino == right.Ino && left.Mode == right.Mode && left.Uid == right.Uid && left.Gid == right.Gid &&
		left.Nlink == right.Nlink && left.Size == right.Size && left.Mtim == right.Mtim && left.Ctim == right.Ctim
}

func safeMember(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\\x00")
}

func existsAt(parentFD int, name string) bool {
	var stat unix.Stat_t
	return unix.Fstatat(parentFD, name, &stat, unix.AT_SYMLINK_NOFOLLOW) == nil
}

func publishClaim(claimsFD int, claim Claim, claimBytes, readbackRequestBytes, readbackResponseBytes []byte, allowLegacyClaim bool) error {
	recordBytes, err := json.Marshal(referenceClaimRecord{
		Claim: base64.RawURLEncoding.EncodeToString(claimBytes), ReadbackRequest: base64.RawURLEncoding.EncodeToString(readbackRequestBytes),
		ReadbackResponse: base64.RawURLEncoding.EncodeToString(readbackResponseBytes), Schema: claimRecordSchema,
	})
	if err != nil {
		return err
	}
	finalName := claim.ArtifactID + ".json"
	fd, err := unix.Openat(claimsFD, ".", unix.O_WRONLY|unix.O_TMPFILE|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return fmt.Errorf("create anonymous claim: %w", err)
	}
	file := os.NewFile(uintptr(fd), "anonymous-claim")
	if err := unix.Fchmod(fd, 0o600); err != nil {
		return errors.Join(err, file.Close())
	}
	written, writeErr := file.Write(recordBytes)
	syncErr := file.Sync()
	if writeErr != nil || written != len(recordBytes) || syncErr != nil {
		var shortWriteErr error
		if written != len(recordBytes) {
			shortWriteErr = io.ErrShortWrite
		}
		return errors.Join(writeErr, syncErr, file.Close(), shortWriteErr)
	}
	linkErr := claimLinkCreateOnly(fd, claimsFD, finalName)
	if linkErr != nil {
		outcome := validateExistingClaim(claimsFD, finalName, claim, readbackRequestBytes, allowLegacyClaim)
		claimsSyncErr := claimFsync(claimsFD)
		closeErr := file.Close()
		if errors.Is(linkErr, unix.EEXIST) && claimsSyncErr == nil && closeErr == nil {
			return outcome
		}
		return errors.Join(ErrClaimUnknown, linkErr, outcome, claimsSyncErr, closeErr)
	}
	claimsSyncErr := claimFsync(claimsFD)
	stored, readErr := readSmallFileAt(claimsFD, finalName)
	var anonymousStat, pathStat unix.Stat_t
	statErr := unix.Fstat(fd, &anonymousStat)
	pathErr := unix.Fstatat(claimsFD, finalName, &pathStat, unix.AT_SYMLINK_NOFOLLOW)
	closeErr := file.Close()
	if claimsSyncErr != nil || readErr != nil || !equalBytes(stored, recordBytes) || statErr != nil || pathErr != nil || closeErr != nil ||
		!sameLinuxFile(anonymousStat, pathStat) || anonymousStat.Nlink != 1 {
		return errors.Join(ErrClaimUnknown, ErrArtifactTampered, claimsSyncErr, readErr, statErr, pathErr, closeErr)
	}
	return nil
}

func linkAnonymousFileAt(fileFD, directoryFD int, name string) error {
	if err := anonymousLinkAt(fileFD, "", directoryFD, name, unix.AT_EMPTY_PATH); err == nil || !errors.Is(err, unix.EPERM) && !errors.Is(err, unix.ENOENT) {
		return err
	}
	return anonymousLinkAt(unix.AT_FDCWD, fmt.Sprintf("/proc/self/fd/%d", fileFD), directoryFD, name, unix.AT_SYMLINK_FOLLOW)
}

func removeEmptyArtifactStage(stagingFD int, stageID string) error {
	removeErr := unix.Unlinkat(stagingFD, stageID, unix.AT_REMOVEDIR)
	syncErr := unix.Fsync(stagingFD)
	return errors.Join(removeErr, syncErr)
}

func validateExistingClaim(claimsFD int, name string, expected Claim, expectedReadbackRequestBytes []byte, allowLegacyClaim bool) error {
	data, err := readSmallFileAt(claimsFD, name)
	if err != nil {
		return ErrArtifactTampered
	}
	existing, existingRequest, _, recordErr := decodeReferenceClaimRecord(data)
	if recordErr != nil {
		if allowLegacyClaim {
			return validateLegacyExistingClaim(data, expected)
		}
		return ErrArtifactTampered
	}
	expectedRequest, expectedRequestErr := decodeReadbackRequest(expectedReadbackRequestBytes)
	if expectedRequestErr != nil ||
		existing.ArtifactID != expected.ArtifactID || existing.BackendID != expected.BackendID ||
		existing.IdentityKeyID != expected.IdentityKeyID || existing.ReceiptSHA256 != expected.ReceiptSHA256 ||
		existing.RegistrySHA256 != expected.RegistrySHA256 || existing.StorageRevision != expected.StorageRevision ||
		existingRequest.ArtifactID != expectedRequest.ArtifactID ||
		existingRequest.BackendID != expectedRequest.BackendID || existingRequest.PolicySHA256 != expectedRequest.PolicySHA256 ||
		existingRequest.RegistrySHA256 != expectedRequest.RegistrySHA256 {
		return ErrArtifactTampered
	}
	if existing.ClaimID == expected.ClaimID {
		return nil
	}
	return ErrReplay
}

func validateLegacyExistingClaim(data []byte, expected Claim) error {
	var existing Claim
	if err := decodeCanonical(data, &existing); err != nil || existing.validate() != nil ||
		existing.ArtifactID != expected.ArtifactID || existing.BackendID != expected.BackendID ||
		existing.IdentityKeyID != expected.IdentityKeyID || existing.ReceiptSHA256 != expected.ReceiptSHA256 ||
		existing.RegistrySHA256 != expected.RegistrySHA256 || existing.StorageRevision != expected.StorageRevision {
		return ErrArtifactTampered
	}
	if existing.ClaimID == expected.ClaimID {
		return nil
	}
	return ErrReplay
}

func decodeReferenceClaimPart(encoded string) ([]byte, error) {
	if encoded == "" || len(encoded) > base64.RawURLEncoding.EncodedLen(maxRecordBytes) {
		return nil, ErrInvalidRecord
	}
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(encoded)
	if err != nil || len(decoded) == 0 || len(decoded) > maxRecordBytes {
		return nil, ErrInvalidRecord
	}
	return decoded, nil
}

func decodeReferenceClaimRecord(data []byte) (Claim, ReadbackRequest, ReadbackResponse, error) {
	var record referenceClaimRecord
	if err := decodeCanonical(data, &record); err != nil || record.Schema != claimRecordSchema {
		return Claim{}, ReadbackRequest{}, ReadbackResponse{}, ErrInvalidRecord
	}
	claimBytes, claimErr := decodeReferenceClaimPart(record.Claim)
	requestBytes, requestErr := decodeReferenceClaimPart(record.ReadbackRequest)
	responseBytes, responseErr := decodeReferenceClaimPart(record.ReadbackResponse)
	var claim Claim
	claimDecodeErr := decodeCanonical(claimBytes, &claim)
	request, requestDecodeErr := decodeReadbackRequest(requestBytes)
	response, responseDecodeErr := decodeReadbackResponse(responseBytes)
	if claimErr != nil || requestErr != nil || responseErr != nil || claimDecodeErr != nil || claim.validate() != nil || requestDecodeErr != nil || responseDecodeErr != nil ||
		claim.ArtifactID != request.ArtifactID || claim.ArtifactID != response.ArtifactID || claim.BackendID != request.BackendID || claim.BackendID != response.BackendID ||
		claim.ReadbackResponseSHA256 != HashCanonical(responseBytes) || claim.ReceiptSHA256 != response.ReceiptSHA256 || claim.RegistrySHA256 != request.RegistrySHA256 ||
		claim.StorageRevision != response.StorageRevision || response.RequestSHA256 != HashCanonical(requestBytes) {
		return Claim{}, ReadbackRequest{}, ReadbackResponse{}, errors.Join(ErrInvalidRecord, claimErr, requestErr, responseErr, claimDecodeErr, requestDecodeErr, responseDecodeErr)
	}
	return claim, request, response, nil
}

func canonicalAbsolutePath(path string) bool {
	return path != "" && filepath.IsAbs(path) && filepath.Clean(path) == path
}

func closeFDs(descriptors ...int) {
	for _, descriptor := range descriptors {
		if descriptor >= 0 {
			_ = unix.Close(descriptor)
		}
	}
}

func cleanupNewRoot(parentFD, rootFD int, rootName string) {
	if rootFD >= 0 {
		_ = unix.Unlinkat(rootFD, "backend.json", 0)
		_ = unix.Unlinkat(rootFD, ".commit-staging", unix.AT_REMOVEDIR)
		_ = unix.Unlinkat(rootFD, ".claim-staging", unix.AT_REMOVEDIR)
		_ = unix.Unlinkat(rootFD, "claims", unix.AT_REMOVEDIR)
		_ = unix.Unlinkat(rootFD, "commits", unix.AT_REMOVEDIR)
		_ = unix.Unlinkat(rootFD, "artifacts", unix.AT_REMOVEDIR)
		_ = unix.Unlinkat(rootFD, ".staging", unix.AT_REMOVEDIR)
		_ = unix.Close(rootFD)
	}
	_ = unix.Unlinkat(parentFD, rootName, unix.AT_REMOVEDIR)
}
