# Cluster deployment

Ghostline runs on the maintainer's k3s cluster at <https://ghostline.felixgeelhaar.de>, delivered by [rollops](https://go.klarlabs.de/rollops). rollopsd watches this repository's `.rollops/` directory and applies the Deployment, Service, Traefik middlewares and Ingress it defines. `deploy/kubernetes/ghostline.yaml` is the same set of manifests, plus the Namespace and its NetworkPolicy, for `kubectl apply` when rollopsd is down. `backend/deploy_manifest_test.go` fails CI when the two copies differ.

The general production rules in [hosted-deployment.md](hosted-deployment.md) apply here too: one instance, sign-in required, and secrets only through the environment.

## How it runs

| Concern | Setting |
|---|---|
| Image | Both release candidates and final releases use a hand-written deployment PR. Pin the verified release tag and digest in `.rollops/deploy-ghostline.yaml` and `deploy/kubernetes/ghostline.yaml`. The top-level RolloutConfig image is what rollopsd deploys. After a break-glass apply, set the running image to the tracked reference with `kubectl -n ghostline set image deployment/ghostline ghostline=<tracked image>`. |
| Instances | `replicas: 1` with a `Recreate` rollout. Sessions, OAuth state and rate windows live in memory, so two pods must never run at once. |
| Shutdown | `GHOSTLINE_SHUTDOWN_GRACE=25s` within `terminationGracePeriodSeconds: 30`. |
| TLS | cert-manager `letsencrypt-prod`; HTTP redirects to HTTPS; Traefik adds HSTS and a referrer policy. |
| Client IP | The app trusts Traefik's `X-Real-Ip` from the pod network `10.42.0.0/16`. The NetworkPolicy admits only Traefik's pods (`kube-system`, `app.kubernetes.io/name: traefik`), on port 8080 and on cert-manager's HTTP-01 solver port 8089, so no other pod can choose a rate-limit identity. |
| Request IDs | Traefik forwards a client's `X-Request-ID` unchanged, so the `edge-headers` middleware removes it and the app generates one. |
| Resources | Requests 25m CPU and 64 MiB; memory limit 384 MiB. The nodes run at 70–85% memory, so a one-time ResourceQuota and LimitRange also bound the whole namespace. |
| Security | Non-root user 65532, read-only root filesystem, no capabilities, `RuntimeDefault` seccomp, no service-account token. |

### Why deploy PRs are written by hand

Ghostline's `.rollops/deploy-ghostline.yaml` still configures `mode: minor` and
`writeback: pull-request`. On rollopsd v0.34.14, the image policy starts from
the reference in that file. It excludes pre-release tags from stable-version
selection. If the configured tag is a release candidate and the reference has a
digest pin, [the resolver](https://github.com/klarlabs-studio/rollops/blob/80fdd760786bb62d683edda03384d48028e32522/internal/reconcile/imageauto.go#L307-L404)
looks for a stable tag that points to **that same digest** before it can compare
versions. A candidate digest with no matching stable tag produces
`no semver tag for digest` and no image PR. The deployment reconciler still
applies Git's pinned image.

In [#193](https://github.com/felixgeelhaar/ghostline/issues/193), the digest
`sha256:23c73eb007ee68384639bb30ec274e16f472f8117bec1cb14171ca4c0fa288bd`
is the v0.1.0-rc.13 image index pinned in
[#186](https://github.com/felixgeelhaar/ghostline/pull/186). The error prints
the digest from the configuration being reconciled. The issue's 72-hour log
window included the rc.13 pin and the later hand-written final deploy.

| Time (UTC) | Source | Observed |
|---|---|---|
| 2026-11-30 08:31:30 | Archived rollopsd log | Last `no semver tag for digest` entry naming `sha256:23c73eb007ee` in the archive through December 1 |
| 2026-11-30 08:32:27 | GitHub [#190](https://github.com/felixgeelhaar/ghostline/pull/190), merge `da282da07b5f` | The Git pin changed to the v0.1.0 index `sha256:1ebf5064…` |
| 2026-11-30 08:33:59 | Archived rollopsd log | Image policy reported `ghostline=current(v0.1.0)` |
| 2026-12-01 06:57:48 and 20:15:11 | Archived rollopsd log and GitHub [#192](https://github.com/felixgeelhaar/ghostline/pull/192), [#198](https://github.com/felixgeelhaar/ghostline/pull/198) | The resolver error resumed on the next candidate pins, v0.2.0-rc.1 (`sha256:73fc73fb4765…`) and v0.2.0-rc.2 (`sha256:ff23d74ba553…`) |

Log source is Loki, `{namespace="rollops-system",app="rollopsd"}` filtered
to `image automation ghostline`, from 2026-11-29 11:00 through 2026-12-02
00:00 UTC. In those records the rc.13 message belongs to the old pin.

## One-time setup

1. **DNS:** point `ghostline.felixgeelhaar.de` at the cluster, as the other hosts are.
2. **GitHub OAuth App:** set the homepage to `https://ghostline.felixgeelhaar.de` and the callback to `https://ghostline.felixgeelhaar.de/auth/callback`.
3. **Namespace and policy** (engineer approval):

   ```sh
   kubectl apply -f deploy/kubernetes/ghostline.yaml -l ghostline.felixgeelhaar.de/setup=one-time
   ```

   This applies only the Namespace, NetworkPolicy, ResourceQuota and LimitRange, the documents carrying that label. rollopsd applies the rest.
4. **Secret.** The engineer creates it. Values go through stdin, never in command arguments or shell history; read each one from the secret manager:

   ```sh
   {
     printf 'GHOSTLINE_SESSION_SECRET=%s\n' "$(openssl rand -base64 48 | tr -d '\n')"
     printf 'GITHUB_OAUTH_CLIENT_ID=%s\n' "$(secret-manager read ghostline/github-oauth-client-id)"
     printf 'GITHUB_OAUTH_CLIENT_SECRET=%s\n' "$(secret-manager read ghostline/github-oauth-client-secret)"
     printf 'GHOSTLINE_ALLOWED_GITHUB_IDS=%s\n' "$(secret-manager read ghostline/allowed-github-ids)"
     printf 'GITHUB_TOKEN=%s\n' "$(secret-manager read ghostline/github-token)"
   } | kubectl -n ghostline create secret generic ghostline-env --from-env-file=/dev/stdin
   ```

   `printf` is a shell builtin, so the values never appear in a process list. Use a fine-grained `GITHUB_TOKEN` with read-only access to public repositories, and comma-separate multiple GitHub IDs.

5. **rollopsd access:** give the fg GitHub App (installation for `felixgeelhaar`) access to `felixgeelhaar/ghostline`. Then add this entry to the `rollopsd-watch` ConfigMap in `rollops-system`:

   ```json
   {"name":"ghostline","url":"https://github.com/felixgeelhaar/ghostline","branch":"main","path":".rollops","githubAppId":"4330615","githubInstallationId":"147373546","githubAppPrivateKeyFile":"/etc/rollops/git/github-app-fg.pem"}
   ```

## Check it

```sh
kubectl -n ghostline rollout status deployment/ghostline
curl -fsS https://ghostline.felixgeelhaar.de/api/health
curl -sI http://ghostline.felixgeelhaar.de | grep -i location    # https redirect
```

Sign in with a GitHub account (any account while open sign-in is on) and import a public pull request. The screenshot of that working page is the AGENTS.md rule 6 evidence for the release.

## Open sign-in

`GHOSTLINE_OPEN_SIGNIN` is `"true"` in both manifests, so any GitHub account can sign in (the engineer approved this as the follow-up to #126). Switching it off is a separate pull request that the engineer approves: change the value to `"false"` in `.rollops/deploy-ghostline.yaml` and `deploy/kubernetes/ghostline.yaml`, and update `TestDeploymentTurnsOpenSigninOn`. The allowlist stays in the secret, so with the flag off only the IDs in `GHOSTLINE_ALLOWED_GITHUB_IDS` can sign in again.

With open sign-in on:

- each user's GitHub reads use their own OAuth token (scope `read:user`, public data only), held in memory and dropped on sign-out, expiry or a restart; a session without its token gets `AUTH_REQUIRED` and signs in again rather than reading with the shared anonymous quota;
- API requests are limited per client address and per GitHub account (`RATE_LIMIT_REQUESTS` per `RATE_LIMIT_WINDOW` each);
- the namespace ResourceQuota still bounds the pod, so heavy use slows Ghostline down rather than spreading to the cluster.
