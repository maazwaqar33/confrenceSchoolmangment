CREATE TABLE IF NOT EXISTS device_presence (
    device_id BIGINT NOT NULL PRIMARY KEY,
    session_id BIGINT NOT NULL,
    last_seen_at DATETIME(6) NOT NULL,
    FOREIGN KEY (device_id) REFERENCES devices(id),
    FOREIGN KEY (session_id) REFERENCES classroom_sessions(id)
) ENGINE=InnoDB;
