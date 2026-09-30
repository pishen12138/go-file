package authn

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestShareV2TokenRoundTripAndLegacyRejection(t *testing.T) {
	manager := &Manager{
		random:       bytes.NewReader(bytes.Repeat([]byte{0x4a}, shareV2TokenSize)),
		shareHMACKey: bytes.Repeat([]byte{0x66}, 32),
		keys:         KeySet{Audit: HMACKey{ID: "audit-test", Material: bytes.Repeat([]byte{0x33}, 32)}},
	}
	token, mac, err := manager.newShareV2Token()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(token, shareV2Prefix) || !validOpaqueID(strings.TrimPrefix(token, shareV2Prefix)) || len(mac) != sha256.Size {
		t.Fatalf("generated token/mac = %q/%x", token, mac)
	}
	secret, err := parseShareV2Token(token)
	if err != nil || len(secret) != shareV2TokenSize {
		t.Fatalf("parseShareV2Token() = %x, %v", secret, err)
	}
	if !bytes.Equal(mac, manager.shareV2TokenHMAC(secret)) || shareV2TokenBinding(manager, token) != hex.EncodeToString(mac) {
		t.Fatalf("token HMAC binding mismatch")
	}

	for _, invalid := range []string{
		"",
		"gfs_v1_" + strings.Repeat("A", 43),
		shareV2Prefix + strings.Repeat("A", 42) + "=",
		shareV2Prefix + strings.Repeat("A", 42) + ".",
	} {
		if _, err := parseShareV2Token(invalid); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("parseShareV2Token(%q) error = %v, want ErrInvalidCredentials", invalid, err)
		}
	}
}

func TestShareV2ProjectionValidatorsMatchDurableStateShapes(t *testing.T) {
	baseShare := shareV2Projection{
		ID: 1, OwnerUserID: 2, CreatorUserID: 2, TargetType: "resource", ResourceID: sql.NullInt64{Int64: 3, Valid: true},
		TokenHMAC: bytes.Repeat([]byte{0x11}, 32), KeyID: shareV2KeyID, DisplayName: "owner", ExpiresAt: 20, CreatedAt: 10, UpdatedAt: 10, Version: 1,
	}
	if !validShareV2Projection(baseShare) {
		t.Fatal("valid resource Share projection was rejected")
	}
	for _, mutate := range []func(*shareV2Projection){
		func(value *shareV2Projection) { value.FolderID = sql.NullInt64{Int64: 4, Valid: true} },
		func(value *shareV2Projection) { value.TargetType = "folder" },
		func(value *shareV2Projection) { value.RevokedAt = sql.NullInt64{Int64: 20, Valid: true} },
		func(value *shareV2Projection) { value.Version = 2 },
		func(value *shareV2Projection) { value.DisplayName = "" },
	} {
		value := baseShare
		mutate(&value)
		if validShareV2Projection(value) {
			t.Fatalf("invalid Share projection accepted: %+v", value)
		}
	}
	revoked := baseShare
	revoked.RevokedAt = sql.NullInt64{Int64: 20, Valid: true}
	revoked.RevocationCause = sql.NullString{String: "owner", Valid: true}
	revoked.Version = 2
	revoked.UpdatedAt = 20
	if !validShareV2Projection(revoked) {
		t.Fatal("valid revoked Share projection was rejected")
	}

	finite := shareDownloadPolicyProjection{ShareID: 1, MaxDownloads: sql.NullInt64{Int64: 5, Valid: true}, ConsumedDownloads: 2, ReservedDownloads: 3, Version: 1, UpdatedAt: 10}
	if !validShareDownloadPolicyProjection(finite) {
		t.Fatal("valid finite policy was rejected")
	}
	finite.ReservedDownloads = 4
	if validShareDownloadPolicyProjection(finite) {
		t.Fatal("policy over remaining capacity was accepted")
	}
	if !validShareDownloadPolicyProjection(shareDownloadPolicyProjection{ShareID: 1, ConsumedDownloads: 1, ReservedDownloads: 2, Version: 1, UpdatedAt: 10}) {
		t.Fatal("valid unlimited policy was rejected")
	}

	for _, state := range []string{"active", "released", "expired"} {
		value := runtimeInstanceProjection{FencingToken: 1, InstanceID: strings.Repeat("A", 43), State: state, StartedAt: 10, HeartbeatAt: 20}
		if state == "active" {
			value.CurrentMarker = sql.NullInt64{Int64: 1, Valid: true}
			value.LeaseExpiresAt = 30
			value.UpdatedAt = 20
		} else {
			value.LeaseExpiresAt = 30
			value.StoppedAt = sql.NullInt64{Int64: 25, Valid: true}
			value.UpdatedAt = 25
		}
		if !validRuntimeInstanceProjection(value) {
			t.Fatalf("valid %s runtime projection was rejected", state)
		}
	}

	baseAttempt := transferAttemptProjection{
		ID: strings.Repeat("B", 43), ShareID: 1, ResourceID: 3, OwnerUserID: 2, BlobID: 4, ResponseSizeBytes: 0,
		BlobSHA256: bytes.Repeat([]byte{0x22}, 32), ArtifactIdentity: strings.Repeat("a", 48), AdmittedShareVersion: 1,
		RuntimeInstanceID: strings.Repeat("A", 43), RuntimeFencingToken: 1, State: "admitted", StateVersion: 1,
		AdmissionExpiresAt: 20, CreatedAt: 10, UpdatedAt: 10,
	}
	if !validTransferAttemptProjection(baseAttempt) {
		t.Fatal("valid admitted attempt was rejected")
	}
	for _, test := range []struct {
		state        string
		stateVersion int64
		writeAt      sql.NullInt64
		finalizedAt  sql.NullInt64
		updatedAt    int64
	}{
		{state: "released_prewrite", stateVersion: 2, finalizedAt: sql.NullInt64{Int64: 12, Valid: true}, updatedAt: 12},
		{state: "write_intent", stateVersion: 2, writeAt: sql.NullInt64{Int64: 12, Valid: true}, updatedAt: 12},
		{state: "completed", stateVersion: 3, writeAt: sql.NullInt64{Int64: 12, Valid: true}, finalizedAt: sql.NullInt64{Int64: 15, Valid: true}, updatedAt: 15},
		{state: "interrupted", stateVersion: 3, writeAt: sql.NullInt64{Int64: 12, Valid: true}, finalizedAt: sql.NullInt64{Int64: 15, Valid: true}, updatedAt: 15},
		{state: "unknown", stateVersion: 3, writeAt: sql.NullInt64{Int64: 12, Valid: true}, finalizedAt: sql.NullInt64{Int64: 15, Valid: true}, updatedAt: 15},
	} {
		value := baseAttempt
		value.State, value.StateVersion, value.WriteIntentAt, value.FinalizedAt, value.UpdatedAt = test.state, test.stateVersion, test.writeAt, test.finalizedAt, test.updatedAt
		if !validTransferAttemptProjection(value) {
			t.Fatalf("valid %s attempt was rejected", test.state)
		}
	}
	invalidAttempt := baseAttempt
	invalidAttempt.State = "completed"
	invalidAttempt.StateVersion = 2
	if validTransferAttemptProjection(invalidAttempt) {
		t.Fatal("completed attempt with invalid state version was accepted")
	}
	invalidAttempt = baseAttempt
	invalidAttempt.ArtifactIdentity = strings.Repeat("G", 48)
	if validTransferAttemptProjection(invalidAttempt) {
		t.Fatal("non-hex artifact identity was accepted")
	}
	invalidAttempt.ArtifactIdentity = strings.Repeat("A", 48)
	if validTransferAttemptProjection(invalidAttempt) {
		t.Fatal("uppercase hex artifact identity was accepted")
	}

	if !validShareAccessEventProjection(shareAccessEventProjection{EventID: strings.Repeat("C", 43), ShareID: 1, Kind: "page_view", OccurredAt: 10}, false) {
		t.Fatal("valid page event was rejected")
	}
	if !validShareAccessEventProjection(shareAccessEventProjection{EventID: strings.Repeat("C", 43), ShareID: 1, Kind: "download", TransferAttemptID: strings.Repeat("C", 43), OccurredAt: 10}, true) {
		t.Fatal("valid download event was rejected")
	}
}

func TestRequireShareV2SchemaRequiresCleanAuthenticatedAuthority(t *testing.T) {
	for _, test := range []struct {
		name    string
		version int
		want    error
	}{
		{name: "absent", version: 9, want: ErrServiceUnavailable},
		{name: "clean authority", version: 10, want: nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			environment := newTestEnvironmentAtVersion(t, 2, test.version)
			if test.version == 10 {
				bootstrapAdmin(t, environment)
			}
			tx, err := environment.db.BeginTx(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			err = environment.manager.requireShareV2SchemaTx(context.Background(), tx)
			_ = tx.Rollback()
			if !errors.Is(err, test.want) {
				t.Fatalf("requireShareV2SchemaTx() error = %v, want %v", err, test.want)
			}
		})
	}
}

func TestShareV2ProjectionTimestampMetadataUsesUTC(t *testing.T) {
	value := fromMicros(time.Date(2026, 7, 26, 12, 0, 0, 123456000, time.FixedZone("test", 3600)).UnixMicro())
	if value.Location() != time.UTC || value.Nanosecond() != 123456000 {
		t.Fatalf("fromMicros() = %v", value)
	}
}
