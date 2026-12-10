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
