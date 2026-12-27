package controlview

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The list of the moves the station keeps, running and over, the newest first.

func (m *View) openMoves() tea.Cmd {
	u := &moveUI{}
	m.showMove(u, movePageMoves)
	return m.readMoves()
}

// readMoves reads the list off the event loop.
func (m *View) readMoves() tea.Cmd {
	u, p := m.mv, m.mover()
	if p == nil || u.loading {
		return nil
	}
	u.loading = true
	gen, ctx := u.gen, m.Ctx()
	return func() tea.Msg {
		res, err := p.ControlMoveList(ctx)
		return m.Then(func() tea.Cmd {
			if !m.current(gen) {
				return nil
			}
			u.loading, u.err = false, err
			if err != nil {
				return nil
			}
			u.moves = res.Moves
			cmd := m.learnMoves(res.Moves)
			m.buildMoveList()
			return cmd
		})
	}
}

// latest is the newest the view knows of move.
func (m *View) latest(move control.ControlMove) control.ControlMove {
	if f := m.follows[move.ID]; f != nil {
		return f.move
	}
	return move
}

func moveCounts(move control.ControlMove) (moved, open int) {
	for _, s := range move.Stacks {
		switch s.Result {
		case control.MoveResultMoved:
			moved++
		case "":
			open++
		}
	}
	return moved, open
}

func (m *View) fillMoves(u *moveUI) error {
	if len(u.moves) == 0 {
		return nil
	}
	t := m.Text()
	l, err := m.moveList([]kittui.Column{{Title: textColMoveWay}, {Title: textColCtlState},
		{Title: textColMoveMoved, Right: true}, {Title: textColMoveStarted, Optional: true, Dimmed: true}}, false, textMoveNone)
	if err != nil {
		return err
	}
	u.list = l
	items := make([]kittui.ListItem, len(u.moves))
	for i, move := range u.moves {
		move = m.latest(move)
		moved, _ := moveCounts(move)
		items[i] = kittui.ListItem{ID: kittui.ItemID(move.ID), Cells: []string{kittui.Escape(move.Source) + " → " + kittui.Escape(move.Target),
			m.moveStateWord(move.State), t.Lookup(textMoveOf, moved, len(move.Stacks)), move.Started.In(m.Loc()).Format(lastRunLayout)}}
	}
	return l.SetItems(items)
}

func (m *View) movesHead(width int) []string {
	t, u := m.Text(), m.mv
	out := m.moveTitle(t.Lookup(textMovesTitle), width)
	switch {
	case u.err != nil:
		why, next := m.ctlFailure(u.err)
		out = m.say(out, detailMargin, kittui.StyleFail, why, width)
		return m.say(out, detailMargin, kittui.StyleWarn, t.Lookup(textCtlNextStep, next), width)
	case u.loading && len(u.moves) == 0:
		return m.say(out, detailMargin, kittui.StyleHint, t.Lookup(textMoveReading), width)
	case len(u.moves) == 0:
		return m.say(out, detailMargin, kittui.StyleText, t.Lookup(textMoveNone), width)
	}
	if m.drives() {
		out = append(m.say(out, detailMargin, kittui.StyleWarn, t.Lookup(textMoveOnlyWhileOpen), width), "")
	}
	return out
}

// openProgressOf shows the move of the row id of the list.
func (m *View) openProgressOf(id kittui.ItemID) tea.Cmd {
	u := m.mv
	for _, move := range u.moves {
		if move.ID == string(id) {
			move = m.latest(move)
			u.id, u.source, u.target, u.fromList = move.ID, move.Source, move.Target, true
			m.showMove(u, movePageProgress)
			return tea.Batch(m.learnMove(move), m.followNow(move.ID))
		}
	}
	return nil
}

// moveStateWord is the state of a move; an unknown one shows as it came.
func (m *View) moveStateWord(state string) string {
	return m.codeText(moveStateTexts, "state", state, kittui.Escape(state))
}

// moveReload reads the shown page of a move again.
func (m *View) moveReload() tea.Cmd {
	switch m.mv.page {
	case movePagePreview:
		m.mv.preview, m.mv.err = nil, nil
		return m.readPreview()
	case movePageProgress:
		return m.followNow(m.mv.id)
	case movePageMoves:
		return m.readMoves()
	case pageProfilePick:
		return m.readProfileRepo()
	case pageProfilePreview:
		if m.mv.prof.text == "" {
			return m.readProfile()
		}
		return m.askProfileHosts()
	}
	return nil
}
