package pairings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-kit/configfile"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
)

const (
	// BackupKeysFile holds, in the state folder of the host service, the backup keys this instance keeps of its
	// coupled hosts, each as the host encrypted it. It is apart from the pairings, so that it outlives one: a key is
	// needed just when its host is lost.
	BackupKeysFile = "control-backup-keys.json"
	// backupKeysSchema is the format number of control-backup-keys.json.
	backupKeysSchema = 1
	// maxKeysPerTarget and maxTargetsPerHost bound what one host can make this instance keep.
	maxKeysPerTarget  = 10
	maxTargetsPerHost = 64
)

// BackupKey is one key of a backup target of a host, which HostKeyFingerprint identifies and Host names as it was
// called then. Sealed is what Key.Open of the key of LoadEscrowKey reads.
type BackupKey struct {
	Host               string    `json:"host"`
	HostKeyFingerprint string    `json:"host_key_fingerprint"`
	Target             string    `json:"target"`
	Sealed             string    `json:"sealed"`
	KeptAt             time.Time `json:"kept_at"`
}

type backupKeysDoc struct {
	Schema int         `json:"schema"`
	Keys   []BackupKey `json:"keys"`
}

func openBackupKeys(stateDir string) (*configfile.Store[backupKeysDoc], error) {
	path := filepath.Join(stateDir, BackupKeysFile)
	return configfile.NewStore(path, configfile.Codec[backupKeysDoc]{
		Validate: func(d backupKeysDoc) error {
			for _, k := range d.Keys {
				if k.HostKeyFingerprint == "" || k.Target == "" || k.Sealed == "" || len(k.Sealed) > keyescrow.MaxSealed {
					return fmt.Errorf("%s is damaged", path)
				}
			}
			return formatnum.Check(path, "schema", d.Schema, backupKeysSchema)
		},
		Encode: func(d backupKeysDoc) ([]byte, error) { return json.MarshalIndent(d, "", "  ") },
		Decode: func(b []byte) (backupKeysDoc, error) {
			var d backupKeysDoc
			if err := formatnum.CheckJSON(path, "schema", b, backupKeysSchema); err != nil {
				return d, err
			}
			return d, strictDecode(b, &d)
		},
	})
}

// BackupKeys returns the kept keys in the order they came.
func BackupKeys(stateDir string) ([]BackupKey, error) {
	st, err := openBackupKeys(stateDir)
	if err != nil {
		return nil, err
	}
	d, _, err := st.LoadVersioned()
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return d.Keys, err
}

// KeepBackupKeys keeps what the host called host with the key fingerprint sent: sealed keys by target. It returns since
// when each key is kept, and for a target without one the reason. A host that somebody took over must not destroy the
// key of an older backup, so a new key of a target comes beside the older ones, nothing is ever dropped or replaced,
// and past the bounds nothing is added. Without anything new the file is not written.
func KeepBackupKeys(stateDir string, key keyescrow.Key, host, fingerprint string, sealed map[string]string, now time.Time) (kept map[string]time.Time, problems map[string]error, err error) {
	st, err := openBackupKeys(stateDir)
	if err != nil {
		return nil, nil, err
	}
	add := func(d backupKeysDoc) backupKeysDoc {
		d.Schema, d.Keys = backupKeysSchema, slices.Clone(d.Keys)
		kept, problems = map[string]time.Time{}, map[string]error{}
		for _, target := range slices.Sorted(maps.Keys(sealed)) {
			at, err := d.add(key, BackupKey{Host: host, HostKeyFingerprint: fingerprint, Target: target, Sealed: sealed[target], KeptAt: now.UTC()})
			if err != nil {
				problems[target] = err
			} else {
				kept[target] = at
			}
		}
		return d
	}
	old, _, err := st.LoadVersioned()
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, err
	}
	if next := add(old); len(next.Keys) == len(old.Keys) {
		return kept, problems, nil
	}
	if _, err := st.Update(func(d backupKeysDoc) (backupKeysDoc, error) { return add(d), nil }); err != nil {
		return nil, nil, err
	}
	return kept, problems, nil
}

// add appends k unless the same key is there, and returns since when it is kept.
func (d *backupKeysDoc) add(key keyescrow.Key, k BackupKey) (time.Time, error) {
	plain, err := key.Open(k.Sealed, k.Target)
	if err != nil {
		return time.Time{}, err
	}
	targets, same := map[string]bool{}, 0
	for _, o := range d.Keys {
		if o.HostKeyFingerprint != k.HostKeyFingerprint {
			continue
		}
		targets[o.Target] = true
		if o.Target != k.Target {
			continue
		}
		same++
		if o.Sealed == k.Sealed {
			return o.KeptAt, nil
		}
		if held, err := key.Open(o.Sealed, o.Target); err == nil && held == plain {
			return o.KeptAt, nil
		}
	}
	if same >= maxKeysPerTarget {
		return time.Time{}, fmt.Errorf("this instance keeps %d other keys of the target already", same)
	}
	if !targets[k.Target] && len(targets) >= maxTargetsPerHost {
		return time.Time{}, fmt.Errorf("this instance keeps keys of %d other targets of the host already", len(targets))
	}
	d.Keys = append(d.Keys, k)
	return k.KeptAt, nil
}
