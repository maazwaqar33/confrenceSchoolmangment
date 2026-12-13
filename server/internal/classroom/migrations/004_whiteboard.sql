CREATE TABLE IF NOT EXISTS whiteboard_events (
    session_id BIGINT NOT NULL,
    revision INT UNSIGNED NOT NULL,
    actor_id BIGINT NOT NULL,
    operation_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    kind ENUM('stroke', 'clear') NOT NULL,
    payload JSON NOT NULL,
    PRIMARY KEY (session_id, revision),
    UNIQUE KEY whiteboard_operation_uid (session_id, actor_id, operation_id),
    KEY whiteboard_clear_idx (session_id, kind, revision),
    FOREIGN KEY (session_id) REFERENCES classroom_sessions(id),
    FOREIGN KEY (actor_id) REFERENCES accounts(id)
) ENGINE=InnoDB;
