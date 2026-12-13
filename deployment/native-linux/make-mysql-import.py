"""Convert a private Phase 2 PostgreSQL export into a transactional MySQL import."""

import json
import sys
from datetime import datetime, timezone

COLUMNS = {
    "accounts": "id username role password_hash disabled_at",
    "auth_sessions": "token_hash account_id created_at expires_at",
    "classrooms": "id name",
    "classroom_members": "classroom_id account_id",
    "enrollment_codes": "classroom_id student_id code_hash expires_at consumed_at",
    "devices": "id classroom_id student_id label token_hash expires_at revoked_at",
    "classroom_sessions": "id classroom_id started_by started_at ended_at",
    "session_attendance": "session_id account_id joined_at",
    "audit_events": "id occurred_at actor_id action target_id classroom_id",
}
DIGESTS = {"token_hash", "code_hash"}


def literal(column, value):
    if value is None:
        return "NULL"
    if type(value) is int and (column == "id" or column.endswith("_id") or column == "started_by"):
        return str(value)
    if not isinstance(value, str):
        raise ValueError("unexpected source field type")
    if column in DIGESTS:
        if not value.startswith("\\x") or len(value) != 66:
            raise ValueError("unexpected credential digest format")
        return f"X'{bytes.fromhex(value[2:]).hex()}'"
    if column.endswith("_at"):
        stamp = datetime.fromisoformat(value)
        if stamp.tzinfo is None:
            raise ValueError("source timestamp must have a UTC offset")
        stamp = stamp.astimezone(timezone.utc).replace(tzinfo=None)
        return f"'{stamp.isoformat(sep=' ', timespec='microseconds')}'"
    return f"CONVERT(X'{value.encode('utf-8').hex()}' USING utf8mb4)"


def convert(source, destination):
    print("SET SESSION sql_mode = 'STRICT_ALL_TABLES,NO_ENGINE_SUBSTITUTION';", file=destination)
    print("SET SESSION time_zone = '+00:00';", file=destination)
    print("START TRANSACTION;", file=destination)
    print("CREATE TEMPORARY TABLE import_guard (empty_target BOOL NOT NULL CHECK (empty_target = 1));", file=destination)
    # Refuse any target with existing Phase 2 data.
    empty = " AND ".join(f"NOT EXISTS (SELECT 1 FROM `{table}`)" for table in COLUMNS)
    print(f"INSERT INTO import_guard VALUES ({empty});", file=destination)
    counts = dict.fromkeys(COLUMNS, 0)
    complete = False
    for line in source:
        record = json.loads(line)
        if complete:
            raise ValueError("unexpected data after completion marker")
        if record == {"complete": True}:
            complete = True
            continue
        table = record["table"]
        columns = COLUMNS[table].split()
        row = record["row"]
        if set(row) != set(columns):
            raise ValueError("source schema does not match Phase 2")
        names = ", ".join(f"`{column}`" for column in columns)
        values = ", ".join(literal(column, row[column]) for column in columns)
        print(f"INSERT INTO `{table}` ({names}) VALUES ({values});", file=destination)
        counts[table] += 1
    if not complete:
        raise ValueError("missing completion marker")
    for table, expected in counts.items():
        print(f"INSERT INTO import_guard SELECT COUNT(*) = {expected} FROM `{table}`;", file=destination)
    print("COMMIT;", file=destination)
    return counts


if __name__ == "__main__":
    sys.stdin.reconfigure(encoding="utf-8")
    try:
        counts = convert(sys.stdin, sys.stdout)
    except (KeyError, TypeError, ValueError):
        sys.exit("Invalid Phase 2 PostgreSQL export. Discard the generated SQL.")
    print("Exported rows:", ", ".join(f"{table}={count}" for table, count in counts.items()), file=sys.stderr)
