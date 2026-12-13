package classroom

import (
	"context"
	"database/sql"
	"net/http"
	"time"
)

type DevicePresence struct {
	DeviceID          int64      `json:"device_id,string"`
	StudentID         int64      `json:"student_id,string"`
	Label             string     `json:"label"`
	Status            string     `json:"status"`
	LastSeenAt        *time.Time `json:"last_seen_at,omitempty"`
	Thumbnail         []byte     `json:"thumbnail_jpeg,omitempty"`
	LiveViewAvailable bool       `json:"live_view_available,omitempty"`
}

func (s *Store) heartbeat(ctx context.Context, digest []byte) error {
	// Bind the heartbeat to the enrolled device and whichever classroom
	// session is active when MySQL accepts it.
	result, err := s.db.ExecContext(ctx, `INSERT INTO device_presence (device_id, session_id, last_seen_at)
		SELECT d.id, s.id, CURRENT_TIMESTAMP(6) FROM devices d
		JOIN accounts a ON a.id = d.student_id AND a.role = 'student' AND a.disabled_at IS NULL
		JOIN classroom_members m ON m.classroom_id = d.classroom_id AND m.account_id = a.id
		JOIN classroom_sessions s ON s.active_classroom_id = d.classroom_id
		WHERE d.token_hash = ? AND d.revoked_at IS NULL AND d.expires_at > CURRENT_TIMESTAMP(6)
		ON DUPLICATE KEY UPDATE
			last_seen_at = IF(device_presence.session_id <> s.id
				OR device_presence.last_seen_at <= CURRENT_TIMESTAMP(6) - INTERVAL 10 SECOND,
				CURRENT_TIMESTAMP(6), device_presence.last_seen_at),
			session_id = s.id`, digest)
	if err != nil {
		return transactionError(err)
	}
	if affected, err := result.RowsAffected(); err != nil || affected > 0 {
		return err
	}
	// A quick retry leaves its timestamp unchanged. Distinguish that case
	// from a revoked device or a classroom with no active session.
	device, err := s.authenticateDevice(ctx, digest)
	if err != nil {
		return err
	}
	var id int64
	err = s.db.QueryRowContext(ctx, `SELECT id FROM classroom_sessions WHERE active_classroom_id = ?`,
		device.ClassroomID).Scan(&id)
	return mapNoRows(err, errConflict)
}

func (a *api) deviceHeartbeat(w http.ResponseWriter, r *http.Request) error {
	digest, ok := bearer(r, devicePrefix)
	if !ok {
		return errUnauthorized
	}
	if r.ContentLength != 0 {
		return errInvalid
	}
	return reply(w, http.StatusNoContent, nil, a.store.heartbeat(r.Context(), digest))
}

func (a *api) devicePresence(w http.ResponseWriter, r *http.Request, actor Account) error {
	classroomID, sessionID, err := classIDs(r, "sessionID")
	if err != nil {
		return err
	}
	after, err := afterID(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	includePreviews := r.URL.Query().Get("previews") == "true"
	devices := make([]DevicePresence, 0, 50)
	err = transact(ctx, a.store.db, func(tx *sql.Tx) error {
		if err := checkMediaSession(ctx, tx, classroomID, sessionID, actor); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT d.id, d.student_id, d.label, p.last_seen_at,
			CASE WHEN p.last_seen_at IS NULL THEN 'unseen'
				WHEN p.last_seen_at > CURRENT_TIMESTAMP(6) - INTERVAL 60 SECOND THEN 'online'
				ELSE 'offline' END AS presence_status
			FROM devices d
			JOIN accounts a ON a.id = d.student_id AND a.role = 'student' AND a.disabled_at IS NULL
			JOIN classroom_members m ON m.classroom_id = d.classroom_id AND m.account_id = a.id
			LEFT JOIN device_presence p ON p.device_id = d.id AND p.session_id = ?
			WHERE d.classroom_id = ? AND d.id > ? AND d.revoked_at IS NULL
				AND d.expires_at > CURRENT_TIMESTAMP(6)
			ORDER BY d.id LIMIT 50`, sessionID, classroomID, after)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var device DevicePresence
			if err := rows.Scan(&device.DeviceID, &device.StudentID, &device.Label, &device.LastSeenAt, &device.Status); err != nil {
				return err
			}
			devices = append(devices, device)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		action := "device.presence.read"
		if includePreviews {
			action = "device.preview.read"
		}
		return audit(ctx, tx, actor.ID, action, sessionID, classroomID)
	})
	if err == nil {
		for index := range devices {
			devices[index].LiveViewAvailable = a.live != nil
			if includePreviews {
				devices[index].Thumbnail = a.thumbnails.get(devices[index].DeviceID, sessionID)
			}
		}
	}
	return reply(w, http.StatusOK, devices, err)
}
