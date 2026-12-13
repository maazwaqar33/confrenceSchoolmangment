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

## December 13, 2026 — Native Linux and MySQL

**Status:** Phase 2 MySQL and native Linux workflows passed the local lab gates below. Institutional cutover and production verification are open. [Project checklist](CHECKLIST.md) · [Native Linux guide](NATIVE-LINUX.md) · [Architecture decision](decisions/0003-native-linux-mysql.md)

- Replaced PostgreSQL with MySQL Community Server and InnoDB in the Phase 2 backend. Preserved the REST contract, roster and device authorization, session idempotency, credential lifetimes and restricted audit writes. Separate schema and API accounts connect on a private Unix socket in the same-host deployment.
- Added native Linux provisioning, a systemd unit for the Go API and a container-free Nginx/LiveKit lab. Docker is optional for reproducing prior evidence. The old PostgreSQL lab remains available as a rollback source.
- Added a read-only PostgreSQL export and a transactional MySQL import for existing Phase 2 databases. Expanded Git ignore rules for MySQL DSNs, client option files, exports and backups.

| Check | Observed result |
| --- | --- |
| Go build, formatting, vet, unit tests and module verification | Passed. Built the backend for Windows and Linux with Go 1.27.5. |
| Linux `go -C server test -race -count=1 -v ./...` with real MySQL | Passed on Ubuntu 24.04 WSL with MySQL Community 8.0.46. Covered concurrent start and enrollment, expiry and revocation, login credential cap, rejected unsafe TCP TLS modes and denied audit deletion by the runtime account. Schema application was repeatable. |
| `node deployment/phase2/smoke.mjs` | Passed on the native WSL API at `https://127.0.0.1:18444`. MySQL used only the private socket. |
| Native Nginx config and `node --test feasibility/media/smoke.test.mjs` | Passed. Nine TLS, WebSocket and authorization checks on `https://127.0.0.1:18443`. Verified the upstream checksum of the Linux LiveKit 1.14.0 artifact. |
| Phase 2 PostgreSQL cutover rehearsal | Imported 297 synthetic rows across all nine data tables into a fresh MySQL schema. Repeat import against the populated schema failed at the empty-target guard. UTF-8 export produced the same SQL from the unchanged source. The legacy lab was preserved. |
| MySQL logical backup and restore | A single-transaction dump restored into a separate schema on the isolated instance. Ordered row data matched across all populated tables. |
| Dependency and secret checks | `govulncheck` reported no reachable Go vulnerabilities. The Trivy CycloneDX SBOM listed six backend components and zero vulnerabilities in the cached scan. Reviewed MPL-2.0 for the Go MySQL driver and BSD-3-Clause for its Go supporting modules. MySQL Community Server uses GPL-2.0. Git ignore checks passed, and Gitleaks found no secrets in the staged change or existing history. Production package and artifact security approval remains open. |

### Local performance

The same Node HTTPS smoke workload was run against the retained Windows API plus PostgreSQL lab and the native Ubuntu WSL API plus MySQL. These are single development runs on the same workstation. Database transport, server OS, warm-up and concurrent workloads differ.

| Operation | Samples | PostgreSQL median / p95 | MySQL median / p95 |
| --- | ---: | ---: | ---: |
| Login | 4 | 100.98 / 392.80 ms | 26.61 / 41.23 ms |
| Active-session read | 30 | 6.35 / 27.36 ms | 3.10 / 11.13 ms |
| Idempotent attendance | 30 | 4.77 / 7.49 ms | 2.55 / 3.19 ms |

Native LiveKit forwarded one synthetic H.264 track to all 30 subscribers for 55 seconds with 40.7 Mbps aggregate receive bitrate, 0% reported packet loss and zero subscriber errors. The original container lab recorded 39.8 Mbps with the same number of subscriptions and no reported loss. Near the end of the native workload, seven one-second process samples gave a median of 14% and p95 of 16% of one logical core. LiveKit process RSS was 158 MiB, compared with 89 MiB before the run. The earlier container sample used working set, so it cannot establish a memory saving against process RSS. MySQL RSS was approximately 427–428 MiB with a 64 MiB InnoDB buffer pool during the WSL samples. The Go API process RSS was 56 MiB. A matched-host comparison remains open.

### Open checks

MySQL 8.4 LTS package validation, positive verified MySQL TCP TLS, institution server installation and systemd restart, isolated WAN-disconnect, independent-host backup restore and production package vulnerability review were not run. Use the [native Linux guide](NATIVE-LINUX.md) for these checks. No Android UI changed in this task. Native media on a physical device, Wi-Fi frame drops, projector latency, battery and thermal measurements remain open under the [Phase 0 procedure](PHASE-0.md#reproduce-the-lab). The native test services used alternate ports while the previous lab was available.

## December 13, 2026 | Phase 3 conference access

**Status:** The server-side join feature passed local verification. Client controls and the production room lifecycle remain open. The [Phase 3 guide](PHASE-3.md) covers configuration and verification. The [checklist](CHECKLIST.md) tracks the remaining feature gates.

- Assigned teachers and students can request one-minute LiveKit credentials for their exact active classroom session. MySQL checks the roster and current session before signing. Tokens allow camera, microphone and subscriptions. They carry opaque room and participant identities, and responses use `Cache-Control: no-store`.
- Added the WSS configuration and OpenAPI operation. No database migration, runtime dependency or service was added. The feature is opt-in through a protected signing-credentials file. See the [decision record](decisions/0004-conference-credentials.md).

| Check | Observed result |
| --- | --- |
| Go format, vet, tests, module verification and Windows/Linux builds | Passed with Go 1.27.5. Unit coverage exercised invalid WSS configuration, credential expiry and room and participant grants. |
| MySQL integration and race suite | Passed against MySQL 8.0.46 on Ubuntu 24.04 WSL. Covered assigned roles, wrong classroom and session IDs, absent and device credentials, unsupported roles, removed membership, disabled accounts, ended sessions and disabled conference configuration. |
| HTTPS and native LiveKit WSS smoke | Passed with `node deployment/phase2/smoke.mjs`. Native API `18445`, native LiveKit 1.14.0 through Nginx `18443`. Both teacher and student bearer credentials reached the signaling service through the trusted lab CA. The existing accounts, enrollment and attendance checks and all nine Phase 0 signaling regression tests passed. |
| Two-client media probe | Passed with isolated Go SDK v2.20.1 test clients. A teacher and a student joined the same opaque room using the new API, observed the enforced publishing grants, and relayed synthetic VP8 and Opus RTP after explicit subscription. The first probe waited for the video announcement before sending the frames. The corrected probe sent frames while waiting for announcements and verified both streams. The local reproduction files are under the ignored `.phase2-tools/conference-client/` directory. |
| OpenAPI and supply chain | Redocly lint and Node syntax checks passed. `govulncheck` reported no reachable backend vulnerabilities. Gitleaks and the staged diff check passed. |

### Development measurements

In a matched back-to-back HTTPS smoke on the same WSL lab, the Phase 2 and conference-enabled APIs used the same MySQL instance. Results are median / p95, with nearest-rank p95. One earlier run showed a 39.57 ms attendance p95 while media test tooling was building. The repeated back-to-back run below recorded 3.22 ms.

| Request | Samples | Phase 2 | Conference enabled |
| --- | ---: | ---: | ---: |
| Login | 4 per build | 24.83 / 41.16 ms | 22.81 / 29.55 ms |
| Active session read | 30 per build | 2.54 / 10.27 ms | 2.75 / 9.99 ms |
| Idempotent attendance | 30 per build | 2.22 / 2.93 ms | 2.54 / 3.22 ms |
| Conference credential | 30 | Unavailable | 1.35 / 1.66 ms |

The Go signing benchmark measured 5.9 microseconds and about 4.4 KiB allocated per issuance operation on the Intel i5-12500T host, excluding MySQL and HTTPS. In one synthetic media run, the teacher and student SDK joins took 56 ms and 18 ms respectively. This is a same-host join sample.

**NOT RUN** on classroom hardware. Client UI, WAN-disconnected LAN, sustained audio/video, packet loss, resource use under class load, device temperature and battery checks stay open. Implement room eviction and reconnect enforcement for already-issued LiveKit credentials before institutional release. Retest with the [Phase 3 lab procedure](PHASE-3.md#verify).

## December 13, 2026 | Phase 4 projection lab

**Status:** Teacher-to-display projection is available for synthetic rehearsal. Phase 3 client controls, live revocation and hardware verification remain open. See the [Phase 4 guide](PHASE-4.md) and [project checklist](CHECKLIST.md).

- Added an opt-in projection credential for assigned teachers and displays in an active session. The API audits successful access and uses a room separate from conference audio/video. The teacher grant allows screen video only. The display grant is subscribe-only. New requests fail when the class session ends.
- Added a React/TypeScript projector receiver with a local production bundle, one selected screen track, full-screen display, and connection and error states. The page clears the submitted token, releases the selected track on disconnect, and loads the LiveKit SDK when the operator connects. [Decision record](decisions/0005-projection-lab.md)

| Check | Observed result |
| --- | --- |
| Go format, vet, unit tests, module verification and Windows/Linux builds | Passed. MySQL lifecycle and race tests passed on the native WSL lab. They verified teacher and display access, denied roles and classroom boundaries, audited access, and denied issuance after class end. |
| Native HTTPS, WSS and media | `PHASE4_PROJECTION=1 node deployment/phase2/smoke.mjs` passed. The two-client LiveKit Go SDK probe verified screen-only publishing, display-only subscription and receipt of synthetic VP8 RTP. Neither a personal screen nor a camera was captured. |
| Projector build and UI | TypeScript checking and Vite build passed. Two Playwright tests verified landscape and portrait layouts, keyboard navigation, secure address validation, token clearing and connection failure recovery. Inspected the screenshots in the ignored `apps/display-receiver/test-results/` directory. |
| Browser playback | Chrome decoded the synthetic LiveKit screen track, cleared the picture when the publisher stopped, and returned to the join form after disconnect. The first Windows-to-WSL attempt timed out after WSS connected. The successful rerun used a separate native lab advertising a reachable WSL ICE address and a test signaling bridge that verified the lab CA. The probe and live-stage screenshot are under the ignored `.phase2-tools/conference-client/` directory. |
| Contracts, dependencies and secrets | Redocly and Node syntax checks passed. Go vulnerability check and npm audit reported no findings. Generated a CycloneDX npm inventory and reviewed the licenses of the receiver dependencies. Gitleaks and the staged diff check passed. |

### Local measurements

One native synthetic run measured 1.086 s for the teacher connection, 19 ms for the display SDK connection, and 253 ms from publication to the first display RTP packet. These are single lab observations. The same workstation's 30-subscriber forwarding baseline is recorded in the native Linux and MySQL entry above. Phase 4 adds no server-side transcoding.

The eager web build bundled 794.63 kB of JavaScript (220.22 kB gzip). Deferring LiveKit reduced initial JavaScript to 225.81 kB (70.91 kB gzip) and moved 613.08 kB (161.28 kB gzip) to the on-connect chunk. Vite still reports its large-chunk notice for the SDK.

### Open checks

Teacher capture UI integration, teacher-approved student sharing, live class-end eviction, reconnect enforcement, direct browser certificate provisioning, physical projector performance, low-end device CPU and RAM, frame drops, battery, temperature and WAN-disconnected deployment remain open. The lab uses controlled synthetic data while those gates are pending.

## December 13, 2026 | Phase 5 documents

**Status:** The document workflow passed in the native Linux and Android emulator lab. The physical tablet and isolated classroom LAN release checks remain open. [Phase 5 guide](PHASE-5.md) · [Project checklist](CHECKLIST.md)

- Added classroom PDF uploads, immutable versions, role and roster authorization, upload idempotency, byte and count limits, and audited teacher actions. MySQL stores metadata and a private Linux directory holds the files. Authorized downloads support one byte range and a strong ETag.
- Added the active lesson page API and authenticated WebSocket snapshots. Connection queues are bounded, reconnecting clients receive the latest revision, and session end closes followers.
- Added an Android documents screen with the system PDF picker, Room-backed offline downloads, SHA-256 verification and a platform PDF renderer in an isolated process. The cache is private to one account and server profile. The app excludes PDF files and metadata from Android backup and transfer rules. [Decision record](decisions/0006-classroom-documents.md)

| Check | Observed result |
| --- | --- |
| Go build, format, vet, unit tests, module verification and MySQL race tests | Passed for the Phase 5 code. Migration 002 applied without editing the earlier schema. Integration coverage included role and cross-classroom denial, wrong file type, oversized and truncated files, name validation, upload replay, range and conditional GET, page revisions, WebSocket reconnect, and session-end denial. |
| Native HTTPS smoke and restore | `node deployment/phase5/smoke.mjs` passed. Restored a synthetic MySQL dump to an isolated schema and verified both restored PDF objects against their stored SHA-256 hashes. The existing API's accounts, enrollment, and attendance smoke also passed. |
| Android offline build and lint | Passed on Gradle 8.14 and JDK 21. Two Compose tests passed on the Android 16 emulator. The JVM unit-test task had no sources. Lint reported zero errors, ten warnings and one hint. |
| Android document workflow | The emulator displayed the online catalog, followed a two-page synthetic PDF over WSS, rendered it in the isolated service, and reopened the saved PDF offline after restarting the app. After a rotation fix, it preserved the active cached page in landscape with the emulator route to the API removed. A teacher selected a PDF in Android's system picker and uploaded it to the authorized classroom. Inspected the portrait, landscape and teacher-upload screenshots under the ignored `.phase2-tools/phase5-emulator/` directory. |
| Contracts and security | Redocly OpenAPI lint and Node syntax check passed. `govulncheck` reported no reachable Go vulnerabilities and the cached Trivy backend CycloneDX scan listed seven components and zero vulnerabilities. Reviewed the added Room and Coder WebSocket dependency licenses. The staged diff check and Gitleaks scan passed. |

The first synthetic PDF uploaded in 10.84 ms. Thirty teacher page writes measured a median of 4.70 ms and p95 of 6.71 ms. A separate Windows loopback-to-WSL run of 30 teacher HTTPS updates through student WSS receipt measured 6.88 ms median and 56.77 ms p95. The emulator UI verified the page change in 2.18 seconds in one run including UI Automator's polling and XML dump. This is an observation of UI automation and includes overhead beyond page delivery. One emulator main-process sample showed 110,014 KiB proportional set size. The sample includes the existing feasibility app.

On a before-and-after local smoke, active-session read p95 changed from 10.90 ms to 10.76 ms and idempotent attendance p95 from 3.67 ms to 3.80 ms. These are development samples.

**NOT RUN** on physical Android API 29 or low-RAM tablets, and on a WAN-disconnected classroom LAN. Sustained rendering, frame timing, temperature, battery and institutional offline retention policy still require the target environment. Follow the [Phase 5 procedure](PHASE-5.md#verify-the-lab) to reproduce the tests.

## December 13, 2026 | Phase 6 device status

The Android foreground check-in and assigned teacher’s roster passed the development lab. The rest of Phase 6 remains open. [Device status guide](PHASE-6.md) · [Decision record](decisions/0007-device-presence.md) · [Project checklist](CHECKLIST.md)

- Added migration 003, an empty HTTPS device heartbeat and an audited teacher roster for the active session. The server enforces classroom membership, credential expiry and revocation. It stores one timestamp per enrollment, coalesces quick retries and returns at most 50 rows per page.
- Added the Android device-status lab and the teacher workspace. Android starts check-ins on explicit request and clears the manually entered credential on stop or background. The browser uses explicit refresh and loads one roster page at a time.
- Updated the OpenAPI contract to 0.6.0, added a pull handoff and documented migration, restricted grants, local CA trust and lab verification. Existing native Linux installations must migrate and refresh grants before restarting the new API.

| Check | Observed result |
| --- | --- |
| Go formatting, vet, module verification, unit tests and binary builds | Passed for Windows and native Linux. Repeatable migrations, least-privilege grants and `go test -race -count=1 -v ./...` passed on Ubuntu 24.04 WSL with MySQL 8.0.46. The MySQL lifecycle assertions covered role and classroom boundaries, invalid bodies, coalesced writes, stale timestamps, revocation, removal, pagination and audited teacher access. |
| HTTPS smoke tests | The existing account, classroom, attendance and enrollment smoke passed on both versions. `node deployment/phase6/smoke.mjs` accepted 30 concurrent check-ins, rejected an unauthorized roster read, rejected check-ins after class end and reset the roster for the next session. |
| Android and live browser | `assembleDebug lintDebug testDebugUnitTest connectedDebugAndroidTest` built successfully. Three Compose tests passed on the Android 16 emulator, with no JVM unit-test sources. Lint reported zero errors, ten warnings and one hint. The emulator checked in through a verified local HTTPS connection, and the teacher roster changed from zero to one online device. During 24 seconds in the background the Android check-in timestamp stayed unchanged. The lab reopened with check-ins off. Inspected portrait and landscape screenshots in the ignored `.phase2-tools/phase6-evidence/` directory. |
| Teacher workspace | The TypeScript and Vite build passed. Three Playwright tests covered keyboard entry, responsive screens, credential cleanup, empty and denied views, and pagination. Inspected the portrait and landscape captures and the live 30-device roster. |
| Contract and supply chain | Redocly lint and Node syntax checks passed. `govulncheck` and `npm audit` reported zero findings. The teacher workspace CycloneDX inventory listed 26 components with Apache-2.0, BSD-3-Clause, ISC, MIT or MPL-2.0 licenses. Production license approval stays open. Gitleaks and the outgoing checks cover Git history, known local credentials and ignored private artifacts. |

### Local measurements

On the Windows-to-WSL loopback, 30 simultaneous device heartbeats finished in 80.19 ms in the second smoke run. Individual requests took 64.14 ms median and 71.13 ms p95. The first roster read after each of two runs was 9.18 ms and 159.37 ms. Warm 30-read samples varied across both paths, with a median of 5.55 ms and p95 of 12.48 ms through Windows in one run, and a median of 6.58 ms and p95 of 205.31 ms inside WSL. Profile that tail on the institution server before release.

In a paired smoke, the Phase 5 to Phase 6 active-session read moved from 3.04/11.60 ms to 3.55/10.75 ms median/p95 across 30 requests. Attendance moved from 2.57/3.64 ms to 2.62/3.54 ms across 30 requests. Login p95 varied across four-request samples, from 56.18 to 122.59 ms on Phase 6. These short runs indicate variable host latency.

The emulator’s app PSS was 115,917 KiB before check-ins and 125,467 KiB immediately after the first HTTPS success. A verified keep-alive HTTP/1.1 probe sent 183 bytes and received 144 bytes per heartbeat over TLS, measured at the TCP stream after the handshake. This excludes transport packet overhead and the teacher’s roster traffic.

In one short WSL `/proc` sample during 30 warm roster reads, the API used 6.8% of one logical core and 69.59 MiB RSS, compared with 0.0% and 69.59 MiB idle. MySQL used 8.2% and 497.28 MiB during the reads, compared with 1.0% and 497.28 MiB idle. Roster p95 was 71.82 ms in that sample.

**NOT RUN** on physical low-end or API 29 tablets, MySQL 8.4 on the target production host, or with WAN disconnected on a classroom LAN. Sustained CPU, memory, network, frame timing, battery and thermal behavior remain unverified on target hardware. The lab uses manually entered credentials. Institutional Android trust provisioning, enrollment integration, monitoring consent, thumbnails, selected live viewing, and their revocation and class-end gates remain open.

## December 13, 2026 | Phase 6 consent-based thumbnails

- Added a foreground Android MediaProjection service for consent-based previews, a short-lived HTTPS upload lease and a responsive teacher thumbnail grid. The assigned teacher requests previews for the active class. The Go service checks enrollment and session on upload and access on read, and audits teacher preview reads. [Phase 6 lab](PHASE-6.md#share-classroom-thumbnails) · [Decision record](decisions/0008-classroom-thumbnails.md)
- Each lease holds the latest 320×180 JPEG up to 15 KiB for 15 seconds in API memory. The service caps simultaneous leases at 256. The feature uses the existing native Linux and MySQL services and adds no database migration or dependency.

| Check | Observed result |
| --- | --- |
| Go format, vet, tests, module verification and builds | Passed. The Linux race and integration suite used a fresh MySQL 8.0.46 lab and covered wrong roles, revoked enrollments, mismatched session leases, older or expired leases, malformed uploads, size limits, explicit stop and authorized reads. |
| Native HTTPS synthetic load | Thirty 11,471-byte JPEGs uploaded at 13.22 ms median and 18.18 ms p95. The teacher read all 30 in 16.82 ms. The smoke also verified student denial and preview removal on Stop. The same run measured heartbeat p95 at 81.22 ms. |
| Android build, lint and Compose | `assembleDebug lintDebug testDebugUnitTest connectedDebugAndroidTest` passed after cold-booting the emulator. Three Compose tests passed on Android 16. The JVM unit-test task had no sources. Lint reported zero errors, ten warnings and one hint. |
| Android-to-teacher HTTPS | Android refused capture when consent was declined. After single-app consent, Chrome displayed a real 320×180 preview. Ending the class removed the preview from the teacher view and released Android MediaProjection, confirmed by the system service. |
| Teacher workspace | The TypeScript/Vite build and four Chrome Playwright tests passed. Tests verified that previews are opt-in and discarded when class access ends. The initial JavaScript bundle was 70.42 kB gzip. |
| Contracts and supply chain | OpenAPI lint and Node syntax passed. Go, npm audit and the cached Trivy Go scan reported zero vulnerability findings. |

The synthetic preview payload corresponds to about 0.55 Mbps for 30 devices at five-second intervals, before TLS overhead or teacher downloads. The synthetic burst measures API and MySQL behavior. It leaves sustained capture, battery and Wi-Fi airtime to the classroom hardware test.

In the final Android 16 emulator run, main-process PSS was 55,010 KiB before capture and 90,168 KiB while sharing previews. The received frame was 3,305 bytes. The consent-to-preview automation took 3.89 seconds including UI polling. The system capture chip and the app’s stop control were visible. Inspected the real preview in Chrome at portrait and landscape browser sizes. The evidence stays in the ignored local lab directory.

Selected LiveKit viewing and its active revocation and reconnect tests remain open. **NOT RUN** on 30 physical devices, low-end API 29 tablets, or a classroom LAN with WAN disconnected. See the [checklist](CHECKLIST.md) for the release gates.

## December 13, 2026 | Phase 6 selected LiveKit viewing and team tests

- Added a selected screen flow for one enrolled device and the requesting teacher. The teacher dashboard requests and subscribes to the selected room. Android requires fresh system consent and publishes screen video. The API audits the request and device consent and checks short viewing and publishing leases. [Phase 6 guide](PHASE-6.md#request-a-selected-live-view) · [Decision record](decisions/0009-selected-live-view.md)
- Added opt-in LiveKit room control over the existing private Linux listener. Class end, device revocation, membership changes, sign-out and stale leases close the selected room. Explicit room creation prevents a previously issued credential from recreating it. A restart removes abandoned monitoring rooms. The client roles grant screen-video publishing or subscription for the selected room.
- Added assignable test cases with owners, environment, results, evidence and reviewer fields. The testing checklist separates emulator and synthetic checks from the tablet and isolated-LAN release cases. [Team testing checklist](TESTING-CHECKLIST.md)

| Check | Observed result |
| --- | --- |
| Native MySQL and Go | Formatting, static checks, module verification, build and race integration passed. Tests covered disabled room policy, scoped credentials, consent replay, old lease expiry, cross-class access and revocation. |
| Native LiveKit with Nginx | Real HTTPS/WSS smoke passed on LiveKit 1.14.0. Class end closed both active signaling sockets in 12.2 ms. Device revocation closed both in 112.1 ms including administrator sign-in. Both issued credentials were denied rejoin in each run. Nginx configuration and the startup policy check passed. Existing Phase 2 HTTPS, conference and projection smoke tests also passed with explicit room creation. |
| Teacher workspace | TypeScript and Vite built, and five Chrome Playwright tests passed. Verified selected-device requests, rejection of an unsafe media address, cleanup and keyboard focus. The 72.19 kB gzip initial bundle loads the 161.28 kB gzip LiveKit chunk when selected viewing starts. |
| Android | Build, lint and four Compose tests passed with separate debug API and LiveKit CA files. The JVM unit-test task had no sources. Lint reported zero errors, ten warnings and two hints. The emulator exposed a missing SDK notification icon and an unreachable ICE address. After adding the capture notification and using a routable lab address, native LiveKit listed the Android screen-video track. The Android system confirmed MediaProjection release after class end. |
| Contract and supply chain | Redocly and Node syntax checks passed. `govulncheck` and `npm audit` reported zero findings. The private CycloneDX inventory lists 42 web components including the existing Apache-2.0 LiveKit Web SDK pin. |

The signaling samples measure teardown of connected client sockets on the local native lab. **NOT RUN** for decoded live video in a trusted desktop browser, on 30 physical tablets on a WAN-disconnected classroom LAN, or on an API 29 physical tablet. The Windows desktop did not trust the disposable media CA. Its trust store was left unchanged. The team can verify playback, classroom Wi-Fi and sustained WebRTC in cases M-04 through M-06.

## 2026-12-13 · Phase 7 shared whiteboard

The 30-physical-tablet monitoring test moves to UAT at the project owner's direction. M-05 remains a release gate. M-04 trusted-browser LiveKit playback and M-06 supported physical-device coverage remain open for monitoring. Phase 7 uses a separate vector connection and can be developed and exercised independently of those media checks.

- Added a session board with Android and web drawing, MySQL revisions, bounded catch-up over WSS, teacher-only audited clear and SVG export in the teacher workspace. Upgrades require migration `004_whiteboard.sql` and a restricted grant refresh. [Phase 7 guide](PHASE-7.md)
- Added assignable W-01 through W-05 testing cases for synchronization, access loss, restart, device compatibility and UAT performance. [Team testing checklist](TESTING-CHECKLIST.md#manual-classroom-cases)
- Used the existing Go, MySQL, browser Canvas and Android Compose services and dependencies. The board holds up to 768 visible strokes, 4,096 operations per session and one retryable write per client. [Decision record](decisions/0010-vector-whiteboard.md)

| Verification | Actual result |
| --- | --- |
| Go formatting, vet, unit tests, module verification and Windows build | Passed. Native Linux build and `go test -race -count=1 -v ./...` against MySQL 8.0.46 on Ubuntu 24.04 WSL passed all 10 tests, including the classroom lifecycle test. Verified migration replay, restricted grants, wrong-class and cross-origin denial, idempotency, audited clear, resume and class-end policy close. |
| Native TLS smoke | Three `node deployment/phase7/smoke.mjs` runs passed with the disposable local CA. Verified ordered writes, immediate access loss on membership removal, two-batch snapshot replay and a reset after clear. The first run also verified class-end eviction. |
| Teacher workspace | `npm run build` passed TypeScript and Vite. Six Chrome Playwright tests passed. Reviewed whiteboard screenshots at 1366×950 and 390×820. The build reports the existing large lazy LiveKit chunk. |
| Android | `assembleDebug lintDebug connectedDebugAndroidTest` passed on the API 36.1 emulator. Five instrumented UI tests passed. `testDebugUnitTest` reported `NO-SOURCE`. |
| Live teacher and Android workflow | Chrome and the emulator drew on the same native MySQL-backed session over trusted TLS. Reviewed portrait and landscape, confirmed the browser rendered the Android stroke, cut the emulator TLS relay and verified the missed stroke appeared after reconnect. Both views cleared when the teacher ended the session. A fresh API process also recovered both previously drawn strokes from MySQL. Screenshots are in ignored lab state. |
| Contract, dependency and deployment checks | Redocly minimal lint passed. `govulncheck` and `npm audit` reported zero findings. Trivy generated a seven-component Go SBOM with zero findings in the cached vulnerability database. No dependency versions changed. Native MySQL provisioning passed `bash -n`. |
| Secret controls | Gitleaks passed on the staged Phase 7 changes. Verified ignore rules for synthetic credential fixtures, DSNs, keys, captures and generated lab state. |

### Performance evidence

72 sequential 20-point strokes per run, from HTTPS publish start to WSS receive on one synthetic subscriber. Median/p95 were **7.01/11.24 ms**, **6.86/8.92 ms** and **6.94/10.15 ms**. A fresh 72-stroke view arrived in **7.38 ms**, **5.69 ms** and **6.57 ms**, in two batches. The local benchmark excludes touch sampling and client rendering and has no pre-feature latency baseline. During the smoke window, sampled RSS was about 56 MiB for the Go API and 410 MiB for the disposable MySQL process. Before the connection cut, the emulator TLS relay counted 2,194 bytes sent and 4,078 received across the initial HTTPS request, WSS upgrade and drawing exchange. These samples describe a short local run.

The main web bundle moved from 72.19 to 72.36 kB gzip. The lazy board bundle is 2.84 kB gzip. Global CSS moved from 1.13 to 1.38 kB gzip.

**NOT RUN** on physical API 29/current tablets, an institutional HTTPS gateway or 30 tablets on isolated classroom Wi-Fi. Sustained CPU, RAM, bandwidth, battery, thermal and frame measurements on classroom hardware remain W-04/W-05. A full institutional backup-and-restore exercise with whiteboard data is also pending. Document-overlay annotation and tablet export are outside this board implementation.

## 2026-12-13 · Phase 8 timed classroom quizzes

The project owner approved Phase 8 first, then one-at-a-time review of earlier open work. The [project checklist](CHECKLIST.md#work-and-testing-order) keeps unfinished implementation, acceptance and release items open. The [test order](TESTING-CHECKLIST.md#one-at-a-time-test-order) starts with the quiz walkthrough on a teacher browser and an emulator. The 30-tablet cases remain UAT gates.

- Teachers can publish timed multiple-choice quizzes and review marks and history. Assigned Android students receive quizzes over trusted WSS, see a server-based countdown, and receive one durable receipt and their grade. The API applies the database deadline, rejects changed retries and never sends the answer key to students. Upgrade through `005_quizzes.sql` and refresh restricted grants. [Phase 8 guide](PHASE-8.md)
- A foreground Android session holds one queued submission through brief connectivity loss. Backgrounding clears the local queue and token. Durable offline submission storage remains part of later offline work. [Decision record](decisions/0011-quiz-deadlines-and-receipts.md)

| Verification | Actual result |
| --- | --- |
| Go and MySQL | Go formatting, `vet`, and Windows and Linux builds passed. All 10 tests passed under `go test -race -count=1 -v ./...` on Ubuntu 24.04 WSL with MySQL 8.0.46. The lifecycle included unauthorized reads, concurrent duplicate requests, answer-key omission, grading, reconnect and class-end closure. |
| Native TLS smoke | `node deployment/phase8/smoke.mjs` verified an actual 15-second database deadline, one receipt on retry, rejection of a changed response and a late first response, and teacher history and archived grades. |
| Teacher workspace | TypeScript, Vite and all seven Chrome Playwright tests passed. Reviewed wide authoring and narrow results screenshots. Vite continues to report the size of the lazy LiveKit chunk. |
| Android emulator | `assembleDebug`, `lintDebug` and all six instrumented UI tests passed on API 36.1. `testDebugUnitTest` returned `NO-SOURCE`. No physical device was used. |
| Live browser and tablet lab | Real Chrome published a quiz with a 45-second server deadline. Android received it over WSS, queued one response during a TLS relay cut, then received one receipt after reconnect. The browser showed `1/1`; Android displayed the score after the deadline. Inspected portrait, reconnect and landscape screenshots in ignored lab state. |
| Contract and security | Redocly minimal lint passed. `govulncheck`, npm audit and the cached Trivy vulnerability scan reported zero findings. Native provisioning uses table-level SELECT and INSERT. No dependencies were added or upgraded. |
| Secret controls | Gitleaks found no leaks in the staged files. Confirmed ignore rules for the quiz credentials, API keys, DSNs, captures and lab state. |

30 sequential HTTPS quiz snapshot reads against the local lab measured **2.18 ms median** and **2.43 ms p95**. The relay counted 1,572 bytes sent and 2,891 bytes received before one emulator connection cut, including setup and quiz delivery. These are single-client lab samples. The main teacher bundle moved from 72.36 to 72.44 kB gzip. The lazy quiz bundle is 2.27 kB gzip. There was no pre-feature quiz latency baseline.

**NOT RUN** for supported physical tablets, the institutional HTTPS/WSS gateway, 30-tablet isolated-LAN UAT, sustained classroom device and server profiling, and backup/restore of the quiz tables. Owner acceptance remains Q-01 through Q-05. Phase 9 is outside the current work order.
