package classroom

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

type documentSession struct {
	classroomID int64
	sessionID   int64
}

type DocumentPage struct {
	DocumentID int64 `json:"document_id,string,omitempty"`
	Page       int   `json:"page,omitempty"`
	Revision   int64 `json:"revision,string"`
}

func readDocumentPage(ctx context.Context, db rowQueryer, sessionID int64) (DocumentPage, error) {
	var page DocumentPage
	err := db.QueryRowContext(ctx, `SELECT document_id, page, revision FROM document_presentations WHERE session_id = ?`,
		sessionID).Scan(&page.DocumentID, &page.Page, &page.Revision)
	return page, mapNoRows(err, nil)
}

func (a *api) documentSession(r *http.Request, actor Account) (documentSession, error) {
	if actor.Role != Teacher && actor.Role != Student {
		return documentSession{}, errForbidden
	}
	if a.documents == nil {
		return documentSession{}, errBusy
	}
	classroomID, sessionID, err := classIDs(r, "sessionID")
	return documentSession{classroomID, sessionID}, err
}

func (a *api) documentPage(w http.ResponseWriter, r *http.Request, actor Account) error {
	session, err := a.documentSession(r, actor)
	if err != nil {
		return err
	}
	if err := checkMediaSession(r.Context(), a.store.db, session.classroomID, session.sessionID, actor); err != nil {
		return err
	}
	page, err := readDocumentPage(r.Context(), a.store.db, session.sessionID)
	return reply(w, http.StatusOK, page, err)
}

func (a *api) updateDocumentPage(w http.ResponseWriter, r *http.Request, actor Account) error {
	session, err := a.documentSession(r, actor)
	if err != nil {
		return err
	}
	body, err := decode[struct {
		DocumentID int64 `json:"document_id,string"`
		Page       int   `json:"page"`
	}](w, r)
	if err != nil {
		return err
	}
	if body.DocumentID < 1 || body.Page < 1 || body.Page > 10000 {
		return errInvalid
	}
	var result DocumentPage
	changed := false
	ctx := r.Context()
	err = transact(ctx, a.store.db, func(tx *sql.Tx) error {
		if err := lockClass(ctx, tx, session.classroomID); err != nil {
			return err
		}
		if err := checkMediaSession(ctx, tx, session.classroomID, session.sessionID, actor); err != nil {
			return err
		}
		var id int64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM document_versions WHERE id = ? AND classroom_id = ?`,
			body.DocumentID, session.classroomID).Scan(&id); err != nil {
			return mapNoRows(err, errNotFound)
		}
		previous, err := readDocumentPage(ctx, tx, session.sessionID)
		if err != nil {
			return err
		}
		if previous.DocumentID == id && previous.Page == body.Page {
			result = previous
			return nil
		}
		result = DocumentPage{DocumentID: id, Page: body.Page, Revision: previous.Revision + 1}
		if _, err := tx.ExecContext(ctx, `INSERT INTO document_presentations (session_id, document_id, page, revision)
			VALUES (?, ?, ?, ?) AS incoming ON DUPLICATE KEY UPDATE
			document_id = incoming.document_id, page = incoming.page, revision = incoming.revision`,
			session.sessionID, result.DocumentID, result.Page, result.Revision); err != nil {
			return err
		}
		changed = true
		return audit(ctx, tx, actor.ID, "document.page", id, session.classroomID)
	})
	if err == nil && changed {
		a.documents.notify(session)
	}
	return reply(w, http.StatusOK, result, err)
}

func (d *Documents) follow(session documentSession) (chan struct{}, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.followerCount >= 128 || len(d.followers[session]) >= 64 {
		return nil, false
	}
	if d.followers[session] == nil {
		d.followers[session] = make(map[chan struct{}]struct{})
	}
	updates := make(chan struct{}, 1)
	d.followers[session][updates] = struct{}{}
	d.followerCount++
	return updates, true
}

func (d *Documents) unfollow(session documentSession, updates chan struct{}) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.followers[session], updates)
	if len(d.followers[session]) == 0 {
		delete(d.followers, session)
	}
	d.followerCount--
}

func (d *Documents) notify(session documentSession) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for updates := range d.followers[session] {
		select {
		case updates <- struct{}{}:
		default:
		}
	}
}

func (a *api) documentPageEvents(w http.ResponseWriter, r *http.Request, actor Account) error {
	session, err := a.documentSession(r, actor)
	if err != nil {
		return err
	}
	if err := checkMediaSession(r.Context(), a.store.db, session.classroomID, session.sessionID, actor); err != nil {
		return err
	}
	updates, ok := a.documents.follow(session)
	if !ok {
		return errBusy
	}
	defer a.documents.unfollow(session, updates)
	socket, err := websocket.Accept(w, r, nil)
	if err != nil {
		return nil // Accept owns the handshake response.
	}
	defer socket.CloseNow()
	socket.SetReadLimit(512)
	lifetime, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 15*time.Minute)
	defer cancel()
	ctx := socket.CloseRead(lifetime)
	digest, _ := bearer(r, userPrefix)
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()

	last := int64(-1)
	for {
		op, end := context.WithTimeout(ctx, 5*time.Second)
		_, tokenErr := a.store.authenticate(op, digest)
		err := checkMediaSession(op, a.store.db, session.classroomID, session.sessionID, actor)
		if tokenErr != nil || err != nil {
			end()
			if errors.Is(tokenErr, errUnauthorized) || errors.Is(err, errNotFound) {
				_ = socket.Close(websocket.StatusPolicyViolation, "classroom access ended")
			}
			return nil
		}
		page, err := readDocumentPage(op, a.store.db, session.sessionID)
		if err == nil && page.Revision != last {
			err = wsjson.Write(op, socket, page)
			last = page.Revision
		}
		end()
		if err != nil {
			return nil
		}
		select {
		case <-updates:
		case <-tick.C:
			ping, stop := context.WithTimeout(ctx, 5*time.Second)
			err := socket.Ping(ping)
			stop()
			if err != nil {
				return nil
			}
		case <-a.documents.done:
			return nil
		case <-ctx.Done():
			return nil
		}
	}
}
