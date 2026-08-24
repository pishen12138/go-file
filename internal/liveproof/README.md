# Oracle MySQL 8.4 live proof

The live test is excluded unless the `mysql84integration` build tag is set. From the repository root, the developer command is:

```text
go test -tags=mysql84integration ./internal/liveproof -run '^TestOracleMySQL84M1$'
```

The test reads `GFP_MYSQL_DSN_FILE`, `GFP_MYSQL_CA_FILE`, `GFP_MYSQL_CONTAINER_ID`, `GFP_MYSQL_EXPECTED_IMAGE_DIGEST`, and `GFP_MYSQL_EXPECTED_PARTIAL_REVOKES`. It never logs their values. `GFP_MYSQL_DSN` must be unset. The DSN file must use an absolute canonical non-link path, be a root-owned mode `0400` regular file without additional hard links, and have only root-owned ancestor directories that are not writable by group or other. `GFP_MYSQL_EXPECTED_PARTIAL_REVOKES` must be exactly `0` or `1`, and the live server value must match it. `GFP_MYSQL_EXPECTED_IMAGE_DIGEST` must equal:

```text
mysql@sha256:8dbcf531a03aade657e181b9cf2f1d1803ce621a1d55610cb44cb531ab7d7db6
```

The external harness must provide a fresh, empty dedicated database named `gfp_evidence`, an absolute path to its dedicated read-only CA file under a protected root/service-owned directory chain, TLS verification for the DSN's literal IP address, `require_secure_transport=ON`, `event_scheduler=DISABLED`, and the pinned Oracle MySQL container. It must also mount a root socket defaults file at `/run/secrets/gfp-liveproof-root.cnf`, install the repository's exact root-definer executable-object guard for the literal `gfp_evidence` schema, and give the fixed `gfp_app@%` account only the exact application-schema, guard-schema `EXECUTE`, and global `SHOW_ROUTINE` grants accepted by `migrate.VerifyMySQLExecutableObjects`. The Go proof uses the root defaults file only through bounded `docker exec` calls to create and remove one trigger, event, procedure, and function in turn; the application connection must reject each through the authenticated guard. The underscore-containing database name is mandatory. Formal closure requires two isolated invocations: `partial_revokes=OFF` proves MySQL's escaped schema-grant representation, and `partial_revokes=ON` proves the literal schema-grant representation. Each passing invocation logs its non-secret mode; the external evidence manifest is responsible for requiring exactly one passing artifact for each mode. The harness must prevent grant, guard-definition, `partial_revokes`, and event-scheduler changes for the duration of each invocation. Hostnames and multi-address DNS are rejected by the formal proof. The test uses bounded `docker container inspect` calls before and after the database proof to bind the exact DSN address to `GFP_MYSQL_CONTAINER_ID`, require a continuously running container identity, and compare the container's actual image ID with `docker image inspect` of the exact pinned digest. It creates repository-owned migration and pre-install authn objects. It deliberately does not drop the database, remove those objects, or clean any external object; lifecycle and cleanup belong to the harness.

The direct developer command clearly skips when live prerequisites are absent. Formal evidence must use the wrapper below, which parses `go test -json` and fails if the target test skips or does not run:

```text
go run -tags=mysql84integration ./internal/liveproof/cmd/mysql84evidence
```
