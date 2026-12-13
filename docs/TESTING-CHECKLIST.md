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

## One-at-a-time test order

Run one case, record its result, then move to the next. Start with one teacher browser and one Android emulator. Add a second synthetic student only for independent submission and deadline checks. The 30-tablet cases can wait for UAT.

| Run order | Cases | What to have ready |
| --- | --- | --- |
| 1. Phase 8 quizzes | Q-01 → Q-02 → Q-03 → Q-04 → Q-05 | Native Linux with migration 005, a trusted CA, one teacher and two synthetic students. Use [the sample quiz](PHASE-8.md#sample-quiz). |
| 2. Phase 0 feasibility | F-01 | Emulator and the [media lab](PHASE-0.md). Record the physical feasibility cases separately when hardware is available. |
| 3. Phase 1 foundation | F-02 → A-01 → A-02 → A-03 | A disposable Linux host or VM. Run available build and smoke checks. The signed offline installer and CI work remain open. |
| 4. Phase 2 accounts and enrollment | P-01 | Fresh synthetic teacher, student and device accounts. Record cutover approval and capacity baseline separately. |
| 5. Phase 3 conference | P-02 | Local LiveKit and the current lab clients. The integrated conference-client work remains open. |
| 6. Phase 4 projection | P-03 | The existing projection lab and browser receiver. The integrated capture workflows remain open. |
| 7. Phase 5 documents | P-04 | A synthetic PDF and an emulator. Repeat on low-end tablets before release. |
| 8. Phase 6 monitoring | M-01 → M-02 → M-03 → M-04 → M-06 | One enrolled test device and a browser that trusts the local media CA. |
| 9. Phase 7 whiteboard | W-01 → W-02 → W-03 → W-04 | One teacher browser and one Android student. Use a disposable database for a service restart. |
| 10. UAT | M-05 → W-05 → Q-06 | 30 physical tablets, target classroom Wi-Fi, institutional gateway and WAN disconnected. |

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
| A-04 | Server operator | Run the Phase 2, [Phase 6](PHASE-6.md#reproduce-verification), [Phase 7](PHASE-7.md#verify-in-the-lab) and [Phase 8](PHASE-8.md#reproduce-automated-verification) smoke tests with the private state and CA. Verify wrong-class denial, retries, timed receipt and grading, session rollover, whiteboard catch-up and the Phase 6 synthetic roster workload. |
| A-05 | Coordinator | Run OpenAPI lint, Gitleaks on staged and outgoing history, `govulncheck`, `npm audit` and the applicable Trivy/license scan. Record tool versions and findings and check that private lab state remains ignored. |

## Manual classroom cases

| Case | Owner | Procedure and expected result |
| --- | --- | --- |
| Q-01 | Teacher and Android testers | Start a disposable class and open **Quiz lab** on Android before publishing. In the teacher workspace select **Open quizzes**, create the [sample quiz](PHASE-8.md#sample-quiz) and publish. Verify the empty state changes to both questions with a countdown. Try to publish a second quiz before this one closes. The server accepts only one open quiz. Inspect portrait and landscape. |
| Q-02 | Android and teacher testers | Answer both questions using the sample answers and tap **Submit answers**. Verify **Submission received** appears, **Load results** shows exactly one `1/2` row, and Android shows `Score 1/2` after the deadline. Reopen Android and verify the receipt persists. |
| Q-03 | Android tester | Publish a fresh 120-second quiz. Select answers, interrupt that device's LAN link, wait for **Reconnecting** and submit. Verify it says **Submission queued until reconnect**. Restore the link before time expires. Verify one receipt on Android and one teacher results row. Rotate while the quiz is open and verify the answer selections survive. |
| Q-04 | Android tester and server operator | Use a second student with no existing receipt. Queue a response and restore network only after the deadline. Verify the app reports that the submission missed the server deadline and the results have no row for that student. Use the smoke script to verify an unchanged retry returns the original receipt and a changed retry returns `quiz_submitted`. |
| Q-05 | Teacher tester and server operator | Try an unassigned student's current quiz and stream, then try teacher results as a student and outside teacher. Verify denial and no answer key in the student snapshot. Restore assigned access, end the class, verify the Android stream closes, and check the assigned teacher can still retrieve archived grades by session ID through the API. |
| Q-06 | Performance tester, UAT | Repeat Q-01 through Q-05 on API 29 and current supported tablets through the institutional HTTPS/WSS gateway. With 30 physical tablets and WAN disconnected, record publish-to-display and submission-to-receipt median and p95, accuracy, CPU/RAM, bandwidth, frame timing, battery and temperature. Verify backup restore includes quizzes and submissions. |
| F-01 | Android and server testers | Use [Phase 0](PHASE-0.md) to verify local HTTPS/WSS, capture consent and cleanup in both orientations. Record low-RAM/API 29 hardware, managed provisioning, projector and isolated-LAN checks separately. |
| F-02 | Server operator | On a disposable native Linux host follow [the deployment guide](NATIVE-LINUX.md). Stage artifacts, apply migrations and grants, restart the services, and confirm `/healthz` and login with the local CA and WAN disconnected. Record missing installer or CI capabilities. |
| P-01 | Server operator | Follow [Phase 2](PHASE-2.md). Verify sign-in, classroom role boundaries, one-time enrollment and denial after device revocation. Restore a synthetic backup and verify permissions and records. |
| P-02 | Teacher and Android testers | Join an assigned class using [Phase 3](PHASE-3.md). Verify controls, reconnect and class-end handling on the supported clients. Record any client functionality still awaiting implementation. |
| P-03 | Teacher and Android testers | Use [Phase 4](PHASE-4.md) with a real display receiver. Verify capture denial, authorized rendering, stop and revocation. Record sustained playback and glass-to-glass latency. |
| P-04 | Teacher and Android testers | Follow [Phase 5](PHASE-5.md). Upload a synthetic PDF as teacher, synchronize pages for the assigned class, interrupt LAN access and reopen the verified copy. Verify cross-class denial and institution-approved cache retention. |
| M-01 | Android and teacher testers | Start a check-in, refresh the assigned teacher roster, then background the Android screen. Verify the server timestamp stops advancing and the online state ages out. Start a new class and verify the device awaits its first check-in. |
| M-02 | Android and teacher testers | Decline thumbnail capture and verify no preview arrives. Grant consent for the synthetic window. Verify the capture indicator, 320×180 preview, teacher opt-in, explicit Stop and class-end cleanup. Repeat in portrait and landscape. |
| M-03 | Teacher and server testers | With thumbnails active, try the roster as a student and as an outside teacher. Both must be denied. Revoke the publishing enrollment while the assigned teacher remains connected. Verify the preview clears and the audit entry records authorized teacher access. |
| M-04 | Android and teacher testers | Follow [selected live viewing](PHASE-6.md#request-a-selected-live-view) with a browser that trusts the local media CA. Select one enrolled device. Decline once, then accept a fresh request. Verify visible capture, that only the selected device’s screen video renders, and that it ends on Stop, class end or revocation. Verify reconnect after revocation or expiry is denied. |
| M-05 | Performance tester, UAT | On 30 physical tablets, repeat M-01 through M-04 as applicable with the WAN disconnected. Record check-in and thumbnail success, thumbnail refresh, live latency, dropped frames, packet loss, client/server CPU and RAM, network, battery and temperatures. Record median and p95 with workload duration and device models. |
| M-06 | Android tester | Repeat M-01 through M-04 on the oldest supported API 29 tablet and a current supported tablet. Check permissions, lock/unlock, landscape, backgrounding and a lost/reconnected LAN. Verify trust provisioning on managed devices. |
| W-01 | Teacher and Android testers | Open the [whiteboard](PHASE-7.md#use-the-shared-board) for an active class. Draw from both clients and verify each finished stroke appears on the other. Check portrait and landscape, empty board, visible pen selection and SVG export. Verify the teacher can clear and the student has no clear control. |
| W-02 | Server operator and Android tester | Interrupt LAN access on one client. Verify the read-only board and reconnect indicator. Draw while that client is offline from the other client, then restore access and verify all confirmed strokes arrive once. Restart the API while the session is active and confirm the board persists. |
| W-03 | Teacher tester and server operator | Follow and write as an outside teacher, unassigned student, display, admin or revoked user. Verify denial. Remove an active participant, then end the class. Verify both changes close affected streams, clear displayed content and prevent further writes. Verify only teacher clear produces a privileged audit entry; retry the same ID and inspect the audit count. |
| W-04 | Android and teacher testers | Repeat W-01 through W-03 via the institutional HTTPS/WSS endpoint on an API 29 tablet and a current low-end tablet. Verify local CA provisioning, background/foreground behavior and portrait and landscape touch response. |
| W-05 | Performance tester, UAT | With 30 physical tablets and WAN disconnected, measure finished-stroke-to-visible latency under realistic concurrent drawing. Record median and p95 against the 200 ms target, client and server CPU/RAM, bandwidth, frame timing/drops, battery and temperature. Record the sample size, workload and device models. |

For a classroom release, the coordinator records open failures, missing device profiles and the reviewer’s decision in [Progress](PROGRESS.md). The phase checklist records implementation and release gates separately. [Project checklist](CHECKLIST.md)
