# Phase 7 shared whiteboard

An assigned teacher or student can draw on the board for an active class. Finished strokes synchronize as vector data. The teacher can clear the class board and download the current canvas as an SVG. Strokes and clears survive an API restart while the session remains active. The tablet keeps the current view in memory during a brief network interruption and resumes from its last confirmed revision.

## Update an existing server

Use the [native Linux deployment guide](NATIVE-LINUX.md) to stage the Go binary, institutional CA and MySQL. With the API stopped and the database backed up, run `classroom migrate` with the protected owner DSN. Run `deployment/native-linux/provision-mysql.sh grants /run/mysqld/mysqld.sock` with the provisioning administrator. Restore the runtime configuration with the restricted API DSN before restarting. Check `/healthz` with the local CA. Do not start the new binary on a schema without migration `004_whiteboard.sql`.

Serve the teacher workspace from the trusted HTTPS endpoint with same-origin `/api` routing. If the institution uses a gateway, forward the WebSocket upgrade for `/api/v1/classrooms/*/sessions/*/whiteboard/events` and preserve the originating Host for the same-origin check. The existing direct API deployment also accepts Android HTTPS and WSS. For local browser development, Vite preview takes `TEACHER_API_ORIGIN` and `TEACHER_API_CA_FILE` and proxies to the trusted API. Bind that preview to loopback.

## Use the shared board

1. Start a disposable class with an assigned teacher and student. Give testers their own temporary user credentials stored privately.
2. In `apps/teacher-web`, build and open the teacher workspace. Connect to the active classroom and select **Open whiteboard**.
3. In the Android feasibility app, choose **Whiteboard lab**, enter the trusted HTTPS API address, classroom ID and user access token, and select **Open whiteboard**. The debug app uses the same lab CA resource as the documents and device labs.
4. Select a pen color and draw. Each finished stroke appears on the other client. The teacher can choose **Clear board** or **Export SVG**. Keep exports in approved private storage.
5. Disconnect one client's network and restore it. The board stays readable in memory during reconnect. Drawing resumes after catch-up. If a write could not be confirmed, retry it once the board reconnects. The same operation ID prevents duplicate strokes.
6. End the session or remove a member. Verify the affected client loses access and clears its view. A new session starts with an empty board.

The Android lab clears its in-memory view and token when backgrounded. The current board is a standalone canvas. PDF overlay, export from the tablet and offline editing are outside this implementation.

## Protocol

Bearer-authenticated `POST /api/v1/classrooms/{classroomID}/sessions/{sessionID}/whiteboard/operations` accepts a stroke with a UUIDv4 `id`, an allowlisted `color` and 1–96 integer points in a shared 1600×1000 coordinate space. Only an assigned teacher can send `kind: clear`. The server assigns an increasing `revision`, returns `201` on creation and `200` for the same user's unchanged retry. A changed retry returns `409`. A class can hold 768 visible strokes and 4,096 total operations. Teacher clear is audited, while ordinary drawing creates board events.

The `/whiteboard/events` WSS upgrade has a five-second authentication window. The first client text frame supplies `token` and `after`. Use `after: 0` for a new view. The server sends text batches with `after`, `ready`, `events` and optional `reset`. Apply events in increasing revision order and remember the final confirmed revision. On `reset`, clear the local board before applying the batch. `ready` signals catch-up, and close code `1008` signals that classroom access ended. Keep credentials and frames containing credentials out of access logs. The Go service bounds handshakes and viewers, and limits each batch to 64 events. [OpenAPI contract](../contracts/openapi/phase2.yaml)

## Verify in the lab

Run against a disposable native MySQL lab after applying migrations and grants. Node verifies the API certificate with the lab CA.

```bash
export PHASE2_STATE_DIR="$PWD/deployment/native-linux/lab-state"
export PHASE2_API_ORIGIN=https://127.0.0.1:8444
export NODE_EXTRA_CA_CERTS="$PHASE2_STATE_DIR/ca.crt"
node deployment/phase7/smoke.mjs
```

The smoke exercise creates synthetic accounts, tests a denied outsider and removed member, writes 72 strokes through HTTPS, measures their arrival over WSS and checks two-batch snapshot recovery after reconnect. For the full test matrix, use cases W-01 through W-05. [Team testing checklist](TESTING-CHECKLIST.md#manual-classroom-cases)
