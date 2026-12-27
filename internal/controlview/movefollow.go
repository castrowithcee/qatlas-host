package controlview

import (
	"errors"
	"reflect"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// A station without a host service moves only while somebody asks it to, so the view asks with growing pauses until
// the move is over, whatever page is shown. With the service it only reads while the progress is shown.

const (
	moveFirstPause = 2 * time.Second
	moveMaxPause   = time.Minute
)

// moveFollow is a move the view knows. pending says a question is timed or on its way and asking that it is on its way,
// so there is never a second; a timer of an earlier seq is stale.
type moveFollow struct {
	move            control.ControlMove
	pause           time.Duration
	pending, asking bool
	seq             int
	err             error
}

// wants says the view has to ask about f again.
func (m *View) wants(f *moveFollow) bool {
	return f.move.State != control.MoveOver &&
		(!f.move.Background || m.mv != nil && m.mv.page == movePageProgress && m.mv.id == f.move.ID)
}

// drives reports whether a move goes on only while this program runs.
func (m *View) drives() bool {
	for _, f := range m.follows {
		if f.move.State != control.MoveOver && !f.move.Background {
			return true
		}
	}
	return false
}

// learnMove keeps what the station said about a move and times the next question where one is wanted.
func (m *View) learnMove(move control.ControlMove) tea.Cmd {
	if m.follows == nil {
		m.follows = map[string]*moveFollow{}
	}
	f := m.follows[move.ID]
	if f == nil {
		f = &moveFollow{pause: moveFirstPause}
		m.follows[move.ID] = f
	}
	f.move, f.err = move, nil
	return m.follow(f)
}

func (m *View) follow(f *moveFollow) tea.Cmd {
	if f.pending || !m.wants(f) {
		return nil
	}
	f.pending = true
	id, seq := f.move.ID, f.seq
	return m.After(f.pause, func() tea.Cmd {
		if now := m.follows[id]; now == nil || now.seq != seq {
			return nil
		}
		return m.askMove(id)
	})
}

// followNow asks about the move id at once, unless a question is on its way or it is over.
func (m *View) followNow(id string) tea.Cmd {
	f := m.follows[id]
	if f == nil || f.asking || f.move.State == control.MoveOver || m.mover() == nil {
		return nil
	}
	f.seq++
	f.pending, f.pause = true, moveFirstPause
	return m.askMove(id)
}

// askMove goes on with the move, or only reads it where the host service does that.
func (m *View) askMove(id string) tea.Cmd {
	f, p := m.follows[id], m.mover()
	if f == nil || p == nil {
		return nil
	}
	if !m.wants(f) {
		f.pending = false
		return nil
	}
	f.asking = true
	ask, ctx := p.ControlMoveContinue, m.Ctx()
	if f.move.Background {
		ask = p.ControlMoveShow
	}
	return func() tea.Msg {
		res, err := ask(ctx, id)
		return m.Then(func() tea.Cmd { return m.moveAnswer(id, res, err) })
	}
}

func (m *View) moveAnswer(id string, res control.ControlMove, err error) tea.Cmd {
	f := m.follows[id]
	if f == nil {
		return nil
	}
	f.pending, f.asking, f.err = false, false, err
	var remote *control.Error
	if errors.As(err, &remote) && remote.Code == control.CodeNotFound {
		delete(m.follows, id)
		return nil
	}
	if err == nil && !reflect.DeepEqual(res, f.move) {
		f.move, f.pause = res, moveFirstPause
		m.buildMoveList()
	} else {
		f.pause = min(2*f.pause, moveMaxPause)
	}
	return m.follow(f)
}

// ResumeMoves goes on with the moves an own station left open, after it was opened.
func (m *View) ResumeMoves() tea.Cmd {
	p := m.mover()
	if p == nil {
		return nil
	}
	ctx := m.Ctx()
	return func() tea.Msg {
		res, err := p.ControlMoveList(ctx)
		return m.Then(func() tea.Cmd {
			if err != nil {
				return nil // the list of moves says why when it is opened
			}
			return m.learnMoves(res.Moves)
		})
	}
}

// learnMoves keeps the moves that are not over.
func (m *View) learnMoves(moves []control.ControlMove) tea.Cmd {
	var cmds []tea.Cmd
	for _, move := range moves {
		if move.State != control.MoveOver {
			cmds = append(cmds, m.learnMove(move))
		}
	}
	return tea.Batch(cmds...)
}
