# Project checklist

Check a gate after its evidence is linked in [Progress](PROGRESS.md). Use the [team testing checklist](TESTING-CHECKLIST.md) to assign cases and record results. The [architecture roadmap](ARCHITECTURE.md#9-phased-roadmap) defines the approval order and performance targets.

## Work and testing order

1. **Phase 8 first.** The project owner approved quiz implementation and requested a one-case-at-a-time test handoff.
2. **Then revisit Phases 0–7 in order.** Leave open checks visible until their evidence is recorded. Phase 1 foundation, Phase 3 conference clients and Phase 4 projection clients include remaining implementation. The other unchecked items include verification or sign-off, with prerequisites listed beside each item.
3. **Use UAT for the 30-tablet cases.** Monitoring M-05 and whiteboard W-05 remain required for release. Run the earlier emulator and small-class checks individually while hardware is being arranged. Review the remaining development work before starting Phase 9.

## Phase 8 — Quizzes first

- [x] Publish timed multiple-choice quizzes from the teacher workspace and display them in the Android lab. Persist grading, one submission per student and teacher results. [Phase 8 guide](PHASE-8.md)
- [x] Verify MySQL timing, permissions, answer-key privacy, retries, marking and archived grades in the disposable lab. [Progress](PROGRESS.md)
- [ ] Run the one-at-a-time quiz acceptance walkthrough and record the tester's Q-01 through Q-05 results. [Team testing checklist](TESTING-CHECKLIST.md#one-at-a-time-test-order)
- [ ] Verify quiz operation on the institutional gateway, supported physical tablets and 30-tablet isolated-LAN UAT. [Q-06](TESTING-CHECKLIST.md#manual-classroom-cases)

## Phase 0 — Feasibility

- [x] Run local HTTPS/WSS authorization and synthetic 30-subscriber forwarding checks. [Phase 0 evidence](PHASE-0.md)
- [x] Exercise Android capture consent, release and portrait/landscape on an emulator. [Progress](PROGRESS.md)
- [ ] Verify low-RAM and oldest supported Android hardware, real projector latency, Wi-Fi, battery and thermal behavior.
- [ ] Test managed enrollment, focus mode and recovery on institution-owned hardware.
- [ ] Verify isolated LAN operation and obtain feasibility sign-off.

## Phase 1 — Foundation

- [x] Establish repository, architecture decisions and versioned Phase 2 REST contract.
- [x] Document native Linux installation and offline artifact staging. [Native Linux guide](NATIVE-LINUX.md)
- [ ] Build shared design tokens, client shells, CI, and the signed offline installer.
- [ ] Verify an offline install and full service restart on a clean Linux host.

## Phase 2 — Accounts and classrooms

- [x] Implement accounts, roles, classroom membership, sessions, enrollment, revocation and audit.
- [x] Run MySQL integration, concurrent operations, restricted grants and HTTPS smoke in the WSL lab. [Progress](PROGRESS.md)
- [x] Rehearse PostgreSQL import and native MySQL backup/restore with synthetic data. [Progress](PROGRESS.md)
- [ ] Approve the database cutover and document the matched-host capacity baseline.

## Phases 3–7 — Earlier classroom features

- [x] **3 Conference access** — Issue scoped credentials for assigned teachers and students. Verify against MySQL and native LiveKit. [Phase 3 guide](PHASE-3.md)
- [ ] **3 Conference clients** — Implement join and leave, camera and microphone controls, selective subscriptions, adaptive quality and reconnect on teacher and student clients.
- [ ] **3 Conference release gate** — Enforce session end and revocation for connected and reconnecting clients. Verify sustained audio/video on low-end hardware.
- [x] **4 Projection lab** — Authorize teacher-to-display screen video and verify native LiveKit and the browser receiver. [Phase 4 guide](PHASE-4.md)
- [ ] **4 Projection clients** — Integrate the teacher capture UI and teacher-approved student sharing with consent and recovery.
- [ ] **4 Projection release gate** — Verify class-end and revoked access enforcement, projector interoperability, sustained quality and glass-to-glass latency on classroom hardware.
- [x] **5 Document repository** — Verify classroom authorization, versioned PDF uploads, resumable downloads and a paired backup restore. [Phase 5 guide](PHASE-5.md)
- [x] **5 Offline viewing and page sync** — Download and verify PDFs, reopen them offline, and follow the teacher over WSS on the Android emulator. [Progress](PROGRESS.md)
- [ ] **5 Document release gate** — Verify isolated-LAN operation and sustained rendering and page synchronization on low-end institution tablets. Approve shared-device offline retention.
- [x] **6 Device status foundation** — Record foreground check-ins and audit the assigned teacher’s active-session roster. Verify authorization, session rollover and 30 synthetic devices. [Phase 6 guide](PHASE-6.md)
- [x] **6 Thumbnail API and teacher grid** — Verify active-roster authorization, bounded previews, audited teacher access and 30 synthetic uploads. [Phase 6 lab](PHASE-6.md#share-classroom-thumbnails)
- [x] **6 Android thumbnail capture** — Verify system consent denial and grant, visible sharing, end-to-end teacher preview and class-end projection cleanup on the emulator. [Progress](PROGRESS.md)
- [x] **6 Selected live-view implementation** — Verify Android screen-video publication, class-end capture release, native LiveKit connection eviction and rejection of rejoin with an issued credential. [Progress](PROGRESS.md)
- [ ] **6 Teacher playback validation** — Verify decoded video and cleanup in a teacher browser that trusts the local media CA. Record the team’s results for M-04. [Testing checklist](TESTING-CHECKLIST.md#manual-classroom-cases)
- [ ] **6 Monitoring release gate (UAT)** — Measure resource use and reliability on 30 physical devices on an isolated classroom LAN (M-05). API 29, current physical and managed-device checks also remain open (M-06). These gates apply to release.
- [x] **7 Whiteboard implementation** — Draw on Android and web, persist the ordered session board, recover on reconnect, and support teacher clear and SVG export. [Phase 7 guide](PHASE-7.md)
- [ ] **7 Whiteboard release gate** — Verify the target Wi-Fi, client performance, supported physical tablets and institutional gateway during classroom validation (W-04 and W-05). [Team testing checklist](TESTING-CHECKLIST.md#manual-classroom-cases)

## Phases 9–12 — Validation and release

- [ ] **9 Device policies** — Test managed focus, browser restrictions and authorized recovery.
- [ ] **10 Offline** — Disconnect WAN and verify local runtime, then test LAN-loss caching and reconciliation.
- [ ] **11 Optimization** — Profile 30/50-device workloads, latency, frame drops, network, battery and thermal results.
- [ ] **12 Release** — Verify licenses, SBOM, vulnerability and secret scans, backup/restore, signed APKs and production readiness review.
