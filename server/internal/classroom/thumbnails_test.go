package classroom

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"testing"
	"time"
)

func TestThumbnailLease(t *testing.T) {
	var store thumbnails
	const device, session = 1, 10
	first, err := store.start(device, session)
	if err != nil {
		t.Fatal(err)
	}
	digest, _ := hashCredential(first, thumbnailPrefix)
	frame := []byte{1}
	if err := store.update(device, session, digest, frame); err != nil {
		t.Fatal(err)
	}
	if err := store.update(device, session, digest, []byte{2}); err != nil || !bytes.Equal(store.get(device, session), frame) {
		t.Fatal("a rapid retry replaced the current preview")
	}
	second, err := store.start(device, session)
	if err != nil {
		t.Fatal(err)
	}
	store.stop(device, digest)
	if err := store.update(device, session, digest, frame); !errors.Is(err, errConflict) {
		t.Fatal("an older lease can still upload")
	}
	current, _ := hashCredential(second, thumbnailPrefix)
	if err := store.update(device, session+1, current, frame); !errors.Is(err, errConflict) {
		t.Fatal("a lease was accepted in a replacement class session")
	}
	if err := store.update(device, session, current, frame); err != nil {
		t.Fatal(err)
	}
	store.mu.Lock()
	store.leases[device].expires = time.Now().Add(-time.Second)
	store.mu.Unlock()
	if store.get(device, session) != nil || !errors.Is(store.update(device, session, current, frame), errConflict) {
		t.Fatal("an expired preview can still be downloaded or renewed")
	}
	store.end(session)
	if len(store.leases) != 0 {
		t.Fatal("ending a session did not release its thumbnail")
	}
}

func testThumbnailEndpoints(t *testing.T, client testAPI, path, teacher, student, stranger, device string) {
	t.Helper()
	const endpoint = "/api/v1/device/thumbnail"
	request := func(method, route, token, lease, format string, body []byte, status int, out any) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, client.base+route, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		if lease != "" {
			req.Header.Set(thumbnailHeader, lease)
		}
		if format != "" {
			req.Header.Set("Content-Type", format)
		}
		resp, err := client.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != status || resp.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s returned %d, want %d and no-store", method, route, resp.StatusCode, status)
		}
		if out != nil {
			if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
				t.Fatal(err)
			}
		} else if _, err := io.Copy(io.Discard, resp.Body); err != nil {
			t.Fatal(err)
		}
	}
	var frame bytes.Buffer
	if err := jpeg.Encode(&frame, image.NewRGBA(image.Rect(0, 0, 320, 180)), nil); err != nil {
		t.Fatal(err)
	}
	var start struct{ Lease string }
	request("POST", endpoint, student, "", "", nil, 401, nil)
	request("POST", endpoint, device, "", "", nil, 201, &start)
	request("PUT", endpoint, device, "", "image/jpeg", frame.Bytes(), 400, nil)
	request("PUT", endpoint, device, start.Lease, "image/png", frame.Bytes(), 415, nil)
	request("PUT", endpoint, device, start.Lease, "image/jpeg", frame.Bytes()[:50], 400, nil)
	request("PUT", endpoint, device, start.Lease, "image/jpeg", make([]byte, thumbnailLimit+1), 413, nil)
	request("PUT", endpoint, device, start.Lease, "image/jpeg", frame.Bytes(), 204, nil)
	request("GET", path+"?previews=true", student, "", "", nil, 403, nil)
	request("GET", path+"?previews=true", stranger, "", "", nil, 404, nil)
	var roster []DevicePresence
	request("GET", path+"?previews=true", teacher, "", "", nil, 200, &roster)
	if len(roster) != 1 || !bytes.Equal(roster[0].Thumbnail, frame.Bytes()) {
		t.Fatal("authorized teacher did not receive the current thumbnail")
	}
	roster = nil
	request("GET", path+"?previews=false", teacher, "", "", nil, 200, &roster)
	if len(roster) != 1 || roster[0].Thumbnail != nil {
		t.Fatal("thumbnail was sent without a preview request")
	}
	request("DELETE", endpoint, device, start.Lease, "", nil, 204, nil)
	request("PUT", endpoint, device, start.Lease, "image/jpeg", frame.Bytes(), 409, nil)
	roster = nil
	request("GET", path+"?previews=true", teacher, "", "", nil, 200, &roster)
	if len(roster) != 1 || roster[0].Thumbnail != nil {
		t.Fatal("teacher received a frame after the device stopped sharing")
	}
}
