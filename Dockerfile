FROM debian:bookworm-slim@sha256:63a496b5d3b99214b39f5ed70eb71a61e590a77979c79cbee4faf991f8c0783e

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
