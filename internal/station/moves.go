package station

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/hostwatch"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
)

// StartMove keeps a move of the stacks of a, after the checks of PreviewMove: the selection and whether both hosts can take
// part. No host is told of it yet; RunMoves or ContinueMove begin.
func (s *Station) StartMove(a control.ControlMovePreviewArgs, named func(id string)) (control.ControlMove, error) {
	none := control.ControlMove{}
	stacks, err := moveStacks(a.Stacks)
	if err != nil {
		return none, err
	}
	source, target, err := s.moveSides(a, named)
	if err != nil {
		return none, err
	}
	var from, to []control.StationMovePreviewArgs
	for _, v := range stacks {
		from = append(from, control.StationMovePreviewArgs{Engine: v.SourceEngine})
		to = append(to, control.StationMovePreviewArgs{Engine: v.TargetEngine})
	}
	for _, side := range []struct {
		host  *moveSide
		calls []control.StationMovePreviewArgs
	}{{source, from}, {target, to}} {
		slices.SortFunc(side.calls, func(a, b control.StationMovePreviewArgs) int { return cmp.Compare(a.Engine, b.Engine) })
		side.host.ask(s, slices.Compact(side.calls), false)
		if err := side.host.refusal(); err != nil {
			return none, err
		}
	}
	now := s.Now().UTC()
	m := pairings.Move{ID: newMoveID(), Started: now, Source: moveHostOf(source), Target: moveHostOf(target)}
	for _, v := range stacks {
		m.Stacks = append(m.Stacks, pairings.MoveStack{ControlMoveProgress: control.ControlMoveProgress{ControlMoveStack: v.ControlMoveStack, Step: control.MoveStepWaiting, Changed: now}})
	}
	if err := pairings.AddMove(s.Hosts.Files, m, func(have []pairings.Move) error { return freeOf(m, have) }); err != nil {
		return none, s.moveError(err)
	}
	s.Hosts.Log.Info("move of stacks", "id", m.ID, "step", "start")
	s.wakeMoves()
	return s.moveView(m), nil
}

func newMoveID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "mv-" + hex.EncodeToString(b)
}

func moveHostOf(m *moveSide) pairings.MoveHost {
	return pairings.MoveHost{Name: m.host.Host, HostKeyFingerprint: m.p.HostKeyFingerprint}
}

// refusal says why the host cannot take part, nil when it can.
func (m *moveSide) refusal() error {
	switch m.host.Reason {
	case "":
		return nil
	case control.MoveHostReadOnly:
		return control.NewError(control.CodeCoupledReadOnly, m.host.Host+" gave this host the role read, which may not send proposals")
	case control.MoveHostTooOld:
		return control.NewError(control.CodeCoupledUnsupported, m.host.Host+" runs "+cmp.Or(m.host.Version, "an earlier release")+" and needs qhost "+m.host.NeedsVersion+" or newer to take part in a move")
	}
	return hostwatch.HandoverError(m.p, m.err, "the question")
}

// freeOf refuses m when a stack of it is part of a move that is not over: it would get a second handover.
func freeOf(m pairings.Move, have []pairings.Move) error {
	for _, o := range have {
		if o.Source.HostKeyFingerprint != m.Source.HostKeyFingerprint {
			continue
		}
		for _, st := range m.Stacks {
			if slices.ContainsFunc(o.Stacks, func(other pairings.MoveStack) bool {
				return other.Result == "" && other.Stack == st.Stack && other.SourceEngine == st.SourceEngine
			}) {
				return control.NewError(control.CodeInvalid, "the stack "+st.Stack+" is part of the move "+o.ID+", which is not over")
			}
		}
	}
	return nil
}

// moveError is err of the kept moves as a caller may see it.
func (s *Station) moveError(err error) error {
	var known *control.Error
	switch {
	case errors.As(err, &known):
		return known
	case errors.Is(err, pairings.ErrNoMove):
		return control.NewError(control.CodeNotFound, "this control station knows no move with this id")
	case errors.Is(err, pairings.ErrMovesFull):
		return control.NewError(control.CodeInvalid, "too many moves are not over yet; let one end or cancel it")
	}
	return s.Internal("the moves of stacks cannot be read or kept", err)
}

func checkMoveID(id string) error {
	if !control.ValidMoveID(id) {
		return control.NewError(control.CodeInvalid, "this is not the id of a move: it starts with mv-")
	}
	return nil
}

// Moves lists the moves, the newest first.
func (s *Station) Moves() (control.ControlMoveList, error) {
	out := control.ControlMoveList{Moves: []control.ControlMove{}}
	list, err := pairings.Moves(s.Hosts.Files)
	if err != nil {
		return out, s.moveError(err)
	}
	for _, m := range slices.Backward(list) {
		out.Moves = append(out.Moves, s.moveView(m))
	}
	return out, nil
}

// ShowMove tells how a move stands and asks no host.
func (s *Station) ShowMove(a control.ControlMoveArgs) (control.ControlMove, error) {
	m, err := s.move(a.ID)
	if err != nil {
		return control.ControlMove{}, err
	}
	return s.moveView(m), nil
}

func (s *Station) move(id string) (pairings.Move, error) {
	if err := checkMoveID(id); err != nil {
		return pairings.Move{}, err
	}
	list, err := pairings.Moves(s.Hosts.Files)
	if err != nil {
		return pairings.Move{}, s.moveError(err)
	}
	i := slices.IndexFunc(list, func(m pairings.Move) bool { return m.ID == id })
	if i < 0 {
		return pairings.Move{}, s.moveError(pairings.ErrNoMove)
	}
	return list[i], nil
}

// ContinueMove does the next step of a move and answers how it stands then. Whoever has no service calls it until the move
// is over, with waits in between; it may be called from several places at once. With a service, which goes on by itself, it
// only makes that look at once.
func (s *Station) ContinueMove(a control.ControlMoveArgs, named func(id string)) (control.ControlMove, error) {
	m, err := s.move(a.ID)
	if err == nil {
		err = s.Hosts.Allowed()
	}
	if err != nil {
		return control.ControlMove{}, err
	}
	return s.stepped(m, named)
}

// CancelMove begins no other stack of the move and takes the one back whose turn it is. When the target imports it or has
// it, it is led to its end instead.
func (s *Station) CancelMove(a control.ControlMoveArgs, named func(id string)) (control.ControlMove, error) {
	if err := cmp.Or(checkMoveID(a.ID), s.Hosts.Allowed()); err != nil {
		return control.ControlMove{}, err
	}
	now := s.Now().UTC()
	m, err := pairings.ChangeMove(s.Hosts.Files, a.ID, func(m *pairings.Move) error {
		if m.Over() || m.Cancelled {
			return pairings.ErrUnchanged
		}
		m.Cancelled = true
		for i := range m.Stacks {
			switch st := &m.Stacks[i]; {
			case st.Result != "":
			case st.Handover == "":
				finish(st, control.MoveResultNotBegun, control.MoveReasonCancelled, "")
				st.Changed = now
			case st.Reason == "":
				st.Reason = control.MoveReasonCancelled
			}
		}
		return nil
	})
	if err != nil {
		return control.ControlMove{}, s.moveError(err)
	}
	s.Hosts.Log.Info("move of stacks", "id", m.ID, "step", "cancel")
	return s.stepped(m, named)
}

// stepped does the next step of m, or leaves it to the service.
func (s *Station) stepped(m pairings.Move, named func(id string)) (control.ControlMove, error) {
	if p, ok := s.moveHost(m.Source); ok && control.ValidStationID(p.ID) {
		named(p.ID)
	}
	if s.Background {
		s.wakeMoves()
		return s.moveView(m), nil
	}
	m, err := s.advance(m)
	return s.moveView(m), err
}

// moveView is m as an answer.
func (s *Station) moveView(m pairings.Move) control.ControlMove {
	out := control.ControlMove{ID: m.ID, State: control.MoveRunning, Source: m.Source.Name, Target: m.Target.Name, Started: m.Started, Background: s.Background,
		Stacks: []control.ControlMoveProgress{}}
	switch {
	case m.Over():
		out.State = control.MoveOver
	case m.Cancelled:
		out.State = control.MoveCancelling
	}
	for _, st := range m.Stacks {
		p := st.ControlMoveProgress
		p.Todo = moveTodo(p, m.Target.Name)
		if p.Step == control.MoveStepTransfer {
			p.Received, p.Broken = s.transfers.progress(p.Handover)
		}
		out.Stacks = append(out.Stacks, p)
	}
	return out
}

// progress tells how far the transfer of the handover id is, zero when none runs in this process.
func (t *transfers) progress(id string) (received int64, broken bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for key, r := range t.all {
		if strings.HasPrefix(key, id+"|") && !r.ended() {
			now := r.stand()
			return now.Received, now.Waiting
		}
	}
	return 0, false
}

// maxTodoPorts bounds the ports kept of a stack for its todo.
const maxTodoPorts = 10

// moveTodo is what a person still has to do outside of qhost for p, nothing unless the stack moved.
func moveTodo(p control.ControlMoveProgress, target string) []control.MoveTodo {
	if p.Result != control.MoveResultMoved {
		return nil
	}
	out := []control.MoveTodo{{Code: control.MoveTodoDNS, Values: []string{target}}}
	var ports []string
	for _, port := range p.Ports {
		name := fmt.Sprintf("%s/%d", port.Protocol, port.From)
		if port.To != port.From {
			name += fmt.Sprintf("-%d", port.To)
		}
		ports = append(ports, name)
	}
	if len(ports) > 0 {
		out = append(out, control.MoveTodo{Code: control.MoveTodoPorts, Values: ports})
	}
	if p.Kept && p.SourceEngine != control.EngineSystem {
		out = append(out, control.MoveTodo{Code: control.MoveTodoOldCopy, Values: []string{p.SourceEngine}})
	}
	return out
}
