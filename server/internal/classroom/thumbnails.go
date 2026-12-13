package classroom

import (
	"bytes"
	"crypto/subtle"
	"errors"
	"image/jpeg"
	"io"
	"net/http"
	"sync"
	"time"
)

const (
	thumbnailPrefix  = "cs_preview_"
	thumbnailHeader  = "X-Preview-Lease"
	thumbnailLimit   = 15 * 1024
	thumbnailTTL     = 15 * time.Second
	thumbnailSpacing = 3 * time.Second
	thumbnailSlots   = 256
)

var errThumbnailType = errors.New("expected an image/jpeg thumbnail")

type thumbnailLease struct {
	session int64
	digest  []byte
	image   []byte
	updated time.Time
	expires time.Time
	timer   *time.Timer
}

// Each enrollment can retain a single, short-lived preview in memory.
type thumbnails struct {
	mu     sync.Mutex
	leases map[int64]*thumbnailLease
}

func (s *thumbnails) start(device, session int64) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.leases == nil {
		s.leases = make(map[int64]*thumbnailLease)
	}
	if existing := s.leases[device]; existing != nil {
		s.remove(device)
	}
	if len(s.leases) >= thumbnailSlots {
		return "", errBusy
	}
	token, digest := newCredential(thumbnailPrefix)
	lease := &thumbnailLease{session: session, digest: digest, expires: time.Now().Add(thumbnailTTL)}
	s.leases[device] = lease
	lease.timer = time.AfterFunc(thumbnailTTL, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.leases[device] == lease && !time.Now().Before(lease.expires) {
			s.remove(device)
		}
	})
	return token, nil
}

func (s *thumbnails) update(device, session int64, digest, image []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	lease := s.leases[device]
	now := time.Now()
	if lease == nil || lease.session != session || !now.Before(lease.expires) || subtle.ConstantTimeCompare(digest, lease.digest) != 1 {
		return errConflict
	}
	if now.Sub(lease.updated) >= thumbnailSpacing {
		lease.image = image
		lease.updated = now
		lease.expires = now.Add(thumbnailTTL)
		lease.timer.Reset(thumbnailTTL)
	}
	return nil
}

func (s *thumbnails) get(device, session int64) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	if lease := s.leases[device]; lease != nil && lease.session == session && time.Now().Before(lease.expires) {
		return lease.image
	}
	return nil
}

func (s *thumbnails) stop(device int64, digest []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if lease := s.leases[device]; lease != nil && (digest == nil || subtle.ConstantTimeCompare(digest, lease.digest) == 1) {
		s.remove(device)
	}
}

func (s *thumbnails) end(session int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for device, lease := range s.leases {
		if lease.session == session {
			s.remove(device)
		}
	}
}

// The caller holds mu.
func (s *thumbnails) remove(device int64) {
	s.leases[device].timer.Stop()
	delete(s.leases, device)
}

func thumbnailImage(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	if r.Header.Get("Content-Type") != "image/jpeg" {
		return nil, errThumbnailType
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, thumbnailLimit))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return nil, errBodySize
		}
		return nil, errInvalid
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width != 320 || config.Height != 180 {
		return nil, errInvalid
	}
	if _, err := jpeg.Decode(bytes.NewReader(data)); err != nil {
		return nil, errInvalid
	}
	return data, nil
}

func (a *api) deviceThumbnail(w http.ResponseWriter, r *http.Request) error {
	credential, ok := bearer(r, devicePrefix)
	if !ok {
		return errUnauthorized
	}
	var digest []byte
	if r.Method != http.MethodPost {
		values := r.Header.Values(thumbnailHeader)
		if len(values) != 1 {
			return errInvalid
		}
		if digest, ok = hashCredential(values[0], thumbnailPrefix); !ok {
			return errInvalid
		}
	}
	ctx := r.Context()
	device, err := a.store.authenticateDevice(ctx, credential)
	if err != nil {
		return err
	}
	if r.Method == http.MethodDelete {
		if r.ContentLength != 0 {
			return errInvalid
		}
		a.thumbnails.stop(device.ID, digest)
		return reply(w, http.StatusNoContent, nil, nil)
	}
	var session int64
	err = a.store.db.QueryRowContext(ctx, `SELECT id FROM classroom_sessions WHERE active_classroom_id = ?`, device.ClassroomID).Scan(&session)
	if err != nil {
		return mapNoRows(err, errConflict)
	}
	if r.Method == http.MethodPost {
		if r.ContentLength != 0 {
			return errInvalid
		}
		token, err := a.thumbnails.start(device.ID, session)
		return reply(w, http.StatusCreated, struct {
			Lease string `json:"lease"`
		}{token}, err)
	}
	image, err := thumbnailImage(w, r)
	if err != nil {
		return err
	}
	return reply(w, http.StatusNoContent, nil, a.thumbnails.update(device.ID, session, digest, image))
}
