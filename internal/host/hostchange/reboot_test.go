package hostchange

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// rebootExec stands in for the host: it notes what the journal and the audit log hold at the moment the restart
// is scheduled.
type rebootExec struct {
	j        *Journal
	audited  *[]AuditEntry
	calls    []string
	pending  int
	auditLen int
}

func (e *rebootExec) Run(_ context.Context, c Command) ([]byte, error) {
	e.calls = append(e.calls, c.Display())
	entries, err := e.j.List()
	if err != nil {
		return nil, err
	}
	for _, en := range entries {
		if en.Result == ResultPending {
			e.pending++
		}
	}
	e.auditLen = len(*e.audited)
	return nil, nil
}

func TestRebootIsJournaledBeforeItsCommandAndRecordedAfterwards(t *testing.T) {
	j, err := OpenJournal(filepath.Join(t.TempDir(), "host", "journal"), os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	var audited []AuditEntry
	ex := &rebootExec{j: j, audited: &audited}
	r := &Runner{Registry: Default(), Journal: j, Exec: ex, SudoUID: 1000,
		Now:    func() time.Time { return time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC) },
		Record: func(a AuditEntry) error { audited = append(audited, a); return nil }}

	res, err := r.Apply(context.Background(), ActionHostReboot, nil, nil)
	if err != nil || res.Entry.Result != ResultApplied || res.Warning != "" {
		t.Fatalf("%+v %v", res, err)
	}
	// The restart is scheduled a minute ahead, so that the entries below are complete before it happens.
	sameList(t, "executed", ex.calls, []string{"shutdown -r +1 'qhost: the host restarts to finish updates'"})
	sameList(t, "journaled", res.Entry.Commands, ex.calls)
	if ex.pending != 1 {
		t.Errorf("the journal held %d pending entries when the restart was scheduled, want 1", ex.pending)
	}
	if ex.auditLen != 0 || len(audited) != 1 || audited[0].Action != ActionHostReboot || audited[0].Reversible {
		t.Errorf("audit: %d entries at the command, then %+v", ex.auditLen, audited)
	}
	if res.Entry.Reversible || res.Entry.NotReversible == "" {
		t.Errorf("a restart must say why it cannot be undone: %+v", res.Entry)
	}
	if _, err := r.Undo(context.Background(), res.Entry.ID); err == nil || !strings.Contains(err.Error(), "cannot be undone") {
		t.Errorf("undo = %v", err)
	}
}

func TestRebootTakesNoArgument(t *testing.T) {
	if _, err := Default().Preview(ActionHostReboot, []string{"now"}); err == nil {
		t.Fatal("an argument was accepted")
	}
}
