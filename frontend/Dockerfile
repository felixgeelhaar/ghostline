FROM node:26.14.0-trixie-slim@sha256:0266f6c9d930c7e62881a56f737231ea23fc02b0e96703da0784a09032f71389
LABEL maintainer="Ghostline maintainers"
WORKDIR /app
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
COPY --chown=node:node package*.json ./
RUN chown node:node /app
USER node
RUN npm ci
COPY --chown=node:node . .
EXPOSE 5173
HEALTHCHECK --interval=10s --timeout=3s --retries=6 --start-period=10s CMD node -e "fetch('http://127.0.0.1:5173').then(r=>process.exit(r.ok?0:1)).catch(()=>process.exit(1))"
CMD ["npm", "run", "dev", "--", "--host", "0.0.0.0"]
