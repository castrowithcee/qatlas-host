package engine

import (
	"errors"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/version"
)

// Observation is an update by qhost and its observation time: a failure of the stack from Since until before
// Until rolls back exactly this update. Run made it, From is the commit the stack ran at before it, Commit its
// commit and Backup the backup it made, empty when the stack had no backup rules. Variable and Version are the
// step the update took.
type Observation struct {
	Run    string `json:"run"`
	From   string `json:"from"`
	Commit string `json:"commit"`
	Backup string `json:"backup,omitempty"`
	// Variable and Version are the image version variable the update set and the version it set.
	Variable string    `json:"variable,omitempty"`
	Version  string    `json:"version,omitempty"`
	Since    time.Time `json:"since"`
	Until    time.Time `json:"until"`
}

func validateObservation(o *Observation) error {
	if o != nil && (!runIDRe.MatchString(o.Run) || !commitRe.MatchString(o.From) ||
		!commitRe.MatchString(o.Commit) || len(o.Backup) > maxNameLen || len(o.Variable) > MaxUpdateText ||
		len(o.Version) > MaxUpdateText || o.Since.IsZero() || !o.Until.After(o.Since)) {
		return errors.New("invalid observation")
	}
	return nil
}

func validateFailedVersions(m map[string]string) error {
	if len(m) > MaxUpdateItems {
		return errors.New("too many failed versions")
	}
	for variable, v := range m {
		if variable == "" || v == "" || len(variable) > MaxUpdateText || len(v) > MaxUpdateText {
			return errors.New("invalid failed version")
		}
	}
	return nil
}

// trackVersions updates what the run's result means for the versions of an update: a rolled-back step or
// observed update locks its version for every variable of its step, a successful update of a variable lifts its lock, and a successful or
// not-ready step starts the observation of the stack when its settings ask for one. A not-ready step neither
// locks nor lifts a lock.
func (r *run) trackVersions(cur *StackState, rec RunRecord, now time.Time) {
	cur.Observe = nil
	switch {
	case rec.Result == ResultSucceeded && r.change != nil && r.back == nil:
		cur.liftLocks(r.change.Variables(), r.change.To)
	case rec.Result == ResultRolledBack && r.undo != nil:
		// The observation names the leading variable only: the others of its group failed with it.
		cur.lockVersions(r.groupOf(r.undo.Variable), r.undo.Version)
	case rec.Result == ResultRolledBack && r.change != nil && r.locksVersion():
		cur.lockVersions(r.change.Variables(), r.change.To)
	}
	if d := r.st.ObserveTime(); (rec.Result == ResultSucceeded || rec.Result == ResultNotReady) && changesVersions(rec.Trigger) && d > 0 {
		cur.Observe = &Observation{Run: rec.ID, From: r.deployed, Commit: rec.Commit, Backup: rec.Backup,
			Since: now, Until: now.Add(d)}
		if r.change != nil {
			cur.Observe.Variable, cur.Observe.Version = r.change.Variable, r.change.To
		}
	}
}

// groupOf returns the variables of the update group the variable is in, or the variable alone.
func (r *run) groupOf(variable string) []string {
	if r.st.Rules != nil {
		if g, vars := r.st.Rules.Update.GroupOf(variable); g != "" {
			return vars
		}
	}
	return []string{variable}
}

// locksVersion says whether a rolled-back step locks its version: a promotion or a return never does, nor a run
// that Cancel ended, since the version did not fail.
func (r *run) locksVersion() bool { return r.back == nil && !r.cancelled }

// liftsLock reports whether a successful update to version lifts the lock on locked: only the locked version
// itself or a higher one does. Versions that cannot be compared lift it only when equal.
func liftsLock(locked, to string) bool {
	if locked == "" {
		return false
	}
	if locked == to {
		return true
	}
	a, ok1 := version.Split(to)
	b, ok2 := version.Split(locked)
	return ok1 && ok2 && a.Compare(b.Core) > 0
}

// lockVersion records version as failed for variable; an empty variable, from an observation made before
// the field existed, records nothing.
func (s *StackState) lockVersion(variable, version string) {
	if variable == "" {
		return
	}
	if s.FailedVersions == nil {
		s.FailedVersions = map[string]string{}
	}
	s.FailedVersions[variable] = version
}

// lockVersions records version as failed for every one of the variables.
func (s *StackState) lockVersions(variables []string, version string) {
	for _, v := range variables {
		s.lockVersion(v, version)
	}
}

// liftLocks lifts the lock of each variable that a successful update to version lifts.
func (s *StackState) liftLocks(variables []string, version string) {
	for _, v := range variables {
		if liftsLock(s.FailedVersions[v], version) {
			delete(s.FailedVersions, v)
		}
	}
}

// clonePtr copies the value p points to, nil stays nil.
func clonePtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}
