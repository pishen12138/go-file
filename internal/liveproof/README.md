# Oracle MySQL 8.4 live proof

The live test is excluded unless the `mysql84integration` build tag is set. From the repository root, the developer command is:

```text
go test -tags=mysql84integration ./internal/liveproof -run '^TestOracleMySQL84M1$'
```

The test reads `GFP_MYSQL_DSN`, `GFP_MYSQL_CA_FILE`, `GFP_MYSQL_CONTAINER_ID`, and `GFP_MYSQL_EXPECTED_IMAGE_DIGEST`. It never logs their values. `GFP_MYSQL_EXPECTED_IMAGE_DIGEST` must equal:

```text
mysql@sha256:8dbcf531a03aade657e181b9cf2f1d1803ce621a1d55610cb44cb531ab7d7db6
```

The external harness must provide a fresh, empty dedicated database, an absolute path to its dedicated read-only CA file under a protected root/service-owned directory chain, TLS verification for the DSN's literal IP address, `require_secure_transport=ON`, and the pinned Oracle MySQL container. Hostnames and multi-address DNS are rejected by the formal proof. The test uses bounded `docker container inspect` calls before and after the database proof to bind the exact DSN address to `GFP_MYSQL_CONTAINER_ID`, require a continuously running container identity, and compare the container's actual image ID with `docker image inspect` of the exact pinned digest. It creates repository-owned migration and pre-install authn objects. It deliberately does not drop the database, remove those objects, or clean any external object; lifecycle and cleanup belong to the harness.

The direct developer command clearly skips when live prerequisites are absent. Formal evidence must use the wrapper below, which parses `go test -json` and fails if the target test skips or does not run:

```text
go run -tags=mysql84integration ./internal/liveproof/cmd/mysql84evidence
```
