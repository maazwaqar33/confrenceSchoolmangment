#!/usr/bin/env bash
set -euo pipefail
umask 077

if [[ $# != 2 || ( $1 != init && $1 != grants ) || $2 != /* || $2 == *')'* || $2 == *$'\n'* ]]; then
    echo 'Usage: PHASE2_STATE_DIR=/private/state provision-mysql.sh init|grants /absolute/mysql.sock' >&2
    exit 2
fi
state=${PHASE2_STATE_DIR:?Set PHASE2_STATE_DIR to a private directory}
command=("${MYSQL_BIN:-mysql}")
if [[ -n ${MYSQL_ADMIN_DEFAULTS_FILE:-} ]]; then
    command+=(--defaults-file="$MYSQL_ADMIN_DEFAULTS_FILE")
fi
command+=(--protocol=SOCKET --socket="$2" --user=root --batch)
if [[ $1 == init ]]; then
    [[ -d "$state" && ! -e "$state/owner.dsn" && ! -e "$state/api.dsn" ]]
    owner=$(openssl rand -hex 32)
    api=$(openssl rand -hex 32)
    "${command[@]}" <<SQL
CREATE DATABASE classroom CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_bin;
CREATE USER 'classroom_owner'@'localhost' IDENTIFIED BY '$owner';
CREATE USER 'classroom_api'@'localhost' IDENTIFIED BY '$api';
GRANT ALL PRIVILEGES ON classroom.* TO 'classroom_owner'@'localhost';
SQL
    (set -o noclobber
    printf 'classroom_owner:%s@unix(%s)/classroom\n' "$owner" "$2" > "$state/owner.dsn"
    printf 'classroom_api:%s@unix(%s)/classroom\n' "$api" "$2" > "$state/api.dsn")
else
    "${command[@]}" <<'SQL'
GRANT SELECT ON classroom.schema_migrations TO 'classroom_api'@'localhost';
GRANT SELECT, INSERT, UPDATE ON classroom.accounts TO 'classroom_api'@'localhost';
GRANT SELECT, INSERT, UPDATE (name) ON classroom.classrooms TO 'classroom_api'@'localhost';
GRANT SELECT, INSERT, DELETE ON classroom.classroom_members TO 'classroom_api'@'localhost';
GRANT SELECT, INSERT, DELETE ON classroom.auth_sessions TO 'classroom_api'@'localhost';
GRANT SELECT, INSERT, UPDATE, DELETE ON classroom.enrollment_codes TO 'classroom_api'@'localhost';
GRANT SELECT, INSERT, UPDATE ON classroom.devices TO 'classroom_api'@'localhost';
GRANT SELECT, INSERT, UPDATE ON classroom.classroom_sessions TO 'classroom_api'@'localhost';
GRANT SELECT, INSERT ON classroom.session_attendance TO 'classroom_api'@'localhost';
GRANT INSERT ON classroom.audit_events TO 'classroom_api'@'localhost';
GRANT SELECT, INSERT ON classroom.document_versions TO 'classroom_api'@'localhost';
GRANT SELECT, INSERT, UPDATE ON classroom.document_presentations TO 'classroom_api'@'localhost';
GRANT SELECT, INSERT, UPDATE ON classroom.device_presence TO 'classroom_api'@'localhost';
GRANT SELECT, INSERT ON classroom.whiteboard_events TO 'classroom_api'@'localhost';
GRANT SELECT, INSERT ON classroom.quizzes TO 'classroom_api'@'localhost';
GRANT SELECT, INSERT ON classroom.quiz_submissions TO 'classroom_api'@'localhost';
SQL
fi
