package classroom

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type testAPI struct {
	base   string
	client *http.Client
}

func (a testAPI) call(method, path, token string, body any, out any) (int, error) {
	var data []byte
	var err error
	if body != nil {
		data, err = json.Marshal(body)
		if err != nil {
			return 0, err
		}
	}
	req, err := http.NewRequest(method, a.base+path, bytes.NewReader(data))
	if err != nil {
		return 0, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	response, err := a.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()
	if out != nil && response.StatusCode < 300 {
		return response.StatusCode, json.NewDecoder(response.Body).Decode(out)
	}
	_, err = io.Copy(io.Discard, response.Body)
	return response.StatusCode, err
}

func TestMySQLClassroomLifecycle(t *testing.T) {
	ownerURL, apiURL := os.Getenv("PHASE2_TEST_OWNER_DSN_FILE"), os.Getenv("PHASE2_TEST_API_DSN_FILE")
	if ownerURL == "" || apiURL == "" {
		t.Skip("set both Phase 2 test DSN file paths to use the disposable MySQL lab")
	}
	if ownerURL == apiURL {
		t.Fatal("test requires separate owner and API database credentials")
	}
	password, err := os.ReadFile(os.Getenv("PHASE2_TEST_ADMIN_PASSWORD_FILE"))
	if err != nil {
		t.Fatal("test could not read the lab bootstrap password file")
	}
	ctx := t.Context()
	ownerDSN, err := os.ReadFile(ownerURL)
	if err != nil {
		t.Fatal("could not read schema account DSN file")
	}
	apiDSN, err := os.ReadFile(apiURL)
	if err != nil || bytes.Equal(bytes.TrimSpace(ownerDSN), bytes.TrimSpace(apiDSN)) {
		t.Fatal("test requires a readable, distinct API DSN")
	}
	ca := os.Getenv("CLASSROOM_MYSQL_CA_FILE")
	owner, err := Open(ctx, strings.TrimSpace(string(ownerDSN)), ca)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	for i := 0; i < 2; i++ {
		if err := owner.Migrate(ctx); err != nil {
			t.Fatalf("apply migration %d: %v", i+1, err)
		}
	}
	if err := owner.Bootstrap(ctx, "admin", strings.TrimRight(string(password), "\r\n")); err != nil && !errors.Is(err, errConflict) {
		t.Fatal(err)
	}
	store, err := Open(ctx, strings.TrimSpace(string(apiDSN)), ca)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	media := &Conference{url: "wss://conference.test", key: "integration", secret: make([]byte, 32), projectionLab: true}
	roomService := testRoomService(t, false)
	defer roomService.Close()
	if err := media.EnableRoomControl(ctx, roomService.URL); err != nil {
		t.Fatal(err)
	}
	documents, err := OpenDocuments(filepath.Join(t.TempDir(), "private-files"))
	if err != nil {
		t.Fatal(err)
	}
	defer documents.Close()
	server := httptest.NewTLSServer(NewHandler(store, logger, media, documents))
	defer server.Close()
	client := testAPI{base: server.URL, client: server.Client()}
	client.client.Timeout = 12 * time.Second
	const v1 = "/api/v1"
	call := func(method, path, token string, body any, want int, out any) {
		t.Helper()
		code, err := client.call(method, path, token, body, out)
		if err != nil || code != want {
			t.Fatalf("%s %s returned %d, want %d (error %v)", method, path, code, want, err)
		}
	}
	login := func(username, password string) Login {
		t.Helper()
		var value Login
		call("POST", v1+"/auth/login", "", map[string]string{"username": username, "password": password}, 200, &value)
		return value
	}
	call("GET", "/healthz", "", nil, 200, nil)
	call("GET", v1+"/classrooms", "", nil, 401, nil)
	admin := login("admin", strings.TrimRight(string(password), "\r\n"))
	var nonce [6]byte
	rand.Read(nonce[:])
	suffix := hex.EncodeToString(nonce[:])
	const fixturePassword = "synthetic integration passphrase"
	for _, username := range []string{"admin", "missing-" + suffix} {
		call("POST", v1+"/auth/login", "", map[string]string{"username": username, "password": fixturePassword}, 401, nil)
	}
	accounts := map[string]Login{}
	for name, role := range map[string]Role{"teacher-a": Teacher, "teacher-b": Teacher, "student-a": Student, "student-b": Student, "display": Display} {
		username := name + "-" + suffix
		var created Account
		call("POST", v1+"/accounts", admin.Token, map[string]any{"username": username, "password": fixturePassword, "role": role}, 201, &created)
		accounts[name] = login(username, fixturePassword)
		if accounts[name].Account != created || created.Role != role {
			t.Fatal("login account did not match the provisioned role and identity")
		}
	}
	teacher := accounts["teacher-a"]
	student := accounts["student-a"]
	outsider := accounts["student-b"]
	display := accounts["display"]
	call("POST", v1+"/accounts", student.Token, map[string]string{"role": "admin"}, 403, nil)
	call("GET", v1+"/accounts", teacher.Token, nil, 403, nil)
	call("POST", v1+"/accounts", admin.Token, map[string]string{"username": student.Account.Username, "role": "student", "password": fixturePassword}, 409, nil)
	var classA, classB Classroom
	call("POST", v1+"/classrooms", admin.Token, map[string]string{"name": "Phase 2 A " + suffix}, 201, &classA)
	defer cleanDocumentTestRows(t, owner, classA.ID)
	call("POST", v1+"/classrooms", admin.Token, map[string]string{"name": "Phase 2 B " + suffix}, 201, &classB)
	root := fmt.Sprintf("%s/classrooms/%d", v1, classA.ID)
	other := fmt.Sprintf("%s/classrooms/%d", v1, classB.ID)
	for _, member := range []Login{teacher, student, display} {
		path := fmt.Sprintf("%s/members/%d", root, member.Account.ID)
		call("PUT", path, admin.Token, nil, 204, nil)
		call("PUT", path, admin.Token, nil, 204, nil)
	}
	for _, member := range []Login{accounts["teacher-b"], outsider} {
		call("PUT", fmt.Sprintf("%s/members/%d", other, member.Account.ID), admin.Token, nil, 204, nil)
	}
	var visible []Classroom
	call("GET", v1+"/classrooms", student.Token, nil, 200, &visible)
	if len(visible) != 1 || visible[0] != classA {
		t.Fatalf("student visible classroom count = %d, want only the assigned classroom", len(visible))
	}
	active := root + "/sessions/active"
	call("GET", active, student.Token, nil, 404, nil)
	call("PUT", active, student.Token, nil, 404, nil)
	call("PUT", active, accounts["teacher-b"].Token, nil, 404, nil)

	type startResult struct {
		code    int
		err     error
		session Session
	}
	starts := make(chan startResult, 8)
	for range 8 {
		go func() {
			var result startResult
			result.code, result.err = client.call("PUT", active, teacher.Token, nil, &result.session)
			starts <- result
		}()
	}
	var session Session
	created := 0
	for range 8 {
		result := <-starts
		if result.err != nil || (result.code != 201 && result.code != 200) {
			t.Fatalf("concurrent session start got %d: %v", result.code, result.err)
		}
		if result.code == 201 {
			created++
		}
		if session.ID != 0 && result.session.ID != session.ID {
			t.Fatal("concurrent start created different session IDs")
		}
		session = result.session
	}
	if created != 1 {
		t.Fatalf("started %d sessions, want 1", created)
	}
	call("GET", active, display.Token, nil, 200, nil)
	call("GET", active, outsider.Token, nil, 404, nil)
	sessionPath := fmt.Sprintf("%s/sessions/%d", root, session.ID)
	conferencePath := sessionPath + "/conference-token"
	projectionPath := sessionPath + "/projection-token"
	var teacherJoin, studentJoin ConferenceJoin
	call("POST", conferencePath, "", nil, 401, nil)
	call("POST", conferencePath, teacher.Token, nil, 200, &teacherJoin)
	call("POST", conferencePath, student.Token, nil, 200, &studentJoin)
	if studentJoin.ServerURL != media.url || studentJoin.Token == "" || studentJoin.Token == teacherJoin.Token {
		t.Fatal("expected LiveKit URL and distinct participant credentials")
	}
	call("POST", conferencePath, display.Token, nil, 403, nil)
	call("POST", conferencePath, admin.Token, nil, 403, nil)
	call("POST", conferencePath, outsider.Token, nil, 404, nil)
	call("POST", projectionPath, "", nil, 401, nil)
	call("POST", projectionPath, teacher.Token, nil, 200, nil)
	call("POST", projectionPath, display.Token, nil, 200, nil)
	call("POST", projectionPath, student.Token, nil, 403, nil)
	call("POST", projectionPath, admin.Token, nil, 403, nil)
	call("POST", projectionPath, accounts["teacher-b"].Token, nil, 404, nil)
	call("POST", fmt.Sprintf("%s/sessions/%d/projection-token", other, session.ID), teacher.Token, nil, 404, nil)
	var projectionAudit int
	if err := owner.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM audit_events WHERE classroom_id = ? AND target_id = ? AND action = 'projection.access'",
		classA.ID, session.ID).Scan(&projectionAudit); err != nil || projectionAudit != 2 {
		t.Fatalf("expected two audit records for authorized projection access, got %d (error %v)", projectionAudit, err)
	}
	call("POST", fmt.Sprintf("%s/sessions/%d/conference-token", other, session.ID), outsider.Token, nil, 404, nil)
	call("POST", root+"/sessions/0/conference-token", student.Token, nil, 400, nil)
	disabled := httptest.NewTLSServer(NewHandler(store, logger, nil, nil))
	defer disabled.Close()
	unconfigured := testAPI{base: disabled.URL, client: disabled.Client()}
	if code, err := unconfigured.call("POST", conferencePath, student.Token, nil, nil); err != nil || code != 503 {
		t.Fatalf("unconfigured conference returned %d, want 503 (error %v)", code, err)
	}
	if code, err := unconfigured.call("POST", projectionPath, teacher.Token, nil, nil); err != nil || code != 503 {
		t.Fatalf("unconfigured projection returned %d, want 503 (error %v)", code, err)
	}
	join := sessionPath + "/attendance/me"
	var firstJoin, secondJoin Attendance
	call("PUT", join, student.Token, nil, 200, &firstJoin)
	call("PUT", join, student.Token, nil, 200, &secondJoin)
	if firstJoin.SessionID != session.ID || !firstJoin.JoinedAt.Equal(secondJoin.JoinedAt) {
		t.Fatal("repeat attendance replaced the original join")
	}
	call("PUT", join, outsider.Token, nil, 404, nil)
	documentStream := testDocuments(t, client, owner, classA.ID, root, other, sessionPath, teacher.Token, student.Token, outsider.Token)
	boardStream := testWhiteboard(t, client, owner, session.ID, sessionPath, teacher.Token, student.Token, outsider.Token, admin.Token)
	quizStream, quizID := testQuiz(t, client, owner, sessionPath, teacher.Token, student.Token, outsider.Token, accounts["teacher-b"].Token)
	call("DELETE", sessionPath, student.Token, nil, 404, nil)
	call("DELETE", sessionPath, teacher.Token, nil, 204, nil)
	testDocumentStreamEnded(t, documentStream)
	assertBoardClosed(t, boardStream)
	assertBoardClosed(t, quizStream)
	call("GET", sessionPath+"/quiz/"+quizID+"/results", teacher.Token, nil, 200, nil)
	call("GET", sessionPath+"/quiz/history", accounts["teacher-b"].Token, nil, 404, nil)
	call("PUT", join, student.Token, nil, 404, nil)
	call("POST", conferencePath, student.Token, nil, 404, nil)
	call("POST", projectionPath, teacher.Token, nil, 404, nil)
	call("POST", projectionPath, display.Token, nil, 404, nil)
	var next Session
	call("PUT", active, teacher.Token, nil, 201, &next)
	nextConference := fmt.Sprintf("%s/sessions/%d/conference-token", root, next.ID)
	call("POST", conferencePath, student.Token, nil, 404, nil)
	call("DELETE", sessionPath, teacher.Token, nil, 204, nil)
	var stillActive Session
	call("GET", active, student.Token, nil, 200, &stillActive)
	if stillActive.ID != next.ID || stillActive.ID == session.ID {
		t.Fatal("retrying an old end request affected the new session")
	}

	issue := func() Enrollment {
		t.Helper()
		var enrollment Enrollment
		call("POST", root+"/enrollments", admin.Token, map[string]string{"student_id": fmt.Sprint(student.Account.ID)}, 201, &enrollment)
		return enrollment
	}
	redeem := v1 + "/enrollments/redeem"
	deviceMe := v1 + "/device/me"
	input := func(code string) map[string]string {
		return map[string]string{"code": code, "label": "Synthetic tablet"}
	}
	call("POST", root+"/enrollments", admin.Token, map[string]string{"student_id": fmt.Sprint(outsider.Account.ID)}, 404, nil)
	old := issue()
	enrollment := issue()
	call("POST", redeem, student.Token, input(old.Code), 404, nil)
	call("POST", redeem, outsider.Token, input(enrollment.Code), 404, nil)
	call("POST", redeem, teacher.Token, input(enrollment.Code), 403, nil)
	if _, err := owner.db.ExecContext(ctx, `UPDATE enrollment_codes SET expires_at = CURRENT_TIMESTAMP(6) - INTERVAL 1 MINUTE
		WHERE classroom_id = ? AND student_id = ?`, classA.ID, student.Account.ID); err != nil {
		t.Fatal(err)
	}
	call("POST", redeem, student.Token, input(enrollment.Code), 404, nil)
	revokedCode := issue()
	call("DELETE", fmt.Sprintf("%s/enrollments/%d", root, student.Account.ID), admin.Token, nil, 204, nil)
	call("POST", redeem, student.Token, input(revokedCode.Code), 404, nil)
	enrollment = issue()
	call("POST", redeem, student.Token, map[string]any{"code": enrollment.Code, "label": "Synthetic tablet", "managed": true}, 400, nil)
	type redeemResult struct {
		code   int
		err    error
		device RegisteredDevice
	}
	redemptions := make(chan redeemResult, 8)
	for range 8 {
		go func() {
			var result redeemResult
			result.code, result.err = client.call("POST", redeem, student.Token, input(enrollment.Code), &result.device)
			redemptions <- result
		}()
	}
	var device RegisteredDevice
	issued := 0
	for range 8 {
		result := <-redemptions
		if result.err != nil || (result.code != 201 && result.code != 404) {
			t.Fatalf("concurrent redemption got %d: %v", result.code, result.err)
		}
		if result.code == 201 {
			device = result.device
			issued++
		}
	}
	if issued != 1 || device.Device.Mode != "standard" || device.Device.ClassroomID != classA.ID || device.Device.StudentID != student.Account.ID {
		t.Fatal("single-use enrollment did not produce exactly one scoped standard device")
	}
	call("GET", deviceMe, device.Token, nil, 200, nil)
	call("GET", v1+"/auth/me", device.Token, nil, 401, nil)
	heartbeat := v1 + "/device/heartbeat"
	presence := fmt.Sprintf("%s/sessions/%d/device-presence", root, next.ID)
	call("POST", heartbeat, student.Token, nil, 401, nil)
	call("POST", heartbeat, device.Token, map[string]string{"status": "online"}, 400, nil)
	call("GET", presence, student.Token, nil, 403, nil)
	call("GET", presence, admin.Token, nil, 403, nil)
	call("GET", presence, display.Token, nil, 403, nil)
	call("GET", presence, accounts["teacher-b"].Token, nil, 404, nil)
	var seen []DevicePresence
	call("GET", presence, teacher.Token, nil, 200, &seen)
	if len(seen) != 1 || seen[0].DeviceID != device.Device.ID || seen[0].Status != "unseen" || seen[0].LastSeenAt != nil {
		t.Fatal("expected an enrolled device awaiting its first check-in")
	}
	call("POST", heartbeat, device.Token, nil, 204, nil)
	call("GET", presence, teacher.Token, nil, 200, &seen)
	if len(seen) != 1 || seen[0].Status != "online" || seen[0].LastSeenAt == nil {
		t.Fatal("heartbeat did not mark the enrolled device online")
	}
	firstSeen := *seen[0].LastSeenAt
	call("POST", heartbeat, device.Token, nil, 204, nil)
	call("GET", presence, teacher.Token, nil, 200, &seen)
	if len(seen) != 1 || seen[0].LastSeenAt == nil || !seen[0].LastSeenAt.Equal(firstSeen) {
		t.Fatal("immediate heartbeat retry rewrote the timestamp")
	}
	if _, err := owner.db.ExecContext(ctx, `UPDATE device_presence SET last_seen_at =
		CURRENT_TIMESTAMP(6) - INTERVAL 61 SECOND WHERE device_id = ?`, device.Device.ID); err != nil {
		t.Fatal(err)
	}
	call("GET", presence, teacher.Token, nil, 200, &seen)
	if len(seen) != 1 || seen[0].Status != "offline" {
		t.Fatal("stale enrolled device was not marked offline")
	}
	call("POST", heartbeat, device.Token, nil, 204, nil)
	call("GET", presence+"?after="+fmt.Sprint(device.Device.ID), teacher.Token, nil, 200, &seen)
	if len(seen) != 0 {
		t.Fatal("presence cursor returned a previous device")
	}
	call("POST", nextConference, device.Token, nil, 401, nil)
	call("GET", deviceMe, student.Token, nil, 401, nil)
	call("GET", root+"/devices", admin.Token, nil, 200, nil)
	call("GET", root+"/devices", student.Token, nil, 403, nil)
	devicePath := fmt.Sprintf("%s/devices/%d", v1, device.Device.ID)
	call("DELETE", devicePath, student.Token, nil, 403, nil)
	testLiveViewEndpoints(t, client, roomService, classA.ID, next.ID, device.Device.ID,
		teacher.Token, accounts["teacher-b"].Token, student.Token, device.Token, admin.Token)
	call("DELETE", devicePath, admin.Token, nil, 204, nil)
	call("DELETE", devicePath, admin.Token, nil, 204, nil)
	call("GET", deviceMe, device.Token, nil, 401, nil)
	call("POST", heartbeat, device.Token, nil, 401, nil)
	call("GET", presence, teacher.Token, nil, 200, &seen)
	if len(seen) != 0 {
		t.Fatal("revoked device was returned in the teacher presence roster")
	}
	var presenceAudit int
	if err := owner.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events
		WHERE classroom_id = ? AND target_id = ? AND action = 'device.presence.read'`, classA.ID, next.ID).Scan(&presenceAudit); err != nil || presenceAudit != 6 {
		t.Fatalf("expected six audit records for authorized presence reads, got %d (error %v)", presenceAudit, err)
	}
	call("POST", redeem, student.Token, input(issue().Code), 201, &device)
	testThumbnailEndpoints(t, client, presence, teacher.Token, student.Token, accounts["teacher-b"].Token, device.Token)
	memberPath := fmt.Sprintf("%s/members/%d", root, student.Account.ID)
	call("DELETE", memberPath, admin.Token, nil, 204, nil)
	call("GET", deviceMe, device.Token, nil, 401, nil)
	call("POST", heartbeat, device.Token, nil, 401, nil)
	call("POST", nextConference, student.Token, nil, 404, nil)
	call("PUT", memberPath, admin.Token, nil, 204, nil)
	call("GET", deviceMe, device.Token, nil, 401, nil)
	call("GET", active, student.Token, nil, 200, nil)
	call("POST", nextConference, student.Token, nil, 200, nil)
	call("DELETE", fmt.Sprintf("%s/accounts/%d", v1, student.Account.ID), admin.Token, nil, 204, nil)
	call("POST", nextConference, student.Token, nil, 401, nil)
	call("GET", v1+"/auth/me", student.Token, nil, 401, nil)
	call("POST", v1+"/auth/login", "", map[string]string{"username": student.Account.Username, "password": fixturePassword}, 401, nil)
	call("POST", v1+"/auth/logout", teacher.Token, nil, 204, nil)
	call("GET", v1+"/auth/me", teacher.Token, nil, 401, nil)
	expired, _ := hashCredential(display.Token, userPrefix)
	if _, err := owner.db.ExecContext(ctx, `UPDATE auth_sessions SET expires_at = CURRENT_TIMESTAMP(6) - INTERVAL 1 MINUTE
		WHERE token_hash = ?`, expired); err != nil {
		t.Fatal(err)
	}
	call("GET", v1+"/auth/me", display.Token, nil, 401, nil)

	// The MySQL pruning query must evict the oldest credential at the cap.
	var newest Login
	for range 8 {
		newest, err = store.login(ctx, outsider.Account.Username, fixturePassword, "")
		if err != nil {
			t.Fatal(err)
		}
	}
	call("GET", v1+"/auth/me", outsider.Token, nil, 401, nil)
	call("GET", v1+"/auth/me", newest.Token, nil, 200, nil)
	var userSessions int
	if err := owner.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM auth_sessions WHERE account_id = ?`,
		outsider.Account.ID).Scan(&userSessions); err != nil || userSessions != 8 {
		t.Fatalf("expected eight retained credentials, got %d (error %v)", userSessions, err)
	}

	var startsLogged, endsLogged, devicesLogged, revokesLogged int
	if err := owner.db.QueryRowContext(ctx, `SELECT SUM(action = 'session.start'),
		SUM(action = 'session.end'), SUM(action = 'device.enroll'),
		SUM(action = 'device.revoke') FROM audit_events WHERE classroom_id = ?`, classA.ID).
		Scan(&startsLogged, &endsLogged, &devicesLogged, &revokesLogged); err != nil {
		t.Fatal(err)
	}
	if startsLogged != 2 || endsLogged != 1 || devicesLogged != 2 || revokesLogged != 1 {
		t.Fatalf("incorrect audit totals: starts %d, ends %d, enrollments %d, explicit revokes %d", startsLogged, endsLogged, devicesLogged, revokesLogged)
	}
	if _, err := store.db.ExecContext(context.Background(), `DELETE FROM audit_events WHERE false`); err == nil {
		t.Fatal("runtime database role can delete audit events")
	}
}
