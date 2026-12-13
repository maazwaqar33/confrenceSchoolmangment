# Conference credentials

Phase 3 starts with the server-side join path. The existing Go API checks the active session, role and roster against MySQL before issuing a one-minute LiveKit token. An assigned teacher and student receive the same publishing authority for camera and microphone. Administrator and display accounts have separate workflows. Tokens for successive sessions use different opaque room and participant names.

The backend signs only the documented LiveKit HS256 join claims using the Go standard library. Authorization is decided before signing. This adds no runtime service or module dependency and leaves the LiveKit management endpoints private. Deploy the token issuer with the same protected signing key as the local SFU and a trusted WSS origin. Existing deployments can leave the optional settings unset.

Issuance authorization is independent from the lifetime of a LiveKit connection. Production readiness requires enforcing class end, roster removal and account revocation for connected or reconnecting clients. See the [Phase 3 guide](../PHASE-3.md) and [LiveKit token lifecycle](https://docs.livekit.io/frontends/reference/tokens-grants/).
