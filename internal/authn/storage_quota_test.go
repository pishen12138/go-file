package authn

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"strings"
	"sync"
	"testing"
	"time"

	"go-file/internal/intake"
)

func TestStorageQuotaAdmissionSettlementAndExplicitUnlimitedOverride(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 4, 11)
	admin := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	limitBytes, limitCount := int64(3), int64(1)
	if _, err := environment.manager.ReplaceUserPolicyOverride(context.Background(), session.Session.Actor, ReplaceUserPolicyOverrideRequest{
		UserID: admin.ID, ExpectedPolicyVersion: 1,
		NumericLimits: NullablePolicyLimits{StorageQuotaBytes: &limitBytes, MaxFileCount: &limitCount}, Audit: requestAudit(SourceWeb),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := environment.db.Exec(`UPDATE storage_quota_accounts SET limit_bytes = 0, limit_count = 0 WHERE user_id = ?`, admin.ID); err != nil {
		t.Fatal(err)
	}

	service := newIntakeService(t, environment)
	upload := func(name string, declared int64, payload string) error {
		_, err := service.Upload(context.Background(), intake.Request{Principal: bound, OriginalFilename: name, DeclaredMIME: "text/plain", ExpectedSize: &declared, Payload: bytes.NewBufferString(payload)})
		return err
	}
	if err := upload("over-limit.txt", 4, "four"); !errors.Is(err, intake.ErrQuotaExceeded) {
		t.Fatalf("Upload(over stale unlimited snapshot) error = %v, want ErrQuotaExceeded", err)
	}
	if err := upload("short.txt", 3, "ab"); !errors.Is(err, intake.ErrSizeMismatch) {
		t.Fatalf("Upload(short payload) error = %v, want ErrSizeMismatch", err)
	}
	if err := upload("fits.txt", 3, "abc"); err != nil {
		t.Fatalf("Upload(within quota) error = %v", err)
	}
	if err := upload("count-limit.txt", 0, ""); !errors.Is(err, intake.ErrQuotaExceeded) {
		t.Fatalf("Upload(over count limit) error = %v, want ErrQuotaExceeded", err)
	}
	if err := environment.manager.VerifyStorageQuota(context.Background()); err != nil {
		t.Fatalf("VerifyStorageQuota(limited) error = %v", err)
	}

	unlimited := int64(0)
	if _, err := environment.manager.ReplaceUserPolicyOverride(context.Background(), session.Session.Actor, ReplaceUserPolicyOverrideRequest{
		UserID: admin.ID, ExpectedPolicyVersion: 2,
		NumericLimits: NullablePolicyLimits{StorageQuotaBytes: &unlimited, MaxFileCount: &unlimited}, Audit: requestAudit(SourceWeb),
	}); err != nil {
		t.Fatal(err)
	}
	if err := upload("unlimited.txt", 4, "four"); err != nil {
		t.Fatalf("Upload(explicit unlimited override) error = %v", err)
	}

	var limitB, limitC, committedB, reservedB, committedC, reservedC int64
	if err := environment.db.QueryRow(`SELECT limit_bytes, limit_count, committed_bytes, reserved_bytes, committed_count, reserved_count FROM storage_quota_accounts WHERE user_id = ?`, admin.ID).Scan(&limitB, &limitC, &committedB, &reservedB, &committedC, &reservedC); err != nil {
		t.Fatal(err)
	}
	if limitB != 0 || limitC != 0 || committedB != 7 || reservedB != 0 || committedC != 2 || reservedC != 0 {
		t.Fatalf("quota account = limits %d/%d committed %d/%d reserved %d/%d", limitB, limitC, committedB, committedC, reservedB, reservedC)
	}
	var active, committed, released int64
	if err := environment.db.QueryRow(`SELECT SUM(state = 'active'), SUM(state = 'committed'), SUM(state = 'released') FROM storage_quota_reservations WHERE user_id = ?`, admin.ID).Scan(&active, &committed, &released); err != nil {
		t.Fatal(err)
	}
	if active != 0 || committed != 2 || released != 1 {
		t.Fatalf("quota reservations active=%d committed=%d released=%d", active, committed, released)
	}
	if err := environment.manager.VerifyStorageQuota(context.Background()); err != nil {
		t.Fatalf("VerifyStorageQuota(unlimited) error = %v", err)
	}
}

func TestDerivativeIntakeUsesByteOnlyQuota(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 4, 14)
	admin := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	service := newIntakeService(t, environment)
	source := []byte("source image")
	sourceSize := int64(len(source))
	resource, err := service.Upload(context.Background(), intake.Request{Principal: bound, OriginalFilename: "source.bin", DeclaredMIME: "application/octet-stream", ExpectedSize: &sourceSize, Payload: bytes.NewReader(source)})
	if err != nil {
		t.Fatal(err)
	}
	var encoded bytes.Buffer
	imageValue := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	imageValue.Set(0, 0, color.NRGBA{R: 255, A: 255})
	imageValue.Set(1, 0, color.NRGBA{B: 255, A: 255})
	if err := png.Encode(&encoded, imageValue); err != nil {
		t.Fatal(err)
	}
	thumbnailBytes := encoded.Bytes()
	thumbnailSize := int64(len(thumbnailBytes))
	result, err := service.Upload(context.Background(), intake.Request{
		Principal: bound, OriginalFilename: "thumbnail.png", DeclaredMIME: "image/png", ExpectedSize: &thumbnailSize, Payload: bytes.NewReader(thumbnailBytes),
		Metadata: intake.Metadata{Derivative: &intake.DerivativeMetadata{ResourceID: resource.ResourceID, Kind: "thumbnail", GeneratorVersion: 1, Width: 2, Height: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.ResourceID != resource.ResourceID {
		t.Fatalf("derivative result resource ID = %d, want %d", result.ResourceID, resource.ResourceID)
	}
	var derivatives, blobs, resources, committedBytes, committedCount int64
	if err := environment.db.QueryRow(`SELECT (SELECT COUNT(*) FROM resource_derivatives), (SELECT COUNT(*) FROM m4_blobs), (SELECT COUNT(*) FROM m4_resources), committed_bytes, committed_count FROM storage_quota_accounts WHERE user_id = ?`, admin.ID).Scan(&derivatives, &blobs, &resources, &committedBytes, &committedCount); err != nil {
		t.Fatal(err)
	}
	if derivatives != 1 || blobs != 2 || resources != 1 || committedBytes != sourceSize+thumbnailSize || committedCount != 1 {
		t.Fatalf("derivatives/blobs/resources/quota = %d/%d/%d/%d/%d", derivatives, blobs, resources, committedBytes, committedCount)
	}
	var purpose, targetType string
	var reservedCount, chargedCount int64
	if err := environment.db.QueryRow(`SELECT q.purpose, q.reserved_count, o.target_type, o.charged_count FROM resource_derivatives d JOIN storage_quota_objects o ON o.target_type = 'derivative' AND o.target_id = d.id JOIN storage_quota_reservations q ON q.purpose = 'derivative' AND q.subject_id = d.blob_id`).Scan(&purpose, &reservedCount, &targetType, &chargedCount); err != nil {
		t.Fatal(err)
	}
	if purpose != "derivative" || targetType != "derivative" || reservedCount != 0 || chargedCount != 0 {
		t.Fatalf("derivative quota = %s/%d %s/%d", purpose, reservedCount, targetType, chargedCount)
	}
	if err := environment.manager.VerifyStorageQuota(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.VerifyCommittedResourceProjection(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestV14PurgeCompletesEachBlobBeforeResource(t *testing.T) {
	environment := newTestEnvironmentAtVersion(t, 4, 14)
	admin := bootstrapAdmin(t, environment)
	session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
	bound, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
	if err != nil {
		t.Fatal(err)
	}
	service := newIntakeService(t, environment)
	source := []byte("source image")
	sourceSize := int64(len(source))
	resource, err := service.Upload(context.Background(), intake.Request{Principal: bound, OriginalFilename: "source.bin", DeclaredMIME: "application/octet-stream", ExpectedSize: &sourceSize, Payload: bytes.NewReader(source)})
	if err != nil {
		t.Fatal(err)
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	thumbnailSize := int64(encoded.Len())
	if _, err := service.Upload(context.Background(), intake.Request{
		Principal: bound, OriginalFilename: "thumbnail.png", DeclaredMIME: "image/png", ExpectedSize: &thumbnailSize, Payload: bytes.NewReader(encoded.Bytes()),
		Metadata: intake.Metadata{Derivative: &intake.DerivativeMetadata{ResourceID: resource.ResourceID, Kind: "thumbnail", GeneratorVersion: 1, Width: 1, Height: 1}},
	}); err != nil {
		t.Fatal(err)
	}
	environment.clock.Set(environment.clock.Now().Add(time.Second))
	if err := environment.manager.DeleteResource(context.Background(), session.Session.Actor, resource.ResourceID, requestAudit(SourceWeb)); err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.RequestPermanentDelete(context.Background(), session.Session.Actor, resource.ResourceID, requestAudit(SourceWeb)); err != nil {
		t.Fatal(err)
	}
	var jobs int64
	if err := environment.db.QueryRow(`SELECT COUNT(*) FROM purge_jobs WHERE resource_id = ?`, resource.ResourceID).Scan(&jobs); err != nil || jobs != 2 {
		t.Fatalf("purge jobs = %d, %v", jobs, err)
	}
	claim, err := environment.manager.ClaimPurgeJob(context.Background(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.BeginPurge(context.Background(), claim); err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.CompletePurge(context.Background(), claim); err != nil {
		t.Fatal(err)
	}
	var entryState string
	if err := environment.db.QueryRow(`SELECT state FROM recycle_entries WHERE resource_id = ?`, resource.ResourceID).Scan(&entryState); err != nil || entryState != "purge_pending" {
		t.Fatalf("partial entry state = %q, %v", entryState, err)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.VerifyStorageQuota(context.Background()); err != nil {
		t.Fatal(err)
	}
	claim, err = environment.manager.ClaimPurgeJob(context.Background(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.BeginPurge(context.Background(), claim); err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.CompletePurge(context.Background(), claim); err != nil {
		t.Fatal(err)
	}
	var committedBytes, committedCount, purged int64
	if err := environment.db.QueryRow(`SELECT committed_bytes, committed_count FROM storage_quota_accounts WHERE user_id = ?`, admin.ID).Scan(&committedBytes, &committedCount); err != nil {
		t.Fatal(err)
	}
	if err := environment.db.QueryRow(`SELECT state, (SELECT COUNT(*) FROM purge_jobs WHERE resource_id = ? AND state = 'purged') FROM recycle_entries WHERE resource_id = ?`, resource.ResourceID, resource.ResourceID).Scan(&entryState, &purged); err != nil {
		t.Fatal(err)
	}
	if entryState != "purged" || purged != 2 || committedBytes != 0 || committedCount != 0 {
		t.Fatalf("terminal state/jobs/quota = %s/%d/%d/%d", entryState, purged, committedBytes, committedCount)
	}
	if _, err := environment.manager.VerifyAuditChain(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := environment.manager.VerifyStorageQuota(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestStorageQuotaConcurrentLastByteAndLastCount(t *testing.T) {
	for _, test := range []struct {
		name                   string
		limitBytes, limitCount int64
	}{
		{name: "last byte", limitBytes: 3},
		{name: "last count", limitCount: 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			environment := newTestEnvironmentAtVersion(t, 4, 11)
			admin := bootstrapAdmin(t, environment)
			session := beginAndLogin(t, environment, admin.Username, testPassword, SourceWeb)
			actor, err := environment.manager.BindActor(context.Background(), session.Session.Actor, requestAudit(SourceWeb))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := environment.manager.ReplaceUserPolicyOverride(context.Background(), session.Session.Actor, ReplaceUserPolicyOverrideRequest{
				UserID: admin.ID, ExpectedPolicyVersion: 1,
				NumericLimits: NullablePolicyLimits{StorageQuotaBytes: &test.limitBytes, MaxFileCount: &test.limitCount}, Audit: requestAudit(SourceWeb),
			}); err != nil {
				t.Fatal(err)
			}
			size := int64(2)
			if _, err := newIntakeService(t, environment).Upload(context.Background(), intake.Request{
				Principal: actor, OriginalFilename: "seed.txt", DeclaredMIME: "text/plain", ExpectedSize: &size, Payload: bytes.NewBufferString("ab"),
			}); err != nil {
				t.Fatalf("seed Upload() error = %v", err)
			}

			start := make(chan struct{})
			results := make(chan error, 2)
			var ready sync.WaitGroup
			ready.Add(2)
			for contender := 0; contender < 2; contender++ {
				go func(contender int) {
					key := strings.Repeat(string('a'+rune(contender)), 64)
					reservation := intake.Reservation{
						StorageKey: key, ArtifactID: intakeArtifactID(key), OwnerID: actor.OwnerID(), Principal: actor,
						OriginalFilename: "contender.txt", DeclaredMIME: "text/plain", ExpectedSize: 1,
					}
					ready.Done()
					<-start
					results <- environment.manager.IntakeStore().Reserve(context.Background(), reservation, reservationAudit(reservation))
				}(contender)
			}
			ready.Wait()
			close(start)
			successes, denied := 0, 0
			for contender := 0; contender < 2; contender++ {
				switch err := <-results; {
				case err == nil:
					successes++
				case errors.Is(err, intake.ErrQuotaExceeded):
					denied++
				default:
					t.Fatalf("Reserve() error = %v", err)
				}
			}
			if successes != 1 || denied != 1 {
				t.Fatalf("Reserve() results: successes=%d quota_denied=%d, want 1 each", successes, denied)
			}
			var committedBytes, reservedBytes, committedCount, reservedCount int64
			if err := environment.db.QueryRow(`SELECT committed_bytes, reserved_bytes, committed_count, reserved_count FROM storage_quota_accounts WHERE user_id = ?`, admin.ID).Scan(&committedBytes, &reservedBytes, &committedCount, &reservedCount); err != nil {
				t.Fatal(err)
			}
			if committedBytes != 2 || reservedBytes != 1 || committedCount != 1 || reservedCount != 1 {
				t.Fatalf("quota account committed=%d/%d reserved=%d/%d, want 2/1 and 1/1", committedBytes, committedCount, reservedBytes, reservedCount)
			}
			var reservations, active, objects, intakes int64
			if err := environment.db.QueryRow(`SELECT COUNT(*), SUM(state = 'active') FROM storage_quota_reservations WHERE user_id = ?`, admin.ID).Scan(&reservations, &active); err != nil {
				t.Fatal(err)
			}
			if err := environment.db.QueryRow(`SELECT COUNT(*) FROM storage_quota_objects WHERE user_id = ? AND state = 'accounted'`, admin.ID).Scan(&objects); err != nil {
				t.Fatal(err)
			}
			if err := environment.db.QueryRow(`SELECT COUNT(*) FROM m1_upload_intakes WHERE user_id = ?`, admin.ID).Scan(&intakes); err != nil {
				t.Fatal(err)
			}
			if reservations != 2 || active != 1 || objects != 1 || intakes != 2 {
				t.Fatalf("quota ledger reservations=%d active=%d accounted=%d intakes=%d, want 2/1/1/2", reservations, active, objects, intakes)
			}
			if err := environment.manager.VerifyStorageQuota(context.Background()); err != nil {
				t.Fatalf("VerifyStorageQuota() error = %v", err)
			}
		})
	}
}
