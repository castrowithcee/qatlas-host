package hostchange

import (
	"errors"
	"testing"
)

func TestNoteRepairJournalsAndRecordsWithoutUndo(t *testing.T) {
	f := newFixture(t, false)
	e, err := f.runner.NoteRepair(RepairNote{FindingID: "deploy-rule", Sentence: "Fix the rule.", Commands: []string{"systemd-tmpfiles --create x"}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.journal.Get(e.ID)
	if err != nil || got.Action != ActionDoctorFix || got.Result != ResultApplied || got.Reversible || got.Args[0] != "deploy-rule" {
		t.Fatalf("entry %+v, error %v", got, err)
	}
	if len(f.audited) != 1 || f.audited[0].ID != e.ID || f.audited[0].Action != ActionDoctorFix || f.audited[0].Result != ResultApplied {
		t.Fatalf("audited %+v", f.audited)
	}
	if _, err := f.runner.Undo(t.Context(), e.ID); err == nil {
		t.Error("a repair of the doctor can be undone")
	}
}

func TestNoteRepairOfAFailedRepairAndWithoutTheHostService(t *testing.T) {
	f := newFixture(t, false)
	f.runner.Record = func(AuditEntry) error { return errors.New("the host service is not running") }
	e, err := f.runner.NoteRepair(RepairNote{FindingID: "transitions.x", Sentence: "s", Error: "boom"})
	if err == nil || e.Result != ResultFailed {
		t.Fatalf("entry %+v, error %v", e, err)
	}
	if got, gerr := f.journal.Get(e.ID); gerr != nil || got.Error != "boom" {
		t.Errorf("journal %+v, error %v", got, gerr)
	}
}
