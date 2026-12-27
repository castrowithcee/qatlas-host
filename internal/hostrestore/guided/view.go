package guided

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore"
)

// State is where a step stands.
type State string

// The states of a step.
const (
	Open    State = "open"
	Running State = "running"
	Done    State = "done"
	Skipped State = "skipped"
	Failed  State = "failed"
	// Waiting is a change that stands and is taken back unless a new login confirms it until RevertAt.
	Waiting State = "waiting"
)

// Cause says why a step is in its state, for a screen that words it in its language.
type Cause string

// The causes; a step without one has nothing to say or an error of its own.
const (
	// Interrupted is an open step that was cut off while it ran. Its entries say what is left.
	Interrupted Cause = "interrupted"
	// Overdue is a waiting change whose time is up and that is about to be taken back.
	Overdue Cause = "overdue"
	// TakenBack is a failed step whose change stood and was taken back.
	TakenBack Cause = "taken-back"
	// Unknown is an open step whose change waited and whose journal entry is gone.
	Unknown Cause = "unknown"
	// TargetGone is the target of this restore that is no longer connected.
	TargetGone Cause = "target-gone"
	// Unfinished is a step whose change does not stand: it still runs, was cut off or is not taken back. It cannot be
	// confirmed and is taken back at RevertAt. The journal decides it at each reading, so it is never stored.
	Unfinished Cause = "unfinished"
)

var causes = []Cause{Interrupted, Overdue, TakenBack, Unknown, TargetGone}

// Result is what became of one entry of a step. Chosen says that the step was to take it over, so a chosen entry that is
// skipped is one a person looks at.
type Result struct {
	hostrestore.Result
	Chosen bool `json:"chosen,omitempty"`
}

// Counts are the entries of a step by their result; Missed are the chosen ones among the skipped.
type Counts struct {
	Applied int `json:"applied,omitempty"`
	Present int `json:"present,omitempty"`
	Skipped int `json:"skipped,omitempty"`
	Missed  int `json:"missed,omitempty"`
}

// StepView is a step as it stands now.
type StepView struct {
	ID    ID     `json:"id"`
	Title string `json:"title"`
	State State  `json:"state"`
	Cause Cause  `json:"cause,omitempty"`
	Error string `json:"error,omitempty"`
	// Choice is what the last run left out or added, for the next one.
	Choice hostrestore.Selection `json:"choice,omitzero"`
	Counts Counts                `json:"counts,omitzero"`
	// Results are the entries of the last run, at most 400 with the missed ones first; Counts counts all.
	Results []Result `json:"results,omitempty"`
	// Entry is the journal entry of the change, RevertAt the time it is taken back unless it is confirmed.
	Entry    string    `json:"entry,omitempty"`
	RevertAt time.Time `json:"revert_at,omitzero"`
	Ended    time.Time `json:"ended,omitzero"`
	// Before are steps this one builds on that are not done. They are a hint and lock nothing.
	Before []ID `json:"before,omitempty"`
	// Commands are the commands of a person for the step as it stands.
	Commands []string `json:"commands,omitempty"`
}

// View is the whole restore. Target and Snapshot are empty until a snapshot is chosen.
type View struct {
	Target   string    `json:"target,omitempty"`
	Snapshot string    `json:"snapshot,omitempty"`
	Started  time.Time `json:"started,omitzero"`
	// Next is the step to go on with: one that waits for a confirmation, else the first open one, else the first that
	// failed. It is empty when all are done or skipped, and while a step runs.
	Next  ID         `json:"next,omitempty"`
	Steps []StepView `json:"steps"`
}

// Step is the view of one step.
func (v View) Step(id ID) (StepView, bool) {
	if i := slices.IndexFunc(v.Steps, func(s StepView) bool { return s.ID == id }); i >= 0 {
		return v.Steps[i], true
	}
	return StepView{}, false
}

// Journal reads the changes of this server; *hostchange.Journal does.
type Journal interface {
	Get(id string) (hostchange.Entry, error)
	List() ([]hostchange.Entry, error)
}

// settle brings the records in line with the journal: which change waits, was confirmed or was taken back, and which
// step was cut off. running says that a step runs right now.
func (p *progress) settle(j Journal, running bool, now time.Time) error {
	for id, r := range p.Steps {
		if r.State == Running && running {
			continue
		}
		step, _ := Lookup(id)
		if r.State == Running {
			if err := p.cutOff(r, step, j); err != nil {
				return err
			}
		}
		if err := r.follow(j, now); err != nil {
			return err
		}
		if step.Deadline && r.revertAt.IsZero() {
			if err := r.findHalfMade(j, step.Action); err != nil {
				return err
			}
		}
	}
	return nil
}

// cutOff settles a step whose run ended without a word. A change with a deadline may stand nevertheless, and then its
// deadline runs. One that did not finish cannot be confirmed and is taken back.
func (p *progress) cutOff(r *record, s Step, j Journal) error {
	r.State, r.Cause, r.Again = Open, Interrupted, true
	if !s.Deadline {
		return nil
	}
	list, err := j.List()
	if err != nil {
		return fmt.Errorf("read the journal: %w", err)
	}
	for _, e := range list {
		if e.Action == s.Action && !e.Time.Before(r.Started) && !e.RevertAt.IsZero() && e.UndoOf == "" && e.Result != hostchange.ResultPending && !e.NotRestored &&
			len(e.Args) > 2 && e.Args[0] == p.Target && sameSnapshot(e.Args[1], p.Snapshot) {
			r.State, r.Cause, r.Again = Waiting, "", false
			r.Entries = append(r.Entries, e.ID)
		}
	}
	return nil
}

// seen is what the journal says about the changes of a step: one still waits, one was taken back, one is not there, one
// does not stand and is still to be taken back.
type seen struct{ open, back, gone, half bool }

// follow takes over what the journal says about the changes of a step.
func (r *record) follow(j Journal, now time.Time) error {
	was, err := r.look(j)
	if err != nil {
		return err
	}
	switch {
	case was.open:
		r.State, r.Cause = Waiting, ""
		if now.After(r.revertAt) {
			r.Cause = Overdue
		}
	case was.back && (r.State == Waiting || r.State == Done):
		r.State, r.Cause = Failed, TakenBack
	case r.State != Waiting, was.half: // the record goes on waiting for the change to be taken back
	case r.Again:
		r.State, r.Cause = Open, Interrupted
	case was.gone:
		r.State, r.Cause = Open, Unknown
	default:
		r.State, r.Cause = Done, ""
	}
	return nil
}

// look reads the changes of a step and keeps the one whose deadline ends first, or else the last one.
func (r *record) look(j Journal) (seen, error) {
	var was seen
	for _, id := range r.Entries {
		if !was.open {
			r.entry = id
		}
		e, err := j.Get(id)
		switch {
		case errors.Is(err, hostchange.ErrNoEntry):
			was.gone = true
		case err != nil:
			return was, fmt.Errorf("read the journal: %w", err)
		case e.UndoneBy != "":
			was.back = true
		case e.Confirmable() && (!was.open || e.RevertAt.Before(r.revertAt)):
			was.open, r.entry, r.revertAt = true, id, e.RevertAt
		case e.OpenHalfMade():
			was.half = true
		}
	}
	return was, nil
}

// findHalfMade keeps the change of the step that does not stand and still waits for its deadline, also one that the
// record does not name because its run failed or ended without a word.
func (r *record) findHalfMade(j Journal, action string) error {
	list, err := j.List()
	if err != nil {
		return fmt.Errorf("read the journal: %w", err)
	}
	if i := slices.IndexFunc(list, func(e hostchange.Entry) bool { return e.Action == action && e.OpenHalfMade() }); i >= 0 {
		r.unfinished, r.entry, r.revertAt = true, list[i].ID, list[i].RevertAt
	}
	return nil
}

// facts are what the host itself tells about steps without an action of the restore.
type facts struct {
	targets  []string
	backupOn bool
	boot     string
}

// view joins the progress with the facts; p is nil before the start.
func view(p *progress, f facts) View {
	v := View{Steps: make([]StepView, len(Steps))}
	if p != nil {
		v.Target, v.Snapshot, v.Started = p.Target, p.Snapshot, p.Started
	}
	state := map[ID]State{}
	for i, s := range Steps {
		sv := StepView{ID: s.ID, Title: s.Title, State: Open}
		if p != nil && p.Steps[s.ID] != nil {
			r := p.Steps[s.ID]
			sv.State, sv.Cause, sv.Error, sv.Choice, sv.Counts, sv.Results = r.State, r.Cause, r.Error, r.Choice, r.Counts, r.Results
			sv.Entry, sv.RevertAt, sv.Ended = r.entry, r.revertAt, r.Ended
			if r.unfinished {
				sv.Cause = Unfinished
				if sv.State == Waiting || sv.State == Done {
					sv.State = Open
				}
			}
		}
		sv.fromHost(p, f, v.Steps[:i])
		state[s.ID] = sv.State
		for _, id := range s.After {
			if state[id] != Done {
				sv.Before = append(sv.Before, id)
			}
		}
		sv.Commands = s.commands(v.Target, v.Snapshot, sv)
		v.Steps[i] = sv
	}
	v.Next = next(v.Steps)
	return v
}

// fromHost sets the state of a step that this server itself shows. earlier are the steps before it.
func (v *StepView) fromHost(p *progress, f facts, earlier []StepView) {
	done := false
	switch v.ID {
	case StepTarget:
		done = len(f.targets) > 0
		if p != nil {
			if done = slices.Contains(f.targets, p.Target); !done {
				v.State, v.Cause = Open, TargetGone
			}
		}
	case StepSnapshot:
		done = p != nil
	case StepBackup:
		done = f.backupOn
	case StepReboot:
		// A restart counts as the test once everything before it was tried and none of it changed anything since.
		done = p != nil && p.Boot != "" && f.boot != "" && p.Boot != f.boot && !slices.ContainsFunc(earlier, func(s StepView) bool {
			return s.State == Open || s.State == Running || s.State == Waiting
		})
	}
	if done {
		v.State, v.Cause = Done, ""
	}
}

func next(steps []StepView) ID {
	for _, want := range []State{Running, Waiting, Open, Failed} {
		if i := slices.IndexFunc(steps, func(s StepView) bool { return s.State == want }); i >= 0 {
			if want == Running {
				return ""
			}
			return steps[i].ID
		}
	}
	return ""
}
