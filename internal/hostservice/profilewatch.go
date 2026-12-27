package hostservice

import (
	"cmp"
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/areas"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/host/profilehost"
	"github.com/castrowithcee/qatlas-host/internal/schedule"
)

const (
	// profileInterval is the time between two comparisons. A difference is a state that lasts, not an event.
	profileInterval = 15 * time.Minute
	// profileTimeout bounds one comparison, which asks the package manager and systemd.
	profileTimeout = time.Minute
)

// profileWatch compares the wanted state of the assigned profiles with the host, without root, and keeps the last
// result for the Overview. On a host without a profile it reads nothing but the empty folder.
type profileWatch struct {
	dir string
	env profile.Env
	now func() time.Time

	// mu is held over a comparison, so that two requests do not compare at the same time.
	mu   sync.Mutex
	last control.ProfileCompareResult
	// stale is set after a change of the host, which may have changed what the last comparison saw. It does not need mu,
	// so the report of a change never waits for a comparison.
	stale atomic.Bool
}

func newProfileWatch(cfg Config, now func() time.Time) *profileWatch {
	w := &profileWatch{dir: cfg.profileDir, now: now}
	w.stale.Store(true)
	if w.dir == "" {
		w.dir = profile.Dir
	}
	if cfg.profileEnv != nil {
		w.env = *cfg.profileEnv
		return w
	}
	w.env = profilehost.Env(pkgmgr.SystemEnv, func() (profilehost.Place, error) { return updatesPlace(cfg.Schedule) },
		func() bool { return cfg.DeploySetUp != nil && cfg.DeploySetUp() },
		profilehost.Areas{File: cmp.Or(cfg.areaFile, areas.FilePath), Present: cfg.DeployPresent},
		func() *hostadmin.Host { return hostadmin.NewHost(false) }, profilehost.SSH{}, profilehost.Firewall{})
	return w
}

// updatesPlace is the place of the updates of the host in the schedule.
func updatesPlace(p schedule.Paths) (profilehost.Place, error) {
	s, _, err := schedule.Read(p)
	if err != nil {
		return profilehost.Place{}, err
	}
	place := s.HostUpdates()
	return profilehost.Place{Days: place.Days.Names(), Start: place.Start, Zone: s.Zone}, nil
}

// run compares at once and then every profileInterval until ctx ends.
func (w *profileWatch) run(ctx context.Context) {
	t := time.NewTicker(profileInterval)
	defer t.Stop()
	for {
		w.result(ctx, true)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// result returns the last comparison, after a new one when refresh is set or a change of the host made it stale.
func (w *profileWatch) result(ctx context.Context, refresh bool) control.ProfileCompareResult {
	w.mu.Lock()
	defer w.mu.Unlock()
	// Cleared before the comparison, so that a change during it makes the next read compare again.
	if !w.stale.Swap(false) && !refresh {
		return w.last
	}
	ctx, cancel := context.WithTimeout(ctx, profileTimeout)
	defer cancel()
	drifts, err := profilehost.Compare(ctx, w.dir, w.env)
	res := control.ProfileCompareResult{Compared: w.now().UTC(), Blocks: WireDrifts(drifts)}
	if err != nil {
		res.Problem = err.Error()
	}
	w.last = res
	return res
}

// startProfiles starts the comparison; the returned function waits for it to end with ctx.
func (s *server) startProfiles(ctx context.Context, cfg Config, now func() time.Time) func() {
	s.drift = newProfileWatch(cfg, now)
	done := make(chan struct{})
	go func() { defer close(done); s.drift.run(ctx) }()
	return func() { <-done }
}

// changed makes the next read compare again.
func (w *profileWatch) changed() { w.stale.Store(true) }

func (s *server) profileCompare(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.ProfileCompareArgs
	if len(raw) > 0 && json.Unmarshal(raw, &a) != nil {
		return nil, badRequest()
	}
	return s.drift.result(ctx, a.Refresh), nil
}

// WireDrifts is the comparison as the host service answers it.
func WireDrifts(drifts []profile.Drift) []control.ProfileDrift {
	out := make([]control.ProfileDrift, len(drifts))
	for i, d := range drifts {
		steps := make([]control.ProfileStep, len(d.Steps))
		for n, st := range d.Steps {
			steps[n] = control.ProfileStep{Action: st.Action, Args: st.Args, Keys: st.Keys, Password: st.Password, Port: (*control.ProfilePort)(st.Port)}
		}
		out[i] = control.ProfileDrift{Block: d.Block, Layer: string(d.Layer), Status: string(d.Status), Message: d.Message, Steps: steps}
	}
	return out
}
