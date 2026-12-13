package classroom

import (
	"bytes"
	"context"
	"database/sql"
	"net/http"
	"sync"
	"time"
)

const (
	liveViewHeader   = "X-Live-View"
	liveViewPrefix   = "monitoring-"
	liveViewLease    = 15 * time.Second
	liveViewConsent  = 90 * time.Second
	liveViewDuration = 30 * time.Minute
	liveViewLimit    = 64
)

type liveView struct {
	id                                      string
	classroom, session, device, student     int64
	teacher                                 Account
	teacherDigest                           []byte
	teacherUntil, deviceUntil, consentUntil time.Time
	finishBy                                time.Time
	creating, ready, closed                 bool
}

type liveViews struct {
	mu      sync.Mutex
	rooms   map[int64]*liveView
	control *roomControl
}

func (s *liveViews) reserve(view liveView) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rooms == nil {
		s.rooms = make(map[int64]*liveView)
	}
	if len(s.rooms) >= liveViewLimit {
		return errBusy
	}
	if s.rooms[view.session] != nil {
		return errConflict
	}
	for _, previous := range s.rooms {
		if previous.teacher.ID == view.teacher.ID || previous.device == view.device {
			return errConflict
		}
	}
	view.creating = true
	s.rooms[view.session] = &view
	time.AfterFunc(liveViewLease, func() { s.expire(view.session, view.id) })
	return nil
}

func (s *liveViews) finishCreation(view liveView, success bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	current := s.rooms[view.session]
	if current == nil || current.id != view.id {
		return false
	}
	current.creating = false
	if !success || !current.valid(time.Now()) {
		current.closed = true
		go s.remove(view.session, view.id)
		return false
	}
	current.ready = true
	return true
}

func (v *liveView) deadline() time.Time {
	other := v.consentUntil
	if !v.deviceUntil.IsZero() {
		other = v.deviceUntil
	}
	return minTime(v.teacherUntil, minTime(other, v.finishBy))
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func (v *liveView) valid(now time.Time) bool {
	return !v.closed && now.Before(v.deadline())
}

func (s *liveViews) refresh(session int64, id string, teacher, consent bool) (liveView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	view := s.rooms[session]
	now := time.Now()
	if view == nil || view.id != id || !view.ready || !view.valid(now) {
		return liveView{}, errNotFound
	}
	if teacher {
		view.teacherUntil = now.Add(liveViewLease)
	} else if consent == view.deviceUntil.IsZero() {
		view.deviceUntil = now.Add(liveViewLease)
	} else {
		return liveView{}, errConflict
	}
	return *view, nil
}

func (s *liveViews) find(session int64) (liveView, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if view := s.rooms[session]; view != nil && view.ready && view.valid(time.Now()) {
		return *view, true
	}
	return liveView{}, false
}

func (s *liveViews) expire(session int64, id string) {
	s.mu.Lock()
	view := s.rooms[session]
	if view == nil || view.id != id || view.closed {
		s.mu.Unlock()
		return
	}
	if until := time.Until(view.deadline()); until > 0 {
		s.mu.Unlock()
		time.AfterFunc(until, func() { s.expire(session, id) })
		return
	}
	view.closed = true
	creating := view.creating
	s.mu.Unlock()
	if !creating {
		s.remove(session, id)
	}
}

func (s *liveViews) remove(session int64, id string) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	err := s.control.remove(ctx, id)
	cancel()
	if err != nil {
		time.AfterFunc(2*time.Second, func() { s.remove(session, id) })
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if current := s.rooms[session]; current != nil && current.id == id {
		delete(s.rooms, session)
	}
}

func (s *liveViews) revoke(match func(*liveView) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for session, view := range s.rooms {
		if !view.closed && match(view) {
			view.closed = true
			if !view.creating {
				go s.remove(session, view.id)
			}
		}
	}
}

func (s *liveViews) close(view liveView) {
	s.revoke(func(other *liveView) bool { return other.id == view.id })
}

type liveViewResponse struct {
	ID string `json:"id"`
	ConferenceJoin
}

func (a *api) teacherLiveView(w http.ResponseWriter, r *http.Request, teacher Account) error {
	if a.live == nil {
		return errBusy
	}
	if r.ContentLength != 0 {
		return errInvalid
	}
	classroom, session, err := classIDs(r, "sessionID")
	if err != nil {
		return err
	}
	device, err := routeID(r, "deviceID")
	if err != nil {
		return err
	}
	digest, _ := bearer(r, userPrefix)
	ctx := r.Context()
	if r.Method == http.MethodPost {
		return a.startLiveView(w, ctx, classroom, session, device, teacher, digest)
	}
	view, found := a.live.find(session)
	if !found || view.classroom != classroom || view.device != device || view.teacher.ID != teacher.ID ||
		!bytes.Equal(digest, view.teacherDigest) || view.id != r.Header.Get(liveViewHeader) {
		return errNotFound
	}
	if r.Method == http.MethodDelete {
		a.live.close(view)
		return reply(w, http.StatusNoContent, nil, nil)
	}
	if err := a.checkLiveView(ctx, view); err != nil {
		a.live.close(view)
		return err
	}
	_, err = a.live.refresh(session, view.id, true, false)
	return reply(w, http.StatusNoContent, nil, err)
}

func (a *api) startLiveView(w http.ResponseWriter, ctx context.Context, classroom, session, device int64, teacher Account, digest []byte) error {
	id, _ := newCredential(liveViewPrefix)
	now := time.Now()
	view := liveView{id: id, classroom: classroom, session: session, device: device, teacher: teacher, teacherDigest: digest,
		teacherUntil: now.Add(liveViewLease), consentUntil: now.Add(liveViewConsent), finishBy: now.Add(liveViewDuration)}
	err := transact(ctx, a.store.db, func(tx *sql.Tx) error {
		if err := checkMediaSession(ctx, tx, classroom, session, teacher); err != nil {
			return err
		}
		student, err := liveStudent(ctx, tx, classroom, device)
		if err != nil {
			return err
		}
		view.student = student
		return audit(ctx, tx, teacher.ID, "device.live.request", device, classroom)
	})
	if err != nil {
		return err
	}
	if err := a.live.reserve(view); err != nil {
		return err
	}
	if err := a.live.control.requireMissingRoom(ctx, id); err != nil {
		a.live.finishCreation(view, false)
		return err
	}
	if err := a.live.control.create(ctx, id, 2); err != nil {
		a.live.finishCreation(view, false)
		return err
	}
	if err := a.checkLiveView(ctx, view); !a.live.finishCreation(view, err == nil) {
		return errNotFound
	}
	join, err := a.live.control.media.sign("viewer-"+id, videoGrant{Room: id, RoomJoin: true, CanSubscribe: true}, time.Now())
	return reply(w, http.StatusCreated, liveViewResponse{id, join}, err)
}

func liveStudent(ctx context.Context, db rowQueryer, classroom, device int64) (int64, error) {
	var student int64
	err := db.QueryRowContext(ctx, `SELECT d.student_id FROM devices d
		JOIN accounts a ON a.id = d.student_id AND a.role = 'student' AND a.disabled_at IS NULL
		JOIN classroom_members m ON m.classroom_id = d.classroom_id AND m.account_id = a.id
		WHERE d.id = ? AND d.classroom_id = ? AND d.revoked_at IS NULL AND d.expires_at > CURRENT_TIMESTAMP(6)`, device, classroom).Scan(&student)
	return student, mapNoRows(err, errNotFound)
}

func (a *api) checkLiveView(ctx context.Context, view liveView) error {
	if _, err := a.store.authenticate(ctx, view.teacherDigest); err != nil {
		return err
	}
	if err := checkMediaSession(ctx, a.store.db, view.classroom, view.session, view.teacher); err != nil {
		return err
	}
	_, err := liveStudent(ctx, a.store.db, view.classroom, view.device)
	return err
}

func (a *api) deviceLiveView(w http.ResponseWriter, r *http.Request) error {
	if a.live == nil {
		return errBusy
	}
	digest, ok := bearer(r, devicePrefix)
	if !ok {
		return errUnauthorized
	}
	if r.ContentLength != 0 {
		return errInvalid
	}
	ctx := r.Context()
	device, err := a.store.authenticateDevice(ctx, digest)
	if err != nil {
		return err
	}
	var session int64
	err = a.store.db.QueryRowContext(ctx, `SELECT id FROM classroom_sessions WHERE active_classroom_id = ?`, device.ClassroomID).Scan(&session)
	if err != nil {
		return mapNoRows(err, errNotFound)
	}
	view, found := a.live.find(session)
	if !found || view.device != device.ID {
		if r.Method == http.MethodGet {
			return reply(w, http.StatusNoContent, nil, nil)
		}
		return errNotFound
	}
	if r.Method != http.MethodGet && view.id != r.Header.Get(liveViewHeader) {
		return errNotFound
	}
	if r.Method == http.MethodDelete {
		a.live.close(view)
		return reply(w, http.StatusNoContent, nil, nil)
	}
	if err := a.checkLiveView(ctx, view); err != nil {
		a.live.close(view)
		return err
	}
	if r.Method == http.MethodGet {
		return reply(w, http.StatusOK, struct {
			ID string `json:"id"`
		}{view.id}, nil)
	}
	if _, err := a.live.refresh(session, view.id, false, r.Method == http.MethodPost); err != nil {
		return err
	}
	if r.Method == http.MethodPut {
		return reply(w, http.StatusNoContent, nil, nil)
	}
	err = transact(ctx, a.store.db, func(tx *sql.Tx) error {
		return audit(ctx, tx, device.StudentID, "device.live.consent", device.ID, device.ClassroomID)
	})
	if err != nil {
		a.live.close(view)
		return err
	}
	join, err := a.live.control.media.sign("publisher-"+view.id, videoGrant{Room: view.id, RoomJoin: true,
		CanPublish: true, CanPublishSources: []string{"screen_share"}}, time.Now())
	return reply(w, http.StatusOK, liveViewResponse{view.id, join}, err)
}
