# Third-Party Notices

This file records the retained browser assets, Go module source closure,
compiled Go standard library, Debian dynamic container runtime, and known
build, test, and CI inputs. The root `LICENSE` covers project-authored code
only; it does not relicense these components. Candidate-image ELF/SBOM
verification, Debian source-availability fulfillment, and any required
authenticated qualified `LEGAL` disposition remain explicitly open below, so this is not yet a complete release
license closure.

The hashes below are SHA-256 hashes of exact embedded assets in this working
tree or license files resolved from its pinned module and toolchain caches. A
release must regenerate this inventory against its exact commit and clean
dependency cache, then retain the resulting manifest outside the repository.
This document is not a legal approval and does not close `G-M0B-LICENSE`
until mechanical evidence closes all obligations or a remaining legal ambiguity has an authenticated, scope-bound qualified `LEGAL` disposition.

## Embedded Browser Assets

### Vue 3.5.43

- Files: `internal/webui/assets/vue.js`, `internal/webui/assets/vue.css`
- Source: `https://www.npmjs.com/package/vue/v/3.5.43`
- Upstream source: `https://github.com/vuejs/core/tree/v3.5.43`
- JavaScript bundle SHA-256: `eac3aef54663e6ab5a52f417bbe9febe8a4de03d4d9f0ed396935dcaaeec7228`
- CSS bundle SHA-256: `b27dd2a7d1cf9daeafa0259b31e6d0b649460e0241f4d2b34074cca2849c0ded`
- License: MIT
- Distribution: Vue runtime compiled into the active embedded public, Share, usage, API Token, upload, recycle-bin, private-library, owner-Publication, administrator and authentication-template slices
- Notice: Copyright (c) 2018-present, Yuxi (Evan) You

The complete Vue MIT terms are retained in `LICENSE-MIT-VUE.md`. The exact
frontend dependency graph and package archive integrity values are locked by
`web/package-lock.json`; release-candidate source archives, build-host identity,
frontend SBOM and clean-cache reproduction remain open.

### qrcode-generator 2.0.4

- Source: `https://www.npmjs.com/package/qrcode-generator/v/2.0.4`
- Bundle: `internal/webui/assets/vue.js` (SHA-256 above)
- Distribution: compiled into `internal/webui/assets/vue.js` for public detail QR codes
- License: MIT; copyright (c) 2009 Kazuhiko Arase
- Complete license: `LICENSE-MIT-QRCODE-GENERATOR.md`

### Marked 4.0.17

- File: `common/public/lib/marked.umd.min.js`
- Source: `https://www.npmjs.com/package/marked/v/4.0.17`
- Upstream source: `https://github.com/markedjs/marked/tree/v4.0.17`
- SHA-256: `ab27c677431b9385837ddaba33222c275aba0841fa0a700488596409ef39e99e`
- License: MIT AND BSD-3-Clause
- Distribution: embedded in the legacy UI and served only by the dormant legacy surface
- Notice: Copyright (c) 2018+, MarkedJS; Copyright (c) 2011-2018, Christopher Jeffrey; Markdown copyright (c) 2004 John Gruber

The upstream package combines the Marked MIT license with a separate
BSD-3-Clause license for Markdown. Both complete texts are in
`LICENSE-MIT-MARKED.md` and must remain with a release.

### DOMPurify 2.3.8

- File: `common/public/lib/purify.min.js`
- Source: `https://www.npmjs.com/package/dompurify/v/2.3.8`
- Upstream source: `https://github.com/cure53/DOMPurify/tree/2.3.8`
- SHA-256: `339cfc4c6ee38fdee50fe7fa4b838bd79030c8687d07421c94f3c5bfffdbcbc5`
- Upstream license: Apache-2.0 OR MPL-2.0
- Distribution license selection: Apache-2.0
- Distribution: embedded in the legacy UI and served only by the dormant legacy surface
- Notice: Copyright 2015 Mario Heiderich

DOMPurify's upstream license permits distribution under either Apache License
2.0 or Mozilla Public License 2.0. This project selects Apache-2.0 for its
distribution of DOMPurify 2.3.8. The embedded file preserves the upstream
dual-license header, and the complete selected license is packaged in
`LICENSE-APACHE-2.0-DOMPURIFY.md`.

### Bulma 0.9.3

- File: `common/public/lib/bulma.min.css`
- Source: `https://www.npmjs.com/package/bulma/v/0.9.3`
- Upstream source: `https://github.com/jgthms/bulma/tree/0.9.3`
- SHA-256: `503b5b507aa95557d799d25c41553f6df0c4afdc6575fdc36ddd12843d147ff6`
- License: MIT
- Distribution: embedded in the legacy UI and served only by the dormant legacy surface
- Notice: Copyright (c) 2020 Jeremy Thomas

The embedded stylesheet preserves the upstream Bulma license header. The
complete copyright, permission, and disclaimer text is packaged in
`LICENSE-MIT-BULMA.md` and must accompany a distribution.

## Go Runtime Components

These are the 20 non-standard-library modules in the production root package
dependency closure as reported by `go list -deps .`.

| Module | Version | License | License source | License file SHA-256 |
|---|---|---|---|---|
| filippo.io/edwards25519 | v1.1.1 | BSD-3-Clause | `https://github.com/FiloSottile/edwards25519/tree/v1.1.1` | `2d36597f7117c38b006835ae7f537487207d8ec407aa9d9980794b2030cbc067` |
| github.com/gabriel-vasile/mimetype | v1.4.3 | MIT | `https://github.com/gabriel-vasile/mimetype/tree/v1.4.3` | `4335e2ceb33d8d7e75125192466ae8604617b0a67492b919604fe52dc56018d9` |
| github.com/gin-contrib/sse | v0.1.0 | MIT | `https://github.com/gin-contrib/sse/tree/v0.1.0` | `03458b6d5828e1be1127ca2adf122572eb574fc47b56190c3b38203b8b2a98d0` |
| github.com/gin-gonic/gin | v1.9.1 | MIT | `https://github.com/gin-gonic/gin/tree/v1.9.1` | `03458b6d5828e1be1127ca2adf122572eb574fc47b56190c3b38203b8b2a98d0` |
| github.com/go-playground/locales | v0.14.1 | MIT | `https://github.com/go-playground/locales/tree/v0.14.1` | `a1a5ca382f9e8c646fa05240a74a6554bbc3084b5675f84c9eaafd3d95686612` |
| github.com/go-playground/universal-translator | v0.18.1 | MIT | `https://github.com/go-playground/universal-translator/tree/v0.18.1` | `a55d0c6e1a35ee6cf13afb4bbc3c8801cc570d7ac8edcd5e4503892f1c7ff4f7` |
| github.com/go-playground/validator/v10 | v10.19.0 | MIT | `https://github.com/go-playground/validator/tree/v10.19.0` | `9e321f6a1db81616a6c344d3aefddf9834fef23bdd913eae0db283dfa6753dff` |
| github.com/go-sql-driver/mysql | v1.8.1 | MPL-2.0 | `https://github.com/go-sql-driver/mysql/tree/v1.8.1` | `fab3dd6bdab226f1c08630b1dd917e11fcb4ec5e1e020e2c16f83a0a13863e85` |
| github.com/leodido/go-urn | v1.4.0 | MIT | `https://github.com/leodido/go-urn/tree/v1.4.0` | `fe81a9072afbfe0fe32b0bc99a852d697d14fbbca99b0b1878ac8f5dcbdd6ee6` |
| github.com/mattn/go-isatty | v0.0.20 | MIT | `https://github.com/mattn/go-isatty/tree/v0.0.20` | `08eab1118c80885fa1fa6a6dd7303f65a379fcb3733e063d20d1bbc2c76e6fa1` |
| github.com/mattn/go-sqlite3 | v1.14.24 | MIT plus SQLite public-domain code | `https://github.com/mattn/go-sqlite3/tree/v1.14.24` | `afa48e5e64dc610298d80b010ae7a3450f61a79500a9f1d1697ff6dcbbfa1f72` |
| github.com/pelletier/go-toml/v2 | v2.2.0 | MIT | `https://github.com/pelletier/go-toml/tree/v2.2.0` | `26844e4b53c5adec04e557fd7dfef281cc0205a7d355626b1c68b778b99e9e7b` |
| github.com/ugorji/go/codec | v1.2.12 | MIT | `https://github.com/ugorji/go/tree/codec/v1.2.12` | `c8a84b926246b4ac76e3810722858b0f83bdea8378de49911dccbefd70b0692e` |
| golang.org/x/crypto | v0.60.0 | BSD-3-Clause | `https://cs.opensource.google/go/x/crypto/+/v0.60.0:LICENSE` | `911f8f5782931320f5b8d1160a76365b83aea6447ee6c04fa6d5591467db9dad` |
| golang.org/x/image | v0.45.0 | BSD-3-Clause | `https://cs.opensource.google/go/x/image/+/v0.45.0:LICENSE` | `911f8f5782931320f5b8d1160a76365b83aea6447ee6c04fa6d5591467db9dad` |
| golang.org/x/net | v0.64.0 | BSD-3-Clause | `https://cs.opensource.google/go/x/net/+/v0.64.0:LICENSE` | `911f8f5782931320f5b8d1160a76365b83aea6447ee6c04fa6d5591467db9dad` |
| golang.org/x/sys | v0.50.0 | BSD-3-Clause | `https://cs.opensource.google/go/x/sys/+/v0.50.0:LICENSE` | `911f8f5782931320f5b8d1160a76365b83aea6447ee6c04fa6d5591467db9dad` |
| golang.org/x/text | v0.44.0 | BSD-3-Clause | `https://cs.opensource.google/go/x/text/+/v0.44.0:LICENSE` | `911f8f5782931320f5b8d1160a76365b83aea6447ee6c04fa6d5591467db9dad` |
| google.golang.org/protobuf | v1.33.0 | BSD-3-Clause | `https://github.com/protocolbuffers/protobuf-go/tree/v1.33.0` | `4835612df0098ca95f8e7d9e3bffcb02358d435dbb38057c844c99d7f725eb20` |
| gopkg.in/yaml.v3 | v3.0.1 | MIT AND Apache-2.0 | `https://github.com/go-yaml/yaml/tree/v3.0.1` | `d18f6323b71b0b768bb5e9616e36da390fbd39369a81807cca352de4e4e6aa0b` |

The Go modules above require preservation of copyright, license, and
disclaimer notices. The five `golang.org/x` modules and protobuf also carry the
same Go patent grant. The MySQL driver is MPL-2.0 and requires source-form
notice and source-availability handling. `gopkg.in/yaml.v3` is a mixed-license
project and also carries a `NOTICE` file. The SQLite driver contains bundled
SQLite code whose public-domain status must remain identified. The component
notices, MIT and BSD license bodies, shared Go patent grant, yaml.v3 notice,
and SQLite public-domain statement are packaged in `LICENSES-GO-RUNTIME.md`.
The complete MPL-2.0 and Apache-2.0 texts referenced there are packaged
alongside it. Source availability for the MPL-covered MySQL driver is
documented in `MPL-SOURCE-AVAILABILITY.md`.

## Backup Artifact Helper Go Components

`go list -deps ./cmd/backupartifact` reports this four-module external compiled
closure. `golang.org/x/crypto` and `golang.org/x/sys` overlap the root
application closure above; `filippo.io/age` and `filippo.io/hpke` are additional
helper components.

| Module | Version | License | License source | License file SHA-256 |
|---|---|---|---|---|
| filippo.io/age | v1.3.1 | BSD-3-Clause | `https://github.com/FiloSottile/age/tree/v1.3.1` | `c5d65279d02955c0fc2294ae417c3add650d228f4f5c82bd6d531fc26c89cd96` |
| filippo.io/hpke | v0.4.0 | BSD-3-Clause | `https://github.com/FiloSottile/hpke/tree/v0.4.0` | `911f8f5782931320f5b8d1160a76365b83aea6447ee6c04fa6d5591467db9dad` |
| golang.org/x/crypto | v0.60.0 | BSD-3-Clause | `https://cs.opensource.google/go/x/crypto/+/v0.60.0:LICENSE` | `911f8f5782931320f5b8d1160a76365b83aea6447ee6c04fa6d5591467db9dad` |
| golang.org/x/sys | v0.50.0 | BSD-3-Clause | `https://cs.opensource.google/go/x/sys/+/v0.50.0:LICENSE` | `911f8f5782931320f5b8d1160a76365b83aea6447ee6c04fa6d5591467db9dad` |

`cmd/backupartifact` is a standalone formal Linux candidate artifact and is not
included in the application container image. Exact candidate binary/SBOM
evidence and source-archive closure remain open.

## Legacy Source-Tree Go Components

These ten additional modules appear in `go list -deps ./...` through dormant
legacy packages. They are not in the production root package closure, but they
remain source-distribution obligations until the legacy packages and their
requirements are removed or excluded from a source release.

| Module | Version | License | License source | License file SHA-256 |
|---|---|---|---|---|
| github.com/cespare/xxhash/v2 | v2.1.2 | MIT | `https://github.com/cespare/xxhash/tree/v2.1.2` | `f566a9f97bacdaf00d9f21dd991e81dc11201c4e016c86b470799429a1c9a79c` |
| github.com/dgryski/go-rendezvous | v0.0.0-20200823014737-9f7001d12a5f | MIT | `https://github.com/dgryski/go-rendezvous/tree/9f7001d12a5f` | `11f46ac1bc076fc405c06fd087226e5dd87b9c2e6b8dfda5153c79b5b6f01362` |
| github.com/gin-contrib/sessions | v1.0.0 | MIT | `https://github.com/gin-contrib/sessions/tree/v1.0.0` | `bafe84dafda45b69105faab4dcd00c4c66736441f0dbe8deb836c48434f1cadc` |
| github.com/go-redis/redis/v8 | v8.11.5 | BSD-2-Clause | `https://github.com/redis/go-redis/tree/v8.11.5` | `60f543bf667cb2081ce1aff22e24a4f1d6b2a9119783796551b35ecd6830753a` |
| github.com/google/uuid | v1.3.0 | BSD-3-Clause | `https://github.com/google/uuid/tree/v1.3.0` | `0a8d61ed3cbfd5312326e8126c31ce9c627a283adc99131b56896d29ada04b2d` |
| github.com/gorilla/context | v1.1.2 | BSD-3-Clause | `https://github.com/gorilla/context/tree/v1.1.2` | `0096214248b785675ca2ee011bc52338d11d740b851fd768def5e4b47be825f4` |
| github.com/gorilla/securecookie | v1.1.2 | BSD-3-Clause | `https://github.com/gorilla/securecookie/tree/v1.1.2` | `0b77fdea862f869ef4f201ac5649bdbd38ccb055c7f6454dffae9e2adb4941c1` |
| github.com/gorilla/sessions | v1.2.2 | BSD-3-Clause | `https://github.com/gorilla/sessions/tree/v1.2.2` | `0b77fdea862f869ef4f201ac5649bdbd38ccb055c7f6454dffae9e2adb4941c1` |
| github.com/jinzhu/gorm | v1.9.16 | MIT | `https://github.com/jinzhu/gorm/tree/v1.9.16` | `59f62caa972078dc1664ce928b5e5d51b78633fc43b78894d2dab83bc504edee` |
| github.com/jinzhu/inflection | v1.0.0 | MIT | `https://github.com/jinzhu/inflection/tree/v1.0.0` | `a2e27d9b06edb292d37f31504b59a9f56f5211db26e21873fa060b1184801129` |

Their complete module-level license texts and notices are consolidated with
the production module notices in `LICENSES-GO-RUNTIME.md`.

## Unclosed Declared Go Module-Graph Inputs

The following ten indirect requirements remain in `go.mod` and `go.sum` but
are not in the selected 29-module `go list -deps ./...` closure recorded
above: `github.com/bytedance/sonic` v1.11.3,
`github.com/chenzhuoyu/base64x`
v0.0.0-20230717121745-296ad89f973d, `github.com/chenzhuoyu/iasm`
v0.9.1, `github.com/goccy/go-json` v0.10.2,
`github.com/json-iterator/go` v1.1.12, `github.com/klauspost/cpuid/v2`
v2.2.7, `github.com/modern-go/concurrent`
v0.0.0-20180306012644-bacd9c7ef1dd, `github.com/modern-go/reflect2`
v1.0.2, `github.com/twitchyliquid64/golang-asm` v0.15.1, and
`golang.org/x/arch` v0.7.0.

They are module-graph/build-tag inputs, not asserted compiled runtime
components. Their upstream source revisions, raw artifact SHA-256 values,
licenses/notices, and source-availability dispositions have not been recorded.
They must be removed by a controlled module-graph change or fully inventoried
before `G-M0B-LICENSE` can pass. A Go `h1:` checksum or abbreviated
pseudoversion suffix is not a 64-hex artifact SHA-256.

`c2sp.org/CCTV/age` v0.0.0-20251208015420-e9274a7bdbfd is also retained in
`go.sum` through `filippo.io/age.test`. It is not in
`go list -deps ./cmd/backupartifact`, but its exact source, license, and
test-input disposition remain part of the unclosed module/test graph audit.

## Go Standard Library

Application binaries include the Go 1.26.12 standard library. Its complete
BSD-3-Clause license and patent grant are packaged in
`LICENSE-GO-1.26.12.md`.

- License SHA-256: `911f8f5782931320f5b8d1160a76365b83aea6447ee6c04fa6d5591467db9dad`
- Patent grant SHA-256: `96f408bfae65bf137fc2525d3ecb030271c50c1e90799f87abf8846d8dd505cc`

## Debian Dynamic Container Runtime

The final Docker stage selects this immutable Docker Official Image platform
manifest:

- Image: `debian:bookworm-slim@sha256:a3bba7dc7dbcc1f37c2856c51fc9a7fac96608f50cb87b1b4e4d8b8c85ae988e`
- Image creation date: `2026-10-27` (Debian 12.15; no dated alias asserted)
- Platform: `linux/amd64`
- Config digest: `sha256:354cdc53abb843ea02e9a72c153b000c290014d8a90aba62897c143710a5667f` (Docker's containerd-backed ImageID may report the manifest digest)
- Root filesystem layer: `sha256:3c5439d0ae62993af4cc4e21b8c777297e81bc40e200d4633c85a3e0f977a3bc` (28,247,437 compressed bytes)
- Final binary package closure after updates: 88 exact package/version records in `../governance/debian-runtime-packages.lock`
- Source/license closure: 63 Debian source-package groups in `LICENSES-DEBIAN-RUNTIME.md`

The application build sets `CGO_ENABLED=1` and checks that the produced ELF is
PIE (`DYN`), requests `/lib64/ld-linux-x86-64.so.2`, and has a dynamic
`NEEDED` entry for `libc.so.6`. The Debian image is therefore distributed as
the application runtime, not merely as a build input. The Dockerfile installs
19 checksum-pinned updates from the 20261213T000000Z Debian security snapshot
with networking disabled for the installation step. The base manifest alone
does not describe these updated versions.

The exact Debian rootfs manifest contains no `ca-certificates` package, and
the Dockerfile neither installs nor copies a system public CA bundle into the
final image. Oracle MySQL trust is instead built at runtime from the dedicated
operator-supplied file named by `GFP_MYSQL_CA_FILE`; that file is deployment
input and is not a component distributed in the image. A direct candidate
filesystem check remains `NOT_EXECUTED` until a release candidate is built.

Docker Official Images `repo-info` commit
`857995decdc769ab0c21e3a1f111f94c6e054192` ties the manifest digest to the
platform, config, layer, installed packages, parsed copyright files, and
Debian source archives. The corresponding Docker Debian artifacts commit is
`2b9b380c71ad8a3b6ce55c083c9ecfb901dabf71`. Exact immutable URLs, content
hashes, reproduction commands, and non-passing evidence states are retained
in the lock file.

Debian package copyright files and common license texts remain within the
base image under `/usr/share/doc/*/copyright` and
`/usr/share/common-licenses/`; they must not be stripped from a release.
`LICENSES-DEBIAN-RUNTIME.md` is an index, not a substitute for those texts.
Before distribution, reviewers must confirm source-availability handling for
the exact package closure and resolve any license-label ambiguity. In
particular, `repo-info` could not automatically classify the non-DEP-5
`libcrypt1` copyright file; the legal index records a direct extraction of the
matching Debian binary package without treating that research as legal
approval.

## Build, Container, Test, and CI Inputs

These inputs are not all shipped as application runtime components, but they
are included so the build boundary is explicit.

| Component | Fixed identity | Scope | License/disposition |
|---|---|---|---|
| Go builder | `golang:1.26.12-bookworm@sha256:e3f6547f673c938b5f12db74f18a76c619f4c424cdd2939a56fd8b49d18e169c` | Docker build input | Go license is packaged; Linux CGO compiler/linker/header and builder utility package closure plus candidate provenance remain open |
| Debian dynamic runtime | `debian:bookworm-slim@sha256:a3bba7dc7dbcc1f37c2856c51fc9a7fac96608f50cb87b1b4e4d8b8c85ae988e` (`linux/amd64`) | Final image runtime | Fixed 88-package closure and source/license index are recorded; candidate ELF/SBOM and legal review remain open |
| Operator-supplied MySQL CA | Absolute file named by `GFP_MYSQL_CA_FILE` | Deployment-only trust input | Dedicated CA is not shipped in the image and must not fall back to a system public CA pool |
| Oracle MySQL service | `mysql@sha256:8dbcf531a03aade657e181b9cf2f1d1803ce621a1d55610cb44cb531ab7d7db6` | MVP deployment and isolated proof | MySQL Community Server GPL distribution is selected as a separately deployed service, not included in the application image; exact image SBOM, corresponding source and distribution obligations remain open |
| Caddy HTTPS service | `caddy:2.11.4-alpine@sha256:5f5c8640aae01df9654968d946d8f1a56c497f1dd5c5cda4cf95ab7c14d58648` | Historical planned MVP deployment input; not present in the current Compose tree | Retained for historical inventory; reintroduction requires a fresh module/SBOM, license-text, source, and distribution review |
| Redis test service | `redis:7-alpine` in historical test harness | Authorized isolated test only | Test-only image; exact current digest and license inventory are not release evidence |
| actions/checkout | `11bd71901bbe5b1630ceea73d27597364c9af683` (v4.2.2) | CI-only | MIT; CI-only and not shipped |
| actions/setup-go | `d35c59abb061a4a6fb18e82ac0862c26744d6ab5` (v5.5.0) | CI-only | MIT; CI-only and not shipped |
| Gitleaks | v8.18.4, Linux archive SHA-256 `ba6dbb656933921c775ee5a2d1c13a91046e7952e9d919f9bac4cec61d628e7d` | CI-only scanner | MIT; scanner is not shipped in the application |
| GitHub-hosted runner and Actions runtime | `ubuntu-24.04`, `windows-2025`, `macos-15` mutable aliases | CI execution environment | Exact image build ID, Actions runner/Node runtime, Git, shell, host Go, native compiler/SDK, evidence utilities, software manifest, licenses, and source availability are not fixed |
| Docker client/server/runtime/build backend | Runner-provided and not fixed | Container build and verification | Client/server/runtime versions, executable hashes, selected BuildKit or legacy backend, and Dockerfile frontend identity are open |
| Go platform toolchain artifacts | `go1.26.12` selected by setup-go; Docker-job host Go not fixed | Compiler/runtime and CI verifier | Record Go source revision separately from every selected platform archive SHA-256 and pin or eliminate the host verifier Go |
| Go module proxy/checksum services and archives | `proxy.golang.org`, `sum.golang.org`, `go.mod`, and `go.sum` | Network build resolution | Candidate-bound clean-cache module archive identities/raw hashes and source/license mapping are open; `h1:` is not a raw 64-hex artifact SHA-256 |
| Vue | `3.5.43` | Embedded browser runtime | MIT text retained in `LICENSE-MIT-VUE.md`; candidate-bound source archive and frontend SBOM remain open |
| Node.js and npm | Node `24.16.0`, npm `11.13.0` | Frontend build and test input | Selected in `web/.node-version` and `web/package.json`; executable/archive hashes, source and host provenance remain open |
| Vite frontend build closure | Vite `8.3.5`, TypeScript `5.9.3`, Vue TSC `3.3.11`, plugin-vue `6.0.9`, exact transitive graph in `web/package-lock.json` (including source-map-js `1.2.2`) | Build-only | Lockfile integrity and license labels are recorded; release requires clean-cache archive hashes, complete license/source inventory and reproducible bundle evidence |
| Git and CI utility closure | Runner/builder-provided versions | Source binding and evidence tooling | Record executable path/version/hash and supplying package for Git, shells, curl, tar, coreutils, binutils, ldd, and other evidence-producing tools |

## Tier-1 Deployment Inputs

The transitional deployment tree contains a SQLite quickstart and a managed
single-application Oracle MySQL 8.4 topology. Direct HTTP/HTTPS are selected by
Compose overlays; trusted-proxy mode relies on an administrator-managed external
edge and does not deploy Caddy. The V1 target additionally includes systemd.
Vue and its current build inputs are selected above but their candidate-bound closure remains open. Redis remains
outside V1. The final application image, candidate-bound deployment proof,
image and frontend SBOMs, license/source obligations, and distribution evidence
remain open. Selection is not legal or release closure.

Candidate-image ELF/SBOM evidence, Debian source-availability fulfillment and
legal review, builder package composition, runner image composition, and
formal CI provenance remain open release evidence items. Their explicit
listing prevents the recorded Debian package inventory from being mistaken
for a closed M0-B license or supply-chain gate.

## Removed Components

The following components are intentionally removed from the current working
tree and must not be reintroduced without a new inventory and review:

- QRious 4.0.2, GPL-3.0-or-later, former file `common/public/lib/qrious.min.js`, former SHA-256 `892f9f28a344e47135270d02b9356b7896523e60ad4db9c0bd10574d1986ab6d`.
- Apache ECharts custom bundle, version/source not reproducibly established, former file `common/public/lib/echarts.min.js`, former SHA-256 `23e7a8fc12f53ce3d3ef4a7fda5de674c2d7274d6973d4b24379875aaba6ae3e`.
- Five unversioned icon SVGs and the unversioned favicon under `common/public/icon/`.
- The unproven inline SVG artwork in `common/public/explorer.html`.
- The unproven CodePen credit and copied toggle implementation in `common/public/manage.html`; the tab behavior is now project-authored.
- The unsafe `script/update.sh` latest-download helper and the secret-bearing `script/typora.py` helper.
