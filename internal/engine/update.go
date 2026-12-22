package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/envfile"
	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// envName is the versioned file of a stack that holds its image versions.
const envName = ".env"

// Errors an update is refused with before anything changes.
var (
	ErrNotDeployed = errors.New("the stack was never deployed; deploy it first with 'qhost stack deploy'")
	ErrUndeployed  = errors.New("the stack has changes on the branch that are not deployed; deploy them first")
	ErrStalePlan   = errors.New("the stack changed since its update was planned")
)

// VersionStep is one step of an update: the image version variable moves from one version to the next. Also
// are the further variables of the same update group, which move in the same step from the same version to
// the same one; a step without a group has none.
type VersionStep struct {
	Variable, From, To string
	Also               []string
}

// Variables are the variables the step moves, the first one leading.
func (s VersionStep) Variables() []string { return append([]string{s.Variable}, s.Also...) }

// Names is Variables joined by commas, the way a group is shown.
func (s VersionStep) Names() string { return strings.Join(s.Variables(), ",") }

// each splits the step into one step per variable.
func (s VersionStep) each() []VersionStep {
	out := make([]VersionStep, 0, 1+len(s.Also))
	for _, v := range s.Variables() {
		out = append(out, VersionStep{Variable: v, From: s.From, To: s.To})
	}
	return out
}

// text is the step as the run log's head names it: "VAR from -> to", one such part per variable.
func (s VersionStep) text() string {
	parts := make([]string, 0, 1+len(s.Also))
	for _, v := range s.Variables() {
		parts = append(parts, v+" "+s.From+" -> "+s.To)
	}
	return strings.Join(parts, ", ")
}

// StepResult is the outcome of one step of an update. Run is empty for a step that was not attempted; Commit
// is the step's pushed commit, or the deployed one when the step failed before its push.
type StepResult struct {
	VersionStep
	Run, Commit, Result, Error string
}

// CheckUpdate tells whether the stack can be updated now, refusing it as Update would, and returns the stack
// as the working copy has it. It changes nothing and holds nothing.
func (e *Engine) CheckUpdate(ctx context.Context, name string) (stacks.Stack, error) {
	if e.cfg.Deployer == nil {
		return stacks.Stack{}, ErrNoDeployer
	}
	b, err := e.cfg.Source()
	if err != nil {
		return stacks.Stack{}, err
	}
	if err := e.lockCommand(ctx); err != nil {
		return stacks.Stack{}, err
	}
	defer e.lock.Unlock()
	st, head, err := e.updatable(ctx, b, name)
	if err != nil {
		return stacks.Stack{}, err
	}
	e.mu.Lock()
	_, busy := e.active[name]
	closed := e.closed
	e.mu.Unlock()
	switch {
	case closed:
		return stacks.Stack{}, ErrStopped
	case busy:
		return stacks.Stack{}, ErrRunActive
	}
	if _, err := e.updateBase(ctx, b, name, st.Folder, head, false); err != nil {
		return stacks.Stack{}, err
	}
	return st, nil
}

// Update runs the steps one after another on the stack, each as a run of its own with trigger update: pull of
// the new version, stop, backup, a commit that sets the variable (all variables of a group step) in the stack's .env pushed to the branch, the
// working copy moved to it, up and check. A step that fails is rolled back like any run, and the later steps
// are not attempted; the steps before it stay deployed. The stack's slot is held from the first step to the
// last, so no other run of it starts in between.
//
// Each step's From must be the variable's value in the stack's .env, or the To of the step before it, else
// ErrStalePlan. The stack is refused as Trigger refuses it, and also when it is pinned (ErrPinned), when it
// was never deployed (ErrNotDeployed), when its folder differs between the deployed commit and the working
// copy (ErrUndeployed) The steps run in
// the caller's goroutine, each under the run time limit and independent of ctx.
func (e *Engine) Update(ctx context.Context, name string, steps []VersionStep) ([]StepResult, error) {
	return e.UpdateWhile(ctx, name, steps, nil)
}

// UpdateWhile is Update that asks proceed before each step, and again after a step waited for its turn in the
// queue, and attempts no further step once it answers false, as if the step before had failed: the steps done
// stay deployed. A step that has begun always runs to its end. A nil proceed always goes on.
func (e *Engine) UpdateWhile(ctx context.Context, name string, steps []VersionStep, proceed func() bool) ([]StepResult, error) {
	if e.cfg.Deployer == nil {
		return nil, ErrNoDeployer
	}
	b, err := e.cfg.Source()
	if err != nil {
		return nil, err
	}
	st, deployed, err := e.takeTarget(ctx, b, name, "update", steps)
	if err != nil {
		return nil, err
	}
	held, slotFree := true, false
	defer func() {
		if !slotFree {
			e.unslot(name)
		}
		e.finish(held)
	}()

	results := make([]StepResult, len(steps))
	for i, s := range steps {
		results[i].VersionStep = s
	}
	for i := range steps {
		r, err := e.queuedStep(b, st, deployed, TriggerUpdate, proceed)
		if errors.Is(err, errNotBegun) {
			break
		}
		if err != nil {
			results[i].Error = "the run log cannot be created"
			e.cfg.Logger.Error("update step not started", "stack", name, "error", err)
			break
		}
		r.held, r.change = held, &steps[i]
		if by, ok := ctx.Value(orderedByKey{}).(string); ok {
			r.log.Printf("ordered by %s", by)
		}
		out := r.perform()
		held = r.held
		// The last step, or a failing one that ends the update, gives up the slot with its result; the steps
		// before hold it.
		last := i == len(steps)-1 || out.result != ResultSucceeded
		rec := r.record(out, last)
		slotFree = last
		e.notify(r.event(rec, out))
		results[i].Run, results[i].Commit, results[i].Result, results[i].Error = rec.ID, rec.Commit, rec.Result, rec.Error
		if rec.Result != ResultSucceeded {
			break
		}
		deployed, st = out.at, r.st
	}
	return results, nil
}

type orderedByKey struct{}

// OrderedBy returns ctx for an update that by ordered; its run logs name it.
func OrderedBy(ctx context.Context, by string) context.Context {
	return context.WithValue(ctx, orderedByKey{}, by)
}

// updatable reads the stack from the working copy and refuses it when it or the working copy has local
// changes. It returns the stack and the working copy's HEAD. The caller holds the working-copy lock.
func (e *Engine) updatable(ctx context.Context, b Binding, name string) (stacks.Stack, string, error) {
	list, loadErr := stacks.Load(b.Dir) // before the status, as in poll
	changes, err := b.Copy.Status(ctx)
	if err != nil {
		return stacks.Stack{}, "", err
	}
	local := classify(changes, list)
	folder := folderOf(list, name)
	if len(local[folder]) > 0 {
		return stacks.Stack{}, "", fmt.Errorf("%w: %s", ErrLocalChanges, e.localDetail(local[folder]))
	}
	head, err := b.Copy.Head(ctx)
	if err != nil {
		return stacks.Stack{}, "", err
	}
	if loadErr != nil {
		return stacks.Stack{}, "", fmt.Errorf("read stacks: %w", loadErr)
	}
	i := slices.IndexFunc(list, func(s stacks.Stack) bool { return s.Name == name })
	switch {
	case i < 0:
		return stacks.Stack{}, "", ErrUnknownStack
	case b.blocked(name) != nil:
		return stacks.Stack{}, "", ErrNameCollision
	case list[i].Err != nil:
		return stacks.Stack{}, "", fmt.Errorf("%w: %s", ErrUnreadable, e.text(list[i].Err.Error()))
	case list[i].EnvErr != nil:
		return stacks.Stack{}, "", fmt.Errorf("%w: %s", ErrNotUpdatable, e.text(list[i].EnvErr.Error()))
	}
	return list[i], head, nil
}

// updateBase returns the deployed commit of the stack, refusing a paused or pinned stack, one never deployed
// and one whose folder at head differs from the deployed one. A pinned stack is refused unless pinOK. The caller holds the working-copy lock.
func (e *Engine) updateBase(ctx context.Context, b Binding, name, folder, head string, pinOK bool) (string, error) {
	cur, _, err := e.Stack(name)
	switch {
	case err != nil:
		return "", err
	case cur.Paused != nil:
		return "", ErrPaused
	case cur.Stopped != nil:
		return "", ErrStackStopped
	case cur.Pin != nil && !pinOK:
		return "", ErrPinned
	case cur.Deployed == "":
		return "", ErrNotDeployed
	case cur.Deployed == head:
		return cur.Deployed, nil
	}
	folders, err := b.Copy.ChangedFolders(ctx, cur.Deployed, head)
	if err != nil {
		return "", err
	}
	if slices.Contains(folders, folder) {
		return "", ErrUndeployed
	}
	return cur.Deployed, nil
}

// checkPlan makes sure the steps start at the values the stack has and follow each other.
func checkPlan(st stacks.Stack, steps []VersionStep) error {
	values := map[string]string{}
	for _, img := range st.Images {
		if img.Source != stacks.SourceUnset {
			values[img.Var] = img.Value
		}
	}
	for _, s := range steps {
		for _, name := range s.Variables() {
			if v, ok := values[name]; !ok || v != s.From || s.To == "" || s.To == s.From {
				return ErrStalePlan
			}
			values[name] = s.To
		}
	}
	return nil
}

// stepRun prepares the run of one update step or of a return and shows it as the stack's run in progress; the slot keeps its label. The caller holds the
// stack's slot.
func (e *Engine) stepRun(b Binding, st stacks.Stack, deployed, trigger string) (*run, error) {
	now := e.cfg.Clock.Now().UTC()
	id, w, err := e.newLog(now)
	if err != nil {
		return nil, fmt.Errorf("create the run log: %w", err)
	}
	e.mu.Lock()
	e.runs[st.Name] = id
	e.mu.Unlock()
	return &run{
		e: e, b: b, st: st, deployed: deployed,
		log: &Log{w: w, redact: e.stackRedactor(st.Name), now: e.cfg.Clock.Now},
		rec: RunRecord{ID: id, Stack: st.Name, Commit: deployed, Trigger: trigger, Started: now},
	}, nil
}

// advance commits the version change of an update step, pushes it and moves the working copy to it. The
// commit is built on the freshly fetched branch and changes only the variable's line in the stack's .env; a
// push the remote rejects because the branch moved is built and pushed once more. Like revert it waits until
// no other run relies on the working copy, holds the ref lock from its fetch to its fast-forward and returns
// holding the run's hold again. r.pushed is set as soon as the commit is on the branch: from then on a
// failure is rolled back with a revert.
func (r *run) advance(ctx context.Context) error {
	e, log, wc := r.e, r.log, r.b.Copy
	log.Step("commit")
	e.releaseHold()
	r.held = false
	if err := e.exclusive(ctx); err != nil {
		return fmt.Errorf("wait for the other runs: %w", err)
	}
	defer func() {
		e.share()
		r.held = true
	}()
	e.refs.Lock()
	defer e.refs.Unlock()

	message, edit := r.commitEdit()
	var at string
	for attempt := 1; at == ""; attempt++ {
		if err := r.unchangedOnBranch(ctx); err != nil {
			return err
		}
		c, err := wc.CommitFile(ctx, r.st.RepoPath(envName), edit, message)
		if err != nil {
			return fmt.Errorf("commit: %w", err)
		}
		log.Printf("commit %s", c)
		err = r.step("push", func() error { return wc.Push(ctx, c) })
		switch {
		case err == nil:
			at = c
		case errors.Is(err, gitrepo.ErrPushRejected) && attempt == 1:
			log.Printf("rejected: the branch moved; fetching and committing again")
		case r.landed(ctx, c):
			// The push may fail after the remote took the commit; the branch is what counts.
			log.Printf("the push reported an error, but the branch has the commit")
			at = c
		default:
			return fmt.Errorf("push: %w; nothing was pushed", err)
		}
	}
	r.pushed, r.rec.Commit = true, at
	what := "update"
	if r.back != nil && r.back.message == "" {
		what = "return"
	}
	return r.follow(ctx, at, what)
}

// commitEdit is the message and the .env edit of the run's version commit: the variables of an update step
// (one, or those of its group), every variable of a return. A variable without a line in .env gets one, and the message names it; a return
// removes the line its update added.
func (r *run) commitEdit() (string, func([]byte) ([]byte, error)) {
	steps, verb := r.change.each(), "Update"
	var unset []string
	if r.back != nil {
		steps, verb, unset = r.back.changes, "Return", r.back.unset
	}
	parts := make([]string, len(steps))
	for i, s := range steps {
		parts[i] = fmt.Sprintf("%s from %s to %s", s.Variable, s.From, s.To)
		_, has := r.st.Env[s.Variable]
		switch {
		case slices.Contains(unset, s.Variable):
			parts[i] += fmt.Sprintf(" (removed the line %s from %s)", s.Variable, envName)
		case !has:
			parts[i] += fmt.Sprintf(" (added the line %s=%s to %s)", s.Variable, r.envValue(s.Variable, s.To), envName)
		}
	}
	message := fmt.Sprintf("%s %s %s", verb, r.st.Name, strings.Join(parts, "; "))
	if r.back != nil && r.back.message != "" {
		message = r.back.message
	}
	edit := func(old []byte) ([]byte, error) {
		for _, s := range steps {
			var err error
			if slices.Contains(unset, s.Variable) {
				old, err = envfile.Remove(old, s.Variable)
			} else {
				old, err = r.setVersion(old, s)
			}
			if err != nil {
				return nil, err
			}
		}
		return old, nil
	}
	return message, edit
}

// landed fetches and reports whether the branch is at commit c. The caller holds the ref lock.
func (r *run) landed(ctx context.Context, c string) bool {
	if r.b.Copy.Fetch(ctx) != nil {
		return false
	}
	remote, err := r.b.Copy.RemoteHead(ctx)
	return err == nil && remote == c
}

// unchangedOnBranch fetches and makes sure that the stack folder on the
// branch is still the deployed one, so the commit carries the version change and nothing else of the stack.
func (r *run) unchangedOnBranch(ctx context.Context) error {
	wc := r.b.Copy
	if err := wc.Fetch(ctx); err != nil {
		return fmt.Errorf("fetch: %w", err)
	}
	remote, err := wc.RemoteHead(ctx)
	if err != nil {
		return err
	}
	head, err := wc.Head(ctx)
	if err != nil {
		return err
	}
	if ok, err := wc.IsAncestor(ctx, head, remote); err != nil || !ok {
		return errors.Join(errDiverged, err)
	}
	if remote == r.deployed {
		return nil
	}
	folders, err := wc.ChangedFolders(ctx, r.deployed, remote)
	if err != nil {
		return err
	}
	if slices.Contains(folders, r.st.Folder) {
		return errors.New("the stack changed on the branch since its deployed commit; nothing was pushed")
	}
	return nil
}
