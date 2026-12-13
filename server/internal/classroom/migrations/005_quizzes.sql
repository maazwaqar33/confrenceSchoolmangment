CREATE TABLE IF NOT EXISTS quizzes (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    session_id BIGINT NOT NULL,
    title VARCHAR(120) NOT NULL,
    questions JSON NOT NULL,
    closes_at DATETIME(6) NOT NULL,
    KEY quiz_by_session (session_id, id),
    FOREIGN KEY (session_id) REFERENCES classroom_sessions(id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS quiz_submissions (
    quiz_id BIGINT NOT NULL,
    student_id BIGINT NOT NULL,
    answers JSON NOT NULL,
    score TINYINT UNSIGNED NOT NULL,
    submitted_at DATETIME(6) NOT NULL,
    PRIMARY KEY (quiz_id, student_id),
    FOREIGN KEY (quiz_id) REFERENCES quizzes(id),
    FOREIGN KEY (student_id) REFERENCES accounts(id)
) ENGINE=InnoDB;
