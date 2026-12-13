# Classroom Studio

Classroom Studio is a native Android classroom and conferencing project for an institution’s local network. It uses a Go API, MySQL Community Server, LiveKit, a React teacher workspace and a browser display receiver. The native Linux setup runs without Docker.

## After pulling

1. Read [Progress](docs/PROGRESS.md) for changes and test results and the [checklist](docs/CHECKLIST.md) for open work. Assign and record checks in the [team testing checklist](docs/TESTING-CHECKLIST.md).
2. Set up or update the local server with the [native Linux guide](docs/NATIVE-LINUX.md). Apply migrations and refresh the restricted MySQL grants before restarting an existing API. The current schema includes `003_device_presence.sql`.
3. Use the [Phase 6 guide](docs/PHASE-6.md) to verify Android check-ins, consent-based thumbnails and selected LiveKit viewing. The [architecture](docs/ARCHITECTURE.md) describes the roadmap and the [OpenAPI contract](contracts/openapi/phase2.yaml) describes the current API.

Existing lab guides cover [accounts and enrollment](docs/PHASE-2.md), [conference access](docs/PHASE-3.md), [projection](docs/PHASE-4.md) and [documents](docs/PHASE-5.md). Use generated lab credentials and a trusted local CA. Keep access tokens, database configuration and keys in private, ignored lab state.
