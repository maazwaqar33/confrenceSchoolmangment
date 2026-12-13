# Classroom Studio

Classroom Studio is a native Android classroom and conferencing project for an institution’s local network. It uses a Go API, MySQL Community Server, LiveKit, a React teacher workspace and a browser display receiver. The native Linux setup runs without Docker.

## After pulling

1. Read [Progress](docs/PROGRESS.md) for changes and test results and the [checklist](docs/CHECKLIST.md) for open work. Assign and record checks in the [team testing checklist](docs/TESTING-CHECKLIST.md).
2. Set up or update the local server with the [native Linux guide](docs/NATIVE-LINUX.md). Apply migrations through `004_whiteboard.sql` and refresh the restricted MySQL grants before restarting an existing API.
3. Open the shared board in the teacher workspace and Android lab using the [Phase 7 guide](docs/PHASE-7.md). Use the [Phase 6 guide](docs/PHASE-6.md) for check-ins, thumbnails and selected live viewing. The [architecture](docs/ARCHITECTURE.md) and [OpenAPI contract](contracts/openapi/phase2.yaml) describe the roadmap and API.

Existing lab guides cover [accounts and enrollment](docs/PHASE-2.md), [conference access](docs/PHASE-3.md), [projection](docs/PHASE-4.md) and [documents](docs/PHASE-5.md). Use generated lab credentials and a trusted local CA. Keep access tokens, database configuration and keys in private, ignored lab state.
