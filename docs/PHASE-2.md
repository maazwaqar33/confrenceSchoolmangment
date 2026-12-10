# Phase 2 local test guide

Phase 2 adds the local Go HTTPS API for accounts, classroom membership, standard-mode device enrollment and classroom sessions. The owner approved this scope with physical feasibility testing deferred. The Android feasibility probe and the remaining Phase 1 client and CI work are separate from this backend. [Decision record](decisions/0002-phase-2-auth-classrooms.md)

## Resume the prepared Windows lab

This workspace retains the tested executable, database image, verification volume and temporary lab credentials. While its certificates are valid, resume it from the repository root:

```powershell
docker compose -p classroom-studio-phase2-verify -f deployment/phase2/compose.yaml up -d --no-build --pull never --wait
node deployment/phase2/run.mjs .phase2-tools/classroom.exe serve
```

In a second terminal run `node deployment/phase2/smoke.mjs`. Press Ctrl+C in the API terminal and run `docker compose -p classroom-studio-phase2-verify -f deployment/phase2/compose.yaml down` to stop the prepared lab. The following setup is for a fresh checkout or an empty lab.

## Start a disposable lab

From the repository root, use Go 1.27.5, Node 24, OpenSSL 3, and Docker Compose. If `openssl` is unavailable on Windows, set `PHASE2_OPENSSL` to your installed executable. Docker may fetch the pinned PostgreSQL base and signed Alpine packages when building the database image. The compiled Go service and built database image run with all artifacts staged locally.

```powershell
# With Git for Windows, if OpenSSL is not already on PATH
$env:PHASE2_OPENSSL = 'C:\Program Files\Git\usr\bin\openssl.exe'
node deployment/phase2/setup.mjs
docker compose -f deployment/phase2/compose.yaml build
docker compose -f deployment/phase2/compose.yaml up -d --no-build --pull never --wait
New-Item -ItemType Directory -Path .phase2-tools -Force | Out-Null
go -C server build -trimpath -o ../.phase2-tools/classroom.exe ./cmd/classroom
node deployment/phase2/run.mjs .phase2-tools/classroom.exe migrate
node deployment/phase2/run.mjs .phase2-tools/classroom.exe bootstrap-admin admin
node deployment/phase2/run.mjs .phase2-tools/classroom.exe serve
```

On Linux, use the same Node and Compose commands and build an executable named `classroom` without `.exe`. Create `.phase2-tools/` before building. Bootstrap is a one-time command. The lab setup writes the generated administrator password, TLS keys, and per-role database credentials to the ignored `deployment/phase2/lab-state/` directory. The API uses `classroom_api` at runtime. Migration and bootstrap use the database owner. The setup refuses to overwrite existing credentials. Lab certificates are valid for 14 days.

From a second terminal, run the end-to-end check. It uses the generated CA, creates a synthetic classroom and accounts, and exercises login, access denial, session start and end, device enrollment, replay denial, revocation and logout. It prints timings and keeps credentials out of terminal output.

```powershell
node deployment/phase2/smoke.mjs
```

The API and published PostgreSQL port bind to loopback by default. For a dedicated LAN bench, generate the certificate with `PHASE2_API_NAME` set to the API host's LAN IP address or local DNS name and set `CLASSROOM_ADDR` to the corresponding listener. Use the lab CA on the test client and choose that endpoint through `PHASE2_API_ORIGIN`. PostgreSQL stays on loopback. A fresh disposable lab can use a fresh checkout or a distinct Compose project and a new lab-state directory so existing data and keys remain available.

Stop the HTTPS process with Ctrl+C, then stop the database. The named data volume persists the test records across restarts.

```powershell
docker compose -f deployment/phase2/compose.yaml down
```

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

The unit suite runs with `go -C server test ./...`. Set the test environment below to include real PostgreSQL integration coverage. The integration suite uses the disposable lab and creates synthetic accounts and classroom records. Run the race detector with a supported C compiler, for example in Linux or WSL.

```powershell
$lab = (Resolve-Path deployment/phase2/lab-state).Path
$root = [uri]::EscapeDataString((Join-Path $lab 'ca.crt'))
$pass = [uri]::EscapeDataString((Join-Path $lab 'pgpass'))
$env:PHASE2_TEST_OWNER_URL = "postgres://postgres@127.0.0.1:55432/classroom?sslmode=verify-full&sslrootcert=$root&passfile=$pass"
$env:PHASE2_TEST_API_URL = "postgres://classroom_api@127.0.0.1:55432/classroom?sslmode=verify-full&sslrootcert=$root&passfile=$pass"
$env:PHASE2_TEST_ADMIN_PASSWORD_FILE = Join-Path $lab 'admin-password'
go -C server test -count=1 -v ./...
go -C server vet ./...
go -C server mod verify
```

The schema uses a dedicated `classroom` namespace. For the disposable PostgreSQL container, local administrative commands run as the `postgres` operating-system user through the Unix socket. The service connects over TLS with hostname verification. A production backup procedure still needs institution-controlled encrypted storage, retention and an independent restore rehearsal.

## Dependencies

Go 1.27.5 and `golang.org/x/crypto` use the BSD 3-Clause license. `pgx` 5.13.0 and Alpine `su-exec` use MIT licenses. PostgreSQL 18.7 uses the PostgreSQL License. The build pins the upstream PostgreSQL image digest and updates its BusyBox components to at least the audited security fixes. [Go releases](https://go.dev/doc/devel/release) · [pgx license](https://github.com/jackc/pgx/blob/v5.13.0/LICENSE) · [Go crypto license](https://go.googlesource.com/crypto/+/refs/tags/v0.61.0/LICENSE) · [PostgreSQL license](https://www.postgresql.org/about/licence/) · [Alpine package](https://pkgs.alpinelinux.org/package/v3.24/main/x86_64/su-exec)
