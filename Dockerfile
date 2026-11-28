# The frontend build output is static, and Go cross-compiles, so both build stages run on
# the build machine's platform; only the scratch runtime differs per target platform.
FROM --platform=$BUILDPLATFORM node:26.13.1-trixie-slim@sha256:abe7e5a82b61a8ef67b315b85497c9e65173387ccf2f4a029248184b8e020be5 AS frontend-build
WORKDIR /src/frontend
# The pinned Node trixie image still ships libzstd 1.5.7+dfsg-1 and shadow 1:4.17.4-2;
# trixie-security fixes them in +deb13u1 (DSA-6657-1, DSA-6661-1). Upgrade them here and
# fail the build if a fixed version is not installed.
RUN apt-get update \
 && apt-get install -y --no-install-recommends --only-upgrade libzstd1 login.defs passwd \
 && dpkg --compare-versions "$(dpkg-query -W -f='${Version}' libzstd1)" ge 1.5.7+dfsg-1+deb13u1 \
 && dpkg --compare-versions "$(dpkg-query -W -f='${Version}' passwd)" ge 1:4.17.4-2+deb13u1 \
 && rm -rf /var/lib/apt/lists/*
COPY --chown=65532:65532 frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY --chown=65532:65532 frontend/ ./
# The release tag shown in the footer; release.yml passes the validated tag, and any
# other build is labelled dev.
ARG GHOSTLINE_VERSION=dev
RUN VITE_GHOSTLINE_VERSION=$GHOSTLINE_VERSION npm run build

FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine3.24@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS backend-build
ARG TARGETOS TARGETARCH
WORKDIR /src
# The pinned Go image still ships zlib 1.3.2-r1 and OpenSSL 3.5.9-r0. Alpine v3.24 fixes
# ALPINE-CVE-2026-4738 in zlib 1.4-r0 and five OpenSSL advisories in 3.5.9-r1 (issue #78);
# the version constraints fail the build if a fixed package cannot be installed.
RUN apk add --no-cache 'zlib>=1.4-r0' 'libssl3>=3.5.9-r1' 'libcrypto3>=3.5.9-r1'
COPY --chown=65532:65532 go.mod go.sum ./
RUN go mod download
COPY --chown=65532:65532 backend ./backend
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/ghostline ./backend

FROM scratch AS runtime
LABEL maintainer="Ghostline maintainers"
WORKDIR /app
COPY --from=backend-build --chown=65532:65532 /out/ghostline /ghostline
COPY --from=backend-build --chown=65532:65532 /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=frontend-build --chown=65532:65532 /src/frontend/dist /app/frontend/dist
ENV HOST=0.0.0.0 PORT=8080 HOME=/tmp \
    GIN_MODE=release \
    GHOSTLINE_ENV=production GHOSTLINE_AUTH_MODE=required \
    GHOSTLINE_STATIC_DIR=/app/frontend/dist
USER 65532:65532
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --retries=6 --start-period=10s CMD ["/ghostline", "healthcheck"]
CMD ["/ghostline"]
