CREATE TABLE accounts (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    username text NOT NULL UNIQUE CHECK (username ~ '^[a-z0-9][a-z0-9._-]{2,63}$'),
    role text NOT NULL CHECK (role IN ('admin', 'teacher', 'student', 'display')),
    password_hash text NOT NULL,
    disabled_at timestamptz
);

CREATE TABLE auth_sessions (
    token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    account_id bigint NOT NULL REFERENCES accounts(id),
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at timestamptz NOT NULL
);
CREATE INDEX auth_sessions_account_created_idx ON auth_sessions (account_id, created_at DESC);
CREATE INDEX auth_sessions_expiry_idx ON auth_sessions (expires_at);

CREATE TABLE classrooms (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120)
);

CREATE TABLE classroom_members (
    classroom_id bigint NOT NULL REFERENCES classrooms(id),
    account_id bigint NOT NULL REFERENCES accounts(id),
    PRIMARY KEY (classroom_id, account_id)
);
CREATE INDEX classroom_members_account_idx ON classroom_members (account_id, classroom_id);

CREATE TABLE enrollment_codes (
    classroom_id bigint NOT NULL,
    student_id bigint NOT NULL,
    code_hash bytea NOT NULL UNIQUE CHECK (octet_length(code_hash) = 32),
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz,
    PRIMARY KEY (classroom_id, student_id),
    FOREIGN KEY (classroom_id, student_id) REFERENCES classroom_members (classroom_id, account_id)
        ON DELETE CASCADE
);

CREATE TABLE devices (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    classroom_id bigint NOT NULL REFERENCES classrooms(id),
    student_id bigint NOT NULL REFERENCES accounts(id),
    label text NOT NULL CHECK (char_length(label) BETWEEN 1 AND 80),
    token_hash bytea NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz
);
CREATE INDEX devices_roster_idx ON devices (classroom_id, student_id) WHERE revoked_at IS NULL;

CREATE TABLE classroom_sessions (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    classroom_id bigint NOT NULL REFERENCES classrooms(id),
    started_by bigint NOT NULL REFERENCES accounts(id),
    started_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    ended_at timestamptz
);
CREATE UNIQUE INDEX one_active_session_per_classroom ON classroom_sessions (classroom_id) WHERE ended_at IS NULL;

CREATE TABLE session_attendance (
    session_id bigint NOT NULL REFERENCES classroom_sessions(id),
    account_id bigint NOT NULL REFERENCES accounts(id),
    joined_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (session_id, account_id)
);

CREATE TABLE audit_events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    occurred_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    actor_id bigint NOT NULL REFERENCES accounts(id),
    action text NOT NULL,
    target_id bigint NOT NULL,
    classroom_id bigint REFERENCES classrooms(id)
);

DO $permissions$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'classroom_api') THEN
        GRANT USAGE ON SCHEMA classroom TO classroom_api;
        GRANT USAGE ON ALL SEQUENCES IN SCHEMA classroom TO classroom_api;
        GRANT SELECT ON schema_migrations TO classroom_api;
        GRANT SELECT, INSERT ON classrooms, session_attendance TO classroom_api;
        GRANT SELECT, INSERT, UPDATE ON accounts, classroom_sessions, devices TO classroom_api;
        GRANT SELECT, INSERT, DELETE ON auth_sessions, classroom_members TO classroom_api;
        GRANT SELECT, INSERT, UPDATE, DELETE ON enrollment_codes TO classroom_api;
        GRANT INSERT ON audit_events TO classroom_api;
    END IF;
END
$permissions$;
