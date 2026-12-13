CREATE TABLE IF NOT EXISTS accounts (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    username VARCHAR(64) NOT NULL UNIQUE CHECK (REGEXP_LIKE(username, '^[a-z0-9][a-z0-9._-]{2,63}$', 'c')),
    role VARCHAR(8) NOT NULL CHECK (role IN ('admin', 'teacher', 'student', 'display')),
    password_hash VARCHAR(255) NOT NULL,
    disabled_at DATETIME(6)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS auth_sessions (
    token_hash VARBINARY(32) PRIMARY KEY CHECK (OCTET_LENGTH(token_hash) = 32),
    account_id BIGINT NOT NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    expires_at DATETIME(6) NOT NULL,
    KEY auth_sessions_account_created_idx (account_id, created_at DESC, token_hash),
    KEY auth_sessions_expiry_idx (expires_at),
    FOREIGN KEY (account_id) REFERENCES accounts(id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS classrooms (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(120) NOT NULL CHECK (CHAR_LENGTH(name) >= 1)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS classroom_members (
    classroom_id BIGINT NOT NULL,
    account_id BIGINT NOT NULL,
    PRIMARY KEY (classroom_id, account_id),
    KEY classroom_members_account_idx (account_id, classroom_id),
    FOREIGN KEY (classroom_id) REFERENCES classrooms(id),
    FOREIGN KEY (account_id) REFERENCES accounts(id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS enrollment_codes (
    classroom_id BIGINT NOT NULL,
    student_id BIGINT NOT NULL,
    code_hash VARBINARY(32) NOT NULL UNIQUE CHECK (OCTET_LENGTH(code_hash) = 32),
    expires_at DATETIME(6) NOT NULL,
    consumed_at DATETIME(6),
    PRIMARY KEY (classroom_id, student_id),
    FOREIGN KEY (classroom_id, student_id) REFERENCES classroom_members (classroom_id, account_id)
        ON DELETE CASCADE
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS devices (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    classroom_id BIGINT NOT NULL,
    student_id BIGINT NOT NULL,
    label VARCHAR(80) NOT NULL CHECK (CHAR_LENGTH(label) >= 1),
    token_hash VARBINARY(32) NOT NULL UNIQUE CHECK (OCTET_LENGTH(token_hash) = 32),
    expires_at DATETIME(6) NOT NULL,
    revoked_at DATETIME(6),
    KEY devices_roster_idx (classroom_id, student_id, revoked_at, expires_at),
    FOREIGN KEY (classroom_id) REFERENCES classrooms(id),
    FOREIGN KEY (student_id) REFERENCES accounts(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS classroom_sessions (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    classroom_id BIGINT NOT NULL,
    started_by BIGINT NOT NULL,
    started_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    ended_at DATETIME(6),
    active_classroom_id BIGINT GENERATED ALWAYS AS (CASE WHEN ended_at IS NULL THEN classroom_id END) STORED,
    UNIQUE KEY one_active_session_per_classroom (active_classroom_id),
    FOREIGN KEY (classroom_id) REFERENCES classrooms(id),
    FOREIGN KEY (started_by) REFERENCES accounts(id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS session_attendance (
    session_id BIGINT NOT NULL,
    account_id BIGINT NOT NULL,
    joined_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (session_id, account_id),
    FOREIGN KEY (session_id) REFERENCES classroom_sessions(id),
    FOREIGN KEY (account_id) REFERENCES accounts(id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS audit_events (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    occurred_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    actor_id BIGINT NOT NULL,
    action VARCHAR(80) NOT NULL,
    target_id BIGINT NOT NULL,
    classroom_id BIGINT,
    FOREIGN KEY (actor_id) REFERENCES accounts(id),
    FOREIGN KEY (classroom_id) REFERENCES classrooms(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
