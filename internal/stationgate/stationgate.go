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
	return Gate{Home: account.Home(), Permissions: stationperms.FilePath, Now: time.Now, HostKeys: HostKeys}
}

// HostKeys are the host keys of the SSH server of this host by its configuration, which only root can read.
func HostKeys(ctx context.Context) ([]string, error) {
	out, err := sshdinfo.Config(ctx)
	if err != nil {
		return nil, err
	}
	return sshdinfo.HostKeys(out, 0), nil
}

// UsualHostKeys are the host keys in the files the SSH server uses unless its configuration names others, for a service
// that is not root. On a host that names others none matches, and no order runs.
func UsualHostKeys(context.Context) ([]string, error) { return sshdinfo.UsualHostKeys(0), nil }

// Check returns the order in data if a control station of the role propose signed it for this host, it has not ended
// and a permission of that station covers its action. The caller refuses a number it has seen before.
func (g Gate) Check(ctx context.Context, data []byte) (stationorder.Order, error) {
	order, err := g.Open(ctx, data)
	if err != nil {
		return stationorder.Order{}, err
	}
	if allowed, err := g.Allowed(order.Station, order.Action); err != nil {
		return stationorder.Order{}, err
	} else if !allowed {
		return stationorder.Order{}, ErrNotAllowed
	}
	return order, nil
}

// Open is Check without the permission: whether the station may give the order is still open.
func (g Gate) Open(ctx context.Context, data []byte) (stationorder.Order, error) {
	keys, _, err := g.keys()
	if err != nil {
		return stationorder.Order{}, err
	}
	return stationorder.Verifier{
		Key: func(station string) ssh.PublicKey { return keyOf(keys, station) },
		Host: func(fingerprint string) (bool, error) {
			own, err := g.HostKeys(ctx)
			return slices.Contains(own, fingerprint), err
		},
		Now: g.Now,
	}.Open(data)
}

// Allowed reports whether a permission of the control station of the role propose covers action right now.
func (g Gate) Allowed(station, action string) (bool, error) {
	keys, _, err := g.keys()
	if err != nil {
		return false, err
	}
	list, err := stationperms.Read(g.Permissions, g.Owner)
	if err != nil {
		return false, err
	}
	for i := range list {
		list[i] = vouched(list[i], keys)
	}
	return stationperms.Allowed(list, station, fingerprint(keyOf(keys, station)), action, g.Now()), nil
}

// Key returns the SHA256 fingerprint of the key by which this host checks the orders of the control station, empty when no
// single one of the role propose has the id.
func (g Gate) Key(station string) (string, error) {
	keys, _, err := g.keys()
	if err != nil {
		return "", err
	}
	return fingerprint(keyOf(keys, station)), nil
}

// The states of a permission; only StateValid allows anything.
const (
	StateValid   = "valid"
	StateExpired = "expired"
	// StateKeyChanged: the station holds another key than the one the permission is for.
	StateKeyChanged = "key-changed"
	// StateNotCoupled: no single station of that id has the role propose.
	StateNotCoupled = "not-coupled"
	// StateInvited: the permission came with an invitation that can still be redeemed.
	StateInvited = "invited"
	// StateOff: the station has no permission for the group; only Groups returns it.
	StateOff = "off"
)

// Held is a permission with its state right now. Key is also set for one of an invitation whose voucher holds.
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
	keys, invs, err := g.keys()
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	out := make([]Held, len(list))
	for i, p := range list {
		p = vouched(p, keys)
		out[i] = Held{p, StateValid}
		switch key := fingerprint(keyOf(keys, p.Station)); {
		case key == "" && g.redeemable(p, invs):
			out[i].State = StateInvited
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

// Groups returns every group of this version, sorted, with what the station holds of it right now; a group without a
// permission has StateOff.
func (g Gate) Groups(station string) ([]Held, error) {
	list, err := g.List()
	if err != nil {
		return nil, err
	}
	out := []Held{}
	for _, group := range stationperms.Groups() {
		h := Held{stationperms.Permission{Station: station, Group: group}, StateOff}
		if i := slices.IndexFunc(list, func(o Held) bool { return o.Same(h.Permission) }); i >= 0 {
			h = list[i]
		}
		out = append(out, h)
	}
	return out, nil
}

// redeemable reports whether the invitation p came with can still be redeemed.
func (g Gate) redeemable(p stationperms.Permission, invs []stationkeys.Invitation) bool {
	return slices.ContainsFunc(invs, func(inv stationkeys.Invitation) bool {
		return inv.ID == p.Station && inv.Key == p.Invitation && inv.Expires.After(g.Now())
	})
}

// vouched sets the key of a permission of an invitation to the one the station holds now, if the invitation vouched for
// exactly this key. The voucher is in the key file, where the host service can have the root helper write one, so it
// counts for nothing but its signature.
func vouched(p stationperms.Permission, keys []stationkeys.Key) stationperms.Permission {
	if p.Invitation == "" {
		return p
	}
	if line, key := stationOf(keys, p.Station); key != nil &&
		stationorder.Vouched(p.Invitation, p.Host, p.Station, line.Key, line.Voucher(control.StationRolePropose)) {
		p.Key = fingerprint(key)
	}
	return p
}

// keys returns the stations and invitations of the role propose. Its folders are checked too, since whoever writes one
// of them could put an earlier key file back.
func (g Gate) keys() ([]stationkeys.Key, []stationkeys.Invitation, error) {
	for _, path := range []string{g.Home, filepath.Join(g.Home, ".ssh")} {
		dir, err := stationperms.OpenFolder(path, g.Owner)
		if err != nil {
			return nil, nil, err
		}
		_ = dir.Close()
	}
	return stationkeys.Read(g.Home, control.StationRolePropose, g.Owner)
}

// keyOf is the key of stationOf.
func keyOf(keys []stationkeys.Key, id string) ssh.PublicKey {
	_, key := stationOf(keys, id)
	return key
}

// stationOf returns the line and the ssh-ed25519 key of the station with the id, a nil key unless exactly one line holds
// the id.
func stationOf(keys []stationkeys.Key, id string) (stationkeys.Key, ssh.PublicKey) {
	var found []stationkeys.Key
	for _, k := range keys {
		if k.ID == id {
			found = append(found, k)
		}
	}
	if len(found) != 1 || found[0].Type != ssh.KeyAlgoED25519 || !stationkeys.ValidEd25519(found[0].Key) {
		return stationkeys.Key{}, nil
	}
	blob, err := base64.StdEncoding.DecodeString(found[0].Key)
	if err != nil {
		return stationkeys.Key{}, nil
	}
	pub, err := ssh.ParsePublicKey(blob)
	if err != nil {
		return stationkeys.Key{}, nil
	}
	return found[0], pub
}

func fingerprint(key ssh.PublicKey) string {
	if key == nil {
		return ""
	}
	return ssh.FingerprintSHA256(key)
}
