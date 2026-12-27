package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// HeldStack is one stack held back. Blocked is why no run would start for it when it is let in, a kind of a
// finding, and empty when one would.
type HeldStack struct {
	Name, Folder, Blocked string
}

// HeldList are all stacks held back, by name. Digest stands for exactly this list, see Admit.
type HeldList struct {
	Held   Held
	Stacks []HeldStack
	Digest string
}

// Starts counts the stacks a run would start for.
func (l HeldList) Starts() int {
	n := 0
	for _, st := range l.Stacks {
		if st.Blocked == "" {
			n++
		}
	}
	return n
}

// HeldStacks lists the stacks held back as the working copy has them now, nil when none is.
func (e *Engine) HeldStacks(ctx context.Context) (*HeldList, error) {
	if s, err := e.snapshot(); err != nil || s.Held == nil {
		return nil, err
	}
	b, err := e.cfg.Source()
	if err != nil {
		return nil, err
	}
	if err := e.lockCommand(ctx); err != nil {
		return nil, err
	}
	defer e.lock.Unlock()
	l, _, err := e.heldNow(ctx, b)
	return l, err
}

// heldNow reads the stacks held back from the working copy. The caller holds the working-copy lock.
func (e *Engine) heldNow(ctx context.Context, b Binding) (*HeldList, []stacks.Stack, error) {
	list, err := e.LoadStacks(b.Dir)
	if err != nil {
		return nil, nil, fmt.Errorf("read stacks: %w", err)
	}
	changes, err := b.Copy.Status(ctx)
	if err != nil {
		return nil, nil, err
	}
	s, err := e.snapshot()
	if err != nil {
		return nil, nil, err
	}
	fresh, _ := newStacks(s, list)
	if s.Held == nil || len(fresh) == 0 {
		return nil, nil, nil
	}
	local, blocked := classify(changes, list), b.blockedNames()
	l := &HeldList{Held: *s.Held}
	l.Held.Count, l.Held.Names = len(fresh), heldNames(fresh)
	sum := sha256.New()
	for _, st := range fresh {
		h := HeldStack{Name: st.Name, Folder: st.Folder}
		_, taken := blocked[st.Name]
		switch {
		case taken:
			h.Blocked = FindingNameCollision
		case len(local[st.Folder]) > 0:
			h.Blocked = FindingLocalChanges
		case st.Err != nil:
			h.Blocked = FindingUnreadable
		}
		l.Stacks = append(l.Stacks, h)
		// Hash.Write never fails; the zero byte is in no name.
		_, _ = fmt.Fprintf(sum, "%s\x00%s\x00", st.Name, st.Folder)
	}
	l.Digest = hex.EncodeToString(sum.Sum(nil))
	return l, fresh, nil
}

// Admit names the stacks to let in: Names, or all of them when it is empty, which then must be those Digest stands for.
type Admit struct {
	Names  []string
	Digest string
}

// Admitted is what an Admit let in: the stacks, how many of them a run starts for, and how many stay held back.
type Admitted struct {
	Names        []string
	Starts, Left int
}

// choose splits fresh, the stacks of the list, into those a lets in and those that stay held back.
func (l *HeldList) choose(a Admit, fresh []stacks.Stack) (in, left []stacks.Stack, res Admitted, err error) {
	if l == nil {
		return nil, nil, res, ErrNotHeld
	}
	if len(a.Names) == 0 && a.Digest != l.Digest {
		return nil, nil, res, ErrHeldChanged
	}
	found := map[string]bool{}
	for i, st := range fresh {
		found[st.Name] = true
		if errors.Is(st.Err, stacks.ErrNotRead) || (len(a.Names) > 0 && !slices.Contains(a.Names, st.Name)) {
			left = append(left, st)
			continue
		}
		in, res.Names = append(in, st), append(res.Names, st.Name)
		if l.Stacks[i].Blocked == "" {
			res.Starts++
		}
	}
	for _, n := range a.Names {
		if !found[n] {
			return nil, nil, Admitted{}, ErrNotHeld
		}
	}
	res.Left = len(left)
	return in, left, res, nil
}

// Admit lets stacks held back in once, past the limits, and wakes the poll, which starts them. They are known from
// then on, also after a restart. A stack that was not read stays held back.
func (e *Engine) Admit(ctx context.Context, a Admit) (Admitted, error) {
	b, err := e.cfg.Source()
	if err != nil {
		return Admitted{}, err
	}
	if err := e.lockCommand(ctx); err != nil {
		return Admitted{}, err
	}
	defer e.lock.Unlock()
	l, fresh, err := e.heldNow(ctx, b)
	if err != nil {
		return Admitted{}, err
	}
	in, left, res, err := l.choose(a, fresh)
	if err != nil {
		return Admitted{}, err
	}
	defer e.cfg.Admission.lock()()
	err = e.update(func(s State) (State, error) {
		s = normalize(s)
		h := s.Held.clone()
		for _, st := range in {
			if s.confirm(st) && h != nil {
				h.Admitted++
			}
		}
		if len(left) == 0 {
			h = nil
		} else if h != nil {
			h.Count, h.Names = len(left), heldNames(left)
		}
		s.Held = h
		return s, nil
	})
	if err != nil {
		return Admitted{}, err
	}
	e.cfg.Logger.Info("stacks held back were let in", "stacks", len(in), "left", len(left))
	e.Wake()
	return res, nil
}

// Forecast says what the polls would do with the stacks held back if the limits were l: how many of them a run
// starts for and how many stay held back. known is the number of stacks the service knows. lists has one entry per
// source, in the order the sources were bound.
func (l Limits) Forecast(known int, lists []HeldList) (starts, held int) {
	waiting := slices.Clone(lists)
	atOnce := 0
	for _, h := range waiting {
		atOnce += h.Held.atOnce()
	}
	// Letting one source in takes its stacks off those new at once, which can let in another one at its next poll.
	for again := true; again; {
		again = false
		waiting = slices.DeleteFunc(waiting, func(h HeldList) bool {
			if len(l.Reached(known, h.Held.Count, atOnce)) > 0 {
				return false
			}
			known, atOnce, starts = known+h.Held.Count, atOnce-h.Held.atOnce(), starts+h.Starts()
			again = true
			return true
		})
	}
	for _, h := range waiting {
		held += h.Held.Count
	}
	return starts, held
}
