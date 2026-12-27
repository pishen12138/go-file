//go:build linux

package startup

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestSecureLoadKeyPairLinuxUsesProtectedStableFiles(t *testing.T) {
	certFile, keyFile := writeTLSKeyPair(t)
	certificate, err := secureLoadKeyPair(certFile, keyFile)
	if err != nil || len(certificate.Certificate) != 1 {
		t.Fatalf("secureLoadKeyPair() certificate/error = %#v/%v", certificate, err)
	}

	if err := os.Chmod(keyFile, 0440); err != nil {
		t.Fatal(err)
	}
	if _, err := secureLoadKeyPair(certFile, keyFile); !errors.Is(err, errInvalidTLSFiles) {
		t.Fatalf("secureLoadKeyPair(group-readable key) error = %v", err)
	}

	if err := os.Chmod(keyFile, 0400); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(certFile, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(certFile, []byte("not a certificate"), 0444); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(certFile, 0444); err != nil {
		t.Fatal(err)
	}
	if _, err := secureLoadKeyPair(certFile, keyFile); !errors.Is(err, errInvalidTLSFiles) {
		t.Fatalf("secureLoadKeyPair(malformed certificate) error = %v", err)
	}
}

func TestSecureLoadKeyPairLinuxRejectsLinksUnsafeAncestorsAndACLs(t *testing.T) {
	certFile, keyFile := writeTLSKeyPair(t)
	keyLink := filepath.Join(filepath.Dir(keyFile), "linked.key")
	if err := os.Symlink(keyFile, keyLink); err != nil {
		t.Fatal(err)
	}
	if _, err := secureLoadKeyPair(certFile, keyLink); !errors.Is(err, errInvalidTLSFiles) {
		t.Fatalf("secureLoadKeyPair(key symlink) error = %v", err)
	}

	unsafeParent := filepath.Join(t.TempDir(), "unsafe")
	if err := os.Mkdir(unsafeParent, 0777); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(unsafeParent, 0777); err != nil {
		t.Fatal(err)
	}
	unsafeKey := filepath.Join(unsafeParent, "server.key")
	contents, err := os.ReadFile(keyFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unsafeKey, contents, 0400); err != nil {
		t.Fatal(err)
	}
	if _, err := secureLoadKeyPair(certFile, unsafeKey); !errors.Is(err, errInvalidTLSFiles) {
		t.Fatalf("secureLoadKeyPair(unsafe ancestor) error = %v", err)
	}

	if err := setExtendedPOSIXACL(keyFile); err != nil {
		if errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EOPNOTSUPP) || errors.Is(err, unix.EPERM) {
			t.Skipf("POSIX ACL unavailable: %v", err)
		}
		t.Fatal(err)
	}
	if _, err := secureLoadKeyPair(certFile, keyFile); !errors.Is(err, errInvalidTLSFiles) {
		t.Fatalf("secureLoadKeyPair(ACL key) error = %v", err)
	}
}

func TestStableLinuxReadRetainsOpenedFileAcrossPathReplacement(t *testing.T) {
	path := writeSecretFile(t, "original", 0400)
	replacement := filepath.Join(filepath.Dir(path), "replacement")
	if err := os.WriteFile(replacement, []byte("replaced"), 0400); err != nil {
		t.Fatal(err)
	}
	contents, err := readStableLinuxFileWithHook(path, 64, 0400, true, func() {
		if err := os.Rename(replacement, path); err != nil {
			t.Fatal(err)
		}
	})
	defer eraseBytes(contents)
	if err == nil && string(contents) != "original" {
		t.Fatalf("stable read switched to replacement contents: %q", contents)
	}
	if err != nil && !errors.Is(err, errInvalidSecretFile) {
		t.Fatalf("stable read replacement error = %v, want redacted rejection", err)
	}
}

func TestSafeLinuxOpenedFileRejectsOwnerGroupMismatch(t *testing.T) {
	base := unix.Stat_t{Mode: unix.S_IFREG | 0400, Nlink: 1, Size: 1}
	for _, ownership := range [][2]uint32{{0, 1000}, {1000, 0}, {1000, 1001}} {
		stat := base
		stat.Uid, stat.Gid = ownership[0], ownership[1]
		if safeLinuxOpenedFile(stat, 1000, 1000, 64, 0400, true) {
			t.Fatalf("accepted owner/group %d/%d", stat.Uid, stat.Gid)
		}
	}
}

func writeTLSKeyPair(t *testing.T) (string, string) {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "files.example"},
		DNSNames:     []string{"files.example"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	certificateDER, err := x509.CreateCertificate(rand.Reader, template, template, publicKey, privateKey)
	if err != nil {
		t.Fatal(err)
	}
	privateDER, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	certFile := filepath.Join(root, "server.crt")
	keyFile := filepath.Join(root, "server.key")
	if err := os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificateDER}), 0444); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateDER}), 0400); err != nil {
		t.Fatal(err)
	}
	return certFile, keyFile
}

func setExtendedPOSIXACL(path string) error {
	const (
		aclUserObject  = uint16(0x01)
		aclUser        = uint16(0x02)
		aclGroupObject = uint16(0x04)
		aclMask        = uint16(0x10)
		aclOther       = uint16(0x20)
	)
	value := make([]byte, 4+5*8)
	binary.LittleEndian.PutUint32(value, 2)
	entries := []struct {
		tag, permissions uint16
		id               uint32
	}{
		{aclUserObject, 4, ^uint32(0)},
		{aclUser, 0, 65534},
		{aclGroupObject, 0, ^uint32(0)},
		{aclMask, 0, ^uint32(0)},
		{aclOther, 0, ^uint32(0)},
	}
	for index, entry := range entries {
		offset := 4 + index*8
		binary.LittleEndian.PutUint16(value[offset:], entry.tag)
		binary.LittleEndian.PutUint16(value[offset+2:], entry.permissions)
		binary.LittleEndian.PutUint32(value[offset+4:], entry.id)
	}
	return unix.Setxattr(path, "system.posix_acl_access", value, 0)
}
