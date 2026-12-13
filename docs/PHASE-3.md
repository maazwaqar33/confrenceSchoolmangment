# Phase 3 conference access

The application API issues a LiveKit credential to a signed-in, assigned teacher or student for a specific active classroom session. Configure the feature on the isolated lab to test the first connection path. Follow [Progress](PROGRESS.md) and the [checklist](CHECKLIST.md) for remaining media and client work.

## Run the native lab

Start the API and LiveKit following the [native Linux setup](NATIVE-LINUX.md). Before starting the API, pass the WSS origin clients will connect to and the protected LiveKit JSON credential file. Its `key` and `secret` values must match a key configured on the local SFU. Use the lab's generated `credentials.json` file or a protected `livekit-credentials.json` stored outside the checkout. Grant read access only to the API service account. Keep the signing credential off clients.

```bash
export CLASSROOM_LIVEKIT_URL=wss://127.0.0.1:18443
export CLASSROOM_LIVEKIT_CREDENTIALS_FILE="$PHASE0_STATE_DIR/credentials.json"
node deployment/phase2/run.mjs "$PHASE2_STATE_DIR/classroom" serve
```

The loopback origin works for a client on the same host. Configure the trusted local WSS hostname for a separate client. Choose a DNS name present in the signaling certificate and keep server clocks synchronized. With both settings omitted, the API still serves accounts and classrooms and returns 503 for an authorized conference request.

## Join a classroom conference

1. Sign in and obtain the current session ID through the [HTTPS API contract](../contracts/openapi/phase2.yaml).
2. Send `POST /api/v1/classrooms/{classroomID}/sessions/{sessionID}/conference-token` with the signed-in user's bearer credential and an empty body.
3. Connect the client SDK using the returned `server_url` and `token` before `expires_at`. Request a new credential through the API for a new join. Use selective subscriptions and keep the camera and microphone off until the user enables them.

The API issues a credential valid for one minute, with a five-second not-before allowance for clock skew. Each session has a distinct room and each account has a stable, opaque participant identity within that room. The grants allow camera, microphone and track subscriptions. They deny data publishing and omit room management and recording grants. The API checks current membership, the classroom and the exact session ID at issuance.

Ending the session, removing a member or disabling an account prevents new issuance. Already connected clients and valid SFU-refreshed credentials can outlive application authorization. Implement and verify live eviction and reconnection enforcement before enabling the feature institution-wide. [LiveKit token lifecycle](https://docs.livekit.io/frontends/reference/tokens-grants/)

## Verify

With `PHASE2_STATE_DIR` set for the disposable API lab and `PHASE0_STATE_DIR` set for the native media lab, run:

```bash
export PHASE3_LIVEKIT_URL=wss://127.0.0.1:18443
export PHASE3_LIVEKIT_CA_FILE="$PHASE0_STATE_DIR/ca.crt"
node deployment/phase2/smoke.mjs
```

Set `PHASE2_API_ORIGIN` if the API uses a non-default port. The smoke runs the existing account, enrollment and classroom checks. It also connects teacher and student signaling with the API-issued credentials over verified TLS and checks denied roles, cross-classroom access and issuance after session end. See [Phase 2 test settings](PHASE-2.md#run-the-go-checks) for the Go integration and race suite.
