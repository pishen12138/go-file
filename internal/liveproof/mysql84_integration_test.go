//go:build mysql84integration

package liveproof

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"go-file/internal/authn"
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
	dsn, dsnSet := os.LookupEnv("GFP_MYSQL_DSN")
	caFile, caSet := os.LookupEnv("GFP_MYSQL_CA_FILE")
	expectedDigest, digestSet := os.LookupEnv("GFP_MYSQL_EXPECTED_IMAGE_DIGEST")
	containerID, containerSet := os.LookupEnv("GFP_MYSQL_CONTAINER_ID")
	expectedPartialRevokesText, partialRevokesSet := os.LookupEnv("GFP_MYSQL_EXPECTED_PARTIAL_REVOKES")
	if !dsnSet || dsn == "" || !caSet || caFile == "" || !digestSet || expectedDigest == "" || !containerSet || containerID == "" || !partialRevokesSet || expectedPartialRevokesText == "" {
		t.Skip("live Oracle MySQL proof requires all dedicated database and container identity inputs")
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

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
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

	if err := verifyAuthnAuditFoundation(ctx, db); err != nil {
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
	return nil
}

func verifyOracleMySQL84Session(ctx context.Context, db *sql.DB, expectedPartialRevokes int) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return errors.New("reserving the MySQL proof connection failed")
	}
	defer conn.Close()

	var version, versionComment string
	var partialRevokes int
	if err := conn.QueryRowContext(ctx, `SELECT VERSION(), @@version_comment, @@GLOBAL.partial_revokes`).Scan(&version, &versionComment, &partialRevokes); err != nil {
		return errors.New("querying the MySQL server identity failed")
	}
	compatibility, err := migrate.ClassifyMySQLVersion(version, versionComment)
	if err != nil || compatibility.Major != 8 || compatibility.Minor != 4 || compatibility.Tier != migrate.MySQLTierRecommended {
		return errors.New("the server is not strictly Oracle MySQL 8.4.x")
	}
	if partialRevokes != expectedPartialRevokes {
		return errors.New("the partial_revokes setting does not match the formal proof mode")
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
	manager, err := authn.New(authn.Options{
		DB: db, Dialect: migrate.MySQL, Clock: time.Now, Random: rand.Reader, PasswordHasher: hasher,
		Keys: authn.KeySet{
			Sessions: authn.HMACKey{ID: "liveproof-session", Material: bytes.Repeat([]byte{0x11}, 32)},
			Tokens:   authn.HMACKey{ID: "liveproof-token", Material: bytes.Repeat([]byte{0x22}, 32)},
			Audit:    authn.HMACKey{ID: "liveproof-audit", Material: bytes.Repeat([]byte{0x33}, 32)},
			CSRF:     authn.HMACKey{ID: "liveproof-csrf", Material: bytes.Repeat([]byte{0x44}, 32)},
		},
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
	events, err := manager.VerifyAuditChain(ctx)
	if err != nil || events != 0 {
		return errors.New("the empty pre-install audit chain smoke failed")
	}
	return nil
}
