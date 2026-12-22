package hostchange

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
)

func newRecipient(t *testing.T) string {
	t.Helper()
	k, err := keyescrow.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	return k.Recipient()
}

// keepInvite is an invitation line that lets the station keep the backup keys, with its newline.
func keepInvite(t *testing.T, id, role string) string {
	t.Helper()
	return InviteLine(id, inviteNowFixed.Add(time.Hour).Format(inviteExpiryLayout), newBlob(t), role, true) + "\n"
}

func TestAnInvitationThatKeepsTheBackupKeysSaysSoInItsSentenceAndLine(t *testing.T) {
	for _, role := range []string{StationRoleRead, StationRolePropose} {
		f, readFile, proposeFile, args := rolesFixture(t, "", "")
		path := map[string]string{StationRoleRead: readFile, StationRolePropose: proposeFile}[role]
		args = []string{args[0], args[1], args[2], role, InviteKeepKeys}
		res, err := f.runner.Apply(t.Context(), ActionControlInvite, args, nil)
		if err != nil {
			t.Fatal(err)
		}
		if s := res.Entry.Sentence; !strings.Contains(s, "keeps the keys of the backup targets of this host") || !strings.Contains(s, "nor the access to it. Other lines") {
			t.Errorf("sentence %q", s)
		}
		wantFile(t, path, InviteLine(args[0], args[1], args[2], role, true)+"\n")
		if got, _ := os.ReadFile(path); !strings.HasSuffix(string(got), " role="+role+" escrow=yes\n") {
			t.Errorf("line %q", got)
		}
		if _, err := f.runner.Undo(t.Context(), res.Entry.ID); err != nil {
			t.Fatal(err)
		}
		wantFile(t, path, "")
	}
}

func TestTheArgumentForTheBackupKeysIsTakenInItsPlaceOnly(t *testing.T) {
	_, _, _, args := rolesFixture(t, "", "")
	var ae *ArgumentError
	for _, tail := range [][]string{{InviteKeepKeys}, {"read", "yes"}, {"read", InviteKeepKeys, "x"}, {InviteKeepKeys, "read"}} {
		if _, err := planStationInvite(append(slices.Clone(args[:3]), tail...), nil); !errors.As(err, &ae) {
			t.Errorf("%v: %v", tail, err)
		}
	}
	// A station may have this id.
	if got, keep := cutKeepKeys(stepStationRemove, []string{InviteKeepKeys}); keep || len(got) != 1 {
		t.Errorf("the removal of the station %s: %v, %v", InviteKeepKeys, got, keep)
	}
}

func TestPairingTakesTheRecipientOnlyWithAnInvitationThatAllowsIt(t *testing.T) {
	plain, _ := inviteAt(t, "plain", inviteNowFixed.Add(time.Hour))
	before := keepInvite(t, "office", StationRoleRead) + plain + keepInvite(t, "older", StationRoleRead)
	_, path := stationFixture(t, before)
	to, key, older := newRecipient(t), newBlob(t), newBlob(t)
	if err := PairStation("plain", newBlob(t), StationRoleRead, to, "", inviteNowFixed); !errors.Is(err, ErrNoInvitation) {
		t.Fatalf("an invitation without the backup keys: %v", err)
	}
	var ae *ArgumentError
	for _, bad := range []string{"yes", strings.ToUpper(to), to + " x", to + "\n"} {
		if err := PairStation("office", key, StationRoleRead, bad, "", inviteNowFixed); !errors.As(err, &ae) {
			t.Errorf("recipient %q: %v", bad, err)
		}
	}
	wantFile(t, path, before)
	if err := PairStation("office", key, StationRoleRead, to, "", inviteNowFixed); err != nil {
		t.Fatal(err)
	}
	// A station of an earlier release names no recipient.
	if err := PairStation("older", older, StationRoleRead, "", "", inviteNowFixed); err != nil {
		t.Fatal(err)
	}
	wantFile(t, path, stationLine("office", "ssh-ed25519 "+key+" role=read escrow="+to)+plain+readLine("older", older))
}

func TestRekeyKeepsTheRecipientOfTheBackupKeys(t *testing.T) {
	to, key := newRecipient(t), newBlob(t)
	line := func(id, blob, comment string) string { return stationLine(id, "ssh-ed25519 "+blob+" "+comment) }
	rest := line("marked", newBlob(t), "role=read escrow=yes") + line("other", newBlob(t), "role=propose escrow="+to)
	_, path := stationFixture(t, line("office", newBlob(t), "role=read escrow="+to)+rest)
	if err := RekeyStation("office", key, StationRoleRead); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"marked", "other"} {
		if err := RekeyStation(id, newBlob(t), StationRoleRead); !errors.Is(err, ErrNotRekeyable) {
			t.Errorf("%s: %v", id, err)
		}
	}
	wantFile(t, path, line("office", key, "role=read escrow="+to)+rest)
}

func TestTheSweepRemovesAnExpiredInvitationThatKeepsTheBackupKeys(t *testing.T) {
	_, path := stationFixture(t, keepInvite(t, "late", StationRoleRead))
	if removed, err := SweepInvitations(inviteNowFixed.Add(time.Hour)); err != nil || !slices.Equal(removed, []string{"late"}) {
		t.Fatalf("removed %v, %v", removed, err)
	}
	wantFile(t, path, "")
}
