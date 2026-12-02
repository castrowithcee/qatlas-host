package hostchange

import (
	"errors"
	"fmt"
)

// ActionDoctorFix is the action of the journal entry of a repair that 'qhost doctor --fix' ran.
const ActionDoctorFix = "doctor.fix"

const notReversibleRepair = "a repair of the doctor brings the host to the state of this release and keeps no previous state"

// RepairNote is a repair the doctor already ran.
type RepairNote struct {
	// FindingID is the finding the repair was for.
	FindingID string
	Sentence  string
	Commands  []string
	// Error is empty when the repair succeeded.
	Error string
}

// NoteRepair writes a journal entry for a repair that already ran, without a previous state, and hands it to
// the audit log. An error means the journal entry is missing or the audit log did not take it; the repair stands
// either way.
func (r *Runner) NoteRepair(n RepairNote) (Entry, error) {
	unlock, err := r.Journal.Lock()
	if err != nil {
		return Entry{}, err
	}
	defer unlock()
	now := r.Now().UTC()
	id, err := newID(now)
	if err != nil {
		return Entry{}, err
	}
	e := Entry{
		ID: id, Time: now, Action: ActionDoctorFix, Args: []string{n.FindingID}, Sentence: n.Sentence, Commands: n.Commands,
		Result: ResultApplied, SudoUID: r.SudoUID, Reversible: false, NotReversible: notReversibleRepair, Check: CheckNone,
	}
	if n.Error != "" {
		e.Result, e.Error = ResultFailed, n.Error
	}
	if err := r.Journal.Write(e); err != nil {
		return e, fmt.Errorf("write the journal: %w", err)
	}
	var problems []error
	if err := r.Journal.Prune(KeepEntries); err != nil {
		problems = append(problems, fmt.Errorf("the journal could not be pruned: %w", err))
	}
	if r.Record != nil {
		audit := AuditEntry{ID: e.ID, Time: e.Time, Action: e.Action, Sentence: e.Sentence, Commands: e.Commands, Result: e.Result, SudoUID: e.SudoUID}
		if err := r.Record(audit); err != nil {
			problems = append(problems, fmt.Errorf("the audit entry is missing: %w", err))
		}
	}
	return e, errors.Join(problems...)
}
