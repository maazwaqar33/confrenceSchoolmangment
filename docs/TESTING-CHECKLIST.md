# Team testing checklist

Use this checklist for a specific Git revision. Copy the run record below for each test run into an institution-approved private location. One person may cover several roles. Keep passwords, access tokens, private keys, student data and raw captures out of Git. Use synthetic accounts, screens and files for evidence.

## Assign the work

| Role | Responsibility | Suggested setup |
| --- | --- | --- |
| Coordinator | Record the revision, assign case IDs, collect evidence and review release gates | Git, the [project checklist](CHECKLIST.md) and the [progress log](PROGRESS.md) |
| Server operator | Run Go, MySQL, TLS, restore and isolated LAN cases | Native Linux server, MySQL Community Server, Nginx and LiveKit |
| Teacher tester | Exercise authorized and unauthorized web workflows and capture UI evidence | Teacher browser, assigned teacher and teacher from another class |
| Android tester | Exercise enrollment, permissions, offline and device behavior | Emulator first, then current and low-end institution tablets |
| Performance tester | Measure the 30-device classroom and record percentiles and resource use | Target Wi-Fi, server, tablets and a second observer or camera |

## Run record

```text
Revision:
Date, time and timezone:
Environment: Linux, MySQL and LiveKit versions; browser; Android API/device; Wi-Fi/AP; WAN state
Case ID:
Tester:
Result: PASS / FAIL / NOT RUN
Actual observation and measurements:
Private evidence reference:
Issue or reason for NOT RUN:
Reviewer:
```

Use one result per case and device profile. Mark prerequisites that prevent execution as **NOT RUN**. A failure needs the actual result and reproduction notes. Repeat failed cases on the fixed revision. Use the [architecture targets](ARCHITECTURE.md#10-initial-performance-acceptance-targets) when recording measurements and approval.

## Shared setup

- [ ] Create a disposable classroom on the [native Linux stack](NATIVE-LINUX.md), apply migrations and restricted MySQL grants, and verify the API certificate through the local CA.
- [ ] Create two classes, an assigned teacher, an outside teacher, enrolled students and a display account. Use a separate profile for each browser role.
- [ ] Record the exact app builds and the number and models of devices. Check that the teacher browser and Android devices trust the local CA.
- [ ] Keep a synthetic PDF and synthetic app window ready. Explicitly grant capture only on the test device and chosen test content.

## Automated and lab checks

| Case | Owner | Procedure and expected result |
| --- | --- | --- |
| A-01 | Server operator | Run `go -C server fmt ./...`, `go -C server vet ./...`, `go -C server test -race -count=1 ./...`, `go -C server mod verify` and `go -C server build ./...`. Configure both test DSN files for the disposable MySQL lab and verify the lifecycle test actually runs. |
| A-02 | Android tester | Run `gradle -p feasibility/android assembleDebug lintDebug testDebugUnitTest connectedDebugAndroidTest`. Record the emulator serial, test count, warnings and any task with no sources. |
| A-03 | Teacher tester | In `apps/teacher-web`, run `npm ci --offline`, `npm run build` and `npm test` with the staged browser. Inspect wide and narrow screenshots, keyboard controls, loading, empty states and access errors. |
| A-04 | Server operator | Run the Phase 2 and [Phase 6 HTTPS smoke tests](PHASE-6.md#reproduce-verification) with the private state and CA. Verify wrong-class denial, replay denial, session rollover and the seeded 30-device workload. |
| A-05 | Coordinator | Run OpenAPI lint, Gitleaks on staged and outgoing history, `govulncheck`, `npm audit` and the applicable Trivy/license scan. Record tool versions and findings and check that private lab state remains ignored. |

## Manual classroom cases

| Case | Owner | Procedure and expected result |
| --- | --- | --- |
| P-01 | Server operator | Follow [Phase 2](PHASE-2.md). Verify sign-in, classroom role boundaries, one-time enrollment and denial after device revocation. Restore a synthetic backup and verify permissions and records. |
| P-02 | Teacher and Android testers | Join an assigned class using [Phase 3](PHASE-3.md). Verify controls, reconnect and class-end handling on the supported clients. Record any client functionality still awaiting implementation. |
| P-03 | Teacher and Android testers | Use [Phase 4](PHASE-4.md) with a real display receiver. Verify capture denial, authorized rendering, stop and revocation. Record sustained playback and glass-to-glass latency. |
| P-04 | Teacher and Android testers | Follow [Phase 5](PHASE-5.md). Upload a synthetic PDF as teacher, synchronize pages for the assigned class, interrupt LAN access and reopen the verified copy. Verify cross-class denial and institution-approved cache retention. |
| M-01 | Android and teacher testers | Start a check-in, refresh the assigned teacher roster, then background the Android screen. Verify the server timestamp stops advancing and the online state ages out. Start a new class and verify the device awaits its first check-in. |
| M-02 | Android and teacher testers | Decline thumbnail capture and verify no preview arrives. Grant consent for the synthetic window. Verify the capture indicator, 320×180 preview, teacher opt-in, explicit Stop and class-end cleanup. Repeat in portrait and landscape. |
| M-03 | Teacher and server testers | With thumbnails active, try the roster as a student and as an outside teacher. Both must be denied. Revoke the publishing enrollment while the assigned teacher remains connected. Verify the preview clears and the audit entry records authorized teacher access. |
| M-04 | Android and teacher testers | Follow [selected live viewing](PHASE-6.md#request-a-selected-live-view) with a browser that trusts the local media CA. Select one enrolled device. Decline once, then accept a fresh request. Verify visible capture, that only the selected device’s screen video renders, and that it ends on Stop, class end or revocation. Verify reconnect after revocation or expiry is denied. |
| M-05 | Performance tester | On 30 physical tablets, repeat M-01 through M-04 as applicable with the WAN disconnected. Record check-in and thumbnail success, thumbnail refresh, live latency, dropped frames, packet loss, client/server CPU and RAM, network, battery and temperatures. Record median and p95 with workload duration and device models. |
| M-06 | Android tester | Repeat M-01 through M-04 on the oldest supported API 29 tablet and a current supported tablet. Check permissions, lock/unlock, landscape, backgrounding and a lost/reconnected LAN. Verify trust provisioning on managed devices. |
| W-01 | Teacher and Android testers | When Phase 7 is available, draw on two clients in the same class. Verify stroke order, reconnect recovery from a persisted snapshot, duplicate handling and cross-class denial. |

For a classroom release, the coordinator records open failures, missing device profiles and the reviewer’s decision in [Progress](PROGRESS.md). The phase checklist records implementation and release gates separately. [Project checklist](CHECKLIST.md)
