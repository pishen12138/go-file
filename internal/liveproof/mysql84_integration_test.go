//go:build mysql84integration

package liveproof

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"hash"
	"net"
	"os"
	"os/exec"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go-file/internal/authn"
	"go-file/internal/intake"
	"go-file/internal/migrate"
	"go-file/internal/password"
	"go-file/internal/startup"

	"github.com/go-sql-driver/mysql"
)

const oracleMySQL84ImageDigest = "mysql@sha256:8dbcf531a03aade657e181b9cf2f1d1803ce621a1d55610cb44cb531ab7d7db6"

type migrationLedgerRow struct {
	version   int64
	name      string
	checksum  string
	dirty     int64
	appliedAt int64
}

type dockerContainerInspection struct {
	ID           string
	Image        string
	RestartCount int
	Config       struct {
		Image string
	}
	State struct {
		Running   bool
		StartedAt string
	}
	NetworkSettings struct {
		Ports map[string][]struct {
			HostIP   string
			HostPort string
		}
		Networks map[string]struct {
			IPAddress string
		}
	}
}

type dockerImageInspection struct {
	ID          string
	RepoDigests []string
}

type dockerContainerBinding struct {
	ID           string
	ImageID      string
	RestartCount int
	StartedAt    string
}

func TestOracleMySQL84M1(t *testing.T) {
	dsnFile, dsnFileSet := os.LookupEnv("GFP_MYSQL_DSN_FILE")
	caFile, caSet := os.LookupEnv("GFP_MYSQL_CA_FILE")
	expectedDigest, digestSet := os.LookupEnv("GFP_MYSQL_EXPECTED_IMAGE_DIGEST")
	containerID, containerSet := os.LookupEnv("GFP_MYSQL_CONTAINER_ID")
	expectedPartialRevokesText, partialRevokesSet := os.LookupEnv("GFP_MYSQL_EXPECTED_PARTIAL_REVOKES")
	if !dsnFileSet || dsnFile == "" || !caSet || caFile == "" || !digestSet || expectedDigest == "" || !containerSet || containerID == "" || !partialRevokesSet || expectedPartialRevokesText == "" {
		t.Skip("live Oracle MySQL proof requires all dedicated database and container identity inputs")
	}
	if _, legacyDSNSet := os.LookupEnv("GFP_MYSQL_DSN"); legacyDSNSet {
		t.Fatal("GFP_MYSQL_DSN must be unset; provide the protected GFP_MYSQL_DSN_FILE instead")
	}
	dsn, err := readLiveProofDSN(dsnFile)
	if err != nil {
		t.Fatal(err)
	}
	if expectedPartialRevokesText != "0" && expectedPartialRevokesText != "1" {
		t.Fatal("GFP_MYSQL_EXPECTED_PARTIAL_REVOKES must be exactly 0 or 1")
	}
	expectedPartialRevokes, _ := strconv.Atoi(expectedPartialRevokesText)
	proofConfig, err := mysql.ParseDSN(dsn)
	if err != nil || proofConfig.DBName != "gfp_evidence" {
		t.Fatal("the formal MySQL proof requires the underscore-containing gfp_evidence database")
	}
	if expectedDigest != oracleMySQL84ImageDigest {
		t.Fatal("GFP_MYSQL_EXPECTED_IMAGE_DIGEST does not match the repository-pinned Oracle MySQL 8.4 image")
	}
	inspectContext, inspectCancel := context.WithTimeout(context.Background(), 20*time.Second)
	binding, err := verifyPinnedMySQLContainer(inspectContext, dsn, containerID, nil)
	inspectCancel()
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	db, err := startup.OpenDatabase(ctx, migrate.MySQL, dsn, caFile)
	if err != nil {
		t.Fatal("opening the dedicated-CA MySQL connection failed")
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error("closing the MySQL connection failed")
		}
	})
	lockDB, err := openMySQLProofLockCompetitor(ctx, dsn, caFile)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := lockDB.Close(); err != nil {
			t.Error("closing the MySQL schema-lock competitor failed")
		}
	})

	if err := verifyOracleMySQL84Session(ctx, db, expectedPartialRevokes); err != nil {
		t.Fatal(err)
	}
	if err := verifyEmptyMySQLDatabase(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := verifyMySQLHistoricalPrefixUpgrades(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := verifyMySQLLegacyTokenTransitionMatrix(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := verifyMySQLContentAuthorityTransitionMatrix(ctx, db, lockDB); err != nil {
		t.Fatal(err)
	}
	if err := verifyMySQLPublicationAuthority(ctx, db); err != nil {
		t.Fatal(err)
	}
	verifyMySQL84ImagePublish(t, ctx, db)
	verifyMySQL84TextResource(t, ctx, db)
	if err := verifyMySQLShareAuthorityTransitionMatrix(ctx, db, lockDB); err != nil {
		t.Fatal(err)
	}
	if err := resetMySQLProofDatabase(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); err != nil {
		t.Fatal("the first MySQL migration application failed")
	}
	firstLedger, err := readAndVerifyMigrationLedger(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); err != nil {
		t.Fatal("the second MySQL migration application failed")
	}
	secondLedger, err := readAndVerifyMigrationLedger(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(firstLedger, secondLedger) {
		t.Fatal("the second migration application changed the migration ledger")
	}
	if _, err := db.ExecContext(ctx, `ALTER TABLE m2_resources ALTER CHECK m2_resources_state_ck NOT ENFORCED`); err != nil {
		t.Fatal("disabling the MySQL resource state check failed")
	}
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); !errors.Is(err, migrate.ErrSchemaDrift) {
		t.Fatal("the MySQL schema verifier accepted a NOT ENFORCED catalog check")
	}
	if _, err := db.ExecContext(ctx, `ALTER TABLE m2_resources ALTER CHECK m2_resources_state_ck ENFORCED`); err != nil {
		t.Fatal("re-enabling the MySQL resource state check failed")
	}
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); err != nil {
		t.Fatal("the MySQL schema verifier rejected the restored enforced check")
	}
	if err := verifyExecutableObjectRejection(ctx, db, containerID); err != nil {
		t.Fatal(err)
	}

	if err := verifyAuthnAuditFoundation(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := resetMySQLProofDatabase(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); err != nil {
		t.Fatal("the fresh MySQL quota catalog application failed")
	}
	if err := verifyMySQLStorageQuota(ctx, db); err != nil {
		t.Fatalf("%v", err)
	}
	t.Run("P6 Resource restore lifecycle", func(t *testing.T) {
		verifyMySQL84ResourceRestore(t, ctx, db, lockDB)
	})
	if err := resetMySQLProofDatabase(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := createMySQLCatalogPrefix(ctx, db, 7); err != nil {
		t.Fatal("creating the installed-v7 MySQL catalog for the legacy seal proof failed")
	}
	if err := verifyLegacySealFoundation(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := verifyOracleMySQL84Session(ctx, db, expectedPartialRevokes); err != nil {
		t.Fatal(err)
	}
	inspectContext, inspectCancel = context.WithTimeout(context.Background(), 20*time.Second)
	_, err = verifyPinnedMySQLContainer(inspectContext, dsn, containerID, &binding)
	inspectCancel()
	if err != nil {
		t.Fatal(err)
	}
	mode := "OFF"
	if expectedPartialRevokes == 1 {
		mode = "ON"
	}
	t.Logf("formal Oracle MySQL 8.4 proof passed with partial_revokes=%s", mode)
}

func verifyMySQLStorageQuota(ctx context.Context, db *sql.DB) error {
	hasher, err := password.New(password.Options{Rand: rand.Reader})
	if err != nil {
		return errors.New("creating the MySQL quota password hasher failed")
	}
	keys := authn.KeySet{
		Sessions: authn.HMACKey{ID: "mysql84-quota-session", Material: bytes.Repeat([]byte{0x11}, 32)},
		Tokens:   authn.HMACKey{ID: "mysql84-quota-token", Material: bytes.Repeat([]byte{0x22}, 32)},
		Audit:    authn.HMACKey{ID: "mysql84-quota-audit", Material: bytes.Repeat([]byte{0x33}, 32)},
		CSRF:     authn.HMACKey{ID: "mysql84-quota-csrf", Material: bytes.Repeat([]byte{0x44}, 32)},
	}
	manager, err := authn.New(authn.Options{DB: db, Dialect: migrate.MySQL, Clock: time.Now, Random: rand.Reader, PasswordHasher: hasher, Keys: keys, ShareHMACKey: bytes.Repeat([]byte{0x55}, 32)})
	if err != nil {
		return fmt.Errorf("creating the MySQL quota manager failed: %v", err)
	}
	metadata := authn.AuditMetadata{RequestID: "mysql84-quota-bootstrap", Source: authn.SourceCLI}
	passwordValue := []byte("mysql84 quota administrator password")
	admin, err := manager.BootstrapConsole(ctx, authn.BootstrapRequest{Username: "mysql84-quota-admin", Password: passwordValue, Audit: metadata})
	if err != nil {
		return errors.New("bootstrapping the MySQL quota fixture failed")
	}
	preauth, err := manager.BeginLogin(ctx, metadata)
	if err != nil {
		return errors.New("starting the MySQL quota login failed")
	}
	credentials, err := manager.Login(ctx, authn.LoginRequest{Username: admin.Username, Password: passwordValue, PreAuthCookie: preauth.Cookie.Value, PreAuthCSRF: preauth.CSRFToken, Audit: metadata})
	if err != nil {
		return errors.New("authenticating the MySQL quota fixture failed")
	}
	actor, err := manager.BindActor(ctx, credentials.Session.Actor, metadata)
	if err != nil {
		return errors.New("binding the MySQL quota actor failed")
	}
	limitBytes, limitCount := int64(3), int64(1)
	if _, err := manager.ReplaceUserPolicyOverride(ctx, credentials.Session.Actor, authn.ReplaceUserPolicyOverrideRequest{UserID: admin.ID, ExpectedPolicyVersion: 1, NumericLimits: authn.NullablePolicyLimits{StorageQuotaBytes: &limitBytes, MaxFileCount: &limitCount}, Audit: authn.AuditMetadata{RequestID: "mysql84-quota-limit", Source: authn.SourceWeb}}); err != nil {
		return errors.New("setting the MySQL quota limit failed")
	}
	root, err := os.MkdirTemp("", "gfp-mysql84-quota-")
	if err != nil {
		return errors.New("creating the MySQL quota intake root failed")
	}
	defer os.RemoveAll(root)
	service, err := intake.New(root, manager.IntakeStore(), intake.CapacityCheckerFunc(func(context.Context, string, string) (intake.Capacity, error) {
		return intake.Capacity{TotalBytes: 100 << 30, AvailableBytes: 90 << 30}, nil
	}), manager.IntakeAudit(), rand.Reader, intake.Options{})
	if err != nil {
		return errors.New("creating the MySQL quota intake failed")
	}
	defer service.Close()
	upload := func(name string, payload string) (intake.Result, error) {
		size := int64(len(payload))
		return service.Upload(ctx, intake.Request{Principal: actor, OriginalFilename: name, DeclaredMIME: "text/plain", ExpectedSize: &size, Payload: strings.NewReader(payload)})
	}
	if _, err := upload("over.txt", "over"); !errors.Is(err, intake.ErrQuotaExceeded) {
		return errors.New("MySQL quota byte admission was not enforced")
	}
	resource, err := upload("fits.txt", "abc")
	if err != nil {
		return errors.New("MySQL quota upload settlement failed")
	}
	// Six settled bytes and two three-byte reservations exhaust this bucket.
	unlimited, egressLimit, bandwidth := int64(0), int64(12), int64(25)
	if _, err := manager.ReplaceUserPolicyOverride(ctx, credentials.Session.Actor, authn.ReplaceUserPolicyOverrideRequest{UserID: admin.ID, ExpectedPolicyVersion: 2, NumericLimits: authn.NullablePolicyLimits{StorageQuotaBytes: &unlimited, MaxFileCount: &unlimited, MonthlyEgressBytes: &egressLimit, DownloadBandwidthBPS: &bandwidth}, Audit: authn.AuditMetadata{RequestID: "mysql84-quota-unlimited", Source: authn.SourceWeb}}); err != nil {
		return errors.New("setting the MySQL explicit unlimited override failed")
	}
	if _, err := upload("unlimited.txt", "four"); err != nil {
		return errors.New("MySQL explicit unlimited quota override was not effective")
	}
	if err := manager.VerifyStorageQuota(ctx); err != nil {
		return fmt.Errorf("MySQL quota aggregate verification failed: %v", err)
	}
	var committedBytes, reservedBytes, committedCount, reservedCount int64
	if err := db.QueryRowContext(ctx, `SELECT committed_bytes, reserved_bytes, committed_count, reserved_count FROM storage_quota_accounts WHERE user_id = ?`, admin.ID).Scan(&committedBytes, &reservedBytes, &committedCount, &reservedCount); err != nil || committedBytes != 7 || reservedBytes != 0 || committedCount != 2 || reservedCount != 0 {
		return fmt.Errorf("MySQL quota aggregate values differ: err=%v values=%d/%d/%d/%d", err, committedBytes, reservedBytes, committedCount, reservedCount)
	}
	if err := verifyMySQLTrafficLedger(ctx, db, manager, credentials.Session.Actor, admin.ID, resource); err != nil {
		return err
	}
	competitor, err := authn.New(authn.Options{DB: db, Dialect: migrate.MySQL, Clock: time.Now, Random: rand.Reader, PasswordHasher: hasher, Keys: keys, ShareHMACKey: bytes.Repeat([]byte{0x55}, 32)})
	if err != nil {
		return fmt.Errorf("creating the MySQL quota competitor failed: %w", err)
	}
	defer competitor.Close()
	otherPreauth, err := competitor.BeginLogin(ctx, metadata)
	if err != nil {
		return fmt.Errorf("starting the MySQL quota competitor login failed: %w", err)
	}
	otherCredentials, err := competitor.Login(ctx, authn.LoginRequest{Username: admin.Username, Password: passwordValue, PreAuthCookie: otherPreauth.Cookie.Value, PreAuthCSRF: otherPreauth.CSRFToken, Audit: metadata})
	if err != nil {
		return fmt.Errorf("authenticating the MySQL quota competitor failed: %w", err)
	}
	otherActor, err := competitor.BindActor(ctx, otherCredentials.Session.Actor, metadata)
	if err != nil {
		return fmt.Errorf("binding the MySQL quota competitor failed: %w", err)
	}
	for round, limits := range []struct{ bytes, count int64 }{{8, 0}, {0, 4}} {
		if _, err := manager.ReplaceUserPolicyOverride(ctx, credentials.Session.Actor, authn.ReplaceUserPolicyOverrideRequest{
			UserID: admin.ID, ExpectedPolicyVersion: int64(3 + round),
			NumericLimits: authn.NullablePolicyLimits{StorageQuotaBytes: &limits.bytes, MaxFileCount: &limits.count}, Audit: metadata,
		}); err != nil {
			return fmt.Errorf("setting the MySQL contention quota for round %d failed: %w", round, err)
		}
		start := make(chan struct{})
		results := make(chan error, 2)
		var ready sync.WaitGroup
		ready.Add(2)
		for contender := 0; contender < 2; contender++ {
			go func(contender int) {
				principal, store := actor, manager.IntakeStore()
				if contender == 1 {
					principal, store = otherActor, competitor.IntakeStore()
				}
				key := strings.Repeat(string('a'+rune(2*round+contender)), 64)
				artifact := strings.Repeat("9", 63) + string('0'+rune(2*round+contender))
				reservation := intake.Reservation{StorageKey: key, ArtifactID: artifact, OwnerID: principal.OwnerID(), Principal: principal, OriginalFilename: "contender.txt", DeclaredMIME: "text/plain", ExpectedSize: 1}
				ready.Done()
				<-start
				results <- store.Reserve(ctx, reservation, intake.AuditEvent{Action: intake.AuditReserved, OwnerID: reservation.OwnerID, Principal: principal, StorageKey: key, Size: 1})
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
				return fmt.Errorf("MySQL quota contention round %d Reserve error: %w", round, err)
			}
		}
		if successes != 1 || denied != 1 {
			return fmt.Errorf("MySQL quota contention round %d: successes=%d denied=%d, want 1 each", round, successes, denied)
		}
		if err := db.QueryRowContext(ctx, `SELECT committed_bytes, reserved_bytes, committed_count, reserved_count FROM storage_quota_accounts WHERE user_id = ?`, admin.ID).Scan(&committedBytes, &reservedBytes, &committedCount, &reservedCount); err != nil || committedBytes != 7 || reservedBytes != int64(round+1) || committedCount != 2 || reservedCount != int64(round+1) {
			return fmt.Errorf("MySQL quota contention round %d account: err=%v committed=%d/%d reserved=%d/%d", round, err, committedBytes, committedCount, reservedBytes, reservedCount)
		}
		var reservations, active, accounted, intakes int64
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*), SUM(state = 'active') FROM storage_quota_reservations WHERE user_id = ?`, admin.ID).Scan(&reservations, &active); err != nil {
			return fmt.Errorf("reading MySQL quota reservations failed: %w", err)
		}
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM storage_quota_objects WHERE user_id = ? AND state = 'accounted'`, admin.ID).Scan(&accounted); err != nil {
			return fmt.Errorf("reading MySQL quota objects failed: %w", err)
		}
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_upload_intakes WHERE user_id = ?`, admin.ID).Scan(&intakes); err != nil || reservations != int64(round+3) || active != int64(round+1) || accounted != 2 || intakes != int64(round+3) {
			return fmt.Errorf("MySQL quota contention round %d ledger: err=%v reservations=%d active=%d accounted=%d intakes=%d", round, err, reservations, active, accounted, intakes)
		}
		if err := manager.VerifyStorageQuota(ctx); err != nil {
			return fmt.Errorf("MySQL quota contention round %d verification failed: %w", round, err)
		}
	}
	return nil
}

func verifyMySQLTrafficLedger(ctx context.Context, db *sql.DB, manager *authn.Manager, actor authn.Actor, ownerID int64, resource intake.Result) error {
	lease, err := manager.RegisterRuntime(ctx)
	if err != nil {
		return fmt.Errorf("registering the MySQL traffic runtime failed: %w", err)
	}
	leaseOpen := true
	defer func() {
		if leaseOpen {
			_ = lease.Close()
		}
	}()
	maximum := int64(2)
	share, err := manager.CreateShareV2(ctx, actor, authn.CreateShareV2Request{TargetType: authn.ShareV2TargetResource, TargetID: resource.ResourceID, ExpiresAt: time.Now().Add(time.Hour), MaxDownloads: &maximum, Audit: authn.AuditMetadata{RequestID: "mysql84-traffic-share", Source: authn.SourceWeb}})
	if err != nil {
		return fmt.Errorf("creating the MySQL traffic Share failed: %w", err)
	}
	if _, err := manager.ResolveShareV2Download(ctx, share.Token, 0); err != nil {
		return fmt.Errorf("probing the MySQL traffic Share failed: %w", err)
	}
	var attempts int64
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM traffic_attempts`).Scan(&attempts); err != nil || attempts != 0 {
		return fmt.Errorf("MySQL traffic probe created an attempt: count=%d err=%v", attempts, err)
	}
	released, err := manager.AdmitShareV2Download(ctx, share.Token, 0)
	if err != nil {
		return fmt.Errorf("admitting the MySQL traffic prewrite release failed: %w", err)
	}
	if err := manager.ReleaseShareV2Download(ctx, released.AttemptID); err != nil {
		return fmt.Errorf("releasing the MySQL traffic Share failed: %w", err)
	}
	shareDownload, err := manager.AdmitShareV2Download(ctx, share.Token, 0)
	if err != nil {
		return fmt.Errorf("admitting the MySQL traffic Share download failed: %w", err)
	}
	if _, err := manager.CommitShareV2Download(ctx, shareDownload); err != nil {
		return fmt.Errorf("committing the MySQL traffic Share write intent failed: %w", err)
	}
	if err := manager.SettleShareV2Download(ctx, shareDownload.AttemptID, authn.ShareV2TransferInterrupted, 2); err != nil {
		return fmt.Errorf("settling the MySQL traffic Share failed: %w", err)
	}
	published, err := manager.PublishResource(ctx, actor, authn.PublishResourceRequest{ResourceID: resource.ResourceID, Audit: authn.AuditMetadata{RequestID: "mysql84-traffic-publication", Source: authn.SourceWeb}})
	if err != nil || published.Publication == nil {
		return fmt.Errorf("publishing the MySQL traffic Resource failed: %w", err)
	}
	publicProbe, err := manager.ResolvePublicDownload(ctx, published.Publication.PublicID)
	if err != nil {
		return fmt.Errorf("probing the MySQL traffic Publication failed: %w", err)
	}
	publicDownload, err := manager.AdmitPublicDownload(ctx, publicProbe.PublicID, publicProbe)
	if err != nil {
		return fmt.Errorf("admitting the MySQL traffic Publication failed: %w", err)
	}
	if _, err := manager.CommitPublicDownload(ctx, publicProbe.PublicID, publicDownload); err != nil {
		return fmt.Errorf("committing the MySQL traffic Publication failed: %w", err)
	}
	if err := manager.SettleTrafficDownload(ctx, publicDownload.TrafficAttemptID, authn.ShareV2TransferInterrupted, 1); err != nil {
		return fmt.Errorf("settling the MySQL traffic Publication failed: %w", err)
	}
	authenticated, err := manager.AdmitResourceDownload(ctx, actor, resource.ResourceID)
	if err != nil {
		return fmt.Errorf("admitting the authenticated MySQL traffic download failed: %w", err)
	}
	if err := manager.CommitResourceDownload(ctx, actor, authenticated); err != nil {
		return fmt.Errorf("committing the authenticated MySQL traffic download failed: %w", err)
	}
	if err := manager.SettleTrafficDownload(ctx, authenticated.TrafficAttemptID, authn.ShareV2TransferCompleted, resource.Size); err != nil {
		return fmt.Errorf("settling the authenticated MySQL traffic download failed: %w", err)
	}
	myStats, err := manager.GetMyStats(ctx, actor)
	if err != nil || myStats.Storage.CommittedBytes != 7 || myStats.Storage.ReservedBytes != 0 || myStats.MonthlyEgress.CommittedBytes != 6 || myStats.MonthlyEgress.ReservedBytes != 0 || myStats.MonthlyEgress.LimitBytes != 12 || myStats.EffectiveDownloadBandwidthBPS != 25 {
		return fmt.Errorf("MySQL personal traffic stats differ: stats=%+v err=%v", myStats, err)
	}
	adminStats, err := manager.GetAdminStats(ctx, actor)
	if err != nil || adminStats.Storage.CommittedBytes != 7 || adminStats.Storage.ReservedBytes != 0 || adminStats.MonthlyEgress.CommittedBytes != 6 || adminStats.MonthlyEgress.ReservedBytes != 0 {
		return fmt.Errorf("MySQL administrator traffic stats differ: stats=%+v err=%v", adminStats, err)
	}
	var settled, shareSources, publicationSources, authenticatedSources, publicationEvents int64
	for _, days := range []int{7, 30} {
		window, err := manager.GetPublicationStats(ctx, actor, days)
		if err != nil || len(window.Daily) != days || !window.HasHistory || len(window.Top) != 1 || window.Top[0].PublicationID != published.Publication.ID || window.Top[0].Downloads != 1 {
			return fmt.Errorf("MySQL publication stats differ: days=%d items=%d err=%v", days, len(window.Top), err)
		}
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*), SUM(r.settlement_state = 'settled'), SUM(a.source_type = 'share_download'), SUM(a.source_type = 'publication_download'), SUM(a.source_type = 'authenticated_download') FROM traffic_attempts a JOIN traffic_attempt_reservations r ON r.traffic_attempt_id = a.id`).Scan(&attempts, &settled, &shareSources, &publicationSources, &authenticatedSources); err != nil || attempts != 4 || settled != 4 || shareSources != 2 || publicationSources != 1 || authenticatedSources != 1 {
		return fmt.Errorf("MySQL traffic ledger source closure differs: attempts=%d settled=%d sources=%d/%d/%d err=%v", attempts, settled, shareSources, publicationSources, authenticatedSources, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM m5_publication_access_events WHERE publication_id = ? AND kind = 'download' AND event_id = ?`, published.Publication.ID, publicDownload.TrafficAttemptID).Scan(&publicationEvents); err != nil || publicationEvents != 1 {
		return fmt.Errorf("MySQL Publication traffic event is not atomically linked: count=%d err=%v", publicationEvents, err)
	}
	predecessorAdmitted, err := manager.AdmitResourceDownload(ctx, actor, resource.ResourceID)
	if err != nil {
		return fmt.Errorf("creating the admitted MySQL predecessor traffic attempt failed: %w", err)
	}
	type admission struct {
		download authn.ResourceDownloadDescriptor
		err      error
	}
	start := make(chan struct{})
	results := make(chan admission, 2)
	for range 2 {
		go func() {
			<-start
			d, err := manager.AdmitResourceDownload(ctx, actor, resource.ResourceID)
			results <- admission{d, err}
		}()
	}
	close(start)
	winner, denied := <-results, <-results
	if winner.err != nil {
		winner, denied = denied, winner
	}
	if winner.err != nil || !errors.Is(denied.err, authn.ErrTrafficQuotaExceeded) {
		return fmt.Errorf("MySQL last monthly allowance: %v, %v", winner.err, denied.err)
	}
	predecessorWrite := winner.download
	if err := manager.CommitResourceDownload(ctx, actor, predecessorWrite); err != nil {
		return fmt.Errorf("committing the MySQL predecessor traffic attempt failed: %w", err)
	}
	if err := lease.Close(); err != nil {
		return fmt.Errorf("closing the MySQL predecessor traffic runtime failed: %w", err)
	}
	leaseOpen = false
	successor, err := manager.RegisterRuntime(ctx)
	if err != nil {
		return fmt.Errorf("registering the MySQL successor traffic runtime failed: %w", err)
	}
	defer successor.Close()
	if err := manager.ReconcileTraffic(ctx); err != nil {
		return fmt.Errorf("reconciling MySQL predecessor traffic failed: %w", err)
	}
	var admittedState, admittedSettlement, writeState, writeSettlement string
	if err := db.QueryRowContext(ctx, `SELECT a.state, r.settlement_state FROM traffic_attempts a JOIN traffic_attempt_reservations r ON r.traffic_attempt_id = a.id WHERE a.id = ?`, predecessorAdmitted.TrafficAttemptID).Scan(&admittedState, &admittedSettlement); err != nil {
		return fmt.Errorf("reading the admitted MySQL predecessor traffic result failed: %w", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT a.state, r.settlement_state FROM traffic_attempts a JOIN traffic_attempt_reservations r ON r.traffic_attempt_id = a.id WHERE a.id = ?`, predecessorWrite.TrafficAttemptID).Scan(&writeState, &writeSettlement); err != nil {
		return fmt.Errorf("reading the write-intent MySQL predecessor traffic result failed: %w", err)
	}
	myStats, err = manager.GetMyStats(ctx, actor)
	if err != nil || admittedState != "released_prewrite" || admittedSettlement != "settled" || writeState != "unknown" || writeSettlement != "unknown" || myStats.MonthlyEgress.CommittedBytes != 6 || myStats.MonthlyEgress.ReservedBytes != resource.Size {
		return fmt.Errorf("MySQL traffic takeover differs: admitted=%s/%s write=%s/%s stats=%+v err=%v", admittedState, admittedSettlement, writeState, writeSettlement, myStats.MonthlyEgress, err)
	}
	if _, err := manager.VerifyAuditChain(ctx); err != nil {
		return fmt.Errorf("verifying the MySQL traffic audit chain failed: %w", err)
	}
	return nil
}

func openMySQLProofLockCompetitor(ctx context.Context, dsn, caFile string) (*sql.DB, error) {
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil || cfg.Net != "tcp" {
		return nil, errors.New("the MySQL schema-lock competitor DSN is invalid")
	}
	host, _, err := net.SplitHostPort(cfg.Addr)
	if err != nil || net.ParseIP(host) == nil {
		return nil, errors.New("the MySQL schema-lock competitor requires a literal IP")
	}
	caPEM, err := os.ReadFile(caFile)
	if err != nil {
		return nil, errors.New("reading the MySQL schema-lock competitor CA failed")
	}
	roots := x509.NewCertPool()
	remaining := caPEM
	certificates := 0
	for len(bytes.TrimSpace(remaining)) > 0 {
		block, rest := pem.Decode(bytes.TrimSpace(remaining))
		if block == nil || block.Type != "CERTIFICATE" || len(block.Headers) != 0 {
			return nil, errors.New("the MySQL schema-lock competitor CA is invalid")
		}
		certificate, err := x509.ParseCertificate(block.Bytes)
		if err != nil || !certificate.BasicConstraintsValid || !certificate.IsCA {
			return nil, errors.New("the MySQL schema-lock competitor CA is not a CA certificate")
		}
		roots.AddCert(certificate)
		certificates++
		remaining = rest
	}
	if certificates == 0 {
		return nil, errors.New("the MySQL schema-lock competitor CA is empty")
	}
	cfg.TLS = &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, ServerName: host}
	cfg.ParseTime = true
	cfg.Loc = time.UTC
	cfg.Timeout = 5 * time.Second
	cfg.ReadTimeout = 30 * time.Second
	cfg.WriteTimeout = 30 * time.Second
	cfg.RejectReadOnly = false
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return nil, errors.New("creating the MySQL schema-lock competitor connector failed")
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, errors.New("pinging the MySQL schema-lock competitor failed")
	}
	return db, nil
}

func verifyExecutableObjectRejection(ctx context.Context, db *sql.DB, containerID string) error {
	tests := []struct {
		name, create, drop string
	}{
		{
			name:   "trigger",
			create: `CREATE TRIGGER gfp_evidence_drift_trigger BEFORE UPDATE ON m1_install_state FOR EACH ROW SET NEW.updated_at = NEW.updated_at`,
			drop:   `DROP TRIGGER IF EXISTS gfp_evidence_drift_trigger`,
		},
		{
			name:   "event",
			create: `CREATE EVENT gfp_evidence_drift_event ON SCHEDULE AT CURRENT_TIMESTAMP + INTERVAL 1 DAY DO UPDATE m1_install_state SET updated_at = updated_at WHERE id = 1`,
			drop:   `DROP EVENT IF EXISTS gfp_evidence_drift_event`,
		},
		{
			name:   "procedure",
			create: `CREATE PROCEDURE gfp_evidence_drift_procedure() SELECT 1`,
			drop:   `DROP PROCEDURE IF EXISTS gfp_evidence_drift_procedure`,
		},
		{
			name:   "function",
			create: `CREATE FUNCTION gfp_evidence_drift_function() RETURNS INTEGER DETERMINISTIC RETURN 1`,
			drop:   `DROP FUNCTION IF EXISTS gfp_evidence_drift_function`,
		},
	}
	for _, test := range tests {
		if err := executeMySQLProofRootStatement(ctx, containerID, test.create); err != nil {
			return errors.New("creating the MySQL proof " + test.name + " failed")
		}
		if err := migrate.VerifyMySQLExecutableObjects(ctx, db); !errors.Is(err, migrate.ErrSchemaDrift) {
			_ = executeMySQLProofRootStatement(context.Background(), containerID, test.drop)
			return errors.New("the authenticated MySQL inventory accepted a " + test.name)
		}
		if err := executeMySQLProofRootStatement(ctx, containerID, test.drop); err != nil {
			return errors.New("dropping the MySQL proof " + test.name + " failed")
		}
		if err := migrate.VerifyMySQLExecutableObjects(ctx, db); err != nil {
			return errors.New("the authenticated MySQL inventory did not recover after dropping a " + test.name)
		}
	}
	return nil
}

func executeMySQLProofRootStatement(ctx context.Context, containerID, statement string) error {
	if ctx == nil || strings.TrimSpace(statement) == "" {
		return errors.New("invalid MySQL proof root statement")
	}
	command := exec.CommandContext(ctx, "docker", "exec", "-i", containerID, "mysql", "--defaults-extra-file=/run/secrets/gfp-liveproof-root.cnf", "--batch", "--skip-column-names", "gfp_evidence")
	command.Stdin = strings.NewReader(statement + ";\n")
	if err := command.Run(); err != nil {
		return errors.New("executing a MySQL proof root statement failed")
	}
	return nil
}

func verifyMySQLHistoricalPrefixUpgrades(ctx context.Context, db *sql.DB) error {
	for applied := 1; applied <= 3; applied++ {
		if err := resetMySQLProofDatabase(ctx, db); err != nil {
			return err
		}
		if err := createMySQLCatalogPrefix(ctx, db, applied); err != nil {
			return err
		}
		if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); err != nil {
			var startupErr *startup.StartupDatabaseError
			if errors.As(err, &startupErr) {
				return fmt.Errorf("upgrading an exact historical MySQL catalog prefix failed: %v", startupErr.Cause)
			}
			return fmt.Errorf("upgrading an exact historical MySQL catalog prefix failed: %w", err)
		}
		if _, err := readAndVerifyMigrationLedger(ctx, db); err != nil {
			return err
		}
	}

	if err := resetMySQLProofDatabase(ctx, db); err != nil {
		return err
	}
	if err := createMySQLCatalogPrefix(ctx, db, 3); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, `ALTER TABLE m1_sessions ALTER INDEX m1_sessions_expiry_idx INVISIBLE`); err != nil {
		return errors.New("making the required MySQL prefix index invisible failed")
	}
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); !errors.Is(err, migrate.ErrSchemaDrift) {
		return errors.New("the MySQL prefix verifier accepted an invisible required index")
	}
	var migrationRows, resourceTables int
	if err := db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM schema_migrations), (SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name IN ('m2_resources', 'm2_resource_shares'))`).Scan(&migrationRows, &resourceTables); err != nil {
		return errors.New("verifying the rejected MySQL prefix migration state failed")
	}
	if migrationRows != 3 || resourceTables != 0 {
		return errors.New("rejected MySQL prefix drift advanced the migration state")
	}

	if err := resetMySQLProofDatabase(ctx, db); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, mysqlEvidenceLedgerSQL); err != nil {
		return errors.New("creating the resumable empty MySQL ledger failed")
	}
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); err != nil {
		return errors.New("resuming an exact empty MySQL ledger failed")
	}
	if _, err := readAndVerifyMigrationLedger(ctx, db); err != nil {
		return err
	}
	if err := resetMySQLProofDatabase(ctx, db); err != nil {
		return err
	}
	return verifyEmptyMySQLDatabase(ctx, db)
}

func safeMySQLProofError(message string, err error) error {
	var drift *migrate.SchemaDriftError
	if errors.As(err, &drift) {
		return errors.New(message + " at " + drift.Object + ": " + drift.Detail)
	}
	var settings *migrate.DatabaseSettingsError
	if errors.As(err, &settings) {
		return errors.New(message + " at setting " + settings.Setting)
	}
	return errors.New(message)
}

const mysqlEvidenceLedgerSQL = `CREATE TABLE schema_migrations (
    version BIGINT NOT NULL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    checksum CHAR(64) NOT NULL,
    dirty TINYINT UNSIGNED NOT NULL,
    applied_at BIGINT NOT NULL
) ENGINE=InnoDB ROW_FORMAT=DYNAMIC DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin`

func createMySQLCatalogPrefix(ctx context.Context, db *sql.DB, applied int) error {
	if applied < 1 || applied > 9 {
		return errors.New("the requested MySQL proof prefix is invalid")
	}
	if _, err := db.ExecContext(ctx, mysqlEvidenceLedgerSQL); err != nil {
		return errors.New("creating the MySQL proof migration ledger failed")
	}
	for _, migration := range migrate.Catalog()[:applied] {
		statements, err := migration.Statements(migrate.MySQL)
		if err != nil {
			return errors.New("reading the MySQL proof catalog prefix failed")
		}
		for _, statement := range statements {
			if _, err := db.ExecContext(ctx, statement); err != nil {
				return errors.New("applying a MySQL proof catalog prefix statement failed")
			}
		}
		checksum, err := migration.Checksum(migrate.MySQL)
		if err != nil {
			return errors.New("computing a MySQL proof catalog prefix checksum failed")
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO schema_migrations (version, name, checksum, dirty, applied_at) VALUES (?, ?, ?, 0, ?)`, migration.Version(), migration.Name(), checksum, migration.Version()); err != nil {
			return errors.New("recording a MySQL proof catalog prefix failed")
		}
	}
	return nil
}

func resetMySQLProofDatabase(ctx context.Context, db *sql.DB) error {
	for _, table := range []string{
		"site_indexing_setting",
		"resource_derivatives",
		"purge_jobs", "recycle_entries",
		"traffic_attempt_reservations", "traffic_attempts", "transfer_buckets",
		"storage_quota_objects", "storage_quota_reservations", "storage_quota_accounts",
		"m6_share_access_events", "m6_transfer_attempts", "m6_share_download_policies", "m6_share_counters", "m6_share_authority", "m6_runtime_instances", "m6_shares",
		"m5_publication_access_events", "m5_publication_counters", "m5_publication_heads", "m5_publication_public_ids", "m5_publication_blocks", "m5_publications",
		"m4_resource_tags", "m4_content_authority", "m4_resources", "m4_tags", "m4_blobs", "m4_folders",
		"m3_api_token_scopes", "m3_api_tokens", "m3_api_token_authority", "m3_user_policy_overrides", "m3_user_group_memberships", "m3_groups",
		"m2_resource_projection_versions", "m2_resource_shares", "m2_resources", "m1_http_listener_control", "m1_quota_reservations", "m1_sessions", "m1_api_tokens",
		"m1_upload_intakes", "m1_audit_events", "m1_audit_head", "m1_install_state", "m1_users", "schema_migrations",
	} {
		if _, err := db.ExecContext(ctx, `DROP TABLE IF EXISTS `+table); err != nil {
			return errors.New("resetting the dedicated MySQL proof database failed")
		}
	}
	return verifyEmptyMySQLDatabase(ctx, db)
}

func verifyPinnedMySQLContainer(ctx context.Context, dsn, containerID string, expected *dockerContainerBinding) (dockerContainerBinding, error) {
	if strings.TrimSpace(containerID) != containerID || containerID == "" || len(containerID) > 128 {
		return dockerContainerBinding{}, errors.New("the MySQL container ID is invalid")
	}
	inspectContext, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	command := exec.CommandContext(inspectContext, "docker", "container", "inspect", containerID)
	output, err := command.Output()
	if err != nil {
		return dockerContainerBinding{}, errors.New("inspecting the MySQL proof container failed")
	}
	var inspections []dockerContainerInspection
	if json.Unmarshal(output, &inspections) != nil || len(inspections) != 1 {
		return dockerContainerBinding{}, errors.New("the MySQL proof container inspection is invalid")
	}
	inspection := inspections[0]
	if inspection.ID == "" || inspection.Image == "" || !pinnedMySQLReference(inspection.Config.Image) || !inspection.State.Running || inspection.State.StartedAt == "" {
		return dockerContainerBinding{}, errors.New("the MySQL proof container is not a running pinned container")
	}
	imageCommand := exec.CommandContext(inspectContext, "docker", "image", "inspect", inspection.Config.Image)
	imageOutput, err := imageCommand.Output()
	if err != nil {
		return dockerContainerBinding{}, errors.New("inspecting the pinned MySQL proof image failed")
	}
	var images []dockerImageInspection
	if json.Unmarshal(imageOutput, &images) != nil || len(images) != 1 || images[0].ID == "" || inspection.Image != images[0].ID {
		return dockerContainerBinding{}, errors.New("the MySQL proof container does not use the resolved pinned image")
	}
	resolved := false
	for _, digest := range images[0].RepoDigests {
		if pinnedMySQLReference(digest) {
			resolved = true
		}
	}
	if !resolved {
		return dockerContainerBinding{}, errors.New("the MySQL proof image has no repository-pinned content digest")
	}
	binding := dockerContainerBinding{
		ID:           inspection.ID,
		ImageID:      inspection.Image,
		RestartCount: inspection.RestartCount,
		StartedAt:    inspection.State.StartedAt,
	}
	if expected != nil && binding != *expected {
		return dockerContainerBinding{}, errors.New("the MySQL proof container identity changed during the proof")
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil || cfg.Net != "tcp" {
		return dockerContainerBinding{}, errors.New("the MySQL proof DSN is not explicit TCP")
	}
	host, port, err := net.SplitHostPort(cfg.Addr)
	if err != nil || host == "" || port == "" {
		return dockerContainerBinding{}, errors.New("the MySQL proof DSN has no host and port")
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return dockerContainerBinding{}, errors.New("the MySQL proof DSN host must be one literal IP address")
	}
	if ip.IsLoopback() {
		for _, portBinding := range inspection.NetworkSettings.Ports["3306/tcp"] {
			if portBinding.HostPort == port && hostBindingMatchesIP(portBinding.HostIP, ip) {
				return binding, nil
			}
		}
		return dockerContainerBinding{}, errors.New("the MySQL proof DSN is not bound to the inspected container port")
	}
	if port != strconv.Itoa(3306) {
		return dockerContainerBinding{}, errors.New("the MySQL proof DSN does not use the container MySQL port")
	}
	for _, network := range inspection.NetworkSettings.Networks {
		containerIP := net.ParseIP(network.IPAddress)
		if containerIP != nil && containerIP.Equal(ip) {
			return binding, nil
		}
	}
	return dockerContainerBinding{}, errors.New("the MySQL proof DSN does not resolve to the inspected container")
}

func pinnedMySQLReference(reference string) bool {
	// A registry mirror may change the repository, never the pinned content digest.
	return reference == oracleMySQL84ImageDigest || strings.HasSuffix(reference, "/"+oracleMySQL84ImageDigest)
}

func TestPinnedMySQLReference(t *testing.T) {
	for _, reference := range []string{oracleMySQL84ImageDigest, "127.0.0.1:5501/library/" + oracleMySQL84ImageDigest} {
		if !pinnedMySQLReference(reference) {
			t.Fatalf("pinned reference rejected: %s", reference)
		}
	}
	for _, reference := range []string{"mysql:8.4", "mysql@sha256:" + strings.Repeat("0", 64), oracleMySQL84ImageDigest + ":tag", "not-" + oracleMySQL84ImageDigest} {
		if pinnedMySQLReference(reference) {
			t.Fatalf("unpinned reference accepted: %s", reference)
		}
	}
}

func hostBindingMatchesIP(host string, requested net.IP) bool {
	if host == "" {
		return false
	}
	binding := net.ParseIP(host)
	if binding == nil {
		return false
	}
	if binding.Equal(requested) {
		return true
	}
	if requested.To4() != nil {
		return binding.Equal(net.IPv4zero)
	}
	return requested.To16() != nil && requested.To4() == nil && binding.Equal(net.IPv6zero)
}

func TestHostBindingMatchesIP(t *testing.T) {
	tests := []struct {
		name      string
		binding   string
		requested string
		want      bool
	}{
		{name: "exact IPv4", binding: "127.0.0.1", requested: "127.0.0.1", want: true},
		{name: "different loopback", binding: "127.0.0.1", requested: "127.0.0.2", want: false},
		{name: "IPv4 wildcard", binding: "0.0.0.0", requested: "127.0.0.1", want: true},
		{name: "wrong family wildcard", binding: "::", requested: "127.0.0.1", want: false},
		{name: "exact IPv6", binding: "::1", requested: "::1", want: true},
		{name: "IPv6 wildcard", binding: "::", requested: "::1", want: true},
		{name: "empty binding", binding: "", requested: "127.0.0.1", want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := hostBindingMatchesIP(test.binding, net.ParseIP(test.requested)); got != test.want {
				t.Fatalf("hostBindingMatchesIP(%q, %q) = %t, want %t", test.binding, test.requested, got, test.want)
			}
		})
	}
}

func verifyEmptyMySQLDatabase(ctx context.Context, db *sql.DB) error {
	var tables int64
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE()`).Scan(&tables); err != nil {
		return errors.New("counting the initial MySQL database tables failed")
	}
	if tables != 0 {
		return errors.New("the MySQL proof database is not a fresh empty database")
	}
	if err := migrate.VerifyMySQLExecutableObjects(ctx, db); err != nil {
		var drift *migrate.SchemaDriftError
		if errors.As(err, &drift) {
			return errors.New("the authenticated MySQL executable-object inventory failed at " + drift.Object + ": " + drift.Detail)
		}
		var settings *migrate.DatabaseSettingsError
		if errors.As(err, &settings) {
			return errors.New("the authenticated MySQL executable-object inventory failed its " + settings.Setting + " contract")
		}
		return errors.New("the authenticated MySQL executable-object inventory is not empty")
	}
	return nil
}

func verifyOracleMySQL84Session(ctx context.Context, db *sql.DB, expectedPartialRevokes int) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return errors.New("reserving the MySQL proof connection failed")
	}
	defer conn.Close()

	var version, versionComment, eventScheduler string
	var partialRevokes int
	if err := conn.QueryRowContext(ctx, `SELECT VERSION(), @@version_comment, @@GLOBAL.partial_revokes, @@GLOBAL.event_scheduler`).Scan(&version, &versionComment, &partialRevokes, &eventScheduler); err != nil {
		return errors.New("querying the MySQL server identity failed")
	}
	compatibility, err := migrate.ClassifyMySQLVersion(version, versionComment)
	if err != nil || compatibility.Major != 8 || compatibility.Minor != 4 || compatibility.Tier != migrate.MySQLTierRecommended {
		return errors.New("the server is not strictly Oracle MySQL 8.4.x")
	}
	if partialRevokes != expectedPartialRevokes {
		return errors.New("the partial_revokes setting does not match the formal proof mode")
	}
	if eventScheduler != "DISABLED" {
		return errors.New("the event scheduler is not disabled")
	}

	var variableName, secureTransport string
	if err := conn.QueryRowContext(ctx, `SHOW GLOBAL VARIABLES LIKE 'require_secure_transport'`).Scan(&variableName, &secureTransport); err != nil {
		return errors.New("querying require_secure_transport failed")
	}
	if variableName != "require_secure_transport" || secureTransport != "ON" {
		return errors.New("require_secure_transport is not ON")
	}

	var statusName, cipher string
	if err := conn.QueryRowContext(ctx, `SHOW SESSION STATUS LIKE 'Ssl_cipher'`).Scan(&statusName, &cipher); err != nil {
		return errors.New("querying the current session TLS cipher failed")
	}
	if statusName != "Ssl_cipher" || strings.TrimSpace(cipher) == "" {
		return errors.New("the current MySQL session has no TLS cipher")
	}
	return nil
}

func readAndVerifyMigrationLedger(ctx context.Context, db *sql.DB) ([]migrationLedgerRow, error) {
	return readAndVerifyMigrationLedgerPrefix(ctx, db, len(migrate.Catalog()))
}

func readAndVerifyMigrationLedgerPrefix(ctx context.Context, db *sql.DB, applied int) ([]migrationLedgerRow, error) {
	catalog := migrate.Catalog()
	if applied < 1 || applied > len(catalog) {
		return nil, errors.New("the requested migration ledger prefix is invalid")
	}
	ledger, err := readMigrationLedger(ctx, db)
	if err != nil {
		return nil, err
	}
	if len(ledger) != applied {
		return nil, errors.New("schema_migrations is not the requested exact catalog prefix")
	}
	if err := verifyMigrationLedgerRows(ledger, catalog[:applied]); err != nil {
		return nil, err
	}
	return ledger, nil
}

func readMigrationLedger(ctx context.Context, db *sql.DB) ([]migrationLedgerRow, error) {
	rows, err := db.QueryContext(ctx, `SELECT version, name, checksum, dirty, applied_at FROM schema_migrations ORDER BY version`)
	if err != nil {
		return nil, errors.New("querying schema_migrations failed")
	}
	defer rows.Close()

	var ledger []migrationLedgerRow
	for rows.Next() {
		var row migrationLedgerRow
		if err := rows.Scan(&row.version, &row.name, &row.checksum, &row.dirty, &row.appliedAt); err != nil {
			return nil, errors.New("scanning schema_migrations failed")
		}
		ledger = append(ledger, row)
	}
	if err := rows.Err(); err != nil {
		return nil, errors.New("iterating schema_migrations failed")
	}
	return ledger, nil
}

func verifyMigrationLedgerRows(ledger []migrationLedgerRow, catalog []migrate.Migration) error {
	if len(ledger) != len(catalog) {
		return errors.New("schema_migrations is not an exact catalog ledger")
	}
	for i, migration := range catalog {
		expectedChecksum, err := migration.Checksum(migrate.MySQL)
		if err != nil {
			return errors.New("computing the catalog checksum failed")
		}
		row := ledger[i]
		if row.version != migration.Version() || row.name != migration.Name() ||
			row.dirty != 0 || row.appliedAt <= 0 || row.checksum == "" || row.checksum != expectedChecksum {
			return errors.New("schema_migrations contains a dirty, missing-checksum, or non-catalog row")
		}
	}
	return nil
}

type mysqlLegacyTokenFixture struct {
	manager       *authn.Manager
	maintenance   *authn.Maintenance
	clock         func() time.Time
	adminActor    authn.Actor
	userActor     authn.Actor
	legacyToken   authn.TokenCredentials
	legacyTokenID int64
}

type mysqlLegacyTransitionState struct {
	ledger        []migrationLedgerRow
	tables        []string
	schemaDigest  []byte
	contentDigest []byte
}

type mysqlLegacyPolicyProof struct {
	actor     authn.Actor
	systemKey string
}

var mysqlLegacyTokenV7Tables = []string{
	"m3_groups",
	"m3_user_group_memberships",
	"m3_user_policy_overrides",
	"m3_api_tokens",
	"m3_api_token_scopes",
	"m3_api_token_authority",
}

func verifyMySQLLegacyTokenTransitionMatrix(ctx context.Context, db *sql.DB) error {
	if err := resetMySQLProofDatabase(ctx, db); err != nil {
		return err
	}
	if err := verifyMySQLCleanLegacyTokenTransition(ctx, db); err != nil {
		return err
	}
	if err := resetMySQLProofDatabase(ctx, db); err != nil {
		return err
	}
	for completed := 0; completed <= len(mysqlLegacyTokenV7Tables); completed++ {
		if err := verifyMySQLDirtyLegacyTokenTransition(ctx, db, completed); err != nil {
			return err
		}
		if err := resetMySQLProofDatabase(ctx, db); err != nil {
			return err
		}
	}
	if err := verifyMySQLInvalidDirtyLegacyTokenPrefixRejected(ctx, db); err != nil {
		return err
	}
	if err := resetMySQLProofDatabase(ctx, db); err != nil {
		return err
	}
	return verifyEmptyMySQLDatabase(ctx, db)
}

func verifyMySQLCleanLegacyTokenTransition(ctx context.Context, db *sql.DB) error {
	fixture, err := createMySQLLegacyTokenFixture(ctx, db, true)
	if err != nil {
		return err
	}
	defer fixture.close()
	if err := migrate.VerifyCatalogPrefixSchema(ctx, db, migrate.MySQL, 6); err != nil {
		return safeMySQLProofError("the rich installed MySQL v6 fixture failed schema verification", err)
	}
	if _, err := readAndVerifyMigrationLedgerPrefix(ctx, db, 6); err != nil {
		return err
	}

	beforeStartup, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); !errors.Is(err, migrate.ErrLegacyTokenAuthorityTransitionRequired) {
		return errors.New("ordinary MySQL startup did not require the installed-v6 legacy token transition")
	}
	afterStartup, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(beforeStartup, afterStartup) {
		return errors.New("rejected ordinary MySQL startup changed the installed-v6 fixture")
	}

	inspectCalls, sealCalls := 0, 0
	inspectionOperation := fixture.maintenance.LegacyTokenAuthorityTransitionOperation("")
	countedInspection := func(ctx context.Context, tx *sql.Tx, seal bool) (string, error) {
		if seal {
			sealCalls++
		} else {
			inspectCalls++
		}
		return inspectionOperation(ctx, tx, seal)
	}
	beforeInspection, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	firstDigest, err := migrate.InspectLegacyTokenAuthorityTransition(ctx, db, migrate.MySQL, countedInspection)
	if err != nil {
		return errors.New("the first authenticated MySQL legacy token inspection failed")
	}
	afterFirstInspection, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	secondDigest, err := migrate.InspectLegacyTokenAuthorityTransition(ctx, db, migrate.MySQL, countedInspection)
	if err != nil {
		return errors.New("the second authenticated MySQL legacy token inspection failed")
	}
	afterSecondInspection, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	if firstDigest == "" || firstDigest != secondDigest || inspectCalls != 2 || sealCalls != 0 ||
		!reflect.DeepEqual(beforeInspection, afterFirstInspection) || !reflect.DeepEqual(beforeInspection, afterSecondInspection) {
		return errors.New("the authenticated MySQL legacy token inspection was not deterministic and read-only")
	}
	if err := verifyMySQLSchemaLockReleased(ctx, db); err != nil {
		return err
	}

	wrongKeys, wrongShareKey := mysqlLegacyTokenProofKeys()
	wrongKeys.Audit.Material = bytes.Repeat([]byte{0x7f}, 32)
	wrongMaintenance, err := authn.NewMaintenance(authn.MaintenanceOptions{
		DB: db, Dialect: migrate.MySQL, Clock: fixture.clock, Keys: wrongKeys, ShareHMACKey: wrongShareKey,
		SessionIdle: authn.SessionIdleLifetime, SessionAbsolute: authn.SessionAbsoluteLifetime,
	})
	if err != nil {
		return errors.New("constructing wrong-key MySQL transition maintenance failed")
	}
	beforeWrongKey, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		_ = wrongMaintenance.Close()
		return err
	}
	_, wrongKeyErr := migrate.InspectLegacyTokenAuthorityTransition(ctx, db, migrate.MySQL, wrongMaintenance.LegacyTokenAuthorityTransitionOperation(""))
	_ = wrongMaintenance.Close()
	if !errors.Is(wrongKeyErr, authn.ErrAuditIntegrity) {
		return errors.New("wrong-audit-key MySQL transition inspection did not fail audit integrity")
	}
	afterWrongKey, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(beforeWrongKey, afterWrongKey) {
		return errors.New("wrong-audit-key MySQL transition inspection changed the fixture")
	}
	if err := verifyMySQLSchemaLockReleased(ctx, db); err != nil {
		return err
	}

	wrongDigest := "0" + firstDigest[1:]
	if wrongDigest == firstDigest {
		wrongDigest = "1" + firstDigest[1:]
	}
	wrongDigestInspections, wrongDigestSeals := 0, 0
	wrongDigestOperation := fixture.maintenance.LegacyTokenAuthorityTransitionOperation(wrongDigest)
	confirmedWrongDigestOperation := func(ctx context.Context, tx *sql.Tx, seal bool) (string, error) {
		if seal {
			wrongDigestSeals++
		} else {
			wrongDigestInspections++
		}
		digest, err := wrongDigestOperation(ctx, tx, seal)
		if err == nil && !seal && digest != wrongDigest {
			return digest, authn.ErrInvalidInput
		}
		return digest, err
	}
	beforeWrongDigest, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	wrongDigestErr := migrate.ApplyLegacyTokenAuthorityTransition(ctx, db, migrate.MySQL, confirmedWrongDigestOperation)
	if !errors.Is(wrongDigestErr, authn.ErrInvalidInput) || wrongDigestInspections != 1 || wrongDigestSeals != 0 {
		return errors.New("a wrong confirmed MySQL legacy inventory digest was not rejected before sealing")
	}
	afterWrongDigest, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(beforeWrongDigest, afterWrongDigest) {
		return errors.New("a wrong confirmed MySQL legacy inventory digest changed the fixture")
	}
	if err := verifyMySQLSchemaLockReleased(ctx, db); err != nil {
		return err
	}

	var beforeLastUsed sql.NullInt64
	if err := db.QueryRowContext(ctx, `SELECT last_used_at FROM m1_api_tokens WHERE id = ?`, fixture.legacyTokenID).Scan(&beforeLastUsed); err != nil {
		return errors.New("reading the legacy MySQL token before transition failed")
	}
	inspectCalls, sealCalls = 0, 0
	maintenanceOperation := fixture.maintenance.LegacyTokenAuthorityTransitionOperation(firstDigest)
	confirmedOperation := func(ctx context.Context, tx *sql.Tx, seal bool) (string, error) {
		if seal {
			sealCalls++
		} else {
			inspectCalls++
		}
		digest, err := maintenanceOperation(ctx, tx, seal)
		if err == nil && !seal && digest != firstDigest {
			return digest, authn.ErrInvalidInput
		}
		return digest, err
	}
	if err := migrate.ApplyLegacyTokenAuthorityTransition(ctx, db, migrate.MySQL, confirmedOperation); err != nil {
		return safeMySQLProofError("applying the authenticated MySQL legacy token transition failed", err)
	}
	if inspectCalls != 1 || sealCalls != 1 {
		return errors.New("the MySQL legacy token transition did not inspect and seal exactly once")
	}
	if err := verifyMySQLSchemaLockReleased(ctx, db); err != nil {
		return err
	}
	if err := migrate.VerifyCatalogPrefixSchema(ctx, db, migrate.MySQL, 7); err != nil {
		return safeMySQLProofError("the transitioned MySQL schema failed live verification", err)
	}
	if _, err := readAndVerifyMigrationLedgerPrefix(ctx, db, 7); err != nil {
		return err
	}
	if err := verifyMySQLLegacyTokenProjection(ctx, db, fixture.manager, firstDigest, 2, []mysqlLegacyPolicyProof{
		{actor: fixture.adminActor, systemKey: authn.SystemGroupDefaultAdmin},
		{actor: fixture.userActor, systemKey: authn.SystemGroupDefaultUser},
	}); err != nil {
		return err
	}
	if err := verifyMySQLDynamicP1PolicyMutations(ctx, db, fixture); err != nil {
		return err
	}
	if !strings.HasPrefix(fixture.legacyToken.Token, "gfp_v1_") {
		return errors.New("the rich MySQL transition fixture did not create a public legacy token")
	}
	if _, err := fixture.manager.AuthenticateToken(ctx, fixture.legacyToken.Token, authn.AuditMetadata{RequestID: "mysql84-transition-token-after", Source: authn.SourceAPI}, authn.ScopeUpload); !errors.Is(err, authn.ErrUnauthenticated) {
		return errors.New("the transitioned MySQL authority accepted a legacy token")
	}
	var retainedTokens int64
	var afterLastUsed sql.NullInt64
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*), MAX(last_used_at) FROM m1_api_tokens WHERE id = ?`, fixture.legacyTokenID).Scan(&retainedTokens, &afterLastUsed); err != nil {
		return errors.New("reading the retained legacy MySQL token failed")
	}
	if retainedTokens != 1 || beforeLastUsed != afterLastUsed {
		return errors.New("the legacy MySQL token row was removed or its last-use state changed")
	}
	if _, err := fixture.manager.VerifyAuditChain(ctx); err != nil {
		return errors.New("the transitioned MySQL audit chain failed authenticated verification")
	}

	repeatCalled := false
	err = migrate.ApplyLegacyTokenAuthorityTransition(ctx, db, migrate.MySQL, func(context.Context, *sql.Tx, bool) (string, error) {
		repeatCalled = true
		return firstDigest, nil
	})
	if !errors.Is(err, migrate.ErrLegacyTokenAuthorityTransitionComplete) || repeatCalled {
		return errors.New("the completed MySQL legacy token transition was not callback-free and single-use")
	}
	if err := verifyMySQLSchemaLockReleased(ctx, db); err != nil {
		return err
	}

	beforeReentry, err := readAndVerifyMigrationLedgerPrefix(ctx, db, 7)
	if err != nil {
		return err
	}
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); !errors.Is(err, migrate.ErrContentAuthorityTransitionRequired) {
		return errors.New("the first transitioned MySQL startup did not stop at the content authority boundary")
	}
	firstReentry, err := readAndVerifyMigrationLedgerPrefix(ctx, db, 7)
	if err != nil {
		return err
	}
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); !errors.Is(err, migrate.ErrContentAuthorityTransitionRequired) {
		return errors.New("the second transitioned MySQL startup did not stop at the content authority boundary")
	}
	secondReentry, err := readAndVerifyMigrationLedgerPrefix(ctx, db, 7)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(beforeReentry, firstReentry) || !reflect.DeepEqual(beforeReentry, secondReentry) {
		return errors.New("transitioned MySQL startup reentry changed the migration ledger")
	}
	return nil
}

func verifyMySQLDirtyLegacyTokenTransition(ctx context.Context, db *sql.DB, completed int) error {
	fixture, err := createMySQLLegacyTokenFixture(ctx, db, false)
	if err != nil {
		return err
	}
	defer fixture.close()
	if err := migrate.VerifyCatalogPrefixSchema(ctx, db, migrate.MySQL, 6); err != nil {
		return safeMySQLProofError("the dirty-recovery MySQL v6 fixture failed schema verification", err)
	}
	if _, err := readAndVerifyMigrationLedgerPrefix(ctx, db, 6); err != nil {
		return err
	}
	baseTables, err := readMySQLTableNames(ctx, db)
	if err != nil {
		return err
	}
	beforeInspection, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	digest, err := migrate.InspectLegacyTokenAuthorityTransition(ctx, db, migrate.MySQL, fixture.maintenance.LegacyTokenAuthorityTransitionOperation(""))
	if err != nil || digest == "" {
		return errors.New("preconfirming the dirty-recovery MySQL legacy inventory failed")
	}
	afterInspection, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(beforeInspection, afterInspection) {
		return errors.New("preconfirming the dirty-recovery MySQL legacy inventory changed the fixture")
	}
	if err := verifyMySQLSchemaLockReleased(ctx, db); err != nil {
		return err
	}
	if err := seedMySQLDirtyLegacyTokenTransition(ctx, db, completed); err != nil {
		return err
	}
	if err := verifyMySQLDirtyLegacyTokenLedger(ctx, db); err != nil {
		return err
	}
	expectedTables := append(append([]string(nil), baseTables...), mysqlLegacyTokenV7Tables[:completed]...)
	sort.Strings(expectedTables)
	actualTables, err := readMySQLTableNames(ctx, db)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(actualTables, expectedTables) {
		return errors.New("the seeded dirty MySQL v7 schema is not an exact DDL statement prefix")
	}
	if err := verifyMySQLDirtyLegacyTokenCallbackRows(ctx, db, completed); err != nil {
		return err
	}

	beforeStartup, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); !errors.Is(err, migrate.ErrDirtyMigration) {
		return errors.New("ordinary MySQL startup did not fail closed on dirty v7")
	}
	afterStartup, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(beforeStartup, afterStartup) {
		return errors.New("rejected ordinary MySQL startup changed dirty v7")
	}

	inspectCalls, sealCalls := 0, 0
	maintenanceOperation := fixture.maintenance.LegacyTokenAuthorityTransitionOperation(digest)
	confirmedOperation := func(ctx context.Context, tx *sql.Tx, seal bool) (string, error) {
		if seal {
			sealCalls++
		} else {
			inspectCalls++
		}
		actual, err := maintenanceOperation(ctx, tx, seal)
		if err == nil && !seal && actual != digest {
			return actual, authn.ErrInvalidInput
		}
		return actual, err
	}
	if err := migrate.ApplyLegacyTokenAuthorityTransition(ctx, db, migrate.MySQL, confirmedOperation); err != nil {
		return safeMySQLProofError("resuming the dirty MySQL legacy token transition failed", err)
	}
	if inspectCalls != 1 || sealCalls != 1 {
		return errors.New("dirty MySQL legacy token recovery did not inspect and seal exactly once")
	}
	if err := verifyMySQLSchemaLockReleased(ctx, db); err != nil {
		return err
	}
	if _, err := readAndVerifyMigrationLedgerPrefix(ctx, db, 7); err != nil {
		return err
	}
	if err := migrate.VerifyCatalogPrefixSchema(ctx, db, migrate.MySQL, 7); err != nil {
		return safeMySQLProofError("the recovered dirty MySQL schema failed live verification", err)
	}
	if err := verifyMySQLLegacyTokenProjection(ctx, db, fixture.manager, digest, 1, nil); err != nil {
		return err
	}
	if _, err := fixture.manager.VerifyAuditChain(ctx); err != nil {
		return errors.New("the recovered dirty MySQL audit chain failed authenticated verification")
	}
	beforeReentry, err := readAndVerifyMigrationLedgerPrefix(ctx, db, 7)
	if err != nil {
		return err
	}
	if err := startup.ApplyMigrations(ctx, db, migrate.MySQL); !errors.Is(err, migrate.ErrContentAuthorityTransitionRequired) {
		return errors.New("recovered dirty MySQL startup did not stop at the content authority boundary")
	}
	afterReentry, err := readAndVerifyMigrationLedgerPrefix(ctx, db, 7)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(beforeReentry, afterReentry) {
		return errors.New("recovered dirty MySQL startup reentry changed the migration ledger")
	}
	return nil
}

func verifyMySQLInvalidDirtyLegacyTokenPrefixRejected(ctx context.Context, db *sql.DB) error {
	fixture, err := createMySQLLegacyTokenFixture(ctx, db, false)
	if err != nil {
		return err
	}
	defer fixture.close()
	digest, err := migrate.InspectLegacyTokenAuthorityTransition(ctx, db, migrate.MySQL, fixture.maintenance.LegacyTokenAuthorityTransitionOperation(""))
	if err != nil || digest == "" {
		return errors.New("inspecting the invalid-prefix MySQL legacy inventory failed")
	}
	if err := verifyMySQLSchemaLockReleased(ctx, db); err != nil {
		return err
	}
	catalog := migrate.Catalog()
	if len(catalog) < 7 {
		return errors.New("the MySQL catalog has no legacy token transition")
	}
	migration := catalog[6]
	statements, err := migration.Statements(migrate.MySQL)
	if err != nil || len(statements) != len(mysqlLegacyTokenV7Tables) {
		return errors.New("reading the invalid-prefix MySQL transition statements failed")
	}
	checksum, err := migration.Checksum(migrate.MySQL)
	if err != nil {
		return errors.New("computing the invalid-prefix MySQL transition checksum failed")
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO schema_migrations (version, name, checksum, dirty, applied_at) VALUES (?, ?, ?, 1, ?)`, migration.Version(), migration.Name(), checksum, migration.Version()); err != nil {
		return errors.New("seeding the invalid-prefix MySQL transition marker failed")
	}
	if _, err := db.ExecContext(ctx, statements[len(statements)-1]); err != nil {
		return errors.New("seeding the out-of-order MySQL transition table failed")
	}
	before, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	callbackCalled := false
	transitionErr := migrate.ApplyLegacyTokenAuthorityTransition(ctx, db, migrate.MySQL, func(context.Context, *sql.Tx, bool) (string, error) {
		callbackCalled = true
		return digest, nil
	})
	if !errors.Is(transitionErr, migrate.ErrSchemaDrift) || callbackCalled {
		return errors.New("the MySQL transition accepted an out-of-order dirty v7 table")
	}
	after, err := readMySQLLegacyTransitionState(ctx, db)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(before, after) {
		return errors.New("rejecting an out-of-order dirty MySQL transition changed the fixture")
	}
	return verifyMySQLSchemaLockReleased(ctx, db)
}

func createMySQLLegacyTokenFixture(ctx context.Context, db *sql.DB, rich bool) (*mysqlLegacyTokenFixture, error) {
	if err := createMySQLCatalogPrefix(ctx, db, 6); err != nil {
		return nil, err
	}
	keys, shareKey := mysqlLegacyTokenProofKeys()
	clockTime := time.Unix(1780000000, 0).UTC()
	clock := func() time.Time { return clockTime }
	hasher, err := password.New(password.Options{Rand: mysqlLegacyTokenProofRandom(0x31)})
	if err != nil {
		return nil, errors.New("creating the MySQL transition password hasher failed")
	}
	manager, err := authn.New(authn.Options{
		DB: db, Dialect: migrate.MySQL, Clock: clock, Random: mysqlLegacyTokenProofRandom(0x53), PasswordHasher: hasher,
		Keys: keys, ShareHMACKey: shareKey, SessionIdle: authn.SessionIdleLifetime, SessionAbsolute: authn.SessionAbsoluteLifetime,
	})
	if err != nil {
		return nil, errors.New("creating the installed-v6 MySQL authn manager failed")
	}
	fixture := &mysqlLegacyTokenFixture{manager: manager, clock: clock}
	fail := func(message string) (*mysqlLegacyTokenFixture, error) {
		fixture.close()
		return nil, errors.New(message)
	}
	adminPassword := []byte("mysql84 transition administrator password")
	if _, err := manager.BootstrapConsole(ctx, authn.BootstrapRequest{
		Username: "mysql84-transition-admin", Password: adminPassword,
		Audit: authn.AuditMetadata{RequestID: "mysql84-transition-bootstrap", Source: authn.SourceCLI},
	}); err != nil {
		return fail("bootstrapping the installed-v6 MySQL transition fixture failed")
	}
	maintenance, err := authn.NewMaintenance(authn.MaintenanceOptions{
		DB: db, Dialect: migrate.MySQL, Clock: clock, Keys: keys, ShareHMACKey: shareKey,
		SessionIdle: authn.SessionIdleLifetime, SessionAbsolute: authn.SessionAbsoluteLifetime,
	})
	if err != nil {
		return fail("constructing installed-v6 MySQL transition maintenance failed")
	}
	fixture.maintenance = maintenance
	if !rich {
		return fixture, nil
	}
	adminSession, err := loginMySQLLegacyTokenProofUser(ctx, manager, "mysql84-transition-admin", adminPassword, "mysql84-transition-admin-login")
	if err != nil {
		return fail("authenticating the MySQL transition administrator failed")
	}
	fixture.adminActor = adminSession.Session.Actor
	userPassword := []byte("mysql84 transition ordinary user password")
	user, err := manager.CreateUser(ctx, adminSession.Session.Actor, authn.CreateUserRequest{
		Username: "mysql84-transition-user", Password: userPassword,
		Audit: authn.AuditMetadata{RequestID: "mysql84-transition-user-create", Source: authn.SourceWeb},
	})
	if err != nil || user.Role != authn.RoleUser {
		return fail("creating the ordinary MySQL transition user failed")
	}
	userSession, err := loginMySQLLegacyTokenProofUser(ctx, manager, user.Username, userPassword, "mysql84-transition-user-login")
	if err != nil {
		return fail("authenticating the ordinary MySQL transition user failed")
	}
	fixture.userActor = userSession.Session.Actor
	legacyToken, err := manager.CreateToken(ctx, userSession.Session.Actor, authn.CreateTokenRequest{
		Name: "mysql84-transition-legacy", Scopes: []authn.Scope{authn.ScopeUpload}, ExpiresAt: clockTime.Add(time.Hour),
		Audit: authn.AuditMetadata{RequestID: "mysql84-transition-token-create", Source: authn.SourceWeb},
	})
	if err != nil || legacyToken.Metadata.ID <= 0 {
		return fail("creating the public MySQL legacy token fixture failed")
	}
	if _, err := manager.AuthenticateToken(ctx, legacyToken.Token, authn.AuditMetadata{RequestID: "mysql84-transition-token-before", Source: authn.SourceAPI}, authn.ScopeUpload); err != nil {
		return fail("authenticating the public MySQL legacy token fixture failed")
	}
	fixture.legacyToken = legacyToken
	fixture.legacyTokenID = legacyToken.Metadata.ID
	return fixture, nil
}

func (fixture *mysqlLegacyTokenFixture) close() {
	if fixture == nil {
		return
	}
	if fixture.maintenance != nil {
		_ = fixture.maintenance.Close()
	}
	if fixture.manager != nil {
		_ = fixture.manager.Close()
	}
}

func mysqlLegacyTokenProofKeys() (authn.KeySet, []byte) {
	return authn.KeySet{
		Sessions: authn.HMACKey{ID: "mysql84-transition-session", Material: bytes.Repeat([]byte{0x21}, 32)},
		Tokens:   authn.HMACKey{ID: "mysql84-transition-token", Material: bytes.Repeat([]byte{0x32}, 32)},
		Audit:    authn.HMACKey{ID: "mysql84-transition-audit", Material: bytes.Repeat([]byte{0x43}, 32)},
		CSRF:     authn.HMACKey{ID: "mysql84-transition-csrf", Material: bytes.Repeat([]byte{0x54}, 32)},
	}, bytes.Repeat([]byte{0x65}, 32)
}

func mysqlLegacyTokenProofRandom(seed byte) *bytes.Reader {
	value := make([]byte, 4096)
	for index := range value {
		value[index] = byte((index*73+int(seed))%251 + 1)
	}
	return bytes.NewReader(value)
}

func loginMySQLLegacyTokenProofUser(ctx context.Context, manager *authn.Manager, username string, passwordValue []byte, requestID string) (authn.SessionCredentials, error) {
	metadata := authn.AuditMetadata{RequestID: requestID, Source: authn.SourceWeb}
	preauth, err := manager.BeginLogin(ctx, metadata)
	if err != nil {
		return authn.SessionCredentials{}, err
	}
	return manager.Login(ctx, authn.LoginRequest{
		Username: username, Password: passwordValue, PreAuthCookie: preauth.Cookie.Value, PreAuthCSRF: preauth.CSRFToken, Audit: metadata,
	})
}

func readMySQLLegacyTransitionState(ctx context.Context, db *sql.DB) (mysqlLegacyTransitionState, error) {
	if err := migrate.VerifyMySQLExecutableObjects(ctx, db); err != nil {
		return mysqlLegacyTransitionState{}, safeMySQLProofError("verifying executable objects in the MySQL transition snapshot failed", err)
	}
	ledger, err := readMigrationLedger(ctx, db)
	if err != nil {
		return mysqlLegacyTransitionState{}, err
	}
	tables, err := readMySQLTableNames(ctx, db)
	if err != nil {
		return mysqlLegacyTransitionState{}, err
	}
	state := mysqlLegacyTransitionState{ledger: ledger, tables: tables}
	state.schemaDigest, err = digestMySQLTableSchemas(ctx, db, tables)
	if err != nil {
		return mysqlLegacyTransitionState{}, err
	}
	state.contentDigest, err = digestMySQLTableContents(ctx, db, tables)
	if err != nil {
		return mysqlLegacyTransitionState{}, err
	}
	return state, nil
}

func digestMySQLTableSchemas(ctx context.Context, db *sql.DB, tables []string) ([]byte, error) {
	digest := sha256.New()
	for _, table := range tables {
		if table == "" || strings.Trim(table, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_") != "" {
			return nil, errors.New("the MySQL proof table inventory contains an invalid name")
		}
		var returnedTable, createStatement string
		if err := db.QueryRowContext(ctx, `SHOW CREATE TABLE `+"`"+table+"`").Scan(&returnedTable, &createStatement); err != nil || returnedTable != table || createStatement == "" {
			return nil, errors.New("reading complete MySQL proof table schemas failed")
		}
		legacyProofMACPart(digest, []byte(table))
		legacyProofMACPart(digest, []byte(createStatement))
	}
	return digest.Sum(nil), nil
}

func digestMySQLTableContents(ctx context.Context, db *sql.DB, tables []string) ([]byte, error) {
	digest := sha256.New()
	for _, table := range tables {
		if table == "" || strings.Trim(table, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_") != "" {
			return nil, errors.New("the MySQL proof table inventory contains an invalid name")
		}
		rows, err := db.QueryContext(ctx, `SELECT * FROM `+"`"+table+"`")
		if err != nil {
			return nil, errors.New("reading complete MySQL proof table state failed")
		}
		columns, err := rows.Columns()
		if err != nil {
			_ = rows.Close()
			return nil, errors.New("reading complete MySQL proof columns failed")
		}
		var encodedRows [][]byte
		for rows.Next() {
			values := make([]interface{}, len(columns))
			destinations := make([]interface{}, len(columns))
			for index := range values {
				destinations[index] = &values[index]
			}
			if err := rows.Scan(destinations...); err != nil {
				_ = rows.Close()
				return nil, errors.New("scanning complete MySQL proof table state failed")
			}
			encoded, err := json.Marshal(values)
			if err != nil {
				_ = rows.Close()
				return nil, errors.New("encoding complete MySQL proof table state failed")
			}
			encodedRows = append(encodedRows, encoded)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, errors.New("iterating complete MySQL proof table state failed")
		}
		if err := rows.Close(); err != nil {
			return nil, errors.New("closing complete MySQL proof table state failed")
		}
		sort.Slice(encodedRows, func(left, right int) bool { return bytes.Compare(encodedRows[left], encodedRows[right]) < 0 })
		legacyProofMACPart(digest, []byte(table))
		for _, column := range columns {
			legacyProofMACPart(digest, []byte(column))
		}
		for _, encoded := range encodedRows {
			legacyProofMACPart(digest, encoded)
		}
	}
	return digest.Sum(nil), nil
}

func readMySQLTableNames(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT table_name FROM information_schema.tables WHERE table_schema = DATABASE() AND table_type = 'BASE TABLE' ORDER BY table_name`)
	if err != nil {
		return nil, errors.New("reading the MySQL proof table inventory failed")
	}
	defer rows.Close()
	var tables []string
	for rows.Next() {
		var table string
		if err := rows.Scan(&table); err != nil {
			return nil, errors.New("scanning the MySQL proof table inventory failed")
		}
		tables = append(tables, table)
	}
	if err := rows.Err(); err != nil {
		return nil, errors.New("iterating the MySQL proof table inventory failed")
	}
	return tables, nil
}

func verifyMySQLSchemaLockReleased(ctx context.Context, db *sql.DB) error {
	var free sql.NullInt64
	if err := db.QueryRowContext(ctx, `SELECT IS_FREE_LOCK(CONCAT('gfp-schema-', LEFT(SHA2(DATABASE(), 256), 53)))`).Scan(&free); err != nil || !free.Valid || free.Int64 != 1 {
		return errors.New("the MySQL schema advisory lock was not released")
	}
	return nil
}

func seedMySQLDirtyLegacyTokenTransition(ctx context.Context, db *sql.DB, completed int) error {
	catalog := migrate.Catalog()
	if completed < 0 || completed > len(mysqlLegacyTokenV7Tables) || len(catalog) < 7 {
		return errors.New("the requested dirty MySQL transition prefix is invalid")
	}
	migration := catalog[6]
	statements, err := migration.Statements(migrate.MySQL)
	if err != nil || len(statements) != len(mysqlLegacyTokenV7Tables) {
		return errors.New("reading the MySQL legacy token transition statements failed")
	}
	checksum, err := migration.Checksum(migrate.MySQL)
	if err != nil {
		return errors.New("computing the MySQL legacy token transition checksum failed")
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO schema_migrations (version, name, checksum, dirty, applied_at) VALUES (?, ?, ?, 1, ?)`, migration.Version(), migration.Name(), checksum, migration.Version()); err != nil {
		return errors.New("seeding the dirty MySQL legacy token transition marker failed")
	}
	for _, statement := range statements[:completed] {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return errors.New("seeding the dirty MySQL legacy token DDL prefix failed")
		}
	}
	return nil
}

func verifyMySQLDirtyLegacyTokenLedger(ctx context.Context, db *sql.DB) error {
	ledger, err := readMigrationLedger(ctx, db)
	if err != nil {
		return err
	}
	catalog := migrate.Catalog()
	if len(ledger) != 7 || len(catalog) < 7 {
		return errors.New("dirty MySQL legacy token recovery does not have an exact v7 ledger")
	}
	if err := verifyMigrationLedgerRows(ledger[:6], catalog[:6]); err != nil {
		return err
	}
	checksum, err := catalog[6].Checksum(migrate.MySQL)
	if err != nil {
		return errors.New("computing the dirty MySQL legacy token checksum failed")
	}
	row := ledger[6]
	if row.version != catalog[6].Version() || row.name != catalog[6].Name() || row.checksum != checksum || row.dirty != 1 || row.appliedAt <= 0 {
		return errors.New("the dirty MySQL legacy token ledger row is not the exact catalog row")
	}
	return nil
}

func verifyMySQLDirtyLegacyTokenCallbackRows(ctx context.Context, db *sql.DB, completed int) error {
	for _, table := range mysqlLegacyTokenV7Tables[:completed] {
		var rows int64
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&rows); err != nil || rows != 0 {
			return errors.New("the dirty MySQL legacy token DDL prefix contains callback rows")
		}
	}
	var transitionEvents int64
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE action = 'api_token_authority.transition'`).Scan(&transitionEvents); err != nil || transitionEvents != 0 {
		return errors.New("the dirty MySQL legacy token fixture contains a callback audit event")
	}
	return nil
}

func verifyMySQLLegacyTokenProjection(ctx context.Context, db *sql.DB, manager *authn.Manager, digest string, expectedUsers int64, policies []mysqlLegacyPolicyProof) error {
	var users, groups, memberships, overrides, tokens, scopes, authorityRows int64
	if err := db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM m1_users), (SELECT COUNT(*) FROM m3_groups), (SELECT COUNT(*) FROM m3_user_group_memberships), (SELECT COUNT(*) FROM m3_user_policy_overrides), (SELECT COUNT(*) FROM m3_api_tokens), (SELECT COUNT(*) FROM m3_api_token_scopes), (SELECT COUNT(*) FROM m3_api_token_authority)`).Scan(&users, &groups, &memberships, &overrides, &tokens, &scopes, &authorityRows); err != nil {
		return errors.New("reading the transitioned MySQL projection cardinality failed")
	}
	if users != expectedUsers || groups != 2 || memberships != expectedUsers || overrides != expectedUsers || tokens != 0 || scopes != 0 || authorityRows != 1 {
		return errors.New("the transitioned MySQL projection cardinality differs")
	}
	var defaultPolicies, wrongAssignments int64
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM m3_groups WHERE system_key IN ('default_admin', 'default_user') AND status = 'active' AND policy_version = 1 AND can_login = '1' AND can_upload_web = '1' AND can_upload_api = '1' AND can_publish_public = '1' AND can_create_private_share = '1' AND can_share_folder = '1' AND can_create_api_token = '1' AND storage_quota_bytes = 0 AND max_file_size_bytes = 0 AND max_file_count = 0 AND monthly_egress_bytes = 0 AND download_bandwidth_bps = 0 AND max_share_lifetime_seconds = 0 AND max_share_downloads = 0`).Scan(&defaultPolicies); err != nil {
		return errors.New("reading the transitioned MySQL default policies failed")
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_users u JOIN m3_user_group_memberships m ON m.user_id = u.id JOIN m3_groups g ON g.id = m.group_id WHERE g.system_key <> CASE u.role WHEN 'admin' THEN 'default_admin' ELSE 'default_user' END`).Scan(&wrongAssignments); err != nil {
		return errors.New("reading the transitioned MySQL default assignments failed")
	}
	if defaultPolicies != 2 || wrongAssignments != 0 {
		return errors.New("the transitioned MySQL default policy projection differs")
	}
	var storedDigest, legacyState, v2State, authMethod, action, reason, requestID, source string
	var actorUserID sql.NullInt64
	if err := db.QueryRowContext(ctx, `SELECT a.legacy_inventory_digest, a.legacy_v1_state, a.v2_state, e.actor_user_id, e.auth_method, e.action, e.reason, e.request_id, e.source_channel FROM m3_api_token_authority a JOIN m1_audit_events e ON e.event_id = a.cutover_event_id WHERE a.id = 1`).Scan(&storedDigest, &legacyState, &v2State, &actorUserID, &authMethod, &action, &reason, &requestID, &source); err != nil {
		return errors.New("reading the transitioned MySQL authority event failed")
	}
	var transitionEvents int64
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM m1_audit_events WHERE action = 'api_token_authority.transition'`).Scan(&transitionEvents); err != nil {
		return errors.New("counting transitioned MySQL authority events failed")
	}
	if storedDigest != digest || legacyState != "disabled" || v2State != "enabled" || actorUserID.Valid || authMethod != "system" ||
		action != "api_token_authority.transition" || reason != "legacy_api_token_authority_disabled" ||
		requestID != "legacy-token-authority-transition" || source != "cli" || transitionEvents != 1 {
		return errors.New("the transitioned MySQL authority digest or single event differs")
	}
	for _, proof := range policies {
		policy, err := manager.ResolveEffectivePolicy(ctx, proof.actor)
		if err != nil || policy.Group.SystemKey == nil || *policy.Group.SystemKey != proof.systemKey || !mysqlLegacyTokenPolicyIsDefault(policy) {
			return errors.New("the transitioned MySQL effective policy differs from the public default")
		}
	}
	return nil
}

func mysqlLegacyTokenPolicyIsDefault(policy authn.EffectivePolicy) bool {
	capabilities := policy.Capabilities
	limits := policy.NumericLimits
	return capabilities.CanLogin && capabilities.CanUploadWeb && capabilities.CanUploadAPI && capabilities.CanPublishPublic &&
		capabilities.CanCreatePrivateShare && capabilities.CanShareFolder && capabilities.CanCreateAPIToken &&
		limits.StorageQuotaBytes == 0 && limits.MaxFileSizeBytes == policy.SystemHardLimits.MaxFileSizeBytes && limits.MaxFileCount == 0 && limits.MonthlyEgressBytes == 0 &&
		limits.DownloadBandwidthBPS == 0 && limits.MaxShareLifetimeSeconds == policy.SystemHardLimits.MaxShareLifetimeSeconds && limits.MaxShareDownloads == 0
}

func verifyMySQLDynamicP1PolicyMutations(ctx context.Context, db *sql.DB, fixture *mysqlLegacyTokenFixture) error {
	initialPolicy, err := fixture.manager.ResolveEffectivePolicy(ctx, fixture.userActor)
	if err != nil || initialPolicy.Group.SystemKey == nil || *initialPolicy.Group.SystemKey != authn.SystemGroupDefaultUser {
		return errors.New("reading the ordinary MySQL user's initial policy failed")
	}
	createdCapabilities := authn.PolicyCapabilities{
		CanUploadWeb: true, CanPublishPublic: true, CanShareFolder: true,
	}
	createdLimits := authn.PolicyLimits{
		StorageQuotaBytes: 201, MaxFileSizeBytes: 202, MaxFileCount: 203, MonthlyEgressBytes: 204,
		DownloadBandwidthBPS: 205, MaxShareLifetimeSeconds: 206, MaxShareDownloads: 207,
	}
	group, err := fixture.manager.CreateGroup(ctx, fixture.adminActor, authn.CreateGroupRequest{
		Name: "mysql84-dynamic-policy", Status: authn.GroupStatusActive, Capabilities: createdCapabilities, NumericLimits: createdLimits,
		Audit: authn.AuditMetadata{RequestID: "mysql84-dynamic-group-create", Source: authn.SourceWeb},
	})
	if err != nil || group.ID <= 0 || group.PolicyVersion != 1 || group.Capabilities != createdCapabilities || group.NumericLimits != createdLimits {
		return errors.New("creating the dynamic MySQL Group did not preserve ENUM labels and limits")
	}

	replacedCapabilities := authn.PolicyCapabilities{
		CanLogin: true, CanUploadAPI: true, CanCreatePrivateShare: true, CanCreateAPIToken: true,
	}
	replacedLimits := authn.PolicyLimits{
		StorageQuotaBytes: 301, MaxFileSizeBytes: 302, MaxFileCount: 303, MonthlyEgressBytes: 304,
		DownloadBandwidthBPS: 305, MaxShareLifetimeSeconds: 306, MaxShareDownloads: 307,
	}
	group, err = fixture.manager.ReplaceGroup(ctx, fixture.adminActor, authn.ReplaceGroupRequest{
		GroupID: group.ID, ExpectedPolicyVersion: group.PolicyVersion, Name: group.Name, Status: authn.GroupStatusActive,
		Capabilities: replacedCapabilities, NumericLimits: replacedLimits,
		Audit: authn.AuditMetadata{RequestID: "mysql84-dynamic-group-replace", Source: authn.SourceWeb},
	})
	if err != nil || group.PolicyVersion != 2 || group.Capabilities != replacedCapabilities || group.NumericLimits != replacedLimits {
		return errors.New("replacing the dynamic MySQL Group did not preserve ENUM labels and limits")
	}
	var storedGroupLabels string
	if err := db.QueryRowContext(ctx, `SELECT CONCAT(can_login, can_upload_web, can_upload_api, can_publish_public, can_create_private_share, can_share_folder, can_create_api_token) FROM m3_groups WHERE id = ?`, group.ID).Scan(&storedGroupLabels); err != nil || storedGroupLabels != "1010101" {
		return errors.New("the dynamic MySQL Group stored non-canonical ENUM labels")
	}

	user, err := fixture.manager.SetUserGroup(ctx, fixture.adminActor, authn.SetUserGroupRequest{
		UserID: initialPolicy.UserID, GroupID: group.ID,
		Audit: authn.AuditMetadata{RequestID: "mysql84-dynamic-membership-set", Source: authn.SourceWeb},
	})
	if err != nil || user.Group.ID != group.ID {
		return errors.New("assigning the ordinary MySQL user to the dynamic Group failed")
	}
	trueValue, falseValue := true, false
	overrideLimits := authn.NullablePolicyLimits{}
	overrideValues := []int64{401, 402, 403, 404, 405, 406, 407}
	overrideLimits.StorageQuotaBytes = &overrideValues[0]
	overrideLimits.MaxFileSizeBytes = &overrideValues[1]
	overrideLimits.MaxFileCount = &overrideValues[2]
	overrideLimits.MonthlyEgressBytes = &overrideValues[3]
	overrideLimits.DownloadBandwidthBPS = &overrideValues[4]
	overrideLimits.MaxShareLifetimeSeconds = &overrideValues[5]
	overrideLimits.MaxShareDownloads = &overrideValues[6]
	overrideCapabilities := authn.NullablePolicyCapabilities{
		CanLogin: &trueValue, CanUploadWeb: &trueValue, CanUploadAPI: &falseValue, CanPublishPublic: &trueValue,
		CanCreatePrivateShare: &falseValue, CanShareFolder: &trueValue, CanCreateAPIToken: &falseValue,
	}
	override, err := fixture.manager.ReplaceUserPolicyOverride(ctx, fixture.adminActor, authn.ReplaceUserPolicyOverrideRequest{
		UserID: initialPolicy.UserID, ExpectedPolicyVersion: 1, Capabilities: overrideCapabilities, NumericLimits: overrideLimits,
		Audit: authn.AuditMetadata{RequestID: "mysql84-dynamic-override-replace", Source: authn.SourceWeb},
	})
	if err != nil || override.PolicyVersion != 2 || !reflect.DeepEqual(override.Capabilities, overrideCapabilities) || !reflect.DeepEqual(override.NumericLimits, overrideLimits) {
		return errors.New("replacing the dynamic MySQL policy override did not preserve nullable ENUM labels and limits")
	}
	var storedOverrideLabels string
	if err := db.QueryRowContext(ctx, `SELECT CONCAT(can_login, can_upload_web, can_upload_api, can_publish_public, can_create_private_share, can_share_folder, can_create_api_token) FROM m3_user_policy_overrides WHERE user_id = ?`, initialPolicy.UserID).Scan(&storedOverrideLabels); err != nil || storedOverrideLabels != "1101010" {
		return errors.New("the dynamic MySQL policy override stored non-canonical ENUM labels")
	}
	policy, err := fixture.manager.ResolveEffectivePolicy(ctx, fixture.userActor)
	if err != nil || policy.Group.ID != group.ID || policy.OverridePolicyVersion != 2 ||
		policy.Capabilities != (authn.PolicyCapabilities{CanLogin: true, CanUploadWeb: true, CanPublishPublic: true, CanShareFolder: true}) ||
		policy.NumericLimits != (authn.PolicyLimits{StorageQuotaBytes: 401, MaxFileSizeBytes: 402, MaxFileCount: 403, MonthlyEgressBytes: 404, DownloadBandwidthBPS: 305, MaxShareLifetimeSeconds: 406, MaxShareDownloads: 407}) {
		return errors.New("the dynamic MySQL policy override did not become effective")
	}

	override, err = fixture.manager.ClearUserPolicyOverride(ctx, fixture.adminActor, authn.ClearUserPolicyOverrideRequest{
		UserID: initialPolicy.UserID,
		Audit:  authn.AuditMetadata{RequestID: "mysql84-dynamic-override-clear", Source: authn.SourceWeb},
	})
	if err != nil || override.PolicyVersion != 3 || !reflect.DeepEqual(override.Capabilities, authn.NullablePolicyCapabilities{}) || !reflect.DeepEqual(override.NumericLimits, authn.NullablePolicyLimits{}) {
		return errors.New("clearing the dynamic MySQL policy override failed")
	}
	policy, err = fixture.manager.ResolveEffectivePolicy(ctx, fixture.userActor)
	if err != nil || policy.Group.ID != group.ID || policy.OverridePolicyVersion != 3 || policy.Capabilities != replacedCapabilities || policy.NumericLimits != replacedLimits {
		return errors.New("the cleared dynamic MySQL policy override did not restore Group inheritance")
	}
	if _, err := fixture.manager.SetUserGroup(ctx, fixture.adminActor, authn.SetUserGroupRequest{
		UserID: initialPolicy.UserID, GroupID: initialPolicy.Group.ID,
		Audit: authn.AuditMetadata{RequestID: "mysql84-dynamic-membership-restore", Source: authn.SourceWeb},
	}); err != nil {
		return errors.New("restoring the ordinary MySQL user's default Group failed")
	}
	if err := fixture.manager.DeleteGroup(ctx, fixture.adminActor, authn.GroupMutationRequest{
		GroupID: group.ID, Audit: authn.AuditMetadata{RequestID: "mysql84-dynamic-group-delete", Source: authn.SourceWeb},
	}); err != nil {
		return errors.New("deleting the unreferenced dynamic MySQL Group failed")
	}
	return nil
}

func verifyAuthnAuditFoundation(ctx context.Context, db *sql.DB) error {
	hasher, err := password.New(password.Options{Rand: rand.Reader})
	if err != nil {
		return errors.New("creating the password hasher for authn smoke failed")
	}
	keys := authn.KeySet{
		Sessions: authn.HMACKey{ID: "liveproof-session", Material: bytes.Repeat([]byte{0x11}, 32)},
		Tokens:   authn.HMACKey{ID: "liveproof-token", Material: bytes.Repeat([]byte{0x22}, 32)},
		Audit:    authn.HMACKey{ID: "liveproof-audit", Material: bytes.Repeat([]byte{0x33}, 32)},
		CSRF:     authn.HMACKey{ID: "liveproof-csrf", Material: bytes.Repeat([]byte{0x44}, 32)},
	}
	shareKey := bytes.Repeat([]byte{0x55}, 32)
	manager, err := authn.New(authn.Options{
		DB: db, Dialect: migrate.MySQL, Clock: time.Now, Random: rand.Reader, PasswordHasher: hasher,
		Keys: keys, ShareHMACKey: shareKey,
	})
	if err != nil {
		return fmt.Errorf("creating the MySQL authn manager failed: %v", err)
	}
	state, err := manager.EnsureInstallState(ctx)
	if err != nil {
		return errors.New("authn EnsureInstallState smoke failed")
	}
	if state.InstalledAt != nil || state.GlobalEpoch != 0 || state.CreatedAt.IsZero() || state.UpdatedAt.IsZero() {
		return errors.New("authn EnsureInstallState returned an unexpected temporary-database state")
	}
	if err := manager.ReconcileResources(ctx); err != nil {
		return errors.New("authn pristine Resource reconciliation failed")
	}
	events, err := manager.VerifyAuditChain(ctx)
	if err != nil || events != 0 {
		return errors.New("the empty pre-install audit chain smoke failed")
	}
	metadata := authn.AuditMetadata{RequestID: "mysql84-liveproof-restore", Source: authn.SourceCLI}
	passwordValue := []byte("correct horse battery staple")
	if _, err := manager.BootstrapConsole(ctx, authn.BootstrapRequest{Username: "liveproof-admin", Password: passwordValue, Audit: metadata}); err != nil {
		return errors.New("bootstrapping the MySQL restore proof failed")
	}
	preauth, err := manager.BeginLogin(ctx, metadata)
	if err != nil {
		return errors.New("starting the MySQL restore proof login failed")
	}
	credentials, err := manager.Login(ctx, authn.LoginRequest{Username: "liveproof-admin", Password: passwordValue, PreAuthCookie: preauth.Cookie.Value, PreAuthCSRF: preauth.CSRFToken, Audit: metadata})
	if err != nil {
		return errors.New("authenticating the MySQL restore proof failed")
	}
	actor, err := manager.BindActor(ctx, credentials.Session.Actor, metadata)
	if err != nil {
		return errors.New("binding the MySQL restore proof actor failed")
	}
	root, err := os.MkdirTemp("", "gfp-mysql84-intake-")
	if err != nil {
		return errors.New("creating the MySQL restore proof intake root failed")
	}
	defer os.RemoveAll(root)
	capacity := intake.CapacityCheckerFunc(func(context.Context, string, string) (intake.Capacity, error) {
		return intake.Capacity{TotalBytes: 100 << 30, AvailableBytes: 90 << 30}, nil
	})
	service, err := intake.New(root, manager.IntakeStore(), capacity, manager.IntakeAudit(), rand.Reader, intake.Options{})
	if err != nil {
		return errors.New("constructing the MySQL restore proof intake failed")
	}
	payload := []byte("oracle mysql 8.4 restore rebind proof")
	size := int64(len(payload))
	result, uploadErr := service.Upload(ctx, intake.Request{Principal: actor, OriginalFilename: "mysql84-restore.bin", DeclaredMIME: "application/octet-stream", ExpectedSize: &size, Payload: bytes.NewReader(payload)})
	closeErr := service.Close()
	if uploadErr != nil || closeErr != nil {
		return errors.New("committing the MySQL restore proof upload failed")
	}
	maintenance, err := authn.NewMaintenance(authn.MaintenanceOptions{
		DB: db, Dialect: migrate.MySQL, Clock: time.Now, Keys: keys, ShareHMACKey: shareKey,
		Random: rand.Reader, PasswordHasher: hasher, SessionIdle: authn.SessionIdleLifetime, SessionAbsolute: authn.SessionAbsoluteLifetime,
	})
	if err != nil {
		return errors.New("constructing MySQL restore maintenance failed")
	}
	if _, err := maintenance.VerifyAuditChain(ctx); err != nil {
		return errors.New("verifying the MySQL restore audit chain failed")
	}
	if err := maintenance.BeginRestore(ctx); err != nil {
		return errors.New("beginning the durable MySQL restore failed")
	}
	store, err := maintenance.RestoreStore()
	if err != nil {
		return errors.New("constructing the verified MySQL restore store failed")
	}
	record, found, err := store.LookupRestoreArtifact(ctx, result.StorageKey)
	if err != nil || !found || record.ResourceID != result.ResourceID || record.PriorIdentity != result.ArtifactIdentity {
		return errors.New("reading the authoritative MySQL restore inventory failed")
	}
	newIdentity := strings.Repeat("a", 48)
	if newIdentity == record.PriorIdentity {
		newIdentity = strings.Repeat("b", 48)
	}
	prepared, needed, err := store.PrepareRestoreArtifact(ctx, intake.RestoreArtifactBinding{RestoreArtifactRecord: record, NewIdentity: newIdentity})
	if err != nil || !needed || prepared.PrepareEventID <= 0 {
		return errors.New("preparing the MySQL restored identity rebind failed")
	}
	if _, err := manager.VerifyAuditChain(ctx); !errors.Is(err, authn.ErrAuditIntegrity) {
		return errors.New("normal audit verification accepted a pending MySQL restore intent")
	}
	if _, err := maintenance.VerifyAuditChain(ctx); err != nil {
		return errors.New("maintenance audit verification rejected a resumable MySQL restore intent")
	}
	if err := store.CommitRestoreArtifact(ctx, prepared); err != nil {
		return errors.New("committing the MySQL restored identity rebind failed")
	}
	if err := maintenance.VerifyRestoreComplete(ctx); !errors.Is(err, authn.ErrAuditIntegrity) {
		return errors.New("the unfinalized MySQL restore passed complete verification")
	}
	if _, err := manager.VerifyAuditChain(ctx); !errors.Is(err, authn.ErrAuditIntegrity) {
		return errors.New("normal audit verification accepted an unfinalized MySQL restore")
	}
	if _, err := maintenance.VerifyAuditChain(ctx); err != nil {
		return errors.New("maintenance audit verification rejected the rebound MySQL restore")
	}
	if err := maintenance.FinalizeRestore(ctx, "liveproof-admin", []byte("new mysql84 recovery password")); err != nil {
		return errors.New("finalizing the MySQL restore failed")
	}
	if err := maintenance.VerifyRestoreComplete(ctx); err != nil {
		return errors.New("the finalized MySQL restore audit chain failed verification")
	}
	preauth, err = manager.BeginLogin(ctx, metadata)
	if err != nil {
		return errors.New("starting the old-password MySQL restore proof failed")
	}
	if _, err := manager.Login(ctx, authn.LoginRequest{Username: "liveproof-admin", Password: passwordValue, PreAuthCookie: preauth.Cookie.Value, PreAuthCSRF: preauth.CSRFToken, Audit: metadata}); !errors.Is(err, authn.ErrInvalidCredentials) {
		return errors.New("the snapshot MySQL administrator password still authenticates after restore")
	}
	preauth, err = manager.BeginLogin(ctx, metadata)
	if err != nil {
		return errors.New("starting the new-password MySQL restore proof failed")
	}
	if _, err := manager.Login(ctx, authn.LoginRequest{Username: "liveproof-admin", Password: []byte("new mysql84 recovery password"), PreAuthCookie: preauth.Cookie.Value, PreAuthCSRF: preauth.CSRFToken, Audit: metadata}); err != nil {
		return errors.New("the new MySQL recovery administrator password did not authenticate")
	}
	if _, err := manager.VerifyAuditChain(ctx); err != nil {
		return errors.New("normal audit verification rejected the finalized MySQL restore")
	}
	if _, err := manager.AuthenticateSession(ctx, credentials.Cookie.Value, metadata); !errors.Is(err, authn.ErrUnauthenticated) {
		return errors.New("the finalized MySQL restore retained restored session authority")
	}
	return nil
}

type legacyProofAuditEvent struct {
	EventID     int64           `json:"event_id"`
	OccurredAt  int64           `json:"occurred_at"`
	ActorUserID *int64          `json:"actor_user_id"`
	AuthMethod  string          `json:"auth_method"`
	TargetType  string          `json:"target_type"`
	TargetID    string          `json:"target_id"`
	Action      string          `json:"action"`
	Result      string          `json:"result"`
	Reason      string          `json:"reason"`
	RequestID   string          `json:"request_id"`
	Source      string          `json:"source_channel"`
	Before      json.RawMessage `json:"before"`
	After       json.RawMessage `json:"after"`
}

func verifyLegacySealFoundation(ctx context.Context, db *sql.DB) error {
	hasher, err := password.New(password.Options{Rand: rand.Reader})
	if err != nil {
		return errors.New("creating the password hasher for the legacy seal proof failed")
	}
	keys := authn.KeySet{
		Sessions: authn.HMACKey{ID: "legacy-session", Material: bytes.Repeat([]byte{0x61}, 32)},
		Tokens:   authn.HMACKey{ID: "legacy-token", Material: bytes.Repeat([]byte{0x62}, 32)},
		Audit:    authn.HMACKey{ID: "legacy-audit", Material: bytes.Repeat([]byte{0x63}, 32)},
		CSRF:     authn.HMACKey{ID: "legacy-csrf", Material: bytes.Repeat([]byte{0x64}, 32)},
	}
	shareKey := bytes.Repeat([]byte{0x65}, 32)
	oldPassword := []byte("legacy administrator password")
	oldHash, err := hasher.Hash(ctx, oldPassword)
	if err != nil {
		return errors.New("hashing the legacy proof password failed")
	}
	occurred := time.Now().UTC().UnixMicro()
	actorID := int64(1)
	beforeJSON := json.RawMessage(`{}`)
	afterJSON := json.RawMessage(`{"role":"admin","status":"active","username":"legacy-admin"}`)
	canonical, err := json.Marshal(legacyProofAuditEvent{
		EventID: 1, OccurredAt: occurred, ActorUserID: &actorID, AuthMethod: string(authn.AuthMethodBootstrap),
		TargetType: "user", TargetID: "1", Action: "install.bootstrap", Result: "success", Reason: "initial_administrator_created",
		RequestID: "mysql84-legacy-seal-proof", Source: string(authn.SourceCLI), Before: beforeJSON, After: afterJSON,
	})
	if err != nil {
		return errors.New("canonicalizing the legacy bootstrap proof failed")
	}
	previousHash := make([]byte, sha256.Size)
	eventHash := legacyProofHMAC(keys.Audit, "audit-event", previousHash, canonical)
	anchor := legacyProofHMAC(keys.Audit, "audit-head-anchor", legacyProofInt64(1), legacyProofInt64(1), eventHash)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return errors.New("beginning the legacy MySQL fixture failed")
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO m1_install_state (id, installed_at, global_epoch, created_at, updated_at) VALUES (1, ?, 0, ?, ?)`, occurred, occurred, occurred); err != nil {
		return errors.New("inserting the legacy install state failed")
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO m1_users (id, username, password_hash, reset_required, role, status, auth_version, created_at, updated_at) VALUES (1, 'legacy-admin', ?, '0', 'admin', 'active', 1, ?, ?)`, []byte(oldHash), occurred, occurred); err != nil {
		return errors.New("inserting the legacy administrator failed")
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO m1_sessions (id, lookup_id, secret_hmac, csrf_hmac, user_id, idle_expires_at, absolute_expires_at, last_seen_at, revoked_at, auth_version, global_epoch, created_at) VALUES (1, ?, ?, ?, 1, ?, ?, ?, NULL, 1, 0, ?)`, bytes.Repeat([]byte{0x71}, 16), bytes.Repeat([]byte{0x72}, 32), bytes.Repeat([]byte{0x73}, 32), occurred+int64(time.Minute/time.Microsecond), occurred+int64(time.Hour/time.Microsecond), occurred, occurred); err != nil {
		return errors.New("inserting the legacy Session failed")
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO m1_api_tokens (id, lookup_id, secret_hmac, key_id, user_id, auth_version, name, scopes, expires_at, revoked_at, last_used_at, created_at) VALUES (1, ?, ?, ?, 1, 1, 'legacy-proof-token', 'upload', ?, NULL, NULL, ?)`, bytes.Repeat([]byte{0x74}, 16), bytes.Repeat([]byte{0x75}, 32), keys.Tokens.ID, occurred+int64(time.Hour/time.Microsecond), occurred); err != nil {
		return errors.New("inserting the legacy API Token failed")
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO m1_audit_events (event_id, occurred_at, actor_user_id, auth_method, target_type, target_id, action, result, reason, request_id, source_channel, before_json, after_json, previous_hash, event_hash) VALUES (1, ?, 1, 'bootstrap', 'user', '1', 'install.bootstrap', 'success', 'initial_administrator_created', 'mysql84-legacy-seal-proof', 'cli', ?, ?, ?, ?)`, occurred, string(beforeJSON), string(afterJSON), previousHash, eventHash); err != nil {
		return errors.New("inserting the legacy bootstrap event failed")
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO m1_audit_head (id, last_event_id, last_event_hash, anchor_hmac, updated_at) VALUES (1, 1, ?, ?, ?)`, eventHash, anchor, occurred); err != nil {
		return errors.New("inserting the legacy audit head failed")
	}
	if err := tx.Commit(); err != nil {
		return errors.New("committing the legacy MySQL fixture failed")
	}

	maintenance, err := authn.NewMaintenance(authn.MaintenanceOptions{
		DB: db, Dialect: migrate.MySQL, Clock: time.Now, Keys: keys, ShareHMACKey: shareKey,
		Random: rand.Reader, PasswordHasher: hasher, SessionIdle: authn.SessionIdleLifetime, SessionAbsolute: authn.SessionAbsoluteLifetime,
	})
	if err != nil {
		return errors.New("constructing MySQL legacy seal maintenance failed")
	}
	defer maintenance.Close()
	newPassword := []byte("new MySQL recovery administrator password")
	if err := maintenance.LegacySeal(ctx, "legacy-admin", newPassword); err != nil {
		return errors.New("sealing the MySQL legacy authority failed")
	}
	if err := maintenance.VerifyRestoreComplete(ctx); err != nil {
		return errors.New("verifying the sealed MySQL authority failed")
	}
	var sessions, tokens, seals int64
	if err := db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM m1_sessions WHERE id <= 1), (SELECT COUNT(*) FROM m1_api_tokens WHERE id <= 1), (SELECT COUNT(*) FROM m1_audit_events WHERE action = 'operator.legacy_seal')`).Scan(&sessions, &tokens, &seals); err != nil || sessions != 0 || tokens != 0 || seals != 1 {
		return errors.New("the MySQL legacy seal retained bearer authority or has an invalid seal count")
	}
	if err := maintenance.LegacySeal(ctx, "legacy-admin", newPassword); !errors.Is(err, authn.ErrAuditIntegrity) {
		return errors.New("the MySQL legacy seal was not single-use")
	}
	manager, err := authn.New(authn.Options{
		DB: db, Dialect: migrate.MySQL, Clock: time.Now, Random: rand.Reader, PasswordHasher: hasher,
		Keys: keys, ShareHMACKey: shareKey, SessionIdle: authn.SessionIdleLifetime, SessionAbsolute: authn.SessionAbsoluteLifetime,
	})
	if err != nil {
		return errors.New("constructing the sealed MySQL manager failed")
	}
	defer manager.Close()
	metadata := authn.AuditMetadata{RequestID: "mysql84-legacy-login-proof", Source: authn.SourceCLI}
	preauth, err := manager.BeginLogin(ctx, metadata)
	if err != nil {
		return errors.New("starting the sealed MySQL login failed")
	}
	credentials, err := manager.Login(ctx, authn.LoginRequest{Username: "legacy-admin", Password: newPassword, PreAuthCookie: preauth.Cookie.Value, PreAuthCSRF: preauth.CSRFToken, Audit: metadata})
	if err != nil || credentials.Session.SessionID <= 1 {
		return errors.New("the sealed MySQL recovery password did not authenticate above the legacy cutoff")
	}
	var digest string
	if err := db.QueryRowContext(ctx, `SELECT legacy_inventory_digest FROM m3_api_token_authority WHERE id = 1`).Scan(&digest); err != nil || len(digest) != sha256.Size*2 || strings.ToLower(digest) != digest {
		return errors.New("the sealed MySQL authority has no canonical P1 inventory digest")
	}
	if err := verifyMySQLLegacyTokenProjection(ctx, db, manager, digest, 1, []mysqlLegacyPolicyProof{{actor: credentials.Session.Actor, systemKey: authn.SystemGroupDefaultAdmin}}); err != nil {
		return err
	}
	if _, err := manager.VerifyAuditChain(ctx); err != nil {
		return errors.New("the post-login sealed MySQL audit chain failed verification")
	}
	return nil
}

func legacyProofHMAC(key authn.HMACKey, domain string, parts ...[]byte) []byte {
	mac := hmac.New(sha256.New, key.Material)
	legacyProofMACPart(mac, []byte("gfp-authn-v1"))
	legacyProofMACPart(mac, []byte(key.ID))
	legacyProofMACPart(mac, []byte(domain))
	for _, part := range parts {
		legacyProofMACPart(mac, part)
	}
	return mac.Sum(nil)
}

func legacyProofMACPart(mac hash.Hash, value []byte) {
	var length [8]byte
	binary.BigEndian.PutUint64(length[:], uint64(len(value)))
	_, _ = mac.Write(length[:])
	_, _ = mac.Write(value)
}

func legacyProofInt64(value int64) []byte {
	var encoded [8]byte
	binary.BigEndian.PutUint64(encoded[:], uint64(value))
	return encoded[:]
}
