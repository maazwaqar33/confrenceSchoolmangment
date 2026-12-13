package classroom

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func testQuiz(t *testing.T, client testAPI, owner *Store, path, teacher, student, outsiderStudent, outsiderTeacher string) (*websocket.Conn, string) {
	t.Helper()
	ctx, stop := context.WithTimeout(t.Context(), 15*time.Second)
	defer stop()
	root := path + "/quiz"
	call := func(method, route, token string, body any, status int, out any) {
		t.Helper()
		code, err := client.call(method, root+route, token, body, out)
		if err != nil || code != status {
			t.Fatalf("quiz %s %s got %d, want %d (error %v)", method, route, code, status, err)
		}
	}
	connect := func(token string) (*websocket.Conn, *http.Response, error) {
		return websocket.Dial(ctx, strings.Replace(client.base, "https:", "wss:", 1)+root+"/events", &websocket.DialOptions{
			HTTPClient: client.client, HTTPHeader: http.Header{"Authorization": {"Bearer " + token}},
		})
	}
	read := func(conn *websocket.Conn) json.RawMessage {
		t.Helper()
		var raw json.RawMessage
		if err := wsjson.Read(ctx, conn, &raw); err != nil {
			t.Fatal(err)
		}
		return raw
	}
	if conn, response, err := connect(outsiderStudent); err == nil || response == nil || response.StatusCode != 404 {
		if conn != nil {
			conn.CloseNow()
		}
		t.Fatalf("outside student could follow quizzes: %v", err)
	}
	listener, _, err := connect(student)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.CloseNow() })
	if got := read(listener); !strings.Contains(string(got), `"quiz":null`) {
		t.Fatalf("expected empty quiz stream: %s", got)
	}
	call("GET", "", outsiderStudent, nil, 404, nil)
	call("POST", "", student, nil, 403, nil)
	correct := 1
	quiz := quizInput{Title: "Classroom networking", DurationSeconds: 90,
		Questions: []markedQuestion{{quizQuestion{"What is private?", []string{"Public internet", "LAN"}}, &correct},
			{quizQuestion{"Select the second option", []string{"One", "Two"}}, &correct}}}
	var published struct {
		Quiz struct {
			ID string `json:"id"`
		} `json:"quiz"`
	}
	call("POST", "", teacher, quiz, 201, &published)
	call("POST", "", teacher, quiz, 409, nil)
	if got := string(read(listener)); !strings.Contains(got, "Classroom networking") || strings.Contains(got, `"correct"`) {
		t.Fatalf("invalid public quiz stream: %s", got)
	}
	var raw json.RawMessage
	call("GET", "", student, nil, 200, &raw)
	if strings.Contains(string(raw), `"correct"`) {
		t.Fatal("the student snapshot exposes correct answers")
	}
	route := "/" + published.Quiz.ID + "/submission"
	results := "/" + published.Quiz.ID + "/results"
	call("GET", results, student, nil, 403, nil)
	call("GET", results, outsiderTeacher, nil, 404, nil)
	call("PUT", route, student, map[string]any{"answers": []any{nil, 1}}, 400, nil)
	call("PUT", route, student, map[string][]int{"answers": {1, 3}}, 400, nil)
	answers := map[string][]int{"answers": {1, 0}}
	type result struct {
		code    int
		receipt quizReceipt
		err     error
	}
	submitted := make(chan result, 2)
	for range 2 {
		go func() {
			var out result
			out.code, out.err = client.call("PUT", root+route, student, answers, &out.receipt)
			submitted <- out
		}()
	}
	a, b := <-submitted, <-submitted
	if a.err != nil || b.err != nil || !((a.code == 200 && b.code == 201) || (a.code == 201 && b.code == 200)) ||
		!a.receipt.SubmittedAt.Equal(b.receipt.SubmittedAt) || a.receipt.Score != nil || b.receipt.Score != nil {
		t.Fatalf("duplicate handling or premature grading: %+v, %+v", a, b)
	}
	call("PUT", route, student, map[string][]int{"answers": {0, 0}}, 409, nil)
	call("GET", results, teacher, nil, 200, &raw)
	if !strings.Contains(string(raw), `"score":1`) || !strings.Contains(string(raw), `"question_count":2`) {
		t.Fatalf("incorrect teacher grades: %s", raw)
	}
	call("GET", "/history", teacher, nil, 200, &raw)
	if !strings.Contains(string(raw), `"Classroom networking"`) {
		t.Fatal("teacher history omitted the quiz")
	}
	if _, err := owner.db.ExecContext(ctx, `UPDATE quizzes SET closes_at = TIMESTAMPADD(SECOND, -1, UTC_TIMESTAMP(6)) WHERE id = ?`, published.Quiz.ID); err != nil {
		t.Fatal(err)
	}
	var receipt quizReceipt
	call("PUT", route, student, answers, 200, &receipt)
	if receipt.Score == nil || *receipt.Score != 1 || !receipt.SubmittedAt.Equal(a.receipt.SubmittedAt) {
		t.Fatal("after deadline the exact retry must return the original mark and receipt")
	}
	listener.CloseNow()
	listener, _, err = connect(student)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(read(listener)); !strings.Contains(got, `"score":1`) {
		t.Fatalf("reconnect lost the submission: %s", got)
	}
	return listener, published.Quiz.ID
}
