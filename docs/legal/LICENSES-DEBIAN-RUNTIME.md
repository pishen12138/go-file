# Debian Runtime License and Source Index

This index covers the 88 binary packages after security updates to the `linux/amd64` base
manifest `debian:bookworm-slim@sha256:a3bba7dc7dbcc1f37c2856c51fc9a7fac96608f50cb87b1b4e4d8b8c85ae988e`.
The Dockerfile upgrades 19 packages from apt, glibc, libzstd, pam, tzdata, util-linux and
zlib using checksum-pinned Debian security packages. The original base's
88 binary packages and 63 source-package groups were checked using dpkg on
2026-11-02 (`gfp-security-1793632898229948500.debian-packages.txt`).
The license labels retain the historical Docker Official Images `repo-info`
baseline at commit `857995decdc769ab0c21e3a1f111f94c6e054192`; updated source
versions below require review against their current copyright files.
The current image's copyright-file SHA-256 inventory is retained with that
development evidence, not asserted identical to the historical license scan.

The license labels below are the scanner's verbatim labels parsed from the
binary packages' `/usr/share/doc/*/copyright` files; they are not normalized
SPDX expressions and must not be interpreted as a legal conclusion. Historical
source archive URLs and checksums, parsed copyright paths, and Debian source
browsing links are in the immutable record:

`https://github.com/docker-library/repo-info/blob/857995decdc769ab0c21e3a1f111f94c6e054192/repos/debian/local/bookworm-slim.md`

The base image retains package copyright files and common license texts under
`/usr/share/doc/*/copyright` and `/usr/share/common-licenses/`. This index does
not replace those files. A release must preserve them and independently
confirm applicable notice, relinking, source-code, written-offer, and other
distribution obligations for its exact candidate image. Package identity and
evidence status are locked in `../governance/debian-runtime-packages.lock`.

| Source package | Source version | Binary package(s), exact version | Reported license labels |
|---|---|---|---|
| acl | 2.3.1-3 | `libacl1:amd64=2.3.1-3` | GPL-2; GPL-2+; LGPL-2+; LGPL-2.1 |
| adduser | 3.134 | `adduser=3.134` | GPL-2; GPL-2+ |
| apt | 2.6.2 | `apt=2.6.2`; `libapt-pkg6.0:amd64=2.6.2` | BSD-3-clause; Expat; GPL-2; GPL-2+ |
| attr | 1:2.5.1-4 | `libattr1:amd64=1:2.5.1-4` | GPL-2; GPL-2+; LGPL-2+; LGPL-2.1 |
| audit | 1:3.0.9-1 | `libaudit-common=1:3.0.9-1`; `libaudit1:amd64=1:3.0.9-1` | GPL-1; GPL-2; LGPL-2.1 |
| base-files | 12.4+deb12u15 | `base-files=12.4+deb12u15` | GPL |
| base-passwd | 3.6.1 | `base-passwd=3.6.1` | GPL-2; public-domain |
| bash | 5.2.15-2 | `bash=5.2.15-2+b13` | BSD-4-clause-UC; GFDL-1.3; GFDL-NIV-1.3; GPL-2; GPL-2+; GPL-3; GPL-3+; GPL-3+ with Bison exception; Latex2e; MIT-like; permissive |
| bzip2 | 1.0.8-5 | `libbz2-1.0:amd64=1.0.8-5+b1` | BSD-variant; GPL-2 |
| cdebconf | 0.270 | `libdebconfclient0:amd64=0.270` | BSD-2-Clause; BSD-2-clause; GPL-2; GPL-2+ |
| coreutils | 9.1-1 | `coreutils=9.1-1` | BSD-4-clause-UC; FSFULLR; GFDL-1.3; GFDL-NIV-1.3; GPL-3; GPL-3+; ISC |
| dash | 0.5.12-2 | `dash=0.5.12-2` | BSD-3-Clause; BSD-3-clause; GPL-2; GPL-2+; public-domain |
| db5.3 | 5.3.28+dfsg2-1 | `libdb5.3:amd64=5.3.28+dfsg2-1` | Artistic; BSD-3-clause; BSD-3-clause-fjord; GPL; GPL-3; MIT-old; Ms-PL; Sleepycat; TCL-like; X11; zlib |
| debconf | 1.5.82 | `debconf=1.5.82` | BSD-2-clause |
| debian-archive-keyring | 2023.3+deb12u2 | `debian-archive-keyring=2023.3+deb12u2` | GPL |
| debianutils | 5.7-0.5~deb12u1 | `debianutils=5.7-0.5~deb12u1` | GPL-2; GPL-2+; SMAIL-GPL; public-domain |
| diffutils | 1:3.8-4 | `diffutils=1:3.8-4` | FSFAP; FSFULLR; GFDL-1.3; GFDL-NIV-1.3; GPL-2; GPL-2+; GPL-3; GPL-3+; GPL-3+ with autoconf exception; GPL-3+ with texinfo exception; LGPL-2; LGPL-2.0+; LGPL-2.1; LGPL-2.1+; LGPL-3; LGPL-3.0+; X11; public-domain |
| dpkg | 1.21.23 | `dpkg=1.21.23` | BSD-2-clause; GPL-2; GPL-2+; public-domain-s-s-d |
| e2fsprogs | 1.47.0-2 | `e2fsprogs=1.47.0-2+b2`; `libcom-err2:amd64=1.47.0-2+b2`; `libext2fs2:amd64=1.47.0-2+b2`; `libss2:amd64=1.47.0-2+b2`; `logsave=1.47.0-2+b2` | Apache-2; Apache-2.0; BSD-3-Clause; GPL; GPL-2; GPL-2+ with Texinfo exception; ISC; Kazlib; LGPL-2; Latex2e; MIT-US-export |
| findutils | 4.9.0-4 | `findutils=4.9.0-4` | BSD-3-clause; BSD-3-clause and/or GPL-3+; FSFAP; FSFULLR; GFDL-1.3; GFDL-NIV-1.3+; GPL with automake exception; GPL-2; GPL-2+; GPL-2+ with Autoconf-data exception; GPL-3; GPL-3+; GPL-3+ with Autoconf-data exception; GPL-3+ with Bison-2.2 exception; ISC; ISC and/or LGPL-2.1+; LGPL-2; LGPL-2+; LGPL-2.1; LGPL-2.1+; LGPL-3; LGPL-3+; X11; public-domain |
| gcc-12 | 12.2.0-14+deb12u1 | `gcc-12-base:amd64=12.2.0-14+deb12u1`; `libgcc-s1:amd64=12.2.0-14+deb12u1`; `libstdc++6:amd64=12.2.0-14+deb12u1` | Artistic; GFDL-1.2; GPL; GPL-2; GPL-3; LGPL |
| glibc | 2.36-9+deb12u15 | `libc-bin=2.36-9+deb12u15`; `libc6:amd64=2.36-9+deb12u15` | GPL-2; LGPL-2.1 |
| gmp | 2:6.2.1+dfsg1-1.1 | `libgmp10:amd64=2:6.2.1+dfsg1-1.1` | GPL-2; GPL-2+; GPL-3; GPL-3+; GPL-3+ with Bison exception; LGPL-3; LGPL-3+ |
| gnupg2 | 2.2.40-1.1+deb12u2 | `gpgv=2.2.40-1.1+deb12u2` | BSD-3-clause; CC0-1.0; Expat; GPL-3; GPL-3+; LGPL-2.1; LGPL-2.1+; LGPL-3; LGPL-3+; RFC-Reference; TinySCHEME; permissive |
| gnutls28 | 3.7.9-2+deb12u7 | `libgnutls30:amd64=3.7.9-2+deb12u7` | Apache-2.0; BSD-3-Clause; CC0 license; Expat; GFDL-1.3; GPL; GPL-3; GPLv3+; LGPL; LGPL-3; LGPLv2.1+; LGPLv3+_or_GPLv2+; The main library is licensed under GNU Lesser |
| grep | 3.8-5 | `grep=3.8-5` | GPL-3; GPL-3+ |
| gzip | 1.12-1 | `gzip=1.12-1` | FSF-manpages; GFDL-1.3+-no-invariant; GFDL-3; GPL-3; GPL-3+ |
| hostname | 3.23+nmu1 | `hostname=3.23+nmu1` | GPL-2 |
| init-system-helpers | 1.65.2+deb12u1 | `init-system-helpers=1.65.2+deb12u1` | BSD-3-clause; GPL-2; GPL-2+ |
| libcap-ng | 0.8.3-1 | `libcap-ng0:amd64=0.8.3-1+b3` | GPL-2; GPL-2+; GPL-3; LGPL-2.1; LGPL-2.1+ |
| libcap2 | 1:2.66-4+deb12u3 | `libcap2:amd64=1:2.66-4+deb12u3+b1` | BSD-3-clause; GPL-2; GPL-2+ |
| libffi | 3.4.4-1 | `libffi8:amd64=3.4.4-1` | Expat; GPL; GPL-2+; GPL-3+; LGPL-2.1+; MPL-1.1; X11; public-domain |
| libgcrypt20 | 1.10.1-3+deb12u1 | `libgcrypt20:amd64=1.10.1-3+deb12u1` | GPL-2; LGPL |
| libgpg-error | 1.46-1 | `libgpg-error0:amd64=1.46-1` | BSD-3-clause; GPL-3; GPL-3+; LGPL-2.1; LGPL-2.1+; g10-permissive |
| libidn2 | 2.3.3-1 | `libidn2-0:amd64=2.3.3-1+b1` | GPL-2; GPL-2+; GPL-3; GPL-3+; LGPL-3; LGPL-3+; Unicode |
| libmd | 1.0.4-2 | `libmd0:amd64=1.0.4-2` | BSD-2-clause; BSD-2-clause-NetBSD; BSD-3-clause; BSD-3-clause-Aaron-D-Gifford; Beerware; ISC; public-domain-md4; public-domain-md5; public-domain-sha1 |
| libseccomp | 2.5.4-1+deb12u1 | `libseccomp2:amd64=2.5.4-1+deb12u1` | LGPL-2.1 |
| libselinux | 3.4-1 | `libselinux1:amd64=3.4-1+b6` | GPL-2; LGPL-2.1 |
| libsemanage | 3.4-1 | `libsemanage-common=3.4-1`; `libsemanage2:amd64=3.4-1+b5` | GPL; LGPL |
| libsepol | 3.4-2.1 | `libsepol2:amd64=3.4-2.1` | GPL-2; GPL-2+; LGPL-2.1; LGPL-2.1+; Zlib |
| libtasn1-6 | 4.19.0-2+deb12u1 | `libtasn1-6:amd64=4.19.0-2+deb12u1` | GFDL-1.3; GPL-3; LGPL; LGPL-2.1 |
| libunistring | 1.0-2 | `libunistring2:amd64=1.0-2` | FreeSoftware; GFDL-1.2; GFDL-1.2+; GPL-2; GPL-2+; GPL-2+ with distribution exception; GPL-3; GPL-3+; LGPL-3; LGPL-3+; MIT |
| libxcrypt | 1:4.4.33-2 | `libcrypt1:amd64=1:4.4.33-2` | See direct non-DEP-5 review below; repo-info automatic label is NOASSERTION |
| libzstd | 1.5.4+dfsg2-5+deb12u1 | `libzstd1:amd64=1.5.4+dfsg2-5+deb12u1` | BSD-3-clause; Expat; GPL-2; zlib |
| lz4 | 1.9.4-1 | `liblz4-1:amd64=1.9.4-1` | BSD-2-clause; GPL-2; GPL-2+ |
| mawk | 1.3.4.20200120-3.1 | `mawk=1.3.4.20200120-3.1` | CC-BY-3.0; GPL-2; X11 |
| ncurses | 6.4-4 | `libtinfo6:amd64=6.4-4`; `ncurses-base=6.4-4`; `ncurses-bin=6.4-4` | BSD-3-clause; MIT/X11; X11 |
| nettle | 3.8.1-2 | `libhogweed6:amd64=3.8.1-2`; `libnettle8:amd64=3.8.1-2` | Expat; GAP; GPL; GPL-2; GPL-2+; GPL-3+; GPL-3+ with Autoconf exception; LGPL; LGPL-2; LGPL-2+; LGPL-3+; public-domain |
| p11-kit | 0.24.1-2 | `libp11-kit0:amd64=0.24.1-2` | Apache-2.0; BSD-3-Clause; ISC; ISC+IBM; LGPL-2.1; LGPL-2.1+; permissive-like-automake-output; same-as-rest-of-p11kit |
| pam | 1.5.2-6+deb12u3 | `libpam-modules:amd64=1.5.2-6+deb12u3`; `libpam-modules-bin=1.5.2-6+deb12u3`; `libpam-runtime=1.5.2-6+deb12u3`; `libpam0g:amd64=1.5.2-6+deb12u3` | BSD-3-clause; BSD-tcp_wrappers; Beerware; GPL; GPL-2; GPL-2+; GPL-3; GPL-3+ with Bison exception; LGPL-2; LGPL-2+; public-domain |
| pcre2 | 10.42-1+deb12u2 | `libpcre2-8-0:amd64=10.42-1+deb12u2` | BSD-2-clause; BSD-3-clause; BSD-3-clause-Cambridge with BINARY LIBRARY-LIKE PACKAGES exception; X11; public-domain |
| perl | 5.36.0-7+deb12u4 | `perl-base=5.36.0-7+deb12u4` | Artistic; Artistic,; Artistic-2; Artistic-dist; BSD-3-clause; BSD-3-clause-GENERIC; BSD-3-clause-with-weird-numbering; BSD-4-clause-POWERDOG; BZIP; CC0-1.0; DONT-CHANGE-THE-GPL; Expat; GPL-1; GPL-1+; GPL-2; GPL-2+; GPL-3+-WITH-BISON-EXCEPTION; HSIEH-BSD; HSIEH-DERIVATIVE; LGPL-2.1; REGCOMP; REGCOMP,; RRA-KEEP-THIS-NOTICE; SDBM-PUBLIC-DOMAIN; TEXT-TABS; Unicode; ZLIB |
| sed | 4.9-1+deb12u1 | `sed=4.9-1+deb12u1` | BSD-4-clause-UC; BSL-1; GFDL-1.3; GFDL-NIV-1.3+; GPL-3; GPL-3+; ISC; X11; pcre |
| shadow | 1:4.13+dfsg1-1+deb12u2 | `login=1:4.13+dfsg1-1+deb12u2`; `passwd=1:4.13+dfsg1-1+deb12u2` | BSD-3-clause; GPL-1; GPL-2; GPL-2+; public-domain |
| systemd | 252.39-1~deb12u2 | `libsystemd0:amd64=252.39-1~deb12u2`; `libudev1:amd64=252.39-1~deb12u2` | CC0-1.0; Expat; GPL-2; GPL-2 with Linux-syscall-note exception; GPL-2+; LGPL-2.1; LGPL-2.1+; public-domain |
| sysvinit | 3.06-4 | `sysvinit-utils=3.06-4` | GPL-2; GPL-2.0; GPL-2.0+; GPL-3; GPL-3.0 |
| tar | 1.34+dfsg-1.2+deb12u1 | `tar=1.34+dfsg-1.2+deb12u1` | GPL-2; GPL-2+; GPL-3; GPL-3+; GPL-3+ with Bison exception; LGPL-3; LGPL-3+ |
| tzdata | 2026f-0+deb12u1 | `tzdata=2026f-0+deb12u1` | public-domain |
| usrmerge | 37~deb12u1 | `usr-is-merged=37~deb12u1` | GPL-2; GPL-2+ |
| util-linux | 2.38.1-5+deb12u4 | `bsdutils=1:2.38.1-5+deb12u4`; `libblkid1:amd64=2.38.1-5+deb12u4`; `libmount1:amd64=2.38.1-5+deb12u4`; `libsmartcols1:amd64=2.38.1-5+deb12u4`; `libuuid1:amd64=2.38.1-5+deb12u4`; `mount=2.38.1-5+deb12u4`; `util-linux=2.38.1-5+deb12u4`; `util-linux-extra=2.38.1-5+deb12u4` | BSD-3-clause; BSD-4-clause; BSLA; GPL-2; GPL-2+; GPL-3; GPL-3+; LGPL; LGPL-2; LGPL-2+; LGPL-2.1; LGPL-2.1+; LGPL-3; LGPL-3+; MIT; public-domain |
| xxhash | 0.8.1-1 | `libxxhash0:amd64=0.8.1-1` | BSD-2-clause; GPL-2 |
| xz-utils | 5.4.1-1+deb12u2 | `liblzma5:amd64=5.4.1-1+deb12u2` | Autoconf; GPL-2; GPL-2+; GPL-3; LGPL-2; LGPL-2.1; LGPL-2.1+; PD; PD-debian; config-h; noderivs; none; permissive-fsf; permissive-nowarranty; probably-PD |
| zlib | 1:1.2.13.dfsg-1+deb12u1 | `zlib1g:amd64=1:1.2.13.dfsg-1+deb12u1` | Zlib |

## libcrypt1 Direct Review

`repo-info` reports that `libcrypt1:amd64=1:4.4.33-2` uses a non-DEP-5
copyright file and therefore leaves its automatic license classification at
`NOASSERTION`. For the same package, version, and architecture in the fixed
rootfs manifest, the Debian binary package was downloaded read-only from:

`https://deb.debian.org/debian/pool/main/libx/libxcrypt/libcrypt1_4.4.33-2_amd64.deb`

- Binary package SHA-256: `f5f60a5cdfd4e4eaa9438ade5078a57741a7a78d659fcb0c701204f523e8bd29`
- Extracted `/usr/share/doc/libcrypt1/copyright` SHA-256: `5a5e7ca0e9f3f9679977e3a3e9ede45ad92885a3297ea78e766979f9866c5a16`
- Overall license stated by that file: GNU Lesser General Public License 2.1 or later
- Other identified file licenses/statuses: 3-clause BSD, public domain,
  0-clause BSD, 2-clause BSD, GPL 3 or later with Autoconf exception, FSF All
  Permissive License, and GPL 2 or later with Autoconf exception
- Remaining source-tree ambiguity: the copyright file identifies testsuite
  files with no license statement and says they do not contribute to the
  installed library or headers

This direct record resolves the package identity and exposes the scanner
ambiguity; it does not convert the gate to a passing legal status. Independent
review and source-availability fulfillment remain `NOT_EXECUTED`.
