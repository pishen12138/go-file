package deploytests

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func deployRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(contents)
}

func readYAML(t *testing.T, name string) map[string]any {
	t.Helper()
	var model map[string]any
	if err := yaml.Unmarshal([]byte(readFile(t, filepath.Join(deployRoot(t), name))), &model); err != nil {
		t.Fatal(err)
	}
	return model
}

func keys(values map[string]any) string {
	result := make([]string, 0, len(values))
	for key := range values {
		result = append(result, key)
	}
	sort.Strings(result)
	return strings.Join(result, ",")
}

func environment(t *testing.T, service map[string]any) map[string]any {
	t.Helper()
	value, ok := service["environment"].(map[string]any)
	if !ok {
		t.Fatal("service environment is missing")
	}
	return value
}

func TestBaseComposeIsTransportNeutral(t *testing.T) {
	model := readYAML(t, "compose.yml")
	services := model["services"].(map[string]any)
	if got := keys(services); got != "app,app-data-init,mysql" {
		t.Fatalf("services = %s", got)
	}
	if got := keys(model["networks"].(map[string]any)); got != "database" {
		t.Fatalf("networks = %s", got)
	}
	if got := keys(model["volumes"].(map[string]any)); got != "app_data,mysql_data" {
		t.Fatalf("volumes = %s", got)
	}
	for name, raw := range services {
		if _, found := raw.(map[string]any)["ports"]; found {
			t.Errorf("base service %s publishes ports", name)
		}
	}
	app := services["app"].(map[string]any)
	appEnvironment := environment(t, app)
	for _, name := range []string{
		"GFP_ORIGIN", "GFP_TLS_MODE", "GFP_LISTEN_ADDR", "GFP_HTTP_LISTEN_ADDR", "GFP_HTTPS_LISTEN_ADDR", "GFP_TRANSPORT_MODE", "GFP_HOST_POLICY",
		"GFP_ALLOWED_HOSTS", "GFP_HTTP_ACCESS", "GFP_INSECURE_HTTP_ACKNOWLEDGEMENT", "GFP_TLS_CERT_FILE",
		"GFP_TLS_KEY_FILE", "GFP_TRUSTED_PROXY_CIDRS",
	} {
		if _, found := appEnvironment[name]; found {
			t.Errorf("base app fixes transport variable %s", name)
		}
	}
	if got := keys(app["networks"].(map[string]any)); got != "database" {
		t.Fatalf("app networks = %s", got)
	}
	contents := readFile(t, filepath.Join(deployRoot(t), "compose.yml"))
	for _, forbidden := range []string{"frontend", "proxy", "GFP_ORIGIN", "GFP_TLS_MODE", "172.30.10."} {
		if strings.Contains(contents, forbidden) {
			t.Errorf("base Compose contains transport topology %q", forbidden)
		}
	}
}

func TestTransportOverridesUseCurrentContract(t *testing.T) {
	tests := []struct {
		file         string
		mode         string
		httpAccess   string
		portName     string
		defaultBind  string
		proxyCIDRs   string
		ack          bool
		certificates bool
	}{
		{file: "compose.direct-http.yml", mode: "direct-http", httpAccess: "full", portName: "http", defaultBind: "0.0.0.0", ack: true},
		{file: "compose.direct-https.yml", mode: "direct-https", httpAccess: "disabled", portName: "https", defaultBind: "0.0.0.0", certificates: true},
		{file: "compose.trusted-proxy.yml", mode: "trusted-proxy", httpAccess: "disabled", portName: "proxy-backend", defaultBind: "127.0.0.1", proxyCIDRs: "${GFP_TRUSTED_PROXY_CIDRS:?set the exact fixed frontend gateway /32 trusted to overwrite forwarding headers}"},
	}
	for _, test := range tests {
		t.Run(test.file, func(t *testing.T) {
			model := readYAML(t, test.file)
			app := model["services"].(map[string]any)["app"].(map[string]any)
			appEnvironment := environment(t, app)
			if appEnvironment["GFP_LISTEN_ADDR"] != "${GFP_LISTEN_ADDR:-0.0.0.0:3000}" ||
				appEnvironment["GFP_HOST_POLICY"] != "any" || appEnvironment["GFP_TRANSPORT_MODE"] != test.mode ||
				appEnvironment["GFP_HTTP_ACCESS"] != test.httpAccess {
				t.Fatalf("transport environment = %v", appEnvironment)
			}
			for _, legacy := range []string{"GFP_ORIGIN", "GFP_TLS_MODE", "GFP_ALLOWED_HOSTS"} {
				if _, found := appEnvironment[legacy]; found {
					t.Errorf("transport override injects %s", legacy)
				}
			}
			ports := app["ports"].([]any)
			if len(ports) != 1 {
				t.Fatalf("ports = %v", ports)
			}
			port := ports[0].(map[string]any)
			if port["name"] != test.portName || port["target"] != 3000 || port["published"] != "${GFP_LISTEN_PORT:-3000}" ||
				port["host_ip"] != "${GFP_LISTEN_BIND:-"+test.defaultBind+"}" {
				t.Fatalf("published port = %v", port)
			}
			if got := keys(app["networks"].(map[string]any)); got != "frontend" {
				t.Fatalf("override app networks = %s", got)
			}
			if test.proxyCIDRs == "" {
				if _, found := appEnvironment["GFP_TRUSTED_PROXY_CIDRS"]; found {
					t.Fatal("direct mode sets trusted proxies")
				}
			} else if appEnvironment["GFP_TRUSTED_PROXY_CIDRS"] != test.proxyCIDRs {
				t.Fatalf("trusted proxies = %v", appEnvironment["GFP_TRUSTED_PROXY_CIDRS"])
			}
			_, hasAck := appEnvironment["GFP_INSECURE_HTTP_ACKNOWLEDGEMENT"]
			if hasAck != test.ack {
				t.Fatalf("HTTP acknowledgement present = %v", hasAck)
			}
			_, hasVolumes := app["volumes"]
			if hasVolumes != test.certificates {
				t.Fatalf("certificate mounts present = %v", hasVolumes)
			}
		})
	}
}

func TestDirectDualOverrideUsesTwoIsolatedEndpoints(t *testing.T) {
	model := readYAML(t, "compose.direct-dual.yml")
	app := model["services"].(map[string]any)["app"].(map[string]any)
	appEnvironment := environment(t, app)
	for name, value := range map[string]any{
		"GFP_HTTP_LISTEN_ADDR":  "${GFP_HTTP_LISTEN_ADDR:-0.0.0.0:3000}",
		"GFP_HTTPS_LISTEN_ADDR": "${GFP_HTTPS_LISTEN_ADDR:-0.0.0.0:3443}",
		"GFP_TRANSPORT_MODE":    "direct-dual",
		"GFP_HOST_POLICY":       "any",
		"GFP_HTTP_ACCESS":       "full",
		"GFP_TLS_CERT_FILE":     "/run/transport/tls.crt",
		"GFP_TLS_KEY_FILE":      "/run/transport/tls.key",
	} {
		if appEnvironment[name] != value {
			t.Errorf("%s = %v", name, appEnvironment[name])
		}
	}
	for _, forbidden := range []string{"GFP_LISTEN_ADDR", "GFP_TRUSTED_PROXY_CIDRS", "GFP_ORIGIN", "GFP_TLS_MODE"} {
		if _, found := appEnvironment[forbidden]; found {
			t.Errorf("direct-dual injects %s", forbidden)
		}
	}
	if appEnvironment["GFP_INSECURE_HTTP_ACKNOWLEDGEMENT"] != "${GFP_INSECURE_HTTP_ACKNOWLEDGEMENT:?set exact insecure HTTP acknowledgement}" {
		t.Fatal("direct-dual does not require the exact HTTP acknowledgement")
	}
	ports := app["ports"].([]any)
	if len(ports) != 2 {
		t.Fatalf("direct-dual ports = %v", ports)
	}
	wantPorts := map[string]map[string]any{
		"https": {"target": 3443, "published": "${GFP_HTTPS_LISTEN_PORT:-3443}", "host_ip": "${GFP_HTTPS_LISTEN_BIND:-0.0.0.0}"},
		"http":  {"target": 3000, "published": "${GFP_HTTP_LISTEN_PORT:-3000}", "host_ip": "${GFP_HTTP_LISTEN_BIND:-0.0.0.0}"},
	}
	seenPorts := make(map[string]bool, len(wantPorts))
	for _, raw := range ports {
		port := raw.(map[string]any)
		name := port["name"].(string)
		want, found := wantPorts[name]
		if !found || port["target"] != want["target"] || port["published"] != want["published"] ||
			port["host_ip"] != want["host_ip"] || port["protocol"] != "tcp" {
			t.Errorf("unexpected direct-dual port: %v", port)
		}
		if seenPorts[name] {
			t.Errorf("duplicate direct-dual port name: %s", name)
		}
		seenPorts[name] = true
	}
	if len(seenPorts) != len(wantPorts) {
		t.Fatalf("direct-dual port names = %v", seenPorts)
	}
	volumes := app["volumes"].([]any)
	if len(volumes) != 2 {
		t.Fatalf("direct-dual TLS mounts = %v", volumes)
	}
	wantMounts := map[string]string{
		"/run/transport/tls.crt": "${GFP_TLS_CERT_FILE:?set GFP_TLS_CERT_FILE to an administrator-provided certificate}",
		"/run/transport/tls.key": "${GFP_TLS_KEY_FILE:?set GFP_TLS_KEY_FILE to an administrator-provided private key}",
	}
	seenMounts := make(map[string]bool, len(wantMounts))
	for _, raw := range volumes {
		volume := raw.(map[string]any)
		target := volume["target"].(string)
		if volume["type"] != "bind" || volume["source"] != wantMounts[target] || volume["read_only"] != true || seenMounts[target] {
			t.Errorf("unexpected direct-dual TLS mount: %v", volume)
		}
		seenMounts[target] = true
	}
	if len(seenMounts) != len(wantMounts) {
		t.Fatalf("direct-dual TLS mount targets = %v", seenMounts)
	}
	if got := keys(app["networks"].(map[string]any)); got != "frontend" {
		t.Fatalf("direct-dual app networks = %s", got)
	}
}

func TestConditionalHostAndHTTPOverrides(t *testing.T) {
	host := environment(t, readYAML(t, "compose.host-allowlist.yml")["services"].(map[string]any)["app"].(map[string]any))
	if keys(host) != "GFP_ALLOWED_HOSTS,GFP_HOST_POLICY" || host["GFP_HOST_POLICY"] != "allowlist" {
		t.Fatalf("allowlist environment = %v", host)
	}
	http := environment(t, readYAML(t, "compose.http-full.yml")["services"].(map[string]any)["app"].(map[string]any))
	if keys(http) != "GFP_HTTP_ACCESS,GFP_INSECURE_HTTP_ACKNOWLEDGEMENT" || http["GFP_HTTP_ACCESS"] != "full" {
		t.Fatalf("HTTP-full environment = %v", http)
	}
	composeLocal := readFile(t, filepath.Join(deployRoot(t), "scripts", "Compose-Local.sh"))
	for _, required := range []string{
		"GFP_ALLOWED_HOSTS must be absent when GFP_HOST_POLICY=any",
		"GFP_PROBE_HOST must be included in GFP_ALLOWED_HOSTS",
		"GFP_ALLOWED_HOSTS contains an empty authority",
		"GFP_PROBE_HOST is not canonical for the internal HTTP probe",
		"compose.host-allowlist.yml",
		"compose.http-full.yml",
		"compose.direct-dual.yml",
		"must be absent in direct-dual mode",
		"I ACCEPT INSECURE HTTP",
	} {
		if !strings.Contains(composeLocal, required) {
			t.Errorf("Compose wrapper is missing %q", required)
		}
	}
	if strings.Contains(composeLocal, "NO-GO: direct-http") {
		t.Fatal("Compose wrapper still blocks direct HTTP")
	}
	for _, required := range []string{
		"Compose command is not accepted by the managed deployment controller",
		"Compose volume deletion flags are not accepted by Compose-Local.sh",
		"config|pull|up|stop|down|ps|logs", "Compose up argument is not accepted",
		"assert_running_app_if_present", "expected_app_config_hash", "cleanup_operation",
		"actual app container differs from the rendered transport contract",
		"Compose stop argument is not accepted", "Compose down argument is not accepted",
		"Assert-Managed-Networks.sh", "managed lifecycle command completed but frontend closure could not be proven",
		"managed network validation failed before the Compose operation",
		`frontend_attachment = app["networks"].get("frontend") or {}`,
		`isinstance(frontend_attachment, dict) and "ipv4_address" not in frontend_attachment`,
	} {
		if !strings.Contains(composeLocal, required) {
			t.Errorf("Compose wrapper command boundary is missing %q", required)
		}
	}
}

func TestFrontendNetworksAndProxyTrustAreFixed(t *testing.T) {
	tests := []struct {
		file    string
		subnet  string
		gateway string
	}{
		{file: "compose.frontend-managed.yml", subnet: "172.30.10.0/28", gateway: "172.30.10.1"},
		{file: "compose.frontend-quickstart.yml", subnet: "172.30.11.0/28", gateway: "172.30.11.1"},
	}
	for _, test := range tests {
		model := readYAML(t, test.file)
		frontend := model["networks"].(map[string]any)["frontend"].(map[string]any)
		if frontend["driver"] != "bridge" {
			t.Errorf("%s frontend driver = %v", test.file, frontend["driver"])
		}
		config := frontend["ipam"].(map[string]any)["config"].([]any)
		if len(config) != 1 {
			t.Fatalf("%s frontend IPAM = %v", test.file, config)
		}
		entry := config[0].(map[string]any)
		if entry["subnet"] != test.subnet || entry["gateway"] != test.gateway {
			t.Errorf("%s frontend IPAM = %v", test.file, entry)
		}
	}

	root := deployRoot(t)
	for name, required := range map[string]string{
		"scripts/Compose-Local.sh":     "172.30.10.1/32",
		"scripts/Invoke-Bootstrap.ps1": "172.30.10.1/32",
		"scripts/Backup.sh":            "172.30.10.1/32",
		"scripts/Verify-BackupSet.sh":  "172.30.10.1/32",
		"gfpctl":                       "172.30.11.1/32",
	} {
		contents := readFile(t, filepath.Join(root, filepath.FromSlash(name)))
		if !strings.Contains(contents, required) || !strings.Contains(contents, "compose.frontend-") {
			t.Errorf("%s does not bind proxy trust to its fixed frontend", name)
		}
		if !strings.Contains(contents, "must bind exactly to 127.0.0.1") {
			t.Errorf("%s does not require a loopback-only proxy backend", name)
		}
	}
	managedNetworks := readFile(t, filepath.Join(root, "scripts", "Assert-Managed-Networks.sh"))
	for _, required := range []string{
		"172.30.20.0/28", "172.30.20.1", `network.get("Internal") is contract["internal"]`,
		"com.docker.compose.project", "go-file-platform_database", "go-file-platform_frontend",
		`set(attached) != expected`, "172.30.20.2", "172.30.20.3", "managed_network_contract=PASS",
		"docker ps --no-trunc -aq", "configured_members", "running_configured",
	} {
		if !strings.Contains(managedNetworks, required) {
			t.Errorf("managed network verifier is missing %q", required)
		}
	}
}

func TestRestoreOverrideIsUnpublishedAndUsesCurrentParserContract(t *testing.T) {
	contents := readFile(t, filepath.Join(deployRoot(t), "compose.restore.yml"))
	for _, required := range []string{
		"app-data-init:\n    ports: !reset []",
		"mysql:\n    ports: !reset []",
		"profiles: [operator-restore]",
		"ports: !reset []",
		"networks: !override\n      database:",
		"GFP_HOST_POLICY: any",
		"GFP_TRANSPORT_MODE: direct-http",
		"GFP_HTTP_ACCESS: full",
		"GFP_INSECURE_HTTP_ACKNOWLEDGEMENT: I ACCEPT INSECURE HTTP",
	} {
		if !strings.Contains(contents, required) {
			t.Errorf("restore override is missing %q", required)
		}
	}
	for _, forbidden := range []string{"frontend:", "GFP_ORIGIN", "GFP_TLS_MODE"} {
		if strings.Contains(contents, forbidden) {
			t.Errorf("restore override contains %q", forbidden)
		}
	}
}

func TestReadinessAndBootstrapProbeContract(t *testing.T) {
	root := deployRoot(t)
	wait := readFile(t, filepath.Join(root, "scripts", "Wait-AppReady.sh"))
	for _, required := range []string{
		"GFP_PROBE_HOST",
		"Validate-Authority.py",
		`--connect-to "$connect_host:$url_port:$probe_target:$port"`,
		`"$scheme://$authority/readyz"`,
		"trusted-proxy) scheme=https",
		"direct-dual) scheme=https",
		"GFP_HTTPS_LISTEN_PORT",
		"selected readiness transport",
	} {
		if !strings.Contains(wait, required) {
			t.Errorf("readiness helper is missing %q", required)
		}
	}
	for _, forbidden := range []string{"X-Forwarded-Proto", "X-Forwarded-For", "Forwarded:"} {
		if strings.Contains(wait, forbidden) {
			t.Errorf("readiness helper forges or uses legacy metadata %q", forbidden)
		}
	}
	bootstrap := readFile(t, filepath.Join(root, "scripts", "Invoke-Bootstrap.ps1"))
	for _, required := range []string{
		"GFP_PROBE_HOST",
		"GFP_PROBE_CA_FILE",
		"$bootstrapOrigin = \"${bootstrapScheme}://${probeAuthority}\"",
		"$transportMode -ne 'trusted-proxy'",
		"'direct-dual'",
		"$probeScheme = 'https'",
		"$bootstrapScheme = 'https'",
		"GFP_HTTPS_LISTEN_PORT",
		"Origin: $bootstrapOrigin",
		"return (Get-CurlStatusWithInput $Prefix $Arguments '')",
		"Get-CurlStatusWithInput",
		"'--data-binary', '@-'",
	} {
		if !strings.Contains(bootstrap, required) {
			t.Errorf("bootstrap is missing %q", required)
		}
	}
	for _, forbidden := range []string{"X-Forwarded-Proto", "X-Forwarded-For", ".gfp-bootstrap-payload", "WriteAllText($payloadPath", "@$payloadPath"} {
		if strings.Contains(bootstrap, forbidden) {
			t.Errorf("bootstrap contains forged or legacy metadata %q", forbidden)
		}
	}
}

func TestAuthorityValidatorMatchesCanonicalBoundary(t *testing.T) {
	validator := filepath.Join(deployRoot(t), "scripts", "Validate-Authority.py")
	var python []string
	for _, candidate := range [][]string{{"python3"}, {"python"}, {"py", "-3"}} {
		path, err := exec.LookPath(candidate[0])
		if err != nil {
			continue
		}
		command := append([]string{path}, candidate[1:]...)
		if exec.Command(command[0], append(command[1:], "--version")...).Run() == nil {
			python = command
			break
		}
	}
	if len(python) == 0 {
		t.Skip("Python is unavailable")
	}
	for _, test := range []struct {
		scheme    string
		authority string
		valid     bool
	}{
		{scheme: "https", authority: "files.example.invalid", valid: true},
		{scheme: "http", authority: "files.example.invalid:3000", valid: true},
		{scheme: "none", authority: "127.0.0.1:3000", valid: true},
		{scheme: "https", authority: "[2001:db8::1]:8443", valid: true},
		{scheme: "https", authority: "[fe80::1%eth0]", valid: false},
		{scheme: "https", authority: "FILES.example.invalid", valid: false},
		{scheme: "https", authority: "files.example.invalid:443", valid: false},
		{scheme: "http", authority: "files.example.invalid:80", valid: false},
		{scheme: "https", authority: "1.2.3", valid: false},
		{scheme: "https", authority: "files.example.invalid/path", valid: false},
	} {
		arguments := append(append([]string{}, python[1:]...), validator, test.scheme, test.authority)
		err := exec.Command(python[0], arguments...).Run()
		if (err == nil) != test.valid {
			t.Errorf("Validate-Authority.py %q %q error = %v, valid = %v", test.scheme, test.authority, err, test.valid)
		}
	}
}

func TestBackupSchemaV6TransportPolicyFieldsMatch(t *testing.T) {
	root := deployRoot(t)
	backup := readFile(t, filepath.Join(root, "scripts", "Backup.sh"))
	verify := readFile(t, filepath.Join(root, "scripts", "Verify-BackupSet.sh"))
	for _, required := range []string{
		"manifest_version=6",
		"transport_mode=%s",
		"transport_host_policy=%s",
		"transport_allowed_hosts=%s",
		"transport_http_access=%s",
		"transport_http_acknowledged=%s",
		"transport_probe_host=%s",
		"transport_endpoint_count=%s",
		"transport_primary_kind=%s",
		"transport_primary_listen_addr=%s",
		"transport_primary_publish_bind=%s",
		"transport_primary_publish_port=%s",
		"transport_secondary_kind=%s",
		"transport_secondary_listen_addr=%s",
		"transport_secondary_publish_bind=%s",
		"transport_secondary_publish_port=%s",
		"transport_readiness_kind=%s",
		"transport_http_listener_restore_policy=%s",
		"transport_trusted_proxy_cidrs=%s",
		"edge_identity=external-unmanaged",
	} {
		if !strings.Contains(backup, required) {
			t.Errorf("backup schema is missing %q", required)
		}
	}
	for _, required := range []string{"DOCKER_HOST and DOCKER_CONTEXT must be unset", "unix:///var/run/docker.sock", "Docker Compose 5 or newer is required"} {
		if !strings.Contains(verify, required) {
			t.Errorf("backup verifier local Docker contract is missing %q", required)
		}
	}
	for _, required := range []string{
		"transport_host_policy", "transport_allowed_hosts", "transport_http_access",
		"transport_http_acknowledged", "transport_probe_host", "transport_endpoint_count",
		"transport_primary_kind", "transport_secondary_kind", "transport_readiness_kind",
		"transport_http_listener_restore_policy", "direct-dual)", "force-disabled",
		"installed $spec image ID differs from backup",
	} {
		if !strings.Contains(verify, required) {
			t.Errorf("backup verifier is missing %q", required)
		}
	}
	for _, script := range []string{"Backup.sh", "Verify-BackupSet.sh", "Restore-Acceptance.sh", "Restore-Publish.sh"} {
		if !strings.Contains(readFile(t, filepath.Join(root, "scripts", script)), "NO-GO:") {
			t.Errorf("%s does not preserve the production backup NO-GO", script)
		}
	}
}

func TestBackupManifestProducerAndVerifierKeysMatch(t *testing.T) {
	root := deployRoot(t)
	backup := readFile(t, filepath.Join(root, "scripts", "Backup.sh"))
	start := strings.Index(backup, "    printf 'manifest_version=6\\n'")
	end := strings.Index(backup, `} > "$partial/images.txt"`)
	if start < 0 || end <= start {
		t.Fatal("could not identify schema-v6 producer block")
	}
	producer := make([]string, 0, 37)
	for _, line := range strings.Split(backup[start:end], "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "printf '") {
			continue
		}
		key := strings.TrimPrefix(line, "printf '")
		if separator := strings.IndexByte(key, '='); separator >= 0 {
			producer = append(producer, key[:separator])
		}
	}
	sort.Strings(producer)
	verify := readFile(t, filepath.Join(root, "scripts", "Verify-BackupSet.sh"))
	startMarker := "expected_manifest_keys='"
	expectedStart := strings.Index(verify, startMarker)
	expectedEnd := strings.Index(verify, "'\nactual_manifest_keys=")
	if expectedStart < 0 || expectedEnd <= expectedStart {
		t.Fatal("could not identify schema-v6 verifier key set")
	}
	expected := strings.Split(verify[expectedStart+len(startMarker):expectedEnd], "\n")
	sort.Strings(expected)
	if got, want := strings.Join(producer, "\n"), strings.Join(expected, "\n"); got != want || len(producer) != 37 {
		t.Fatalf("schema-v6 producer and verifier keys differ:\nproducer:\n%s\nverifier:\n%s", got, want)
	}
}

func TestGuardedReferenceBackupIsTwoPassAndNeverProductionCapable(t *testing.T) {
	backup := readFile(t, filepath.Join(deployRoot(t), "scripts", "Backup.sh"))
	for _, required := range []string{
		"--reference-test", "GFP_ALLOW_REFERENCE_BACKUP_TEST_ONLY", "reference measure-application", "reference seal-application",
		"reference reconcile-commit", "reference_mysql_sql", "reference_app_data", "reference_secrets", "reference_mysql_tls",
		"reference_deploy_config", "reference_environment", "reference_images", "reference_bind_files",
		"--skip-comments --order-by-primary", "--sort=name", "delete=atime,delete=ctime", "setpriv --reuid=", "--log-driver none",
		"gfp-backup-reference", "reference_uid_is_active", "reference validate-backend", "reference_verify_source_closure",
		"reference_remove_helper_container", "reference_cleanup_failed",
		"reference_database_cleanup_failed", "reference_reconcile_pid", "reference_database_lock_is_released",
		"setsid --wait", "set +m", "process_group ==", "reference_producer_group", "reference_stop_process_group",
		"reference_create_app_data_container", "docker start --attach", "--skip-reconnect", "CONNECTION_ID()",
		"FLUSH TABLES WITH READ LOCK", "reference_database_lock_is_held", "UNLOCK TABLES",
		"production_capable=false", "off_host=false", "production_gate=NO_GO",
	} {
		if !strings.Contains(backup, required) {
			t.Errorf("guarded reference backup is missing %q", required)
		}
	}
	measurement := strings.Index(backup, "reference_run_pass measure reference measure-application")
	seal := strings.Index(backup, "reference_run_pass seal reference seal-application")
	reconcile := strings.Index(backup, "\n    reference_reconcile\n")
	if measurement < 0 {
		t.Fatal("reference measurement marker is missing")
	}
	restart := strings.Index(backup[measurement:], `docker start "$app_container"`)
	if measurement < 0 || seal <= measurement || reconcile <= seal || restart < 0 || measurement+restart <= reconcile {
		t.Fatal("reference measurement, seal, reconciliation, and app restart order is not closed")
	}
	for _, forbidden := range []string{
		`GFP_ALLOW_REFERENCE_BACKUP_TEST_ONLY=$(environment_value`, `reference_run_pass seal reference seal-application <`,
	} {
		if strings.Contains(backup, forbidden) {
			t.Errorf("reference backup contains forbidden plaintext or deployment-environment path %q", forbidden)
		}
	}
}

func TestBackupBindKeyIsAssignedAfterArguments(t *testing.T) {
	backup := readFile(t, filepath.Join(deployRoot(t), "scripts", "Backup.sh"))
	declaration := "local service=$1 container=$2 source=$3 destination=$4 capture=${5:-1} key actual"
	assignment := "key=$service:$destination"
	declarationAt := strings.Index(backup, declaration)
	assignmentAt := strings.Index(backup, assignment)
	if declarationAt < 0 || assignmentAt < 0 || assignmentAt < declarationAt+len(declaration) {
		t.Fatal("backup bind key must be assigned after its local arguments under set -u")
	}
}

func TestBackupNormalizesNetworkMemberOutput(t *testing.T) {
	backup := readFile(t, filepath.Join(deployRoot(t), "scripts", "Backup.sh"))
	for _, name := range []string{"go-file-platform_database", "go-file-platform_frontend"} {
		required := "' " + name + " | sed '/^$/d' | sort)"
		if !strings.Contains(backup, required) {
			t.Errorf("backup does not remove Docker template separator lines for %s", name)
		}
	}
}

func TestRestoreAndCleanupFailClosedContracts(t *testing.T) {
	root := deployRoot(t)
	restore := readFile(t, filepath.Join(root, "scripts", "Restore-Retry.sh"))
	firstVerify := strings.Index(restore, `bash "$control_dir/scripts/Verify-BackupSet.sh"`)
	firstPathUse := strings.Index(restore, "MYSQL_TLS_DIR=$(environment_value MYSQL_TLS_DIR)")
	if firstVerify < 0 || firstPathUse < 0 || firstVerify > firstPathUse {
		t.Fatal("restore trusts an environment-derived operator path before backup verification")
	}
	for _, required := range []string{
		"network_members_if_exists", "frontend_members=$(network_members_if_exists", "assert_lock_file", "$links == 1",
		"run Restore-Retry.sh from a separate trusted control deployment", "Assert-Frontend-Network.sh",
	} {
		if !strings.Contains(restore, required) {
			t.Errorf("restore fail-closed contract is missing %q", required)
		}
	}
	for _, forbidden := range []string{
		"network inspect --format '{{range $id, $_ := .Containers}}{{println $id}}{{end}}' go-file-platform_database 2>/dev/null || true",
		`bash "$DEPLOY_TARGET/scripts/Verify-BackupSet.sh"`, `bash "$DEPLOY_TARGET/scripts/Restore-CloseFrontends.sh"`,
	} {
		if strings.Contains(restore, forbidden) {
			t.Errorf("restore contains fail-open network handling %q", forbidden)
		}
	}
	verify := readFile(t, filepath.Join(root, "scripts", "Verify-BackupSet.sh"))
	treeCheck := strings.Index(verify, `assert_exact_archive_tree "$DEPLOY_TARGET"`)
	environmentValidation := strings.Index(verify, `Validate-Environment-Names.py" "$ENV_FILE"`)
	if treeCheck < 0 || environmentValidation < 0 || treeCheck > environmentValidation {
		t.Fatal("backup verifier consumes target configuration before authenticating the complete target tree")
	}
	for _, forbidden := range []string{`python3 "$DEPLOY_TARGET/scripts/`, `bash "$DEPLOY_TARGET/scripts/`} {
		if strings.Contains(verify, forbidden) {
			t.Errorf("backup verifier executes target code: %q", forbidden)
		}
	}
	for _, required := range []string{
		"separate trusted control deployment", "Validate-Operator-Assets.py", "Verify-MySQL-PKI.sh",
		"Verify-Direct-TLS.sh", "Portable-Compose-Hashes.py", "assert_trusted_code_file",
	} {
		if !strings.Contains(verify, required) {
			t.Errorf("backup verifier safety contract is missing %q", required)
		}
	}
	bootstrap := readFile(t, filepath.Join(root, "scripts", "Invoke-Bootstrap.ps1"))
	backup := readFile(t, filepath.Join(root, "scripts", "Backup.sh"))
	closeFrontends := readFile(t, filepath.Join(root, "scripts", "Restore-CloseFrontends.sh"))
	trapAt := strings.Index(backup, "trap cleanup EXIT")
	mainReadinessAt := strings.Index(backup, "trap 'exit 143' TERM\n\nbash \"$deploy_dir/scripts/Wait-AppReady.sh\"")
	if trapAt < 0 || mainReadinessAt < 0 || trapAt > mainReadinessAt {
		t.Fatal("backup does not arm fail-closed cleanup before live deployment validation")
	}
	for value, required := range map[string]string{
		bootstrap:      "CRITICAL: bootstrap failed and unpublished frontend closure could not be proven.",
		backup:         "CRITICAL: backup cleanup failed and unpublished frontend closure could not be proven",
		closeFrontends: "frontend_names=$(docker network ls",
	} {
		if !strings.Contains(value, required) {
			t.Errorf("failure cleanup contract is missing %q", required)
		}
	}
	for _, required := range []string{"$mountInspectStatus = $LASTEXITCODE", "$settingsInspectStatus = $LASTEXITCODE", "$mountInspectStatus -ne 0", "$settingsInspectStatus -ne 0"} {
		if !strings.Contains(bootstrap, required) {
			t.Errorf("bootstrap native status contract is missing %q", required)
		}
	}
	for _, name := range []string{"Restore-Acceptance.sh", "Restore-Publish.sh"} {
		contents := readFile(t, filepath.Join(root, "scripts", name))
		verifyAt := strings.Index(contents, "Verify-BackupSet.sh")
		closeAt := strings.Index(contents, "Restore-CloseFrontends.sh")
		if verifyAt < 0 || closeAt < 0 || verifyAt > closeAt {
			t.Errorf("%s mutates frontend state before backup verification", name)
		}
	}
}

func TestDeploymentPythonInvocationsAreIsolated(t *testing.T) {
	root := deployRoot(t)
	for _, name := range []string{
		"gfpctl", "scripts/Assert-Frontend-Network.sh", "scripts/Backup.sh", "scripts/Compose-Local.sh",
		"scripts/Assert-Managed-Networks.sh", "scripts/Restore-Retry.sh", "scripts/Verify-BackupSet.sh", "scripts/Wait-AppReady.sh",
	} {
		contents := readFile(t, filepath.Join(root, filepath.FromSlash(name)))
		for lineNumber, line := range strings.Split(contents, "\n") {
			if strings.Contains(line, "python3 ") && !strings.Contains(line, "python3 -I ") && !strings.Contains(line, "for utility ") {
				t.Errorf("%s:%d invokes Python without isolated mode: %s", name, lineNumber+1, strings.TrimSpace(line))
			}
		}
	}
	powerShell := readFile(t, filepath.Join(root, "scripts", "Invoke-Bootstrap.ps1"))
	for _, forbidden := range []string{`Invoke-Native $python @((`, `& $python '-c'`, `& $python $authorityValidator`} {
		if strings.Contains(powerShell, forbidden) {
			t.Errorf("bootstrap invokes Python without isolated mode: %q", forbidden)
		}
	}
	if strings.Count(powerShell, "'-I'") < 7 {
		t.Fatal("bootstrap does not isolate every Python validation invocation")
	}
}

func TestNoActiveLegacyTransportOrEdgeLifecycle(t *testing.T) {
	root := deployRoot(t)
	for _, name := range []string{
		"Caddyfile", "nginx", "scripts/Install-NginxSite.sh", "scripts/Nginx-Control.sh",
		"scripts/Nginx-Fault-Injection.sh", "scripts/Provision-NginxTLS.ps1", "scripts/Renew-NginxLeaf.sh",
		"scripts/Prepare-Restore-NginxTLS.sh", "compose.trusted-proxy-host.yml",
	} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(name))); !os.IsNotExist(err) {
			t.Errorf("retired deployment path remains: %s", name)
		}
	}
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		relative, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		if info.IsDir() {
			if relative == "examples" || relative == "tests" {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Base(path) == "README.md" {
			return nil
		}
		switch filepath.Ext(path) {
		case ".sh", ".ps1", ".py", ".yml", ".yaml", ".example", ".conf":
		default:
			return nil
		}
		contents := readFile(t, path)
		for _, forbidden := range []string{"NGINX_", "CADDY_", "trusted-proxy-host"} {
			if strings.Contains(contents, forbidden) {
				t.Errorf("active deployment contains retired contract %q in %s", forbidden, relative)
			}
		}
		if (strings.Contains(contents, "GFP_ORIGIN") || strings.Contains(contents, "GFP_TLS_MODE")) &&
			!strings.Contains(contents, "rejected legacy variables") {
			t.Errorf("active deployment uses rather than rejects legacy transport variables in %s", relative)
		}
		lower := strings.ToLower(contents)
		for _, lifecycle := range []string{
			"systemctl reload nginx", "systemctl restart nginx", "systemctl stop nginx", "nginx -t",
			"systemctl reload caddy", "systemctl restart caddy", "systemctl stop caddy", "caddy reload",
		} {
			if strings.Contains(lower, lifecycle) {
				t.Errorf("active deployment manages edge lifecycle in %s", relative)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCloseFrontendsAndProxyExamplesRemainNeutral(t *testing.T) {
	root := deployRoot(t)
	close := readFile(t, filepath.Join(root, "scripts", "Restore-CloseFrontends.sh"))
	for _, required := range []string{"com.docker.compose.service=app", `.HostConfig.PortBindings`, `.HostConfig.NetworkMode`, "container:*", "published=$(docker port", "go-file-platform_frontend", "frontend_network_members=none"} {
		if !strings.Contains(close, required) {
			t.Errorf("frontend closure is missing %q", required)
		}
	}
	for _, forbidden := range []string{"systemctl", "compose down", "network rm", "volume rm"} {
		if strings.Contains(close, forbidden) {
			t.Errorf("frontend closure touches shared or data services: %q", forbidden)
		}
	}
	nginx := readFile(t, filepath.Join(root, "examples", "proxy", "nginx.conf"))
	caddy := readFile(t, filepath.Join(root, "examples", "proxy", "Caddyfile"))
	for _, required := range []string{"does not install or reload it", "location ^~ /s/", "access_log off", "proxy_set_header X-Forwarded-Proto https"} {
		if !strings.Contains(nginx, required) {
			t.Errorf("Nginx example is missing %q", required)
		}
	}
	for _, required := range []string{"does not install or reload it", "@share path /s/*", "log_skip @share", "header_up X-Forwarded-Proto https"} {
		if !strings.Contains(caddy, required) {
			t.Errorf("Caddy example is missing %q", required)
		}
	}
}

func TestHostCheckerIsProductionStrictWithExplicitDevBypass(t *testing.T) {
	root := deployRoot(t)
	checker := readFile(t, filepath.Join(root, "scripts", "Check-Deployment-Host.sh"))
	for _, contents := range []string{
		readFile(t, filepath.Join(root, "scripts", "Compose-Local.sh")),
		readFile(t, filepath.Join(root, "scripts", "With-Deployment-Locks.sh")),
	} {
		if !strings.Contains(contents, "--require-supported") || !strings.Contains(contents, "GFP_DEV_ALLOW_UNSUPPORTED_HOST") || !strings.Contains(contents, "--dev-bypass") {
			t.Fatal("production host checking or explicit development bypass is missing")
		}
	}
	if !strings.Contains(checker, "local mode=require-supported") || !strings.Contains(checker, "DEV_HOST_BYPASS active=true") {
		t.Fatal("host checker does not default to require-supported with an auditable bypass")
	}
}

func TestPowerShellNativeResolutionSelectsOneApplication(t *testing.T) {
	root := deployRoot(t)
	bootstrap := readFile(t, filepath.Join(root, "scripts", "Invoke-Bootstrap.ps1"))
	renewal := readFile(t, filepath.Join(root, "scripts", "Renew-MySQLServerCertificate.ps1"))
	provision := readFile(t, filepath.Join(root, "scripts", "Provision-OperatorAssets.ps1"))
	for _, required := range []string{"Assert-NoLinkComponents '/run/docker.sock'", "unix:///run/docker.sock"} {
		if !strings.Contains(bootstrap, required) {
			t.Errorf("bootstrap canonical Docker socket contract is missing %q", required)
		}
	}
	if strings.Contains(bootstrap, "Assert-NoLinkComponents '/var/run/docker.sock'") {
		t.Fatal("bootstrap rejects Debian's standard /var/run parent link")
	}
	for name, contents := range map[string]string{"bootstrap": bootstrap, "renewal": renewal, "provision": provision} {
		for _, required := range []string{"function Get-NativeApplication", "@(Get-Command $Name", "return [string]$commands[0].Source"} {
			if !strings.Contains(contents, required) {
				t.Errorf("%s native application resolution is missing %q", name, required)
			}
		}
		if strings.Contains(contents, ").Source\n") {
			t.Errorf("%s directly unwraps a potentially non-scalar Get-Command result", name)
		}
	}
}
