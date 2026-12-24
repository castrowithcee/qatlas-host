// Package hostwatch asks the coupled hosts of a control station in rounds and keeps the latest result of each in
// memory. It knows no service, so the host service and a client without host administration can both run it.
package hostwatch

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"slices"
	"sync"
	"time"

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

// Watch asks the hosts this instance is coupled to, but only while the purpose area control is on, and keeps
// the latest result of each in memory. A round never runs twice at once: a request that comes while one runs
// waits for that one.
type Watch struct {
	// Files keeps the keys and pairings of this instance.
	Files pairings.Storage
	// AreaOn reports whether the purpose area control is on. It is asked at the start of every round and every request.
	AreaOn  func() bool
	Log     *slog.Logger
	NewTick func(time.Duration) (<-chan time.Time, func())
	// KeyMu is the lock of the owner over the keys and pairings; Swapped records a host that moved to the current key.
	KeyMu   sync.Locker
	Swapped func(pairings.Pairing, time.Time)

	ctx context.Context
	wg  sync.WaitGroup

	// mu guards running, results and kept and is never held over network work.
	mu      sync.Mutex
	running chan struct{}
	results map[string]stationquery.Result
	kept    map[string]backupKeys
}

// Key identifies the host of p among the results.
func Key(p pairings.Pairing) string { return p.HostKeyFingerprint + "|" + stationquery.Name(p) }

// Start runs the rounds until ctx ends; the returned function waits for them.
func (w *Watch) Start(ctx context.Context) (wait func()) {
	wait = w.Attach(ctx)
	w.Poll()
	return wait
}

// Attach ends every question to a host with ctx. It comes before any other call and starts no round by itself; the
// returned function waits for the rounds.
func (w *Watch) Attach(ctx context.Context) (wait func()) {
	w.ctx = ctx
	return w.wg.Wait
}

// Poll runs a round now and then one after each interval.
func (w *Watch) Poll() {
	tick, stop := w.NewTick(hostsInterval)
	w.wg.Go(func() {
		defer stop()
		for {
			select {
			case <-w.join():
			case <-w.ctx.Done():
				return
			}
			select {
			case <-w.ctx.Done():
				return
			case <-tick:
			}
		}
	})
}

// join returns a channel that closes when a round that started after the call ended or, when one runs already,
// when that one ends.
func (w *Watch) join() <-chan struct{} {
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
func (w *Watch) list() ([]pairings.Pairing, error) {
	if !w.AreaOn() {
		return nil, nil
	}
	return pairings.Open(w.Files).List()
}

// prepare returns the pairings and the keys of this instance, after it moved each pairing with an open swap to the
// current key. With the area off, or without pairings, it makes no key.
func (w *Watch) prepare() ([]pairings.Pairing, pairings.Keys, error) {
	w.KeyMu.Lock()
	defer w.KeyMu.Unlock()
	list, err := w.list()
	if err != nil || len(list) == 0 {
		return nil, pairings.Keys{}, err
	}
	if _, err := pairings.LoadOrCreateKey(w.Files); err != nil {
		return nil, pairings.Keys{}, err
	}
	keys, err := pairings.LoadKeys(w.Files)
	if err != nil || !slices.ContainsFunc(list, func(p pairings.Pairing) bool { return swapDue(keys, p) }) {
		return list, keys, err
	}
	w.SwapOpen(keys, list)
	if list, err = w.list(); err != nil {
		return nil, pairings.Keys{}, err
	}
	keys, err = pairings.LoadKeys(w.Files)
	return list, keys, err
}

// round asks every pairing with the key it holds. With the area off, or without pairings, it opens no connection.
func (w *Watch) round() {
	list, keys, err := w.prepare()
	if err != nil {
		w.Log.Error("the pairings or the keys of this instance cannot be used", "error", err.Error())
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
			next[Key(p)] = res
			mu.Unlock()
		})
	}
	wg.Wait()
	if w.ctx.Err() != nil {
		return
	}
	w.admit(list, next)
	kept := w.keepBackupKeys(list, next)
	w.mu.Lock()
	for k, r := range next {
		if r.Route == "" { // no way came about, so the last one used stays
			r.Route = w.results[k].Route
			next[k] = r
		}
	}
	w.results, w.kept = next, kept
	w.mu.Unlock()
}

// Hosts returns the coupled hosts with the results in memory, after a round when refresh is set. The error names
// nothing of the files; the log does.
func (w *Watch) Hosts(refresh bool) (control.HostsResult, error) {
	if refresh {
		t := time.NewTimer(hostsRefreshWait)
		defer t.Stop()
		select {
		case <-w.join():
		case <-t.C:
		case <-w.ctx.Done():
		}
	}
	res := control.HostsResult{AreaOn: w.AreaOn(), Hosts: []control.HostEntry{}}
	list, err := w.list()
	if err != nil {
		w.Log.Warn("the list of pairings cannot be read", "error", err.Error())
		return control.HostsResult{}, errors.New("the list of pairings cannot be read")
	}
	keys, err := pairings.LoadKeys(w.Files)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		w.Log.Warn("the keys of this instance cannot be read", "error", err.Error())
		return control.HostsResult{}, errors.New("the keys of this instance cannot be read")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, p := range list {
		r, ok := w.results[Key(p)]
		e := hostEntry(p, r, ok)
		e.KeySwapOpen, e.BackupKeys = keys.SwapOpen(p), w.kept[Key(p)]
		res.Hosts = append(res.Hosts, e)
	}
	return res, nil
}

func hostEntry(p pairings.Pairing, r stationquery.Result, checked bool) control.HostEntry {
	e := control.HostEntry{Name: stationquery.Name(p), Address: p.Address, Port: p.Port, KeyType: p.HostKeyType,
		Fingerprint: p.HostKeyFingerprint, StationID: p.ID, Role: p.Role, PairedAt: p.PairedAt, Group: p.Group, Relay: (*control.Relay)(p.Relay), State: control.HostNotChecked, Admission: p.Admission}
	if p.Waiting() {
		e.State = control.HostWaiting
	}
	if !checked {
		return e
	}
	at := r.CheckedAt
	e.CheckedAt, e.State, e.Reason = &at, string(r.State), string(r.Reason)
	e.ReasonDetail, e.Route = r.Detail, r.Route
	if p.Waiting() && r.Reason == stationquery.ReasonRejected {
		e.State, e.Reason = control.HostWaiting, ""
	}
	e.DisplayName = r.DisplayName
	e.Version = control.HostReading[string]{Available: r.Version.Available, Value: r.Version.Value}
	e.Usage = control.HostReading[control.HostUsageResult]{Available: r.Usage.Available, Value: r.Usage.Value}
	e.Alerts = control.HostReading[[]control.StationAlert]{Available: r.Alerts.Available, Value: r.Alerts.Value}
	e.LastBackup = control.HostReading[control.StationBackupResult]{Available: r.LastBackup.Available, Value: r.LastBackup.Value}
	e.OpenUpdates = control.HostReading[control.HostUpdatesResult]{Available: r.OpenUpdates.Available, Value: r.OpenUpdates.Value}
	if st := r.Stacks; st.Available {
		e.Stacks = control.HostReading[control.HostStacks]{Available: true, Value: control.HostStacks{Stacks: st.Value.Stacks, Failing: st.Value.Failing(),
			Unanswered: st.Value.Unanswered, More: st.Value.More}}
	}
	return e
}

// swapDue says that the host of p may take the current key of keys now. One that has not admitted this instance holds no
// key that could sign the swap; its pairing keeps the key the host was asked to admit, and the swap follows after the
// first login.
func swapDue(keys pairings.Keys, p pairings.Pairing) bool { return keys.SwapOpen(p) && !p.Waiting() }

// admit records the hosts of list that accepted a login of this instance for the first time in this round.
func (w *Watch) admit(list []pairings.Pairing, results map[string]stationquery.Result) {
	list = slices.DeleteFunc(slices.Clone(list), func(p pairings.Pairing) bool { return !p.Waiting() || results[Key(p)].Route == "" })
	if len(list) == 0 {
		return
	}
	w.KeyMu.Lock()
	defer w.KeyMu.Unlock()
	for _, p := range list {
		if err := pairings.Open(w.Files).Admit(p, results[Key(p)].CheckedAt); err != nil {
			w.Log.Error("the admission by a coupled host cannot be kept", "host", stationquery.Name(p), "error", err.Error())
		}
	}
}

// SwapOpen moves each pairing of list that does not hold the current key of keys to it, at most hostsParallel at
// once, keeps what it learned about the key each host holds and then drops the older keys no pairing names. It
// returns the result of each moved pairing by Key; one that waits for its admission is not asked. The caller holds KeyMu.
func (w *Watch) SwapOpen(keys pairings.Keys, list []pairings.Pairing) map[string]stationquery.SwapResult {
	out := map[string]stationquery.SwapResult{}
	store := pairings.Open(w.Files)
	current := pairings.Fingerprint(keys.Current)
	var mu sync.Mutex
	keep := func(p pairings.Pairing, holds, trying string) error {
		mu.Lock()
		defer mu.Unlock()
		err := store.SetKey(p, holds, trying)
		if err != nil {
			w.Log.Error("the key a coupled host holds cannot be kept", "station", p.ID, "error", err.Error())
		}
		return err
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, hostsParallel)
	for _, p := range list {
		if !swapDue(keys, p) {
			continue
		}
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			start := time.Now()
			res := stationquery.Swap(w.ctx, p, keys, func(holds string) error { return keep(p, holds, current) })
			if res.Holds != "" {
				_ = keep(p, res.Holds, res.Trying)
			}
			if res.Swapped {
				w.Swapped(p, start)
			}
			mu.Lock()
			out[Key(p)] = res
			mu.Unlock()
		})
	}
	wg.Wait()
	if err := pairings.Prune(w.Files); err != nil {
		w.Log.Warn("the older keys of this instance cannot be dropped", "error", err.Error())
	}
	return out
}
