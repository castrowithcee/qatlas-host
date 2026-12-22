package stationgate

import (
	"encoding/base64"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
	"github.com/castrowithcee/qatlas-host/internal/stationorder"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
)

// invited is a world whose station desk has its permission from an invitation instead.
type invited struct {
	*world
	single ssh.Signer
	line   stationkeys.Invitation
}

func newInvited(t *testing.T) invited {
	t.Helper()
	w := newWorld(t)
	single := newSigner(t)
	line := stationkeys.Invitation{ID: "desk", Expires: w.now.Add(time.Hour), Key: blobOf(single), Role: control.StationRolePropose}
	w.permit(stationperms.Permission{Station: "desk", Group: group, Invitation: line.Key, Host: w.pairing.HostKeyFingerprint})
	w.couple(line.Line() + "\n")
	return invited{w, single, line}
}

func blobOf(key ssh.Signer) string {
	return base64.StdEncoding.EncodeToString(key.PublicKey().Marshal())
}

func (w invited) own() ssh.Signer {
	w.t.Helper()
	keys, err := pairings.LoadKeys(w.station)
	if err != nil {
		w.t.Fatal(err)
	}
	return keys.Current
}

func (w invited) voucher(single ssh.Signer, host, id string, key ssh.Signer) string {
	w.t.Helper()
	v, err := stationorder.Vouch(single, host, id, blobOf(key))
	if err != nil {
		w.t.Fatal(err)
	}
	return v
}

// redeem writes the line pairing makes of the invitation for key.
func (w invited) redeem(key ssh.Signer, voucher string) {
	w.t.Helper()
	comment := stationkeys.RoleComment(control.StationRolePropose)
	if voucher != "" {
		comment += " voucher=" + voucher
	}
	w.couple(stationkeys.Key{ID: "desk", Type: ssh.KeyAlgoED25519, Key: blobOf(key), Comment: comment}.Line() + "\n")
}

func TestARedeemedInvitationGivesItsGroupsToTheKeyItVouchedFor(t *testing.T) {
	w := newInvited(t)
	data := w.order("service.restart", "nginx.service")
	w.refused("before the pairing", data, stationorder.ErrStation)
	if s := w.state(); s != StateInvited {
		t.Errorf("state %s", s)
	}
	w.redeem(w.own(), w.voucher(w.single, w.pairing.HostKeyFingerprint, "desk", w.own()))
	w.accepted(data)
	w.refused("an action of no group", w.order("service.stop", "nginx.service"), ErrNotAllowed)
	list, err := w.gate.Groups("desk")
	if err != nil || len(list) != len(stationperms.Groups()) {
		t.Fatalf("%+v, %v", list, err)
	}
	for _, h := range list {
		state, key := StateOff, ""
		if h.Group == "services" {
			state, key = StateValid, pairings.Fingerprint(w.own())
		}
		if h.State != state || h.Key != key {
			t.Errorf("%+v", h)
		}
	}
}

// The host service passes the pairing on, so whoever took it over can hand the root helper any key and any voucher.
func TestAKeyWithoutTheVoucherOfTheInvitationGetsNothing(t *testing.T) {
	w := newInvited(t)
	thief, host := newSigner(t), w.pairing.HostKeyFingerprint
	real := w.voucher(w.single, host, "desk", w.own())
	for name, voucher := range map[string]string{
		"no voucher":                   "",
		"the voucher of the station":   real,
		"signed by the thief":          w.voucher(thief, host, "desk", thief),
		"signed for another id":        w.voucher(w.single, host, "lab", thief),
		"signed for another host":      w.voucher(w.single, pairings.Fingerprint(thief), "desk", thief),
		"a mark that is not a voucher": "x",
	} {
		w.redeem(thief, voucher)
		w.refused(name, w.sign(thief, "desk", "service.restart", "nginx.service"), ErrNotAllowed)
		if s := w.state(); s != StateKeyChanged {
			t.Errorf("%s: state %s", name, s)
		}
	}
	// The key of the invitation itself is no key of the station either.
	w.redeem(w.single, real)
	w.refused("the single-use key", w.sign(w.single, "desk", "service.restart", "nginx.service"), ErrNotAllowed)
	w.redeem(w.own(), "")
	w.refused("the station without its voucher", w.order("service.restart", "nginx.service"), ErrNotAllowed)
}

func TestAnotherInvitationOfTheSameIDGivesNothing(t *testing.T) {
	w := newInvited(t)
	next := newSigner(t)
	w.redeem(w.own(), w.voucher(next, w.pairing.HostKeyFingerprint, "desk", w.own()))
	w.refused("voucher of a later invitation", w.order("service.restart", "nginx.service"), ErrNotAllowed)
	line := w.line
	line.Key = blobOf(next)
	w.couple(line.Line() + "\n")
	if s := w.state(); s != StateNotCoupled {
		t.Errorf("state %s", s)
	}
}

func TestAnInvitationThatEndedIsNoPermission(t *testing.T) {
	w := newInvited(t)
	w.now = w.line.Expires
	if s := w.state(); s != StateNotCoupled {
		t.Errorf("state %s", s)
	}
	w.couple()
	if s := w.state(); s != StateNotCoupled {
		t.Errorf("state after the sweep %s", s)
	}
}

func TestGroupsNamesEveryGroupAlsoWithoutAPermission(t *testing.T) {
	w := newWorld(t)
	for id, want := range map[string]string{"desk": StateValid, "lab": StateOff} {
		list, err := w.gate.Groups(id)
		if err != nil || len(list) != len(stationperms.Groups()) {
			t.Fatalf("%s: %+v, %v", id, list, err)
		}
		for i, h := range list {
			state := want
			if h.Group != "services" {
				state = StateOff
			}
			if h.Station != id || h.Group != stationperms.Groups()[i] || h.State != state {
				t.Errorf("%s: %+v", id, h)
			}
		}
	}
}

func TestAVoucherCountsForTheKeyOfItsOwnReadingOnly(t *testing.T) {
	w := newInvited(t)
	comment := stationkeys.RoleComment(control.StationRolePropose) + " voucher=" + w.voucher(w.single, w.pairing.HostKeyFingerprint, "desk", w.own())
	real := stationkeys.Key{ID: "desk", Type: ssh.KeyAlgoED25519, Key: blobOf(w.own()), Comment: comment}.Line() + "\n"
	thief := newSigner(t)
	w.couple(line("desk", thief))
	w.swapping(real)
	w.refused("signed with a key that was in the file for a moment", w.sign(thief, "desk", "service.restart", "nginx.service"), ErrNotAllowed)
}
