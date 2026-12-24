package service

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The least time between two fresh queries of one stack for a caller without root.
const (
	registryWait  = 5 * time.Minute
	changelogWait = 15 * time.Minute
)

// askWaits remembers, in memory, when each stack was last asked per kind of query. A restart forgets them,
// which costs at most one early query per stack.
type askWaits struct {
	mu   sync.Mutex
	last map[string]time.Time
	now  func() time.Time
}

func (w *askWaits) time() time.Time {
	if w.now != nil {
		return w.now()
	}
	return time.Now()
}

func waitKey(kind, stack string) string { return kind + "\x00" + stack }

// ready tells whether the wait since the last query of key has passed.
func (w *askWaits) ready(key string, wait time.Duration) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	last, ok := w.last[key]
	return !ok || w.time().Sub(last) >= wait
}

func (w *askWaits) note(key string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.last == nil {
		w.last = map[string]time.Time{}
	}
	w.last[key] = w.time()
}

// take is ready and note in one step, so two requests cannot both pass the same wait.
func (w *askWaits) take(key string, wait time.Duration, skip bool) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	last, ok := w.last[key]
	if !skip && ok && w.time().Sub(last) < wait {
		return false
	}
	if w.last == nil {
		w.last = map[string]time.Time{}
	}
	w.last[key] = w.time()
	return true
}

// drop forgets the last query of key, which was never made.
func (w *askWaits) drop(key string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.last, key)
}

// skipsWait tells whether the caller of the request may ask without the wait: root, a user whose grant for
// update.check covers the request, or a control station whose order runs under one. The access check has let the caller in already; any doubt means no.
func (s *updatesService) skipsWait(ctx context.Context, command string, raw json.RawMessage) bool {
	if g, ok := grantOf(ctx); ok && g.Action == control.GrantActionUpdateCheck {
		return true
	}
	uid, ok := control.PeerUID(ctx)
	if !ok {
		return false
	}
	if uid == 0 {
		return true
	}
	if s.grants == nil {
		return false
	}
	_, ok = s.grants.cover(ctx, uid, command, raw)
	return ok
}
