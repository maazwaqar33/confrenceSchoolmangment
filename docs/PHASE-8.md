# Phase 8 timed classroom quizzes

The teacher publishes a multiple-choice quiz from the teacher workspace. The student receives it in the Android lab and submits one set of answers. MySQL stores the submission, receipt and grade. The teacher can see results and quiz history for the current class session. An assigned teacher can retrieve earlier session results through the API using the classroom and session IDs.

## Update the server

On the existing native Linux installation, follow the [native Linux guide](NATIVE-LINUX.md). Back up the database, apply migrations through `005_quizzes.sql` with the protected owner DSN, refresh the restricted MySQL grants, then restart the Go API. Verify `/healthz` through the trusted local CA. The runtime account requires SELECT and INSERT on `quizzes` and `quiz_submissions`.

Build the teacher workspace and the Android debug app. In the Android lab build, use the existing `PHASE5_API_CA_FILE` setting to stage the lab CA. For the institution's gateway, preserve the student's Authorization header and forward the `/quiz/events` WebSocket upgrade. Local runtime uses native Linux and MySQL without Docker or WAN access.

## Sample quiz

1. Use one teacher browser and one emulator first. Start an active class with an assigned teacher and two synthetic student accounts. Keep tokens and captures in private lab state.
2. In Android, tap **Quiz lab**. Enter the trusted API address, classroom ID and assigned student token. Tap **Open quizzes**. The screen should say it is waiting for the teacher.
3. In the teacher workspace connect to the same class and choose **Open quizzes**. Enter **Networking check** as the title and **120** seconds as the duration. Add the two questions below, mark the correct choices and tap **Publish quiz**.

| Prompt | Choices, in order | Correct |
| --- | --- | --- |
| Which network is local? | Local area network, Public internet | Local area network |
| Which device forwards traffic between networks? | Keyboard, Router | Router |

4. On Android, choose **Local area network** and **Keyboard**, then tap **Submit answers**. Verify the receipt. In the teacher browser choose **Load results** and check one student row with `1/2`. When time expires, Android should show `Score 1/2`.
5. Run the remaining cases one at a time. Use a fresh quiz for each reconnect case, so the first accepted response does not affect a late-submission test. Record actual results under Q-01 through Q-06. [Testing order](TESTING-CHECKLIST.md#one-at-a-time-test-order)

## Server behavior

- Each active classroom session can publish up to 100 quizzes with one open at a time. Each quiz has 1–10 questions, 2–4 distinct options per question and a 15–3600-second duration. Publication is audited. Quiz content stays fixed after publication.
- An authorized Android client receives a fresh sanitized snapshot on its read-only WSS connection and on reconnect. The countdown uses the server time in the frame and the device's monotonic clock. The database clock decides whether to accept a new response. The Android screen may take a few seconds after the countdown ends to display a confirmed score.
- A submission is unique per quiz and student. The same answers return the original receipt; changed answers return `quiz_submitted`. A first response after the cutoff returns `quiz_closed`. Student snapshots exclude correct options and show only that student's score after the deadline.
- The Android client queues one response in memory while the quiz screen remains active. Restoring the LAN retries that response. Leaving the screen, backgrounding the app or restarting it clears the local queue and token. A receipt already stored on the server remains available when the student reconnects to the active session.
- This phase supports teacher-authored multiple-choice quizzes and automatic marking. The teacher history in the workspace lists quizzes in the current session. Use the teacher API to retrieve a completed session's grades. Durable background/offline submission storage remains part of the later offline work. [OpenAPI contract](../contracts/openapi/phase2.yaml)

## Reproduce automated verification

Run against a disposable native Linux and MySQL lab with the updated migration and grants. The script provisions synthetic accounts, waits for a real server deadline, and checks duplicate protection, late rejection, answer-key privacy, marks, history and post-class results.

```bash
export PHASE2_STATE_DIR="$PWD/deployment/native-linux/lab-state"
export PHASE2_API_ORIGIN=https://127.0.0.1:8444
export NODE_EXTRA_CA_CERTS="$PHASE2_STATE_DIR/ca.crt"
node deployment/phase8/smoke.mjs
```
