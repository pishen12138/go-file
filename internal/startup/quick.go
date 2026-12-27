package startup

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

var quickKeyNames = []string{"session", "token", "audit", "csrf", "share"}

const quickDefaults = `version: 1
listen_address: "0.0.0.0:3000"
max_upload_bytes: 1073741824
allowed_hosts: []
`

func quickWrite(path string, data []byte, mode os.FileMode) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}

func removeQuickSetup(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return startupFailure("remove consumed setup key", err)
	}
	return nil
}

func quickConfig(root string) (Config, error) {
	if !canonicalAbsolutePath(root) || root == "/" || os.Geteuid() == 0 || !quickParent(root) {
		return Config{}, errors.New("quick-http requires a dedicated directory and a non-root user")
	}
	if err := os.Mkdir(root, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return Config{}, err
	}
	if !quickDirectory(root) {
		return Config{}, errors.New("quick-http requires a service-owned 0700 data directory without links or ACLs")
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return Config{}, err
	}
	intake := filepath.Join(root, "intake")
	keys := filepath.Join(root, "secrets")
	configPath := filepath.Join(root, "config.yaml")
	fresh := len(entries) == 0
	// A new Docker named volume inherits the empty intake directory from the image.
	if len(entries) == 1 && entries[0].Name() == "intake" && quickDirectory(intake) {
		children, err := os.ReadDir(intake)
		fresh = err == nil && len(children) == 0
	}
	if fresh {
		if err := os.Mkdir(keys, 0700); err != nil {
			return Config{}, err
		}
		if len(entries) == 0 {
			if err := os.Mkdir(intake, 0700); err != nil {
				return Config{}, err
			}
		}
		for _, name := range append(quickKeyNames, "setup") {
			var raw [32]byte
			if _, err := rand.Read(raw[:]); err != nil {
				return Config{}, err
			}
			encoded := base64.RawURLEncoding.AppendEncode(nil, raw[:])
			eraseBytes(raw[:])
			err := quickWrite(filepath.Join(keys, name+".key"), append(encoded, '\n'), 0400)
			eraseBytes(encoded)
			if err != nil {
				return Config{}, err
			}
		}
		if err := quickWrite(configPath, []byte(quickDefaults), 0600); err != nil {
			return Config{}, err
		}
	}
	return loadQuickConfig(root, fresh)
}

func loadQuickConfig(root string, fresh bool) (Config, error) {
	if os.Geteuid() == 0 || !quickDirectory(root) {
		return Config{}, invalidConfig("quick root")
	}
	db := filepath.Join(root, "gfp.sqlite")
	keys := filepath.Join(root, "secrets")
	intake := filepath.Join(root, "intake")
	configPath := filepath.Join(root, "config.yaml")
	if !fresh && validateSQLitePath(db, false) != nil {
		return Config{}, errors.New("quick-http refused a non-empty directory with a missing or unsafe database; check the volume or restore the full backup")
	}
	if !quickDirectory(keys) || !quickDirectory(intake) {
		return Config{}, invalidConfig("quick directories")
	}
	content, err := quickSettings(configPath)
	if err != nil {
		return Config{}, invalidConfig("quick config.yaml")
	}
	var settings struct {
		Version int      `yaml:"version"`
		Listen  string   `yaml:"listen_address"`
		Maximum int64    `yaml:"max_upload_bytes"`
		Hosts   []string `yaml:"allowed_hosts"`
	}
	var doc yaml.Node
	if yaml.Unmarshal(content, &doc) != nil || validateYAMLDocument(&doc) != nil {
		return Config{}, invalidConfig("quick YAML")
	}
	decoder := yaml.NewDecoder(strings.NewReader(string(content)))
	decoder.KnownFields(true)
	if decoder.Decode(&settings) != nil || decoder.Decode(&doc) != io.EOF || settings.Version != 1 || settings.Hosts == nil {
		return Config{}, invalidConfig("quick settings")
	}
	env := []string{
		"GFP_DATABASE_DIALECT=sqlite", "GFP_SQLITE_PATH=" + db, "GFP_INTAKE_ROOT=" + intake,
		"GFP_TRANSPORT_MODE=direct-http", "GFP_HTTP_ACCESS=full",
		"GFP_INSECURE_HTTP_ACKNOWLEDGEMENT=" + insecureHTTPAcknowledgement,
		"GFP_LISTEN_ADDR=" + settings.Listen, "GFP_MAX_UPLOAD_BYTES=" + strconv.FormatInt(settings.Maximum, 10),
	}
	if len(settings.Hosts) == 0 {
		env = append(env, "GFP_HOST_POLICY=any")
	} else {
		env = append(env, "GFP_HOST_POLICY=allowlist", "GFP_ALLOWED_HOSTS="+strings.Join(settings.Hosts, ","))
	}
	for _, name := range quickKeyNames {
		env = append(env, "GFP_"+strings.ToUpper(name)+"_HMAC_KEY_FILE="+filepath.Join(keys, name+".key"))
	}
	config, err := ParseConfig(nil, env)
	if err != nil {
		return Config{}, err
	}
	config.quickSetupFile = filepath.Join(keys, "setup.key")
	config.quickFresh = fresh
	return config, nil
}
