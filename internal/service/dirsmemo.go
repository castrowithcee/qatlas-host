package service

import (
	"sync"
	"time"
)

// dirsMemoAge is how long the details of containers rest on one reading of the stack folders. The search for the routes
// in labels asks for each container of the host by itself, and every reading looks at the files of every stack.
const dirsMemoAge = 2 * time.Second

// dirsMemo keeps the result of the last reading of the stack folders; the zero value is ready.
type dirsMemo struct {
	mu   sync.Mutex
	at   time.Time
	dirs map[string]string
}

func (m *dirsMemo) get(read func() map[string]string) map[string]string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.at.IsZero() || time.Since(m.at) > dirsMemoAge {
		m.dirs, m.at = read(), time.Now()
	}
	return m.dirs
}
