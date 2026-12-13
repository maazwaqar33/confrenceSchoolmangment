package classroom

import (
	"context"
	"database/sql"
	"time"
)

type Enrollment struct {
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expires_at"`
}

type Device struct {
	ID          int64      `json:"id,string"`
	ClassroomID int64      `json:"classroom_id,string"`
	StudentID   int64      `json:"student_id,string"`
	Label       string     `json:"label"`
	Mode        string     `json:"mode"`
	ExpiresAt   time.Time  `json:"expires_at"`
	RevokedAt   *time.Time `json:"revoked_at,omitempty"`
}

type RegisteredDevice struct {
	Token  string `json:"token"`
	Device Device `json:"device"`
}

func (s *Store) issueEnrollment(ctx context.Context, actor, classroomID, studentID int64) (Enrollment, error) {
	code, digest := newCredential(codePrefix)
	var enrollment Enrollment
	err := transact(ctx, s.db, func(tx *sql.Tx) error {
		if err := lockClass(ctx, tx, classroomID); err != nil {
			return err
		}
		if err := checkClass(ctx, tx, actor, classroomID, Admin); err != nil {
			return err
		}
		var member int64
		if err := tx.QueryRowContext(ctx, `SELECT m.account_id FROM classroom_members m
			JOIN accounts a ON a.id = m.account_id
			WHERE m.classroom_id = ? AND m.account_id = ? AND a.role = 'student' AND a.disabled_at IS NULL`,
			classroomID, studentID).Scan(&member); err != nil {
			return mapNoRows(err, errNotFound)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM enrollment_codes WHERE classroom_id = ? AND student_id = ?`,
			classroomID, studentID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO enrollment_codes (classroom_id, student_id, code_hash, expires_at)
			VALUES (?, ?, ?, CURRENT_TIMESTAMP(6) + INTERVAL 10 MINUTE)`, classroomID, studentID, digest); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT expires_at FROM enrollment_codes WHERE classroom_id = ? AND student_id = ?`,
			classroomID, studentID).Scan(&enrollment.ExpiresAt); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "enrollment.issue", studentID, classroomID)
	})
	if err == nil {
		enrollment.Code = code
	}
	return enrollment, err
}

func (s *Store) revokeEnrollment(ctx context.Context, actor, classroomID, studentID int64) error {
	return transact(ctx, s.db, func(tx *sql.Tx) error {
		if err := lockClass(ctx, tx, classroomID); err != nil {
			return err
		}
		if err := checkClass(ctx, tx, actor, classroomID, Admin); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `DELETE FROM enrollment_codes WHERE classroom_id = ? AND student_id = ?`, classroomID, studentID)
		if err != nil {
			return err
		}
		if affected, err := result.RowsAffected(); err != nil || affected == 0 {
			return err
		}
		return audit(ctx, tx, actor, "enrollment.revoke", studentID, classroomID)
	})
}

func (s *Store) registerDevice(ctx context.Context, actor int64, code, label string) (RegisteredDevice, error) {
	var output RegisteredDevice
	codeDigest, ok := hashCredential(code, codePrefix)
	if !ok {
		return output, errNotFound
	}
	token, digest := newCredential(devicePrefix)
	err := transact(ctx, s.db, func(tx *sql.Tx) error {
		device := &output.Device
		device.StudentID, device.Label, device.Mode = actor, label, "standard"
		if err := tx.QueryRowContext(ctx, `SELECT classroom_id FROM enrollment_codes WHERE code_hash = ? AND student_id = ?`,
			codeDigest, actor).Scan(&device.ClassroomID); err != nil {
			return mapNoRows(err, errNotFound)
		}
		if err := lockClass(ctx, tx, device.ClassroomID); err != nil {
			return err
		}
		if err := checkClass(ctx, tx, actor, device.ClassroomID, Student); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `UPDATE enrollment_codes SET consumed_at = CURRENT_TIMESTAMP(6)
			WHERE code_hash = ? AND student_id = ? AND classroom_id = ?
				AND consumed_at IS NULL AND expires_at > CURRENT_TIMESTAMP(6)`, codeDigest, actor, device.ClassroomID)
		if err != nil {
			return err
		}
		if affected, err := result.RowsAffected(); err != nil {
			return err
		} else if affected == 0 {
			return errNotFound
		}
		var active int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM devices WHERE classroom_id = ? AND student_id = ?
			AND revoked_at IS NULL AND expires_at > CURRENT_TIMESTAMP(6)`, device.ClassroomID, actor).Scan(&active); err != nil {
			return err
		}
		if active >= 5 {
			return errConflict
		}
		device.ID, err = insertID(ctx, tx, `INSERT INTO devices (classroom_id, student_id, label, token_hash, expires_at)
			VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP(6) + INTERVAL 30 DAY)`, device.ClassroomID, actor, label, digest)
		if err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT expires_at FROM devices WHERE id = ?`, device.ID).Scan(&device.ExpiresAt); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "device.enroll", device.ID, device.ClassroomID)
	})
	if err == nil {
		output.Token = token
	}
	return output, err
}

func (s *Store) authenticateDevice(ctx context.Context, digest []byte) (Device, error) {
	device := Device{Mode: "standard"}
	err := s.db.QueryRowContext(ctx, `SELECT d.id, d.classroom_id, d.student_id, d.label, d.expires_at FROM devices d
		JOIN accounts a ON a.id = d.student_id AND a.role = 'student' AND a.disabled_at IS NULL
		JOIN classroom_members m ON m.classroom_id = d.classroom_id AND m.account_id = a.id
		WHERE d.token_hash = ? AND d.revoked_at IS NULL AND d.expires_at > CURRENT_TIMESTAMP(6)`, digest).
		Scan(&device.ID, &device.ClassroomID, &device.StudentID, &device.Label, &device.ExpiresAt)
	return device, mapNoRows(err, errUnauthorized)
}

func (s *Store) listDevices(ctx context.Context, actor, classroomID, after int64) ([]Device, error) {
	devices := []Device{}
	err := transact(ctx, s.db, func(tx *sql.Tx) error {
		if err := checkClass(ctx, tx, actor, classroomID, Admin); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT id, student_id, label, expires_at, revoked_at FROM devices
			WHERE classroom_id = ? AND id > ? ORDER BY id LIMIT 50`, classroomID, after)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			device := Device{ClassroomID: classroomID, Mode: "standard"}
			if err := rows.Scan(&device.ID, &device.StudentID, &device.Label, &device.ExpiresAt, &device.RevokedAt); err != nil {
				return err
			}
			devices = append(devices, device)
		}
		return rows.Err()
	})
	return devices, err
}

func (s *Store) revokeDevice(ctx context.Context, actor, deviceID int64) error {
	return transact(ctx, s.db, func(tx *sql.Tx) error {
		var classroomID int64
		var revoked sql.NullTime
		if err := tx.QueryRowContext(ctx, `SELECT classroom_id, revoked_at FROM devices WHERE id = ? FOR UPDATE`,
			deviceID).Scan(&classroomID, &revoked); err != nil {
			return mapNoRows(err, errNotFound)
		}
		if revoked.Valid {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE devices SET revoked_at = CURRENT_TIMESTAMP(6) WHERE id = ?`, deviceID); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "device.revoke", deviceID, classroomID)
	})
}
