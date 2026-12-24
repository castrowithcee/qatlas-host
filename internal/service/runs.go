package service

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

// runsAnswer maps an engine error to a fixed answer. Text from the engine's error is never passed on: it may
// carry names or paths from the working copy.
func runsAnswer(err error) error {
	if ans := gitUnsafeAnswer(err); ans != nil {
		return ans
	}
	switch {
	case errors.Is(err, engine.ErrRunActive):
		return control.NewError(control.CodeRunActive, wayRunActive)
	case errors.Is(err, engine.ErrLocalChanges):
		return control.NewError(control.CodeLocalChanges, "the stack has local changes in the working copy and is skipped; qhost source changes lists them, qhost source commit or qhost source discard clears them")
	case errors.Is(err, engine.ErrUnknownStack):
		return control.NewError(control.CodeNoSuchStack, "no such stack in the working copy")
	case errors.Is(err, engine.ErrUnreadable):
		return control.NewError(control.CodeUnreadable, wayUnreadable)
	case errors.Is(err, engine.ErrNotUpdatable):
		return control.NewError(control.CodeUnreadable, "the stack is deploy-only: its .env cannot be read, so it is not updated; 'qhost stack check' names the line")
	case errors.Is(err, engine.ErrNoDeployer):
		return control.NewError(control.CodeNoDeployer, "deployments are not available in this version")
	case errors.Is(err, engine.ErrNoRepo):
		return control.NewError(control.CodeNoRepo, wayNoRepo)
	case errors.Is(err, engine.ErrOrderEnded):
		return control.NewError(control.CodeOrderNotPermitted, "the control station that ordered it may not do it any more")
	case errors.Is(err, engine.ErrStopped):
		return control.NewError(control.CodeBusy, "the service is stopping")
	}
	if ans := stackStateAnswer(err); ans != nil {
		return ans
	}
	return err
}

// deployStack starts a manual run. A stopped stack is refused, but with a.First one that a start cannot bring up starts
// its run, see engine.FirstRun.
func deployStack(ctx context.Context, eng *sourceSet, a control.DeployArgs) (engine.RunInfo, error) {
	info, err := eng.Trigger(ctx, a.Stack)
	if !a.First || !errors.Is(err, engine.ErrStackStopped) {
		return info, err
	}
	first, ferr := routed(eng, a.Stack, func(e *engine.Engine) (engine.RunInfo, error) { return e.FirstRun(ctx, a.Stack) })
	if errors.Is(ferr, engine.ErrRanBefore) {
		return info, err
	}
	return first, ferr
}

func registerRunCommands(r *control.Registry, eng *sourceSet, version string, started time.Time, window func() *control.WindowResult, hostBackupOff func() bool) error {
	commands := map[string]control.Command{
		control.StatusCommand: reading(func(ctx context.Context, _ json.RawMessage) (any, error) {
			return control.StatusResult{Version: version, StartedAt: started, Engine: withRecurring(ctx, eng.history.Load(), time.Now(), eng.withLimits(engineStatus(eng.snapshotsEach()))), Backups: backupSwitch(hostBackupOff), Window: window()}, nil
		}),
		control.DeployCommand: inStack(changing(noticed(eng, control.ObserveActionDeploy, func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a control.DeployArgs
			if err := decodeArgs(raw, &a); err != nil {
				return nil, err
			}
			info, err := deployStack(ctx, eng, a)
			if err != nil {
				return nil, runsAnswer(err)
			}
			return control.DeployResult{ID: printable(info.ID), Stack: printable(info.Stack), Commit: printable(info.Commit)}, nil
		})), stackField),
		control.RunsCommand: inStack(reading(func(_ context.Context, raw json.RawMessage) (any, error) {
			var a control.RunsArgs
			if err := decodeArgs(raw, &a); err != nil {
				return nil, err
			}
			runs, err := eng.Runs(a.Stack)
			if err != nil {
				return nil, errors.New("the engine state cannot be read")
			}
			res := control.RunsResult{Runs: make([]control.RunInfo, 0, len(runs))}
			for _, rec := range runs {
				var unreadable string
				if err := eng.LogFormat(rec.ID); err != nil {
					unreadable = printable(err.Error())
				}
				res.Runs = append(res.Runs, control.RunInfo{
					ID: printable(rec.ID), Stack: printable(rec.Stack), Commit: printable(rec.Commit),
					Trigger: printable(rec.Trigger), Started: rec.Started, DurationMS: rec.Duration.Milliseconds(),
					Result: printable(rec.Result), Error: printable(rec.Error), Tag: printable(rec.Tag), Backup: printable(rec.Backup), LogUnreadable: unreadable, Images: fingerprintInfos(rec.Images),
				})
			}
			return res, nil
		}), stackField),
		control.ResumeCommand: inStack(changing(func(_ context.Context, raw json.RawMessage) (any, error) {
			var a control.ResumeArgs
			if err := decodeArgs(raw, &a); err != nil {
				return nil, err
			}
			p, err := eng.Resume(a.Stack)
			if err != nil {
				if errors.Is(err, engine.ErrNotPaused) {
					return nil, runsAnswer(err)
				}
				return nil, errors.New("the engine state cannot be written")
			}
			res := control.ResumeResult{Stack: printable(a.Stack)}
			if !p.Time.IsZero() {
				info := pauseInfo(p)
				res.Pause = &info
			}
			return res, nil
		}), stackField),
		control.PauseCommand:   inStack(changing(holdHandler(eng.SetPause, true)), stackField),
		control.UnpauseCommand: inStack(changing(holdHandler(eng.SetPause, false)), stackField),
		control.PinCommand:     inStack(changing(holdHandler(eng.SetPin, true)), stackField),
		control.UnpinCommand:   inStack(changing(holdHandler(eng.SetPin, false)), stackField),
		control.LogCommand: reading(func(_ context.Context, raw json.RawMessage) (any, error) {
			var a control.LogArgs
			if err := decodeArgs(raw, &a); err != nil {
				return nil, err
			}
			text, err := eng.Log(a.ID)
			if err != nil {
				if errors.Is(err, engine.ErrNoSuchRun) {
					return nil, runsAnswer(err)
				}
				if formatnum.Is(err) {
					return nil, control.NewError(control.CodeInternal, printable(err.Error()))
				}
				return nil, errors.New("the run log cannot be read")
			}
			// Run logs are sanitized line by line when written; the line breaks must survive.
			return control.LogResult{Text: text}, nil
		}),
	}
	for name, h := range commands {
		if err := r.Register(name, h); err != nil {
			return err
		}
	}
	return registerChangeWait(r, &eng.changes)
}

// registerCancelCommand registers the command that ends the run of a stack.
func registerCancelCommand(r *control.Registry, eng *sourceSet) error {
	return r.Register(control.CancelCommand, inStack(changing(func(_ context.Context, raw json.RawMessage) (any, error) {
		var a control.CancelArgs
		if err := decodeArgs(raw, &a); err != nil {
			return nil, err
		}
		id, err := eng.Cancel(a.Stack)
		if err != nil {
			return nil, cancelAnswer(err)
		}
		return control.CancelResult{Stack: printable(a.Stack), Run: printable(id)}, nil
	}), stackField))
}

// cancelAnswer maps an error of Cancel to a fixed answer.
func cancelAnswer(err error) error {
	switch {
	case errors.Is(err, engine.ErrNoRun):
		return control.NewError(control.CodeNoRun, "the stack has no run in progress")
	case errors.Is(err, engine.ErrRollbackRunning):
		return control.NewError(control.CodeRollbackRunning, "rollback in progress; it runs to its end")
	}
	return runsAnswer(err)
}

// holdHandler serves a command that sets or clears an operator mark.
func holdHandler(set func(context.Context, string, bool) (bool, error), on bool) control.Handler {
	return func(ctx context.Context, raw json.RawMessage) (any, error) {
		var a control.HoldArgs
		if err := decodeArgs(raw, &a); err != nil {
			return nil, err
		}
		changed, err := set(ctx, a.Stack, on)
		switch {
		case err == nil:
			return control.HoldResult{Stack: printable(a.Stack), Active: on, Changed: changed}, nil
		case errors.Is(err, engine.ErrUnknownStack), errors.Is(err, engine.ErrNoRepo), errors.Is(err, engine.ErrBusy), errors.Is(err, engine.ErrHeld):
			return nil, runsAnswer(err)
		}
		return nil, errors.New("the engine state cannot be written")
	}
}

// engineStatus reports every source and the stacks of every source, by name and for one name by source; the
// top-level poll fields are those of the source bound first.
func engineStatus(snaps []sourceSnapshot) control.EngineStatus {
	res := control.EngineStatus{Sources: []control.SourceStatus{}, Stacks: []control.StackStatus{}}
	for _, ss := range snaps {
		if ss.err != nil {
			res.Sources = append(res.Sources, control.SourceStatus{
				ID: ss.conf.ID, Path: ss.conf.Path, Kind: ss.conf.Kind, URL: ss.conf.URL, Unreadable: unreadableText(ss.err),
			})
			continue
		}
		st := ss.snap.State
		res.Sources = append(res.Sources, control.SourceStatus{
			ID: ss.conf.ID, Path: ss.conf.Path, Kind: ss.conf.Kind, URL: ss.conf.URL, LastPoll: st.LastPoll, PollError: printable(st.PollError),
			Note: printable(st.Note), GitUnsafe: printable(st.GitUnsafe), Head: printable(st.Head), RemoteHead: printable(st.RemoteHead), Held: heldInfo(st.Held),
		})
		for _, item := range stackStatuses(ss.snap) {
			if item.Observe != nil && ss.log != nil {
				item.Observe.FromVersion = observedFrom(item.Observe, ss.log)
			}
			item.Source = ss.conf.ID
			res.Stacks = append(res.Stacks, item)
		}
	}
	if len(res.Sources) > 0 {
		first := res.Sources[0]
		res.LastPoll, res.PollError, res.Note, res.Head, res.RemoteHead = first.LastPoll, first.PollError, first.Note, first.Head, first.RemoteHead
	}
	slices.SortStableFunc(res.Stacks, func(a, b control.StackStatus) int { return cmp.Compare(a.Name, b.Name) })
	return res
}

func stackStatuses(snap engine.Snapshot) []control.StackStatus {
	st := snap.State
	var res []control.StackStatus
	names := make([]string, 0, len(st.Stacks))
	for n := range st.Stacks {
		names = append(names, n)
	}
	for n := range snap.Active {
		if _, ok := st.Stacks[n]; !ok {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	names = slices.Compact(names)
	for _, n := range names {
		s := st.Stacks[n]
		item := control.StackStatus{
			Name: printable(n), Deployed: printable(s.Deployed), Pending: printable(s.Pending), Images: fingerprintInfos(s.Images),
			ActiveRun: printable(snap.Runs[n]), Busy: busyWord(snap, n), Findings: []control.FindingInfo{}, Removed: s.Removed, NotReady: notReadyInfo(s.Readiness), FailedVersions: printableMap(s.FailedVersions),
		}
		if s.LastRun != nil {
			item.LastRun = printable(s.LastRun.Result)
		}
		if s.Paused != nil {
			p := pauseInfo(*s.Paused)
			item.Paused = &p
		}
		if s.OperatorPause != nil {
			item.OperatorPause = &control.HoldInfo{Since: s.OperatorPause.Since}
		}
		if s.Pin != nil {
			item.Pinned = &control.HoldInfo{Since: s.Pin.Since}
		}
		if s.Stopped != nil {
			item.Stopped = &control.HoldInfo{Since: s.Stopped.Since}
		}
		for _, f := range s.Findings {
			info := control.FindingInfo{Kind: printable(f.Kind), Detail: printable(f.Detail)}
			for _, d := range f.Dirs {
				// Validated paths pass unchanged: a client acts on them, so they are never shortened.
				if engine.ValidDirPath(d.Path) {
					info.Dirs = append(info.Dirs, control.DirInfo{Path: d.Path, Owner: d.Owner, Container: printable(d.Container), Warning: printable(d.Warning)})
				}
			}
			item.Findings = append(item.Findings, info)
		}
		if f := s.Failure; f != nil {
			item.Findings = append(item.Findings, control.FindingInfo{Kind: engine.FindingContainerFailed, Detail: printable(failureDetail(*f))})
			item.Failure = failureInfo(*f)
		}
		if r := s.Repair; r != nil {
			item.Repair = &control.RepairInfo{Attempts: r.Attempts, Max: engine.MaxRepairAttempts, Last: r.Last, Next: r.Next}
			if r.Halted != nil {
				item.Repair.Halted = &control.HoldInfo{Since: r.Halted.Since}
			}
		}
		item.Observe = runningObserve(s, time.Now())
		item.Window, item.StoppedOutside = windowInfo(s.Window), outsideInfo(s.Outside)
		res = append(res, item)
	}
	return res
}

// printableMap is m with printable keys and values, nil when m is empty.
func printableMap(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[printable(k)] = printable(v)
	}
	return out
}

func pauseInfo(p engine.Pause) control.PauseInfo {
	return control.PauseInfo{Since: p.Time, Run: printable(p.Run), Reason: printable(p.Reason)}
}

// fingerprintInfos is the wire form of image fingerprints; they come from Docker, so they are only cleaned and
// never interpreted.
func fingerprintInfos(in []engine.ImageFingerprint) []control.FingerprintInfo {
	var out []control.FingerprintInfo
	for _, f := range in {
		out = append(out, control.FingerprintInfo{Service: printable(f.Service), Image: printable(f.Image),
			RepoDigest: printable(f.RepoDigest), ImageID: printable(f.ImageID)})
	}
	return out
}

// busyWord is the work holding the stack's slot when it has no run in progress.
func busyWord(snap engine.Snapshot, name string) string {
	if snap.Runs[name] != "" {
		return ""
	}
	return printable(snap.Active[name])
}

// runActiveWay replaces wayRunActive in the refusal of a stack that a run holds: the run can also be cancelled.
// Other work that holds the stack, such as a backup, cannot be cancelled, so its refusal keeps to the wait.
func runActiveWay(stack string) string {
	return "a run of this stack is already active; 'qhost stack cancel " + printable(stack) +
		"' ends it, or run the command again when it has ended"
}
