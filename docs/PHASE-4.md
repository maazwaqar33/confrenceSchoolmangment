# Phase 4 projection lab

An assigned teacher can get a credential to publish screen video to a dedicated projection room. An assigned display account can subscribe in that room. The React/TypeScript projector receiver displays one screen video at a time and supports full screen. The lab starts with synthetic content and uses the existing native MySQL, Go, Nginx and LiveKit services. [Project checklist](CHECKLIST.md)

## Start the services

1. Follow the [native Linux guide](NATIVE-LINUX.md) to start the media lab and API.
2. Configure the protected signing file and trusted WSS origin from the [Phase 3 guide](PHASE-3.md#run-the-native-lab). Set `CLASSROOM_PROJECTION_LAB=1` before starting the API. Keep the lab on loopback or an isolated bench.
3. Build and open the projector from the repository using a staged Node 24 toolchain and npm lockfile dependencies.

```bash
cd apps/display-receiver
npm ci
npm run build
npm run preview -- --host 127.0.0.1 --port 4174
```

Use the loopback preview for local development. Serve the built `dist` files through a trusted local HTTPS gateway for a separate display device. The build bundles its dependencies locally and requires no CDN. Browsers must trust the configured LiveKit WSS certificate. Stage the lockfile packages and compiler before disconnecting WAN. [LiveKit screen sharing](https://docs.livekit.io/transport/media/screenshare/)

## Connect to a rehearsal

1. Assign separate teacher and display accounts to a synthetic classroom and start a session using the [API contract](../contracts/openapi/phase2.yaml).
2. Send `POST /api/v1/classrooms/{classroomID}/sessions/{sessionID}/projection-token` with the signed-in teacher's or display account's bearer credential. The same endpoint enforces different permissions from the account role. The returned media credential is valid for one minute. Keep it in memory and request it close to join time.
3. Open the projector page. Use the `server_url` and `token` from the **display** response. The receiver waits for the screen track and shows it on the stage. Use **Full screen** for presentation and **Disconnect display** to leave.
4. Use the **teacher** response with a compatible test publisher. The existing Android feasibility probe accepts the WSS origin and room token and uses the system MediaProjection consent flow. Use only a synthetic app window if exercising capture, and stop the share when the rehearsal ends. [Android consent and resource release](https://developer.android.com/media/grow/media-projection)

Student-led projection and the dedicated teacher capture UI remain open. Class end and roster changes stop new credentials. Existing SFU connections and refreshed credentials still require live eviction and reconnect enforcement. Use synthetic data until these controls and the physical projector tests pass.

## Verification

With the disposable MySQL API and native media lab running, set their state paths as in the [native Linux guide](NATIVE-LINUX.md). Then run:

```bash
export PHASE3_LIVEKIT_URL=wss://127.0.0.1:18443
export PHASE3_LIVEKIT_CA_FILE="$PHASE0_STATE_DIR/ca.crt"
export PHASE4_PROJECTION=1
node deployment/phase2/smoke.mjs
```

The smoke exercises Phase 2, conference joins, restricted projection roles and denial after session end. Set `PHASE2_API_ORIGIN` for an alternate HTTPS listener. For browser layout and failure recovery run `npm run build` and `npm test` in `apps/display-receiver` with a staged Chromium browser. Set `DISPLAY_BROWSER_PATH` to use an installed Chromium executable. See [Progress](PROGRESS.md) for results and remaining hardware checks.
