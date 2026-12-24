package hostchange

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/stationperms"
)

// askingLine is the line of a station of the role propose; an empty recipient keeps no backup keys.
func askingLine(id, blob, recipient string) string {
	return stationLineOf(id, blob, StationRolePropose, recipient) + "\n"
}

func TestAnAdmissionAddsExactlyTheKeyItShowsAndUndoTakesItBack(t *testing.T) {
	recipient := newRecipient(t)
	for _, role := range []string{StationRoleRead, StationRolePropose} {
		for _, keep := range []string{"", recipient} {
			propose := askingLine("office", newBlob(t), newRecipient(t))
			f, readFile, proposeFile, _ := rolesFixture(t, "", propose)
			a := Admission{ID: "laptop", Role: role, Key: newBlob(t), By: "office", Recipient: keep}
			res := mustApply(t, f, ActionControlAdmit, a.Args()...)
			for _, want := range []string{"WARNING", "laptop", a.Fingerprint(), "the role " + role, "office", keep, StationKeysPath(role)} {
				if !strings.Contains(res.Entry.Sentence, want) {
					t.Errorf("the sentence lacks %q: %s", want, res.Entry.Sentence)
				}
			}
			line := StationLinePrefix("laptop") + "ssh-ed25519 " + a.Key + " " + StationComment(role, keep) + "\n"
			want := map[string]string{readFile: "", proposeFile: propose}
			want[StationKeysPath(role)] += line
			for path, content := range want {
				wantFile(t, path, content)
			}
			if _, err := f.runner.Undo(t.Context(), res.Entry.ID); err != nil {
				t.Fatal(err)
			}
			wantFile(t, readFile, "")
			wantFile(t, proposeFile, propose)
		}
	}
}

func TestAnAdmittedDeviceGetsNoPermissionAndStaysWhenTheAskingStationGoes(t *testing.T) {
	f, _, proposeFile, _ := rolesFixture(t, "", askingLine("office", newBlob(t), ""))
	mustApply(t, f, ActionPermissionAdd, "office", stationperms.GroupServices, stationKey(t, "office"))
	before, err := stationperms.Coupling(couplingsFile, uint32(stationKeysOwner), "lab")
	if err != nil {
		t.Fatal(err)
	}
	a := Admission{ID: "lab", Role: StationRolePropose, Key: newBlob(t), By: "office"}
	mustApply(t, f, ActionControlAdmit, a.Args()...)
	if got := allowed(t); !slices.Equal(got, []string{"office"}) {
		t.Fatalf("allowed %v", got)
	}
	if mark, err := stationperms.Coupling(couplingsFile, uint32(stationKeysOwner), "lab"); err != nil || mark == before {
		t.Fatalf("the coupling was not renewed: %q, %v", mark, err)
	}
	mustApply(t, f, ActionControlRemove, "office")
	wantFile(t, proposeFile, a.line()+"\n")
}

func TestAnAdmissionIsRefusedUnlessTheAskingStationMayAndNameAndKeyAreNew(t *testing.T) {
	key, other := newBlob(t), newBlob(t)
	office := askingLine("office", newBlob(t), "")
	invite, inviteKey := proposeInvite(t, "tablet", inviteNowFixed)
	args := Admission{ID: "laptop", Role: StationRoleRead, Key: key, By: "office"}
	keeps, named, taken := args, args, args
	keeps.Recipient, named.ID, taken.Key = newRecipient(t), "tablet", inviteKey
	for name, c := range map[string]struct {
		read, propose string
		args          Admission
		want          string
	}{
		"asking station removed":      {"", askingLine("desk", other, ""), args, "not coupled"},
		"asking station of role read": {readLine("office", other), "", args, "not coupled"},
		"asking station twice":        {"", office + askingLine("office", other, ""), args, "not coupled"},
		"asking station only invited": {"", InviteLine("office", inviteNowFixed.Format(inviteExpiryLayout), other, StationRolePropose, false) + "\n", args, "not coupled"},
		"asking line by hand":         {"", stationLine("office", "ssh-ed25519 "+other+" by hand"), args, "not usable"},
		"name of a station":           {readLine("laptop", other), office, args, "already a control station"},
		"name of an invitation":       {"", office + invite, named, "already a control station"},
		"key of a station":            {"", office + askingLine("desk", key, ""), args, "holds the key"},
		"key of an invitation":        {"", office + invite, taken, "holds the key"},
		"backup keys not allowed":     {"", office, keeps, "keeps no backup keys"},
	} {
		t.Run(name, func(t *testing.T) {
			f, readFile, proposeFile, _ := rolesFixture(t, c.read, c.propose)
			wantRefused(t, f, c.want, ActionControlAdmit, c.args.Args()...)
			// The step refuses the same by itself, for a file that changed after the check.
			if err := runStationAdmit(c.args.Args(), systemFileOps); err == nil {
				t.Error("the step added the device")
			}
			wantFile(t, readFile, c.read)
			wantFile(t, proposeFile, c.propose)
		})
	}
}

func TestAnAdmissionTrustsNoKeyFileThatOthersCanChange(t *testing.T) {
	office := askingLine("office", newBlob(t), "")
	f, _, proposeFile, _ := rolesFixture(t, "", office)
	if err := os.Chmod(proposeFile, 0o666); err != nil {
		t.Fatal(err)
	}
	a := Admission{ID: "laptop", Role: StationRoleRead, Key: newBlob(t), By: "office"}
	wantRefused(t, f, "changed by others than root", ActionControlAdmit, a.Args()...)
}

func TestAnAdmissionNeedsTheAccountOfItsRole(t *testing.T) {
	f, readFile, _, _ := rolesFixture(t, "", askingLine("office", newBlob(t), ""))
	if err := os.RemoveAll(filepath.Dir(readFile)); err != nil {
		t.Fatal(err)
	}
	a := Admission{ID: "laptop", Role: StationRoleRead, Key: newBlob(t), By: "office"}
	wantRefused(t, f, "is not set up", ActionControlAdmit, a.Args()...)
}

func TestTheArgumentsOfAnAdmissionAreCheckedStrictly(t *testing.T) {
	good := Admission{ID: "laptop", Role: StationRolePropose, Key: newBlob(t), By: "office", Recipient: newRecipient(t)}.Args()
	if a, err := ParseAdmission(good); err != nil || !slices.Equal(a.Args(), good) {
		t.Fatalf("%+v, %v", a, err)
	}
	with := func(i int, v string) []string { a := slices.Clone(good); a[i] = v; return a }
	for name, args := range map[string][]string{
		"none": nil, "too few": good[:3], "too many": append(slices.Clone(good), "x"),
		"name with a line": with(0, "laptop\nx"), "name with a quote": with(0, `lap"top`), "long name": with(0, strings.Repeat("a", 33)), "capitals": with(0, "Laptop"),
		"own name": with(0, "office"), "higher role": with(1, "admin"), "no role": with(1, ""),
		"no key": with(2, "AAAA"), "key with options": with(2, good[2]+" x"), "asking": with(3, "of fice"), "recipient": with(4, "age1x"),
	} {
		var ae *ArgumentError
		if _, err := planStationAdmit(args, nil); !errors.As(err, &ae) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestOnlyACoupledStationOfTheRoleProposeProposes(t *testing.T) {
	line := askingLine("office", newBlob(t), "")
	_, _, proposeFile, _ := rolesFixture(t, readLine("reader", newBlob(t)), line)
	if err := RequireProposingStation("office"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"reader", "gone", ""} {
		if err := RequireProposingStation(id); err == nil || !strings.Contains(err.Error(), "not coupled") {
			t.Errorf("station %q: %v", id, err)
		}
	}
	if err := os.Chmod(proposeFile, 0o666); err != nil {
		t.Fatal(err)
	}
	if err := RequireProposingStation("office"); err == nil || !strings.Contains(err.Error(), "changed by others") {
		t.Errorf("a key file that others can change: %v", err)
	}
}
