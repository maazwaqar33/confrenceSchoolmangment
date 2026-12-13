package classroom

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func testWhiteboard(t *testing.T, client testAPI, owner *Store, session int64, path, teacher, student, outsider, admin string) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	events := strings.Replace(client.base, "https:", "wss:", 1) + path + "/whiteboard/events"
	options := &websocket.DialOptions{HTTPClient: client.client, HTTPHeader: http.Header{"Origin": {"https://outside.invalid"}}}
	if conn, response, err := websocket.Dial(ctx, events, options); err == nil {
		conn.CloseNow()
		t.Fatal("accepted a cross-origin browser")
	} else if response == nil || response.StatusCode != http.StatusForbidden {
		t.Fatalf("expected forbidden origin: %v", err)
	}
	dial := func(token string, after int) *websocket.Conn {
		t.Helper()
		conn, _, err := websocket.Dial(ctx, events, &websocket.DialOptions{HTTPClient: client.client})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.CloseNow() })
		if err := wsjson.Write(ctx, conn, map[string]any{"token": token, "after": after}); err != nil {
			t.Fatal(err)
		}
		return conn
	}
	read := func(conn *websocket.Conn) WhiteboardBatch {
		t.Helper()
		var batch WhiteboardBatch
		if err := wsjson.Read(ctx, conn, &batch); err != nil {
			t.Fatal(err)
		}
		return batch
	}
	for _, token := range []string{"", outsider, admin} {
		conn := dial(token, 0)
		assertBoardClosed(t, conn)
	}
	listener := dial(student, 0)
	if batch := read(listener); !batch.Ready || batch.After != 0 || len(batch.Events) != 0 {
		t.Fatalf("expected empty board: %+v", batch)
	}
	stroke := WhiteboardOperation{ID: "11111111-1111-4111-8111-111111111111", Kind: "stroke", Color: "teal",
		Points: []WhiteboardPoint{{10, 20}, {40, 80}}}
	clearBoard := WhiteboardOperation{ID: "22222222-2222-4222-8222-222222222222", Kind: "clear"}
	post := func(token string, operation WhiteboardOperation, status int) WhiteboardEvent {
		t.Helper()
		var event WhiteboardEvent
		code, err := client.call("POST", path+"/whiteboard/operations", token, operation, &event)
		if err != nil || code != status {
			t.Fatalf("whiteboard operation returned %d, want %d (error %v)", code, status, err)
		}
		return event
	}
	post("", stroke, 401)
	post(outsider, stroke, 404)
	post(admin, stroke, 403)
	post(student, clearBoard, 403)
	invalid := stroke
	invalid.Points = []WhiteboardPoint{{1601, 0}}
	post(teacher, invalid, 400)
	invalid.Points = make([]WhiteboardPoint, 97)
	post(teacher, invalid, 400)
	if event := post(teacher, stroke, 201); event.Revision != 1 {
		t.Fatalf("unexpected first revision: %d", event.Revision)
	}
	if batch := read(listener); batch.After != 0 || len(batch.Events) != 1 || batch.Events[0].ID != stroke.ID {
		t.Fatalf("student did not receive teacher stroke: %+v", batch)
	}
	if event := post(teacher, stroke, 200); event.Revision != 1 {
		t.Fatalf("retry changed the revision: %d", event.Revision)
	}
	changed := stroke
	changed.Color = "navy"
	post(teacher, changed, 409)
	listener.CloseNow()
	otherStroke := stroke
	otherStroke.ID = "33333333-3333-4333-8333-333333333333"
	post(student, otherStroke, 201)
	listener = dial(teacher, 1)
	if batch := read(listener); batch.Reset || batch.After != 1 || len(batch.Events) != 1 || batch.Events[0].ID != otherStroke.ID {
		t.Fatalf("teacher did not resume from revision 1: %+v", batch)
	}
	if event := post(teacher, clearBoard, 201); event.Revision != 3 {
		t.Fatalf("unexpected clear revision: %d", event.Revision)
	}
	if batch := read(listener); len(batch.Events) != 1 || batch.Events[0].Kind != "clear" {
		t.Fatalf("listener did not receive clear: %+v", batch)
	}
	listener.CloseNow()
	post(teacher, clearBoard, 200)
	var audits int
	if err := owner.db.QueryRowContext(ctx, `SELECT count(*) FROM audit_events
		WHERE action = 'whiteboard.clear' AND target_id = ?`, session).Scan(&audits); err != nil || audits != 1 {
		t.Fatalf("expected a single audit for the clear, got %d (error %v)", audits, err)
	}
	listener = dial(student, 0)
	if batch := read(listener); !batch.Reset || batch.After != 3 || !batch.Ready || len(batch.Events) != 0 {
		t.Fatalf("reconnect resurrected cleared strokes: %+v", batch)
	}
	return listener
}

func assertBoardClosed(t *testing.T, conn *websocket.Conn) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, _, err := conn.Read(ctx)
	if websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatalf("expected board policy close, got %v", err)
	}
}
