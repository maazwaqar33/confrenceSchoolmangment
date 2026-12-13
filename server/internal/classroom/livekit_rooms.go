package classroom

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type roomControl struct {
	origin string
	client *http.Client
	media  *Conference
}

// EnableRoomControl opts in to server-created rooms on a private, same-host SFU.
func (c *Conference) EnableRoomControl(ctx context.Context, address string) error {
	if address == "" {
		return nil
	}
	if c == nil {
		return errors.New("LiveKit room control requires the media origin and credentials")
	}
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "http" || u.Port() == "" || !net.ParseIP(u.Hostname()).IsLoopback() ||
		u.User != nil || (u.Path != "" && u.Path != "/") || u.ForceQuery || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("CLASSROOM_LIVEKIT_CONTROL_URL must be an HTTP loopback IP origin with a port")
	}
	control := &roomControl{
		origin: "http://" + u.Host,
		client: &http.Client{
			Timeout:       2 * time.Second,
			Transport:     &http.Transport{MaxIdleConnsPerHost: 4, MaxConnsPerHost: 8, IdleConnTimeout: 30 * time.Second},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		media: c,
	}
	name, _ := newCredential("probe-")
	if err := control.requireMissingRoom(ctx, name); err != nil {
		control.client.CloseIdleConnections()
		return errors.New("LiveKit must deny joins to missing rooms before room control is enabled")
	}
	if err := control.removeAbandonedViews(ctx); err != nil {
		control.client.CloseIdleConnections()
		return errors.New("could not remove abandoned LiveKit monitoring rooms")
	}
	c.control = control
	return nil
}

func (c *Conference) ensureRoom(ctx context.Context, classID, sessionID int64, purpose string) error {
	if c.control == nil {
		return nil
	}
	return c.control.create(ctx, c.roomName(classID, sessionID, purpose), 0)
}

func (s *roomControl) requireMissingRoom(ctx context.Context, room string) error {
	join, err := s.media.sign("classroom-room-policy-check", videoGrant{Room: room, RoomJoin: true}, time.Now())
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.origin+"/rtc/validate", nil)
	if err != nil {
		return errBusy
	}
	req.Header.Set("Authorization", "Bearer "+join.Token)
	resp, err := s.client.Do(req)
	if err != nil {
		return errBusy
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1024))
	if err != nil || resp.StatusCode != http.StatusNotFound || !strings.Contains(string(body), "requested room does not exist") {
		return errBusy
	}
	return nil
}

func (s *roomControl) create(ctx context.Context, room string, participants int) error {
	return s.call(ctx, "CreateRoom", struct {
		Name             string `json:"name"`
		EmptyTimeout     int    `json:"empty_timeout"`
		DepartureTimeout int    `json:"departure_timeout"`
		MaxParticipants  int    `json:"max_participants,omitempty"`
	}{room, 120, 15, participants}, nil, false)
}

func (s *roomControl) remove(ctx context.Context, room string) error {
	return s.call(ctx, "DeleteRoom", map[string]string{"room": room}, nil, true)
}

func (s *roomControl) removeAbandonedViews(ctx context.Context) error {
	var list struct{ Rooms []struct{ Name string } }
	if err := s.call(ctx, "ListRooms", struct{}{}, &list, false); err != nil {
		return err
	}
	for _, room := range list.Rooms {
		if strings.HasPrefix(room.Name, liveViewPrefix) {
			if err := s.remove(ctx, room.Name); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *roomControl) call(ctx context.Context, method string, input, output any, missingOK bool) error {
	grant := map[string]bool{"roomCreate": true}
	if method == "ListRooms" {
		grant = map[string]bool{"roomList": true}
	}
	credential, err := s.media.sign("classroom-room-control", grant, time.Now())
	if err != nil {
		return err
	}
	body, err := json.Marshal(input)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.origin+"/twirp/livekit.RoomService/"+method, bytes.NewReader(body))
	if err != nil {
		return errBusy
	}
	req.Header.Set("Authorization", "Bearer "+credential.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return errBusy
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		if missingOK && resp.StatusCode == http.StatusNotFound {
			var failure struct{ Code string }
			if json.NewDecoder(io.LimitReader(resp.Body, 1024)).Decode(&failure) == nil && failure.Code == "not_found" {
				return nil
			}
		}
		return errBusy
	}
	if output != nil {
		if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(output); err != nil {
			return errBusy
		}
	} else if _, err := io.Copy(io.Discard, io.LimitReader(resp.Body, 16*1024)); err != nil {
		return errBusy
	}
	return nil
}
