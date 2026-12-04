# The frontend build output is static, and Go cross-compiles, so both build stages run on
# the build machine's platform; only the scratch runtime differs per target platform.
FROM --platform=$BUILDPLATFORM node:26.14.0-trixie-slim@sha256:0266f6c9d930c7e62881a56f737231ea23fc02b0e96703da0784a09032f71389 AS frontend-build
WORKDIR /src/frontend
# Upgrade the Debian packages before installing frontend dependencies. Debian's
# DSA-6682-1 fixes the system OpenSSL libraries; Node bundles its own OpenSSL.
# DSA-6657-1 and DSA-6661-1 fix libzstd and shadow, respectively.
RUN apt-get update \
 && apt-get install -y --no-install-recommends --only-upgrade \
      libssl3t64 libzstd1 login.defs openssl-provider-legacy passwd \
 && dpkg --compare-versions "$(dpkg-query -W -f='${Version}' libssl3t64)" ge 3.5.10-1~deb13u1 \
 && dpkg --compare-versions "$(dpkg-query -W -f='${Version}' openssl-provider-legacy)" ge 3.5.10-1~deb13u1 \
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

FROM --platform=$BUILDPLATFORM golang:1.27.4-trixie@sha256:0265811751813d84b20ece57dc7af6c2f9832595c5e8dc3d138f05aca9f9bf28 AS backend-build
ARG TARGETOS TARGETARCH
WORKDIR /src
# Upgrade Debian packages before downloading Go modules. DSA-6682-1 fixes
# OpenSSL, DSA-6679-1 fixes Mercurial, and DSA-6657-1 and DSA-6661-1 fix
# libzstd and shadow, respectively.
RUN apt-get update \
 && apt-get install -y --no-install-recommends --only-upgrade \
      libssl3t64 libzstd1 login.defs mercurial mercurial-common openssl openssl-provider-legacy passwd \
 && dpkg --compare-versions "$(dpkg-query -W -f='${Version}' libssl3t64)" ge 3.5.10-1~deb13u1 \
 && dpkg --compare-versions "$(dpkg-query -W -f='${Version}' openssl)" ge 3.5.10-1~deb13u1 \
 && dpkg --compare-versions "$(dpkg-query -W -f='${Version}' openssl-provider-legacy)" ge 3.5.10-1~deb13u1 \
 && dpkg --compare-versions "$(dpkg-query -W -f='${Version}' libzstd1)" ge 1.5.7+dfsg-1+deb13u1 \
 && dpkg --compare-versions "$(dpkg-query -W -f='${Version}' passwd)" ge 1:4.17.4-2+deb13u1 \
 && dpkg --compare-versions "$(dpkg-query -W -f='${Version}' mercurial)" ge 7.0.1-2+deb13u2 \
 && dpkg --compare-versions "$(dpkg-query -W -f='${Version}' mercurial-common)" ge 7.0.1-2+deb13u2 \
 && rm -rf /var/lib/apt/lists/*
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
