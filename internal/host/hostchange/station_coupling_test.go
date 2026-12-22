package hostchange

import (
	"errors"
	"os"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/stationperms"
)

func couplingOf(t *testing.T, id string) string {
	t.Helper()
	mark, err := stationperms.Coupling(couplingsFile, uint32(os.Getuid()), id)
	if err != nil {
		t.Fatal(err)
	}
	return mark
}

// The marks end the grants a deploy service holds, so an undo must not bring an earlier one back.
func TestARemovalAndAnInvitationGiveTheStationANewMarkAndUndoKeepsIt(t *testing.T) {
	f, path := stationFixture(t, stationLine("desk", demoKeyA)+stationLine("lab", demoKeyB))
	before, _ := os.ReadFile(path)
	if couplingOf(t, "desk") != "" {
		t.Fatal("a station of an earlier release has a mark")
	}
	res := mustApply(t, f, ActionControlRemove, "desk")
	removed := couplingOf(t, "desk")
	if removed == "" || couplingOf(t, "lab") != "" {
		t.Fatalf("desk %q, lab %q", removed, couplingOf(t, "lab"))
	}
	if _, err := f.runner.Undo(t.Context(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	wantFile(t, path, string(before)) // an earlier release reads the same lines
	if couplingOf(t, "desk") != removed {
		t.Error("the undo changed the mark")
	}
	mustApply(t, f, ActionControlRemove, "desk")
	again := couplingOf(t, "desk")
	mustApply(t, f, ActionControlInvite, "desk", inviteNow().Add(MaxInviteLifetime/2).UTC().Format(inviteExpiryLayout), newBlob(t))
	if invited := couplingOf(t, "desk"); again == removed || invited == again || invited == "" {
		t.Errorf("marks %q, %q, %q", removed, again, invited)
	}
}

func TestMarksInDoubtKeepNobodyFromRemovingAStationButStopAnInvitation(t *testing.T) {
	f, path := stationFixture(t, stationLine("desk", demoKeyA))
	if err := os.WriteFile(couplingsFile, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	var r *RefusedError
	_, err := f.runner.Apply(t.Context(), ActionControlInvite, []string{"camp", inviteNow().Add(MaxInviteLifetime / 2).UTC().Format(inviteExpiryLayout), newBlob(t)}, nil)
	if !errors.As(err, &r) {
		t.Errorf("invited: %v", err)
	}
	wantFile(t, path, stationLine("desk", demoKeyA))
	mustApply(t, f, ActionControlRemove, "desk")
	wantFile(t, path, "")
	wantFile(t, couplingsFile, "{")
}
