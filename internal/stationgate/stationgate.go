// Package stationgate decides on the host whether an order of a control station runs without an approval. It trusts
// only files that root alone writes: the key file of the role propose, the permissions and the host keys. It runs and
// changes nothing; the plan of the action keeps its own protection rules.
package stationgate

import (
	"context"
	"encoding/base64"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/sshdinfo"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
	"github.com/castrowithcee/qatlas-host/internal/stationorder"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
)

// ErrNotAllowed refuses a valid order whose action no permission of its station covers right now.
var ErrNotAllowed = errors.New("the host does not allow the control station this action without an approval")

// Gate reads the files at every call, so that a permission or a station that was removed counts at the next order.
type Gate struct {
	// Home is the home of the account of the role propose, which holds the key file of its stations.
	Home string
	// Permissions is the file of the permissions.
	Permissions string
	// Owner must own the files and their folders.
	Owner uint32
	// HostKeys returns the SHA256 fingerprints of the host keys of this host.
	HostKeys func(context.Context) ([]string, error)
	Now      func() time.Time
}

// System is the gate of this host.
func System() Gate {
	account, _ := control.StationAccountOf(control.StationRolePropose)
	return Gate{Home: account.Home(), Permissions: stationperms.FilePath, Now: time.Now,
		HostKeys: func(ctx context.Context) ([]string, error) {
			out, err := sshdinfo.Config(ctx)
			if err != nil {
				return nil, err
			}
			return sshdinfo.HostKeys(out, 0), nil
		}}
}

// Check returns the order in data if a control station of the role propose signed it for this host, it has not ended
// and a permission of that station covers its action. The caller refuses a number it has seen before.
func (g Gate) Check(ctx context.Context, data []byte) (stationorder.Order, error) {
	keys, err := g.keys()
	if err != nil {
		return stationorder.Order{}, err
	}
	order, err := stationorder.Verifier{
		Key: func(station string) ssh.PublicKey { return keyOf(keys, station) },
		Host: func(fingerprint string) (bool, error) {
			own, err := g.HostKeys(ctx)
			return slices.Contains(own, fingerprint), err
		},
		Now: g.Now,
	}.Open(data)
	if err != nil {
		return stationorder.Order{}, err
	}
	list, err := stationperms.Read(g.Permissions, g.Owner)
	if err != nil {
		return stationorder.Order{}, err
	}
	if !stationperms.Allowed(list, order.Station, fingerprint(keyOf(keys, order.Station)), order.Action, g.Now()) {
		return stationorder.Order{}, ErrNotAllowed
	}
	return order, nil
}

// The states of a permission; only StateValid allows anything.
const (
	StateValid   = "valid"
	StateExpired = "expired"
	// StateKeyChanged: the station holds another key than the one the permission is for.
	StateKeyChanged = "key-changed"
	// StateNotCoupled: no single station of that id has the role propose.
	StateNotCoupled = "not-coupled"
)

// Held is a permission with its state right now.
type Held struct {
	stationperms.Permission
	State string
}

// List returns every permission in the file with its state, in the order of the file.
func (g Gate) List() ([]Held, error) {
	list, err := stationperms.Read(g.Permissions, g.Owner)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	keys, err := g.keys()
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	out := make([]Held, len(list))
	for i, p := range list {
		out[i] = Held{p, StateValid}
		switch key := fingerprint(keyOf(keys, p.Station)); {
		case key == "":
			out[i].State = StateNotCoupled
		case key != p.Key:
			out[i].State = StateKeyChanged
		case p.Expired(g.Now()):
			out[i].State = StateExpired
		}
	}
	return out, nil
}

// keys returns the stations of the role propose. Its folders are checked too, since whoever writes one of them could
// put an earlier key file back.
func (g Gate) keys() ([]stationkeys.Key, error) {
	for _, path := range []string{g.Home, filepath.Join(g.Home, ".ssh")} {
		dir, err := stationperms.OpenFolder(path, g.Owner)
		if err != nil {
			return nil, err
		}
		_ = dir.Close()
	}
	keys, _, err := stationkeys.Read(g.Home, control.StationRolePropose, g.Owner)
	return keys, err
}

// keyOf returns the ssh-ed25519 key of the station with the id, nil unless exactly one line holds the id.
func keyOf(keys []stationkeys.Key, id string) ssh.PublicKey {
	var found []stationkeys.Key
	for _, k := range keys {
		if k.ID == id {
			found = append(found, k)
		}
	}
	if len(found) != 1 || found[0].Type != ssh.KeyAlgoED25519 || !stationkeys.ValidEd25519(found[0].Key) {
		return nil
	}
	blob, err := base64.StdEncoding.DecodeString(found[0].Key)
	if err != nil {
		return nil
	}
	pub, err := ssh.ParsePublicKey(blob)
	if err != nil {
		return nil
	}
	return pub
}

func fingerprint(key ssh.PublicKey) string {
	if key == nil {
		return ""
	}
	return ssh.FingerprintSHA256(key)
}
