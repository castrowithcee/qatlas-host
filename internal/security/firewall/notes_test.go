package firewall

import (
	"slices"
	"testing"
)

func TestNotesCarryAFixedCodeAndTheEnglishText(t *testing.T) {
	var r Report
	r.AddNotes(Note{Code: NoteNeedsRoot}, Note{Code: NoteEngineFailed, Args: []string{"system", "timed out"}})
	if len(r.Items) != 2 || r.Items[0].Code != NoteNeedsRoot || r.Items[1].Code != NoteEngineFailed || !slices.Equal(r.Items[1].Args, []string{"system", "timed out"}) {
		t.Fatalf("items %v", r.Items)
	}
	want := []string{NeedsRootNote, "the deploy service of the system engine could not be asked (timed out), so its container ports are not shown"}
	if !slices.Equal(r.Notes, want) {
		t.Fatalf("notes %q, want %q", r.Notes, want)
	}
}

func TestEveryNoteCodeHasText(t *testing.T) {
	for _, c := range []string{NotePlesk, NoteUFWOff, NoteNoneNoRoot, NoteHandLoaded, NoteNone, NoteNeedsRoot, NoteUnsupported, NoteRulesFailed,
		NoteNoServices, NoteNoDeploy, NoteEngineFailed, NotePortsFailed, NoteBareEngines, NoteContainersInactive} {
		if noteText[c] == "" {
			t.Errorf("note %q has no text", c)
		}
	}
}
