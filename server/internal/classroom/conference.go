package classroom

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const conferenceTokenLifetime = time.Minute

type Conference struct {
	url           string
	key           string
	secret        []byte
	projectionLab bool
	control       *roomControl
}

type ConferenceJoin struct {
	ServerURL string    `json:"server_url"`
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

func OpenConference(address, credentialsFile string, projectionLab bool) (*Conference, error) {
	if address == "" && credentialsFile == "" && !projectionLab {
		return nil, nil
	}
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "wss" || u.Hostname() == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.ForceQuery || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("CLASSROOM_LIVEKIT_URL must be a WSS origin")
	}
	file, err := os.Open(credentialsFile)
	if err != nil {
		return nil, errors.New("CLASSROOM_LIVEKIT_CREDENTIALS_FILE must be readable")
	}
	defer file.Close()
	const maxCredentialsSize = 4096
	data, err := io.ReadAll(io.LimitReader(file, maxCredentialsSize+1))
	var credentials struct {
		Key    string `json:"key"`
		Secret string `json:"secret"`
	}
	if err != nil || len(data) > maxCredentialsSize || json.Unmarshal(data, &credentials) != nil ||
		credentials.Key == "" || len(credentials.Secret) < 32 ||
		strings.TrimSpace(credentials.Key) != credentials.Key || strings.TrimSpace(credentials.Secret) != credentials.Secret {
		return nil, errors.New("invalid LiveKit credentials file")
	}
	return &Conference{url: u.Scheme + "://" + u.Host, key: credentials.Key, secret: []byte(credentials.Secret), projectionLab: projectionLab}, nil
}

type videoGrant struct {
	Room              string   `json:"room"`
	RoomJoin          bool     `json:"roomJoin"`
	CanSubscribe      bool     `json:"canSubscribe"`
	CanPublish        bool     `json:"canPublish"`
	CanPublishData    bool     `json:"canPublishData"`
	CanPublishSources []string `json:"canPublishSources,omitempty"`
}

func (c *Conference) issue(classroomID, sessionID, accountID int64, purpose string, grant videoGrant, now time.Time) (ConferenceJoin, error) {
	grant.Room = c.roomName(classroomID, sessionID, purpose)
	grant.RoomJoin = true
	identity := c.identifier(fmt.Sprintf("classroom-%s-participant-v1:%d:%d:%d", purpose, classroomID, sessionID, accountID))
	return c.sign(identity, grant, now)
}

func (c *Conference) roomName(classroomID, sessionID int64, purpose string) string {
	return c.identifier(fmt.Sprintf("classroom-%s-room-v1:%d:%d", purpose, classroomID, sessionID))
}

func (c *Conference) sign(identity string, grant any, now time.Time) (ConferenceJoin, error) {
	expires := now.UTC().Truncate(time.Second).Add(conferenceTokenLifetime)

	// LiveKit treats omitted publish and data permissions as allowed.
	claims := struct {
		Issuer    string `json:"iss"`
		Subject   string `json:"sub"`
		NotBefore int64  `json:"nbf"`
		Expires   int64  `json:"exp"`
		Video     any    `json:"video"`
	}{
		Issuer: c.key, Subject: identity, NotBefore: now.Add(-5 * time.Second).Unix(), Expires: expires.Unix(), Video: grant,
	}

	body, err := json.Marshal(claims)
	if err != nil {
		return ConferenceJoin{}, err
	}
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payload := header + "." + base64.RawURLEncoding.EncodeToString(body)
	token := payload + "." + base64.RawURLEncoding.EncodeToString(c.mac(payload))
	return ConferenceJoin{ServerURL: c.url, Token: token, ExpiresAt: expires}, nil
}

func (c *Conference) mac(message string) []byte {
	mac := hmac.New(sha256.New, c.secret)
	_, _ = io.WriteString(mac, message)
	return mac.Sum(nil)
}

func (c *Conference) identifier(message string) string {
	return hex.EncodeToString(c.mac(message)[:16])
}

type rowQueryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func checkMediaSession(ctx context.Context, db rowQueryer, classroomID, sessionID int64, actor Account) error {
	var id int64
	err := db.QueryRowContext(ctx, `SELECT s.id FROM classroom_sessions s
		JOIN classroom_members m ON m.classroom_id = s.classroom_id
		JOIN accounts a ON a.id = m.account_id
		WHERE s.id = ? AND s.active_classroom_id = ? AND a.id = ?
			AND a.role = ? AND a.disabled_at IS NULL`, sessionID, classroomID, actor.ID, actor.Role).Scan(&id)
	return mapNoRows(err, errNotFound)
}

func (a *api) conferenceJoin(w http.ResponseWriter, r *http.Request, actor Account) error {
	if actor.Role != Teacher && actor.Role != Student {
		return errForbidden
	}
	classroomID, sessionID, err := classIDs(r, "sessionID")
	if err != nil {
		return err
	}
	if err := checkMediaSession(r.Context(), a.store.db, classroomID, sessionID, actor); err != nil {
		return err
	}
	if a.conference == nil {
		return errBusy
	}
	if err := a.conference.ensureRoom(r.Context(), classroomID, sessionID, "conference"); err != nil {
		return err
	}
	grant := videoGrant{CanSubscribe: true, CanPublish: true, CanPublishSources: []string{"camera", "microphone"}}
	join, err := a.conference.issue(classroomID, sessionID, actor.ID, "conference", grant, time.Now())
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, join, nil)
}

func (a *api) projectionJoin(w http.ResponseWriter, r *http.Request, actor Account) error {
	if actor.Role != Teacher && actor.Role != Display {
		return errForbidden
	}
	classroomID, sessionID, err := classIDs(r, "sessionID")
	if err != nil {
		return err
	}
	if a.conference == nil || !a.conference.projectionLab {
		return errBusy
	}
	var grant videoGrant
	switch actor.Role {
	case Teacher:
		grant.CanPublish = true
		grant.CanPublishSources = []string{"screen_share"}
	case Display:
		grant.CanSubscribe = true
	}
	ctx := r.Context()
	var join ConferenceJoin
	err = transact(ctx, a.store.db, func(tx *sql.Tx) error {
		if err := lockClass(ctx, tx, classroomID); err != nil {
			return err
		}
		if err := checkMediaSession(ctx, tx, classroomID, sessionID, actor); err != nil {
			return err
		}
		if err := audit(ctx, tx, actor.ID, "projection.access", sessionID, classroomID); err != nil {
			return err
		}
		var err error
		join, err = a.conference.issue(classroomID, sessionID, actor.ID, "projection", grant, time.Now())
		return err
	})
	if err == nil {
		err = a.conference.ensureRoom(ctx, classroomID, sessionID, "projection")
	}
	return reply(w, http.StatusOK, join, err)
}
