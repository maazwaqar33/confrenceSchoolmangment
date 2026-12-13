package classroom

import (
	"crypto/hmac"
	"crypto/sha256"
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
	url    string
	key    string
	secret []byte
}

type ConferenceJoin struct {
	ServerURL string    `json:"server_url"`
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

func OpenConference(address, credentialsFile string) (*Conference, error) {
	if address == "" && credentialsFile == "" {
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
	return &Conference{url: u.Scheme + "://" + u.Host, key: credentials.Key, secret: []byte(credentials.Secret)}, nil
}

func (c *Conference) issue(classroomID, sessionID, accountID int64, now time.Time) (ConferenceJoin, error) {
	room := c.identifier(fmt.Sprintf("classroom-conference-room-v1:%d:%d", classroomID, sessionID))
	identity := c.identifier(fmt.Sprintf("classroom-conference-participant-v1:%d:%d:%d", classroomID, sessionID, accountID))
	expires := now.UTC().Truncate(time.Second).Add(conferenceTokenLifetime)

	// LiveKit treats omitted publish and data permissions as allowed.
	claims := struct {
		Issuer    string `json:"iss"`
		Subject   string `json:"sub"`
		NotBefore int64  `json:"nbf"`
		Expires   int64  `json:"exp"`
		Video     struct {
			Room              string   `json:"room"`
			RoomJoin          bool     `json:"roomJoin"`
			CanSubscribe      bool     `json:"canSubscribe"`
			CanPublish        bool     `json:"canPublish"`
			CanPublishData    bool     `json:"canPublishData"`
			CanPublishSources []string `json:"canPublishSources"`
		} `json:"video"`
	}{
		Issuer: c.key, Subject: identity, NotBefore: now.Add(-5 * time.Second).Unix(), Expires: expires.Unix(),
	}
	claims.Video.Room = room
	claims.Video.RoomJoin = true
	claims.Video.CanSubscribe = true
	claims.Video.CanPublish = true
	claims.Video.CanPublishSources = []string{"camera", "microphone"}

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

func (a *api) conferenceJoin(w http.ResponseWriter, r *http.Request, actor Account) error {
	if actor.Role != Teacher && actor.Role != Student {
		return errForbidden
	}
	classroomID, sessionID, err := classIDs(r, "sessionID")
	if err != nil {
		return err
	}
	var id int64
	err = a.store.db.QueryRowContext(r.Context(), `SELECT s.id FROM classroom_sessions s
		JOIN classroom_members m ON m.classroom_id = s.classroom_id
		JOIN accounts a ON a.id = m.account_id
		WHERE s.id = ? AND s.active_classroom_id = ? AND a.id = ?
			AND a.role IN ('teacher', 'student') AND a.disabled_at IS NULL`, sessionID, classroomID, actor.ID).Scan(&id)
	if err != nil {
		return mapNoRows(err, errNotFound)
	}
	if a.conference == nil {
		return errBusy
	}
	join, err := a.conference.issue(classroomID, sessionID, actor.ID, time.Now())
	if err != nil {
		return err
	}
	return reply(w, http.StatusOK, join, nil)
}
