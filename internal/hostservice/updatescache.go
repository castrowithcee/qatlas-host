package hostservice

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

const (
	// updatesFresh is how long a reading of the open updates counts.
	updatesFresh = 5 * time.Minute
	// updatesStale is how old a reading may be to answer a question while a slow new one runs, so that a reading that
	// always takes longer than updatesWait does not come and go from one round of a control station to the next.
	updatesStale = time.Hour
	// updatesWait is how long a question waits for a reading in progress, so it fits the limit of a query of a host.
	updatesWait = 5 * time.Second
	// updatesReadLimit ends a reading that runs on after its question gave up.
	updatesReadLimit = 2 * time.Minute
)

// updatesCache holds the last reading of the open updates, which is slow. Only one reading runs at a time, and it
// runs on in the background when a question stops waiting for it.
type updatesCache struct {
	read func(context.Context) (pkgmgr.Overview, error)
	now  func() time.Time
	// life ends with the host service and with it every reading.
	life context.Context
	wait time.Duration
	log  *slog.Logger

	mu     sync.Mutex
	res    control.HostUpdatesResult
	at     time.Time
	have   bool
	flight *updatesFlight
}

// updatesFlight is one reading; done closes when it ended and res or err are set.
type updatesFlight struct {
	done chan struct{}
	res  control.HostUpdatesResult
	err  error
}

// newUpdatesCache returns the cache that reads with read, or with the package manager of the host when it is nil.
func newUpdatesCache(life context.Context, now func() time.Time, log *slog.Logger, read func(context.Context) (pkgmgr.Overview, error)) *updatesCache {
	if read == nil {
		read = readUpdates
	}
	return &updatesCache{read: read, now: now, life: life, wait: updatesWait, log: log}
}

// get returns a fresh stored reading, or a new one; while that takes too long, an older stored one or the code busy.
func (c *updatesCache) get(ctx context.Context) (control.HostUpdatesResult, error) {
	c.mu.Lock()
	if c.have && c.now().Sub(c.at) < updatesFresh {
		defer c.mu.Unlock()
		return c.res, nil
	}
	old, usable := c.res, c.have && c.now().Sub(c.at) < updatesStale
	f := c.flight
	if f == nil {
		f = &updatesFlight{done: make(chan struct{})}
		c.flight = f
		go c.reading(f)
	}
	c.mu.Unlock()
	t := time.NewTimer(c.wait)
	defer t.Stop()
	select {
	case <-f.done:
		return f.res, f.err
	case <-t.C:
		if usable {
			return old, nil
		}
		return control.HostUpdatesResult{}, control.NewError(control.CodeUpdatesBusy,
			"the open updates are being read, ask again in a few minutes")
	case <-ctx.Done():
		return control.HostUpdatesResult{}, ctx.Err()
	}
}

func (c *updatesCache) reading(f *updatesFlight) {
	ctx, cancel := context.WithTimeout(c.life, updatesReadLimit)
	defer cancel()
	ov, err := c.read(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		c.log.Warn("the open updates could not be read", "error", err.Error())
		f.err = control.NewError(control.CodeUpdatesFailed, "the open updates could not be read")
	} else {
		f.res = updatesResult(ov)
		c.res, c.at, c.have = f.res, c.now(), true
	}
	c.flight = nil
	close(f.done)
}

// updatesResult counts the updates of ov as the security report does.
func updatesResult(ov pkgmgr.Overview) control.HostUpdatesResult {
	if !ov.Supported {
		return control.HostUpdatesResult{}
	}
	r := control.HostUpdatesResult{Supported: true, Open: len(ov.Updates), RebootRequired: ov.Reboot.Required}
	for _, u := range ov.Updates {
		if u.Security {
			r.Security++
		}
	}
	if !ov.ListUpdated.IsZero() {
		t := ov.ListUpdated.UTC()
		r.ListUpdated = &t
	}
	return r
}

// updatesRead answers with the open updates, from the cache of the service. The real error is logged, never answered.
func (s *server) updatesRead(c *call) (any, error) {
	if err := decodeArgs(c.args, &struct{}{}); err != nil {
		return nil, err
	}
	if s.updates == nil {
		return nil, control.NewError(control.CodeUpdatesFailed, "the open updates could not be read")
	}
	return s.updates.get(context.Background())
}
