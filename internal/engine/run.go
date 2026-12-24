package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// stopTimeout bounds the stop that leaves a stack stopped after a run that could not be rolled back.
const stopTimeout = 5 * time.Minute

// Event is the outcome of one finished run, for notifications.
type Event struct {
	// Kind is the run's result: ResultSucceeded, ResultFailed, ResultRolledBack, ResultRollbackFailed or ResultNotReady.
	Kind   string
	Stack  string
	Run    string
	Commit string
	// Error is the redacted reason of a run that did not succeed.
	Error string
	// Cause is CauseObservation or CauseNotReady for the rollback of an update under observation, CauseTimeout
	// for a run that ran out of time, CauseCancelled for one that Cancel ended, empty otherwise.
	Cause string
	// Findings are the containers that were not ready before the run rolled back, empty without a rollback.
	Findings Findings
}

// CauseObservation is the Cause of the events of a run that rolled back an update because the stack failed in
// its observation time; the notifier uses the same word.
const CauseObservation = "observation"

// run is one run of a stack, from its start to its recorded result.
type run struct {
	e *Engine
	b Binding
	// st is the stack the steps are given; a rollback replaces it with the stack at the revert commit.
	st       stacks.Stack
	deployed string
	rec      RunRecord
	log      *Log
	// held says the run holds the working copy where it is; it gives the hold up only to move it itself.
	held bool
	// change is set for a step of an update and, as its first variable, for a return; pushed says its commit
	// is on the branch.
	change *VersionStep
	pushed bool
	// back is set for a return, see Engine.Return.
	back   *returnJob
	expect []imageExpect // set for a promotion that compares fingerprints, see verifyLoaded
	// undo is set for the rollback of an update under observation; the run then only rolls back.
	undo *undo
	// ticket is the place in the queue of a run started by start, see begin.
	ticket *ticket
	// stop is what Cancel ends; unbegun says Cancel took the run out of the line, cancelled that Cancel ended it.
	stop               *stopper
	unbegun, cancelled bool
	// tracked caches the files git tracks in the stack folder for the data directory check.
	tracked   []string
	trackedOK bool
	// findings is what the diagnosis of the rollback found out, for the event.
	findings Findings
	// untouched says the run failed before it changed a container, keptOff that its rollback left containers off; see
	// restart.
	untouched, keptOff bool
}

// outcome is what a run ended with. cause is why the run failed, rollbackErr why its rollback failed and
// at the commit the stack runs at after a success or a rollback.
type outcome struct {
	result      string
	cause       error
	rollbackErr error
	at          string
	backup      string
	// dirs are the missing data directories that stopped the run before it touched the stack.
	dirs []MissingDir
	// timeout says the run ran out of its time limit; cause names it.
	timeout bool
}

func (r *run) execute() {
	e := r.e
	defer e.wg.Done()
	if err := r.begin(); err != nil {
		r.abandon(err)
		return
	}
	out := r.perform()
	if r.held {
		e.releaseHold()
		r.held = false
	}
	rec := r.record(out, true)
	e.notify(r.event(rec, out))
}

// event is the event of the run's recorded result.
func (r *run) event(rec RunRecord, out outcome) Event {
	ev := Event{Kind: rec.Result, Stack: rec.Stack, Run: rec.ID, Commit: rec.Commit, Error: rec.Error, Findings: r.findings}
	switch {
	case out.timeout:
		ev.Cause = CauseTimeout
	case r.cancelled:
		ev.Cause = CauseCancelled
	case r.undo != nil:
		ev.Cause = r.undo.cause()
	}
	return ev
}

// perform runs the secured run under the run's own time limit, ended early by Cancel. The run holds its turn in
// the queue, which it gives up at the end; a run that Cancel took out of the line holds none and does nothing.
func (r *run) perform() outcome {
	head := "run " + r.e.stackText(r.rec.Stack, r.st.Name) + " at " + r.rec.Commit + " (" + r.rec.Trigger
	if c := r.change; c != nil {
		head += " " + r.e.stackText(r.rec.Stack, c.text())
	}
	r.log.Step(head + ")")
	if r.unbegun {
		return r.unbegunOutcome()
	}
	defer r.e.cfg.Queue.leave()
	r.e.forgetServices(r.rec.Stack)
	ctx, cancel := context.WithTimeout(r.stop.ctx, r.timeLimit())
	defer cancel()
	if r.undo != nil {
		return r.timedOut(ctx, r.reverse(ctx))
	}
	return r.cancelledOut(ctx, r.timedOut(ctx, r.secured(ctx)))
}

// record closes the run log, stores the result of the run in the state and returns the record. With
// freeSlot the stack's slot is given up in the same critical section, so a client that sees the result can
// start the next run.
func (r *run) record(out outcome, freeSlot bool) RunRecord {
	e := r.e
	rec := r.rec
	rec.Duration = e.cfg.Clock.Now().Sub(rec.Started)
	rec.Result, rec.Backup = out.result, out.backup
	switch out.result {
	case ResultFailed, ResultRolledBack, ResultNotReady:
		rec.Error = e.stackText(rec.Stack, out.cause.Error())
	case ResultRollbackFailed:
		rec.Error = e.stackText(rec.Stack, out.cause.Error()+"; rollback failed: "+out.rollbackErr.Error())
	}
	if out.result == ResultRolledBack {
		rec.RolledBackTo = out.at
	}
	tagErr, pruneErr := r.tagAndRead(&rec, out.at)
	r.log.line("result", rec.Result+" "+rec.Error)
	r.log.close()
	// An update step that failed before its commit was pushed left nothing on the branch to mark as failed.
	marks := r.change == nil || r.pushed

	now := e.cfg.Clock.Now().UTC()
	var dropped []RunRecord
	if freeSlot {
		e.mu.Lock()
	}
	uerr := e.update(func(s State) (State, error) {
		s = normalize(s)
		cur := s.Stacks[rec.Stack]
		x := rec
		cur.LastRun = &x
		cur.Folder = folderField(r.st)
		cur.DataDirs = nil
		cur.Findings = slices.DeleteFunc(cur.Findings, func(f Finding) bool { return f.Kind == FindingDataDirMissing })
		if len(out.dirs) > 0 {
			cur.DataDirs = &DataDirWait{Commit: rec.Commit, Dirs: out.dirs}
			cur.Findings = append([]Finding{dataDirFinding(out.dirs)}, cur.Findings...)
		}
		switch rec.Result {
		case ResultSucceeded, ResultNotReady:
			cur.Deployed, cur.FailedCommit = out.at, ""
			cur.Findings = slices.DeleteFunc(cur.Findings, func(f Finding) bool { return f.Kind == FindingProjectRenamed })
		case ResultFailed:
			// Waiting for a human is not a failed commit: the same commit runs once the directories exist.
			if marks && len(out.dirs) == 0 {
				cur.FailedCommit = rec.Commit
			}
		case ResultRolledBack:
			// The stack folder at the revert commit equals the old deployed state, so the next poll does not
			// start the failed version again.
			cur.Deployed = out.at
			if marks {
				cur.FailedCommit = rec.Commit
			}
		case ResultRollbackFailed:
			if marks {
				cur.FailedCommit = rec.Commit
			}
			cur.Paused = &Pause{Time: now, Run: rec.ID, Reason: e.stackText(rec.Stack, out.rollbackErr.Error())}
			cur.Findings = append([]Finding{{Kind: FindingPaused, Detail: e.pauseDetail(cur.Paused)}}, cur.Findings...)
		}
		if slices.Contains([]string{ResultSucceeded, ResultRolledBack, ResultNotReady}, rec.Result) {
			cur.DeployedTag = rec.Tag
			cur.Images, cur.Outside = rec.Images, r.outsideAfter(cur.Outside)
			cur.Findings = slices.DeleteFunc(cur.Findings, func(f Finding) bool { return f.Kind == FindingTagRejected })
			if tagErr != nil {
				cur.Findings = append(cur.Findings, Finding{Kind: FindingTagRejected,
					Detail: e.stackText(rec.Stack, "the tag of run "+rec.ID+" was not set or pushed: "+tagErr.Error())})
			}
			if pruneErr != nil {
				cur.Findings = append(cur.Findings, Finding{Kind: FindingTagRejected,
					Detail: e.stackText(rec.Stack, "old run tags were not deleted: "+pruneErr.Error())})
			}
		}
		r.track(&cur, rec, now)
		if rolledOut(rec.Result) && rec.Trigger == TriggerReturn && cur.Pin == nil {
			cur.Pin = &Hold{Since: now}
		}
		if cur.Pending != "" && (cur.Pending == rec.Commit || cur.Pending == out.at) {
			cur.Pending = ""
		}
		s.Stacks[rec.Stack] = cur
		dropped = s.addRun(rec)
		return s, nil
	})
	if e.afterResult != nil {
		e.afterResult(rec.Stack)
	}
	e.endRun(rec.Stack, freeSlot)
	if uerr != nil {
		e.cfg.Logger.Error("run result not recorded", "run", rec.ID, "error", uerr)
	}
	ids := make([]string, len(dropped))
	for i, d := range dropped {
		ids[i] = d.ID
	}
	e.logs.remove(ids...)
	return rec
}

func (e *Engine) notify(ev Event) {
	if e.cfg.Events == nil {
		return
	}
	defer func() {
		if p := recover(); p != nil {
			e.cfg.Logger.Error("the event hook panicked", "run", ev.Run, "panic", fmt.Sprint(p))
		}
	}()
	e.cfg.Events(ev)
}

// step logs the step and runs fn; a panic of the deployer is the step's error.
func (r *run) step(name string, fn func() error) (err error) {
	r.log.Step(name)
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("the deployer panicked: %v", p)
		}
	}()
	return fn()
}

// secured is the run itself: pull the new version (see prepare), stop and backup when a backup is planned, up,
// check, and the rollback when a later step fails.
// An update step commits and pushes its version change after the backup; see advance. A return does too and
// then restores the target update's backup, see returnJob.
func (r *run) secured(ctx context.Context) outcome {
	d, st, log := r.e.cfg.Deployer, r.st, r.log
	if out, stop := r.prepare(ctx); stop {
		return out
	}
	// The stack is stopped only for a backup of its data; otherwise Up recreates just what changed.
	planned := r.planBackup(ctx)
	if planned {
		if err := r.step("stop", func() error { return d.Stop(ctx, st, log) }); err != nil {
			return r.stopFailed(ctx, err)
		}
	}

	var (
		out      outcome
		backupID string
		failedAt string
		noData   string // why the rollback restores no data
		started  bool
	)
	err := r.step("backup", func() error {
		if r.deployed == "" {
			noData = "the stack was never deployed"
			log.Printf("none: %s", noData)
			return nil
		}
		if !planned {
			noData = "the stack has no backup rules"
			log.Printf("none: %s", noData)
			return nil
		}
		id, err := d.Backup(r.backupContext(ctx), st, r.deployed, log)
		switch {
		case errors.Is(err, ErrNoBackup):
			noData = "the stack has no backup rules"
			log.Printf("none: %s", noData)
			return nil
		case err != nil:
			noData = "the backup failed"
			return err
		}
		backupID, out.backup = id, r.e.stackText(r.rec.Stack, id)
		log.Printf("backup %s", id)
		return nil
	})
	if err != nil {
		failedAt = "backup"
	}
	if err == nil {
		err = r.guardRestore(backupID, noData)
		if err != nil {
			failedAt = "backup"
		}
	}
	if err == nil && r.change != nil {
		if err = r.advance(ctx); err != nil {
			failedAt = "commit"
		}
		st = r.st
	}
	if err == nil && r.back != nil {
		started = true // a restore overwrites the data, so a rollback has to put the backup back
		if err = r.restoreTarget(ctx, st); err != nil {
			failedAt = "restore"
		}
	}
	if err == nil {
		started = true
		if err = r.step("up", func() error { return d.Up(ctx, st, log) }); err != nil {
			failedAt = "up"
		}
	}
	if err == nil {
		if err = r.check(ctx, st, &out); err != nil {
			failedAt = "check"
		}
	}
	if err == nil {
		out.at = r.rec.Commit
		return out
	}
	return r.fail(ctx, out, failedAt, err, backupID, noData, started)
}

// checkDataDirs stops the run before the stack is touched when bind-mount source directories are missing that
// Docker would create as root for an image that does not run as root. Nothing is created here.
func (r *run) checkDataDirs(ctx context.Context) (outcome, bool) {
	c, ok := r.e.cfg.Deployer.(DataDirChecker)
	if !ok {
		return outcome{}, false
	}
	var dirs []MissingDir
	err := r.step("data-dirs", func() error {
		var err error
		dirs, err = c.MissingDataDirs(ctx, r.st, r.versioned, r.log)
		return err
	})
	switch {
	case err != nil:
		return outcome{result: ResultFailed, cause: fmt.Errorf("data-dirs: %w", err)}, true
	case len(dirs) == 0:
		r.log.Printf("none missing")
		return outcome{}, false
	}
	if len(dirs) > maxDataDirs {
		dirs = dirs[:maxDataDirs]
	}
	r.log.Printf("missing: %d", len(dirs))
	return outcome{result: ResultFailed, dirs: dirs, cause: errors.New(dataDirDetail(dirs))}, true
}

// versioned reports whether git tracks rel, a path below the stack folder, or something below it.
func (r *run) versioned(ctx context.Context, rel string) (bool, error) {
	l, ok := r.b.Copy.(interface {
		TrackedFiles(ctx context.Context, dir string) ([]string, error)
	})
	if !ok {
		return false, nil
	}
	if !r.trackedOK {
		files, err := l.TrackedFiles(ctx, r.st.Folder)
		if err != nil {
			return false, err
		}
		r.tracked, r.trackedOK = files, true
	}
	p := r.st.RepoPath(rel)
	for _, f := range r.tracked {
		if f == p || strings.HasPrefix(f, p+"/") {
			return true, nil
		}
	}
	return false, nil
}

// stackList reads the stacks of the working copy for classify; a list that cannot be read is empty, which
// leaves every change counting.
func (r *run) stackList() []stacks.Stack {
	list, _ := r.e.LoadStacks(r.b.Dir)
	return list
}

// revert moves the working copy to a commit whose stack folder equals the deployed state: a revert commit on
// the freshly fetched branch, pushed as a fast-forward, or the branch itself when it already has that state.
// It waits until no other run relies on the working copy and keeps everyone else off it meanwhile, and holds
// the ref lock from its fetch to its fast-forward; it returns holding the run's hold again.
func (r *run) revert(ctx context.Context, reason string) (string, error) {
	e, log, wc := r.e, r.log, r.b.Copy
	log.Step("revert")
	e.releaseHold()
	r.held = false
	if err := e.exclusive(ctx); err != nil {
		return "", fmt.Errorf("wait for the other runs: %w", err)
	}
	defer func() {
		e.share()
		r.held = true
	}()
	e.refs.Lock()
	defer e.refs.Unlock()

	if err := wc.Fetch(ctx); err != nil {
		return "", fmt.Errorf("fetch: %w", err)
	}
	changes, err := wc.Status(ctx)
	if err != nil {
		return "", fmt.Errorf("status: %w", err)
	}
	// Checked before anything is pushed: a working copy that cannot follow the revert must not get one.
	if local := classify(changes, r.stackList()); len(local[r.st.Folder]) > 0 {
		paths := slices.Clone(local[r.st.Folder])
		slices.Sort(paths)
		detail := e.localDetail(paths)
		return "", fmt.Errorf("the working copy has local changes and cannot follow a revert (%s); nothing was pushed", detail)
	}
	var at string
	for attempt := 1; at == ""; attempt++ {
		c, err := wc.RevertStack(ctx, r.st.Folder, r.deployed, r.rec.Commit, reason)
		if errors.Is(err, gitrepo.ErrNothingToRevert) {
			log.Printf("nothing to revert: the branch already has the deployed state of the stack")
			if at, err = wc.RemoteHead(ctx); err != nil {
				return "", err
			}
			break
		}
		if err != nil {
			return "", fmt.Errorf("revert: %w", err)
		}
		log.Printf("revert commit %s", c)
		err = r.step("push", func() error { return wc.Push(ctx, c) })
		switch {
		case err == nil:
			at = c
		case errors.Is(err, gitrepo.ErrPushRejected) && attempt == 1:
			log.Printf("rejected: the branch moved; fetching and reverting again")
			if err := wc.Fetch(ctx); err != nil {
				return "", fmt.Errorf("fetch: %w", err)
			}
		default:
			return "", fmt.Errorf("push: %w", err)
		}
	}
	if err := r.follow(ctx, at, "revert"); err != nil {
		return "", err
	}
	return at, nil
}
