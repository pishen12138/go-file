//go:build linux

package startup

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestReadSecretFileLinuxAcceptsProtectedFiles(t *testing.T) {
	for _, test := range []struct {
		name     string
		mode     os.FileMode
		contents string
		want     string
	}{
		{name: "owner read", mode: 0400, contents: "secret", want: "secret"},
		{name: "trailing newline", mode: 0400, contents: "secret\n", want: "secret"},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := writeSecretFile(t, test.contents, test.mode)
			contents, err := readSecretFile(path, 64)
			if err != nil {
				t.Fatalf("readSecretFile() error = %v", err)
			}
			defer eraseBytes(contents)
			if string(contents) != test.want {
				t.Fatalf("contents = %q, want %q", contents, test.want)
			}
		})
	}
}

func TestReadSecretFileLinuxRejectsUnsafeFilesAndContent(t *testing.T) {
	validPath := writeSecretFile(t, "secret", 0400)
	hardLink := filepath.Join(t.TempDir(), "hard-link")
	if err := os.Link(validPath, hardLink); err != nil {
		t.Fatal(err)
	}
	symlink := filepath.Join(t.TempDir(), "symlink")
	if err := os.Symlink(validPath, symlink); err != nil {
		t.Fatal(err)
	}
	realDirectory := t.TempDir()
	ancestorFile := filepath.Join(realDirectory, "secret")
	if err := os.WriteFile(ancestorFile, []byte("secret"), 0400); err != nil {
		t.Fatal(err)
	}
	ancestorLink := filepath.Join(t.TempDir(), "directory-link")
	if err := os.Symlink(realDirectory, ancestorLink); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		path    string
		maximum int64
	}{
		{name: "relative path", path: "secret", maximum: 64},
		{name: "hard link", path: hardLink, maximum: 64},
		{name: "file symlink", path: symlink, maximum: 64},
		{name: "ancestor symlink", path: filepath.Join(ancestorLink, "secret"), maximum: 64},
		{name: "owner writable", path: writeSecretFile(t, "secret", 0600), maximum: 64},
		{name: "group readable", path: writeSecretFile(t, "secret", 0440), maximum: 64},
		{name: "world readable", path: writeSecretFile(t, "secret", 0444), maximum: 64},
		{name: "directory", path: t.TempDir(), maximum: 64},
		{name: "empty", path: writeSecretFile(t, "", 0400), maximum: 64},
		{name: "oversized", path: writeSecretFile(t, "secret", 0400), maximum: 5},
		{name: "only newline", path: writeSecretFile(t, "\n", 0400), maximum: 64},
		{name: "embedded newline", path: writeSecretFile(t, "sec\nret", 0400), maximum: 64},
		{name: "multiple newlines", path: writeSecretFile(t, "secret\n\n", 0400), maximum: 64},
		{name: "carriage return", path: writeSecretFile(t, "secret\r\n", 0400), maximum: 64},
		{name: "NUL", path: writeSecretFile(t, "sec\x00ret", 0400), maximum: 64},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			contents, err := readSecretFile(test.path, test.maximum)
			eraseBytes(contents)
			if !errors.Is(err, errInvalidSecretFile) {
				t.Fatalf("readSecretFile() error = %v, want redacted rejection", err)
			}
			if err.Error() != errInvalidSecretFile.Error() {
				t.Fatalf("error was not fully redacted: %q", err)
			}
		})
	}
}

func TestParseConfigReadsLinuxSecretFiles(t *testing.T) {
	environ := validDirectEnvironment(t)
	for index, name := range []string{
		"GFP_SESSION_HMAC_KEY",
		"GFP_TOKEN_HMAC_KEY",
		"GFP_AUDIT_HMAC_KEY",
		"GFP_CSRF_HMAC_KEY",
		"GFP_SHARE_HMAC_KEY",
	} {
		environ = removeEnvironment(environ, name)
		path := writeSecretFile(t, encodedTestSecret(byte(index+1))+"\n", 0400)
		environ = appendEnvironment(environ, name+"_FILE", path)
	}
	bootstrapPath := writeSecretFile(t, encodedTestSecret(6), 0400)
	environ = appendEnvironment(environ, "GFP_BOOTSTRAP_SECRET_FILE", bootstrapPath)

	config, err := ParseConfig(nil, environ)
	if err != nil {
		t.Fatalf("ParseConfig() error = %v", err)
	}
	assertTestKeys(t, config)
	if !bytes.Equal(config.BootstrapSecret, testSecret(6)) {
		t.Fatal("bootstrap secret file was not parsed")
	}
	config.EraseSecrets()

	proxy := removeEnvironment(validProxyEnvironment(t), "GFP_MYSQL_DSN")
	dsnPath := writeSecretFile(t, testMySQLDSN+"\n", 0400)
	proxy = appendEnvironment(proxy, "GFP_MYSQL_DSN_FILE", dsnPath)
	config, err = ParseConfig(nil, proxy)
	if err != nil {
		t.Fatalf("ParseConfig() DSN file error = %v", err)
	}
	defer config.EraseSecrets()
	if config.DatabaseSource != testMySQLDSN {
		t.Fatal("MySQL DSN file was not parsed")
	}
}

func TestReadSecretFileLinuxRejectsPOSIXACL(t *testing.T) {
	path := writeSecretFile(t, "secret", 0400)
	if err := setExtendedPOSIXACL(path); err != nil {
		if errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EOPNOTSUPP) || errors.Is(err, unix.EPERM) {
			t.Skipf("POSIX ACL unavailable: %v", err)
		}
		t.Fatal(err)
	}
	contents, err := readSecretFile(path, 64)
	eraseBytes(contents)
	if !errors.Is(err, errInvalidSecretFile) {
		t.Fatalf("readSecretFile(ACL) error = %v", err)
	}
}

func writeSecretFile(t *testing.T, contents string, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(path, []byte(contents), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	return path
}
