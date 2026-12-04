package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/registry"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
	"github.com/castrowithcee/qatlas-host/internal/updates"
	"github.com/castrowithcee/qatlas-host/internal/window"
)

// UpdateNotice tells that the maintenance window or the regular registry check found an update for a stack in
// manual mode, which it leaves to the operator. Items are the variables with an update.
type UpdateNotice struct {
	Stack string
	Items []engine.UpdateItem
	// Promote are the variables whose version runs proven in the stack's promote source and is higher than the
	// stack's own, each reported once per version of the source.
	Promote []engine.UpdateItem
}

// windowService runs the work of each opening of the maintenance window: a registry check of every stack,
// then the updates of the stacks in automatic mode, one after another, through the path 'qhost stack update' takes.
type windowService struct {
	stackUpdater
	sched *window.Scheduler
	clock window.Clock
	// checkFailed, when set, is told each stack whose registry check still failed at the end of the repeats, with
	// the stored error text of each failed variable.
	checkFailed func(stack, reason string, inRow int)
	// results are the notes of the opening that runs, see record; only run touches them.
	results map[string]engine.WindowResult
}

// stackUpdater reports and updates the stacks a scheduled registry check found updates for: the maintenance
// window or the regular check. label begins its log lines.
type stackUpdater struct {
	upd    *updatesService
	log    *slog.Logger
	label  string
	notify func(UpdateNotice)
	// patches, when set, is told the patches of fixed tags a check found for a stack, in every mode.
	patches func(stack string, notes []engine.PatchNote)
	// outcome, when set, is told the result a stack got in the maintenance window, see record.
	outcome func(stack string, r engine.WindowResult)
	// promoted is shared by the copies of the updater, so the window and the regular check report a version once.
	promoted *promoteSeen
}

func newWindowService(stateDir, hostFile string, hostPoll time.Duration, upd *updatesService, clock window.Clock, log *slog.Logger, notify func(UpdateNotice)) (*windowService, error) {
	if clock == nil {
		clock = systemClock{}
	}
	w := &windowService{stackUpdater: stackUpdater{upd: upd, log: log, label: "maintenance window", notify: notify, promoted: &promoteSeen{}}, clock: clock}
	w.outcome = w.setResult
	sched, err := window.New(window.Config{StateDir: stateDir, HostFile: hostFile, HostPoll: hostPoll, Job: w.run, Clock: clock, Logger: log})
	if err != nil {
		return nil, err
	}
	w.sched = sched
	return w, nil
}

func registerWindowCommands(r *control.Registry, w *windowService) error {
	if err := r.Register(control.WindowShowCommand, reading(w.handleShow)); err != nil {
		return err
	}
	if err := r.Register(control.WindowSetCommand, changing(w.handleSet)); err != nil {
		return err
	}
	return r.Register(control.WindowResetCommand, changing(w.handleReset))
}

// handleReset removes the own window of this service.
func (w *windowService) handleReset(_ context.Context, raw json.RawMessage) (any, error) {
	if err := decodeArgs(raw, &struct{}{}); err != nil {
		return nil, err
	}
	st, err := w.sched.Reset()
	if err != nil {
		w.log.Error("window setting not stored", "error", err)
		return nil, errWindowUnreadable
	}
	return windowResult(st), nil
}

var errWindowUnreadable = control.NewError(control.CodeInternal,
	"the stored window setting cannot be read; see the service log")

func (w *windowService) handleShow(_ context.Context, raw json.RawMessage) (any, error) {
	if err := decodeArgs(raw, &struct{}{}); err != nil {
		return nil, err
	}
	st, err := w.sched.Status()
	if err != nil {
		w.log.Error("window setting not readable", "error", err)
		return nil, errWindowUnreadable
	}
	return windowResult(st), nil
}

// handleSet validates every part before anything is stored; the texts of the answers are fixed.
func (w *windowService) handleSet(_ context.Context, raw json.RawMessage) (any, error) {
	var a control.WindowSetArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	c, err := windowChange(a)
	var st window.Status
	if err == nil {
		st, err = w.sched.Set(c)
	}
	var ie *window.InvalidError
	switch {
	case errors.As(err, &ie):
		return nil, control.NewError(control.CodeInvalid, ie.Text)
	case err != nil:
		w.log.Error("window setting not stored", "error", err)
		return nil, errWindowUnreadable
	}
	return windowResult(st), nil
}

// windowChange parses the parts a request names.
func windowChange(a control.WindowSetArgs) (window.Change, error) {
	return window.ParseChange(a.Days, a.Start, a.Duration, a.Zone)
}

// status is the window part of the status answer; nil when the setting cannot be read.
func (w *windowService) status() *control.WindowResult {
	st, err := w.sched.Status()
	if err != nil {
		return nil
	}
	res := windowResult(st)
	return &res
}

func windowResult(st window.Status) control.WindowResult {
	return control.WindowResult{
		Days: st.Window.Days.Names(), Start: window.FormatStart(st.Window.Start),
		Duration: window.FormatDuration(st.Window.Duration), Zone: st.Window.Zone,
		Origin: string(st.Origin), Warning: st.Warning,
		Open: st.Open, OpenUntil: st.OpenUntil, NextOpening: st.Next, LastRun: st.LastRun, Running: st.Running,
	}
}

// run is the work of one opening. Only stacks with the update trigger window are handled; the others are
// skipped without a notice, with a debug log line. Every such stack is checked at the registries and the result stored, as
// 'qhost stack updates --refresh' does, also for a paused or pinned stack, so an available update stays visible.
// A stack in manual mode is only reported. The stacks in automatic mode are updated in name order, each once
// the one before is done and its turn in the service's queue has come; a stack is skipped, with a log line that
// says why, when its marks forbid it, when it has nothing to update, or when 'qhost stack update' would refuse
// it. Once the window has closed, or once a step ended not-ready, nothing new begins: no further stack and no
// further version step; a step that has begun runs to its end. A stack whose registry limited requests or could
// not be reached is asked again after the others, see retry. When the repeats end, every stack whose check still
// carries an error is reported, see reportCheckFailed; nothing is reported when ctx has ended.
func (w *windowService) run(ctx context.Context, open func() bool) {
	w.results = nil
	defer w.storeResults()
	list, err := w.upd.loadStacks("")
	if err != nil {
		w.log.Warn("maintenance window: the stacks cannot be read; nothing is checked or updated", "error", err)
		return
	}
	list = slices.DeleteFunc(list, func(st stacks.Stack) bool {
		if trigger, _ := st.UpdateTrigger(); trigger != stacks.TriggerWindow {
			w.log.Debug("maintenance window: stack skipped", "stack", st.Name, "reason", "the update trigger is "+trigger)
			return true
		}
		return false
	})
	fresh, hint, ok := w.check(ctx, list)
	if !ok {
		w.log.Warn("maintenance window: the registry check did not finish; nothing is updated")
		return
	}
	w.store(list, fresh)
	var updated []string
	notReady := false
	for _, st := range list {
		if ctx.Err() != nil {
			return
		}
		ok, red := w.handle(ctx, st, fresh[st.Name], open, notReady)
		updated, notReady = appendIf(updated, st.Name, ok), notReady || red
	}
	updated = w.retry(ctx, open, list, fresh, hint, updated, notReady)
	if ctx.Err() == nil {
		w.reportCheckFailed(list, fresh)
	}
	w.upd.recheck(ctx, updated)
}

func appendIf(list []string, name string, ok bool) []string {
	if ok {
		return append(list, name)
	}
	return list
}

// handle treats one stack with its fresh check: it is skipped, reported in manual mode, or updated in automatic
// mode unless halt forbids it. It tells whether a step succeeded and whether a step ended not-ready.
func (w *windowService) handle(ctx context.Context, st stacks.Stack, check engine.UpdateCheck, open func() bool, notReady bool) (bool, bool) {
	w.reportPatches(st, check)
	switch {
	case st.Err != nil:
		w.record(st.Name, w.skipped(st.Name, "the stack cannot be read"))
		return false, false
	case st.EnvErr != nil:
		w.record(st.Name, w.skipped(st.Name, "the stack is deploy-only because its .env cannot be read"))
		return false, false
	case st.UpdateMode() == stacks.ModeManual:
		w.report(ctx, st, check)
		return false, false
	case st.UpdateMode() != stacks.ModeAutomatic:
		return false, false
	}
	if reason := w.halt(open, notReady); reason != "" {
		w.log.Info("maintenance window: stack waits for the next window", "stack", st.Name, "reason", reason)
		w.record(st.Name, engine.WindowResult{Result: engine.WindowDeferred, Reason: reason})
		return false, false
	}
	return w.update(ctx, st.Name, check, open)
}

const (
	retryFirstWait = time.Minute
	retryMaxWait   = 15 * time.Minute
)

// retry asks the stacks whose registry check failed transiently again, with a wait that starts at retryFirstWait,
// doubles up to retryMaxWait and is at least the wait the registry asked for (hint). It stops when no stack
// is left, when the next wait reaches past the end of the window, when the window has closed, or when ctx ends.
// Only the stacks still failing are asked and stored, and their answers replace those in fresh. It returns the
// updated stacks, with those of the main pass; a step that ended not-ready stops further updates, as in the main
// pass.
func (w *windowService) retry(ctx context.Context, open func() bool, list []stacks.Stack, fresh map[string]engine.UpdateCheck, hint time.Duration, updated []string, notReady bool) []string {
	pending := transientStacks(list, fresh)
	for wait := time.Duration(0); len(pending) > 0; {
		wait = min(max(2*wait, retryFirstWait), retryMaxWait)
		d := max(wait, hint)
		end := w.windowEnd()
		if end.IsZero() || !w.clock.Now().Add(d).Before(end) {
			w.log.Info("maintenance window: stacks stay unchecked, the next asking would fall after the window", "stacks", len(pending))
			return updated
		}
		timer := w.clock.After(d) // before the log line, so a test that sees the line can move the clock on
		w.log.Info("maintenance window: the registry check failed for a transient reason; asking again", "stacks", len(pending), "wait", d.String())
		select {
		case <-ctx.Done():
			return updated
		case <-timer:
		}
		if !open() {
			return updated
		}
		got, h, ok := w.check(ctx, pending)
		if !ok {
			return updated
		}
		hint = h
		w.store(pending, got)
		maps.Copy(fresh, got)
		for _, st := range pending {
			if ctx.Err() != nil {
				return updated
			}
			ok, red := w.handle(ctx, st, got[st.Name], open, notReady)
			updated, notReady = appendIf(updated, st.Name, ok), notReady || red
		}
		pending = transientStacks(pending, got)
	}
	return updated
}

// windowCheckTimeout bounds one registry check of the window; a test shortens it.
var windowCheckTimeout atomic.Int64

func init() { windowCheckTimeout.Store(int64(control.UpdatesRefreshTimeout)) }

// check asks the registries for list within the refresh timeout. A stack the timeout cut off is returned as
// failed with the timeout text, a transient failure, next to those that finished. ok is false when ctx itself
// ended, so the service is stopping.
func (w *windowService) check(ctx context.Context, list []stacks.Stack) (fresh map[string]engine.UpdateCheck, hint time.Duration, ok bool) {
	cctx, cancel := context.WithTimeout(ctx, time.Duration(windowCheckTimeout.Load()))
	defer cancel()
	fresh, hint, err := w.upd.hintDetector().CheckHinted(cctx, list)
	if err != nil {
		if ctx.Err() != nil {
			return nil, 0, false
		}
		w.log.Warn("maintenance window: the registry check ran into its timeout; the stacks not reached are asked again", "error", err)
		maps.Copy(fresh, updates.Unchecked(list, fresh, w.clock.Now()))
	}
	return fresh, hint, true
}

// transientStacks are the stacks of list whose check in fresh failed for a reason that may pass.
func transientStacks(list []stacks.Stack, fresh map[string]engine.UpdateCheck) []stacks.Stack {
	return slices.DeleteFunc(slices.Clone(list), func(st stacks.Stack) bool {
		return !slices.ContainsFunc(fresh[st.Name].Items, updates.Transient)
	})
}

// reportCheckFailed tells the stacks of list whose check in fresh still carries an error, whatever its cause,
// including those the repeats did not ask again, such as one with refused credentials.
func (w *windowService) reportCheckFailed(list []stacks.Stack, fresh map[string]engine.UpdateCheck) {
	for _, st := range list {
		var reasons []string
		for _, it := range fresh[st.Name].Items {
			if it.Status == engine.UpdateError {
				reasons = append(reasons, checkFailure(it))
			}
		}
		if len(reasons) == 0 {
			continue
		}
		reason := strings.Join(reasons, "; ")
		w.log.Info("maintenance window: the registry check failed", "event", "check-failed", "stack", st.Name, "reason", reason)
		if w.checkFailed != nil {
			w.checkFailed(st.Name, reason, w.skippedInRow(st.Name))
		}
	}
}

// checkFailure is the reason of one variable whose check failed: variable and stored cause, then image and
// registry host.
func checkFailure(it engine.UpdateItem) string {
	where := it.Image
	if repo, err := registry.ParseRepo(it.Image); err == nil {
		where += " on " + repo.Host
	}
	return it.Variable + ": " + it.Error + " (" + where + ")"
}

// windowEnd is the end of the open window, zero when it is closed or cannot be read.
func (w *windowService) windowEnd() time.Time {
	st, err := w.sched.Status()
	if err != nil {
		return time.Time{}
	}
	return st.OpenUntil
}

// store keeps the fresh registry check of every stack.
func (w *windowService) store(list []stacks.Stack, fresh map[string]engine.UpdateCheck) {
	for _, st := range list {
		if check, ok := fresh[st.Name]; ok {
			if err := w.upd.eng.RecordUpdates(st.Name, check); err != nil {
				w.log.Warn("maintenance window: the registry check cannot be stored", "stack", st.Name, "error", err)
			}
		}
	}
}

// halt says why no further stack begins in this opening, empty when one may: the window has closed, or a run
// ended not-ready, so the host is not loaded with the next update while a stack is not ready.
func (w *windowService) halt(open func() bool, notReady bool) string {
	switch {
	case !open():
		return "the window has closed"
	case notReady:
		return "a run before ended not-ready"
	}
	return ""
}

func (u stackUpdater) skip(name, reason string) {
	u.log.Info(u.label+": stack skipped", "stack", name, "reason", reason)
}

// report emits the notice of a stack in manual mode with an available update. It sends nothing anywhere.
func (u stackUpdater) report(ctx context.Context, st stacks.Stack, check engine.UpdateCheck) {
	name := st.Name
	var items []engine.UpdateItem
	var failed map[string]string
	if cur, _, err := u.upd.eng.Stack(name); err == nil {
		failed = cur.FailedVersions
	}
	for _, it := range onePerVariable(check.Items) {
		if it.Status == engine.UpdateAvailable && it.Selected != failed[it.Variable] {
			items = append(items, it)
		}
	}
	items = groupItems(items, st.Rules)
	for _, it := range items {
		u.log.Info("update available", "event", "update-available", "stack", name, "mode", stacks.ModeManual,
			"variable", it.Variable, "current", it.Current, "available", it.Selected)
	}
	promote := groupItems(u.promoteNotice(ctx, st), st.Rules)
	for _, it := range promote {
		u.log.Info("update available in the source", "event", "update-available", "stack", name, "mode", stacks.ModeManual,
			"source", st.Rules.Update.PromoteSource, "variable", it.Variable, "current", it.Current, "available", it.Selected)
	}
	if (len(items) > 0 || len(promote) > 0) && u.notify != nil {
		u.notify(UpdateNotice{Stack: name, Items: items, Promote: promote})
	}
}

// update updates one stack in automatic mode and tells whether a step succeeded and whether a step ended
// not-ready. open tells whether a new step may begin; the regular check passes one that always allows it.
func (u stackUpdater) update(ctx context.Context, name string, check engine.UpdateCheck, open func() bool) (bool, bool) {
	steps, res := u.plan(ctx, name, check)
	if len(steps) == 0 {
		u.record(name, res)
		return false, false
	}
	results, err := u.upd.eng.UpdateWhile(ctx, name, steps, open)
	if err != nil {
		u.record(name, u.skipped(name, refusal(ctx, err)))
		return false, false
	}
	succeeded, failed, notReady := false, false, false
	for _, r := range results {
		switch {
		case r.Run != "":
			u.log.Info(u.label+": update step finished", "stack", name, "variable", r.Names(),
				"from", r.From, "to", r.To, "run", r.Run, "result", r.Result)
			succeeded = succeeded || r.Result == engine.ResultSucceeded
			failed = failed || r.Result != engine.ResultSucceeded
			notReady = notReady || r.Result == engine.ResultNotReady
		case failed:
			u.log.Info(u.label+": update step not attempted after a failed step", "stack", name,
				"variable", r.Names(), "to", r.To)
		default:
			u.log.Info(u.label+": update step waits for the next window", "stack", name,
				"variable", r.Names(), "to", r.To, "reason", "the window has closed")
		}
	}
	u.record(name, stepsOutcome(results))
	return succeeded, notReady
}

// plan decides the steps of an automatic update. With none, the result says why: nothing to update, a skip, or
// an empty result when the stack's marks forbid the window to touch it.
func (u stackUpdater) plan(ctx context.Context, name string, check engine.UpdateCheck) ([]engine.VersionStep, engine.WindowResult) {
	eng := u.upd.eng
	verdict, err := eng.WindowEligibility(name)
	switch {
	case err != nil:
		return nil, u.skipped(name, "the engine state cannot be read")
	case !verdict.Allowed:
		u.skip(name, "marked "+strings.Join(verdict.Reasons, ", "))
		return nil, engine.WindowResult{}
	}
	if reason := nothingToUpdate(check); reason != "" {
		u.skip(name, reason)
		return nil, checkOutcome(check, reason)
	}
	pctx, cancel := context.WithTimeout(ctx, control.UpdatesRefreshTimeout)
	defer cancel()
	st, err := eng.CheckUpdate(pctx, name)
	var steps []engine.VersionStep
	if err == nil {
		var cur engine.StackState
		if cur, _, err = eng.Stack(name); err == nil {
			steps, err = u.upd.detector.Plan(pctx, st, "", "", cur.FailedVersions)
		}
	}
	switch {
	case err != nil:
		return nil, u.skipped(name, refusal(pctx, err))
	case len(steps) == 0:
		u.skip(name, "nothing to update")
		return nil, engine.WindowResult{Result: engine.WindowNothingToDo}
	}
	return steps, engine.WindowResult{}
}

// nothingToUpdate says why a stored check offers no update, empty when it offers one.
func nothingToUpdate(check engine.UpdateCheck) string {
	reason := "nothing to update"
	for _, it := range check.Items {
		switch it.Status {
		case engine.UpdateAvailable:
			return ""
		case engine.UpdateError:
			reason = "the registry check failed for variable " + it.Variable + ": " + it.Error
		}
	}
	return reason
}

// refusal is the fixed text of why a stack cannot be updated.
func refusal(ctx context.Context, err error) string {
	var ce *control.Error
	if errors.As(updateAnswer(ctx, err), &ce) {
		return ce.Message
	}
	return "the stack cannot be updated now"
}
