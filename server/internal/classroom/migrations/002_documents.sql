CREATE TABLE IF NOT EXISTS document_versions (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    classroom_id BIGINT NOT NULL,
    issued_by BIGINT NOT NULL,
    name VARCHAR(120) NOT NULL,
    version INT NOT NULL,
    byte_size BIGINT NOT NULL CHECK (byte_size > 0),
    sha256 CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    object_key CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    upload_key VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    created_at DATETIME(6) NOT NULL,
    UNIQUE KEY document_version (classroom_id, name, version),
    UNIQUE KEY document_object (object_key),
    UNIQUE KEY document_request (classroom_id, issued_by, upload_key),
    KEY document_catalog (classroom_id, id),
    FOREIGN KEY (classroom_id) REFERENCES classrooms(id),
    FOREIGN KEY (issued_by) REFERENCES accounts(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS document_presentations (
    session_id BIGINT NOT NULL PRIMARY KEY,
    document_id BIGINT NOT NULL,
    page INT NOT NULL CHECK (page BETWEEN 1 AND 10000),
    revision BIGINT NOT NULL CHECK (revision > 0),
    FOREIGN KEY (session_id) REFERENCES classroom_sessions(id),
    FOREIGN KEY (document_id) REFERENCES document_versions(id)
) ENGINE=InnoDB;
