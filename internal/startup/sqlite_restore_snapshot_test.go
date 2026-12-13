package startup

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"

	"go-file/internal/authn"
	"go-file/internal/intake"
	"go-file/internal/migrate"
	"go-file/internal/password"
)

// TestSQLiteRestoreFromOfflineSnapshot exercises a stopped SQLite database and
// intake tree in separate source, backup, and destination directories. This is
// a development slice, not a production backup or clean-host deployment drill.
func TestSQLiteRestoreFromOfflineSnapshot(t *testing.T) {
	ctx := context.Background()
	source := validStartupConfig(t, ProxyMode)
	deps := testDependencies()
	db := createInstalledCurrentDatabase(t, source, deps)
	hasher, err := password.New(password.Options{Rand: rand.Reader})
	if err != nil {
		t.Fatal(err)
	}
	manager, err := authn.New(authn.Options{
		DB: db, Dialect: migrate.SQLite, Clock: deps.Clock, Random: rand.Reader, PasswordHasher: hasher,
		Keys: source.Keys, ShareHMACKey: source.ShareHMACKey,
		SessionIdle: source.SessionIdle, SessionAbsolute: source.SessionAbsolute,
	})
	if err != nil {
		t.Fatal(err)
	}
	audit := authn.AuditMetadata{RequestID: "sqlite-offline-snapshot", Source: authn.SourceWeb}
	preauth, err := manager.BeginLogin(ctx, audit)
	if err != nil {
		t.Fatal(err)
	}
	login, err := manager.Login(ctx, authn.LoginRequest{Username: "admin", Password: []byte("correct horse battery staple"), PreAuthCookie: preauth.Cookie.Value, PreAuthCSRF: preauth.CSRFToken, Audit: audit})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := manager.BindActor(ctx, login.Session.Actor, audit)
	if err != nil {
		t.Fatal(err)
	}
	service, err := intake.New(source.IntakeRoot, manager.IntakeStore(), sufficientTestCapacity(), manager.IntakeAudit(), rand.Reader, intake.Options{MaxFileSize: source.MaxUploadBytes})
	if err != nil {
		t.Fatal(err)
	}
	content := []byte("offline SQLite restore payload")
	size := int64(len(content))
	if _, err := service.Upload(ctx, intake.Request{Principal: actor, OriginalFilename: "backup.bin", DeclaredMIME: "application/octet-stream", ExpectedSize: &size, Payload: bytes.NewReader(content)}); err != nil {
		t.Fatal(err)
	}
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}
	if err := manager.Close(); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	// All writers are stopped before snapshotting; the SQLite backup API emits
	// a standalone database, independent of WAL files at the source.
	backup := t.TempDir()
	snapshotDB := filepath.Join(backup, "snapshot.db")
	db = openPreparedDatabase(t, source.DatabaseSource)
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, snapshotDB); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	snapshotFiles := filepath.Join(backup, "intake")
	backupHashes := copySnapshotTree(t, source.IntakeRoot, snapshotFiles)
	backupHashes["snapshot.db"] = snapshotCopy(t, snapshotDB, filepath.Join(t.TempDir(), "verified.db"))
	if len(backupHashes) < 2 {
		t.Fatal("snapshot has no committed artifact")
	}

	destination := t.TempDir()
	restored := source
	restored.DatabaseSource = filepath.Join(destination, "restored.db")
	restored.IntakeRoot = filepath.Join(destination, "intake")
	if got := snapshotCopy(t, snapshotDB, restored.DatabaseSource); got != backupHashes["snapshot.db"] {
		t.Fatal("restored database SHA-256 mismatch")
	}
	for relative, digest := range copySnapshotTree(t, snapshotFiles, restored.IntakeRoot) {
		if backupHashes[relative] != digest {
			t.Fatalf("restored artifact %q SHA-256 mismatch", relative)
		}
		delete(backupHashes, relative)
	}
	delete(backupHashes, "snapshot.db")
	if len(backupHashes) != 0 {
		t.Fatalf("restored intake missing %d snapshot files", len(backupHashes))
	}
	restored.BootstrapSecret = nil
	operator := testDependencies()
	operator.ReadHiddenPassword = func() ([]byte, error) { return []byte("new recovery password for restore"), nil }
	operator.Listen = func(string, string) (net.Listener, error) { t.Fatal("operator attempted to listen"); return nil, nil }
	if err := runRestoreRebind(ctx, restored, operator, "linux", "admin", ""); err != nil {
		t.Fatalf("offline restored snapshot finalization: %v (cause %v)", err, errors.Unwrap(err))
	}
	verification := testDependencies()
	verification.Listen = func(string, string) (net.Listener, error) { return newBlockingListener(), nil }
	runtime, err := build(ctx, restored, verification, "linux")
	if err != nil {
		t.Fatalf("startup after restored snapshot: %v (cause %v)", err, errors.Unwrap(err))
	}
	if err := runtime.Close(); err != nil {
		t.Fatal(err)
	}
	db = openPreparedDatabase(t, restored.DatabaseSource)
	defer db.Close()
	var begins, finalizes, files int
	if err := db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'operator.restore_begin'`).Scan(&begins); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM m1_audit_events WHERE action = 'operator.restore_finalize'`).Scan(&finalizes); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM m1_upload_intakes WHERE status = 'staged' AND artifact_expected = 1`).Scan(&files); err != nil {
		t.Fatal(err)
	}
	if begins != 1 || finalizes != 1 || files != 1 {
		t.Fatalf("restored audit/file rows = %d/%d/%d, want 1/1/1", begins, finalizes, files)
	}
	manager, err = authn.New(authn.Options{
		DB: db, Dialect: migrate.SQLite, Clock: deps.Clock, Random: rand.Reader, PasswordHasher: hasher,
		Keys: restored.Keys, ShareHMACKey: restored.ShareHMACKey,
		SessionIdle: restored.SessionIdle, SessionAbsolute: restored.SessionAbsolute,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	if _, err := manager.BindActor(ctx, login.Session.Actor, audit); err == nil {
		t.Fatal("snapshot session survived restore")
	}
	for _, test := range []struct {
		password string
		valid    bool
	}{{"correct horse battery staple", false}, {"new recovery password for restore", true}} {
		challenge, err := manager.BeginLogin(ctx, audit)
		if err != nil {
			t.Fatal(err)
		}
		_, err = manager.Login(ctx, authn.LoginRequest{Username: "admin", Password: []byte(test.password), PreAuthCookie: challenge.Cookie.Value, PreAuthCSRF: challenge.CSRFToken, Audit: audit})
		if (err == nil) != test.valid {
			t.Fatalf("snapshot password valid=%v: login error=%v", test.valid, err)
		}
	}
}

func snapshotCopy(t *testing.T, source, target string) [32]byte {
	t.Helper()
	in, err := os.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	contents, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	return sha256.Sum256(contents)
}

func copySnapshotTree(t *testing.T, source, target string) map[string][32]byte {
	t.Helper()
	hashes := make(map[string][32]byte)
	if err := filepath.WalkDir(source, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return os.MkdirAll(filepath.Join(target, relative), 0700)
		}
		if !entry.Type().IsRegular() {
			return errors.New("snapshot contains a non-regular file")
		}
		hashes[relative] = snapshotCopy(t, path, filepath.Join(target, relative))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return hashes
}
