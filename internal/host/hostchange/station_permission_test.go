package hostchange

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/stationperms"
)

// permissionFixture has the stations desk and lab of the role propose, alpha of the role read, and a permission of
// lab that no change of desk may touch.
func permissionFixture(t *testing.T) (f *fileFixture, proposeFile string, args []string) {
	t.Helper()
	f, _, proposeFile, args = rolesFixture(t, stationLine("alpha", "ssh-ed25519 "+newBlob(t)),
		stationLine("desk", "ssh-ed25519 "+newBlob(t)+" role=propose")+stationLine("lab", "ssh-ed25519 "+newBlob(t)+" role=propose"))
	mustApply(t, f, ActionPermissionAdd, "lab", stationperms.GroupServices, stationKey(t, "lab"))
	return f, proposeFile, args
}

func mustApply(t *testing.T, f *fileFixture, id string, args ...string) Result {
	t.Helper()
	res, err := f.runner.Apply(t.Context(), id, args, nil)
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%s %v: %v, %+v", id, args, err, res.Entry)
	}
	return res
}

// stationKey is the fingerprint of the key of the station id, as the station shows it.
func stationKey(t *testing.T, id string) string {
	t.Helper()
	key, err := proposingStationKey(id)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func wantRefused(t *testing.T, f *fileFixture, want, id string, args ...string) {
	t.Helper()
	var refused *RefusedError
	if _, err := f.runner.Apply(t.Context(), id, args, nil); !errors.As(err, &refused) || !strings.Contains(err.Error(), want) {
		t.Errorf("%s %v: %v, want a refusal with %q", id, args, err, want)
	}
}

// allowed returns the ids of the stations that may restart a service with the key they hold now.
func allowed(t *testing.T) []string {
	t.Helper()
	list, err := readPermissions()
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, id := range []string{"alpha", "desk", "lab", "office"} {
		if key, err := proposingStationKey(id); err == nil && stationperms.Allowed(list, id, key, ActionServiceRestart, inviteNowFixed) {
			out = append(out, id)
		}
	}
	return out
}

func wantAllowed(t *testing.T, ids ...string) {
	t.Helper()
	if got := allowed(t); !slices.Equal(got, ids) {
		t.Fatalf("allowed %v, want %v", got, ids)
	}
}

func TestAPermissionIsAddedAndRemovedWithJournalAndUndo(t *testing.T) {
	f, _, _ := permissionFixture(t)
	wantAllowed(t, "lab")
	key := stationKey(t, "desk")
	res := mustApply(t, f, ActionPermissionAdd, "desk", stationperms.GroupServices, key, inviteNowFixed.Format(stationperms.DateLayout))
	if s := res.Entry.Sentence; !strings.Contains(s, key) || !strings.Contains(s, ActionServiceRestart) || !strings.Contains(s, "ends with the day") {
		t.Errorf("sentence %q", s)
	}
	if info, err := os.Stat(permissionsFile); err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("%v, %v", info, err)
	}
	wantAllowed(t, "desk", "lab")
	if _, err := f.runner.Undo(t.Context(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	wantAllowed(t, "lab")

	mustApply(t, f, ActionPermissionAdd, "desk", stationperms.GroupServices, stationKey(t, "desk"))
	res = mustApply(t, f, ActionPermissionRemove, "desk", stationperms.GroupServices)
	wantAllowed(t, "lab")
	if _, err := f.runner.Undo(t.Context(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	wantAllowed(t, "desk", "lab")
}

func TestTheFirstPermissionMakesTheFileAndItsUndoRemovesIt(t *testing.T) {
	f, _, _, _ := rolesFixture(t, "", stationLine("desk", "ssh-ed25519 "+newBlob(t)))
	res := mustApply(t, f, ActionPermissionAdd, "desk", stationperms.GroupServices, stationKey(t, "desk"))
	if _, err := f.runner.Undo(t.Context(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(permissionsFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the file is still there: %v", err)
	}
}

func TestAPermissionIsRefusedWithoutAStationOfTheRolePropose(t *testing.T) {
	f, proposeFile, _ := permissionFixture(t)
	group, desk, lab := stationperms.GroupServices, stationKey(t, "desk"), stationKey(t, "lab")
	wantRefused(t, f, "has the role read", ActionPermissionAdd, "alpha", group, desk)
	wantRefused(t, f, "no control station office", ActionPermissionAdd, "office", group, desk)
	wantRefused(t, f, "is over", ActionPermissionAdd, "desk", group, desk, inviteNowFixed.AddDate(0, 0, -1).Format(stationperms.DateLayout))
	wantRefused(t, f, "has this permission already", ActionPermissionAdd, "lab", group, lab)
	wantRefused(t, f, "has no permission", ActionPermissionRemove, "desk", group)
	for _, args := range [][]string{nil, {"desk"}, {"desk", group}, {"desk", group, inviteNowFixed.Format(stationperms.DateLayout)}, {"desk", group, desk[:20]}, {"Desk", group, desk},
		{"desk", "access", desk}, {"desk", group, desk, "tomorrow"}, {"desk", group, desk, "2030-01-02", "x"}} {
		var ae *ArgumentError
		if _, err := f.runner.Apply(t.Context(), ActionPermissionAdd, args, nil); !errors.As(err, &ae) {
			t.Errorf("%v: %v", args, err)
		}
	}
	data, err := os.ReadFile(proposeFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(proposeFile, append(data, stationLine("desk", "ssh-ed25519 "+newBlob(t))...), 0o644); err != nil {
		t.Fatal(err)
	}
	wantRefused(t, f, "no single line", ActionPermissionAdd, "desk", group, desk)
	if err := os.Chmod(proposeFile, 0o664); err != nil {
		t.Fatal(err)
	}
	wantRefused(t, f, "can be changed by others", ActionPermissionAdd, "desk", group, desk)
	wantAllowedFile(t, "lab")
}

// wantAllowedFile compares the stations named in the file of the permissions.
func wantAllowedFile(t *testing.T, ids ...string) {
	t.Helper()
	list, err := readPermissions()
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, p := range list {
		got = append(got, p.Station)
	}
	if !slices.Equal(got, ids) {
		t.Fatalf("the file names %v, want %v", got, ids)
	}
}

func TestAStepRefusesAKeyTheStationNoLongerHas(t *testing.T) {
	_, _, _ = permissionFixture(t)
	other, _ := proposingStationKey("lab")
	if err := runPermissionAdd([]string{"desk", stationperms.GroupServices, other}); err == nil {
		t.Fatal("the permission was given for a key of another station")
	}
	wantAllowedFile(t, "lab")
}

func TestRemovingAStationRemovesItsPermissionsAndUndoDoesNotBringThemBack(t *testing.T) {
	f, proposeFile, _ := permissionFixture(t)
	mustApply(t, f, ActionPermissionAdd, "desk", stationperms.GroupServices, stationKey(t, "desk"))
	before, _ := os.ReadFile(proposeFile)
	res := mustApply(t, f, ActionControlRemove, "desk")
	wantAllowedFile(t, "lab")
	undo, err := f.runner.Undo(t.Context(), res.Entry.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(undo.Entry.Sentence, "has no permission then") {
		t.Errorf("sentence %q", undo.Entry.Sentence)
	}
	wantFile(t, proposeFile, string(before))
	wantAllowed(t, "lab")
}

// failClear fails the step that takes the permissions of a station.
type failClear struct{ stationWorld }

func (w failClear) Run(ctx context.Context, c Command) ([]byte, error) {
	if c.Argv[0] == stepPermissionsClear {
		return nil, errors.New("no space left on device")
	}
	return w.stationWorld.Run(ctx, c)
}

func TestARemovalWhosePermissionsStayBringsTheStationBack(t *testing.T) {
	f, proposeFile, _ := permissionFixture(t)
	before, _ := os.ReadFile(proposeFile)
	f.runner.Exec = failClear{stationWorld{f.fileWorld}}
	res, err := f.runner.Apply(t.Context(), ActionControlRemove, []string{"lab"}, nil)
	if err != nil || res.Entry.Result != ResultRestored {
		t.Fatalf("%v, %+v", err, res.Entry)
	}
	wantFile(t, proposeFile, string(before))
	wantAllowed(t, "lab")
}

func TestAnUnusableFileOfPermissionsKeepsNoStationFromBeingRemoved(t *testing.T) {
	f, proposeFile, args := permissionFixture(t)
	if err := os.WriteFile(permissionsFile, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	wantRefused(t, f, "cannot be used", ActionPermissionAdd, "desk", stationperms.GroupServices, stationKey(t, "desk"))
	wantRefused(t, f, "cannot be used", ActionPermissionRemove, "lab", stationperms.GroupServices)
	wantRefused(t, f, "cannot be used", ActionControlInvite, args...)
	res := mustApply(t, f, ActionControlRemove, "lab")
	if !strings.Contains(res.Warning, "cannot be used") {
		t.Errorf("warning %q", res.Warning)
	}
	if data, _ := os.ReadFile(proposeFile); strings.Contains(string(data), "serve lab") {
		t.Fatal("the station is still there")
	}
	wantFile(t, permissionsFile, "{")
}

func TestAnInvitationUnderAnUsedIDStartsWithoutPermissions(t *testing.T) {
	f, proposeFile, args := permissionFixture(t)
	// The line of lab is deleted by hand, so its permission stays behind, and the same key pairs again.
	data, _ := os.ReadFile(proposeFile)
	desk, lab, _ := strings.Cut(string(data), "\n")
	if err := os.WriteFile(proposeFile, []byte(desk+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	blob := strings.Fields(strings.TrimPrefix(lab, StationLinePrefix("lab")))[1]
	args[0] = "lab"
	mustApply(t, f, ActionControlInvite, args...)
	if err := PairStation("lab", blob, StationRolePropose, "", "", inviteNowFixed); err != nil {
		t.Fatal(err)
	}
	wantAllowed(t)
	wantAllowedFile(t)
}

func TestASwapOfTheKeyEndsThePermission(t *testing.T) {
	_, _, _ = permissionFixture(t)
	if err := RekeyStation("lab", newBlob(t), StationRolePropose); err != nil {
		t.Fatal(err)
	}
	wantAllowed(t)
	wantAllowedFile(t, "lab")
}

// The host service can swap the key it holds of a station through the root helper at any moment.
func TestAKeySwappedOnThisHostGetsNoPermission(t *testing.T) {
	f, _, _ := permissionFixture(t)
	args := []string{"desk", stationperms.GroupServices, stationKey(t, "desk")}
	plan, err := f.runner.Registry.Preview(ActionPermissionAdd, args)
	if err != nil || !strings.Contains(plan.Sentence, args[2]) {
		t.Fatalf("%q, %v", plan.Sentence, err)
	}
	if err := RekeyStation("desk", newBlob(t), StationRolePropose); err != nil {
		t.Fatal(err)
	}
	var refused *RefusedError
	if _, err := plan.Capture(t.Context()); !errors.As(err, &refused) {
		t.Errorf("the plan of the preview: %v", err)
	}
	if _, err := f.runner.Registry.Preview(ActionPermissionAdd, args); !errors.As(err, &refused) || !strings.Contains(err.Error(), "qhost control allowed") {
		t.Errorf("the next preview: %v", err)
	}
	wantRefused(t, f, "another key", ActionPermissionAdd, args...)
	if err := runPermissionAdd(args); err == nil {
		t.Error("the step ran")
	}
	wantAllowedFile(t, "lab")
}

func TestAPermissionWithoutTheKeyOfTheStationSaysWhereItComesFrom(t *testing.T) {
	_, _, _ = permissionFixture(t)
	_, err := planPermissionAdd([]string{"desk", stationperms.GroupServices}, nil)
	var ae *ArgumentError
	if !errors.As(err, &ae) || !strings.Contains(err.Error(), "'qhost control allowed' there") || strings.Contains(err.Error(), stationKey(t, "desk")) {
		t.Fatalf("%v", err)
	}
}

func TestAPreviewWithoutTheKeyFileShowsTheGivenKey(t *testing.T) {
	_, _, _, _ = rolesFixture(t, "", "")
	key := "SHA256:" + strings.Repeat("A", 43)
	plan, err := planPermissionAdd([]string{"desk", stationperms.GroupServices, key}, nil)
	if err != nil || plan.Commands[0].Argv[3] != key {
		t.Fatalf("%+v, %v", plan, err)
	}
	if _, err := os.Lstat(filepath.Dir(permissionsFile)); err != nil {
		t.Fatal(err)
	}
}
