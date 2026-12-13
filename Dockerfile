FROM scratch AS patches
# SHA-256 from Debian's signed bookworm-security amd64 Packages index (2026-12-12).
ARG POOL=https://snapshot.debian.org/archive/debian-security/20261213T000000Z/pool/updates/main
ADD --checksum=sha256:796fc7fe18866f5b1fb27a115d7339e549d71b7ddbc15b8d6fc4226c243e96d1 ${POOL}/a/apt/apt_2.6.2_amd64.deb /
ADD --checksum=sha256:023a7017b75295fc7037c7a4352847f9516a36a82cc5e1650d6832d238860913 ${POOL}/a/apt/libapt-pkg6.0_2.6.2_amd64.deb /
ADD --checksum=sha256:3459e7cff90df2252857d38839cd19260b770e92dacca5696a8be4833a726a5f ${POOL}/g/glibc/libc-bin_2.36-9+deb12u15_amd64.deb /
ADD --checksum=sha256:292f3899f35d62b04d97a519d099ed474bcf8208b4c2a367a80ed577810c2064 ${POOL}/g/glibc/libc6_2.36-9+deb12u15_amd64.deb /
ADD --checksum=sha256:67dc1ee693e5c22b1a2be2bb70d8244b040836ce3f5dd79e006f7806bc3d9f1c ${POOL}/libz/libzstd/libzstd1_1.5.4+dfsg2-5+deb12u1_amd64.deb /
ADD --checksum=sha256:70df6c0f65623896680c3b1199b980fdac9f2274bdfcb24685eca1100644db1d ${POOL}/p/pam/libpam-modules_1.5.2-6+deb12u3_amd64.deb /
ADD --checksum=sha256:085074025fc11242d320d0aea861f614e075cf80a273024666b950ffe0411f51 ${POOL}/p/pam/libpam-modules-bin_1.5.2-6+deb12u3_amd64.deb /
ADD --checksum=sha256:7781327aaebee1fc215eeb280385385122a424b964169ca48763f26390aba509 ${POOL}/p/pam/libpam-runtime_1.5.2-6+deb12u3_all.deb /
ADD --checksum=sha256:2cc3411d70739d7f09ee8f1dd145903320294e36bf6bda3cb56dd25eb9a8505f ${POOL}/p/pam/libpam0g_1.5.2-6+deb12u3_amd64.deb /
ADD --checksum=sha256:3254eb870c8a949518214805aee5e4276af7699988ea8b9a3a583cd0f1eab31c ${POOL}/t/tzdata/tzdata_2026f-0+deb12u1_all.deb /
ADD --checksum=sha256:2bb15378c26a9f49594838ce8cfa060716db686ad5c2f19948544885d4c1e4f0 ${POOL}/u/util-linux/bsdutils_2.38.1-5+deb12u4_amd64.deb /
ADD --checksum=sha256:20d0e4391f05a7223e446cc119ef32d5c94c8de0428ce670f46596bf21f7cc32 ${POOL}/u/util-linux/libblkid1_2.38.1-5+deb12u4_amd64.deb /
ADD --checksum=sha256:95d66e64efcc91e3fb727d566e6e2c5d4eff03384bf9d18ccd64b21488e4d0cb ${POOL}/u/util-linux/libmount1_2.38.1-5+deb12u4_amd64.deb /
ADD --checksum=sha256:ddfca769625cfe74ff5f5ee7382caba0c9818e5a207b8cf36f6a242b537a806e ${POOL}/u/util-linux/libsmartcols1_2.38.1-5+deb12u4_amd64.deb /
ADD --checksum=sha256:315500f13c5e74bffd953a7aa4ee5a524dfc3e01f385556953f68eac2f5d13eb ${POOL}/u/util-linux/libuuid1_2.38.1-5+deb12u4_amd64.deb /
ADD --checksum=sha256:ffb73d361b2761e273051eac749c924740f5c8023d2fefa18382ebc3be05f823 ${POOL}/u/util-linux/mount_2.38.1-5+deb12u4_amd64.deb /
ADD --checksum=sha256:8ebae6da0fee123e5204defcf0726459b8b7780eebe51a2d9c0c7d7389674485 ${POOL}/u/util-linux/util-linux_2.38.1-5+deb12u4_amd64.deb /
ADD --checksum=sha256:21b3b3e3cab69fa0eb0a0d7ff77845b66e0fc3aa7a685c289ad003e8077b0178 ${POOL}/u/util-linux/util-linux-extra_2.38.1-5+deb12u4_amd64.deb /
ADD --checksum=sha256:ad9f1ea0537a32c9eaecc619563a9db596a5dee33afce8393b1083f22d301e1d ${POOL}/z/zlib/zlib1g_1.2.13.dfsg-1+deb12u1_amd64.deb /

FROM debian:bookworm-slim@sha256:a3bba7dc7dbcc1f37c2856c51fc9a7fac96608f50cb87b1b4e4d8b8c85ae988e

RUN --network=none --mount=from=patches,target=/patches \
    DEBIAN_FRONTEND=noninteractive apt-get install -y --no-remove --no-install-recommends /patches/*.deb \
    && audit="$(dpkg --audit)" && test -z "$audit"

ARG VERSION
ARG SOURCE_REVISION

LABEL org.opencontainers.image.revision="${SOURCE_REVISION}" \
      org.opencontainers.image.source="https://github.com/pishen12138/go-file" \
      org.opencontainers.image.version="${VERSION}"

COPY build/go-file /go-file
COPY LICENSE /licenses/LICENSE
COPY docs/legal/ /licenses/docs/legal/
COPY docs/governance/debian-runtime-packages.lock /licenses/docs/governance/debian-runtime-packages.lock

RUN test "$(/go-file --version)" = "go-file ${VERSION} (${SOURCE_REVISION})"

ENV TZ=UTC

RUN mkdir -p /data/intake /run/secrets/gfp /run/mysql-ca \
    && chown -R 65532:65532 /data \
    && chmod 0700 /data /data/intake \
    && chmod 0555 /run/secrets/gfp /run/mysql-ca

USER 65532:65532
WORKDIR /data
EXPOSE 3000
ENTRYPOINT ["/go-file"]
