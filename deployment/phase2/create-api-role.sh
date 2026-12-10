#!/bin/sh

(
    set -eu
    CLASSROOM_API_PASSWORD=$(cat /run/classroom-tls/api-db-password)
    export CLASSROOM_API_PASSWORD
    psql --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" --set=ON_ERROR_STOP=1 <<'SQL'
\getenv api_password CLASSROOM_API_PASSWORD
CREATE ROLE classroom_api LOGIN PASSWORD :'api_password';
REVOKE CONNECT ON DATABASE classroom FROM PUBLIC;
GRANT CONNECT ON DATABASE classroom TO classroom_api;
SQL
)
