package service

import (
	"errors"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

// sourceSnapshot is the state of one source.
type sourceSnapshot struct {
	conf sourceConfig
	snap engine.Snapshot
	err  error // set when the engine state of the source cannot be read
	// log reads a run log of the source; nil when the snapshot was not made from an engine.
	log func(id string) (string, error)
}

// snapshots returns the state of every source in source order, or the first error.
func (s *sourceSet) snapshots() ([]sourceSnapshot, error) {
	out := s.snapshotsEach()
	for _, ss := range out {
		if ss.err != nil {
			return nil, ss.err
		}
	}
	return out, nil
}

// snapshotsEach returns the state of every source in source order; a source whose state cannot be read carries
// the error and an empty state, so the others stay usable.
func (s *sourceSet) snapshotsEach() []sourceSnapshot {
	var out []sourceSnapshot
	for _, src := range s.sources() {
		snap, err := src.eng.Snapshot()
		out = append(out, sourceSnapshot{conf: src.conf, snap: snap, err: err, log: src.eng.Log})
	}
	return out
}

// Snapshot merges the state of the sources by stack name: each name has the state of the source that owns it.
func (s *sourceSet) Snapshot() (engine.Snapshot, error) {
	snaps, err := s.snapshots()
	if err != nil {
		return engine.Snapshot{}, err
	}
	return mergeSnapshots(snaps, s.resolve().owner), nil
}

func mergeSnapshots(snaps []sourceSnapshot, owner map[string]*source) engine.Snapshot {
	out := engine.Snapshot{State: engine.State{Stacks: map[string]engine.StackState{}}, Active: map[string]string{}, Runs: map[string]string{},
		Claims: map[string]uint64{}, Work: map[string][]engine.Span{}}
	if len(snaps) > 0 {
		first := snaps[0].snap.State
		out.State.LastPoll, out.State.PollError, out.State.Head, out.State.RemoteHead, out.State.Note =
			first.LastPoll, first.PollError, first.Head, first.RemoteHead, first.Note
	}
	ownedBy := func(name string, c sourceConfig) bool { o := owner[name]; return o == nil || o.conf.ID == c.ID }
	for _, ss := range snaps {
		for name, spans := range ss.snap.Work {
			if _, seen := out.Work[name]; !seen && ownedBy(name, ss.conf) {
				out.Work[name], out.Claims[name] = spans, ss.snap.Claims[name]
			}
		}
		for name, st := range ss.snap.State.Stacks {
			if _, seen := out.State.Stacks[name]; !seen && ownedBy(name, ss.conf) {
				out.State.Stacks[name] = st
			}
		}
		for name, id := range ss.snap.Active {
			if _, seen := out.Active[name]; !seen && ownedBy(name, ss.conf) {
				out.Active[name] = id
				if run, ok := ss.snap.Runs[name]; ok {
					out.Runs[name] = run
				}
			}
		}
	}
	return out
}

// unreadableText is the answer's text for a state that cannot be read: a refusal by format number names its
// file once, without the wrapping that repeats the path.
func unreadableText(err error) string {
	var fe *formatnum.Error
	if errors.As(err, &fe) {
		return printable(fe.Error())
	}
	return printable(err.Error())
}

// Cancel ends the run of a stack at the source responsible for it.
func (s *sourceSet) Cancel(name string) (string, error) {
	return routed(s, name, func(e *engine.Engine) (string, error) { return e.Cancel(name) })
}

// runHolds tells whether a run, not other work, holds the slot of the stack.
func (s *sourceSet) runHolds(name string) bool {
	snap, err := s.Snapshot()
	return err == nil && snap.Runs[name] != ""
}

// RecordOutside stores the stops outside qhost at the source responsible for the stack.
func (s *sourceSet) RecordOutside(name string, seen time.Time, o *engine.OutsideStop) (bool, error) {
	return routed(s, name, func(e *engine.Engine) (bool, error) { return e.RecordOutside(name, seen, o) })
}
