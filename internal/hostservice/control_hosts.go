package hostservice

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/areas"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

const (
	// hostsInterval is the time between two rounds. A round is one SSH login per host, so five minutes keeps the
	// load on the hosts low and still shows a change soon.
	hostsInterval = 5 * time.Minute
	// hostsParallel bounds the hosts asked at once.
	hostsParallel = 8
	// hostsRefreshWait is how long a request to refresh waits for the round: the limit of one query and a margin.
	hostsRefreshWait = stationquery.Limit + 10*time.Second
)

// hostWatch asks the hosts this instance is coupled to, but only while the purpose area control is on, and keeps
// the latest result of each in memory. A round never runs twice at once: a request that comes while one runs
// waits for that one.
type hostWatch struct {
	stateDir string
	// areaFile is the file of the purpose areas, read at the start of every round and every request.
	areaFile string
	log      *slog.Logger
	newTick  func(time.Duration) (<-chan time.Time, func())
	// keyMu is the lock of the server over the keys and pairings; swapped records a host the round moved to the
	// current key.
	keyMu   *sync.Mutex
	swapped func(pairings.Pairing, time.Time)

	ctx context.Context
	wg  sync.WaitGroup

	// mu guards running and results and is never held over network work.
	mu      sync.Mutex
	running chan struct{}
	results map[string]stationquery.Result
}

func hostKey(p pairings.Pairing) string { return p.HostKeyFingerprint + "|" + stationquery.Name(p) }

func (w *hostWatch) areaOn() bool {
	on, _, err := areas.Enabled(w.areaFile, areas.Control, func() bool { return false })
	return err == nil && on
}

// start runs the rounds until ctx ends; the returned function waits for them.
func (w *hostWatch) start(ctx context.Context) (wait func()) {
	w.ctx = ctx
	tick, stop := w.newTick(hostsInterval)
	w.wg.Go(func() {
		defer stop()
		for {
			select {
			case <-w.join():
			case <-ctx.Done():
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-tick:
			}
		}
	})
	return w.wg.Wait
}

// join returns a channel that closes when a round that started after the call ended or, when one runs already,
// when that one ends.
func (w *hostWatch) join() <-chan struct{} {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.running != nil {
		return w.running
	}
	done := make(chan struct{})
	w.running = done
	w.wg.Go(func() {
		w.round()
		w.mu.Lock()
		w.running = nil
		w.mu.Unlock()
		close(done)
	})
	return done
}

// list returns the pairings, or none with the area off.
func (w *hostWatch) list() ([]pairings.Pairing, error) {
	if !w.areaOn() {
		return nil, nil
	}
	store, err := pairings.Open(w.stateDir)
	if err != nil {
		return nil, err
	}
	return store.List()
}

// prepare returns the pairings and the keys of this instance, after it moved each pairing with an open swap to the
// current key. With the area off, or without pairings, it makes no key.
func (w *hostWatch) prepare() ([]pairings.Pairing, pairings.Keys, error) {
	w.keyMu.Lock()
	defer w.keyMu.Unlock()
	list, err := w.list()
	if err != nil || len(list) == 0 {
		return nil, pairings.Keys{}, err
	}
	if _, err := pairings.LoadOrCreateKey(w.stateDir); err != nil {
		return nil, pairings.Keys{}, err
	}
	keys, err := pairings.LoadKeys(w.stateDir)
	if err != nil || !slices.ContainsFunc(list, keys.SwapOpen) {
		return list, keys, err
	}
	swapOpen(w.ctx, w.stateDir, keys, list, w.swapped, w.log)
	if list, err = w.list(); err != nil {
		return nil, pairings.Keys{}, err
	}
	keys, err = pairings.LoadKeys(w.stateDir)
	return list, keys, err
}

// round asks every pairing with the key it holds. With the area off, or without pairings, it opens no connection.
func (w *hostWatch) round() {
	list, keys, err := w.prepare()
	if err != nil {
		w.log.Error("the pairings or the keys of this instance cannot be used", "error", err.Error())
		return
	}
	next := make(map[string]stationquery.Result, len(list))
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, hostsParallel)
	for _, p := range list {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			signer := keys.Find(p.KeyFingerprint)
			if signer == nil {
				signer = keys.Current
			}
			res := stationquery.Query(w.ctx, p, signer)
			mu.Lock()
			next[hostKey(p)] = res
			mu.Unlock()
		})
	}
	wg.Wait()
	if w.ctx.Err() != nil {
		return
	}
	w.mu.Lock()
	w.results = next
	w.mu.Unlock()
}

// controlHosts answers control.hosts from the results in memory, after a round when asked to refresh.
func (s *server) controlHosts(c *call) (any, error) {
	var a control.HostsArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	w := s.hosts
	if a.Refresh {
		t := time.NewTimer(hostsRefreshWait)
		defer t.Stop()
		select {
		case <-w.join():
		case <-t.C:
		case <-w.ctx.Done():
		}
	}
	res := control.HostsResult{AreaOn: w.areaOn(), Hosts: []control.HostEntry{}}
	list, err := w.list()
	if err != nil {
		s.log.Warn("the list of pairings cannot be read", "error", err.Error())
		return nil, errors.New("the list of pairings cannot be read")
	}
	keys, err := pairings.LoadKeys(s.stateDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		s.log.Warn("the keys of this instance cannot be read", "error", err.Error())
		return nil, errors.New("the keys of this instance cannot be read")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, p := range list {
		r, ok := w.results[hostKey(p)]
		e := hostEntry(p, r, ok)
		e.KeySwapOpen = keys.SwapOpen(p)
		res.Hosts = append(res.Hosts, e)
	}
	return res, nil
}

func hostEntry(p pairings.Pairing, r stationquery.Result, checked bool) control.HostEntry {
	e := control.HostEntry{Name: stationquery.Name(p), Address: p.Address, Port: p.Port, KeyType: p.HostKeyType,
		Fingerprint: p.HostKeyFingerprint, StationID: p.ID, Role: p.Role, PairedAt: p.PairedAt, State: control.HostNotChecked}
	if !checked {
		return e
	}
	at := r.CheckedAt
	e.CheckedAt, e.State, e.Reason = &at, string(r.State), string(r.Reason)
	e.Version = control.HostReading[string]{Available: r.Version.Available, Value: r.Version.Value}
	e.Usage = control.HostReading[control.HostUsageResult]{Available: r.Usage.Available, Value: r.Usage.Value}
	e.Alerts = control.HostReading[[]control.StationAlert]{Available: r.Alerts.Available, Value: r.Alerts.Value}
	e.LastBackupAvailable, e.OpenUpdatesAvailable = r.LastBackup.Available, r.OpenUpdates.Available
	return e
}
