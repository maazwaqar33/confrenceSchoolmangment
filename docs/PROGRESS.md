# Progress

## December 10–11, 2026 — Phase 0 feasibility

**Status: partial.** The loopback signaling and synthetic forwarding gates passed. The physical tablet, managed-device, LAN isolation and production supply-chain gates remain open. The [Phase 0 review](PHASE-0.md) records acceptance criteria, the compatibility and license matrix, the risk register, reproduction steps and the Phase 1 proposal.

### Changes

- Initialized local `main` and set `origin` to the repository supplied by the owner. The remote ref query returned no refs.
- Added a digest-pinned Compose lab with a single LiveKit SFU, Nginx TLS/WSS, local STUN/TURN, disposable credentials and a private lab CA. Nginx exposes RTC signaling while keeping the room administration API internal. The default published ports bind to loopback.
- Added a Kotlin/Compose Android screen-share probe with permission-gated sharing, Android system consent, explicit connect/leave controls and a debug-only trust anchor. The probe opens no camera or microphone tracks. A configuration change ends the lab session.
- Recorded the [lab decision](decisions/0001-phase-0-media-lab.md). The architecture and visual references continue to guide future phase work.

### Checks and evidence

| Check | Observed result |
| --- | --- |
| `docker compose -f feasibility/media/compose.yaml config --quiet` and `docker compose ... exec -T gateway nginx -t` | Passed. Both pinned images started with the preloaded-image policy. |
| `node --check` on all three lab scripts and `node --test feasibility/media/smoke.test.mjs` | Passed. Nine tests covered trusted HTTPS and WSS, untrusted CA and hostname mismatch, rejected token types and the hidden room service. The expired test token is outside verifier clock skew. |
| LiveKit CLI 3.0.0, one H.264 publisher and one subscriber, 10 seconds | Passed. One track, 1.1 Mbps, zero reported lost packets. |
| LiveKit CLI 3.0.0, one H.264 publisher and 30 subscribers, 55 seconds | Passed. 30/30 subscriptions, 39.8 Mbps aggregate, 1.3 Mbps per subscriber average, 0% reported packet loss and zero subscriber errors. |
| `gradle -p feasibility/android --offline --no-daemon assembleDebug lintDebug testDebugUnitTest connectedDebugAndroidTest` | Built the API 29-minimum debug APK from the staged SDK and dependency cache. Lint completed with zero errors and six warnings. The JVM test task had no sources. |
| `gradle -p feasibility/android --no-daemon lintDebug connectedDebugAndroidTest` | One test passed, zero failed or skipped, on an Android 16/API 36 x86_64 emulator. It checked that sharing starts disabled and remains off when a cleartext address is entered. The initial run failed inside Espresso input setup. Pinning Espresso 3.7.0 in the test classpath fixed it without changing the assertions. [AndroidX Test release notes](https://developer.android.com/jetpack/androidx/releases/test) |
| Android visual review | Installed and ran the final APK in [portrait](evidence/phase0-android-portrait.png) at 1080×2400 and [landscape](evidence/phase0-android-landscape.png) at 2400×1080. Corrected status-bar icon contrast after inspecting the first renders. |
| Android room join and capture denial | Joined the local SFU using trusted WSS and a time-limited screen token. Declined Android's capture dialog through the system UI. The app stayed connected and [displayed that screen sharing was off](evidence/phase0-android-capture-declined.png). |
| Android single-app projection and stop | The first grant exposed a foreground-service notification crash caused by a missing app icon. After adding the icon, granted the Android system dialog for the synthetic probe window. The SFU listed a `SCREEN_SHARE` track, both the Android system and the [probe displayed active capture](evidence/phase0-android-sharing.png), and the Android system confirmed projection release after Stop sharing. |
| Trivy 0.77.0 vulnerabilities and licenses for the two pinned media images | Scan completed. LiveKit returned eight package findings in Go 1.27.4 and `golang.org/x/net` 0.63.0 with `UNKNOWN` severity. Nginx's Alpine image returned three high BusyBox subpackage findings for CVE-2026-140044 and one medium zlib finding for CVE-2026-4738. The slim Alpine variant reported the same findings. The Debian alternative's OS scan reported one critical and 67 high package findings. Retained the original pins for the loopback lab. Image remediation and full notices/license approval remain open. |
| `git diff --cached --check` and Gitleaks 8.30.1 `git --staged --redact` | Passed. Staged sources contained no detected secrets. Generated CA keys, tokens, dependency caches and machine-specific raw reports are ignored. |

### SFU CPU and working set

Windows host with Intel Core i5-12500T, Linux Docker Desktop VM with 12 logical CPUs and about 15.5 GiB RAM. The synthetic load runner shared the SFU's network namespace. CPU uses the Docker scale where 100% represents one logical core. p95 uses nearest rank.

| Workload | Samples | CPU median / p95 | Working set median / p95 |
| --- | ---: | ---: | ---: |
| Idle | 8 | 0.03% / 0.04% | 50.23 / 50.41 MiB |
| Active, 1 publisher and 30 subscribers | 20 | 13.31% / 14.63% | 113.10 / 113.40 MiB |

### Open gates

- **NOT RUN** on physical hardware. API 29, current stable Android, low-RAM ARM64 tablets, managed-device release and recovery, projector/browser rendering, glass-to-glass latency, frame drops, tablet CPU/RAM, battery, temperature and extended soak. Follow the physical-bench procedure in the [Phase 0 review](PHASE-0.md).
- **NOT RUN** on an isolated physical LAN with WAN disconnected. Verify local DNS, trust, negotiated media, reconnect and the absence of external traffic at the bench router.
- **NOT RUN** for product cross-class authorization and protected-track delivery. The lab exercises the SFU token gate. A live unauthorized publish/subscribe attempt, revocation, and receiver identity isolation still need dedicated evidence.
- Product builds, database authorization and restore tests, Go static checks and web UI tests belong to later approved phases. Android dependency notices, a full SBOM, vulnerability review and the owner-selected product license are open.

## December 11, 2026 — Phase 2 accounts and classrooms

**Status: backend implemented and locally verified.** The owner approved this phase with physical feasibility testing deferred. The scope includes the Go HTTPS service, PostgreSQL schema and local test deployment required for Phase 2. Phase 1 client shells and general CI remain pending. See the [local test guide](PHASE-2.md), [API contract](../contracts/openapi/phase2.yaml), and [decision record](decisions/0002-phase-2-auth-classrooms.md).

### Delivered

- Local account bootstrap, provisioning, sign-in, account disablement, expiring sessions and logout with Argon2id and hashed bearer tokens.
- Administrator-managed classroom membership with server-side checks for teachers, students and displays. Active sessions and attendance are idempotent. An end request for an older session leaves its replacement active.
- Student-bound single-use enrollment, standard-mode device credentials, device revocation and transactional audit events for privileged changes.
- Separate database owner and API roles, a verified TLS configuration, repeatable migrations, a hardened PostgreSQL lab image and an executable HTTPS smoke test.

### Verification

| Check | Observed result |
| --- | --- |
| Offline Go builds, `go fmt`, `go vet`, `go mod verify` | Passed. Go 1.27.5 built the Windows and Linux amd64 server from staged modules. The launcher was verified from the Windows workspace path containing a space. |
| `go test -count=1 -v ./...` and Linux `go test -race -count=1 -v ./...` | Passed on Windows and WSL against a fresh PostgreSQL 18.7 lab. Eight concurrent start requests produced one session. Eight concurrent redemptions produced one device. The suite covered cross-class access, role separation, code expiry and replay, revocation, idempotency and audit permissions. |
| Standalone HTTPS with `deployment/phase2/smoke.mjs` | Passed. The separate API process rejected the untrusted CA and a mismatched hostname. PostgreSQL rejected plaintext TCP. HTTPS smoke exercised login, class access, attendance, enrollment, replay, revocation, session end and logout. |
| Compose and schema setup | Compose configuration validated. Built and scanned the hardened image, initialized a fresh database, ran the migration twice, and bootstrapped `admin` with the generated password file. |
| Backup and restore | `pg_dump -Fc` and `pg_restore --exit-on-error --single-transaction` restored the synthetic database to a temporary database. Row counts and content digests matched across all ten tables, including 20 accounts and 88 audit events. |
| OpenAPI and Node tools | Redocly CLI 2.90.0 validated the contract. `node --check` passed on the lab scripts. |
| Supply chain | `govulncheck` 1.11.0 reported no vulnerabilities in the Go module. Trivy 0.77.0 reported zero findings in hardened image `sha256:6a55e192101c6acd96a6c266c1901869c4b8e40d4da3025df38a813f485ebd43` with the staged database. Generated CycloneDX inventories for the Go module and image in the ignored `.phase2-tools/` folder. |
| Staged diff and secrets | `git diff --cached --check` passed. Gitleaks 8.30.1 reported no leaks. Verified LF checkout attributes for the database scripts and checksummed migrations. |

### Local baseline

The Windows host used an Intel Core i5-12500T with 12 logical CPUs and PostgreSQL in the Linux Docker VM. The loopback Node client reused TLS connections for the final sample. p95 uses nearest rank. These figures cover the local API workload.

| Operation | Samples | Median | p95 |
| --- | ---: | ---: | ---: |
| Login | 4 | 24.89 ms | 28.86 ms |
| Read active session, six concurrent clients per batch | 30 | 5.68 ms | 20.94 ms |
| Idempotent attendance, sequential | 30 | 4.85 ms | 6.05 ms |

The warmed API process had a 77.02 MiB working set before the 0.61-second smoke run and 77.16 MiB after it. Its lifetime peak reached 78.02 MiB. Measured API CPU averaged 43.51% of one logical core during that sample. The preceding 0.8-second idle sample recorded 0% at the host timer resolution. Three Argon2id benchmark runs averaged 19.60–23.33 ms per verification, with about 19.0 MiB allocated per operation.

### Open verification

- **NOT RUN** on a physical LAN with WAN disconnected. Follow the test guide to configure a LAN certificate and listener on an isolated bench, then rerun the smoke from a separate client with the WAN uplink removed.
- The earlier physical tablet, projector and managed-device feasibility gates remain open. Phase 2 is exercised through the versioned HTTPS API. Client integration belongs to the pending app-shell work.
- The restore rehearsal used synthetic data. Production release still needs institution-controlled encrypted backup storage, retention, license approval and an independent restore rehearsal.

## December 11, 2026 — Git publication checks

Expanded `.gitignore` coverage for local environment files, database password files, private keys, signing stores and lab database dumps. Generated lab state and tool output remain ignored. Verified that environment examples, Compose files and SQL migrations can still be tracked.

Before publication, Gitleaks 8.30.1 found no secrets in the reachable project history. An independent Git object check found no copies of the local generated credentials, PEM private keys, or private lab artifact paths. Reviewed the checked-in emulator screenshots and verified they contained no embedded text or EXIF metadata.

## December 13, 2026 — Resume latest GitHub code on the emulator

Compared the clean local checkout with GitHub `main`. Both pointed to `dbe3dee58eda76e61aa9b8871b4797ec7550b86d`. Reviewed the six Markdown files and the four checked-in Android evidence images under `docs`. All 15 local Markdown links resolved. Gitleaks found no secrets across the three commits at the tested revision.

| Check | Observed result |
| --- | --- |
| Phase 2 offline build, `go vet`, PostgreSQL integration tests, `go mod verify` and Linux `go test -race` | Passed. The Windows executable identifies the tested GitHub revision and records `vcs.modified=false`. The resumed PostgreSQL service reported healthy. |
| Phase 2 `node deployment/phase2/smoke.mjs` and HTTPS readiness | Passed. Login, session access, attendance, enrollment, replay denial, revocation and logout worked through the standalone API. The trusted request to `/healthz` returned HTTP 200. |
| Phase 0 Compose, Nginx and `node --test feasibility/media/smoke.test.mjs` | Passed. Nine TLS, WebSocket and authorization checks passed with the media lab bound to loopback. |
| Android Gradle build, lint and connected Compose test | Passed on `emulator-5554`, Android 16/API 36. Lint reported zero errors and six warnings. The JVM unit-test task had no sources. One Compose test passed with zero failures or skips. |
| Android capture consent and release | Declining the system dialog kept sharing off. Granting consent for the synthetic app window displayed the Android capture indicator and published a `SCREEN_SHARE` track. After tapping Stop sharing, the app showed sharing off and LiveKit removed the track. The first room-inspection helper timed out. The retry used the existing gateway's HTTP client on the private Docker network. |
| Android rendered layouts | Inspected the focused app in portrait at 1080×2400 and landscape at 2400×1080. This run’s screenshots are stored locally under the ignored `.phase0-tools/resume-2026-12-13/` directory. |

The Phase 2 API remains running at `https://127.0.0.1:8444`. The Android feasibility probe is open and connected to the synthetic room at `wss://10.0.2.2:8443` with screen sharing off. The [Phase 0 guide](PHASE-0.md) covers issuing a disposable room token. The [Phase 2 guide](PHASE-2.md) covers the independent accounts and classrooms API.

The physical USB device was unused. Physical Android compatibility, managed-device recovery, real projector latency, battery and temperature, and the WAN-disconnected LAN checks remain open. Reproduce those on the physical bench using the [Phase 0 procedure](PHASE-0.md#reproduce-the-lab).
