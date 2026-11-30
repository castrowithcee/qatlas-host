package service

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// changeSignal counts the changes of the state the interface shows. Waiters hold no registration: each one
// waits on the channel that the next change closes, so one that gives up leaves nothing behind. The zero value
// is ready.
type changeSignal struct {
	mu      sync.Mutex
	version uint64
	ch      chan struct{}
}

// start makes a version that differs after a restart of the service, so a client that holds the old one sees a
// change. It must run with mu held.
func (s *changeSignal) start() {
	if s.ch == nil {
		s.version, s.ch = uint64(time.Now().UnixNano()), make(chan struct{})
	}
}

// Bump records a change and wakes every waiter.
func (s *changeSignal) Bump() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.start()
	s.version++
	close(s.ch)
	s.ch = make(chan struct{})
}

// wait returns the current version at once when it differs from since, else after the next change, after max
// or when ctx ends, whichever is first.
func (s *changeSignal) wait(ctx context.Context, since uint64, max time.Duration) control.ChangesWaitResult {
	s.mu.Lock()
	s.start()
	version, ch := s.version, s.ch
	s.mu.Unlock()
	if version == since {
		timer := time.NewTimer(max)
		defer timer.Stop()
		select {
		case <-ch:
		case <-timer.C:
		case <-ctx.Done():
		}
		s.mu.Lock()
		version = s.version
		s.mu.Unlock()
	}
	return control.ChangesWaitResult{Version: version, Changed: version != since}
}

func registerChangeWait(r *control.Registry, s *changeSignal) error {
	return r.Register(control.ChangesWaitCommand, reading(func(ctx context.Context, raw json.RawMessage) (any, error) {
		var a control.ChangesWaitArgs
		if err := decodeArgs(raw, &a); err != nil {
			return nil, err
		}
		return s.wait(ctx, a.Since, control.ChangesWaitMax), nil
	}))
}

// containerDigest remembers what the last container reading showed, to tell a change of a container from a
// reading that found the same.
type containerDigest struct{ last uint64 }

// noteContainers calls changed when the containers differ in state, health or restarts from the last reading.
func (m *containerMonitor) noteContainers(all []docker.Container) {
	if m.Changed == nil {
		return
	}
	var sum uint64
	for _, c := range all {
		// A sum of per-container hashes does not depend on the order of the list.
		h := fnv.New64a()
		fmt.Fprintf(h, "%s\x00%s\x00%s\x00%d", c.ID, c.State, c.Health, c.RestartCount)
		sum += h.Sum64()
	}
	if sum != m.digest.last {
		m.digest.last = sum
		m.Changed()
	}
}
