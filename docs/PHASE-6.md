# Phase 6 device status lab

An enrolled Android device checks in while its device status screen is open. The assigned teacher can see the enrolled devices for the active session in the teacher workspace. Use the [project checklist](CHECKLIST.md) to track the remaining monitoring gates.

## Update the native server

Use the existing [native Linux setup](NATIVE-LINUX.md). For an existing test database, keep a backup and use its private state directory and socket. Run the provisioner as the MySQL administrator. Restart the API with the updated binary after these commands succeed.

```bash
export PHASE2_STATE_DIR="$PWD/deployment/native-linux/lab-state"
mysql_socket=/run/mysqld/mysqld.sock
go -C server build -trimpath -o "$PHASE2_STATE_DIR/classroom" ./cmd/classroom
node deployment/phase2/run.mjs "$PHASE2_STATE_DIR/classroom" migrate
bash deployment/native-linux/provision-mysql.sh grants "$mysql_socket"
node deployment/phase2/run.mjs "$PHASE2_STATE_DIR/classroom" serve
```

Create a test classroom with one assigned teacher and one enrolled student device using the [Phase 2 API](PHASE-2.md). Start a session and keep the teacher and enrolled-device credentials in private lab state. The Android lab accepts the device credential returned by enrollment. The teacher workspace accepts a teacher access token returned by login.

## Run the clients

Build the [Android lab](PHASE-5.md) with the API’s CA using the existing `PHASE5_API_CA_FILE` debug build option. Open **Device status lab**, enter the API origin and paste the enrolled device credential. Select **Start check-ins**. For an emulator on the lab host, `adb -s emulator-5554 reverse tcp:8444 tcp:8444` makes the default native API reachable as `https://127.0.0.1:8444`. Enter the origin matching your listener and certificate. Leaving the screen or selecting **Stop check-ins** cancels the check-in loop and clears the credential. A valid device waits for an active class after an HTTP 409 and retries in the foreground. Release trust provisioning still requires validation on institutional devices.

Build the workspace from staged npm packages. For a local test, Vite forwards `/api/` to the trusted HTTPS API without sharing its credentials with clients. Serve the built files and API on the same HTTPS origin for a classroom installation. Retain the native API’s peer-address protections when configuring that gateway.

```bash
cd apps/teacher-web
npm ci --offline
npm run build
TEACHER_API_ORIGIN=https://127.0.0.1:8444 \
TEACHER_API_CA_FILE="$PHASE2_STATE_DIR/ca.crt" \
npm run preview -- --host 127.0.0.1 --port 4175
```

Open `http://127.0.0.1:4175` on the development host. Enter the classroom ID and teacher token. Use **Refresh status** to reload the first page. **Next page** advances through at most 50 devices per request. Disconnect clears the token and displayed roster. The workspace keeps its last successful snapshot until a refresh, disconnect or failed request.

## Interpret check-ins

- **Online** means the server received a check-in in the previous 60 seconds. Each running client waits 20 seconds between completed requests. The server coalesces repeat writes within 10 seconds for the same session.
- **Offline** means a device checked in earlier in the current session and its last check-in is older than the online window.
- **Awaiting first check-in** means that enrollment has yet to check in during the current session. A new session starts with this state for every device.

The API derives classroom and session from the active enrollment. It drops expired, revoked and out-of-roster devices from the roster and audits successful teacher reads. Status describes recent device connectivity. Attendance is recorded by the existing attendance feature.

## Reproduce verification

Run `node deployment/phase6/smoke.mjs` from the repository root with `PHASE2_STATE_DIR`, `PHASE2_API_ORIGIN` and `NODE_EXTRA_CA_CERTS` set for a disposable native Linux lab. The script enrolls 30 synthetic devices, checks authorization and session rollover, and reports HTTPS timing without credentials. To verify both clients with those devices, point `PHASE6_CLIENT_FIXTURE` at a new file inside your ignored private state directory. The fixture keeps the replacement session open and includes an expiring teacher token and a device credential. End the test session and revoke the synthetic device credential when finished.

Run `npm test` in `apps/teacher-web` with Playwright’s Chromium staged, or set `TEACHER_BROWSER_PATH` to a locally installed Chrome binary. The Android build, lint and Compose checks run with `assembleDebug lintDebug testDebugUnitTest connectedDebugAndroidTest`. Re-run with the oldest supported Android version and an institution tablet before release. Use the [progress log](PROGRESS.md) for the tested environments and results.
