package classroom

import "sync"

// Each follower needs only a wake-up. Its cursor reads the committed state.
type sessionWatch struct {
	mu        sync.Mutex
	followers map[int64]map[chan struct{}]struct{}
	count     int
}

func (s *sessionWatch) follow(sessionID int64) (chan struct{}, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.count >= 128 || len(s.followers[sessionID]) >= 64 {
		return nil, false
	}
	if s.followers == nil {
		s.followers = make(map[int64]map[chan struct{}]struct{})
	}
	if s.followers[sessionID] == nil {
		s.followers[sessionID] = make(map[chan struct{}]struct{})
	}
	updates := make(chan struct{}, 1)
	s.followers[sessionID][updates] = struct{}{}
	s.count++
	return updates, true
}

func (s *sessionWatch) unfollow(sessionID int64, updates chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.followers[sessionID], updates)
	if len(s.followers[sessionID]) == 0 {
		delete(s.followers, sessionID)
	}
	s.count--
}

func (s *sessionWatch) notify(sessionID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	wakeFollowers(s.followers[sessionID])
}

func (s *sessionWatch) notifyAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, followers := range s.followers {
		wakeFollowers(followers)
	}
}

func wakeFollowers(followers map[chan struct{}]struct{}) {
	for updates := range followers {
		select {
		case updates <- struct{}{}:
		default:
		}
	}
}
