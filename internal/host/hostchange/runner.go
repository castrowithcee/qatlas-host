package hostchange

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"strings"
	"time"
)

// AuditEntry is what the audit log receives about a change: everything of the journal entry except the
// previous state and the arguments.
type AuditEntry struct {
	ID         string    `json:"id"`
	Time       time.Time `json:"time"`
	Action     string    `json:"action"`
	Sentence   string    `json:"sentence"`
	Commands   []string  `json:"commands"`
	Result     string    `json:"result"`
	SudoUID    int       `json:"sudo_uid"`
	Reversible bool      `json:"reversible"`
	UndoOf     string    `json:"undo_of,omitempty"`
	// ProposalID names the proposal of free commands whose run this is; such an entry has no Commands.
	ProposalID string `json:"proposal_id,omitempty"`
	// Deadline is set when the entry is the take-back of a change whose deadline passed; TakenBack is then the
	// sentence of that change.
	Deadline  bool   `json:"deadline,omitempty"`
	TakenBack string `json:"taken_back,omitempty"`
	// Station is the id of the control station whose order made the change, see Runner.Station.
	Station string `json:"station,omitempty"`
}

// Recorder hands a finished change to the audit log. A failure never undoes the change.
type Recorder func(AuditEntry) error

// Result is the report of an apply or an undo.
type Result struct {
	Entry Entry
	// Warning is set when the change stands but the journal or the audit log could not be completed, or its plan has a
	// Notice.
	Warning string
}

// Runner applies actions and undoes journaled changes.
type Runner struct {
	Registry *Registry
	Journal  *Journal
	Exec     Executor
	Now      func() time.Time
	// SudoUID is the human behind the sudo call, 0 when unknown.
	SudoUID int
	// Station is the id of the control station whose signed order this run carries out; empty for a run by hand.
	Station string
	Record  Recorder
	// RevertAfter is the deadline the admin chose for this change; zero keeps the one of the plan.
	RevertAfter time.Duration
	// OrderRevert sets up the order that takes back the change of a journal id at the given time; a change with a
	// deadline is refused without it.
	OrderRevert func(ctx context.Context, journalID string, at time.Time) error
	// Vault is the vault of the host service for the secrets that recipe steps make on the host; nil where this
	// program cannot reach the host service, and a step that needs it then refuses.
	Vault RecipeVault
	// LoginPort tells the port of the host that the SSH login of the caller came in on; Confirm needs it for a change
	// of the SSH port only, and nil means it cannot be found.
	LoginPort func() (int, error)
	// LoginAddr tells the address that the SSH login of the caller came from; Confirm needs it for the closing of SSH
	// to the outside only, and nil means it cannot be found.
	LoginAddr func() (netip.Addr, error)
	// Live receives the output of the commands of a plan that asks for it (Plan.Live) while they run; nil
	// keeps the output out of sight, as for every other plan.
	Live io.Writer
}

// Apply runs an action. An error means nothing was changed; a change that failed or was taken back is a
// Result whose Entry.Result says so.
func (r *Runner) Apply(ctx context.Context, id string, args []string, secret []byte) (Result, error) {
	j, err := r.jobOf(id, args, secret)
	if err != nil {
		return Result{}, err
	}
	return r.run(ctx, j)
}

// ApplyHeld is Apply for a caller that holds the lock of the journal, so that what it checked under the lock still
// holds.
func (r *Runner) ApplyHeld(ctx context.Context, id string, args []string) (Result, error) {
	j, err := r.jobOf(id, args, nil)
	if err != nil {
		return Result{}, err
	}
	return r.runLocked(ctx, j)
}

// jobOf plans an action and refuses what Apply refuses before it looks at the host.
func (r *Runner) jobOf(id string, args []string, secret []byte) (job, error) {
	def, ok := r.Registry.Lookup(id)
	if !ok {
		return job{}, fmt.Errorf("unknown action %q", id)
	}
	plan, err := def.Plan(args, secret)
	if err != nil {
		return job{}, err
	}
	reversible := plan.NotReversible == ""
	if reversible && def.Inverse == nil {
		return job{}, fmt.Errorf("action %s declares neither an inverse nor a reason", id)
	}
	if r.RevertAfter != 0 {
		plan.RevertAfter = r.RevertAfter
	}
	if err := CheckRevertAfter(plan); err != nil {
		return job{}, err
	}
	if plan.RevertAfter > 0 && r.OrderRevert == nil {
		return job{}, errors.New("this program cannot take a change back after a deadline")
	}
	return job{
		action: id, args: args, plan: plan, secret: secret, reversible: reversible,
		restore: func(prev json.RawMessage) (Plan, error) {
			if !reversible {
				return Plan{}, fmt.Errorf("not reversible: %s", plan.NotReversible)
			}
			return def.Inverse(prev)
		},
	}, nil
}

type runnerKey struct{}

// applyWithin runs another action from a built-in step, whose run holds the lock of the journal: with its own entry, its
// own way back and its own place in the audit log. An error says that the change does not stand.
func applyWithin(ctx context.Context, id string, args ...string) error {
	r, ok := ctx.Value(runnerKey{}).(*Runner)
	if !ok {
		return errors.New("there is no run to carry out " + id)
	}
	j, err := r.jobOf(id, args, nil)
	if err != nil {
		return err
	}
	res, err := r.runLocked(ctx, j)
	switch {
	case err != nil:
		return err
	case res.Entry.Result == ResultRestored:
		return errors.New(res.Entry.Error + "; the previous state is back")
	case res.Entry.Result != ResultApplied:
		return errors.New(res.Entry.Error)
	}
	return nil
}

// PreviewUndo builds the plan of the undo of a journal entry without locking or changing anything. It refuses
// what Undo refuses.
func (r *Runner) PreviewUndo(journalID string) (Plan, error) {
	_, _, plan, err := r.undoPlan(journalID)
	return plan, err
}

// undoPlan reads the entry and builds the plan of its inverse; an error means the entry cannot be undone.
func (r *Runner) undoPlan(journalID string) (Entry, Definition, Plan, error) {
	orig, err := r.Journal.Get(journalID)
	if err != nil {
		return Entry{}, Definition{}, Plan{}, err
	}
	switch {
	case orig.Action == ActionProposalRun:
		return Entry{}, Definition{}, Plan{}, fmt.Errorf("change %s cannot be undone: %s", orig.ID, orig.NotReversible)
	case orig.Result != ResultApplied:
		return Entry{}, Definition{}, Plan{}, fmt.Errorf("change %s has the result %q and cannot be undone", orig.ID, orig.Result)
	case !orig.Reversible:
		return Entry{}, Definition{}, Plan{}, fmt.Errorf("change %s cannot be undone: %s", orig.ID, orig.NotReversible)
	case orig.UndoneBy != "":
		return Entry{}, Definition{}, Plan{}, fmt.Errorf("change %s was already undone", orig.ID)
	}
	def, ok := r.Registry.Lookup(orig.Action)
	if !ok || def.Inverse == nil {
		return Entry{}, Definition{}, Plan{}, fmt.Errorf("action %q is not known to this build", orig.Action)
	}
	plan, err := def.Inverse(orig.Previous)
	return orig, def, plan, err
}

// Undo runs the inverse of a reversible, applied entry.
func (r *Runner) Undo(ctx context.Context, journalID string) (Result, error) {
	unlock, err := r.Journal.Lock()
	if err != nil {
		return Result{}, err
	}
	defer unlock()
	return r.undoLocked(ctx, journalID, false)
}

// undoLocked undoes the entry; byDeadline marks the audit entry as the take-back after a deadline.
func (r *Runner) undoLocked(ctx context.Context, journalID string, byDeadline bool) (Result, error) {
	orig, def, plan, err := r.undoPlan(journalID)
	if err != nil {
		return Result{}, err
	}
	plan.NotReversible, plan.RevertAfter = "an undo is not undone", 0
	res, err := r.runLocked(ctx, job{
		action: orig.Action, args: orig.Args, plan: plan, undoOf: orig.ID, byDeadline: byDeadline, takenBack: orig.Sentence,
		restore: func(json.RawMessage) (Plan, error) {
			// The forward plan again; a secret input is not kept, so such a change cannot be redone here.
			if def.WantsSecret {
				return Plan{}, errors.New("the change needs a secret and cannot be redone from the journal")
			}
			plan, err := def.Plan(orig.Args, nil)
			// Only Capture and Resolve fill in the commands of such a plan, and a restore runs neither: its
			// preview commands would act on a state they were not made for, such as a list of ports without ports.
			if err == nil && plan.Resolve != nil {
				return Plan{}, errors.New("the change depends on the state of the host and cannot be redone from the journal")
			}
			return plan, err
		},
	})
	if err != nil || res.Entry.Result != ResultApplied {
		return res, err
	}
	orig.Result, orig.UndoneBy = ResultUndone, res.Entry.ID
	if err := r.Journal.Write(orig); err != nil {
		res.Warning = joinWarning(res.Warning, "the original journal entry could not be marked undone: "+err.Error())
	}
	return res, nil
}

// capture records the previous state and then lets the plan fix the commands that depend on it (Plan.Resolve).
// An error means nothing was changed.
func (j *job) capture(ctx context.Context, scrub func(string) string) (prev json.RawMessage, err error) {
	if j.plan.Capture != nil {
		if prev, err = j.plan.Capture(ctx); err != nil {
			if ref, ok := isRefusal(err); ok {
				return nil, &RefusedError{Msg: scrub(ref.Msg), Override: ref.Override, Changed: ref.Changed}
			}
			return nil, fmt.Errorf("record the previous state: %s", scrub(err.Error()))
		}
	}
	if j.plan.Resolve == nil {
		return prev, nil
	}
	if j.plan.Commands, err = j.plan.Resolve(ctx); err != nil {
		return nil, fmt.Errorf("resolve the commands: %s", scrub(err.Error()))
	}
	for _, c := range j.plan.Commands {
		if err := validateCommand(c); err != nil {
			return nil, err
		}
	}
	return prev, nil
}

type job struct {
	action     string
	args       []string
	plan       Plan
	secret     []byte
	reversible bool
	undoOf     string
	// byDeadline and takenBack: see AuditEntry.Deadline and TakenBack.
	byDeadline bool
	takenBack  string
	// restore builds the plan that takes the change back, from the captured previous state.
	restore func(previous json.RawMessage) (Plan, error)
}

func (r *Runner) run(ctx context.Context, j job) (Result, error) {
	unlock, err := r.Journal.Lock()
	if err != nil {
		return Result{}, err
	}
	defer unlock()
	return r.runLocked(ctx, j)
}

func (r *Runner) runLocked(ctx context.Context, j job) (Result, error) {
	ctx = context.WithValue(withRecipeVault(withActor(ctx, r.SudoUID), r.Vault), runnerKey{}, r)
	for _, c := range j.plan.Commands {
		if err := validateCommand(c); err != nil {
			return Result{}, err
		}
	}
	scrub := scrubber(j.plan.Commands, j.plan.Redact, j.secret)
	now := r.Now().UTC()
	id, err := newID(now)
	if err != nil {
		return Result{}, err
	}
	ctx = withEntryID(ctx, id)
	prev, err := j.capture(ctx, scrub)
	if err != nil {
		return Result{}, err
	}
	scrub = scrubber(j.plan.Commands, j.plan.Redact, j.secret)
	e := Entry{
		ID: id, Time: now, Action: j.action, Args: j.args, Sentence: j.plan.Sentence,
		Commands: displays(j.plan.Commands), Result: ResultPending, SudoUID: r.SudoUID, Station: r.Station,
		Reversible: j.reversible && j.undoOf == "", NotReversible: j.plan.NotReversible, Previous: prev,
		Check: CheckNone, UndoOf: j.undoOf,
	}
	// The previous state is on disk before the first command runs; if this fails, nothing has changed.
	if err := r.Journal.Write(e); err != nil {
		return Result{}, fmt.Errorf("write the journal: %w", err)
	}

	problem, failed := r.runCommands(ctx, j.plan.Commands, scrub, j.plan.Live)
	if j.plan.Seal != nil && (problem == "" || failed > 0) {
		if sealed, serr := j.plan.Seal(ctx); serr != nil {
			if problem == "" {
				problem, failed = "record the resulting state: "+scrub(serr.Error()), len(j.plan.Commands)
			}
		} else {
			e.Previous = sealed
		}
	}
	if problem == "" {
		problem = r.verify(ctx, j.plan, &e, scrub)
	}
	r.settle(ctx, j, &e, problem, failed, scrub)
	res := Result{Entry: e, Warning: scrub(j.plan.notice(e))}
	if err := r.Journal.Write(e); err != nil {
		res.Warning = joinWarning(res.Warning, "the journal entry could not be completed: "+err.Error())
	}
	if err := r.Journal.Prune(KeepEntries); err != nil {
		res.Warning = joinWarning(res.Warning, "the journal could not be pruned: "+err.Error())
	}
	if r.Record != nil {
		audit := AuditEntry{
			ID: e.ID, Time: e.Time, Action: e.Action, Sentence: e.Sentence, Commands: e.Commands,
			Result: e.Result, SudoUID: e.SudoUID, Reversible: e.Reversible, UndoOf: e.UndoOf,
			Deadline: j.byDeadline, TakenBack: j.takenBack, Station: e.Station,
		}
		if err := r.Record(audit); err != nil {
			res.Warning = joinWarning(res.Warning, "the audit entry is missing: "+scrub(err.Error()))
		}
	}
	return res, nil
}

// settle sets the result of a run: without a problem the change stands, else it is taken back from the previous state of
// the entry. failed is the index of the command that failed.
func (r *Runner) settle(ctx context.Context, j job, e *Entry, problem string, failed int, scrub func(string) string) {
	e.Result = ResultApplied
	switch {
	case problem == "":
	case j.plan.TakesBack:
		e.Error, e.Result = problem, ResultFailed
	case failed == 0 && !j.plan.PartialSteps:
		// No step of this plan stood, so there is nothing of this run to take back. Restoring anyway could
		// act on a state this run did not make, such as an account of the same name that appeared since
		// the previous state was recorded.
		e.Error = problem + "; nothing was taken back because no step of this change completed"
		e.Result = ResultFailed
	default:
		e.Error, e.Result = problem, ResultFailed
		if rerr := r.restore(ctx, j, e.Previous, scrub); rerr != "" {
			e.Error += "; restore failed: " + rerr
		} else {
			e.Restored, e.Result = true, ResultRestored
		}
	}
}

// notice is the Notice of the plan for the entry e of a change that stands.
func (p Plan) notice(e Entry) string {
	if e.Result != ResultApplied || p.Notice == nil {
		return ""
	}
	return p.Notice()
}

// verify runs the check of the plan and then orders taking the change back after its deadline. It returns the
// problem that keeps the change from standing, or "".
func (r *Runner) verify(ctx context.Context, plan Plan, e *Entry, scrub func(string) string) string {
	if plan.Check != nil {
		if err := plan.Check(ctx); err != nil {
			e.Check, e.CheckError = CheckFailed, scrub(err.Error())
			return "the check failed: " + e.CheckError
		}
		e.Check = CheckPassed
	}
	if plan.RevertAfter > 0 {
		now := r.Now().UTC()
		at := revertTime(now, plan.RevertAfter)
		if err := r.OrderRevert(ctx, e.ID, at); err != nil {
			return "set up taking the change back after its deadline: " + scrub(err.Error())
		}
		e.RevertAt, e.RevertOrderedAt = at, now
	}
	return ""
}

// restore returns an empty string when the previous state is back, otherwise the reason it is not.
func (r *Runner) restore(ctx context.Context, j job, prev json.RawMessage, scrub func(string) string) string {
	plan, err := j.restore(prev)
	if err != nil {
		return scrub(err.Error())
	}
	outer, inner := scrub, scrubber(plan.Commands, plan.Redact, nil)
	scrub = func(s string) string { return inner(outer(s)) }
	for _, c := range plan.Commands {
		if err := validateCommand(c); err != nil {
			return err.Error()
		}
	}
	if problem, _ := r.runCommands(ctx, plan.Commands, scrub, false); problem != "" {
		return problem
	}
	if plan.Check != nil {
		if err := plan.Check(ctx); err != nil {
			return "the check after the restore failed: " + scrub(err.Error())
		}
	}
	return ""
}

// runCommands runs the commands in order and stops at the first failure; it returns the problem and the index
// of the failed command, or "" and -1.
func (r *Runner) runCommands(ctx context.Context, cmds []Command, scrub func(string) string, live bool) (string, int) {
	for i, c := range cmds {
		out, err := r.runOne(ctx, c, live)
		if err != nil {
			text := fmt.Sprintf("command %d (%s) failed: %v", i+1, c.Display(), err)
			if tail := strings.TrimSpace(string(out)); tail != "" {
				if len(tail) > 400 {
					tail = tail[:400] + "..."
				}
				text += ": " + tail
			}
			return scrub(text), i
		}
	}
	return "", -1
}

// runOne runs a command, showing its output while it runs when live is set and the runner has a writer.
func (r *Runner) runOne(ctx context.Context, c Command, live bool) ([]byte, error) {
	if !live || r.Live == nil {
		return r.Exec.Run(ctx, c)
	}
	if le, ok := r.Exec.(LiveExecutor); ok {
		return nil, le.RunLive(ctx, c, r.Live)
	}
	out, err := r.Exec.Run(ctx, c)
	_, _ = r.Live.Write(out)
	return out, err
}

func displays(cmds []Command) []string {
	out := make([]string, len(cmds))
	for i, c := range cmds {
		out[i] = c.Display()
	}
	return out
}

// scrubber removes every secret input from text, including the secret handed to the plan and the values the
// plan asks to redact.
func scrubber(cmds []Command, redact [][]byte, extra []byte) func(string) string {
	var secrets [][]byte
	if len(extra) > 0 {
		secrets = append(secrets, extra)
	}
	for _, v := range redact {
		if len(v) > 0 {
			secrets = append(secrets, v)
		}
	}
	for _, c := range cmds {
		if len(c.Secret) > 0 {
			secrets = append(secrets, c.Secret)
		}
	}
	return func(s string) string {
		for _, sec := range secrets {
			s = string(bytes.ReplaceAll([]byte(s), sec, []byte(DefaultSecretLabel)))
		}
		return s
	}
}

func joinWarning(a, b string) string {
	if a == "" {
		return b
	}
	return a + "; " + b
}
