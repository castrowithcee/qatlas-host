package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
	"github.com/castrowithcee/qatlas-host/internal/pairtoken"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
)

func TestControlInviteKeepsTheBackupKeysUnlessToldNotTo(t *testing.T) {
	f := newChangeFixture(t, 0)
	useInviteHost(t, true)
	for i, c := range []struct {
		args []string
		tail []string
	}{
		{nil, []string{"read", hostchange.InviteKeepKeys}},
		{[]string{"--role", "propose"}, []string{"propose", hostchange.InviteKeepKeys}},
		{[]string{"--keep-backup-keys=false"}, nil},
		{[]string{"--role", "propose", "--keep-backup-keys=false"}, []string{"propose"}},
	} {
		code, _, errOut := run(t, append([]string{"control", "invite", "--id", "office", "--confirm"}, c.args...)...)
		if code != 0 || len(f.w.calls) != i+1 {
			t.Fatalf("%v: code %d, stderr %q, ran %d", c.args, code, errOut, len(f.w.calls))
		}
		if got := strings.Fields(f.w.calls[i])[4:]; strings.Join(got, " ") != strings.Join(c.tail, " ") {
			t.Errorf("%v: arguments after the key %v, want %v", c.args, got, c.tail)
		}
	}
}

func TestTheActionsAndStationkeysAgreeOnTheRecipientOfALine(t *testing.T) {
	key, err := keyescrow.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range control.StationAccounts() {
		inv := stationkeys.Invitation{ID: "office", Expires: time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC), Key: "AAAAexample", Role: a.Role, KeepKeys: true}
		if got := hostchange.InviteLine("office", inv.Expires.Format(stationkeys.ExpiryLayout), inv.Key, a.Role, true); got != inv.Line() {
			t.Errorf("the action writes %q, stationkeys %q", got, inv.Line())
		}
		for _, to := range []string{"", key.Recipient()} {
			k := stationkeys.Key{ID: "office", Type: "ssh-ed25519", Key: "AAAAexample", Comment: hostchange.StationComment(a.Role, to)}
			if got, ok := k.Paired(a.Role); !ok || got != to {
				t.Errorf("role %s, recipient %q: read as %q, %v", a.Role, to, got, ok)
			}
		}
	}
}

func TestRedeemSaysWhetherThisHostKeepsTheBackupKeys(t *testing.T) {
	asRoot(t)
	for keeps, want := range map[bool]string{true: "This host keeps the keys", false: "keeps no backup keys"} {
		var got json.RawMessage
		startFakeHostService(t, redeemHandlers(control.RedeemResult{ID: "office", Role: pairtoken.RoleRead, KeepsBackupKeys: keeps}, &got))
		useControllingTerminal(t, false)
		code, out, errOut := runWithStdin(t, inventedToken(t)+"\n", "control", "redeem", "--stdin", "--output", "json")
		if code != 0 || decode(t, out)["keeps_backup_keys"] != keeps || !strings.Contains(errOut, want) {
			t.Errorf("%v: code %d, stdout %s, stderr %q", keeps, code, out, errOut)
		}
	}
}

func TestControlListSaysWhoKeepsTheBackupKeys(t *testing.T) {
	useHostFixture(t, 1000)
	startFakeService(t, fakeHandlers{})
	startFakeHostService(t, fakeHandlers{control.StationListCommand: func(json.RawMessage) any {
		return control.StationListResult{Stations: []control.StationInfo{{ID: "office", KeepsBackupKeys: true}, {ID: "quiet"}}}
	}})
	code, out, errOut := run(t, "control", "list", "--output", "json")
	flat := strings.NewReplacer(" ", "", "\n", "").Replace(out)
	if code != 0 || strings.Count(flat, `"keeps_backup_keys":true`) != 1 || strings.Count(flat, `"keeps_backup_keys":false`) != 1 {
		t.Fatalf("code %d, stdout %s, stderr %q", code, out, errOut)
	}
}
