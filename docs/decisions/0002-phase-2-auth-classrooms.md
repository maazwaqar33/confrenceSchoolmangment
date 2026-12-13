# Phase 2 accounts and classroom access

The [native Linux and MySQL decision](0003-native-linux-mysql.md) supersedes this record?s database and deployment choices.

The owner approved Phase 2 after reviewing the feasibility handoff. The physical Phase 0 gates remain open. This work adds the Go service, a PostgreSQL migration and a local test deployment needed by Phase 2. Shared client shells, general CI and the remaining Phase 1 foundation are still pending.

1. Run the backend over verified local HTTPS and connect to PostgreSQL with hostname verification or a local Unix socket. Separate the schema owner from the API login. Keep one Go process and one PostgreSQL instance.
2. Implement administrator-provisioned accounts, classroom membership, standard-mode enrollment and classroom sessions. Store Argon2id password hashes and SHA-256 digests of independent, random bearer credentials. Require a signed-in assigned student to redeem a short-lived, single-use enrollment code.
3. Use database transactions for single-use redemption, session transitions, roster changes and their audit events. Limit unauthenticated password work and request sizes. Phase 2 starts with one API instance, so the per-peer login budget is process-local.
4. Prove account and device revocation, membership isolation, token replay rejection, concurrent start and redemption, verified TLS, and backup restoration against real PostgreSQL. Measure password cost and classroom requests on a stated local workload. The original roadmap gates remain in [Architecture](../ARCHITECTURE.md).

Devices enroll in standard mode. Future managed enrollment must verify institution ownership and Android management state before granting device-wide policies. Classroom sessions describe membership and attendance. Conference media tokens belong to Phase 3.

The test database uses PostgreSQL 18.7 on a pinned Alpine 3.24 parent. Trivy identified an older Go toolchain in the upstream `gosu` helper and affected BusyBox packages. The lab image uses Alpine's `su-exec` for the same privilege drop, removes the old binary and updates the affected packages at image build time. This preserves the upstream database initializer and avoids fetching packages during runtime. The API lab exposes its own HTTPS listener and leaves gateway integration with the remaining foundation work.
