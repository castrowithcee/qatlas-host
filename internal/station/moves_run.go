package station

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

// The waits between two rounds over the moves: short after something changed, then longer, since each look at a handover
// is a login on both hosts.
const (
	moveWaitMin = 2 * time.Second
	moveWaitMax = time.Minute
)

// moveLoop wakes RunMoves.
type moveLoop struct {
	once sync.Once
	wake chan struct{}
}

func (l *moveLoop) channel() chan struct{} {
	l.once.Do(func() { l.wake = make(chan struct{}, 1) })
	return l.wake
}

func (s *Station) wakeMoves() {
	select {
	case s.moves.channel() <- struct{}{}:
	default:
	}
}

// RunMoves goes on with every move that is not over until ctx ends, also with those of an earlier process. Without one it
// only waits for StartMove.
func (s *Station) RunMoves(ctx context.Context) {
	timer := s.MoveTimer
	if timer == nil {
		timer = time.After
	}
	for wait := moveWaitMin; ctx.Err() == nil; {
		open, changed := s.moveRound()
		if changed {
			wait = moveWaitMin
		}
		var next <-chan time.Time
		if open {
			next, wait = timer(wait), min(2*wait, moveWaitMax)
		}
		select {
		case <-ctx.Done():
		case <-next:
		case <-s.moves.channel():
			wait = moveWaitMin
		}
	}
}

// moveRound does the next step of every open move and reports whether there is one and whether anything changed.
func (s *Station) moveRound() (open, changed bool) {
	list, err := pairings.Moves(s.Hosts.Files)
	if err != nil {
		s.Hosts.Log.Warn("the moves of stacks cannot be read", "error", err.Error())
		return true, false
	}
	list = slices.DeleteFunc(list, pairings.Move.Over)
	if len(list) == 0 || !s.Hosts.AreaOn() {
		return len(list) > 0, false
	}
	var moved atomic.Bool
	var wg sync.WaitGroup
	for _, m := range list {
		wg.Go(func() {
			now, err := s.advance(m)
			if err != nil {
				s.Hosts.Log.Warn("move of stacks", "id", m.ID, "error", err.Error())
			} else if !reflect.DeepEqual(now, m) {
				moved.Store(true)
			}
		})
	}
	wg.Wait()
	return true, moved.Load()
}

// moveStep is one step of the stack st, the first of the move that is not over. st is a copy, which keep stores.
type moveStep struct {
	s     *Station
	move  pairings.Move
	index int
	st    pairings.MoveStack
	now   time.Time
}

// advance does the next step of the move m and returns it as it is kept then.
func (s *Station) advance(m pairings.Move) (pairings.Move, error) {
	i := slices.IndexFunc(m.Stacks, func(st pairings.MoveStack) bool { return st.Result == "" })
	if i < 0 {
		return m, nil
	}
	w := &moveStep{s: s, move: m, index: i, st: m.Stacks[i], now: s.Now().UTC()}
	w.do()
	return w.keep()
}

func (w *moveStep) do() {
	h, err := w.handover()
	switch {
	case err != nil:
		w.apart(err)
	case w.st.Handover == "":
		w.begin(h)
	case !w.st.Proposed && w.st.Reason == "":
		w.resume(h)
	default:
		w.lead(h)
	}
}

// moveHost finds the pairing with a side of a move. The key of the host decides, so another host that got its name is none.
func (s *Station) moveHost(side pairings.MoveHost) (pairings.Pairing, bool) {
	list, err := pairings.Open(s.Hosts.Files).List()
	if err != nil {
		return pairings.Pairing{}, false
	}
	list = slices.DeleteFunc(list, func(p pairings.Pairing) bool { return p.HostKeyFingerprint != side.HostKeyFingerprint })
	if i := slices.IndexFunc(list, func(p pairings.Pairing) bool { return stationquery.Name(p) == side.Name }); i >= 0 {
		return list[i], true
	}
	if len(list) == 0 {
		return pairings.Pairing{}, false
	}
	return list[0], true
}

// handover is the handover of the stack, or the one it will get.
func (w *moveStep) handover() (*handover, error) {
	a := control.ControlHandoverArgs{ID: w.st.Handover, SourceEngine: w.st.SourceEngine, TargetEngine: w.st.TargetEngine}
	for _, side := range []struct {
		of   pairings.MoveHost
		name *string
	}{{w.move.Source, &a.Source}, {w.move.Target, &a.Target}} {
		p, ok := w.s.moveHost(side.of)
		if !ok {
			return nil, control.NewError(control.CodeNotCoupled, "this host is not coupled to "+side.of.Name+" any more")
		}
		*side.name = stationquery.Name(p)
	}
	return w.s.handover(a, func(string) {})
}

// apart is a step without one of the hosts. A stack that should go back then never can.
func (w *moveStep) apart(err error) {
	code, _ := codeOf(err)
	if w.st.Handover != "" && w.st.Reason != "" && (code == control.CodeNotCoupled || code == control.CodeCoupledReadOnly) {
		w.finish(control.MoveResultDecide, control.MoveReasonNotCoupled, "")
		return
	}
	w.silent(err)
}

const (
	// moveDoubt is how long a refusal that may pass, such as during a restart of a service, holds a stack up.
	moveDoubt = 10 * time.Minute
	// moveSilence is how long a host may be silent once a handover began, longer than a handover lasts on it.
	moveSilence = 72 * time.Hour
	// maxOpenings bounds the questions for a new handover without a valid answer. Each may have left one on the target that
	// nobody uses, of which a host keeps only a few, and openingWait lies between two.
	maxOpenings = 3
	openingWait = time.Minute
)

// The kinds of pairings.MoveStack.Trouble.
const (
	troubleSilent  = "silent"
	troubleRefused = "refused"
	troubleBlocked = "blocked"
	troubleUnclear = "unclear"
)

// held notes that trouble of kind holds the stack up and reports whether it does for longer than limit.
func (w *moveStep) held(kind string, limit time.Duration) bool {
	if w.st.Trouble != kind {
		w.st.Trouble, w.st.Since = kind, w.now
	}
	return w.now.Sub(w.st.Since) >= limit
}

// silent leaves the stack where it is because of err, to try again. That is no failure, however long the host is away; but
// a handover cannot go on after its time.
func (w *moveStep) silent(err error) {
	if w.held(troubleSilent, moveSilence) && w.st.Handover != "" {
		w.finish(control.MoveResultDecide, control.MoveReasonNoAnswer, "")
		return
	}
	w.st.Code, w.st.Message = codeOf(err)
}

func (w *moveStep) clear() {
	w.st.Code, w.st.Message, w.st.Trouble, w.st.Since, w.st.Tries = "", "", "", time.Time{}, 0
}

func (w *moveStep) finish(result, reason, on string) { finish(&w.st, result, reason, on) }

func finish(st *pairings.MoveStack, result, reason, on string) {
	if st.Reason != reason {
		st.ReasonCode = ""
	}
	st.Step, st.On, st.Result, st.Reason, st.ReasonOn = control.MoveStepOver, "", result, reason, on
	st.Code, st.Message, st.Trouble, st.Since, st.Tries = "", "", "", time.Time{}, 0
}

// errTaken is a stack that another process, or the end of the move, took over meanwhile.
var errTaken = errors.New("the stack is no longer this step's")

// keep stores what the step came to, unless the stack is over or got another handover meanwhile.
func (w *moveStep) keep() (pairings.Move, error) {
	if reflect.DeepEqual(w.st, w.move.Stacks[w.index]) {
		return w.move, nil
	}
	w.st.Changed = w.now
	m, err := pairings.ChangeMove(w.s.Hosts.Files, w.move.ID, func(m *pairings.Move) error {
		cur := &m.Stacks[w.index]
		if cur.Result != "" || cur.Handover != w.st.Handover {
			return pairings.ErrUnchanged
		}
		if w.st.Reason == "" && w.st.Result == "" { // somebody cancelled the move
			w.st.Reason, w.st.ReasonOn, w.st.ReasonCode = cur.Reason, cur.ReasonOn, cur.ReasonCode
		}
		w.st.Proposed, w.st.Returning = w.st.Proposed || cur.Proposed, w.st.Returning || cur.Returning
		*cur = w.st
		return nil
	})
	if err != nil {
		return w.move, w.s.moveError(err)
	}
	if w.st.Result != "" {
		w.s.Hosts.Log.Info("move of stacks", "id", m.ID, "stack", w.st.Stack, "result", w.st.Result, "reason", w.st.Reason)
	}
	return m, nil
}
