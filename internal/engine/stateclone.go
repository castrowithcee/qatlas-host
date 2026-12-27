package engine

import (
	"maps"
	"slices"
)

// clone copies the maps and slices, so a returned snapshot never shares memory with engine state.
func (s State) clone() State {
	out := s
	out.Held, out.Confirmed = s.Held.clone(), maps.Clone(s.Confirmed)
	out.Stacks = make(map[string]StackState, len(s.Stacks))
	for k, v := range s.Stacks {
		out.Stacks[k] = v.clone()
	}
	out.Runs = append([]RunRecord(nil), s.Runs...)
	return out
}

// clone is clone of State for one stack.
func (v StackState) clone() StackState {
	v.Findings = append([]Finding(nil), v.Findings...)
	v.LastRun, v.Dropped, v.Paused = clonePtr(v.LastRun), clonePtr(v.Dropped), clonePtr(v.Paused)
	if v.DataDirs != nil {
		w := *v.DataDirs
		w.Dirs = append([]MissingDir(nil), w.Dirs...)
		v.DataDirs = &w
	}
	v.OperatorPause, v.Pin = clonePtr(v.OperatorPause), clonePtr(v.Pin)
	v.Stopped, v.Outside = clonePtr(v.Stopped), v.Outside.clone()
	if v.Updates != nil {
		u := *v.Updates
		u.Items = append([]UpdateItem(nil), u.Items...)
		u.Patches = slices.Clone(u.Patches)
		v.Updates = &u
	}
	if v.Failure = clonePtr(v.Failure); v.Failure != nil {
		v.Failure.Finding = v.Failure.Finding.clone()
	}
	v.Services, v.Images = append([]string(nil), v.Services...), slices.Clone(v.Images)
	v.StoppedContainers = append([]string(nil), v.StoppedContainers...)
	if v.Repair != nil {
		r := *v.Repair
		r.Halted = clonePtr(r.Halted)
		v.Repair = &r
	}
	v.Observe, v.Readiness, v.Window = clonePtr(v.Observe), clonePtr(v.Readiness), clonePtr(v.Window)
	v.FailedVersions = maps.Clone(v.FailedVersions)
	return v
}
