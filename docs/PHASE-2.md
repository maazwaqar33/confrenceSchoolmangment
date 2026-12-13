# Phase 2 local test guide

Phase 2 provides the local HTTPS API for accounts, classroom membership, standard-mode device enrollment and classroom sessions. Follow the [native Linux setup](NATIVE-LINUX.md#phase-2-api-lab) to start MySQL and the API with no containers. Use the [project checklist](CHECKLIST.md) for outstanding Phase 2 gates. The previous PostgreSQL lab can be reproduced from revision `dbe3dee`.

## API workflow

Use the full [OpenAPI contract](../contracts/openapi/phase2.yaml) for request shapes, response types, credentials and paths. IDs are decimal strings. Responses that carry credentials set `Cache-Control: no-store`.

| Role | Workflow |
| --- | --- |
| Administrator | Provision accounts and classrooms, assign members, issue or revoke student enrollment codes, review devices and revoke their credentials. Can also start and end classroom sessions. |
| Assigned teacher | Read the assigned classroom and start or end its session. An idempotent start returns the current session if it already exists. |
| Assigned student | View the active session, record attendance, and redeem a code issued for the signed-in student in that classroom. |
| Assigned display | View the active session of its assigned classroom. Media permissions and projection credentials are handled in later media phases. |
| Enrolled device | Authenticate with its own credential and inspect its standard-mode assignment. User credentials and device credentials have separate scopes. |

User credentials expire after eight hours. Enrollment codes expire after ten minutes, are consumed once, and are replaced when an administrator issues a new code for the same student and classroom. Standard device credentials expire after 30 days and can be revoked at any time. The API allows up to five active devices per student and classroom. Roster removal invalidates outstanding enrollment codes and revokes the student's existing devices for that classroom. Reassignment requires fresh enrollment. Account disablement invalidates the account's active user and device credentials. Administrators are protected from API disablement in this phase.

The HTTPS service limits login attempts to 12 per peer address per minute and allows four concurrent Argon2id operations. Each Argon2id operation uses 19 MiB. Use the direct listener for this lab. Future reverse proxy deployment needs a trusted source-address design to preserve per-peer budgets.

## Run the Go checks

Point to a disposable native MySQL lab with the schema account, restricted API account and bootstrap password already provisioned. The integration test creates synthetic accounts and classrooms. Run the race detector on Linux or WSL with a supported C compiler.

```bash
export PHASE2_TEST_OWNER_DSN_FILE="$PHASE2_STATE_DIR/owner.dsn"
export PHASE2_TEST_API_DSN_FILE="$PHASE2_STATE_DIR/api.dsn"
export PHASE2_TEST_ADMIN_PASSWORD_FILE="$PHASE2_STATE_DIR/admin-password"
go -C server test -race -count=1 -v ./...
go -C server vet ./...
go -C server mod verify
node deployment/phase2/smoke.mjs
```

The [native deployment guide](NATIVE-LINUX.md#move-an-existing-postgresql-phase-2-database) covers database migration and backup restoration. [Progress](PROGRESS.md) lists the tested environment and outstanding gates.
