//go:build mysql84integration

package liveproof

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"hash"
	"net"
	"os"
	"os/exec"
	"reflect"
	"strconv"
	"strings"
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
	ID string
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

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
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

	if err := verifyOracleMySQL84Session(ctx, db, expectedPartialRevokes); err != nil {
		t.Fatal(err)
	}
	if err := verifyEmptyMySQLDatabase(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := verifyMySQLHistoricalPrefixUpgrades(ctx, db); err != nil {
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
		t.Fatal("reapplying MySQL migrations for the legacy seal proof failed")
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
			return safeMySQLProofError("upgrading an exact historical MySQL catalog prefix failed", err)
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
	if applied < 1 || applied > 3 {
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
	if inspection.ID == "" || inspection.Image == "" || inspection.Config.Image != oracleMySQL84ImageDigest || !inspection.State.Running || inspection.State.StartedAt == "" {
		return dockerContainerBinding{}, errors.New("the MySQL proof container is not a running pinned container")
	}
	imageCommand := exec.CommandContext(inspectContext, "docker", "image", "inspect", oracleMySQL84ImageDigest)
	imageOutput, err := imageCommand.Output()
	if err != nil {
		return dockerContainerBinding{}, errors.New("inspecting the pinned MySQL proof image failed")
	}
	var images []dockerImageInspection
	if json.Unmarshal(imageOutput, &images) != nil || len(images) != 1 || images[0].ID == "" || inspection.Image != images[0].ID {
		return dockerContainerBinding{}, errors.New("the MySQL proof container does not use the resolved pinned image")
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

	catalog := migrate.Catalog()
	if len(ledger) != len(catalog) {
		return nil, errors.New("schema_migrations is not an exact catalog ledger")
	}
	for i, migration := range catalog {
		expectedChecksum, err := migration.Checksum(migrate.MySQL)
		if err != nil {
			return nil, errors.New("computing the catalog checksum failed")
		}
		row := ledger[i]
		if row.version != migration.Version() || row.name != migration.Name() ||
			row.dirty != 0 || row.appliedAt <= 0 || row.checksum == "" || row.checksum != expectedChecksum {
			return nil, errors.New("schema_migrations contains a dirty, missing-checksum, or non-catalog row")
		}
	}
	return ledger, nil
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
		return errors.New("creating the MySQL authn manager failed")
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
		SessionIdle: authn.SessionIdleLifetime, SessionAbsolute: authn.SessionAbsoluteLifetime,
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
	if err := maintenance.FinalizeRestore(ctx); err != nil {
		return errors.New("finalizing the MySQL restore failed")
	}
	if err := maintenance.VerifyRestoreComplete(ctx); err != nil {
		return errors.New("the finalized MySQL restore audit chain failed verification")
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
