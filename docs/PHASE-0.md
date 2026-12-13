# Phase 0 feasibility and review

The prototypes cover local TLS, LiveKit signaling and media forwarding, and the Android screen-share consent flow. The acceptance targets in [Architecture](ARCHITECTURE.md) remain provisional. [Progress](PROGRESS.md) records the checks executed in this workspace.

## Acceptance criteria

| Check | Evidence required for the gate |
| --- | --- |
| Local trust and signaling | Successful HTTPS and WSS through Nginx using the lab CA. Untrusted CA or wrong host fails. LiveKit rejects missing, expired, invalid-signature and non-join tokens. |
| Media and authorization | Projector receives the authorized H.264 presentation. Student and cross-class identities cannot subscribe to protected tracks, and a projector identity cannot publish video or data. Validate attempted actions against the SFU. |
| Baseline workload | One synthetic publisher and 30 subscribers forward H.264 with all 30 subscriptions and no client errors. Measure idle and active server CPU and memory, subscriber bitrate and packet loss. |
| Android compatibility | Build the API 29 minimum and test on physical API 29 and security-supported current tablets. Verify capture consent, decline, system stop, class end, loss and recovery in portrait and landscape. Compare measured glass-to-glass p95 against the provisional 500 ms target at 720p, and measure frames, power and thermal state on the low-end tablet. |
| Managed recovery | On an institution-owned Android managed device, verify allowlisted lock task, authorized release and recovery when the teacher or network is unavailable. |
| Isolated LAN | With build artifacts staged, disconnect WAN at the lab router and confirm local DNS, certificate trust, WSS and negotiated media. Repeat with a network interruption and measure recovery. |
| Supply chain | Record resolved versions and notices, verify checksums, and review secrets, vulnerability findings and the software bill of materials before approval. |

## Compatibility and licensing

Versions observed on December 10–11, 2026. Lab pins apply to this experiment. Product pins require human approval and the full dependency and license review.

| Component | Version or candidate | Top-level license | Evidence and remaining work |
| --- | --- | --- | --- |
| LiveKit SFU and CLI | 1.14.0 and 3.0.0 | Apache-2.0 | Linux SFU image pinned by digest. Public upstream checksums verified for the CLI. Verify ICE over the target AP. [Server release](https://github.com/livekit/livekit/releases/tag/v1.14.0) · [CLI release](https://github.com/livekit/livekit-cli/releases/tag/v3.0.0) |
| LiveKit Android / Web SDK | 2.32.0 / 2.26.3 candidate | Apache-2.0 | Android SDK upstream minimum is API 21. Validate the app's API 29 minimum and shipped WebRTC ABIs on actual hardware. The Web SDK is a Phase 1 candidate. [Android source](https://github.com/livekit/client-sdk-android/tree/v2.32.0) · [Web SDK release](https://github.com/livekit/client-sdk-js/releases/tag/v2.26.3) |
| Android transitive media | WebRTC 150.7871.10 and AudioSwitch `039a35a…` | BSD-3-Clause and Apache-2.0 respectively | Review the WebRTC third-party notices and pin artifact checksums for the JitPack AudioSwitch fork. [WebRTC license](https://webrtc.googlesource.com/src/+/refs/heads/main/LICENSE) · [Android SDK catalog](https://github.com/livekit/client-sdk-android/blob/v2.32.0/gradle/libs.versions.toml) · [AudioSwitch revision](https://github.com/davidliu/audioswitch/tree/039a35aefab7747c557242fa216c9ea11743b604) |
| Kotlin, Compose, AGP, Gradle | 2.2.21, BOM 2025.12.00, 8.13.2, 8.14 | Apache-2.0 | Lab uses JDK 21, `compileSdk` and `targetSdk` 36, and `minSdk` 29. Review Android 17 (API 37), the applicable SDK behavior changes and a compatible toolchain before locking production targets. [AGP compatibility](https://developer.android.com/build/releases/agp-8-13-0-release-notes) · [Android 17](https://developer.android.com/about/versions/17) |
| Room and Media3 | 2.8.5 and 1.11.1 candidates | Apache-2.0 | Room 2.8 has a documented API 23 minimum. Verify the selected Media3 components, transitive dependencies and device codecs in the real app. [Room release notes](https://developer.android.com/jetpack/androidx/releases/room) · [Media3 release notes](https://developer.android.com/jetpack/androidx/releases/media3) |
| Nginx | 1.30.9 Alpine lab image | BSD-2-Clause | Lab image pinned by digest. Review Alpine packages and base-image notices as well. [Nginx release history](https://nginx.org/) · [License](https://github.com/nginx/nginx/blob/master/LICENSE) |
| Go / PostgreSQL | Go 1.27.5 and PostgreSQL 18.7 candidates | BSD-3-Clause / PostgreSQL License | Supported releases observed. Verify chosen database driver, migrations, backup and restore as part of foundation work. [Go release history](https://go.dev/doc/devel/release) · [PostgreSQL support policy](https://www.postgresql.org/support/versioning/) |
| React / TypeScript | React 19.3 and TypeScript 7.0.2 candidates | MIT / Apache-2.0 | Verify Vite, compiler and test-tool interoperability before any product frontend pin. [React versions](https://react.dev/versions) · [TypeScript releases](https://github.com/microsoft/TypeScript/releases) |

## Reproduce the lab

For the current container-free workflow, see the [native media lab](NATIVE-LINUX.md#media-feasibility-lab). The Compose commands below reproduce the original Phase 0 evidence.

From the repository root, use Node 24, OpenSSL 3 and Docker Compose. On Windows, set `PHASE0_OPENSSL` to the installed OpenSSL executable if needed. Stage the pinned images while connected. `setup.mjs` creates a new `feasibility/media/lab-state/` directory with a seven-day CA, a leaf certificate and random lab credentials. For a fresh run, stop the lab and set aside its previous state directory first.

```sh
node feasibility/media/setup.mjs
docker compose -f feasibility/media/compose.yaml pull --policy always
docker compose -f feasibility/media/compose.yaml config --quiet
docker compose -f feasibility/media/compose.yaml up -d --pull never
docker compose -f feasibility/media/compose.yaml exec -T gateway nginx -t
node --test feasibility/media/smoke.test.mjs
```

For synthetic load, download and verify the Linux amd64 `lk` 3.0.0 release against the upstream checksum. Use an absolute path to the extracted binary in `LK_LINUX`. This example uses a temporary Debian runner with the lab CA, and keeps its media traffic in the SFU container's network namespace. Reserve a new room name for each run.

```sh
docker pull debian:bookworm-slim@sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e
docker run --rm --network container:classroom-studio-phase0-livekit-1 \
  --mount "type=bind,source=$LK_LINUX,target=/lab/lk,readonly" \
  --mount "type=bind,source=$PWD/feasibility/media/lab-state/ca.crt,target=/lab/ca.crt,readonly" \
  --env SSL_CERT_FILE=/lab/ca.crt --env-file feasibility/media/lab-state/load.env \
  --entrypoint /lab/lk \
  debian:bookworm-slim@sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e \
  --legacy-auth --url https://gateway:8443 perf load-test --room phase0-synthetic \
  --video-publishers 1 --subscribers 30 --video-codec h264 --no-simulcast --duration 55s
```

Sample `docker stats --no-stream classroom-studio-phase0-livekit-1` at idle and while the subscribers are active. Record sample count, median and p95 CPU and working set, track count, aggregate bitrate and packet loss. The same-host Docker workload measures SFU forwarding. It has no display decoding, Wi-Fi or glass-to-glass measurement.

For Android, use Gradle 8.14, JDK 21 and the Android SDK platform 36. The existing lab CA is staged as a debug resource. Set the standard Android SDK environment for your shell and run:

```sh
gradle -p feasibility/android --no-daemon assembleDebug lintDebug testDebugUnitTest
gradle -p feasibility/android --no-daemon connectedDebugAndroidTest
adb install -r feasibility/android/build/outputs/apk/debug/classroom-studio-phase0-debug.apk
```

For a local Android emulator, generate lab state with `PHASE0_NODE_IP=10.0.2.2` and keep the published ports bound to loopback. The emulator can reach the gateway using the host alias `wss://10.0.2.2:8443`. Use fresh default lab state for the synthetic load runner, which shares the SFU's network namespace.

For a physical bench, use a dedicated router or VLAN and synthetic content. Set `PHASE0_NODE_IP` when generating lab state and `PHASE0_BIND_IP` when invoking Compose to the lab server's reachable IPv4 address. Enter `wss://<lab IPv4>:8443` on the Android device. Generate a disposable screen or viewer token with `node feasibility/media/token.mjs screen` or `node feasibility/media/token.mjs viewer`. Handle the token locally. For a rendered receiver, configure an upstream LiveKit Web SDK sample with the lab WSS address and viewer token, bundle its assets locally, and use a dedicated client trust store containing the lab CA.

1. Join with the screen token. Decline the Android capture dialog and confirm no track appears on the receiver. Request screen share again and select the Android system grant action. Verify a visible indicator and the intended synthetic content on the receiver. Stop once from the application and once from Android controls, and confirm publication ends. Try a viewer identity as publisher and attempt to join a different room with the original scoped token. Record Android versions, devices, app/SFU behavior and errors.
2. Repeat on API 29, on the current stable Android version and on the target projector browser. Record start/join times, frame timing, camera-measured glass-to-glass latency, dropped frames, bytes, CPU, memory and thermal readings. Use at least 30 timestamp transitions per configuration, compare the median and p95 under identical idle and active conditions, and retain only authorized measurement artifacts.
3. With all binaries and assets staged, disconnect the WAN uplink of the isolated bench router and start the services again. Verify local DNS and HTTPS trust, signaling, selected ICE pair and projector playback. Review traffic on the bench for public DNS, STUN or telemetry traffic. Interrupt the local connection and record reconnect time and final screen capture state.
4. Provision a dedicated institution-owned tablet through the supported Android Enterprise path. Verify that the DPC can allowlist, enter and release lock task, including local recovery when the teacher and network are unavailable. Exercise the corresponding personal-device flow with standard permissions. [Android lock task mode](https://developer.android.com/work/dpc/dedicated-devices/lock-task-mode)

Stop the lab with `docker compose -f feasibility/media/compose.yaml down`. Retire the lab CA, tokens and private keys after use.

## Risk register

| Risk | Impact | Evidence or next check |
| --- | --- | --- |
| Explicit trust enrollment across Android, browsers and projector devices | High | Lab CA is trusted in the debug app and CLI. Exercise managed and personal-device enrollment, renewal, hostname checking and drifted clocks. |
| Android capture permission and resource lifetime vary by release and OEM | High | Verify foreground notification, screen/app selection, revocation, protected content and immediate end-of-class release on every target profile. |
| Classroom and monitoring boundaries must survive changed grants | High | Room-token rejection is exercised. Test unauthorized subscriptions, publish-source restrictions and removal/revocation with actual media. |
| Wi-Fi airtime and tablet decoding dominate real capacity | High | Move from synthetic traffic to physical tests on 30 tablets and a projector. Keep target workload and codecs fixed. |
| Focus mode could leave a tablet trapped after an interruption | High | Require authorized local recovery and confirm it when network or teacher access disappears. Treat remote touch as OEM-specific pending evidence. |
| Library or container drift may break offline staging or license compliance | Medium | Retain image digests, stage all artifacts, verify transitive licenses and hashes, and rehearse a clean offline install. |

## Phase 1 proposal for human review

1. Resolve the Phase 0 exit gates using the physical bench. Record accepted devices, API targets, license decisions and the measured projection envelope as architecture decisions.
2. Establish the Go, Kotlin/Compose and React/TypeScript project layout with repeatable build and CI entry points. Stage dependencies and images for offline installation, and link SBOM and scan results to the build.
3. Establish local HTTPS/WSS and DNS, one versioned health endpoint, MySQL migration and backup tooling, and the REST and WebSocket contracts. Validate builds, migration/restore and smoke tests on local Linux.
4. Build the first student, teacher and projector shells using the supplied Classroom Studio references and architecture tokens. Review portrait, landscape, accessibility and connection states. Review the foundation gate before work on production auth and classrooms.
