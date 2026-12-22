package hostchange

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/stationperms"
)

var (
	demoTokenHost = "SHA256:" + strings.Repeat("H", 43)
	demoVoucher   = strings.Repeat("A", 86) + "=="
)

// ownServerFixture is permissionFixture with the arguments of an invitation of the station office for an own server.
func ownServerFixture(t *testing.T) (f *fileFixture, proposeFile string, args []string) {
	t.Helper()
	f, proposeFile, args = permissionFixture(t)
	return f, proposeFile, append(append(args, InviteKeepKeys, InviteOwnServer, demoTokenHost), stationperms.Groups()...)
}

func filePermissions(t *testing.T, id string) []stationperms.Permission {
	t.Helper()
	list, err := readPermissions()
	if err != nil {
		t.Fatal(err)
	}
	return slices.DeleteFunc(list, func(p stationperms.Permission) bool { return p.Station != id })
}

func TestAnInvitationForAnOwnServerStoresTheGroupsItShows(t *testing.T) {
	f, proposeFile, args := ownServerFixture(t)
	before, _ := os.ReadFile(proposeFile)
	res := mustApply(t, f, ActionControlInvite, args...)
	s := res.Entry.Sentence
	for _, g := range stationperms.Groups() {
		if !strings.Contains(s, g+" ("+strings.Join(stationperms.Actions(g), ", ")+")") {
			t.Errorf("the sentence lacks the group %s: %q", g, s)
		}
	}
	if !strings.Contains(s, "Whoever takes over this control station can do all of this on this host.") {
		t.Errorf("sentence %q", s)
	}
	wantFile(t, proposeFile, string(before)+InviteLine(args[0], args[1], args[2], StationRolePropose, true)+"\n")
	var want []stationperms.Permission
	for _, g := range stationperms.Groups() {
		want = append(want, stationperms.Permission{Station: "office", Group: g, Invitation: args[2], Host: demoTokenHost})
	}
	if got := filePermissions(t, "office"); !slices.Equal(got, want) {
		t.Fatalf("permissions %+v", got)
	}
	// Only the gate turns such an entry into one for a key, so nothing is allowed here.
	wantAllowed(t, "lab")
	if _, err := f.runner.Undo(t.Context(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	wantFile(t, proposeFile, string(before))
	wantAllowedFile(t, "lab")
}

func TestAnInvitationNeedsAnApprovalForEveryChangeUnlessItSaysOwnServer(t *testing.T) {
	f, _, args := permissionFixture(t)
	res := mustApply(t, f, ActionControlInvite, args...)
	if s := res.Entry.Sentence; !strings.Contains(s, "starts without a permission") || strings.Contains(s, "Own server") {
		t.Errorf("sentence %q", s)
	}
	wantAllowedFile(t, "lab")
}

func TestTheArgumentsForAnOwnServerAreChecked(t *testing.T) {
	_, _, args := ownServerFixture(t)
	base, group := args[:3], stationperms.GroupServices
	for name, tail := range map[string][]string{
		"role read":      {StationRoleRead, InviteOwnServer, demoTokenHost, group},
		"no group":       {StationRolePropose, InviteOwnServer, demoTokenHost},
		"no host":        {StationRolePropose, InviteOwnServer, group},
		"unknown group":  {StationRolePropose, InviteOwnServer, demoTokenHost, "access"},
		"group twice":    {StationRolePropose, InviteOwnServer, demoTokenHost, group, group},
		"wrong order":    {StationRolePropose, InviteOwnServer, demoTokenHost, group, InviteKeepKeys},
		"before the key": {InviteOwnServer, demoTokenHost, group},
	} {
		var ae *ArgumentError
		if _, err := planStationInvite(append(slices.Clone(base), tail...), nil); !errors.As(err, &ae) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestPairingKeepsTheVoucherAndASwapOfTheKeyDropsIt(t *testing.T) {
	f, proposeFile, args := ownServerFixture(t)
	mustApply(t, f, ActionControlInvite, args...)
	key, recipient := newBlob(t), newRecipient(t)
	for name, c := range map[string]struct{ role, voucher string }{"form": {StationRolePropose, "x"}, "role": {StationRoleRead, demoVoucher}} {
		var ae *ArgumentError
		if err := PairStation("office", key, c.role, "", c.voucher, inviteNowFixed); !errors.As(err, &ae) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := PairStation("office", key, StationRolePropose, recipient, demoVoucher, inviteNowFixed); err != nil {
		t.Fatal(err)
	}
	line := StationLinePrefix("office") + "ssh-ed25519 " + key + " role=propose escrow=" + recipient
	data, _ := os.ReadFile(proposeFile)
	if !strings.HasSuffix(string(data), "\n"+line+" voucher="+demoVoucher+"\n") {
		t.Fatalf("file %s", data)
	}
	if kept, err := keepingStations(); err != nil || !slices.Equal(kept, []keepingStation{{"office", recipient}}) {
		t.Errorf("the station keeps the backup keys: %v, %v", kept, err)
	}
	next := newBlob(t)
	if err := RekeyStation("office", next, StationRolePropose); err != nil {
		t.Fatal(err)
	}
	if data, _ = os.ReadFile(proposeFile); !strings.HasSuffix(string(data), "\n"+strings.Replace(line, key, next, 1)+"\n") {
		t.Fatalf("file %s", data)
	}
	mustApply(t, f, ActionControlRemove, "office")
	wantAllowedFile(t, "lab")
}

func TestAnInvitationThatEndedUnusedLeavesNothingBehind(t *testing.T) {
	f, _, args := ownServerFixture(t)
	mustApply(t, f, ActionControlInvite, args...)
	end := inviteNowFixed.Add(2 * time.Hour)
	if err := PairStation("office", newBlob(t), StationRolePropose, "", demoVoucher, end); !errors.Is(err, ErrNoInvitation) {
		t.Fatalf("redeemed after its end: %v", err)
	}
	if ids, err := SweepInvitations(end); err != nil || !slices.Equal(ids, []string{"office"}) {
		t.Fatalf("%v, %v", ids, err)
	}
	// Any later change of the permissions takes the rest along.
	mustApply(t, f, ActionPermissionAdd, "desk", stationperms.GroupServices, stationKey(t, "desk"))
	wantAllowedFile(t, "lab", "desk")
}

func TestAnotherInvitationOfTheIDReplacesThePermissions(t *testing.T) {
	f, _, args := ownServerFixture(t)
	mustApply(t, f, ActionControlInvite, args...)
	if _, err := SweepInvitations(inviteNowFixed.Add(2 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	again := slices.Clone(args)
	again[2] = newBlob(t)
	mustApply(t, f, ActionControlInvite, again...)
	for _, p := range filePermissions(t, "office") {
		if p.Invitation != again[2] {
			t.Errorf("permission of the earlier invitation: %+v", p)
		}
	}
	if _, err := SweepInvitations(inviteNowFixed.Add(2 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	mustApply(t, f, ActionControlInvite, args[:4]...)
	wantAllowedFile(t, "lab")
}

func TestAFailedInvitationForAnOwnServerLeavesNoPermission(t *testing.T) {
	f, proposeFile, args := ownServerFixture(t)
	before, _ := os.ReadFile(proposeFile)
	dir := permissionsFile[:strings.LastIndex(permissionsFile, "/")]
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	if os.WriteFile(dir+"/probe", nil, 0o600) == nil {
		t.Skip("the test runs with rights over every folder")
	}
	res, err := f.runner.Apply(t.Context(), ActionControlInvite, args, nil)
	if err != nil || res.Entry.Result != ResultRestored {
		t.Fatalf("%v, %+v", err, res.Entry)
	}
	wantFile(t, proposeFile, string(before))
	wantAllowedFile(t, "lab")
}

func TestAnInvitedStationCanLoseAGroupBeforeItIsCoupled(t *testing.T) {
	f, _, args := ownServerFixture(t)
	mustApply(t, f, ActionControlInvite, args...)
	mustApply(t, f, ActionPermissionRemove, "office", stationperms.GroupServices)
	if got := filePermissions(t, "office"); len(got) != len(stationperms.Groups())-1 {
		t.Fatalf("permissions %+v", got)
	}
}
