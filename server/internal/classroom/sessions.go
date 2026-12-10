package classroom

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type Session struct {
	ID          int64     `json:"id,string"`
	ClassroomID int64     `json:"classroom_id,string"`
	StartedBy   int64     `json:"started_by,string"`
	StartedAt   time.Time `json:"started_at"`
}

type Attendance struct {
	SessionID int64     `json:"session_id,string"`
	JoinedAt  time.Time `json:"joined_at"`
}

func currentSession(ctx context.Context, tx *sql.Tx, classroomID int64) (Session, error) {
	session := Session{ClassroomID: classroomID}
	err := tx.QueryRowContext(ctx, `SELECT id, started_by, started_at FROM classroom_sessions
		WHERE classroom_id = $1 AND ended_at IS NULL`, classroomID).
		Scan(&session.ID, &session.StartedBy, &session.StartedAt)
	return session, err
}

func (s *Store) activeSession(ctx context.Context, actor, classroomID int64) (Session, error) {
	var session Session
	err := transact(ctx, s.db, func(tx *sql.Tx) error {
		if err := checkClass(ctx, tx, actor, classroomID, ""); err != nil {
			return err
		}
		var err error
		session, err = currentSession(ctx, tx, classroomID)
		return mapNoRows(err, errNotFound)
	})
	return session, err
}

func (s *Store) startSession(ctx context.Context, actor, classroomID int64) (Session, bool, error) {
	var session Session
	created := false
	err := transact(ctx, s.db, func(tx *sql.Tx) error {
		if err := lockClass(ctx, tx, classroomID); err != nil {
			return err
		}
		if err := checkClass(ctx, tx, actor, classroomID, Teacher); err != nil {
			return err
		}
		var err error
		session, err = currentSession(ctx, tx, classroomID)
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		session.StartedBy = actor
		if err := tx.QueryRowContext(ctx, `INSERT INTO classroom_sessions (classroom_id, started_by) VALUES ($1, $2)
			RETURNING id, started_at`, classroomID, actor).Scan(&session.ID, &session.StartedAt); err != nil {
			return err
		}
		created = true
		return audit(ctx, tx, actor, "session.start", session.ID, classroomID)
	})
	return session, created, err
}

func (s *Store) endSession(ctx context.Context, actor, classroomID, sessionID int64) error {
	return transact(ctx, s.db, func(tx *sql.Tx) error {
		if err := lockClass(ctx, tx, classroomID); err != nil {
			return err
		}
		if err := checkClass(ctx, tx, actor, classroomID, Teacher); err != nil {
			return err
		}
		var ended sql.NullTime
		if err := tx.QueryRowContext(ctx, `SELECT ended_at FROM classroom_sessions WHERE classroom_id = $1 AND id = $2`,
			classroomID, sessionID).Scan(&ended); err != nil {
			return mapNoRows(err, errNotFound)
		}
		if ended.Valid {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE classroom_sessions SET ended_at = CURRENT_TIMESTAMP WHERE id = $1`, sessionID); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "session.end", sessionID, classroomID)
	})
}

func (s *Store) joinSession(ctx context.Context, actor, classroomID, sessionID int64) (Attendance, error) {
	attendance := Attendance{SessionID: sessionID}
	err := transact(ctx, s.db, func(tx *sql.Tx) error {
		if err := lockClass(ctx, tx, classroomID); err != nil {
			return err
		}
		if err := checkClass(ctx, tx, actor, classroomID, ""); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT TRUE FROM classroom_sessions WHERE classroom_id = $1 AND id = $2 AND ended_at IS NULL`,
			classroomID, sessionID).Scan(&exists); err != nil {
			return mapNoRows(err, errNotFound)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO session_attendance (session_id, account_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
			sessionID, actor); err != nil {
			return err
		}
		return tx.QueryRowContext(ctx, `SELECT joined_at FROM session_attendance WHERE session_id = $1 AND account_id = $2`,
			sessionID, actor).Scan(&attendance.JoinedAt)
	})
	return attendance, err
}
