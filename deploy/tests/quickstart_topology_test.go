package deploytests

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestQuickstartBaseIsSQLiteOnlyAndUnpublished(t *testing.T) {
	model := readYAML(t, "compose.quickstart.yml")
	services := model["services"].(map[string]any)
	if got := keys(services); got != "app,quickstart-init" {
		t.Fatalf("quickstart services = %s", got)
	}
	if got := keys(model["volumes"].(map[string]any)); got != "app_data,app_secrets" {
		t.Fatalf("quickstart volumes = %s", got)
	}
	if _, found := model["networks"]; found {
		t.Fatal("quickstart base defines a network")
	}
	for name, raw := range services {
		service := raw.(map[string]any)
		if _, found := service["ports"]; found {
			t.Errorf("quickstart base service %s publishes ports", name)
		}
	}
	init := services["quickstart-init"].(map[string]any)
	if init["user"] != "0:0" || init["network_mode"] != "none" || init["read_only"] != true {
		t.Fatalf("quickstart initializer isolation = %v", init)
	}
	if got := strings.Join(stringValues(t, init["cap_add"]), ","); got != "CHOWN,DAC_OVERRIDE,FOWNER" {
		t.Fatalf("quickstart initializer capabilities = %s", got)
	}
	app := services["app"].(map[string]any)
	if app["user"] != "65532:65532" || app["read_only"] != true {
		t.Fatalf("quickstart app identity = %v", app)
	}
	appEnvironment := environment(t, app)
	for name, value := range map[string]any{
		"GFP_DATABASE_DIALECT": "sqlite",
		"GFP_SQLITE_PATH":      "/data/sqlite/gfp.sqlite3",
		"GFP_INTAKE_ROOT":      "/data/intake",
	} {
		if appEnvironment[name] != value {
			t.Errorf("quickstart %s = %v", name, appEnvironment[name])
		}
	}
	for _, forbidden := range []string{"GFP_MYSQL_DSN", "GFP_MYSQL_DSN_FILE", "GFP_MYSQL_CA_FILE", "GFP_BOOTSTRAP_SECRET", "GFP_BOOTSTRAP_SECRET_FILE"} {
		if _, found := appEnvironment[forbidden]; found {
			t.Errorf("quickstart app contains %s", forbidden)
		}
	}
	mounts := app["volumes"].([]any)
	if len(mounts) != 2 {
		t.Fatalf("quickstart app mounts = %v", mounts)
	}
	byTarget := make(map[string]map[string]any, len(mounts))
	for _, raw := range mounts {
		mount := raw.(map[string]any)
		byTarget[mount["target"].(string)] = mount
	}
	if byTarget["/data"]["source"] != "app_data" || byTarget["/data"]["read_only"] == true {
		t.Fatalf("quickstart data mount = %v", byTarget["/data"])
	}
	if byTarget["/run/secrets/gfp"]["source"] != "app_secrets" || byTarget["/run/secrets/gfp"]["read_only"] != true {
		t.Fatalf("quickstart secret mount = %v", byTarget["/run/secrets/gfp"])
	}
}

func TestQuickstartSetupIsOfflineAndInteractiveOnly(t *testing.T) {
	contents := readFile(t, filepath.Join(deployRoot(t), "compose.quickstart-setup.yml"))
	for _, required := range []string{
		`command: ["install"]`, `restart: "no"`, "ports: !reset []", "networks: !reset []", "network_mode: none",
	} {
		if !strings.Contains(contents, required) {
			t.Errorf("quickstart setup override is missing %q", required)
		}
	}
	for _, forbidden := range []string{"stdin_open:", "tty:", "GFP_BOOTSTRAP_SECRET"} {
		if strings.Contains(contents, forbidden) {
			t.Errorf("quickstart setup persists interactive or bootstrap state %q", forbidden)
		}
	}
}

func TestQuickstartInitializerAndControllerFailClosed(t *testing.T) {
	root := deployRoot(t)
	initializer := readFile(t, filepath.Join(root, "quickstart-init.sh"))
	for _, required := range []string{
		"/dev/urandom", "bs=32 count=1", "chmod 0400", "chown 65532:65532", "key_count", "cmp -s", ".partial",
		"test ! -e /data/sqlite/gfp.sqlite3", "quickstart volumes are outside the initialization contract",
	} {
		if !strings.Contains(initializer, required) {
			t.Errorf("quickstart initializer is missing %q", required)
		}
	}
	for _, forbidden := range []string{"bootstrap_secret", "echo $", "set -x"} {
		if strings.Contains(initializer, forbidden) {
			t.Errorf("quickstart initializer contains sensitive or legacy behavior %q", forbidden)
		}
	}
	controller := readFile(t, filepath.Join(root, "gfpctl"))
	for _, required := range []string{
		"go-file-platform-quickstart", "compose.quickstart-setup.yml", "setup requires an interactive terminal",
		"compose_setup run --rm --no-deps app", "network_mode", "GFP_BOOTSTRAP_SECRET_FILE", "close_frontend",
		"quickstart startup failed and frontend closure could not be proven", "GFP_TRANSPORT_MODE == direct-dual",
		"GFP_HTTPS_LISTEN_PORT", "GFP_HTTP_LISTEN_PORT", "docker compose", "Docker Compose 5 or newer",
		"compose.frontend-quickstart.yml", "172.30.11.1/32", "lifecycle.lock", ".HostConfig.NetworkMode", "published=$(docker port",
		"startup_armed=1", "cleanup_startup", "quickstart startup did not complete and frontend closure could not be proven",
	} {
		if !strings.Contains(controller, required) {
			t.Errorf("gfpctl is missing %q", required)
		}
	}
	for _, forbidden := range []string{"Backup.sh", "Restore-Retry.sh", "--admin-password", "GFP_BOOTSTRAP_SECRET="} {
		if strings.Contains(controller, forbidden) {
			t.Errorf("gfpctl exposes unsupported or sensitive behavior %q", forbidden)
		}
	}
}

func stringValues(t *testing.T, raw any) []string {
	t.Helper()
	values := raw.([]any)
	result := make([]string, len(values))
	for index, value := range values {
		result[index] = value.(string)
	}
	return result
}
