package classroom

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

const (
	whiteboardWidth      = 1600
	whiteboardHeight     = 1000
	whiteboardMaxPoints  = 96
	whiteboardMaxStrokes = 768
	whiteboardMaxEvents  = 4096
	whiteboardBatchSize  = 64
)

var (
	whiteboardIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	errWhiteboardLimit  = errors.New("whiteboard capacity reached")
)

type WhiteboardPoint struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type WhiteboardOperation struct {
	ID     string            `json:"id"`
	Kind   string            `json:"kind"`
	Color  string            `json:"color,omitempty"`
	Points []WhiteboardPoint `json:"points,omitempty"`
}

type WhiteboardEvent struct {
	Revision int `json:"revision"`
	WhiteboardOperation
}

type WhiteboardBatch struct {
	After  int               `json:"after"`
	Reset  bool              `json:"reset,omitempty"`
	Ready  bool              `json:"ready"`
	Events []WhiteboardEvent `json:"events"`
}

func (operation WhiteboardOperation) valid() bool {
	if !whiteboardIDPattern.MatchString(operation.ID) {
		return false
	}
	if operation.Kind == "clear" {
		return operation.Color == "" && len(operation.Points) == 0
	}
	if operation.Kind != "stroke" || len(operation.Points) < 1 || len(operation.Points) > whiteboardMaxPoints {
		return false
	}
	switch operation.Color {
	case "navy", "blue", "teal", "red":
	default:
		return false
	}
	for _, point := range operation.Points {
		if point.X < 0 || point.X > whiteboardWidth || point.Y < 0 || point.Y > whiteboardHeight {
			return false
		}
	}
	return true
}

func whiteboardRole(actor Account) bool {
	return actor.Role == Teacher || actor.Role == Student
}

func whiteboardHead(ctx context.Context, db rowQueryer, sessionID int64) (head, clear int, err error) {
	err = db.QueryRowContext(ctx, `SELECT
		COALESCE((SELECT revision FROM whiteboard_events WHERE session_id = ? ORDER BY revision DESC LIMIT 1), 0),
		COALESCE((SELECT revision FROM whiteboard_events WHERE session_id = ? AND kind = 'clear' ORDER BY revision DESC LIMIT 1), 0)`,
		sessionID, sessionID).Scan(&head, &clear)
	return
}

func (a *api) addWhiteboardOperation(w http.ResponseWriter, r *http.Request, actor Account) error {
	if !whiteboardRole(actor) {
		return errForbidden
	}
	classroomID, sessionID, err := classIDs(r, "sessionID")
	if err != nil {
		return err
	}
	operation, err := decode[WhiteboardOperation](w, r)
	if err != nil {
		return err
	}
	if !operation.valid() {
		return errInvalid
	}
	if operation.Kind == "clear" && actor.Role != Teacher {
		return errForbidden
	}
	var event WhiteboardEvent
	created := false
	ctx := r.Context()
	err = transact(ctx, a.store.db, func(tx *sql.Tx) error {
		if err := lockClass(ctx, tx, classroomID); err != nil {
			return err
		}
		if err := checkMediaSession(ctx, tx, classroomID, sessionID, actor); err != nil {
			return err
		}
		var stored []byte
		err := tx.QueryRowContext(ctx, `SELECT revision, payload FROM whiteboard_events
			WHERE session_id = ? AND actor_id = ? AND operation_id = ?`, sessionID, actor.ID, operation.ID).
			Scan(&event.Revision, &stored)
		if err == nil {
			if err := json.Unmarshal(stored, &event.WhiteboardOperation); err != nil {
				return err
			}
			if event.Kind != operation.Kind || event.Color != operation.Color || !slices.Equal(event.Points, operation.Points) {
				return errConflict
			}
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		head, clear, err := whiteboardHead(ctx, tx, sessionID)
		if err != nil {
			return err
		}
		if head >= whiteboardMaxEvents || (operation.Kind == "stroke" && head-clear >= whiteboardMaxStrokes) {
			return errWhiteboardLimit
		}
		payload, err := json.Marshal(operation)
		if err != nil {
			return err
		}
		event = WhiteboardEvent{Revision: head + 1, WhiteboardOperation: operation}
		_, err = tx.ExecContext(ctx, `INSERT INTO whiteboard_events (session_id, revision, actor_id, operation_id, kind, payload)
			VALUES (?, ?, ?, ?, ?, ?)`, sessionID, event.Revision, actor.ID, operation.ID, operation.Kind, payload)
		if err != nil {
			return err
		}
		created = true
		if operation.Kind == "clear" {
			return audit(ctx, tx, actor.ID, "whiteboard.clear", sessionID, classroomID)
		}
		return nil
	})
	if err == nil && created {
		a.whiteboard.notify(sessionID)
		return reply(w, http.StatusCreated, event, nil)
	}
	return reply(w, http.StatusOK, event, err)
}

func readWhiteboardBatch(ctx context.Context, db *sql.DB, sessionID int64, after int) (WhiteboardBatch, error) {
	batch := WhiteboardBatch{After: after, Events: make([]WhiteboardEvent, 0, whiteboardBatchSize)}
	rows, err := db.QueryContext(ctx, `SELECT revision, payload FROM whiteboard_events
		WHERE session_id = ? AND revision > ? ORDER BY revision LIMIT ?`, sessionID, after, whiteboardBatchSize)
	if err != nil {
		return batch, err
	}
	defer rows.Close()
	for rows.Next() {
		var event WhiteboardEvent
		var payload []byte
		if err := rows.Scan(&event.Revision, &payload); err != nil {
			return batch, err
		}
		if err := json.Unmarshal(payload, &event.WhiteboardOperation); err != nil {
			return batch, err
		}
		batch.Events = append(batch.Events, event)
	}
	batch.Ready = len(batch.Events) < whiteboardBatchSize
	return batch, rows.Err()
}

func (a *api) whiteboardEvents(w http.ResponseWriter, r *http.Request) error {
	classroomID, sessionID, err := classIDs(r, "sessionID")
	if err != nil {
		return err
	}
	// Bound outstanding handshakes even before a browser sends its credential.
	select {
	case a.whiteboardSockets <- struct{}{}:
		defer func() { <-a.whiteboardSockets }()
	default:
		return errBusy
	}
	socket, err := websocket.Accept(w, r, nil)
	if err != nil {
		return nil
	}
	defer socket.CloseNow()
	socket.SetReadLimit(512)
	lifetime, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 15*time.Minute)
	defer cancel()
	auth, endAuth := context.WithTimeout(lifetime, 5*time.Second)
	var hello struct {
		Token string `json:"token"`
		After int    `json:"after"`
	}
	if err := wsjson.Read(auth, socket, &hello); err != nil {
		endAuth()
		return nil
	}
	digest, valid := hashCredential(hello.Token, userPrefix)
	if !valid || hello.After < 0 || hello.After > whiteboardMaxEvents {
		endAuth()
		_ = socket.Close(websocket.StatusPolicyViolation, "whiteboard access denied")
		return nil
	}
	actor, err := a.store.authenticate(auth, digest)
	if err == nil && !whiteboardRole(actor) {
		err = errForbidden
	}
	if err == nil {
		err = checkMediaSession(auth, a.store.db, classroomID, sessionID, actor)
	}
	endAuth()
	if err != nil {
		if errors.Is(err, errUnauthorized) || errors.Is(err, errForbidden) || errors.Is(err, errNotFound) {
			_ = socket.Close(websocket.StatusPolicyViolation, "whiteboard access denied")
		}
		return nil
	}
	updates, available := a.whiteboard.follow(sessionID)
	if !available {
		_ = socket.Close(websocket.StatusTryAgainLater, "whiteboard connections are busy")
		return nil
	}
	defer a.whiteboard.unfollow(sessionID, updates)
	ctx := socket.CloseRead(lifetime)
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()

	cursor, first, catchingUp := hello.After, true, true
	for {
		op, stop := context.WithTimeout(ctx, 5*time.Second)
		_, tokenErr := a.store.authenticate(op, digest)
		accessErr := checkMediaSession(op, a.store.db, classroomID, sessionID, actor)
		if tokenErr != nil || accessErr != nil {
			stop()
			if errors.Is(tokenErr, errUnauthorized) || errors.Is(accessErr, errNotFound) {
				_ = socket.Close(websocket.StatusPolicyViolation, "whiteboard access ended")
			}
			return nil
		}
		reset := false
		if first {
			head, clear, err := whiteboardHead(op, a.store.db, sessionID)
			if err != nil {
				stop()
				return nil
			}
			if cursor < clear || cursor > head {
				cursor, reset = clear, true
			}
		}
		batch, err := readWhiteboardBatch(op, a.store.db, sessionID, cursor)
		if err == nil && (first || catchingUp || len(batch.Events) != 0) {
			batch.Reset = reset
			err = wsjson.Write(op, socket, batch)
		}
		stop()
		if err != nil {
			return nil
		}
		first, catchingUp = false, !batch.Ready
		if n := len(batch.Events); n > 0 {
			cursor = batch.Events[n-1].Revision
		}
		if catchingUp {
			continue
		}
		select {
		case <-updates:
		case <-tick.C:
			ping, finish := context.WithTimeout(ctx, 5*time.Second)
			err := socket.Ping(ping)
			finish()
			if err != nil {
				return nil
			}
		case <-ctx.Done():
			return nil
		}
	}
}
