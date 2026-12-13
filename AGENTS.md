# AGENTS.md — Engineering instructions

## Mission and scope
Build a secure, open-source, native Android paperless classroom and conference platform hosted on an institution's local server. All core functions must work on an isolated LAN without internet. Prioritize smooth projection, low latency, low CPU/RAM/network/battery consumption and accessible, attractive interfaces with few clicks. No KVM or proprietary tablet dependency.

Read `docs/ARCHITECTURE.md` before changing code. Architecture choices and targets are provisional until Phase 0 validates them. Work on one approved phase at a time; do not start the next phase without human review.

## Engineering workflow
1. Inspect repository, instructions, existing tests and Git status; preserve unrelated changes.
2. Define a small plan, risks, dependencies and measurable acceptance criteria. Establish a baseline before performance-sensitive changes.
3. Implement the smallest maintainable solution; prefer supported platform APIs and existing open-source components. Record consequential decisions in `docs/decisions/`.
4. Run formatting, lint, static analysis, builds, unit tests, integration tests and relevant end-to-end tests. Include failure cases and authorization checks.
5. Launch affected applications and inspect actual rendered screens, portrait/landscape, loading, empty, error, offline and reconnect states. Capture screenshots when possible.
6. Measure relevant CPU, RAM, frame timing, latency, network, battery and thermal metrics; compare before/after under identical conditions.
7. Review the diff for security, performance, compatibility, maintainability and regressions. Fix issues and rerun checks.
8. Update `docs/PROGRESS.md` with changes, commands, actual results, evidence, blockers and next steps. Prepare a focused Git commit; never push or deploy without authorization.

## Implementation standards
- Kotlin and Jetpack Compose for Android; Go modular monolith; React/TypeScript for teacher web; LiveKit SFU; MySQL Community Server; local filesystem; WebSocket; Room. Verify current compatible versions and licenses before pinning them.
- Proposed Android minSdk 29 (Android 10), subject to Phase 0. Test oldest supported OS, low-RAM physical devices, current stable Android and managed devices. Do not confuse technical compatibility with security-supported production deployment.
- Keep API contracts versioned; use explicit types, structured errors, migrations, bounded queues, cancellation, timeouts and idempotency where appropriate.
- Avoid unnecessary microservices, dependencies, background polling and cloud SDKs. Do not introduce infrastructure without a documented justification.
- Prefer native rendering, cached documents and synchronized data events to video streaming. Use hardware codecs where available; disable unused tracks, capture and recording. No routine server transcoding or dedicated GPU requirement.
- Use selective media subscriptions, adaptive bitrate, thumbnail monitoring and on-demand live viewing. Measure resource usage on real hardware, not only emulators.

## Security and privacy
- Local authentication, Argon2id, server-side role/classroom authorization, short-lived scoped media tokens, HTTPS/WSS and encrypted WebRTC. Never disable TLS verification; use a locally trusted CA.
- Keep secrets out of source, logs and APKs; use Android Keystore and revocable enrollment credentials. Authenticate device commands, bind them to classroom/device, expire them, prevent replay and acknowledge execution.
- Screen capture must be authorized and visible, limited to active classes, with no recording by default. Respect Android MediaProjection consent, foreground service and protected-content restrictions. No covert capture, accessibility abuse, root or ADB bypasses. Full remote touch control is not guaranteed; verify supported OEM APIs if required.
- Device-wide restrictions require properly provisioned institution-owned managed devices. Personal devices receive standard mode. Always provide authorized release/recovery and audit privileged actions.
- Validate uploads, enforce quotas, prevent path traversal, protect database access, test backups/restores and scan dependencies/secrets/licenses. No mandatory proprietary runtime services or external telemetry.

## UI/UX
Follow the design system in `docs/ARCHITECTURE.md`. Tablet-first, responsive, consistent hierarchy, clear labels, accessible contrast, 48dp Android touch targets, keyboard accessibility for web, restrained animations. Common actions: join one click after login; broadcast or start existing quiz at most two clicks excluding permission dialogs; share document at most three; open student screen by selecting thumbnail; focus mode directly accessible with appropriate safeguards. Show connection and capture status. Do not sacrifice clarity or safety for click counts.

## Verification gates
- Android: Gradle build, lint, unit tests, Compose UI tests; UI Automator and physical device tests where applicable; Macrobenchmark/Perfetto for performance.
- Go: formatting, vet, tests, race detector, integration tests against real MySQL; govulncheck.
- Web: TypeScript typecheck, lint, Vitest, Testing Library, Playwright and screenshot review.
- Infrastructure: native Linux service and gateway config validation, integration/smoke tests, backup restore, isolated LAN test with WAN disconnected; Trivy and Gitleaks; license inventory/SBOM.
- Media: LiveKit load testing and real device glass-to-glass latency, frame drops, packet loss, thermal behavior, bandwidth and CPU/RAM; report median and p95, workload and environment.
- Never claim tests passed without execution. Never weaken tests or acceptance criteria to hide failures. Mark hardware/environment-dependent checks NOT RUN, with reproduction steps. Do not mark a phase complete with unresolved mandatory gates; report partial completion honestly.

## Codex usage
Use the strongest available coding model at High effort for architecture, media and Android policies; Medium for routine implementation/tests; higher effort for difficult performance/security debugging if available. Verify model names in the current Codex UI. Start with native Codex instructions and tools; adopt individual ECC workflows only after reviewing license, source, hooks, permissions and demonstrated value. Do not install the whole framework or enable global hooks by default. Keep reusable project-specific instructions concise.

## Phase boundary
Begin only with Phase 0 feasibility when instructed. Produce tested prototypes where possible, evidence, compatibility/license matrix, risk register and Phase 1 plan. Stop for review. Do not generate the entire product at once.
