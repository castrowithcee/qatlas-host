package hostservice

import (
	"os"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/hostwatch"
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
	results := s.hosts.SwapOpen(keys, list)
	res := control.RekeyResult{Fingerprint: pairings.Fingerprint(keys.Current), Hosts: []control.RekeyHost{}}
	for _, p := range list {
		r := results[hostwatch.Key(p)]
		res.Hosts = append(res.Hosts, control.RekeyHost{Name: stationquery.Name(p), StationID: p.ID, Fingerprint: p.HostKeyFingerprint,
			Swapped: r.Swapped, Reason: string(r.Reason), Code: r.Code})
	}
	return res, nil
}

// recordSwap records that the host of p took the current key, with the id this instance has there.
func (s *server) recordSwap(p pairings.Pairing, start time.Time) {
	if control.ValidStationID(p.ID) {
		s.record(auditlog.Fields{ClientUID: uint32(os.Getuid()), Action: auditlog.OperationControlRekey, Station: p.ID}, start, "")
	}
}
