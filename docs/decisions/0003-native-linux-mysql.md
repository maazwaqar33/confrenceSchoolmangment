# Native Linux and MySQL

Accepted by the project owner on December 13, 2026. This decision replaces the database and deployment choices in [the original Phase 2 decision](0002-phase-2-auth-classrooms.md).

- Use MySQL Community Server with InnoDB for central relational data. Prefer the MySQL 8.4 LTS package series for new deployments. The Go service uses `go-sql-driver/mysql` v1.11.0 (MPL-2.0) and a Unix socket on the shared host. TCP connections use TLS 1.2 or later with hostname verification. Room remains the Android offline store.
- Run the MySQL and Nginx packages, Go application and LiveKit binary directly on Linux. Use systemd for long-running services. Docker is optional for reproducing historical labs. Offline installation requires a local package and artifact staging process.
- Preserve the Phase 2 API, credential lifetimes, authorization, append-only API audit permissions and transactional behavior. MySQL uses row locks for class mutations and a generated unique key for the single active session invariant. Migration DDL is restartable and serialized per database.
- Export the legacy PostgreSQL data from a read-only snapshot and import it into an empty MySQL target inside one transaction. Preserve IDs, timestamps, audit history, password hashes, and credential digests. Retain the source database and its verified backup during cutover. Keep exports and backups private.
- Measure native versus prior lab CPU, RAM and latency under a matched workload before claiming savings. The native deployment still needs resources for each service, disk-backed backups and institution patch management.

MySQL Community Server is GPL-2.0. Confirm institutional distribution requirements for the server and MPL-2.0 driver before release. [MySQL license](https://www.mysql.com/about/legal/licensing/) ? [Driver license](https://github.com/go-sql-driver/mysql/blob/v1.11.0/LICENSE)
