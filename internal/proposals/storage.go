package proposals

import (
	"os"
	"time"
)

// Usage is what the store holds on disk. Oldest is the submit time of the oldest proposal and zero when
// none can be read; Keep is how long a closed proposal stays.
type Usage struct {
	Size   int64
	Oldest time.Time
	Keep   time.Duration
}

// Usage measures the folder of the store.
func (s *Store) Usage() (Usage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.usage()
}

func (s *Store) usage() (Usage, error) {
	u := Usage{Keep: keep}
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return u, nil
		}
		return u, err
	}
	for _, e := range entries {
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() {
			u.Size += info.Size()
		}
	}
	all, _, err := s.load()
	for _, r := range all {
		if u.Oldest.IsZero() || r.Submitted.Before(u.Oldest) {
			u.Oldest = r.Submitted
		}
	}
	return u, err
}

// Cleanup removes the closed proposals older than their retention now, as the next submission would, and
// returns the bytes freed.
func (s *Store) Cleanup() (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	before, err := s.usage()
	if err != nil {
		return 0, err
	}
	all, _, err := s.load()
	if err != nil {
		return 0, err
	}
	s.prune(all)
	after, err := s.usage()
	return before.Size - after.Size, err
}
