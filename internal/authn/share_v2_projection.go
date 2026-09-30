package authn

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"unicode/utf8"
)

const (
	shareV2Prefix    = "gfs_v2_"
	shareV2KeyID     = "share-hmac-v2"
	shareV2TokenSize = 32
	shareV2IDLength  = 43
)

// These projections mirror the v10 rows without exposing database-only
// capability material through the public authn types.
type shareV2Projection struct {
	ID, OwnerUserID, CreatorUserID int64
	TargetType                     string
	ResourceID, FolderID           sql.NullInt64
	TokenHMAC                      []byte
	KeyID                          string
	DisplayName                    string
	ExpiresAt                      int64
	RevokedAt                      sql.NullInt64
	RevocationCause                sql.NullString
	Version, CreatedAt, UpdatedAt  int64
}

type shareDownloadPolicyProjection struct {
	ShareID, ConsumedDownloads, ReservedDownloads, Version, UpdatedAt int64
	MaxDownloads                                                      sql.NullInt64
}

type shareCounterProjection struct {
	ShareID, PageViewCount, DownloadCount, UpdatedAt int64
}

type runtimeInstanceProjection struct {
	FencingToken                           int64
	InstanceID, State                      string
	CurrentMarker                          sql.NullInt64
	StartedAt, HeartbeatAt, LeaseExpiresAt int64
	StoppedAt                              sql.NullInt64
	UpdatedAt                              int64
}

type transferAttemptProjection struct {
	ID, RuntimeInstanceID, State                            string
	ShareID, ResourceID, OwnerUserID, BlobID                int64
	ResponseSizeBytes                                       int64
	BlobSHA256                                              []byte
	ArtifactIdentity                                        string
	AdmittedShareVersion, RuntimeFencingToken, StateVersion int64
	AdmissionExpiresAt, CreatedAt, UpdatedAt                int64
	WriteIntentAt, FinalizedAt                              sql.NullInt64
}

type shareAccessEventProjection struct {
	EventID, Kind, TransferAttemptID string
	ShareID, OccurredAt              int64
}

func (m *Manager) requireShareV2SchemaTx(ctx context.Context, tx *sql.Tx) error {
	state, err := shareSchemaStateTx(ctx, tx)
	if err != nil {
		return err
	}
	if state != shareAuthoritySchemaClean {
		return ErrServiceUnavailable
	}
	if err := m.verifyShareAuthorityRowsOnlyTx(ctx, tx); err != nil {
		return err
	}
	return nil
}

// requireRuntimeSchemaTx permits the pre-bootstrap v10 database, whose m6
// tables are intentionally empty, while still requiring the authenticated
// Share authority for installed runtimes.
func (m *Manager) requireRuntimeSchemaTx(ctx context.Context, tx *sql.Tx) error {
	state, err := shareSchemaStateTx(ctx, tx)
	if err != nil {
		return err
	}
	if state != shareAuthoritySchemaClean {
		return ErrServiceUnavailable
	}
	var authorityRows, installedRows, businessRows int64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m6_share_authority`).Scan(&authorityRows); err != nil {
		return ErrInternal
	}
	if authorityRows == 1 {
		return m.verifyShareAuthorityRowsOnlyTx(ctx, tx)
	}
	if authorityRows != 0 {
		return ErrAuditIntegrity
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_install_state WHERE id = 1 AND installed_at IS NOT NULL`).Scan(&installedRows); err != nil {
		return ErrInternal
	}
	if err := tx.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM m6_shares) +
		(SELECT COUNT(*) FROM m6_share_download_policies) +
		(SELECT COUNT(*) FROM m6_share_counters) +
		(SELECT COUNT(*) FROM m6_runtime_instances) +
		(SELECT COUNT(*) FROM m6_transfer_attempts) +
		(SELECT COUNT(*) FROM m6_share_access_events)`).Scan(&businessRows); err != nil {
		return ErrInternal
	}
	if installedRows != 0 || businessRows != 0 {
		return ErrAuditIntegrity
	}
	return nil
}

func scanShareV2Projection(scanner rowScanner) (shareV2Projection, error) {
	var value shareV2Projection
	if err := scanner.Scan(
		&value.ID, &value.OwnerUserID, &value.CreatorUserID, &value.TargetType, &value.ResourceID, &value.FolderID,
		&value.TokenHMAC, &value.KeyID, &value.DisplayName, &value.ExpiresAt, &value.RevokedAt, &value.RevocationCause,
		&value.Version, &value.CreatedAt, &value.UpdatedAt,
	); err != nil {
		return shareV2Projection{}, err
	}
	if !validShareV2Projection(value) {
		return shareV2Projection{}, ErrAuditIntegrity
	}
	return value, nil
}

func scanShareDownloadPolicyProjection(scanner rowScanner) (shareDownloadPolicyProjection, error) {
	var value shareDownloadPolicyProjection
	if err := scanner.Scan(&value.ShareID, &value.MaxDownloads, &value.ConsumedDownloads, &value.ReservedDownloads, &value.Version, &value.UpdatedAt); err != nil {
		return shareDownloadPolicyProjection{}, err
	}
	if !validShareDownloadPolicyProjection(value) {
		return shareDownloadPolicyProjection{}, ErrAuditIntegrity
	}
	return value, nil
}

func scanShareCounterProjection(scanner rowScanner) (shareCounterProjection, error) {
	var value shareCounterProjection
	if err := scanner.Scan(&value.ShareID, &value.PageViewCount, &value.DownloadCount, &value.UpdatedAt); err != nil {
		return shareCounterProjection{}, err
	}
	if !validShareCounterProjection(value) {
		return shareCounterProjection{}, ErrAuditIntegrity
	}
	return value, nil
}

func scanRuntimeInstanceProjection(scanner rowScanner) (runtimeInstanceProjection, error) {
	var value runtimeInstanceProjection
	if err := scanner.Scan(&value.FencingToken, &value.InstanceID, &value.CurrentMarker, &value.State, &value.StartedAt, &value.HeartbeatAt, &value.LeaseExpiresAt, &value.StoppedAt, &value.UpdatedAt); err != nil {
		return runtimeInstanceProjection{}, err
	}
	if !validRuntimeInstanceProjection(value) {
		return runtimeInstanceProjection{}, ErrAuditIntegrity
	}
	return value, nil
}

func scanTransferAttemptProjection(scanner rowScanner) (transferAttemptProjection, error) {
	var value transferAttemptProjection
	if err := scanner.Scan(
		&value.ID, &value.ShareID, &value.ResourceID, &value.OwnerUserID, &value.BlobID, &value.ResponseSizeBytes,
		&value.BlobSHA256, &value.ArtifactIdentity, &value.AdmittedShareVersion, &value.RuntimeInstanceID,
		&value.RuntimeFencingToken, &value.State, &value.StateVersion, &value.AdmissionExpiresAt, &value.WriteIntentAt,
		&value.CreatedAt, &value.FinalizedAt, &value.UpdatedAt,
	); err != nil {
		return transferAttemptProjection{}, err
	}
	if !validTransferAttemptProjection(value) {
		return transferAttemptProjection{}, ErrAuditIntegrity
	}
	return value, nil
}

func scanShareAccessEventProjection(scanner rowScanner) (shareAccessEventProjection, error) {
	var value shareAccessEventProjection
	var attempt sql.NullString
	if err := scanner.Scan(&value.EventID, &value.ShareID, &attempt, &value.Kind, &value.OccurredAt); err != nil {
		return shareAccessEventProjection{}, err
	}
	value.TransferAttemptID = attempt.String
	if !validShareAccessEventProjection(value, attempt.Valid) {
		return shareAccessEventProjection{}, ErrAuditIntegrity
	}
	return value, nil
}

func validShareV2Projection(value shareV2Projection) bool {
	if value.ID <= 0 || value.OwnerUserID <= 0 || value.CreatorUserID != value.OwnerUserID ||
		value.TargetType != "resource" && value.TargetType != "folder" || len(value.TokenHMAC) != sha256.Size ||
		value.KeyID != shareV2KeyID || !validPrintableASCII(value.KeyID, 1, 64) || !validShareDisplayName(value.DisplayName) ||
		value.ExpiresAt <= value.CreatedAt || value.CreatedAt <= 0 || value.UpdatedAt < value.CreatedAt {
		return false
	}
	if value.TargetType == "resource" {
		if !value.ResourceID.Valid || value.ResourceID.Int64 <= 0 || value.FolderID.Valid {
			return false
		}
	} else if !value.FolderID.Valid || value.FolderID.Int64 <= 0 || value.ResourceID.Valid {
		return false
	}
	if value.RevokedAt.Valid {
		return value.RevokedAt.Int64 >= value.CreatedAt && value.RevocationCause.Valid && validShareRevocationCause(value.RevocationCause.String) &&
			value.Version == 2 && value.UpdatedAt == value.RevokedAt.Int64
	}
	return !value.RevocationCause.Valid && value.Version == 1 && value.UpdatedAt == value.CreatedAt
}

func validShareDownloadPolicyProjection(value shareDownloadPolicyProjection) bool {
	if value.ShareID <= 0 || value.ConsumedDownloads < 0 || value.ReservedDownloads < 0 || value.Version <= 0 || value.UpdatedAt <= 0 {
		return false
	}
	if !value.MaxDownloads.Valid {
		return true
	}
	if value.MaxDownloads.Int64 <= 0 || value.ConsumedDownloads > value.MaxDownloads.Int64 {
		return false
	}
	return value.ReservedDownloads <= value.MaxDownloads.Int64-value.ConsumedDownloads
}

func validShareCounterProjection(value shareCounterProjection) bool {
	return value.ShareID > 0 && value.PageViewCount >= 0 && value.DownloadCount >= 0 && value.UpdatedAt > 0
}

func validRuntimeInstanceProjection(value runtimeInstanceProjection) bool {
	if value.FencingToken <= 0 || !validOpaqueID(value.InstanceID) || value.StartedAt <= 0 || value.HeartbeatAt < value.StartedAt ||
		value.LeaseExpiresAt <= value.StartedAt || value.UpdatedAt < value.StartedAt {
		return false
	}
	if value.State == "active" {
		return value.CurrentMarker.Valid && value.CurrentMarker.Int64 == 1 && !value.StoppedAt.Valid &&
			value.HeartbeatAt < value.LeaseExpiresAt && value.UpdatedAt == value.HeartbeatAt
	}
	if value.State != "released" && value.State != "expired" {
		return false
	}
	return !value.CurrentMarker.Valid && value.StoppedAt.Valid && value.StoppedAt.Int64 >= value.HeartbeatAt &&
		value.UpdatedAt == value.StoppedAt.Int64
}

func validTransferAttemptProjection(value transferAttemptProjection) bool {
	if !validOpaqueID(value.ID) || value.ShareID <= 0 || value.ResourceID <= 0 || value.OwnerUserID <= 0 || value.BlobID <= 0 ||
		value.ResponseSizeBytes < 0 || len(value.BlobSHA256) != sha256.Size || !validArtifactIdentity(value.ArtifactIdentity) ||
		value.AdmittedShareVersion <= 0 || !validOpaqueID(value.RuntimeInstanceID) || value.RuntimeFencingToken <= 0 || value.StateVersion <= 0 ||
		value.CreatedAt <= 0 || value.AdmissionExpiresAt <= value.CreatedAt || value.UpdatedAt < value.CreatedAt {
		return false
	}
	if value.WriteIntentAt.Valid && value.WriteIntentAt.Int64 < value.CreatedAt || value.FinalizedAt.Valid && value.FinalizedAt.Int64 < value.CreatedAt {
		return false
	}
	switch value.State {
	case "admitted":
		return value.StateVersion == 1 && !value.WriteIntentAt.Valid && !value.FinalizedAt.Valid && value.UpdatedAt == value.CreatedAt
	case "released_prewrite":
		return value.StateVersion == 2 && !value.WriteIntentAt.Valid && value.FinalizedAt.Valid && value.UpdatedAt == value.FinalizedAt.Int64
	case "write_intent":
		return value.StateVersion == 2 && value.WriteIntentAt.Valid && !value.FinalizedAt.Valid && value.UpdatedAt == value.WriteIntentAt.Int64
	case "completed", "interrupted", "unknown":
		return value.StateVersion == 3 && value.WriteIntentAt.Valid && value.FinalizedAt.Valid && value.FinalizedAt.Int64 >= value.WriteIntentAt.Int64 && value.UpdatedAt == value.FinalizedAt.Int64
	default:
		return false
	}
}

func validShareAccessEventProjection(value shareAccessEventProjection, attemptPresent bool) bool {
	if !validOpaqueID(value.EventID) || value.ShareID <= 0 || value.OccurredAt <= 0 {
		return false
	}
	if value.Kind == "page_view" {
		return !attemptPresent && value.TransferAttemptID == ""
	}
	return value.Kind == "download" && attemptPresent && value.TransferAttemptID == value.EventID && validOpaqueID(value.TransferAttemptID)
}

func validShareRevocationCause(value string) bool {
	switch value {
	case "owner", "account_disable", "resource_recycle", "restore":
		return true
	default:
		return false
	}
}

func validShareDisplayName(value string) bool {
	return utf8.ValidString(value) && utf8.RuneCountInString(value) >= 1 && utf8.RuneCountInString(value) <= 191
}

func validPrintableASCII(value string, minimum, maximum int) bool {
	if len(value) < minimum || len(value) > maximum {
		return false
	}
	for index := range value {
		if value[index] < 0x20 || value[index] > 0x7e {
			return false
		}
	}
	return true
}

func validOpaqueID(value string) bool {
	if len(value) != shareV2IDLength {
		return false
	}
	for index := range value {
		valueByte := value[index]
		if valueByte >= 'a' && valueByte <= 'z' || valueByte >= 'A' && valueByte <= 'Z' || valueByte >= '0' && valueByte <= '9' || valueByte == '_' || valueByte == '-' {
			continue
		}
		return false
	}
	return true
}

func parseShareV2Token(token string) ([]byte, error) {
	if len(token) != len(shareV2Prefix)+shareV2IDLength || !strings.HasPrefix(token, shareV2Prefix) {
		return nil, ErrInvalidCredentials
	}
	encoded := token[len(shareV2Prefix):]
	secret, err := base64.RawURLEncoding.Strict().DecodeString(encoded)
	if err != nil || len(secret) != shareV2TokenSize || base64.RawURLEncoding.EncodeToString(secret) != encoded {
		return nil, ErrInvalidCredentials
	}
	return secret, nil
}

func (m *Manager) shareV2TokenHMAC(secret []byte) []byte {
	return keyedHMAC(HMACKey{ID: shareV2KeyID, Material: m.shareHMACKey}, "share-token-v2", secret)
}

func (m *Manager) newShareV2Token() (string, []byte, error) {
	secret, err := m.randomBytes(shareV2TokenSize)
	if err != nil {
		return "", nil, err
	}
	token := shareV2Prefix + base64.RawURLEncoding.EncodeToString(secret)
	if !validOpaqueID(token[len(shareV2Prefix):]) {
		return "", nil, ErrRandom
	}
	return token, m.shareV2TokenHMAC(secret), nil
}

func shareV2TokenBinding(m *Manager, token string) string {
	secret, err := parseShareV2Token(token)
	if err != nil {
		return ""
	}
	return hex.EncodeToString(m.shareV2TokenHMAC(secret))
}
