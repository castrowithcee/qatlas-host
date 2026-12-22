// Package hostrestore plans the steps that bring a host back from a snapshot of a backup: the entries of each step
// with their effect before anything changes, the choice of a person among them and the result afterwards. The
// description of the old server is foreign input: it is read strictly (backupcompare.Parse) and every text from it
// that is no checked name is masked. The changes themselves are actions of the host changes, which check all of it
// again.
package hostrestore

import (
	"errors"
	"fmt"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/backupcompare"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostdescription"
)

// State says how an entry relates to this server.
type State string

// The states of an entry.
const (
	// New is not here and can be set up.
	New State = "new"
	// Present is here already and stays as it is.
	Present State = "present"
	// Unusable is never taken over, for the reason of the entry.
	Unusable State = "unusable"
)

// Entry is one thing of a step. ID names it for the choice and is the argument of the action of the step.
type Entry struct {
	ID, Kind, Name, Detail string
	State                  State
	// Selected says that the step takes a new entry over.
	Selected bool
	Reason   string
}

// Selection is the choice of a person: entries to leave out and entries to take that are left out by default.
type Selection struct {
	Skip []string `json:"skip,omitempty"`
	Add  []string `json:"add,omitempty"`
}

// Apply returns the entries with the choice. It refuses an ID that no entry has and adding an unusable one.
func (s Selection) Apply(entries []Entry) ([]Entry, error) {
	out := slices.Clone(entries)
	find := func(id string) (int, error) {
		if i := slices.IndexFunc(out, func(e Entry) bool { return e.ID == id }); i >= 0 {
			return i, nil
		}
		return 0, fmt.Errorf("the snapshot has no entry %q", backupcompare.Mask(id))
	}
	for _, id := range s.Add {
		i, err := find(id)
		if err != nil {
			return nil, err
		}
		if out[i].State == Unusable {
			return nil, fmt.Errorf("%s cannot be taken over: %s", out[i].ID, out[i].Reason)
		}
		out[i].Selected = true
	}
	for _, id := range s.Skip {
		i, err := find(id)
		if err != nil {
			return nil, err
		}
		out[i].Selected, out[i].Reason = false, "left out by you"
	}
	return out, nil
}

// Chosen are the IDs of the entries that the action of the step gets.
func Chosen(entries []Entry) []string {
	var ids []string
	for _, e := range entries {
		if e.State == New && e.Selected {
			ids = append(ids, e.ID)
		}
	}
	return ids
}

// Action is the action of a step with the arguments that take the chosen entries over.
func Action(id, target, snapshot string, entries []Entry) []string {
	return append([]string{id, target, snapshot}, Chosen(entries)...)
}

// Choose is the choice that makes exactly the entries with these ids chosen, compared with what the step presets.
func Choose(preset []Entry, ids []string) Selection {
	var s Selection
	for _, e := range preset {
		switch want := slices.Contains(ids, e.ID); {
		case e.State != New || want == e.Selected:
		case want:
			s.Add = append(s.Add, e.ID)
		default:
			s.Skip = append(s.Skip, e.ID)
		}
	}
	return s
}

// Result is what became of one entry: Status is hostchange.RestoreApplied, RestorePresent or RestoreSkipped.
type Result struct {
	ID     string `json:"id"`
	Kind   string `json:"kind,omitempty"`
	Name   string `json:"name,omitempty"`
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

// Results joins the entries with the outcomes of the action.
func Results(entries []Entry, outcomes []hostchange.RestoreOutcome) []Result {
	got := map[string]hostchange.RestoreOutcome{}
	for _, o := range outcomes {
		got[o.ID] = o
	}
	out := make([]Result, len(entries))
	for i, e := range entries {
		r := Result{ID: e.ID, Kind: e.Kind, Name: e.Name, Status: hostchange.RestoreSkipped, Reason: e.Reason}
		o, ran := got[e.ID]
		switch {
		case ran:
			r.Status, r.Reason = o.Status, o.Reason
		case e.State == Present:
			r.Status = hostchange.RestorePresent
		case e.State == New && e.Selected:
			r.Reason = "the step did not reach it"
		}
		out[i] = r
	}
	return out
}

// ErrNoDescription marks a snapshot without a description of its server, without which no step knows what to do.
var ErrNoDescription = errors.New("the snapshot holds no description of its server")

// Description reads the description of the old server out of what a snapshot holds.
func Description(rec hostchange.SnapshotRecord) (hostdescription.Description, error) {
	if rec.Description == nil {
		return hostdescription.Description{}, ErrNoDescription
	}
	return backupcompare.Parse(rec.Description)
}
