package service

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
)

// stationStacks answers a control station with the stacks of the deploy service of engineID, from its stored state
// alone: no container engine and no registry is asked.
func stationStacks(eng *sourceSet, engineID string) control.Handler {
	if engineID == "" {
		engineID = control.EngineSystem
	}
	return func(_ context.Context, raw json.RawMessage) (any, error) {
		if err := decodeArgs(raw, &struct{}{}); err != nil {
			return nil, err
		}
		type ref struct{ source, stack string }
		states := map[ref]engine.StackState{}
		res := control.StationStacksResult{}
		snaps := eng.snapshotsEach()
		for _, ss := range snaps {
			res.Unanswered = res.Unanswered || ss.err != nil
			for name, st := range ss.snap.State.Stacks {
				states[ref{ss.conf.ID, name}] = st
			}
		}
		list := engineStatus(snaps).Stacks
		for i, st := range list {
			if !control.Primary(list, i) {
				continue
			}
			res.Stacks = append(res.Stacks, stationStack(st, states[ref{st.Source, st.Name}]))
		}
		return res.Checked(engineID), nil
	}
}

func stationStack(st control.StackStatus, state engine.StackState) control.StationStack {
	out := control.StationStack{Name: st.Name, State: stationStackState(st), LastResult: st.LastRun}
	if r := state.LastRun; r != nil && !r.Started.IsZero() {
		started := r.Started.UTC()
		out.LastRun = &started
	}
	if state.Updates == nil {
		return out
	}
	for _, it := range state.Updates.Items {
		v := control.StationStackVersion{Variable: it.Variable, Version: it.Current}
		if it.Status == engine.UpdateAvailable {
			v.Update = it.Selected
		}
		out.Versions = append(out.Versions, v)
	}
	return out
}

// stationStackState is the state of st in one word. It ranks as the stack list of the terminal interface does, but a
// failure goes before the marks of an operator: a control station sees no findings beside the word.
func stationStackState(st control.StackStatus) string {
	switch {
	case st.ActiveRun != "" || st.Busy != "":
		return control.StationStackBusy
	case st.Paused != nil:
		return control.StationStackBlocked
	case st.Removed:
		return control.StationStackRemoved
	case st.Stopped != nil, st.StoppedOutside.AsAWhole():
		return control.StationStackStopped
	case stackFails(st):
		return control.StationStackFailing
	case stackWaits(st):
		return control.StationStackBlocked
	case st.OperatorPause != nil:
		return control.StationStackPaused
	case st.Deployed == "":
		return control.StationStackNotDeployed
	case st.Pending != "":
		return control.StationStackPending
	}
	return control.StationStackRunning
}

func stackFails(st control.StackStatus) bool {
	failed := []string{engine.ResultFailed, engine.ResultRolledBack, engine.ResultRollbackFailed}
	return st.Failure != nil || st.NotReady != nil || st.Repair != nil && st.Repair.Halted != nil || slices.Contains(failed, st.LastRun)
}

// stackWaits reports whether st gets no run until a person acts on its folder.
func stackWaits(st control.StackStatus) bool {
	waits := []string{engine.FindingDataDirMissing, engine.FindingUnreadable, engine.FindingLocalChanges, engine.FindingNameCollision}
	return slices.ContainsFunc(st.Findings, func(f control.FindingInfo) bool { return slices.Contains(waits, f.Kind) })
}
