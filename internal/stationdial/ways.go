package stationdial

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// directLimit bounds a try of the direct way to a host that has another one.
var directLimit = 5 * time.Second

// failedFor is how long a direct way that failed is tried last.
const failedFor = 10 * time.Minute

// Dial logs in to t with signer: directly, where it has an address, and over qrelay when the direct way does not come
// about. A wrong host key and a refused login end it, so neither leads to the other way. A direct way that failed is
// left out for a while, unless qrelay fails as well. The deadline and the end of ctx close the connection. The error is
// an *Error.
func Dial(ctx context.Context, t Target, signer ssh.Signer) (*Conn, error) {
	switch {
	case t.Relay == nil:
		return t.login(ctx, control.RouteDirect, 0, signer)
	case t.Address == "":
		return t.login(ctx, control.RouteRelay, 0, signer)
	}
	if failedDirect.recent(t.key()) {
		return t.relayFirst(ctx, signer)
	}
	conn, err := t.direct(ctx, signer)
	if err == nil || decided(ctx, err) {
		return conn, err
	}
	return t.login(ctx, control.RouteRelay, 0, signer)
}

// relayFirst is Dial for a host whose direct way failed a short time ago.
func (t Target) relayFirst(ctx context.Context, signer ssh.Signer) (*Conn, error) {
	var limit time.Duration
	if dl, ok := ctx.Deadline(); ok {
		limit = max(time.Until(dl)-directLimit, 0) // leaves time for the direct way
	}
	conn, relayErr := t.login(ctx, control.RouteRelay, limit, signer)
	if relayErr == nil || decided(ctx, relayErr) {
		return conn, relayErr
	}
	if conn, err := t.direct(ctx, signer); err == nil || decided(ctx, err) {
		return conn, err
	}
	return nil, relayErr
}

// direct tries the direct way of a host that has another one and remembers whether it came about.
func (t Target) direct(ctx context.Context, signer ssh.Signer) (*Conn, error) {
	conn, err := t.login(ctx, control.RouteDirect, directLimit, signer)
	if err == nil || !decided(ctx, err) {
		failedDirect.set(t.key(), err != nil)
	}
	return conn, err
}

// decided reports whether err, or the end of ctx, ends Dial without a try of the other way. A host without a host key of
// the expected type is as wrong as one with another key.
func decided(ctx context.Context, err error) bool {
	var e *Error
	if ctx.Err() != nil || !errors.As(err, &e) || e.Kind == HostKey || e.Kind == Rejected {
		return true
	}
	var none *ssh.AlgorithmNegotiationError
	return errors.As(err, &none)
}

func (t Target) key() string { return fmt.Sprintf("%s|%d|%s", t.Address, t.Port, t.HostKeyFingerprint) }

// memory holds when the direct way to a host failed, for the life of the process.
type memory struct {
	mu sync.Mutex
	at map[string]time.Time
}

var failedDirect = memory{at: map[string]time.Time{}}

func (m *memory) recent(key string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	at, ok := m.at[key]
	return ok && time.Since(at) < failedFor
}

func (m *memory) set(key string, failed bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	maps.DeleteFunc(m.at, func(k string, at time.Time) bool { return k == key || time.Since(at) >= failedFor })
	if failed {
		m.at[key] = time.Now()
	}
}
