package hostservice

import (
	"context"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

// controlRekey makes a new key of this instance, keeps it with every older key a coupled host still holds, and
// moves each coupled host to it. A host that is not moved now stays open until a round or a later swap moves it.
func (s *server) controlRekey(c *call) (any, error) {
	if err := decodeArgs(c.args, &struct{}{}); err != nil {
		return nil, err
	}
	s.keyMu.Lock()
	defer s.keyMu.Unlock()
	store, err := pairings.Open(s.stateDir)
	if err != nil {
		return nil, s.redeemInternal("the list of pairings cannot be used", err)
	}
	keys, err := pairings.Rotate(s.stateDir)
	if err != nil {
		return nil, s.redeemInternal("the new key cannot be kept, nothing was sent", err)
	}
	list, err := store.List()
	if err != nil {
		return nil, s.redeemInternal("the list of pairings cannot be used", err)
	}
	results := swapOpen(s.hosts.ctx, s.stateDir, keys, list, s.recordSwap, s.log)
	res := control.RekeyResult{Fingerprint: pairings.Fingerprint(keys.Current), Hosts: []control.RekeyHost{}}
	for _, p := range list {
		r := results[hostKey(p)]
		res.Hosts = append(res.Hosts, control.RekeyHost{Name: stationquery.Name(p), StationID: p.ID, Fingerprint: p.HostKeyFingerprint,
			Swapped: r.Swapped, Reason: string(r.Reason), Code: r.Code})
	}
	return res, nil
}

// swapOpen moves each pairing of list that does not hold the current key of keys to it, at most hostsParallel at
// once, keeps what it learned about the key each host holds and then drops the older keys no pairing names. It
// returns the result of each moved pairing by hostKey. The caller holds keyMu.
func swapOpen(ctx context.Context, stateDir string, keys pairings.Keys, list []pairings.Pairing, swapped func(pairings.Pairing, time.Time),
	log *slog.Logger) map[string]stationquery.SwapResult {
	out := map[string]stationquery.SwapResult{}
	store, err := pairings.Open(stateDir)
	if err != nil {
		log.Error("the list of pairings cannot be used", "error", err.Error())
		return out
	}
	current := pairings.Fingerprint(keys.Current)
	var mu sync.Mutex
	keep := func(p pairings.Pairing, holds, trying string) error {
		mu.Lock()
		defer mu.Unlock()
		err := store.SetKey(p, holds, trying)
		if err != nil {
			log.Error("the key a coupled host holds cannot be kept", "station", p.ID, "error", err.Error())
		}
		return err
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, hostsParallel)
	for _, p := range list {
		if !keys.SwapOpen(p) {
			continue
		}
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			start := time.Now()
			res := stationquery.Swap(ctx, p, keys, func(holds string) error { return keep(p, holds, current) })
			if res.Holds != "" {
				_ = keep(p, res.Holds, res.Trying)
			}
			if res.Swapped {
				swapped(p, start)
			}
			mu.Lock()
			out[hostKey(p)] = res
			mu.Unlock()
		})
	}
	wg.Wait()
	if err := pairings.Prune(stateDir); err != nil {
		log.Warn("the older keys of this instance cannot be dropped", "error", err.Error())
	}
	return out
}

// recordSwap records that the host of p took the current key, with the id this instance has there.
func (s *server) recordSwap(p pairings.Pairing, start time.Time) {
	if control.ValidStationID(p.ID) {
		s.record(auditlog.Fields{ClientUID: uint32(os.Getuid()), Action: auditlog.OperationControlRekey, Station: p.ID}, start, "")
	}
}
