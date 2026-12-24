package engine

import (
	"errors"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// The limits of the stacks a repository brings by itself, see Limits.
const (
	DefaultMaxStacks = 256
	DefaultMaxNew    = 10
	// HighestLimit is the most either limit can be set to. Reading that many stacks takes one to two seconds, and
	// the answers that list them fit into control.MaxStacksResponseBytes.
	HighestLimit = 2000
	// maxHeldNames bounds the stacks Held names; Count is always the true number.
	maxHeldNames = 50
)

// The limits a Held names.
const (
	LimitStacks = "max-stacks"
	LimitNew    = "max-new"
)

var (
	// ErrHeld refuses a mark on a stack that is held back; a deployment by hand or Admit lets it in first.
	ErrHeld = errors.New("the stack is new and held back by a limit")
	// ErrNotHeld is a stack named to Admit that is not held back.
	ErrNotHeld = errors.New("the stack is not held back")
	// ErrHeldChanged is an Admit of all stacks whose list is not the one that was read any more.
	ErrHeldChanged = errors.New("the stacks held back changed since they were listed")
)

// Limits are the bounds of one deploy service for the stacks that Git brings in. Stacks counts all of them over
// every source, New those a poll finds new together with the ones still held back.
type Limits struct{ Stacks, New int }

// Reached names the limits that known stacks with fresh further ones go over, when atOnce of them are new at once.
func (l Limits) Reached(known, fresh, atOnce int) []string {
	var out []string
	if known+fresh > l.Stacks {
		out = append(out, LimitStacks)
	}
	if atOnce > l.New {
		out = append(out, LimitNew)
	}
	return out
}

// Held are the new stacks of one source that no run may start until a person decides. They have no entry in
// State.Stacks or State.Confirmed, which is what makes a stack known. ID and Since stay the same until none is held any more.
type Held struct {
	ID    string    `json:"id"`
	Since time.Time `json:"since"`
	Count int       `json:"count"`
	// Names are the first of them by name.
	Names []string `json:"names"`
	// Limits are the limits that were reached at the last poll, one or both.
	Limits []string `json:"limits"`
	// Admitted counts those let in by hand. They still count as new at once, so that letting some in never lets the rest follow.
	Admitted int `json:"admitted,omitempty"`
}

func (h *Held) atOnce() int {
	if h == nil {
		return 0
	}
	return h.Count + h.Admitted
}

func (h *Held) clone() *Held {
	if h == nil {
		return nil
	}
	c := *h
	c.Names, c.Limits = slices.Clone(h.Names), slices.Clone(h.Limits)
	return &c
}

func validateHeld(h *Held) error {
	if h == nil {
		return nil
	}
	counted := h.Count > 0 && h.Admitted >= 0 && len(h.Names) <= min(maxHeldNames, h.Count) && len(h.Limits) > 0 && len(h.Limits) <= 2
	if !counted || h.Since.IsZero() || !runIDRe.MatchString(h.ID) ||
		slices.ContainsFunc(h.Names, func(n string) bool { return n == "" || len(n) > maxNameLen }) ||
		slices.ContainsFunc(h.Limits, func(l string) bool { return l != LimitStacks && l != LimitNew }) {
		return errors.New("invalid held stacks")
	}
	return nil
}

func validateConfirmed(m map[string]string) error {
	for name, folder := range m {
		if name == "" || max(len(name), len(folder)) > maxNameLen {
			return errors.New("invalid confirmed stack")
		}
	}
	return nil
}

// knows tells whether the stack is no new one.
func (s State) knows(name string) bool {
	_, known := s.Stacks[name]
	_, confirmed := s.Confirmed[name]
	return known || confirmed
}

// HoldsBack tells whether the stack, which a working copy lists, is held back.
func (s State) HoldsBack(name string) bool { return s.Held != nil && !s.knows(name) }

// Admission is shared by the engines of one deploy service. It keeps two polls at the same time from going over
// a limit together: whoever decides holds it from counting to storing the result. It is taken after the
// working-copy lock. A nil Admission limits nothing.
type Admission struct {
	mu sync.Mutex
	// Limits returns the limits as they are set now, Engines the engines of every source.
	Limits  func() Limits
	Engines func() []*Engine
}

func (a *Admission) lock() (unlock func()) {
	if a == nil {
		return func() {}
	}
	a.mu.Lock()
	return a.mu.Unlock
}

// others counts the stacks the other sources know and those new at once there. An engine on the same state is the
// same source while it is replaced. A source whose state cannot be read counts nothing: its engine starts nothing.
func (a *Admission) others(e *Engine) (known, atOnce int) {
	for _, o := range a.Engines() {
		if o.cfg.StateDir == e.cfg.StateDir {
			continue
		}
		if s, err := o.store.load(); err == nil {
			known, atOnce = known+s.Known(), atOnce+s.Held.atOnce()
		}
	}
	return known, atOnce
}

// goneStacks maps a folder to the stacks of the state that are no longer listed under their name and that keep
// accepts.
func goneStacks(s State, present map[string]bool, keep func(StackState) bool) map[string][]string {
	gone := map[string][]string{}
	for name, st := range s.Stacks {
		if !present[name] && keep(st) {
			gone[st.folder(name)] = append(gone[st.folder(name)], name)
		}
	}
	return gone
}

func wasDeployed(s StackState) bool { return s.Deployed != "" }

// Known counts the stacks of the state without those of which only the history is left.
func (s State) Known() int {
	n := 0
	for _, st := range s.Stacks {
		if !st.Removed || wasDeployed(st) {
			n++
		}
	}
	for name := range s.Confirmed {
		if _, ok := s.Stacks[name]; !ok {
			n++
		}
	}
	return n
}

// newStacks returns the listed stacks the state does not know, and how many stacks it will know after a poll of
// the list. A folder the state has under another name is known: its project name changed or cannot be read now.
func newStacks(s State, list []stacks.Stack) (fresh []stacks.Stack, known int) {
	present := map[string]bool{}
	for _, st := range list {
		present[st.Name] = true
	}
	gone := goneStacks(s, present, func(StackState) bool { return true })
	for name, st := range s.Stacks {
		if present[name] || wasDeployed(st) {
			known++
		}
	}
	for _, st := range list {
		_, stored := s.Stacks[st.Name]
		switch {
		case stored:
		case s.knows(st.Name), len(gone[st.Folder]) > 0:
			known++
		default:
			fresh = append(fresh, st)
		}
	}
	// Two folders can claim one name; the state has one entry for it.
	return slices.CompactFunc(fresh, func(a, b stacks.Stack) bool { return a.Name == b.Name }), known
}

// intake is what a poll decided about the new stacks of its list.
type intake struct {
	// held is the record to store, nil when nothing is held back; opened says this poll began to hold.
	held   *Held
	opened bool
	// names are the stacks held back.
	names map[string]bool
	// confirmed are the confirmed stacks the poll knew of; those it lists are known now.
	confirmed map[string]string
}

// settle stores what a poll decided. A stack confirmed meanwhile stays confirmed.
func (s *State) settle(in intake) {
	s.Held = in.held
	maps.DeleteFunc(s.Confirmed, func(name, _ string) bool { _, seen := in.confirmed[name]; return seen })
}

// takeIn decides about the new stacks of the list: all of them come in, or none when a limit would be exceeded.
// The caller stores the result before it gives the admission up with done.
func (e *Engine) takeIn(s State, list []stacks.Stack, now time.Time) (in intake, done func()) {
	a := e.cfg.Admission
	done, in.confirmed = a.lock(), s.Confirmed
	if a == nil {
		return in, done
	}
	fresh, known := newStacks(s, list)
	if len(fresh) == 0 {
		return in, done
	}
	admitted := 0
	if s.Held != nil {
		admitted = s.Held.Admitted
	}
	otherKnown, otherNew := a.others(e)
	reached := a.Limits().Reached(known+otherKnown, len(fresh), len(fresh)+admitted+otherNew)
	if len(reached) == 0 {
		return in, done
	}
	in.names, in.held = map[string]bool{}, s.Held.clone()
	for _, st := range fresh {
		in.names[st.Name] = true
	}
	if in.opened = in.held == nil; in.opened {
		in.held = &Held{ID: newID(now), Since: now}
	}
	in.held.Count, in.held.Names, in.held.Limits = len(fresh), heldNames(fresh), reached
	return in, done
}

// tell reports the stacks a poll began to hold back.
func (e *Engine) tell(in intake) {
	if !in.opened {
		return
	}
	e.cfg.Logger.Warn("new stacks are held back until a person decides", "stacks", in.held.Count, "limits", in.held.Limits)
	if e.cfg.Held != nil {
		e.cfg.Held(*in.held.clone())
	}
}

func heldNames(list []stacks.Stack) []string {
	names := make([]string, 0, maxHeldNames)
	for _, st := range list[:min(len(list), maxHeldNames)] {
		names = append(names, st.Name)
	}
	return names
}

// release takes a stack that a person let in off those held back; the next poll sets the count right.
func (s *State) release(name string) {
	h := s.Held.clone()
	if h == nil {
		return
	}
	h.Admitted++
	h.Count = max(h.Count-1, 1)
	h.Names = slices.DeleteFunc(h.Names, func(n string) bool { return n == name })
	h.Names = h.Names[:min(len(h.Names), h.Count)]
	s.Held = h
}

// confirm makes a stack known that has no state yet and reports whether it was new.
func (s *State) confirm(st stacks.Stack) bool {
	if s.knows(st.Name) {
		return false
	}
	if s.Confirmed == nil {
		s.Confirmed = map[string]string{}
	}
	s.Confirmed[st.Name] = st.Folder
	s.release(st.Name)
	return true
}

// Confirm makes stacks known that a person confirmed, whatever the limits say: what a source holds when it is
// bound, a project taken over into it and a stack deployed by hand. A stack that was not read stays new.
func (e *Engine) Confirm(list ...stacks.Stack) error {
	defer e.cfg.Admission.lock()()
	s, err := e.snapshot()
	if err != nil {
		return err
	}
	list = slices.DeleteFunc(slices.Clone(list), func(st stacks.Stack) bool {
		return s.knows(st.Name) || errors.Is(st.Err, stacks.ErrNotRead)
	})
	if len(list) == 0 {
		return nil
	}
	err = e.update(func(s State) (State, error) {
		s = normalize(s)
		for _, st := range list {
			s.confirm(st)
		}
		return s, nil
	})
	if err == nil && s.Held != nil {
		e.Wake()
	}
	return err
}

// LoadStacks reads the working copy in dir; a stack the engine knows is read whatever the bounds of a reading say. The
// maps and slices of a stack belong to the next reading as well, so nobody changes them, see stacks.Cache.
func (e *Engine) LoadStacks(dir string) ([]stacks.Stack, error) {
	folders := sync.OnceValue(e.knownFolders)
	return e.stacks.LoadKnown(dir, func(folder string) bool { return folders()[folder] })
}

func (e *Engine) knownFolders() map[string]bool {
	s, err := e.snapshot()
	if err != nil {
		return nil
	}
	folders := make(map[string]bool, len(s.Stacks))
	for name, st := range s.Stacks {
		folders[st.folder(name)] = true
	}
	for _, folder := range s.Confirmed {
		folders[folder] = true
	}
	return folders
}
