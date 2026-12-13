package classroom

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestConferenceCredentials(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials.json")
	contents := `{"key":"unit-test","secret":"` + strings.Repeat("s", 32) + `"}`
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	if media, err := OpenConference("", ""); media != nil || err != nil {
		t.Fatal("expected conference to be disabled when unset")
	}
	for _, url := range []string{"", "ws://example.test", "wss://user@example.test", "wss://example.test/rtc", "wss://example.test/?token=x"} {
		if _, err := OpenConference(url, path); err == nil {
			t.Fatal("accepted invalid conference origin")
		}
	}
	if _, err := OpenConference("wss://example.test", ""); err == nil {
		t.Fatal("accepted conference URL without a credential file")
	}
	if _, err := OpenConference("wss://example.test:8443/", path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"key":"unit-test","secret":"short"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenConference("wss://example.test", path); err == nil {
		t.Fatal("accepted short signing secret")
	}
}

func TestConferenceGrant(t *testing.T) {
	media := &Conference{url: "wss://example.test:8443", key: "test", secret: make([]byte, 32)}
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	type claims struct {
		Issuer    string `json:"iss"`
		Subject   string `json:"sub"`
		NotBefore int64  `json:"nbf"`
		Expiry    int64  `json:"exp"`
		Video     struct {
			Room              string   `json:"room"`
			RoomJoin          bool     `json:"roomJoin"`
			CanSubscribe      bool     `json:"canSubscribe"`
			CanPublish        bool     `json:"canPublish"`
			CanPublishData    *bool    `json:"canPublishData"`
			CanPublishSources []string `json:"canPublishSources"`
			RoomAdmin         bool     `json:"roomAdmin"`
			RoomRecord        bool     `json:"roomRecord"`
		} `json:"video"`
	}
	issue := func(sessionID, accountID int64) claims {
		t.Helper()
		join, err := media.issue(1, sessionID, accountID, now)
		if err != nil {
			t.Fatal(err)
		}
		if join.ServerURL != media.url || !join.ExpiresAt.Equal(now.Add(time.Minute)) {
			t.Fatal("unexpected conference URL or expiry")
		}
		header, rest, ok := strings.Cut(join.Token, ".")
		body, signature, hasSignature := strings.Cut(rest, ".")
		decodedHeader, err := base64.RawURLEncoding.DecodeString(header)
		if err != nil || !ok || !hasSignature || string(decodedHeader) != `{"alg":"HS256","typ":"JWT"}` || signature == "" {
			t.Fatal("expected compact HS256 token")
		}
		decoded, err := base64.RawURLEncoding.DecodeString(body)
		if err != nil {
			t.Fatal("cannot decode conference claims")
		}
		var result claims
		if json.Unmarshal(decoded, &result) != nil {
			t.Fatal("cannot read conference claims")
		}
		return result
	}
	first, second, later := issue(10, 20), issue(10, 21), issue(11, 20)
	if first.Issuer != media.key || first.Expiry != now.Add(time.Minute).Unix() || first.NotBefore != now.Add(-5*time.Second).Unix() {
		t.Fatal("unexpected issuer or validity window")
	}
	video := first.Video
	if video.Room == "" || !video.RoomJoin || !video.CanSubscribe || !video.CanPublish ||
		video.CanPublishData == nil || *video.CanPublishData || video.RoomAdmin || video.RoomRecord ||
		!slices.Equal(video.CanPublishSources, []string{"camera", "microphone"}) {
		t.Fatal("grant exceeds or omits conference permissions")
	}
	if first.Subject == "" || second.Subject == first.Subject || later.Subject == first.Subject ||
		second.Video.Room != video.Room || later.Video.Room == video.Room || issue(10, 20).Subject != first.Subject {
		t.Fatal("room or participant scope is inconsistent")
	}
}

func BenchmarkConferenceToken(b *testing.B) {
	media := &Conference{url: "wss://example.test:8443", key: "test", secret: make([]byte, 32)}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := media.issue(1, 2, 3, time.Now()); err != nil {
			b.Fatal(err)
		}
	}
}
