package classroom

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func testRoomService(t *testing.T, optionalAutoCreate bool) *httptest.Server {
	t.Helper()
	var mu sync.Mutex
	rooms := make(map[string]bool)
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/rtc/validate":
			if optionalAutoCreate {
				w.WriteHeader(http.StatusOK)
			} else {
				http.Error(w, "requested room does not exist", http.StatusNotFound)
			}
		case "/twirp/livekit.RoomService/CreateRoom":
			var input struct{ Name string }
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input.Name == "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			rooms[input.Name] = true
			w.WriteHeader(http.StatusOK)
		case "/twirp/livekit.RoomService/DeleteRoom":
			var input struct{ Room string }
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input.Room == "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			delete(rooms, input.Room)
			w.WriteHeader(http.StatusOK)
		case "/twirp/livekit.RoomService/ListRooms":
			var result struct{ Rooms []struct{ Name string } }
			for name := range rooms {
				result.Rooms = append(result.Rooms, struct{ Name string }{name})
			}
			_ = json.NewEncoder(w).Encode(result)
		default:
			if rooms[strings.TrimPrefix(r.URL.Path, "/test/")] {
				w.WriteHeader(http.StatusOK)
			} else {
				w.WriteHeader(http.StatusNotFound)
			}
		}
	}))
}

func TestLiveViewRequiresExplicitRooms(t *testing.T) {
	server := testRoomService(t, true)
	defer server.Close()
	media := &Conference{key: "integration", secret: make([]byte, 32)}
	if err := media.EnableRoomControl(t.Context(), server.URL); err == nil || media.control != nil {
		t.Fatal("room control was enabled with automatic room creation")
	}
	if err := media.EnableRoomControl(t.Context(), "http://192.0.2.10:7880"); err == nil {
		t.Fatal("external SFU administration was allowed over HTTP")
	}
}

func TestRoomControlClearsOnlyAbandonedMonitoringRooms(t *testing.T) {
	server := testRoomService(t, false)
	defer server.Close()
	media := &Conference{key: "integration", secret: make([]byte, 32)}
	if err := media.EnableRoomControl(t.Context(), server.URL); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"monitoring-abandoned-test", "conference-class"} {
		if err := media.control.create(t.Context(), name, 0); err != nil {
			t.Fatal(err)
		}
	}
	if err := media.EnableRoomControl(t.Context(), server.URL); err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		name string
		want int
	}{{"monitoring-abandoned-test", http.StatusNotFound}, {"conference-class", http.StatusOK}} {
		req, err := http.NewRequestWithContext(t.Context(), "GET", server.URL+"/test/"+check.name, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer integration-fixture")
		resp, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != check.want {
			t.Fatalf("%s returned %d, want %d", check.name, resp.StatusCode, check.want)
		}
	}
}

func TestLiveViewConsentAndExpiry(t *testing.T) {
	server := testRoomService(t, false)
	defer server.Close()
	media := &Conference{key: "integration", secret: make([]byte, 32)}
	if err := media.EnableRoomControl(t.Context(), server.URL); err != nil {
		t.Fatal(err)
	}
	s := liveViews{control: media.control}
	view := liveView{id: "test-room", session: 2, device: 3, teacher: Account{ID: 1},
		teacherUntil: time.Now().Add(time.Minute), consentUntil: time.Now().Add(time.Minute), finishBy: time.Now().Add(time.Minute)}
	if err := s.reserve(view); err != nil {
		t.Fatal(err)
	}
	if err := s.reserve(view); !errors.Is(err, errConflict) {
		t.Fatal("another selected view was authorized in the same session")
	}
	if !s.finishCreation(view, true) {
		t.Fatal("new view was not activated")
	}
	if _, err := s.refresh(view.session, view.id, false, false); !errors.Is(err, errConflict) {
		t.Fatal("the publishing lease was renewed before consent")
	}
	if _, err := s.refresh(view.session, view.id, false, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.refresh(view.session, view.id, false, true); !errors.Is(err, errConflict) {
		t.Fatal("the publishing consent was replayed")
	}
	if _, err := s.refresh(view.session, "stale-request", false, false); !errors.Is(err, errNotFound) {
		t.Fatal("a different request renewed this view")
	}
	s.mu.Lock()
	s.rooms[view.session].teacherUntil = time.Now().Add(-time.Second)
	s.mu.Unlock()
	if _, ok := s.find(view.session); ok {
		t.Fatal("an expired teacher still had an active viewing lease")
	}
	s.expire(view.session, view.id)
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.rooms) != 0 {
		t.Fatal("expiry did not release the room slot")
	}
}

func testLiveViewEndpoints(t *testing.T, api testAPI, media *httptest.Server, classroom, session, device int64,
	teacher, outsider, student, enrolled, admin string) {
	t.Helper()
	path := fmt.Sprintf("/api/v1/classrooms/%d/sessions/%d/live-view/%d", classroom, session, device)
	const devicePath = "/api/v1/device/live-view"
	request := func(method, path, token, id string, want int, out any) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, api.base+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		if id != "" {
			req.Header.Set(liveViewHeader, id)
		}
		resp, err := api.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("%s %s returned %d, want %d", method, path, resp.StatusCode, want)
		}
		if out != nil {
			if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
				t.Fatal(err)
			}
		}
	}
	grant := func(value liveViewResponse) videoGrant {
		t.Helper()
		parts := strings.Split(value.Token, ".")
		if len(parts) != 3 {
			t.Fatal("invalid LiveKit credential")
		}
		data, err := base64.RawURLEncoding.DecodeString(parts[1])
		var claims struct{ Video videoGrant }
		if err != nil || json.Unmarshal(data, &claims) != nil || claims.Video.Room != value.ID || !claims.Video.RoomJoin {
			t.Fatal("credential is not bound to the selected room")
		}
		return claims.Video
	}
	request("POST", path, outsider, "", 404, nil)
	request("POST", path, student, "", 403, nil)
	request("GET", devicePath, enrolled, "", 204, nil)
	var subscriber liveViewResponse
	request("POST", path, teacher, "", 201, &subscriber)
	read := grant(subscriber)
	if !read.CanSubscribe || read.CanPublish || read.CanPublishData {
		t.Fatal("teacher credential grants more than subscription")
	}
	request("PUT", devicePath, enrolled, subscriber.ID, 409, nil)
	var offer struct{ ID string }
	request("GET", devicePath, enrolled, "", 200, &offer)
	if offer.ID != subscriber.ID {
		t.Fatal("enrolled device did not get the selected request")
	}
	var publisher liveViewResponse
	request("POST", devicePath, enrolled, offer.ID, 200, &publisher)
	write := grant(publisher)
	if write.CanSubscribe || !write.CanPublish || write.CanPublishData || strings.Join(write.CanPublishSources, ",") != "screen_share" {
		t.Fatal("device credential grants more than screen publication")
	}
	request("POST", devicePath, enrolled, offer.ID, 409, nil)
	request("PUT", path, teacher, offer.ID, 204, nil)
	request("PUT", devicePath, enrolled, offer.ID, 204, nil)
	request("DELETE", fmt.Sprintf("/api/v1/devices/%d", device), admin, "", 204, nil)
	request("PUT", devicePath, enrolled, offer.ID, 401, nil)
	request("PUT", path, teacher, offer.ID, 404, nil)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		req, err := http.NewRequestWithContext(context.Background(), "GET", media.URL+"/test/"+offer.ID, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer integration-fixture")
		resp, err := media.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode == 404 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("revoking the enrollment left the SFU room active")
}
