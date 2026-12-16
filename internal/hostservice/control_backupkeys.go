package hostservice

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

// controlBackupKeys shows root the backup keys this station keeps of its hosts. It reads files only, so it works with
// the purpose area off and for a host that is gone.
func (s *server) controlBackupKeys(c *call) (any, error) {
	var a control.ControlBackupKeysArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	kept, err := pairings.BackupKeys(s.stateDir)
	if err != nil {
		return nil, s.redeemInternal("the kept backup keys cannot be read", err)
	}
	if len(kept) == 0 {
		return control.ControlBackupKeysResult{Keys: []control.ControlBackupKey{}}, nil
	}
	open, err := s.backupKeyReader()
	if err != nil {
		return nil, s.redeemInternal("the key for the backup keys of other hosts cannot be used", err)
	}
	names, err := s.coupledNames()
	if err != nil {
		return nil, s.redeemInternal("the list of pairings cannot be used", err)
	}
	var keys []control.ControlBackupKey
	for _, k := range kept {
		name, coupled := names[k.HostKeyFingerprint]
		if a.Host == "" || a.Host == k.Host || a.Host == name {
			keys = append(keys, control.ControlBackupKey{Host: cmp.Or(name, k.Host), Fingerprint: k.HostKeyFingerprint, Coupled: coupled,
				Target: k.Target, KeptAt: k.KeptAt, Key: open(k)})
		}
	}
	slices.SortStableFunc(keys, func(a, b control.ControlBackupKey) int {
		return cmp.Or(cmp.Compare(a.Host, b.Host), cmp.Compare(a.Fingerprint, b.Fingerprint), cmp.Compare(a.Target, b.Target), b.KeptAt.Compare(a.KeptAt))
	})
	return boundBackupKeys(keys)
}

// boundBackupKeys is the answer with the first keys that fit into stationListBytes.
func boundBackupKeys(keys []control.ControlBackupKey) (control.ControlBackupKeysResult, error) {
	res := control.ControlBackupKeysResult{Keys: []control.ControlBackupKey{}}
	size := 0
	for _, k := range keys {
		raw, err := json.Marshal(k)
		if err != nil {
			return res, err
		}
		if size += len(raw) + 1; size > stationListBytes {
			res.More = true
			break
		}
		res.Keys = append(res.Keys, k)
	}
	return res, nil
}

// backupKeyReader returns what reads a kept key, empty for one that this station cannot read, which without its own
// key is each.
func (s *server) backupKeyReader() (func(pairings.BackupKey) string, error) {
	key, err := pairings.LoadEscrowKey(s.stateDir)
	if errors.Is(err, fs.ErrNotExist) {
		return func(pairings.BackupKey) string { return "" }, nil
	}
	if err != nil {
		return nil, err
	}
	return func(k pairings.BackupKey) string {
		plain, err := key.Open(k.Sealed, k.Target)
		if err != nil {
			s.log.Warn("a kept backup key cannot be read", "host", k.Host, "target", k.Target, "error", err.Error())
			return ""
		}
		return plain
	}, nil
}

// coupledNames are the names of the coupled hosts by the fingerprint of their host key.
func (s *server) coupledNames() (map[string]string, error) {
	store, err := pairings.Open(s.stateDir)
	if err != nil {
		return nil, err
	}
	list, err := store.List()
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, p := range list {
		names[p.HostKeyFingerprint] = stationquery.Name(p)
	}
	return names, nil
}
