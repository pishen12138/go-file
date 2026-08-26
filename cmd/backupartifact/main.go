package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"go-file/internal/backupartifact"
	"go-file/internal/buildinfo"
)

const helpText = `Usage:
  backupartifact --version
  backupartifact registry validate --registry ABS
  backupartifact policy create --registry ABS --out ABS --artifact-id H32 --policy-id H32 --artifact-kind KIND --candidate-sha256 H64 --backup-point-id H32 --captured-at UTC --transport-mode MODE --payload-contract-sha256 H64 --payload-sha256 H64 --payload-size UINT --recipient-key-id KEY_ID... --signing-key-id KEY_ID
  backupartifact policy validate --policy ABS --registry ABS
  backupartifact reference init --root ABS --backend-id H32
  backupartifact reference seal --root ABS --policy ABS --registry ABS --signing-key-file ABS
	backupartifact reference measure-application --reference-test --fifo-dir ABS --registry ABS --out ABS --artifact-id H32 --policy-id H32 --candidate-sha256 H64 --backup-point-id H32 --captured-at UTC --transport-mode MODE --recipient-key-id KEY_ID... --signing-key-id KEY_ID
	backupartifact reference seal-application --reference-test --fifo-dir ABS --root ABS --policy ABS --registry ABS --signing-key-file ABS
	backupartifact reference validate-backend --root ABS
	backupartifact reference check --root ABS --policy ABS --registry ABS --identity-file ABS
	backupartifact reference verify --root ABS --policy ABS --registry ABS --identity-file ABS --claim-id H32
	backupartifact reference reconcile-commit --root ABS --policy ABS --registry ABS --identity-file ABS

The Linux-only reference filesystem backend is production_capable=false. Reference
application commands additionally require GFP_ALLOW_REFERENCE_BACKUP_TEST_ONLY=1.
Seal reads plaintext only from standard input or fixed FIFOs and never provides
plaintext output.
`

type parsedFlags struct {
	values     map[string]string
	recipients []string
}

type result struct {
	ArtifactID        string `json:"artifact_id,omitempty"`
	BackendID         string `json:"backend_id,omitempty"`
	Claimed           bool   `json:"claimed"`
	IdentityKeyID     string `json:"identity_key_id,omitempty"`
	ProductionCapable bool   `json:"production_capable"`
	ProductionGate    string `json:"production_gate"`
	Status            string `json:"status"`
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = os.Stdin.Close()
			stop()
		case <-done:
		}
	}()
	code := realMainContext(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	close(done)
	stop()
	os.Exit(code)
}

func realMain(arguments []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return realMainContext(context.Background(), arguments, stdin, stdout, stderr)
}

func realMainContext(ctx context.Context, arguments []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if err := buildinfo.Validate(); err != nil {
		fmt.Fprintln(stderr, "backupartifact: invalid build metadata")
		return 1
	}
	if err := runContext(ctx, arguments, stdin, stdout); err != nil {
		fmt.Fprintln(stderr, redactedError(err))
		return 1
	}
	return 0
}

func run(arguments []string, stdin io.Reader, stdout io.Writer) error {
	return runContext(context.Background(), arguments, stdin, stdout)
}

func runContext(ctx context.Context, arguments []string, stdin io.Reader, stdout io.Writer) error {
	if len(arguments) == 1 && (arguments[0] == "version" || arguments[0] == "-version" || arguments[0] == "--version") {
		_, err := fmt.Fprintln(stdout, buildinfo.StringFor("backupartifact"))
		return err
	}
	if len(arguments) == 1 && (arguments[0] == "help" || arguments[0] == "--help" || arguments[0] == "-h") {
		_, err := io.WriteString(stdout, helpText)
		return err
	}
	if len(arguments) < 2 {
		return backupartifact.ErrInvalidRecord
	}
	if !platformSupported() {
		return backupartifact.ErrUnsupportedPlatform
	}
	switch arguments[0] + " " + arguments[1] {
	case "registry validate":
		flags, err := parseFlags(arguments[2:], "registry")
		if err != nil {
			return err
		}
		registry, err := readRecord(flags.values["registry"])
		if err != nil {
			return err
		}
		if _, err := backupartifact.DecodeKeyRegistry(registry); err != nil {
			return err
		}
		return writeResult(stdout, result{ProductionCapable: false, ProductionGate: "NO_GO", Status: "REGISTRY_VALID"})
	case "policy create":
		return createPolicy(arguments[2:], stdout)
	case "policy validate":
		flags, err := parseFlags(arguments[2:], "policy", "registry")
		if err != nil {
			return err
		}
		policy, registry, err := readPolicyRegistry(flags)
		if err != nil {
			return err
		}
		if err := backupartifact.ValidatePolicy(policy, registry); err != nil {
			return err
		}
		decoded, _ := backupartifact.DecodePolicy(policy)
		status := legacyApplicationStatus(decoded, "POLICY_VALID")
		return writeResult(stdout, result{ArtifactID: decoded.ArtifactID, ProductionCapable: false, ProductionGate: "NO_GO", Status: status})
	case "reference init":
		flags, err := parseFlags(arguments[2:], "root", "backend-id")
		if err != nil {
			return err
		}
		backend, err := backupartifact.InitReferenceBackend(flags.values["root"], flags.values["backend-id"])
		if err != nil {
			return err
		}
		defer backend.Close()
		capabilities, err := backend.Capabilities(context.Background())
		if err != nil {
			return err
		}
		return writeResult(stdout, result{BackendID: capabilities.BackendID, ProductionCapable: false, ProductionGate: "NO_GO", Status: "REFERENCE_BACKEND_INITIALIZED"})
	case "reference seal":
		return seal(ctx, arguments[2:], stdin, stdout)
	case "reference measure-application":
		return measureApplication(ctx, arguments[2:], stdout)
	case "reference seal-application":
		return sealApplication(ctx, arguments[2:], stdout)
	case "reference validate-backend":
		return validateReferenceBackend(ctx, arguments[2:], stdout)
	case "reference check":
		return checkContext(ctx, arguments[2:], stdout, false)
	case "reference verify":
		return checkContext(ctx, arguments[2:], stdout, true)
	case "reference reconcile-commit":
		return reconcileCommitContext(ctx, arguments[2:], stdout)
	default:
		return backupartifact.ErrInvalidRecord
	}
}

func createPolicy(arguments []string, stdout io.Writer) error {
	flags, err := parseFlags(arguments,
		"registry", "out", "artifact-id", "policy-id", "artifact-kind", "candidate-sha256", "backup-point-id", "captured-at",
		"transport-mode", "payload-contract-sha256", "payload-sha256", "payload-size", "recipient-key-id", "signing-key-id",
	)
	if err != nil || len(flags.recipients) == 0 {
		return backupartifact.ErrInvalidRecord
	}
	if flags.values["artifact-kind"] == backupartifact.ArtifactKindApplication {
		return backupartifact.ErrReferenceOnly
	}
	registryBytes, err := readRecord(flags.values["registry"])
	if err != nil {
		return err
	}
	registry, err := backupartifact.DecodeKeyRegistry(registryBytes)
	if err != nil {
		return err
	}
	payloadSize, err := parsePositiveUint(flags.values["payload-size"])
	if err != nil {
		return err
	}
	policy, err := backupartifact.NewPolicy(backupartifact.PolicySpec{
		ArtifactID: flags.values["artifact-id"], ArtifactKind: flags.values["artifact-kind"], BackupPointID: flags.values["backup-point-id"],
		CandidateSHA256: flags.values["candidate-sha256"], CapturedAt: flags.values["captured-at"],
		PayloadContractSHA256: flags.values["payload-contract-sha256"], PayloadSHA256: flags.values["payload-sha256"], PayloadSize: payloadSize,
		PolicyID: flags.values["policy-id"], RecipientKeyIDs: flags.recipients, SigningKeyID: flags.values["signing-key-id"],
		TransportMode: flags.values["transport-mode"],
	}, registry)
	if err != nil {
		return err
	}
	if err := writeCreateOnly(flags.values["out"], policy); err != nil {
		return err
	}
	decoded, _ := backupartifact.DecodePolicy(policy)
	return writeResult(stdout, result{ArtifactID: decoded.ArtifactID, ProductionCapable: false, ProductionGate: "NO_GO", Status: "POLICY_CREATED"})
}

func seal(ctx context.Context, arguments []string, stdin io.Reader, stdout io.Writer) error {
	flags, err := parseFlags(arguments, "root", "policy", "registry", "signing-key-file")
	if err != nil {
		return err
	}
	policy, registry, err := readPolicyRegistry(flags)
	if err != nil {
		return err
	}
	decodedPolicy, err := backupartifact.DecodePolicy(policy)
	if err != nil {
		return err
	}
	if decodedPolicy.ArtifactKind == backupartifact.ArtifactKindApplication {
		return backupartifact.ErrReferenceOnly
	}
	keyBytes, err := readSecret(flags.values["signing-key-file"], 256)
	if err != nil {
		return err
	}
	signingKey, err := backupartifact.ParseBackupSigningKey(keyBytes)
	if err != nil {
		return err
	}
	backend, err := backupartifact.OpenReferenceBackend(flags.values["root"])
	if err != nil {
		return err
	}
	defer backend.Close()
	service, err := backupartifact.NewService(backend, registry)
	if err != nil {
		return err
	}
	sealed, err := service.Seal(ctx, policy, stdin, signingKey)
	if err != nil {
		return err
	}
	return writeDurableResult(stdout, result{ArtifactID: sealed.ArtifactID, ProductionCapable: false, ProductionGate: "NO_GO", Status: "CREATED_PENDING_INDEPENDENT_READBACK"}, backupartifact.ErrCommitUnknown)
}

func measureApplication(ctx context.Context, arguments []string, stdout io.Writer) error {
	arguments, err := requireReferenceTest(arguments)
	if err != nil {
		return err
	}
	flags, err := parseFlags(arguments,
		"fifo-dir", "registry", "out", "artifact-id", "policy-id", "candidate-sha256", "backup-point-id", "captured-at",
		"transport-mode", "recipient-key-id", "signing-key-id",
	)
	if err != nil {
		return err
	}
	registryBytes, err := readRecord(flags.values["registry"])
	if err != nil {
		return err
	}
	registry, err := backupartifact.DecodeKeyRegistry(registryBytes)
	if err != nil {
		return err
	}
	sources, closeSources, err := openApplicationPayloadFIFOs(ctx, flags.values["fifo-dir"])
	if err != nil {
		return err
	}
	defer closeSources()
	measurement, err := backupartifact.MeasureApplicationPayload(ctx, sources)
	if err != nil {
		return err
	}
	policy, err := backupartifact.NewPolicy(backupartifact.PolicySpec{
		ArtifactID: flags.values["artifact-id"], ArtifactKind: backupartifact.ArtifactKindApplication, BackupPointID: flags.values["backup-point-id"],
		CandidateSHA256: flags.values["candidate-sha256"], CapturedAt: flags.values["captured-at"],
		PayloadContractSHA256: backupartifact.ApplicationPayloadContractSHA256(), PayloadSHA256: measurement.SHA256, PayloadSize: measurement.Size,
		PolicyID: flags.values["policy-id"], RecipientKeyIDs: flags.recipients, SigningKeyID: flags.values["signing-key-id"],
		TransportMode: flags.values["transport-mode"],
	}, registry)
	if err != nil {
		return err
	}
	if err := writeCreateOnly(flags.values["out"], policy); err != nil {
		return err
	}
	return writeResult(stdout, result{ArtifactID: flags.values["artifact-id"], ProductionCapable: false, ProductionGate: "NO_GO", Status: "REFERENCE_APPLICATION_POLICY_MEASURED"})
}

func sealApplication(ctx context.Context, arguments []string, stdout io.Writer) error {
	arguments, err := requireReferenceTest(arguments)
	if err != nil {
		return err
	}
	flags, err := parseFlags(arguments, "fifo-dir", "root", "policy", "registry", "signing-key-file")
	if err != nil {
		return err
	}
	policy, registry, err := readPolicyRegistry(flags)
	if err != nil {
		return err
	}
	keyBytes, err := readSecret(flags.values["signing-key-file"], 256)
	if err != nil {
		return err
	}
	signingKey, err := backupartifact.ParseBackupSigningKey(keyBytes)
	if err != nil {
		return err
	}
	backend, err := backupartifact.OpenReferenceBackend(flags.values["root"])
	if err != nil {
		return err
	}
	defer backend.Close()
	service, err := backupartifact.NewService(backend, registry)
	if err != nil {
		return err
	}
	sources, closeSources, err := openApplicationPayloadFIFOs(ctx, flags.values["fifo-dir"])
	if err != nil {
		return err
	}
	defer closeSources()
	sealed, err := service.SealApplicationPayload(ctx, policy, sources, signingKey)
	if err != nil {
		return err
	}
	return writeDurableResult(stdout, result{ArtifactID: sealed.ArtifactID, ProductionCapable: false, ProductionGate: "NO_GO", Status: "CREATED_PENDING_INDEPENDENT_READBACK"}, backupartifact.ErrCommitUnknown)
}

func requireReferenceTest(arguments []string) ([]string, error) {
	filtered := make([]string, 0, len(arguments)-1)
	found := false
	for _, argument := range arguments {
		if argument == "--reference-test" {
			if found {
				return nil, backupartifact.ErrInvalidRecord
			}
			found = true
			continue
		}
		filtered = append(filtered, argument)
	}
	if !found || os.Getenv("GFP_ALLOW_REFERENCE_BACKUP_TEST_ONLY") != "1" {
		return nil, backupartifact.ErrReferenceOnly
	}
	return filtered, nil
}

func validateReferenceBackend(ctx context.Context, arguments []string, stdout io.Writer) error {
	flags, err := parseFlags(arguments, "root")
	if err != nil {
		return err
	}
	if err := backupartifact.ProbeReferenceBackendUnknown(flags.values["root"]); err != nil {
		return err
	}
	capabilities, err := backupartifact.ValidateReferenceBackendForCreate(ctx, flags.values["root"])
	if err != nil {
		return err
	}
	return writeResult(stdout, result{
		BackendID: capabilities.BackendID, ProductionCapable: false, ProductionGate: "NO_GO", Status: "REFERENCE_BACKEND_VALID",
	})
}

func check(arguments []string, stdout io.Writer, claim bool) error {
	return checkContext(context.Background(), arguments, stdout, claim)
}

func checkContext(ctx context.Context, arguments []string, stdout io.Writer, claim bool) error {
	required := []string{"root", "policy", "registry", "identity-file"}
	if claim {
		required = append(required, "claim-id")
	}
	flags, err := parseFlags(arguments, required...)
	if err != nil {
		return err
	}
	policy, registry, err := readPolicyRegistry(flags)
	if err != nil {
		return err
	}
	identityBytes, err := readSecret(flags.values["identity-file"], 256)
	if err != nil {
		return err
	}
	identity, err := backupartifact.ParseX25519Identity(identityBytes)
	if err != nil {
		return err
	}
	backend, err := backupartifact.OpenReferenceBackend(flags.values["root"])
	if err != nil {
		return err
	}
	defer backend.Close()
	service, err := backupartifact.NewService(backend, registry)
	if err != nil {
		return err
	}
	var verified backupartifact.VerifyResult
	if claim {
		verified, err = service.VerifyAndClaim(ctx, policy, identity, flags.values["claim-id"])
	} else {
		verified, err = service.Check(ctx, policy, identity)
	}
	if err != nil {
		return err
	}
	status := "CHECKED_NOT_CLAIMED"
	if claim {
		status = "VERIFIED_CLAIMED"
	}
	policyRecord, _ := backupartifact.DecodePolicy(policy)
	status = legacyApplicationStatus(policyRecord, status)
	output := result{
		ArtifactID: verified.ArtifactID, Claimed: verified.Claimed, IdentityKeyID: verified.IdentityKeyID,
		ProductionCapable: false, ProductionGate: "NO_GO", Status: status,
	}
	if claim {
		return writeDurableResult(stdout, output, backupartifact.ErrClaimUnknown)
	}
	return writeResult(stdout, output)
}

func reconcileCommit(arguments []string, stdout io.Writer) error {
	return reconcileCommitContext(context.Background(), arguments, stdout)
}

func reconcileCommitContext(ctx context.Context, arguments []string, stdout io.Writer) error {
	var preflightErr error
	if root, ok := uniqueCanonicalRoot(arguments); ok {
		preflightErr = backupartifact.ProbeReferenceBackendUnknown(root)
		if preflightErr != nil && !errors.Is(preflightErr, backupartifact.ErrStagingUnknown) && !errors.Is(preflightErr, backupartifact.ErrCommitUnknown) && !errors.Is(preflightErr, backupartifact.ErrClaimUnknown) {
			return preflightErr
		}
	}
	flags, err := parseFlags(arguments, "root", "policy", "registry", "identity-file")
	if err != nil {
		return errors.Join(preflightErr, err)
	}
	policy, registry, err := readPolicyRegistry(flags)
	if err != nil {
		return errors.Join(preflightErr, err)
	}
	identityBytes, err := readSecret(flags.values["identity-file"], 256)
	if err != nil {
		return errors.Join(preflightErr, err)
	}
	identity, err := backupartifact.ParseX25519Identity(identityBytes)
	if err != nil {
		return errors.Join(preflightErr, err)
	}
	verified, err := backupartifact.ReconcileReferenceCommit(ctx, flags.values["root"], policy, registry, identity)
	if err != nil {
		return errors.Join(preflightErr, err)
	}
	policyRecord, _ := backupartifact.DecodePolicy(policy)
	status := legacyApplicationStatus(policyRecord, "COMMIT_RECONCILED_CHECKED_NOT_CLAIMED")
	output := result{
		ArtifactID: verified.ArtifactID, IdentityKeyID: verified.IdentityKeyID,
		ProductionCapable: false, ProductionGate: "NO_GO", Status: status,
	}
	return writeDurableResult(stdout, output, backupartifact.ErrCommitUnknown)
}

func uniqueCanonicalRoot(arguments []string) (string, bool) {
	rootIndex := -1
	for index, argument := range arguments {
		if argument == "--root" {
			if rootIndex != -1 {
				return "", false
			}
			rootIndex = index
		}
	}
	if rootIndex < 0 || rootIndex%2 != 0 || rootIndex+1 >= len(arguments) || strings.HasPrefix(arguments[rootIndex+1], "--") || !canonicalAbsolutePath(arguments[rootIndex+1]) {
		return "", false
	}
	return arguments[rootIndex+1], true
}

func legacyApplicationStatus(policy backupartifact.Policy, status string) string {
	if policy.Schema == backupartifact.PolicySchemaV1 && policy.ArtifactKind == backupartifact.ArtifactKindApplication {
		return "LEGACY_APPLICATION_" + status + "_REFERENCE_READBACK_ONLY"
	}
	return status
}

func parseFlags(arguments []string, names ...string) (parsedFlags, error) {
	allowed := make(map[string]bool, len(names))
	for _, name := range names {
		allowed[name] = true
	}
	parsed := parsedFlags{values: make(map[string]string)}
	if len(arguments)%2 != 0 {
		return parsedFlags{}, backupartifact.ErrInvalidRecord
	}
	for index := 0; index < len(arguments); index += 2 {
		flag, value := arguments[index], arguments[index+1]
		if !strings.HasPrefix(flag, "--") || value == "" || strings.HasPrefix(value, "--") {
			return parsedFlags{}, backupartifact.ErrInvalidRecord
		}
		name := strings.TrimPrefix(flag, "--")
		if !allowed[name] {
			return parsedFlags{}, backupartifact.ErrInvalidRecord
		}
		if name == "recipient-key-id" {
			parsed.recipients = append(parsed.recipients, value)
			continue
		}
		if _, duplicate := parsed.values[name]; duplicate {
			return parsedFlags{}, backupartifact.ErrInvalidRecord
		}
		parsed.values[name] = value
	}
	for name := range allowed {
		if name == "recipient-key-id" {
			if len(parsed.recipients) == 0 {
				return parsedFlags{}, backupartifact.ErrInvalidRecord
			}
			continue
		}
		if parsed.values[name] == "" {
			return parsedFlags{}, backupartifact.ErrInvalidRecord
		}
		if strings.HasSuffix(name, "file") || name == "registry" || name == "policy" || name == "root" || name == "out" || name == "fifo-dir" {
			if !canonicalAbsolutePath(parsed.values[name]) {
				return parsedFlags{}, backupartifact.ErrUnsafePath
			}
		}
	}
	return parsed, nil
}

func readPolicyRegistry(flags parsedFlags) ([]byte, []byte, error) {
	policy, err := readRecord(flags.values["policy"])
	if err != nil {
		return nil, nil, err
	}
	registry, err := readRecord(flags.values["registry"])
	if err != nil {
		return nil, nil, err
	}
	return policy, registry, nil
}

func readRecord(path string) ([]byte, error) {
	return readLimitedRegular(path, 1<<20)
}

func readSecret(path string, limit int64) ([]byte, error) {
	return readLimitedRegularWithPolicy(path, limit, true)
}

func readLimitedRegular(path string, limit int64) ([]byte, error) {
	return readLimitedRegularWithPolicy(path, limit, false)
}

func parsePositiveUint(value string) (uint64, error) {
	if value == "" || value[0] == '0' || strings.ContainsAny(value, "+-.eE") {
		return 0, backupartifact.ErrInvalidRecord
	}
	parsed, err := strconv.ParseUint(value, 10, 53)
	if err != nil || parsed == 0 || strconv.FormatUint(parsed, 10) != value || parsed > 9007199254740991 {
		return 0, backupartifact.ErrInvalidRecord
	}
	return parsed, nil
}

func canonicalAbsolutePath(path string) bool {
	return path != "" && filepath.IsAbs(path) && filepath.Clean(path) == path
}

func writeResult(output io.Writer, value result) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	written, err := output.Write(data)
	if err != nil {
		return err
	}
	if written != len(data) {
		return io.ErrShortWrite
	}
	return nil
}

func writeDurableResult(output io.Writer, value result, unknown error) error {
	if err := writeResult(output, value); err != nil {
		return errors.Join(unknown, fmt.Errorf("result delivery failed: %w", err))
	}
	return nil
}

func redactedError(err error) string {
	switch {
	case errors.Is(err, backupartifact.ErrCommitUnknown):
		return "backupartifact: artifact commit outcome is unknown"
	case errors.Is(err, backupartifact.ErrStagingUnknown):
		return "backupartifact: artifact staging cleanup outcome is unknown"
	case errors.Is(err, backupartifact.ErrClaimUnknown):
		return "backupartifact: artifact claim outcome is unknown"
	case errors.Is(err, backupartifact.ErrReplay):
		return "backupartifact: replay rejected"
	case errors.Is(err, backupartifact.ErrArtifactExists):
		return "backupartifact: create-only target already exists"
	case errors.Is(err, backupartifact.ErrIncorrectRecipient):
		return "backupartifact: recipient verification failed"
	case errors.Is(err, backupartifact.ErrArtifactTampered):
		return "backupartifact: artifact verification failed"
	case errors.Is(err, backupartifact.ErrUnsafePath):
		return "backupartifact: unsafe file path"
	case errors.Is(err, backupartifact.ErrKeyRevoked), errors.Is(err, backupartifact.ErrKeyNotActive), errors.Is(err, backupartifact.ErrKeyPurpose), errors.Is(err, backupartifact.ErrInvalidKey):
		return "backupartifact: key policy rejected"
	case errors.Is(err, backupartifact.ErrUnsupportedPlatform):
		return "backupartifact: operation is unsupported on this platform"
	default:
		return "backupartifact: operation rejected"
	}
}
