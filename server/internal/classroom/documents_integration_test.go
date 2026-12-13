package classroom

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func testDocuments(t *testing.T, client testAPI, owner *Store, classroomID int64, root, otherRoot, sessionPath, teacher, student, outsider string) *websocket.Conn {
	t.Helper()
	pdf := func(text string) []byte {
		return []byte("%PDF-1.4\n" + text + "\nstartxref\n12\n%%EOF\n")
	}
	path := root + "/documents"
	raw := func(method, route, token string, body []byte, headers map[string]string, status int) ([]byte, http.Header) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, client.base+route, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		response, err := client.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		data, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != status {
			t.Fatalf("%s %s returned %d, want %d (error %v)", method, route, response.StatusCode, status, err)
		}
		return data, response.Header
	}
	call := func(method, route, token string, body any, status int, out any) {
		t.Helper()
		actual, err := client.call(method, route, token, body, out)
		if err != nil || actual != status {
			t.Fatalf("%s %s returned %d, want %d (error %v)", method, route, actual, status, err)
		}
	}
	headers := map[string]string{"Content-Type": "application/pdf", "Idempotency-Key": "fixture-first-0001"}
	firstBytes := pdf("Geometry, version one")
	route := path + "?name=Geometry.pdf"
	raw(http.MethodPost, route, student, firstBytes, headers, 403)
	raw(http.MethodPost, otherRoot+"/documents?name=Geometry.pdf", teacher, firstBytes, headers, 404)
	raw(http.MethodPost, path+"?name=..%2Foutside.pdf", teacher, firstBytes, headers, 400)
	raw(http.MethodPost, route, teacher, firstBytes, map[string]string{
		"Content-Type": "text/plain", "Idempotency-Key": "fixture-wrong-type",
	}, 415)
	raw(http.MethodPost, route, teacher, make([]byte, documentMaxSize+1), map[string]string{
		"Content-Type": "application/pdf", "Idempotency-Key": "fixture-over-limit", "Expect": "100-continue",
	}, 413)
	raw(http.MethodPost, route, teacher, []byte("%PDF-1.4\ntruncated"), headers, 415)
	first, _ := raw(http.MethodPost, route, teacher, firstBytes, headers, 201)
	retried, _ := raw(http.MethodPost, route, teacher, firstBytes, headers, 200)
	if !bytes.Equal(first, retried) {
		t.Fatal("upload retry returned a different version")
	}
	raw(http.MethodPost, route, teacher, pdf("changed"), headers, 409)
	headers["Idempotency-Key"] = "fixture-next-0002"
	raw(http.MethodPost, route, teacher, pdf("Geometry, version two"), headers, 201)
	var list []DocumentVersion
	call("GET", path, student, nil, 200, &list)
	if len(list) != 2 || list[0].Version != 1 || list[1].Version != 2 || list[0].Digest == list[1].Digest {
		t.Fatal("expected two independently identified immutable versions")
	}
	call("GET", path, outsider, nil, 404, nil)
	content := fmt.Sprintf("%s/%d/content", path, list[0].ID)
	data, head := raw("GET", content, student, nil, nil, 200)
	if !bytes.Equal(data, firstBytes) || !strings.HasPrefix(head.Get("Content-Disposition"), "attachment;") ||
		head.Get("Cache-Control") != "no-store" || head.Get("ETag") != fmt.Sprintf("%q", list[0].Digest) {
		t.Fatal("unexpected document bytes or security headers")
	}
	data, _ = raw("GET", content, student, nil, map[string]string{"Range": "bytes=4-12", "If-Range": head.Get("ETag")}, 206)
	if !bytes.Equal(data, firstBytes[4:13]) {
		t.Fatal("unexpected resume data")
	}
	raw("GET", content, student, nil, map[string]string{"Range": "bytes=0-1,4-6"}, 416)
	raw("GET", content, student, nil, map[string]string{"If-None-Match": head.Get("ETag")}, 304)
	raw("GET", content, outsider, nil, nil, 404)
	raw("GET", fmt.Sprintf("%s/documents/%d/content", otherRoot, list[0].ID), outsider, nil, nil, 404)

	pagePath := sessionPath + "/document-page"
	events := sessionPath + "/document-events"
	wsURL := "wss://" + strings.TrimPrefix(client.base, "https://") + events
	wsCtx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	denied, response, err := websocket.Dial(wsCtx, wsURL, &websocket.DialOptions{
		HTTPClient: client.client, HTTPHeader: http.Header{"Authorization": {"Bearer " + outsider}},
	})
	if denied != nil {
		denied.CloseNow()
	}
	if err == nil || response == nil || response.StatusCode != 404 {
		t.Fatal("out-of-class websocket must fail before upgrade")
	}
	conn, _, err := websocket.Dial(wsCtx, wsURL, &websocket.DialOptions{
		HTTPClient: client.client, HTTPHeader: http.Header{"Authorization": {"Bearer " + student}},
	})
	if err != nil {
		t.Fatal("authorized WSS upgrade failed")
	}
	t.Cleanup(func() { conn.CloseNow() })
	var page DocumentPage
	if err := wsjson.Read(wsCtx, conn, &page); err != nil || page.Revision != 0 {
		t.Fatalf("expected empty snapshot (error %v)", err)
	}
	body := map[string]any{"document_id": fmt.Sprint(list[1].ID), "page": 2}
	call("PUT", pagePath, student, body, 403, nil)
	call("PUT", pagePath, teacher, map[string]any{"document_id": fmt.Sprint(list[1].ID), "page": 0}, 400, nil)
	call("PUT", pagePath, teacher, body, 200, &page)
	if page.Revision != 1 || page.DocumentID != list[1].ID || page.Page != 2 {
		t.Fatal("unexpected presentation state")
	}
	var event DocumentPage
	if err := wsjson.Read(wsCtx, conn, &event); err != nil || event != page {
		t.Fatalf("unexpected WSS snapshot (error %v)", err)
	}
	call("PUT", pagePath, teacher, body, 200, &event)
	if event != page {
		t.Fatal("duplicate page command incremented the revision")
	}
	call("GET", pagePath, student, nil, 200, &event)
	if event != page {
		t.Fatal("reconnect snapshot does not match the event")
	}
	reconnect, _, err := websocket.Dial(wsCtx, wsURL, &websocket.DialOptions{
		HTTPClient: client.client, HTTPHeader: http.Header{"Authorization": {"Bearer " + student}},
	})
	if err != nil {
		t.Fatal("authorized client could not reconnect")
	}
	defer reconnect.CloseNow()
	if err := wsjson.Read(wsCtx, reconnect, &event); err != nil || event != page {
		t.Fatalf("WebSocket reconnect did not deliver the latest snapshot (error %v)", err)
	}
	var audits int
	if err := owner.db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM audit_events
		WHERE classroom_id = ? AND action IN ('document.upload', 'document.page')`, classroomID).Scan(&audits); err != nil || audits != 3 {
		t.Fatalf("unexpected document audit count %d (error %v)", audits, err)
	}
	decoder := json.NewDecoder(bytes.NewReader(first))
	var version DocumentVersion
	if err := decoder.Decode(&version); err != nil || version.ID != list[0].ID {
		t.Fatal("catalog did not preserve the original version ID")
	}
	return conn
}

func testDocumentStreamEnded(t *testing.T, conn *websocket.Conn) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, _, err := conn.Read(ctx); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatalf("ended class did not close document events (error %v)", err)
	}
}

func cleanDocumentTestRows(t *testing.T, owner *Store, classroomID int64) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := owner.db.ExecContext(ctx, `DELETE p FROM document_presentations p
		JOIN classroom_sessions s ON s.id = p.session_id WHERE s.classroom_id = ?`, classroomID); err != nil {
		t.Errorf("could not clear test presentation state: %v", err)
	}
	if _, err := owner.db.ExecContext(ctx, `DELETE FROM document_versions WHERE classroom_id = ?`, classroomID); err != nil {
		t.Errorf("could not clear test document rows: %v", err)
	}
}
