package hostservice

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
)

// stationBackupKeys answers the control station of c, whose line is in the key file of role, the backup keys of this
// host encrypted to it. What the station may read is decided by the recipient in its line alone, and root made what
// it gets, so this service never sees a key.
func (s *server) stationBackupKeys(role string) func(*call) (any, error) {
	return func(c *call) (any, error) {
		recipient, err := s.backupKeyRecipient(role, c.station)
		if err != nil || recipient == "" {
			return control.StationBackupKeysResult{}, err
		}
		list, err := backuptarget.Read(s.backupTargets)
		if err != nil {
			return nil, fmt.Errorf("read the backup targets: %w", err)
		}
		kept, err := backuptarget.ReadKeptKeys(s.backupKeys)
		if err != nil {
			return nil, fmt.Errorf("read the encrypted backup keys: %w", err)
		}
		return s.backupKeysFor(recipient, list, kept)
	}
}

// backupKeyRecipient is what the backup keys are encrypted to for the station id, empty when it keeps none. Two lines
// with one id, which only a person writes, do not tell which one asks.
func (s *server) backupKeyRecipient(role, id string) (string, error) {
	i := slices.IndexFunc(s.stations.List, func(a stationkeys.Account) bool { return a.Role == role })
	if i < 0 {
		return "", errors.New("the role has no account")
	}
	keys, _, err := s.stations.Keys(s.stations.List[i])
	if err != nil {
		return "", fmt.Errorf("read the key file of the control stations: %w", err)
	}
	own := slices.DeleteFunc(keys, func(k stationkeys.Key) bool { return k.ID != id })
	if len(own) != 1 {
		return "", nil
	}
	recipient, _ := own[0].Paired(role)
	return recipient, nil
}

// backupKeysFor lists every target with what is encrypted to recipient. A target beyond the bounds of the answer is
// left out, and a key that does not fit goes without, so that the station shows it as open.
func (s *server) backupKeysFor(recipient string, list backuptarget.State, kept backuptarget.KeptKeys) (control.StationBackupKeysResult, error) {
	res := control.StationBackupKeysResult{Kept: true}
	names := slices.Sorted(maps.Keys(list.Targets))
	if len(names) > control.MaxBackupKeyTargets {
		s.log.Warn("a control station gets the backup keys of the first targets only", "targets", len(names), "limit", control.MaxBackupKeyTargets)
		names = names[:control.MaxBackupKeyTargets]
	}
	size := 0
	for _, name := range names {
		k := control.StationBackupKey{Target: name, Sealed: kept.Targets[name][recipient]}
		raw, err := json.Marshal(k)
		if err != nil {
			return res, err
		}
		if size+len(raw) > stationListBytes-control.MaxBackupKeyTargets*64 {
			s.log.Warn("the backup key of a target does not fit into the answer to a control station", "target", name)
			k.Sealed, raw = "", nil
		}
		size += len(raw) + 1
		res.Targets = append(res.Targets, k)
	}
	return res, nil
}
