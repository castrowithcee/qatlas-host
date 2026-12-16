package hostwatch

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

// backupKeys is what this station keeps of the backup keys of a host; Available is false when the host does not answer
// the question, for instance an older version.
type backupKeys = control.HostReading[control.HostBackupKeys]

// keepBackupKeys keeps the backup keys the hosts of list sent in this round and returns, by Key, what is kept of each.
// It runs after the network work of the round and holds no lock of it. It logs which target is not kept and why, never
// a key.
func (w *Watch) keepBackupKeys(list []pairings.Pairing, results map[string]stationquery.Result) map[string]backupKeys {
	out := map[string]backupKeys{}
	for _, p := range list {
		if r := results[Key(p)]; r.BackupKeys.Available {
			out[Key(p)] = w.keepFrom(p, r)
		}
	}
	return out
}

func (w *Watch) keepFrom(p pairings.Pairing, r stationquery.Result) backupKeys {
	got := r.BackupKeys.Value
	if !got.Kept {
		return backupKeys{Available: true}
	}
	sealed := map[string]string{}
	for _, t := range got.Targets {
		if t.Sealed != "" {
			sealed[t.Target] = t.Sealed
		}
	}
	state := control.HostBackupKeys{Kept: true}
	kept, err := w.keep(p, r, sealed)
	if err != nil {
		w.Log.Error("the backup keys of a coupled host cannot be kept", "host", stationquery.Name(p), "error", err.Error())
	}
	for _, t := range got.Targets {
		k := control.HostBackupKey{Target: t.Target}
		if at, ok := kept[t.Target]; ok {
			k.KeptAt = &at
		}
		state.Targets = append(state.Targets, k)
	}
	return backupKeys{Available: true, Value: state}
}

// keep stores sealed, the keys by target, and returns since when each is kept.
func (w *Watch) keep(p pairings.Pairing, r stationquery.Result, sealed map[string]string) (map[string]time.Time, error) {
	if len(sealed) == 0 {
		return nil, nil
	}
	key, err := pairings.LoadEscrowKey(w.StateDir)
	if err != nil {
		return nil, err
	}
	kept, problems, err := pairings.KeepBackupKeys(w.StateDir, key, stationquery.Name(p), p.HostKeyFingerprint, sealed, r.CheckedAt)
	if len(problems) > 0 {
		var open []string
		for _, target := range slices.Sorted(maps.Keys(problems)) {
			open = append(open, target+": "+problems[target].Error())
		}
		w.Log.Warn("backup keys of a coupled host are not kept", "host", stationquery.Name(p), "targets", strings.Join(open, "; "))
	}
	return kept, err
}
