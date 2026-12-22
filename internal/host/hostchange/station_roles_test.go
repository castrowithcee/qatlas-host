package hostchange

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// rolesFixture is inviteFixture with the key file of the role propose holding propose.
func rolesFixture(t *testing.T, read, propose string) (f *fileFixture, readFile, proposeFile string, args []string) {
	t.Helper()
	f, readFile, args = inviteFixture(t, read)
	proposeFile = StationKeysPath(StationRolePropose)
	mkdir(t, filepath.Dir(proposeFile), 0o755)
	if err := os.WriteFile(proposeFile, []byte(propose), 0o644); err != nil {
		t.Fatal(err)
	}
	return f, readFile, proposeFile, append(args, StationRolePropose)
}

func proposeInvite(t *testing.T, id string, expires time.Time) (line, blob string) {
	t.Helper()
	blob = newBlob(t)
	return InviteLine(id, expires.UTC().Format(inviteExpiryLayout), blob, StationRolePropose, false) + "\n", blob
}

func wantFile(t *testing.T, path, want string) {
	t.Helper()
	if got, err := os.ReadFile(path); err != nil || string(got) != want {
		t.Fatalf("%s: %v\n%s\nwant:\n%s", path, err, got, want)
	}
}

func TestAnInvitationOfTheRoleProposeGoesIntoItsOwnFileAndUndoTakesItBack(t *testing.T) {
	read, propose := stationLine("alpha", demoKeyA), stationLine("beta", demoKeyB)
	f, readFile, proposeFile, args := rolesFixture(t, read, propose)
	res, err := f.runner.Apply(t.Context(), ActionControlInvite, args, nil)
	if err != nil {
		t.Fatal(err)
	}
	if s := res.Entry.Sentence; !strings.Contains(s, proposeFile) || !strings.Contains(s, "(propose role,") {
		t.Errorf("sentence %q", s)
	}
	line := `restrict,expiry-time="` + args[1] + `",command="/usr/local/bin/qhost control pair office" ssh-ed25519 ` + args[2] + " role=propose\n"
	wantFile(t, proposeFile, propose+line)
	if _, err := f.runner.Undo(t.Context(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	wantFile(t, proposeFile, propose)
	wantFile(t, readFile, read)
}

func TestTheRoleReadIsTheDefaultAndKeepsItsCommandAndSentence(t *testing.T) {
	_, readFile, _, args := rolesFixture(t, "", "")
	for _, a := range [][]string{args[:3], append(slices.Clone(args[:3]), StationRoleRead)} {
		p, err := planStationInvite(a, nil)
		if err != nil || !slices.Equal(p.Commands[0].Argv, []string{"station-invite", args[0], args[1], args[2]}) ||
			!strings.Contains(p.Sentence, "added to the key file "+readFile+". ") || !strings.Contains(p.Sentence, "(read role, no shell, no other command)") {
			t.Fatalf("%v: %+v, %v", a, p, err)
		}
	}
	var ae *ArgumentError
	if _, err := planStationInvite(append(slices.Clone(args[:3]), "admin"), nil); !errors.As(err, &ae) {
		t.Fatalf("another role: %v", err)
	}
}

func TestAnIDOrAKeyOfOneRoleIsRefusedForTheOther(t *testing.T) {
	known := newBlob(t)
	read := stationLine("alpha", "ssh-ed25519 "+known)
	propose, _ := proposeInvite(t, "desk", inviteNowFixed.Add(time.Hour))
	f, readFile, proposeFile, args := rolesFixture(t, read, propose)
	for name, a := range map[string][]string{
		"station of read for propose":    {"alpha", args[1], args[2], StationRolePropose},
		"invitation of propose for read": {"desk", args[1], args[2]},
		"key of read for propose":        {"office", args[1], known, StationRolePropose},
		"key of read for read":           {"office", args[1], known},
	} {
		var r *RefusedError
		if _, err := f.runner.Apply(t.Context(), ActionControlInvite, a, nil); !errors.As(err, &r) {
			t.Errorf("%s: %v", name, err)
		}
		// The step checks again, for a file that changed after the plan.
		if err := runStationStepWith(Command{Argv: append([]string{stepStationInvite}, a...)}, f.ops()); err == nil {
			t.Errorf("%s: the step accepts", name)
		}
	}
	if err := PairStation("desk", known, StationRolePropose, "", "", inviteNowFixed); !errors.Is(err, ErrKeyInUse) {
		t.Errorf("pairing with a key of the other file: %v", err)
	}
	wantFile(t, readFile, read)
	wantFile(t, proposeFile, propose)
}

func TestPairingAndSwapStayInTheFileOfTheRole(t *testing.T) {
	line, _ := proposeInvite(t, "desk", inviteNowFixed.Add(time.Hour))
	other := newBlob(t)
	read := readLine("office", other)
	_, readFile, proposeFile, _ := rolesFixture(t, read, line)
	key := newBlob(t)
	if err := PairStation("desk", key, StationRoleRead, "", "", inviteNowFixed); !errors.Is(err, ErrNoInvitation) {
		t.Fatalf("an invitation of propose paired as read: %v", err)
	}
	if err := PairStation("desk", key, StationRolePropose, "", "", inviteNowFixed); err != nil {
		t.Fatal(err)
	}
	wantFile(t, proposeFile, stationLine("desk", "ssh-ed25519 "+key+" role=propose"))
	for name, c := range map[string]struct {
		id, key, role string
		want          error
	}{
		"as read":               {"desk", newBlob(t), StationRoleRead, ErrNotRekeyable},
		"read as propose":       {"office", newBlob(t), StationRolePropose, ErrNotRekeyable},
		"key of the other file": {"desk", other, StationRolePropose, ErrKeyInUse},
	} {
		if err := RekeyStation(c.id, c.key, c.role); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	next := newBlob(t)
	if err := RekeyStation("desk", next, StationRolePropose); err != nil {
		t.Fatal(err)
	}
	wantFile(t, proposeFile, stationLine("desk", "ssh-ed25519 "+next+" role=propose"))
	wantFile(t, readFile, read)
	if err := PairStation("desk", newBlob(t), "admin", "", "", inviteNowFixed); err == nil {
		t.Fatal("another role has a key file")
	}
}

func TestAnInvitationThatNamesTheOtherRoleCountsNowhere(t *testing.T) {
	wrongInRead, _ := proposeInvite(t, "desk", inviteNowFixed.Add(time.Hour))
	wrongInPropose, _ := inviteAt(t, "office", inviteNowFixed.Add(-time.Hour))
	_, readFile, proposeFile, _ := rolesFixture(t, wrongInRead, wrongInPropose)
	for _, c := range [][2]string{{"desk", StationRoleRead}, {"desk", StationRolePropose}, {"office", StationRolePropose}} {
		if err := PairStation(c[0], newBlob(t), c[1], "", "", inviteNowFixed.Add(-2*time.Hour)); !errors.Is(err, ErrNoInvitation) {
			t.Errorf("%v: %v", c, err)
		}
	}
	if removed, err := SweepInvitations(inviteNowFixed.Add(2 * time.Hour)); err != nil || removed != nil {
		t.Errorf("swept %v, %v", removed, err)
	}
	wantFile(t, readFile, wrongInRead)
	wantFile(t, proposeFile, wrongInPropose)
}

func TestTheSweepCleansBothFilesAndRecordsWhatItRemovedWhenOneFails(t *testing.T) {
	late, _ := inviteAt(t, "late", inviteNowFixed)
	desk, _ := proposeInvite(t, "desk", inviteNowFixed)
	keep := stationLine("beta", demoKeyB)
	_, readFile, proposeFile, _ := rolesFixture(t, late, desk+keep)
	removed, err := SweepInvitations(inviteNowFixed)
	if err != nil || !slices.Equal(removed, []string{"late", "desk"}) {
		t.Fatalf("removed %v, %v", removed, err)
	}
	wantFile(t, readFile, "")
	wantFile(t, proposeFile, keep)

	if err := os.Remove(readFile); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(proposeFile, readFile); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(proposeFile, []byte(desk), 0o644); err != nil {
		t.Fatal(err)
	}
	if removed, err := SweepInvitations(inviteNowFixed); err != nil || !slices.Equal(removed, []string{"desk"}) {
		t.Fatalf("with a failing file: removed %v, %v", removed, err)
	}
	if _, err := SweepInvitations(inviteNowFixed); err == nil {
		t.Fatal("the failure of one file is never told")
	}
}

func TestTheRemovalFindsTheFileOfTheStationAndUndoBringsItBack(t *testing.T) {
	read, propose := stationLine("alpha", demoKeyA), stationLine("desk", demoKeyB)
	f, readFile, proposeFile, _ := rolesFixture(t, read, propose)
	res, err := f.runner.Apply(t.Context(), ActionControlRemove, []string{"desk"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if s := res.Entry.Sentence; !strings.Contains(s, "station desk (role propose)") || !strings.Contains(s, proposeFile) || strings.Contains(s, "once more") {
		t.Errorf("sentence %q", s)
	}
	wantFile(t, proposeFile, "")
	if _, err := f.runner.Undo(t.Context(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	wantFile(t, proposeFile, propose)
	wantFile(t, readFile, read)

	p, err := planStationRemove([]string{"alpha"}, nil)
	if err != nil || !slices.Equal(p.Commands[0].Argv, []string{"station-remove", "alpha"}) ||
		!strings.HasPrefix(p.Sentence, "Remove the control station alpha: its lines leave the key file "+readFile+",") {
		t.Fatalf("plan for read = %+v, %v", p, err)
	}
}

func TestTheRemovalTellsThatAKeyFileCannotBeRead(t *testing.T) {
	f, readFile, proposeFile, _ := rolesFixture(t, "", "")
	if err := os.Remove(proposeFile); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(readFile, proposeFile); err != nil {
		t.Fatal(err)
	}
	if _, err := f.runner.Apply(t.Context(), ActionControlRemove, []string{"desk"}, nil); err == nil || !strings.Contains(err.Error(), proposeFile+" is a link") {
		t.Fatalf("err = %v", err)
	}
}

func TestTheRemovalOfAnIDInBothFilesSaysThatOneStays(t *testing.T) {
	_, _, proposeFile, _ := rolesFixture(t, stationLine("twin", demoKeyA), stationLine("twin", demoKeyB))
	p, err := planStationRemove([]string{"twin"}, nil)
	if err != nil || !strings.HasSuffix(p.Sentence, "The key file "+proposeFile+" holds lines of this id too, which stay; remove it once more for them.") {
		t.Fatalf("sentence %q, %v", p.Sentence, err)
	}
}
