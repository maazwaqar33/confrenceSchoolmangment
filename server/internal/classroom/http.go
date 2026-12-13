package classroom

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
)

var (
	errMediaType = errors.New("expected application/json")
	errBodySize  = errors.New("request body is too large")
	errRateLimit = errors.New("too many login attempts")
	errBusy      = errors.New("service temporarily unavailable")
)

type api struct {
	store             *Store
	logger            *slog.Logger
	conference        *Conference
	documents         *Documents
	thumbnails        thumbnails
	live              *liveViews
	dummy             string
	hashSlots         chan struct{}
	logins            loginBudget
	whiteboard        sessionWatch
	whiteboardSockets chan struct{}
	quizzes           sessionWatch
}

type endpoint func(http.ResponseWriter, *http.Request) error
type userEndpoint func(http.ResponseWriter, *http.Request, Account) error

func NewHandler(store *Store, logger *slog.Logger, conference *Conference, documents *Documents) http.Handler {
	value, _ := newCredential(userPrefix)
	a := &api{store: store, logger: logger, conference: conference, documents: documents, dummy: hashPassword(value), hashSlots: make(chan struct{}, 4)}
	a.whiteboardSockets = make(chan struct{}, 128)
	if conference != nil && conference.control != nil {
		a.live = &liveViews{control: conference.control}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", a.wrap(a.health))
	mux.HandleFunc("POST /api/v1/auth/login", a.wrap(a.login))
	mux.HandleFunc("GET /api/v1/auth/me", a.user("", a.me))
	mux.HandleFunc("POST /api/v1/auth/logout", a.user("", a.logout))
	mux.HandleFunc("GET /api/v1/accounts", a.user(Admin, a.accounts))
	mux.HandleFunc("POST /api/v1/accounts", a.user(Admin, a.createAccount))
	mux.HandleFunc("DELETE /api/v1/accounts/{accountID}", a.user(Admin, a.disableAccount))
	mux.HandleFunc("GET /api/v1/classrooms", a.user("", a.classrooms))
	mux.HandleFunc("POST /api/v1/classrooms", a.user(Admin, a.createClassroom))
	mux.HandleFunc("PUT /api/v1/classrooms/{classroomID}/members/{accountID}", a.user(Admin, a.addMember))
	mux.HandleFunc("DELETE /api/v1/classrooms/{classroomID}/members/{accountID}", a.user(Admin, a.removeMember))
	mux.HandleFunc("POST /api/v1/classrooms/{classroomID}/enrollments", a.user(Admin, a.issueEnrollment))
	mux.HandleFunc("DELETE /api/v1/classrooms/{classroomID}/enrollments/{accountID}", a.user(Admin, a.revokeEnrollment))
	mux.HandleFunc("POST /api/v1/enrollments/redeem", a.user(Student, a.redeemEnrollment))
	mux.HandleFunc("GET /api/v1/device/me", a.wrap(a.deviceMe))
	mux.HandleFunc("POST /api/v1/device/heartbeat", a.wrap(a.deviceHeartbeat))
	mux.HandleFunc("POST /api/v1/device/thumbnail", a.wrap(a.deviceThumbnail))
	mux.HandleFunc("PUT /api/v1/device/thumbnail", a.wrap(a.deviceThumbnail))
	mux.HandleFunc("DELETE /api/v1/device/thumbnail", a.wrap(a.deviceThumbnail))
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete} {
		mux.HandleFunc(method+" /api/v1/device/live-view", a.wrap(a.deviceLiveView))
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		mux.HandleFunc(method+" /api/v1/classrooms/{classroomID}/sessions/{sessionID}/live-view/{deviceID}", a.user(Teacher, a.teacherLiveView))
	}
	mux.HandleFunc("GET /api/v1/classrooms/{classroomID}/devices", a.user(Admin, a.devices))
	mux.HandleFunc("DELETE /api/v1/devices/{deviceID}", a.user(Admin, a.revokeDevice))
	mux.HandleFunc("GET /api/v1/classrooms/{classroomID}/sessions/active", a.user("", a.activeSession))
	mux.HandleFunc("PUT /api/v1/classrooms/{classroomID}/sessions/active", a.user("", a.startSession))
	mux.HandleFunc("DELETE /api/v1/classrooms/{classroomID}/sessions/{sessionID}", a.user("", a.endSession))
	mux.HandleFunc("PUT /api/v1/classrooms/{classroomID}/sessions/{sessionID}/attendance/me", a.user("", a.joinSession))
	mux.HandleFunc("POST /api/v1/classrooms/{classroomID}/sessions/{sessionID}/conference-token", a.user("", a.conferenceJoin))
	mux.HandleFunc("POST /api/v1/classrooms/{classroomID}/sessions/{sessionID}/projection-token", a.user("", a.projectionJoin))
	mux.HandleFunc("GET /api/v1/classrooms/{classroomID}/documents", a.user("", a.listDocuments))
	mux.HandleFunc("POST /api/v1/classrooms/{classroomID}/documents", a.user(Teacher, a.uploadDocument))
	mux.HandleFunc("GET /api/v1/classrooms/{classroomID}/documents/{documentID}/content", a.user("", a.downloadDocument))
	mux.HandleFunc("GET /api/v1/classrooms/{classroomID}/sessions/{sessionID}/document-page", a.user("", a.documentPage))
	mux.HandleFunc("PUT /api/v1/classrooms/{classroomID}/sessions/{sessionID}/document-page", a.user(Teacher, a.updateDocumentPage))
	mux.HandleFunc("GET /api/v1/classrooms/{classroomID}/sessions/{sessionID}/document-events", a.user("", a.documentPageEvents))
	mux.HandleFunc("POST /api/v1/classrooms/{classroomID}/sessions/{sessionID}/whiteboard/operations", a.user("", a.addWhiteboardOperation))
	mux.HandleFunc("GET /api/v1/classrooms/{classroomID}/sessions/{sessionID}/whiteboard/events", a.wrap(a.whiteboardEvents))
	mux.HandleFunc("GET /api/v1/classrooms/{classroomID}/sessions/{sessionID}/quiz", a.user("", a.currentQuiz))
	mux.HandleFunc("POST /api/v1/classrooms/{classroomID}/sessions/{sessionID}/quiz", a.user(Teacher, a.publishQuiz))
	mux.HandleFunc("GET /api/v1/classrooms/{classroomID}/sessions/{sessionID}/quiz/events", a.user(Student, a.quizEvents))
	mux.HandleFunc("GET /api/v1/classrooms/{classroomID}/sessions/{sessionID}/quiz/history", a.user(Teacher, a.quizHistory))
	mux.HandleFunc("PUT /api/v1/classrooms/{classroomID}/sessions/{sessionID}/quiz/{quizID}/submission", a.user(Student, a.submitQuiz))
	mux.HandleFunc("GET /api/v1/classrooms/{classroomID}/sessions/{sessionID}/quiz/{quizID}/results", a.user(Teacher, a.quizResults))
	mux.HandleFunc("GET /api/v1/classrooms/{classroomID}/sessions/{sessionID}/device-presence", a.user(Teacher, a.devicePresence))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (a *api) wrap(handler endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := handler(w, r); err != nil {
			a.respondError(w, r, err)
		}
	}
}

func (a *api) user(role Role, handler userEndpoint) http.HandlerFunc {
	return a.wrap(func(w http.ResponseWriter, r *http.Request) error {
		digest, ok := bearer(r, userPrefix)
		if !ok {
			return errUnauthorized
		}
		account, err := a.store.authenticate(r.Context(), digest)
		if err != nil {
			return err
		}
		if role != "" && role != account.Role {
			return errForbidden
		}
		return handler(w, r, account)
	})
}

func bearer(r *http.Request, prefix string) ([]byte, bool) {
	values := r.Header.Values("Authorization")
	if len(values) != 1 {
		return nil, false
	}
	scheme, value, ok := strings.Cut(values[0], " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return nil, false
	}
	return hashCredential(value, prefix)
}

func decode[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	var body T
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return body, errMediaType
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		return body, bodyError(err)
	}
	if err := decoder.Decode(new(json.RawMessage)); !errors.Is(err, io.EOF) {
		return body, bodyError(err)
	}
	return body, nil
}

func bodyError(err error) error {
	var size *http.MaxBytesError
	if errors.As(err, &size) {
		return errBodySize
	}
	return errInvalid
}

func reply(w http.ResponseWriter, status int, value any, err error) error {
	if err != nil {
		return err
	}
	if status == http.StatusNoContent {
		w.WriteHeader(status)
		return nil
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
	return nil
}

func (a *api) respondError(w http.ResponseWriter, r *http.Request, err error) {
	status, code, message := http.StatusInternalServerError, "internal_error", "internal server error"
	switch {
	case errors.Is(err, errInvalid):
		status, code, message = 400, "invalid_request", errInvalid.Error()
	case errors.Is(err, errUnauthorized):
		status, code, message = 401, "unauthorized", errUnauthorized.Error()
		w.Header().Set("WWW-Authenticate", `Bearer realm="classroom-studio"`)
	case errors.Is(err, errForbidden):
		status, code, message = 403, "forbidden", errForbidden.Error()
	case errors.Is(err, errNotFound):
		status, code, message = 404, "not_found", errNotFound.Error()
	case errors.Is(err, errConflict):
		status, code, message = 409, "conflict", errConflict.Error()
	case errors.Is(err, errQuizClosed):
		status, code, message = 409, "quiz_closed", errQuizClosed.Error()
	case errors.Is(err, errQuizSubmitted):
		status, code, message = 409, "quiz_submitted", errQuizSubmitted.Error()
	case errors.Is(err, errBodySize):
		status, code, message = 413, "body_too_large", errBodySize.Error()
	case errors.Is(err, errMediaType):
		status, code, message = 415, "unsupported_media_type", errMediaType.Error()
	case errors.Is(err, errThumbnailType):
		status, code, message = 415, "unsupported_media_type", errThumbnailType.Error()
	case errors.Is(err, errPDF):
		status, code, message = 415, "unsupported_document", errPDF.Error()
	case errors.Is(err, errDocumentQuota):
		status, code, message = 409, "document_quota", errDocumentQuota.Error()
	case errors.Is(err, errWhiteboardLimit):
		status, code, message = 409, "whiteboard_full", errWhiteboardLimit.Error()
	case errors.Is(err, errRateLimit):
		status, code, message = 429, "rate_limited", errRateLimit.Error()
		w.Header().Set("Retry-After", "60")
	case errors.Is(err, errBusy), errors.Is(err, context.DeadlineExceeded):
		status, code, message = 503, "unavailable", errBusy.Error()
		w.Header().Set("Retry-After", "2")
	default:
		var dbError *mysql.MySQLError
		if errors.As(err, &dbError) {
			a.logger.Error("request failed", "route", r.Pattern, "database_error", dbError.Number)
		} else {
			a.logger.Error("request failed", "route", r.Pattern)
		}
	}
	reply(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}}, nil)
}

func routeID(r *http.Request, key string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(key), 10, 64)
	if err != nil || id <= 0 {
		return 0, errInvalid
	}
	return id, nil
}

func classIDs(r *http.Request, other string) (int64, int64, error) {
	classroomID, err := routeID(r, "classroomID")
	if err != nil {
		return 0, 0, err
	}
	id, err := routeID(r, other)
	return classroomID, id, err
}

func afterID(r *http.Request) (int64, error) {
	raw := r.URL.Query().Get("after")
	if raw == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 0 {
		return 0, errInvalid
	}
	return id, nil
}

func labelValue(raw string, max int) (string, bool) {
	label := strings.TrimSpace(raw)
	return label, label != "" && utf8.RuneCountInString(label) <= max && strings.IndexFunc(label, unicode.IsControl) == -1
}

type loginBudget struct {
	mu     sync.Mutex
	end    time.Time
	counts map[string]int
}

func (b *loginBudget) allow(peer string, now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !now.Before(b.end) {
		b.end = now.Add(time.Minute)
		b.counts = make(map[string]int)
	}
	count := b.counts[peer]
	if count >= 12 || (count == 0 && len(b.counts) >= 1024) {
		return false
	}
	b.counts[peer] = count + 1
	return true
}

func (a *api) reservePasswordWork() (func(), bool) {
	select {
	case a.hashSlots <- struct{}{}:
		return func() { <-a.hashSlots }, true
	default:
		return nil, false
	}
}

func (a *api) health(w http.ResponseWriter, r *http.Request) error {
	if err := a.store.Ready(r.Context()); err != nil {
		return errBusy
	}
	return reply(w, 200, map[string]string{"status": "ready"}, nil)
}

func (a *api) login(w http.ResponseWriter, r *http.Request) error {
	body, err := decode[struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}](w, r)
	if err != nil {
		return err
	}
	username := usernameValue(body.Username)
	if !usernamePattern.MatchString(username) || !validPassword(body.Password) {
		return errUnauthorized
	}
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		peer = r.RemoteAddr
	}
	if !a.logins.allow(peer, time.Now()) {
		return errRateLimit
	}
	release, ok := a.reservePasswordWork()
	if !ok {
		return errBusy
	}
	defer release()
	login, err := a.store.login(r.Context(), username, body.Password, a.dummy)
	return reply(w, 200, login, err)
}

func (a *api) me(w http.ResponseWriter, _ *http.Request, actor Account) error {
	return reply(w, 200, actor, nil)
}

func (a *api) logout(w http.ResponseWriter, r *http.Request, _ Account) error {
	digest, _ := bearer(r, userPrefix)
	err := a.store.logout(r.Context(), digest)
	if err == nil {
		a.whiteboard.notifyAll()
		a.quizzes.notifyAll()
	}
	if err == nil && a.live != nil {
		a.live.revoke(func(view *liveView) bool { return bytes.Equal(digest, view.teacherDigest) })
	}
	return reply(w, 204, nil, err)
}

func (a *api) accounts(w http.ResponseWriter, r *http.Request, _ Account) error {
	after, err := afterID(r)
	if err != nil {
		return err
	}
	accounts, err := a.store.listAccounts(r.Context(), after)
	return reply(w, 200, accounts, err)
}

func (a *api) createAccount(w http.ResponseWriter, r *http.Request, actor Account) error {
	body, err := decode[struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Role     Role   `json:"role"`
	}](w, r)
	if err != nil {
		return err
	}
	username := usernameValue(body.Username)
	if !usernamePattern.MatchString(username) || !validPassword(body.Password) || !body.Role.valid() {
		return errInvalid
	}
	release, ok := a.reservePasswordWork()
	if !ok {
		return errBusy
	}
	defer release()
	account, err := a.store.createAccount(r.Context(), actor.ID, username, body.Role, hashPassword(body.Password))
	return reply(w, 201, account, err)
}

func (a *api) disableAccount(w http.ResponseWriter, r *http.Request, actor Account) error {
	id, err := routeID(r, "accountID")
	if err != nil {
		return err
	}
	err = a.store.disableAccount(r.Context(), actor.ID, id)
	if err == nil {
		a.whiteboard.notifyAll()
		a.quizzes.notifyAll()
	}
	if err == nil && a.live != nil {
		a.live.revoke(func(view *liveView) bool { return view.student == id || view.teacher.ID == id })
	}
	return reply(w, 204, nil, err)
}

func (a *api) classrooms(w http.ResponseWriter, r *http.Request, actor Account) error {
	after, err := afterID(r)
	if err != nil {
		return err
	}
	classes, err := a.store.listClassrooms(r.Context(), actor.ID, after)
	return reply(w, 200, classes, err)
}

func (a *api) createClassroom(w http.ResponseWriter, r *http.Request, actor Account) error {
	body, err := decode[struct {
		Name string `json:"name"`
	}](w, r)
	if err != nil {
		return err
	}
	name, ok := labelValue(body.Name, 120)
	if !ok {
		return errInvalid
	}
	class, err := a.store.createClassroom(r.Context(), actor.ID, name)
	return reply(w, 201, class, err)
}

func (a *api) addMember(w http.ResponseWriter, r *http.Request, actor Account) error {
	classroomID, id, err := classIDs(r, "accountID")
	if err != nil {
		return err
	}
	return reply(w, 204, nil, a.store.addMember(r.Context(), actor.ID, classroomID, id))
}

func (a *api) removeMember(w http.ResponseWriter, r *http.Request, actor Account) error {
	classroomID, id, err := classIDs(r, "accountID")
	if err != nil {
		return err
	}
	err = a.store.removeMember(r.Context(), actor.ID, classroomID, id)
	if err == nil {
		a.whiteboard.notifyAll()
		a.quizzes.notifyAll()
	}
	if err == nil && a.live != nil {
		a.live.revoke(func(view *liveView) bool {
			return view.classroom == classroomID && (view.student == id || view.teacher.ID == id)
		})
	}
	return reply(w, 204, nil, err)
}

func (a *api) issueEnrollment(w http.ResponseWriter, r *http.Request, actor Account) error {
	classroomID, err := routeID(r, "classroomID")
	if err != nil {
		return err
	}
	body, err := decode[struct {
		StudentID int64 `json:"student_id,string"`
	}](w, r)
	if err != nil {
		return err
	}
	if body.StudentID <= 0 {
		return errInvalid
	}
	value, err := a.store.issueEnrollment(r.Context(), actor.ID, classroomID, body.StudentID)
	return reply(w, 201, value, err)
}

func (a *api) revokeEnrollment(w http.ResponseWriter, r *http.Request, actor Account) error {
	classroomID, id, err := classIDs(r, "accountID")
	if err != nil {
		return err
	}
	return reply(w, 204, nil, a.store.revokeEnrollment(r.Context(), actor.ID, classroomID, id))
}

func (a *api) redeemEnrollment(w http.ResponseWriter, r *http.Request, actor Account) error {
	body, err := decode[struct {
		Code  string `json:"code"`
		Label string `json:"label"`
	}](w, r)
	if err != nil {
		return err
	}
	label, ok := labelValue(body.Label, 80)
	if !ok {
		return errInvalid
	}
	device, err := a.store.registerDevice(r.Context(), actor.ID, body.Code, label)
	return reply(w, 201, device, err)
}

func (a *api) deviceMe(w http.ResponseWriter, r *http.Request) error {
	digest, ok := bearer(r, devicePrefix)
	if !ok {
		return errUnauthorized
	}
	device, err := a.store.authenticateDevice(r.Context(), digest)
	return reply(w, 200, device, err)
}

func (a *api) devices(w http.ResponseWriter, r *http.Request, actor Account) error {
	classroomID, err := routeID(r, "classroomID")
	if err != nil {
		return err
	}
	after, err := afterID(r)
	if err != nil {
		return err
	}
	devices, err := a.store.listDevices(r.Context(), actor.ID, classroomID, after)
	return reply(w, 200, devices, err)
}

func (a *api) revokeDevice(w http.ResponseWriter, r *http.Request, actor Account) error {
	id, err := routeID(r, "deviceID")
	if err != nil {
		return err
	}
	err = a.store.revokeDevice(r.Context(), actor.ID, id)
	if err == nil {
		a.thumbnails.stop(id, nil)
		if a.live != nil {
			a.live.revoke(func(view *liveView) bool { return view.device == id })
		}
	}
	return reply(w, 204, nil, err)
}

func (a *api) activeSession(w http.ResponseWriter, r *http.Request, actor Account) error {
	classroomID, err := routeID(r, "classroomID")
	if err != nil {
		return err
	}
	session, err := a.store.activeSession(r.Context(), actor.ID, classroomID)
	return reply(w, 200, session, err)
}

func (a *api) startSession(w http.ResponseWriter, r *http.Request, actor Account) error {
	classroomID, err := routeID(r, "classroomID")
	if err != nil {
		return err
	}
	session, created, err := a.store.startSession(r.Context(), actor.ID, classroomID)
	if created {
		return reply(w, 201, session, err)
	}
	return reply(w, 200, session, err)
}

func (a *api) endSession(w http.ResponseWriter, r *http.Request, actor Account) error {
	classroomID, id, err := classIDs(r, "sessionID")
	if err != nil {
		return err
	}
	err = a.store.endSession(r.Context(), actor.ID, classroomID, id)
	if err == nil {
		a.thumbnails.end(id)
		if a.live != nil {
			a.live.revoke(func(view *liveView) bool { return view.session == id })
		}
		if a.documents != nil {
			a.documents.notify(id)
		}
		a.whiteboard.notify(id)
		a.quizzes.notify(id)
	}
	return reply(w, 204, nil, err)
}

func (a *api) joinSession(w http.ResponseWriter, r *http.Request, actor Account) error {
	classroomID, id, err := classIDs(r, "sessionID")
	if err != nil {
		return err
	}
	attendance, err := a.store.joinSession(r.Context(), actor.ID, classroomID, id)
	return reply(w, 200, attendance, err)
}
