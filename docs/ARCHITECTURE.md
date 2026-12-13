# Architecture — Native Android paperless classroom & conference platform

Status: proposed baseline, pending Phase 0 validation. All numbers below are engineering targets, not measured results.

## 1. Product scope
Native Android students on physical tablets/phones; teacher web dashboard; browser-based projector receiver. Local Linux server and LAN/Wi-Fi; no runtime internet dependency, KVM virtualization or proprietary tablet requirement. Open-source application dependencies subject to license review. Codex is a development tool, not a runtime dependency.

| ID | Requirement | Implementation |
|---|---|---|
| FR-01 | Audio/video conference | LiveKit WebRTC, selective subscriptions, mute/camera controls |
| FR-02 | Polling/quizzes | Integrated questions, timers, submissions, marking and results |
| FR-03 | Live student screen monitoring | Session-scoped device check-ins, authorized thumbnails, selected live WebRTC view |
| FR-04 | Teacher/student screen broadcasting | WebRTC desktop/Android capture, projector receiver |
| FR-05 | Content delivery/file sharing | Authorized local HTTP delivery, cache and resumable downloads |
| FR-06 | Central document repository | Local files, MySQL metadata, versions, quotas and permissions |
| FR-07 | Interactive whiteboard | Vector stroke synchronization, annotation, snapshots and export |
| FR-08 | Screen lock/remote control | Managed focus mode, permitted classroom commands, supported remote assistance |
| FR-09 | Browser/website control | Managed WebView, allowlists and device policies |
| FR-10 | Local/on-premises deployment | Native Linux services, local TLS/DNS |
| FR-11 | Offline classroom operation | LAN-only core operations; cache and reconcile when LAN unavailable |
| FR-12 | Android student app | Native Kotlin, tablet-first adaptive UI |

## 2. Technology choices
| Layer | Proposed choice |
|---|---|
| Android | Kotlin, Compose Material 3, Coroutines, Room, Media3, PdfRenderer, MediaProjection, MediaCodec |
| Android management | Device Policy Controller, Lock Task Mode, managed WebView; evaluate Headwind community components only if needed |
| Media | LiveKit server and Android/Web SDKs; local ICE/TURN when needed |
| Backend | Go modular monolith, REST/OpenAPI, WebSocket |
| Web | React, TypeScript, Vite, Tailwind/shadcn-ui as appropriate, PDF.js |
| Whiteboard | Android Compose Canvas, browser Canvas and a shared versioned vector protocol |
| Storage | MySQL, local SSD filesystem; Android Room and app-private files |
| Gateway | Nginx, institutional CA (e.g. step-ca), local DNS |
| Deployment | Native Linux packages and systemd services; optional Compose labs, Forgejo and local CI |
| Observability | Structured logs, Prometheus/node_exporter, optional Grafana, pprof |

Pin versions and verify licenses, SDK requirements, release/support status and transitive dependencies in Phase 0. Avoid Moodle, Nextcloud, Redis, Kubernetes, additional media servers and unnecessary services initially. Compare alternatives only if baseline fails. No dedicated GPU for ordinary SFU forwarding.

## 3. Architecture and data flows
```mermaid
flowchart TD
  T[Teacher web] --> G[Local HTTPS gateway]
  A[Native Android students] --> G
  P[Projector web receiver] --> G
  G --> B[Go application API and WebSocket]
  B --> D[(MySQL)]
  B --> F[Local file storage]
  B --> M[LiveKit token and room control]
  T <--> M
  A <--> M
  P <--> M
  M[LiveKit SFU / local ICE]
```
Media uses direct negotiated WebRTC transport to the local media service, not HTTP proxying of arbitrary UDP. Application gateway serves HTTPS/WSS and media signaling as configured. Teacher server checks classroom membership before issuing scoped tokens. Restrict monitoring subscriptions to the authorized teacher, not other students; validate media access enforcement in feasibility. Use separate rooms/tracks or server-enforced subscription permissions as needed. A projector receives only the authorized presentation.

Backend modules: auth, users, classrooms, sessions, conference, projection, monitoring, documents, whiteboard, quizzes, devices, audit. Store relational metadata and audit records in MySQL; file bytes in protected storage. Define versioned REST and WebSocket contracts, event IDs, sequence numbers, acknowledgments, snapshots and reconnect recovery. Separate transient media state from durable learning data. Use local server time for timed activities and synchronized playback.

The document repository serves immutable PDF versions through authorized HTTPS byte ranges. Android stores checked downloads in app-private files and catalogs them in Room. A session WebSocket distributes the current document version and page revision. See the [Phase 5 guide](PHASE-5.md).

Consented Android monitoring thumbnails use bounded HTTPS previews with short retention in API memory. The assigned teacher opts in to view previews in the active session. See the [Phase 6 guide](PHASE-6.md#share-classroom-thumbnails).

A selected live view uses one server-created LiveKit room for the enrolled device and requesting teacher. The device publishes screen video only after fresh Android consent. Short application leases and server room removal limit the view to the authorized class. [Selected-room decision](decisions/0009-selected-live-view.md)

## 4. Android compatibility and management
Proposed minSdk 29 (Android 10); verify dependency support before committing. Test API 29, 30, 31/32, 33, 34, 35, 36 and latest stable release (verify current SDK). Use latest validated stable compile/target SDK. Recommend security-supported Android 14+ for production subject to OEM update status; older OS compatibility is not a security approval.

| Profile | Minimum test | Recommended | Higher performance |
|---|---|---|---|
| RAM | 3 GB | 4–6 GB | 8 GB+ |
| CPU | ARM64 quad-core | Modern octa-core | High-performance ARM64 |
| Storage | 32 GB | 64 GB | 128 GB+ |
| Wi-Fi | Dual-band Wi-Fi 5 | Wi-Fi 6 | Wi-Fi 6 or better |
| Codec | Hardware H.264 decode, verify encode | Hardware encode/decode | Verify multiple decode streams |
| Screen | 8-inch 720p-class | 10-inch 1080p-class | Larger/stylus optional |

Standard mode: conferences, content, quizzes, whiteboard, authorized screen share, offline learning and in-app controls. Managed mode: institution-owned Device Owner enrollment, app allowlist, lock task/focus screen, managed browser and supported policy commands. Device-wide remote touch is not a standard DPC capability. Verify OEM support separately; do not promise universal remote control. MediaProjection consent and foreground-service requirements apply; physical locking may stop capture; protected content cannot be captured normally. Show capture state, terminate at class end, avoid retaining screenshots by default.

## 5. Resource-efficient projection and collaboration
| Content | Preferred transport |
|---|---|
| PDF/slides/images | Download/cache once; page/zoom/annotation events |
| Stored video | Local Media3 playback with synchronized play/pause/seek |
| Whiteboard | Session-scoped MySQL event log, HTTPS writes and bounded WSS snapshot/revision recovery. [Protocol](PHASE-7.md#protocol) |
| Live desktop/Android/camera | Hardware-encoded WebRTC SFU |
| Quiz/commands/status | Authenticated WSS snapshots for quiz delivery and HTTPS submissions with database deadlines and receipts. [Quiz protocol](PHASE-8.md#server-behavior) |
| Monitoring | Heartbeat idle; 320x180 compressed thumbnails every 3–5 s when authorized; selected live stream on demand |

Start screen projection at 720p, 15–20 FPS, 0.8–1.5 Mbps; test 1080p and 30 FPS for text/motion where hardware/network permit. H.264 hardware where available; negotiate compatible alternative codecs; Opus audio. Adapt to device capability, use selective subscription, avoid continuous student cameras in physical classroom, release unused tracks, disable recording by default. No routine transcoding. Example: 30 x 1 Mbps unicast subscribers require roughly 30 Mbps server media egress; 30 x 15 KB thumbnails every 5 seconds require 0.72 Mbps payload (excluding overhead and live streams). Benchmark Wi-Fi airtime as well as server bandwidth.

## 6. Local/offline and security architecture
All core services, DNS, certificates, fonts/assets, authentication, signaling, ICE/TURN if needed, storage and updates hosted locally. Provision trusted CA on clients; never bypass certificate validation. Avoid public STUN, external CDN, Firebase, Google sign-in or mandatory analytics. WAN disconnected but LAN available: all core features operate. LAN unavailable: cached documents/lessons, local drawing and queued authorized submissions only; no live meetings, monitoring or remote commands. Reconnect with idempotent event/submission IDs and clear conflict policy; enforce quiz deadlines on server.

Local accounts with Argon2id, roles (admin/teacher/student/display), per-classroom authorization, secure enrollment/revocation, scoped media tokens, Android Keystore, TLS/WSS/DTLS-SRTP, authenticated expiring replay-resistant commands, audit privileged actions, file access checks, upload validation/quotas, rate limits, protected logs, private DB network and firewall rules. Apply least privilege, dependency/SBOM/license scanning, signed APKs, encrypted backups and restore tests. Do not represent WebRTC transport encryption as end-to-end encryption against the SFU. Minimize screen capture retention and expose monitoring visibly. Disable policies safely on authorized release; design recovery when teacher disconnects.

## 7. Design system
Working visual identity: Classroom Studio (placeholder, not final branding).
| Token | Color | Use |
|---|---|---|
| Primary navy | #172554 | Navigation/brand |
| Action blue | #2563EB | Primary actions |
| Teal | #0D9488 | Collaboration accents |
| Background | #F8FAFC | Canvas |
| Surface | #FFFFFF | Cards/documents |
| Text | #0F172A | Main text |
| Success | #15803D | Connected/completed |
| Warning | #D97706 | Attention |
| Danger | #DC2626 | Critical/destructive |

Validate actual foreground/background combinations for WCAG 2.2 AA where applicable; do not assume palette alone guarantees contrast. Use local Inter/system fonts, light default, dark option, consistent spacing and typography. Tablet landscape/portrait and phone adaptation; Android 48dp targets; keyboard and screen reader support. Teacher dashboard: connection summary, one-screen actions (broadcast, focus, file share, conference, whiteboard, quiz), student grid and selected view. Student home: active lesson, join action, documents, conference, whiteboard, quiz, sharing and offline files. Persistent connection/capture indicators; loading, empty, error and reconnect states. One click join after login; two clicks broadcast or existing quiz excluding consent; three for file sharing; student screen via thumbnail. Confirm sensitive actions appropriately. Inspect rendered interfaces on actual screen sizes.

## 8. Deployment and testing
Initial prototype: 8 cores, 16 GB RAM, 512 GB SSD, 1 Gbps wired server uplink, managed dual-band Wi-Fi 6 AP; no GPU. Test 4 cores/8 GB after baseline; size production by measured concurrent classrooms and storage. Native MySQL Community Server and Nginx packages, a standalone LiveKit binary and the systemd-managed Go API. Use a local MySQL socket, disk-backed data, local DNS/TLS, health checks, backups, restore and signed local APK distribution. Stage signed packages and build artifacts for offline installation. Compose can reproduce historical labs. See the [native Linux guide](NATIVE-LINUX.md) and [decision record](decisions/0003-native-linux-mysql.md).

Testing: Android JUnit/Compose UI/UI Automator/Perfetto/Macrobenchmark; Go test/vet/race/pprof with native MySQL integration tests; React TypeScript/Vitest/Playwright; k6 HTTP and LiveKit load tools; Trivy, Gitleaks, govulncheck, OWASP ZAP as appropriate. Test real low-end/midrange/current/managed Android, emulator, desktop teacher, projector, production-like LAN and isolated WAN-disconnected LAN. Test reconnect, permissions, unauthorized cross-class access, simultaneous broadcasts, heat and battery, backup restore and policy recovery.

## 9. Phased roadmap
| Phase | Deliverables | Exit gate |
|---|---|---|
| 0 Feasibility | Verify versions/licenses, physical Android media/DPC prototypes, LAN offline tests, initial benchmarks, risk register | Evidence and human approval; identify unsupported functions |
| 1 Foundation | Monorepo, CI, local deployment, design tokens, app shells, contracts | Builds and local smoke tests |
| 2 Auth/classrooms | Accounts, roles, enrollment, sessions | Authorization and enrollment tests |
| 3 Conference | Audio/video, track control, adaptive quality | Stable low-end device meetings |
| 4 Projection | Teacher/student share, projector | Measured latency/quality |
| 5 Documents | Repository, delivery, cache, sync pages | Secure downloads and offline viewing |
| 6 Monitoring | Status, thumbnails, selected view | Authorized 30-device monitoring and resource tests |
| 7 Whiteboard | Drawing, annotation, sync, persistence | Smooth collaboration/reconnect |
| 8 Quizzes | Questions, timers, submissions, results | Correct marking and duplicate/reconnect handling |
| 9 Device policies | Focus, browser, supported remote commands | Managed-device tests and recovery |
| 10 Offline | WAN-independent core, LAN-loss cache and sync | Physical WAN disconnect test |
| 11 Optimization | Profiling, feature isolation, 30/50 device loads | Performance gates or documented approved revisions |
| 12 Release | Security review, backup/restore, installer, documentation | Human production readiness approval |

## 10. Initial performance acceptance targets
Measure median/p95, hardware, workload, codec, resolution, network conditions and test duration. Targets are provisional; Phase 0 calibrates thresholds with evidence.
| Metric | Target |
|---|---|
| Classroom capacity | 30 initial, 50 extended |
| Cold start/join | Under 3 s each on baseline hardware/healthy LAN |
| Audio/video and projection | p95 glass-to-glass under 500 ms preferred |
| Projection | 720p baseline, 1080p optional |
| UI | 60 FPS where supported; measure jank |
| Whiteboard / document page sync | p95 under 200 / 150 ms respectively |
| Thumbnail refresh | 3–5 s |
| Thumbnail payload | Under 1 Mbps for 30 devices at 15 KB/5 s |
| Device command | p95 under 500 ms on healthy LAN, excluding user consent |
| Server CPU/RAM | Below 70%/80% sustained on stated test configuration |
| Stability | 8-hour soak, no uncontrolled memory growth |
| Network recovery | Automatic; define time budget in feasibility |
| Security | No unauthorized access in tested scenarios |
| WAN dependency | Zero for core runtime |
| Server GPU | None for ordinary SFU forwarding |

Diagnostic mode: independently toggle audio, video, projection, thumbnails, selected live view, document sync, whiteboard, quizzes, device management and recording before/during sessions when safe. Do not disable security checks. Record CPU/RAM, network, frame rate/drop, codec timing, packet loss, glass-to-glass latency (external camera/timecode), battery/thermal and before/after results.

## 11. Repository and agent handoff
Root AGENTS.md, README, LICENSE (owner selects license), SECURITY.md; apps/android, apps/teacher-web, apps/display-receiver; server/cmd, server/internal modules, migrations; contracts/openapi and websocket; deployment/; design/; tests/; scripts/; docs/PROGRESS.md, [project checklist](CHECKLIST.md) and decisions/. Create further documents as needed, not empty scaffolding for its own sake. Phase 0 must produce actual evidence or clearly mark unavailable physical tests. Do not start subsequent phases automatically.

## 12. Unresolved decisions
Exact minimum supported tablet, SDK/library versions/licenses, real performance capacity, OEM remote-assistance capabilities, local certificate enrollment, production security-support policy, final branding and product license remain subject to feasibility/human approval. Full remote touch control is not guaranteed on arbitrary Android. Proposed targets and stack are not experimentally verified. Official references for validation: https://docs.livekit.io/ ; https://developer.android.com/media/grow/media-projection ; https://developer.android.com/work/dpc/dedicated-devices ; https://developer.android.com/work/dpc/dedicated-devices/lock-task-mode ; https://developer.android.com/jetpack/androidx/releases ; https://developers.openai.com/codex/ ; https://github.com/affaan-m/ECC .
