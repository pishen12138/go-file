package startup

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// InitializeConfigFile atomically creates a non-serving direct-HTTPS skeleton.
// Referenced TLS and secret files must be provisioned before validation passes.
func InitializeConfigFile(path string) error {
	return initializeConfigFile(path, validateConfigInitParent)
}

func initializeConfigFile(path string, validateParent func(string) error) error {
	if !canonicalAbsolutePath(path) {
		return ErrInvalidStartupConfig
	}
	parent := filepath.Dir(path)
	resolvedParent, err := filepath.EvalSymlinks(parent)
	if err != nil || resolvedParent != parent {
		return ErrInvalidStartupConfig
	}
	parentInfo, err := os.Lstat(parent)
	if err != nil || isLinkOrReparsePoint(parentInfo) || !parentInfo.IsDir() {
		return ErrInvalidStartupConfig
	}
	if validateParent == nil || validateParent(parent) != nil {
		return ErrInvalidStartupConfig
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		return ErrInvalidStartupConfig
	}

	template := configTemplate(parent)
	var suffix [12]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return err
	}
	temporary := path + ".tmp-" + hex.EncodeToString(suffix[:])
	file, err := os.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	keep := false
	defer func() {
		_ = file.Close()
		if !keep {
			_ = os.Remove(temporary)
		}
	}()
	if _, err := file.WriteString(template); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := renameNoReplace(temporary, path); err != nil {
		return err
	}
	keep = true
	if err := syncConfigDirectory(parent); err != nil {
		return err
	}
	return nil
}

func configTemplate(parent string) string {
	path := func(name string) string {
		return yamlQuote(filepath.Join(parent, name))
	}
	return fmt.Sprintf(`# GFP v1 strict configuration.
# This safe skeleton cannot validate or serve until every referenced file exists.
version: 1
transport:
  mode: direct-https
  listen_address: "127.0.0.1:3000"
  tls_cert_file: %s
  tls_key_file: %s
  http_access: disabled
database:
  dialect: sqlite
  sqlite_path: %s
storage:
  intake_root: %s
  max_upload_bytes: 1073741824
  # Optional: download_bandwidth_bps: 134217728
  # Optional: max_downloads: 64
  # Optional: max_downloads_per_ip: 4
  # Optional: max_downloads_per_share: 4
security:
  host_policy: allowlist
  allowed_hosts:
    - "files.example.invalid"
  session_hmac_key_file: %s
  token_hmac_key_file: %s
  audit_hmac_key_file: %s
  csrf_hmac_key_file: %s
  share_hmac_key_file: %s
  session_idle_timeout_seconds: 1800
  session_absolute_timeout_seconds: 86400
`,
		path("tls.crt"), path("tls.key"), path("gfp.sqlite"), path("intake"),
		path("session-hmac.key"), path("token-hmac.key"), path("audit-hmac.key"),
		path("csrf-hmac.key"), path("share-hmac.key"),
	)
}

func yamlQuote(value string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`, "\t", `\t`)
	return `"` + replacer.Replace(value) + `"`
}
