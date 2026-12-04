# Temporary Nox release exception

**Approved:** 2026-11-13 (amended 2026-11-17, 2026-11-24, 2026-11-30 and 2026-12-04)
**Review by:** 2026-12-15 for the Node OpenSSL and trixie OpenSSL/libzstd/shadow entries
**Tracked follow-up:** [#45](https://github.com/felixgeelhaar/ghostline/issues/45) and [#204](https://github.com/felixgeelhaar/ghostline/issues/204) (Node OpenSSL), [#187](https://github.com/felixgeelhaar/ghostline/issues/187) (trixie libzstd/shadow)

## Accepted interim risk

Nox reports four medium-severity advisories for OpenSSL 3.5.9 bundled with the frontend's Node runtime: CVE-2026-95691, CVE-2026-95692, CVE-2026-88823, and CVE-2026-88822. The findings identify an affected version, but Nox cannot establish whether Ghostline reaches the vulnerable code paths. This exception records unresolved risk; it does not mean the advisories are fixed or proven unreachable.

The frontend development image was pinned to `node:22.23.5-alpine3.24` when this exception was created. Nox scanned that image and still reported OpenSSL 3.5.9. Updating the operating-system OpenSSL package alone does not replace the OpenSSL bundled in Node. The frontend development image and production build now use the pinned `node:26.13.1-bookworm-slim` digest, the current Node LTS line. A fresh tracked Nox scan must establish whether this runtime clears the OpenSSL advisories; retain the exception until the scan confirms that it does. The final production image is built from `scratch` and does not include the Node builder image. The production builder's OpenSSL findings remain visible in Nox and are not covered by this exception.

## Go builder image and the zlib alert

The Node images moved to the pinned `node:26.13.1-bookworm-slim` digest, and a tracked Nox scan no longer reports the Alpine zlib alert for them. The Go images stay on the pinned `golang:1.27.4-alpine` digest. A Debian `golang:1.27.4-bookworm` builder was tried, but a tracked Nox scan with vulnerability lookups available reported 229 critical or high Debian package advisories in it, against none for the Alpine image.

Nox still reports ALPINE-CVE-2026-4738 (medium, zlib 1.3.2-r1) for the Alpine Go image in `Dockerfile` and `Dockerfile.dev`. In `Dockerfile` it is the build stage only: the statically linked binary is copied into a `scratch` image that contains no zlib. `Dockerfile.dev` runs from that image, so it installs `zlib>=1.4-r0` and fails the build if the fixed package is unavailable; Nox inventories the base image, not the built one. The maintainer decided on PR #62 (2026-11-18) to baseline both findings in `.nox/baseline.json`: the `Dockerfile` entry keeps the fingerprint already approved on `main`, and `Dockerfile.dev` gets its own. Remove both when the pinned Go Alpine digest ships zlib 1.4-r0 or later. No supported `golang:1.27.4-alpine` digest did on 2026-11-18.

## Amendment: 2026-11-17

The maintainer explicitly extended this exception ([decision](https://github.com/felixgeelhaar/ghostline/issues/45#issuecomment-6960376515)) after Nox reported three more advisories that have no available fix:

| Fingerprint | Advisory | Location | Status on 2026-11-17 |
|---|---|---|---|
| `6d7de04ef2452a7d66a9403cc17b38d572628df7cfcba7b84d6247e68e253540` | CVE-2026-124709 (high), OpenSSL 3.5.9 | `frontend/Dockerfile` | No supported Node release (22.23.5, 24.22.3, 26.13.1) and no Alpine v3.24 `libssl3` package ships OpenSSL 3.5.10 |
| `95bf7d85016061671297507f50d7548e02acb780b350df0bc615d0767279122e` | CVE-2026-35190 (medium), OpenSSL 3.5.9 | `frontend/Dockerfile` | Same as above |
| `7bfac57a77d7f0d83c2bb31b2c0bbf1b8dde061a0c1b5152318becb5fa1176b5` | GHSA-fc5q-39xc-vjpf (high), picomatch 4.0.7 | `frontend/package-lock.json` | No patched picomatch release; the affected range is `<= 4.0.7` |

The two OpenSSL advisories join the original four under the same boundary and review date. picomatch is a build- and dev-time dependency of vite, vitest, tinyglobby, fdir and @vue/language-core. It matches glob patterns from repository configuration, not request input. Reachability with attacker-controlled patterns is not established. As with the original four, the amendment records accepted risk; it does not mean the advisories are fixed or unreachable.

## Amendment: 2026-11-18, Alpine OpenSSL in the Go image

Since the evening of 2026-11-18, Nox reports four high Alpine advisories for OpenSSL 3.5.9-r0 in the pinned `golang:1.27.4-alpine` image: ALPINE-CVE-2026-95691, ALPINE-CVE-2026-95692, ALPINE-CVE-2026-88823 and ALPINE-CVE-2026-107496. Each appears in `Dockerfile` and `Dockerfile.dev`, so there are 8 findings. Alpine v3.24 ships the fix in 3.5.9-r1, but no `golang` Alpine digest includes it yet.

In `Dockerfile` the image is the backend build stage only: the `CGO_ENABLED=0` binary is copied into a `scratch` image that contains no OpenSSL. `Dockerfile.dev` runs from the image, so it installs `libssl3` and `libcrypto3` 3.5.9-r1 or later and fails the build if they are unavailable. Nox inventories the base image, not the built one, so the findings remain.

The maintainer decided to baseline the 8 fingerprints in `.nox/baseline.json`, tracked in [issue #78](https://github.com/felixgeelhaar/ghostline/issues/78), with a review date of 2026-11-25. Remove them when the pinned Go Alpine digest ships OpenSSL 3.5.9-r1 or later. This records accepted risk; it does not mean the advisories are fixed in the base image.

## Amendment: 2026-11-24, Node OpenSSL renewed

The review date of 2026-11-20 passed with the exit criteria unmet: `node:22-bookworm-slim` (22.23.5), `node:24-bookworm-slim` (24.22.3) and `node:26-bookworm-slim` (26.13.1) all still report `process.versions.openssl` = 3.5.9 on 2026-11-24. The same day Nox reported three more OpenSSL 3.5.9 advisories for `frontend/Dockerfile`. The maintainer renewed the Node OpenSSL exception through **2026-12-01** and extended it to them ([record](https://github.com/felixgeelhaar/ghostline/issues/45#issuecomment-7140671045)):

| Fingerprint | Advisory | Location |
|---|---|---|
| `40dc13192ffa4feaa2b86d279ea3f4b468fe018fd88adbdbb1220ead3eca5ce6` | CVE-2026-121482 (high), OpenSSL 3.5.9 | `frontend/Dockerfile` |
| `e939dc4b185eb989a8d591dc046b0d26101984fecfcba91f2b832cd7e1b295d1` | CVE-2026-107494 (high), OpenSSL 3.5.9 | `frontend/Dockerfile` |
| `1ffe1dd3fb73e19929b154bd31d668c919dbf61848f01bbfb6e987b6915dbe83` | CVE-2026-84785 (medium), OpenSSL 3.5.9, added later the same day ([#145](https://github.com/felixgeelhaar/ghostline/issues/145)) | `frontend/Dockerfile` |

The six earlier Node OpenSSL entries carry the renewal in their baseline reasons. In the production `Dockerfile`, Node runs only in the `frontend-build` stage and the runtime image is `FROM scratch`; `frontend/Dockerfile` is the local Compose development image. Reachability is undetermined. The same day the maintainer also renewed the picomatch entry from 2026-11-17 (GHSA-fc5q-39xc-vjpf) through 2026-12-01, because npm still lists 4.0.7 as the newest release; its boundary is unchanged.

## Amendment: 2026-11-28, base images (issue #99)

- **Node:** the Node stages moved from `node:26.13.1-bookworm-slim` to the current `node:26.13.1-trixie-slim` digest. Trixie ships PAM 1.7.0, so DEBIAN-CVE-2025-6020 (high, #159) and the bookworm PAM and libzstd advisories (#161, #162, #170) are gone from the tracked scan, and the PAM baseline entry and the in-build PAM upgrade were removed. Trixie's libzstd and shadow advisories (DSA-6657-1, DSA-6661-1; medium) are fixed in trixie-security, and both Node stages install `+deb13u1` and fail the build without it. Nox still reports them against the base digest. Node's bundled OpenSSL is still 3.5.9, so the Node OpenSSL exception above is unchanged.
- **Go** (superseded on 2026-11-29, below): both Go stages pin `golang:1.27.4-alpine3.24` at its current digest. That digest still ships OpenSSL 3.5.9-r0 and zlib 1.3.2-r1, so both stages install `libssl3`/`libcrypto3` >= 3.5.9-r1 and `zlib` >= 1.4-r0 and fail the build without them. Alpine's security database lists five fixed OpenSSL advisories in 3.5.9-r1: CVE-2026-88822, -88823, -95691, -95692 and -107496. The production build stage now does this too, not only `Dockerfile.dev`. Nox still reports the base digest's versions, so the existing #58 and #78 baseline entries stay until a `golang` Alpine digest ships the fixes.
- The production image is `scratch` and ships none of these packages (`docs/threat-model.md`).

## Amendment: 2026-11-29, Go stages move to trixie (issues #58, #78)

On 2026-11-29 no `golang` Alpine digest shipped the fixes: `golang:1.27.4-alpine3.24`, `golang:1.27-alpine` and `golang:alpine` all resolved to `sha256:70bd7dde…`, which has zlib 1.3.2-r1 and OpenSSL 3.5.9-r0. `alpine:3.24` had the same versions, and `alpine:edge` had older ones. So both Go stages (`Dockerfile` backend-build, `Dockerfile.dev`) moved to `golang:1.27.4-trixie@sha256:43098554…`. That image ships zlib `1:1.3.dfsg+really1.3.1-1+deb13u1` and OpenSSL `3.5.9-1~deb13u1`, and a tracked Nox scan reports neither. Like the Node stage, both stages install libzstd and shadow `+deb13u1` (DSA-6657-1, DSA-6661-1) and fail the build without them.

- The Alpine zlib alert ([section above](#go-builder-image-and-the-zlib-alert), #58) and the Alpine OpenSSL advisories ([Amendment: 2026-11-18](#amendment-2026-11-18-alpine-openssl-in-the-go-image), #78; ALPINE-CVE-2026-88822 in #80 and #81) are gone from the tracked scan. Their 10 baseline entries matched nothing and were removed, so those sections are history.
- `nox ci-gate`: 0 net-new critical or high findings. Nox still reports the trixie libzstd and shadow advisories against the base digests (medium). The built images carry `+deb13u1`.
- The production image is still `scratch` with the same three paths (`/ghostline`, the CA bundle, `/app/frontend/dist`). Its `/api/health` and `ghostline healthcheck` pass.

### Issue dispositions (2026-11-29)

This change resolves #58, #78, #80 and #81, and closes #43, #159, #161, #162 and #170. One stays open:

| Issue | Why it stays open | Baseline record |
| --- | --- | --- |
| [#45](https://github.com/felixgeelhaar/ghostline/issues/45) | Node 26.13.1 still bundles OpenSSL 3.5.9. The exception was renewed on 2026-11-30 (see below). | [Amendment: 2026-11-30](#amendment-2026-11-30-node-openssl-renewed-trixie-baselined) |

## Amendment: 2026-11-30, Node OpenSSL renewed, trixie libzstd/shadow baselined

The 2026-12-01 review came early, because v0.1.0 is being cut. Neither exit criterion is met:
- The newest Node releases, 24.22.3 (LTS) and 26.13.1, both report `openssl` = 3.5.9 in nodejs.org's release index.
- `node:26-trixie-slim` and `golang:1.27-trixie` still resolve to the pinned digests (`abe7e5a8…`, `43098554…`). Those digests ship `libzstd1 1.5.7+dfsg-1` and `shadow 1:4.17.4-2`.

The maintainer decided on 2026-11-30:
- **Node OpenSSL:** the nine entries are renewed through **2026-12-15**, on the boundary above. Each entry's reason records the renewal.
- **Trixie libzstd and shadow:** 12 new medium entries cover DSA-6657-1 and DEBIAN-CVE-2026-124851 (libzstd), and DSA-6661-1 and DEBIAN-CVE-2026-135901 (shadow). Each advisory is recorded in `Dockerfile` (backend-build), `Dockerfile.dev` and `frontend/Dockerfile`. Review is due by **2026-12-15**, and the entries are tracked in [#187](https://github.com/felixgeelhaar/ghostline/issues/187), which replaces #174–#185. Every stage installs `+deb13u1` and its build fails without it. Only `Dockerfile` builds the production image, which is `FROM scratch`. The two development images run as built under Compose, so for them the mitigation is the installed fix alone. The entries record that the base digest still carries the advisories, not that the base is fixed. Remove them when a newer base digest ships the fix.
- **picomatch** (GHSA-fc5q-39xc-vjpf): GitHub withdrew the advisory on 2026-11-18 (`withdrawn_at` in the GitHub advisory API), and `npm audit` reports nothing for picomatch 4.0.7 (checked 2026-11-30). Nox 1.70.0 therefore no longer reports it, so its entry matches nothing. The withdrawal, not the scanner change, is why the exception ends. In the same change, the `Frontend checks` CI job gained `npm audit --audit-level=high`, so a reinstated or new npm advisory against the locked tree fails CI whatever Nox reports. It was removed together with the CI upgrade to Nox 1.70.0, because CI's older Nox might still have matched it. The two IAC-294 emptyDir false positives, which were to go once CI ran Nox 1.69.0 or later, were removed in the same change.

After this change, a tracked `nox` 1.70.0 scan reports no medium, high or critical finding outside the baseline.

## Amendment: 2026-12-04, Node OpenSSL DANE advisory

The [Nox scan of `ff78c63`](https://github.com/felixgeelhaar/ghostline/actions/runs/47268297644)
reports CVE-2026-84786 as High against the OpenSSL 3.5.9 bundled in the
pinned Node 26.13.1 image used by `frontend/Dockerfile`. The
[OpenSSL advisory](https://openssl-library.org/news/secadv/20261124.txt)
rates it Low and describes a crash in DANE-enabled TLS clients.
Inspection of [Node v26.13.1 source](https://github.com/nodejs/node/tree/v26.13.1/src)
found no calls enabling OpenSSL DANE in the TLS implementation. Node's
DNS code can resolve TLSA records independently of TLS verification.
Node 26.14.0, 24.23.0 and 22.23.5 still bundle OpenSSL 3.5.9 according
to the [Node release index](https://nodejs.org/dist/index.json).

On 2026-12-04 the maintainer approved a temporary exception for the single
fingerprint `6742cb9b8708faad03f4e4a5dde39de717c85c1fa4c0067de16c2bc1c9a1cae2`
in [#204](https://github.com/felixgeelhaar/ghostline/issues/204), with review due
by **2026-12-15**. The version in the base image is still affected. Remove the
entry when the pinned Node runtime ships OpenSSL 3.5.10 or later.

## Amendment: 2026-12-04, Debian and bundled Node OpenSSL

The maintainer approved the eight exact findings below, with review due by
**2026-12-15**. A tracked Nox 1.70.0 scan of the staged OpenSSL upgrade before
this amendment (tree `00d6781da14203f3a95c770686773f1962a2dd64`, based on
`ff78c63`) reported all eight as High.

| Dockerfile | Advisory | Fingerprint |
|---|---|---|
| `Dockerfile` | `DEBIAN-CVE-2026-107493` | `30c5ada29a6101c354e5d74f3aa9369560349118c95f444f9bbbd77129631b05` |
| `Dockerfile` | `DEBIAN-CVE-2026-88823` | `56813bc79c8c0ce917c233905bffa6a9a31fc408778b615ad7357e5868c344ae` |
| `Dockerfile.dev` | `DEBIAN-CVE-2026-107493` | `950378a5fd232a8e25ba9f3100a2e120d2b2b1cc81d650b21874f4a08165d2ab` |
| `Dockerfile.dev` | `DEBIAN-CVE-2026-88823` | `beb5fc95cb65655b6da893a5e061ed66be6195cb82acd69cb7eb913fb4e562fc` |
| `frontend/Dockerfile` | `CVE-2026-107493` | `39bb315f3a66f7e2f790cc1c56a18bc47eb85176851e680d202283735aed43ea` |
| `frontend/Dockerfile` | `CVE-2026-107496` | `b737ba674d4404d348af333d8e2d1a6575b3ae2acc11e7db42d94e1657e221f1` |
| `frontend/Dockerfile` | `DEBIAN-CVE-2026-107493` | `3fabcd50fe3724ae9ad7e8250a57fa7ac8516ce26b3c7c195cfb41fd7531b08b` |
| `frontend/Dockerfile` | `DEBIAN-CVE-2026-88823` | `2212b2e15c45bd43b45c3953d04d287dfc35734b158ad3e1dc40083b0680184a` |

Debian's [DSA-6682-1](https://security-tracker.debian.org/tracker/CVE-2026-107493) fixes
six findings across the pinned base images. All four ARM64 build and
development stages installed `3.5.10-1~deb13u1` or later for the Debian
OpenSSL packages. Nox inventories the `FROM` digest. Remove each of the six
Debian entries when the pinned base contains the fix and a fresh scan clears it.

The two bundled Node findings still apply to OpenSSL 3.5.9. OpenSSL rates
both Low and describes conditions involving a caller-supplied stack in the
PEM loader or an attacker-selected recipient certificate in CMS encryption.
Inspection of the pinned Node source found no calls to the affected APIs in
its TLS and crypto code. The final production image contains neither Node nor
OpenSSL. Remove the two entries once the pinned Node runtime bundles the
fix and a fresh scan clears them. See the [OpenSSL 3.5 advisories](https://openssl-library.org/news/vulnerabilities-3.5/).

## Amendment: 2026-12-04, additional Debian findings and base refresh

The maintainer approved these six additional Debian findings through the
same **2026-12-15** review date. They appeared in the tracked Mercurial patch
scan. The package check in each build stage requires the version that Debian
lists as fixed for both advisories. The Node-bundled CVE-2026-84786 exception
in #204 is a separate fingerprint.

| Dockerfile | Advisory | Fingerprint |
|---|---|---|
| `Dockerfile` | `DEBIAN-CVE-2026-124709` | `20cba9c88a6ba3e830387631bf7adcdd8c1cf406cddee8ddcd9edcdcfb1cd0e4` |
| `Dockerfile` | `DEBIAN-CVE-2026-84786` | `1a4c9b093d0f09e46622d8f661f3b6ebeac4f735354ffb84c0eb933569a6dd14` |
| `Dockerfile.dev` | `DEBIAN-CVE-2026-124709` | `6e72f81c82849262826539c43df7b31470a5663c40640711c0bce4b0f6d807c4` |
| `Dockerfile.dev` | `DEBIAN-CVE-2026-84786` | `9c00847e912d208d66c5df39b23bde729e02562ffd95fc63da032f7329508f8a` |
| `frontend/Dockerfile` | `DEBIAN-CVE-2026-124709` | `2a50a8173b983474d460067958bf5d5378c259209bcb085fe2088b2416cb1b09` |
| `frontend/Dockerfile` | `DEBIAN-CVE-2026-84786` | `4f167538a42b9caec063f71b0ce2eb8444ca1ed792afe771d847248b446b4312` |

On December 4 the Dockerfiles switched to the current Go 1.27.4 trixie
and Node 26.14.0 trixie-slim digests. Both base lines still ship Debian
OpenSSL `3.5.9-1~deb13u1`. Debian's security repository provides the fix
that the builds install. Node 26.14.0 still reports bundled OpenSSL 3.5.9.
Check the [Node security releases announced for December 9](https://nodejs.org/en/blog/vulnerability/december-2026-security-releases)
for the bundled fix. The announcement does not name its OpenSSL version.

## Amendment: 2026-12-04, hosted Debian OpenSSL findings

The maintainer approved the 15 exact High findings below, with review due by
**2026-12-15**. The [hosted Nox scan](https://github.com/felixgeelhaar/ghostline/actions/runs/47299472347)
of `35357a8bb3464cbb655ec1172b091ebb5337220f` in [PR #205](https://github.com/felixgeelhaar/ghostline/pull/205)
reports Debian OpenSSL `3.5.9-1~deb13u1` in the pinned base images.
Each build installs and verifies `3.5.10-1~deb13u1` or later before
installing dependencies. [DSA-6682-1](https://security-tracker.debian.org/tracker/DSA-6682-1)
covers all five advisories. Remove these entries once the pinned base
images ship the fix and a fresh tracked Nox scan clears the findings.

| Advisory | Dockerfile | Fingerprint |
|---|---|---|
| `DEBIAN-CVE-2026-107494` | `Dockerfile` | `877b818b8ce254d0f5f0a54ff14585a619aa483daf473244c0e951356c9c886e` |
| `DEBIAN-CVE-2026-107494` | `Dockerfile.dev` | `e83a895ef6adbf98172598063f21e7deda025e6c5713450ad6f26ea1ba348752` |
| `DEBIAN-CVE-2026-107494` | `frontend/Dockerfile` | `d2895a97b0386ef50ebbe1df1849b151cdecf19792f58f3c8555a4af0b5c04b7` |
| `DEBIAN-CVE-2026-107496` | `Dockerfile` | `b02b6d0e2fd634c0ae849f1aca53d0a73ac89f5607e375cf9627b966362d1901` |
| `DEBIAN-CVE-2026-107496` | `Dockerfile.dev` | `54e31da73f133f8442136398e2cf381710f849141664d02c4eed4f2d2fb5be75` |
| `DEBIAN-CVE-2026-107496` | `frontend/Dockerfile` | `636202bb6d916e5b51a8c7d5c173cbf1b8160ba0ef723d56077fcd180cdeb98f` |
| `DEBIAN-CVE-2026-121482` | `Dockerfile` | `9bacb4cc6ae10de9e717f6c08f177d5d52ce82c1276d69157d0222279699aa9b` |
| `DEBIAN-CVE-2026-121482` | `Dockerfile.dev` | `3e4857ebb0306de127a8d6a27f696750ddd654378c58b744520ecc26534c27e3` |
| `DEBIAN-CVE-2026-121482` | `frontend/Dockerfile` | `829e8da7b6073c2b21cd3ba32b8271a7b904c8a637dfd46baa15fafb30cc2ee1` |
| `DEBIAN-CVE-2026-95691` | `Dockerfile` | `241a86d99a8143ce20d6de035580959ab12d6ef014b6403cefecf5cc68a88e68` |
| `DEBIAN-CVE-2026-95691` | `Dockerfile.dev` | `cde0cacaa260893b4800633897b0429e7851c97ff92a363306f2b6a04b3a2445` |
| `DEBIAN-CVE-2026-95691` | `frontend/Dockerfile` | `2d9115f150cb84b59c184b9a39d5fe78942c2a5db46c4bae1c609c1ff8175166` |
| `DEBIAN-CVE-2026-95692` | `Dockerfile` | `bd072c9fa10e6cf153788764dc2b76858d5c7e0a91f3c276d6fe92c4046c96f5` |
| `DEBIAN-CVE-2026-95692` | `Dockerfile.dev` | `24967b2702c65a27b2da3cd2e3a70849a02b429ea4ee565fde5a20149346148f` |
| `DEBIAN-CVE-2026-95692` | `frontend/Dockerfile` | `d60dd6bc4cfdb2ca509b02de9a091d6e4ed24e53f163fa12b837089ddbef6942` |

## Exception boundary

The twelve Node OpenSSL entries are baselined in `.nox/baseline.json` through 2026-12-15. Nox baselines do not expire automatically. The maintainer must review this record and issues #45 and #204 by the review date, remove the Node OpenSSL entries as soon as a supported runtime with OpenSSL 3.5.10 or later is available, and seek a new explicit decision before extending the exception. The entries apply to `frontend/Dockerfile`.

This exception covers the twelve Node OpenSSL entries plus the 27 trixie OpenSSL entries (2026-12-04) and the 12 trixie libzstd/shadow entries (2026-11-30). Keep Nox and Warden enabled and preserve the scan output with the release evidence.

## Exit criteria

- A frontend-compatible, supported Node runtime includes OpenSSL 3.5.10 or later, or no longer includes the affected bundled OpenSSL.
- The image digest is pinned and verified.
- A fresh tracked Nox scan no longer reports the twelve bundled Node OpenSSL advisories.
- The twelve bundled Node OpenSSL entries are removed from `.nox/baseline.json`.
- For picomatch: **met on 2026-11-30.** The advisory was withdrawn, so no patched release is needed. A tracked Nox 1.70.0 scan and `npm audit` no longer report it, and its baseline entry is removed (see the 2026-11-30 amendment).
