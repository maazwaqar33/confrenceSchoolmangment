# Projection lab isolation

Phase 4 begins with an opt-in native lab for teacher-to-display projection. It uses the existing authentication, MySQL roster and LiveKit signer. Projection has a different opaque room namespace from conference media. An assigned teacher receives screen-video publishing authority, and an assigned display account receives subscription authority. The backend checks the exact active session and writes a projection access audit. Camera, screen audio, data publishing and room administration are unavailable to projection lab credentials.

The browser receiver uses React and React DOM 19.3.1 (MIT) and LiveKit Client 2.26.3 (Apache-2.0), with TypeScript, Vite and Playwright confined to build and test. These follow the approved web and media stack. Lock dependencies and stage the static build for LAN use. Load the LiveKit SDK on connection and attach only a single selected screen video. There is no new runtime server or database migration. [React license](https://github.com/facebook/react/blob/v19.3.1/LICENSE) · [LiveKit client license](https://github.com/livekit/client-sdk-js/blob/v2.26.3/LICENSE)

Keep the feature in the synthetic lab until capture consent, presenter handoff and the class-end and reconnect lifecycle are verified for both teacher and student workflows. [Phase 4 guide](../PHASE-4.md)
