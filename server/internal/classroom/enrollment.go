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
		err := tx.QueryRowContext(ctx, `INSERT INTO enrollment_codes (classroom_id, student_id, code_hash, expires_at)
			SELECT m.classroom_id, m.account_id, $3, CURRENT_TIMESTAMP + INTERVAL '10 minutes'
			FROM classroom_members m JOIN accounts a ON a.id = m.account_id
			WHERE m.classroom_id = $1 AND m.account_id = $2 AND a.role = 'student' AND a.disabled_at IS NULL
			ON CONFLICT (classroom_id, student_id) DO UPDATE SET code_hash = EXCLUDED.code_hash,
				expires_at = EXCLUDED.expires_at, consumed_at = NULL
			RETURNING expires_at`, classroomID, studentID, digest).Scan(&enrollment.ExpiresAt)
		if err != nil {
			return mapNoRows(err, errNotFound)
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
		result, err := tx.ExecContext(ctx, `DELETE FROM enrollment_codes WHERE classroom_id = $1 AND student_id = $2`, classroomID, studentID)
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
		if err := tx.QueryRowContext(ctx, `SELECT classroom_id FROM enrollment_codes WHERE code_hash = $1 AND student_id = $2`,
			codeDigest, actor).Scan(&device.ClassroomID); err != nil {
			return mapNoRows(err, errNotFound)
		}
		if err := lockClass(ctx, tx, device.ClassroomID); err != nil {
			return err
		}
		if err := checkClass(ctx, tx, actor, device.ClassroomID, Student); err != nil {
			return err
		}
		var used int64
		if err := tx.QueryRowContext(ctx, `UPDATE enrollment_codes SET consumed_at = CURRENT_TIMESTAMP
			WHERE code_hash = $1 AND student_id = $2 AND classroom_id = $3
				AND consumed_at IS NULL AND expires_at > CURRENT_TIMESTAMP RETURNING student_id`,
			codeDigest, actor, device.ClassroomID).Scan(&used); err != nil {
			return mapNoRows(err, errNotFound)
		}
		var active int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM devices WHERE classroom_id = $1 AND student_id = $2
			AND revoked_at IS NULL AND expires_at > CURRENT_TIMESTAMP`, device.ClassroomID, actor).Scan(&active); err != nil {
			return err
		}
		if active >= 5 {
			return errConflict
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO devices (classroom_id, student_id, label, token_hash, expires_at)
			VALUES ($1, $2, $3, $4, CURRENT_TIMESTAMP + INTERVAL '30 days') RETURNING id, expires_at`,
			device.ClassroomID, actor, label, digest).Scan(&device.ID, &device.ExpiresAt); err != nil {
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
		WHERE d.token_hash = $1 AND d.revoked_at IS NULL AND d.expires_at > CURRENT_TIMESTAMP`, digest).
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
			WHERE classroom_id = $1 AND id > $2 ORDER BY id LIMIT 50`, classroomID, after)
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
		if err := tx.QueryRowContext(ctx, `SELECT classroom_id, revoked_at FROM devices WHERE id = $1 FOR UPDATE`,
			deviceID).Scan(&classroomID, &revoked); err != nil {
			return mapNoRows(err, errNotFound)
		}
		if revoked.Valid {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE devices SET revoked_at = CURRENT_TIMESTAMP WHERE id = $1`, deviceID); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "device.revoke", deviceID, classroomID)
	})
}
