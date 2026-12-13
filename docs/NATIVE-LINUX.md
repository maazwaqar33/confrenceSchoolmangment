# Native Linux deployment

Docker is optional. MySQL Community Server, the Go API, Nginx and LiveKit each run directly on the institution's Linux server. The Phase 0 Compose lab remains available to reproduce prior evidence. The previous Phase 2 PostgreSQL deployment is in revision `dbe3dee`. [Decision record](decisions/0003-native-linux-mysql.md)

## Stage the host

Use a maintained Linux distribution. Install current security-patched Nginx and MySQL Community Server packages through signed repositories. Use the MySQL 8.4 LTS series for new deployments. Stage the repository packages and dependencies, their signatures, a verified LiveKit Linux binary, the built Go executable and the institutional CA locally before disconnecting the WAN. Build tools for the labs include Go 1.27.5, Node 24, OpenSSL 3 and Python 3 for the legacy data conversion. MySQL, Nginx and LiveKit can run entirely on the LAN. [MySQL native installation](https://dev.mysql.com/doc/refman/8.4/en/linux-installation.html) · [LiveKit local binaries](https://docs.livekit.io/transport/self-hosting/local/)

Use a dedicated MySQL host account and disk-backed data directory. For an application and database on the same host, configure MySQL with `skip_networking=ON` and disable MySQL X Protocol with `mysqlx=OFF` when unused. Confirm the Unix socket path through the distribution's configuration. Allow client access only to approved HTTPS/WSS and negotiated WebRTC ports. Keep internal LiveKit administration and MySQL off the classroom VLAN. Install the CA on clients through the institution's trust workflow. Stage package updates on a connected machine and apply them from trusted local artifacts.

## Phase 2 API lab

Run these commands from the repository root against a fresh dedicated MySQL instance. On a default Ubuntu installation the socket is usually `/run/mysqld/mysqld.sock`. Use a MySQL administrator via local socket. If the server uses root socket authentication, run the provision commands using `sudo --preserve-env=PHASE2_STATE_DIR` and give the intended operator read access to the generated DSN files through ownership and mode `0600`. For password authentication, set `MYSQL_ADMIN_DEFAULTS_FILE` to a protected client options file. The provisioner rejects a database or login name that already exists. Use the existing credentials when resuming a lab.

```bash
export PHASE2_STATE_DIR="$PWD/deployment/native-linux/lab-state"
node deployment/phase2/setup.mjs
mysql_socket=/run/mysqld/mysqld.sock
bash deployment/native-linux/provision-mysql.sh init "$mysql_socket"
go -C server build -trimpath -o "$PHASE2_STATE_DIR/classroom" ./cmd/classroom
node deployment/phase2/run.mjs "$PHASE2_STATE_DIR/classroom" migrate
bash deployment/native-linux/provision-mysql.sh grants "$mysql_socket"
node deployment/phase2/run.mjs "$PHASE2_STATE_DIR/classroom" bootstrap-admin admin
node deployment/phase2/run.mjs "$PHASE2_STATE_DIR/classroom" serve
```

In a second terminal export the same state path and run `node deployment/phase2/smoke.mjs`. The API defaults to `https://127.0.0.1:8444`. The lab CA and certificate expire after 14 days. For an isolated LAN bench, set `PHASE2_API_NAME` to the intended IP or local hostname before setup, bind `CLASSROOM_ADDR` on that interface and point `PHASE2_API_ORIGIN` to the trusted endpoint. The MySQL socket stays local.

For a managed service, adapt [classroom.service](../deployment/native-linux/classroom.service) to the Linux distribution's MySQL unit and install it with a dedicated `classroom` OS account. Install the Go binary at `/usr/local/bin/classroom`. Give the service read access to its TLS key, certificate and API DSN under `/etc/classroom`. Keep the schema-owner DSN and bootstrap password outside the runtime account. Use institutional certificates and do the schema migration and grants before enabling the service. For a deployment with separate hosts, use a DSN with a TCP host, a managed MySQL CA file through `CLASSROOM_MYSQL_CA_FILE`, and the verified certificate for the host. Keep the API on its direct listener in the current phase so rate limiting uses the connecting peer address.

Enable conference credentials on the test API using the [Phase 3 guide](PHASE-3.md#run-the-native-lab).

Enable the private document directory, apply the MySQL document schema and grants, and verify the Android lab using the [Phase 5 guide](PHASE-5.md#enable-documents).

Apply migrations through `005_quizzes.sql` and refresh the MySQL API grants before restarting an existing installation. The API uses SELECT and INSERT on the whiteboard, quiz and submission tables. See the [Phase 8 upgrade steps](PHASE-8.md#update-the-server), the [Phase 7 upgrade steps](PHASE-7.md#update-an-existing-server) and the [Phase 6 device status lab](PHASE-6.md#update-the-native-server).

For selected live viewing, configure LiveKit to require explicit room creation and set the API’s loopback-only room-control address. The native API validates that SFU policy before accepting requests. [Phase 6 selected view](PHASE-6.md#request-a-selected-live-view)

## Media feasibility lab

Use a verified `livekit-server` binary and the native `nginx` binary. The scripts reuse Phase 0's TLS setup and restrict the signaling route. This local bench uses alternate ports so it can run alongside the original lab. Run on a local-only or firewalled bench since the ICE and TURN sockets may listen on network interfaces.

```bash
export PHASE0_STATE_DIR="$PWD/.phase0-tools/native-media-state"
mkdir -p "$(dirname "$PHASE0_STATE_DIR")"
node feasibility/media/setup.mjs
bash deployment/native-linux/media-lab.sh
```

With the same `PHASE0_STATE_DIR` set in a second terminal run `node --test feasibility/media/smoke.test.mjs`. Nginx listens on `127.0.0.1:18443` for HTTPS/WSS and LiveKit listens on `127.0.0.1:17880` for internal HTTP. ICE uses TCP 17881, UDP 17882 and local TURN UDP 13478. Ctrl+C stops the two lab processes. For managed LAN deployment, configure the LiveKit binary as its own service with a private config, bind signaling behind Nginx, set its LAN ICE address and firewall the media ports. Retest the real LAN and native media load before deployment. [LiveKit ports and firewall](https://docs.livekit.io/home/self-hosting/ports-firewall/)

## Move an existing PostgreSQL Phase 2 database

Back up PostgreSQL and rehearse against synthetic or approved test data first. For cutover, stop writes to the source, retain it and apply the schema to a new empty MySQL instance. Run this before bootstrap, with the MySQL API stopped. Select the intended PostgreSQL source through trusted `psql` settings and an owner-protected password file. Use `PGSSLMODE=verify-full` and the trusted CA for a TCP source. Set the protected `MYSQL_ADMIN_DEFAULTS_FILE` to the MySQL administrator configuration, including the target socket.

```bash
set -euo pipefail
umask 077
backup_dir=$(mktemp -d)
pg_dump -Fc -f "$backup_dir/classroom.pgdump"
psql -X -qAt -v ON_ERROR_STOP=1 -f deployment/native-linux/export-postgres.sql \
    > "$backup_dir/classroom.pg-export.jsonl"
python3 deployment/native-linux/make-mysql-import.py < "$backup_dir/classroom.pg-export.jsonl" \
    > "$backup_dir/classroom.mysql-import.sql"
mysql --defaults-file="$MYSQL_ADMIN_DEFAULTS_FILE" --binary-mode --database=classroom \
    < "$backup_dir/classroom.mysql-import.sql"
```

The exporter reads a consistent snapshot and emits a completion marker. The importer checks that the target is empty and validates row counts before committing. Run the commands with failure handling as shown and use the MySQL client's default stop-on-error behavior. Validate login, known IDs, memberships, session/device state and audit totals before routing clients to the MySQL API. PostgreSQL remains the rollback source until the cutover is approved. If traffic has written to MySQL, plan reconciliation before reverting to PostgreSQL. Treat these exports as sensitive because they contain personal data, password hashes and credential digests.

For MySQL backup and restore, use `mysqldump --single-transaction --no-tablespaces classroom` with a protected backup account configuration while schema changes are paused. Encrypt and store backups under institutional controls. Restore to an isolated empty database on a second instance, compare table counts and exercise the HTTPS API using that restored copy. Review service/resource limits and rehearse systemd restarts, rollback, and an offline install on the institution's Linux hardware. [MySQL mysqldump reference](https://dev.mysql.com/doc/refman/8.4/en/mysqldump.html)
