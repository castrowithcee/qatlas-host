package controlview

import (
	"context"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// Moving several stacks from one coupled host to another lays its pages over the view of the host or the list of the
// hosts: the stacks to tick, the target, the comparison before the start, the progress and the list of moves.

// Mover asks the control station about moves of stacks. A Source may implement it; the view offers moves only then.
type Mover interface {
	ControlMovePreview(ctx context.Context, args control.ControlMovePreviewArgs) (control.ControlMovePreview, error)
	ControlMoveStart(ctx context.Context, args control.ControlMovePreviewArgs) (control.ControlMove, error)
	ControlMoveList(ctx context.Context) (control.ControlMoveList, error)
	ControlMoveShow(ctx context.Context, id string) (control.ControlMove, error)
	ControlMoveContinue(ctx context.Context, id string) (control.ControlMove, error)
	ControlMoveCancel(ctx context.Context, id string) (control.ControlMove, error)
}

type movePage int

const (
	movePageSelect movePage = iota + 1
	movePageTarget
	movePagePreview
	movePageProgress
	movePageMoves
	pageProfileHosts
	pageProfilePick
	pageProfilePreview
	pageProfileResult
)

// moveUI is the shown page of a move, or of the profile prof. gen changes with every page, so an answer that comes late is dropped.
type moveUI struct {
	page   movePage
	gen    int
	source string
	target string
	list   *kittui.List
	stacks map[kittui.ItemID]control.StationStack
	hosts  map[kittui.ItemID]control.HostEntry
	ticked []control.ControlMoveStack
	// moves is what the list of moves read, id the move of the progress and fromList whether esc goes back to it.
	moves    []control.ControlMove
	id       string
	fromList bool
	preview  *control.ControlMovePreview
	err      error
	loading  bool
	// starting is set from the answer yes until the station answered.
	starting bool
	prof     *profileSend
	scroll   *kittui.ScrollArea
}

// text reports whether the page is a text that scrolls, not a list.
func (u *moveUI) text() bool {
	return u.page == movePagePreview || u.page == movePageProgress || u.page == pageProfilePreview || u.page == pageProfileResult
}

func (m *View) mover() Mover {
	p, _ := m.Source().(Mover)
	return p
}

// showMove puts page over what is shown and gives it a new gen.
func (m *View) showMove(u *moveUI, page movePage) {
	m.moveGen++
	u.page, u.gen, u.scroll, u.err, u.loading, u.list = page, m.moveGen, nil, nil, false, nil
	m.mv = u
}

// current says u is still the page of gen.
func (m *View) current(gen int) bool { return m.mv != nil && m.mv.gen == gen }

// HelpState is the state of the area for the help while a page of a move covers it.
func (m *View) HelpState() string {
	if m.mv == nil {
		return ""
	}
	return map[movePage]string{movePageSelect: "moveselect", movePageTarget: "movetarget", movePagePreview: "movepreview",
		movePageProgress: "moveprogress", movePageMoves: "moves", pageProfileHosts: "profilehosts", pageProfilePick: "profilepick",
		pageProfilePreview: "profilepreview", pageProfileResult: "profileresult"}[m.mv.page]
}

// StepBack leaves the page on top: a page of a move for the one before it, else the view of a host. It reports
// whether there was one.
func (m *View) StepBack() bool {
	u := m.mv
	switch {
	case u == nil && !m.open:
		return false
	case u == nil:
		m.Close()
		return true
	}
	switch u.page {
	case movePageTarget:
		m.showSelect(u)
	case movePagePreview:
		m.showTarget(u)
	case pageProfilePick:
		m.showProfileHosts(u)
	case pageProfilePreview:
		m.showProfilePick(u)
	case movePageProgress:
		if u.fromList {
			m.showMove(u, movePageMoves)
			m.buildMoveList()
			return true
		}
		m.mv = nil
	default:
		m.mv = nil
	}
	return true
}

// moveAction runs a key of the moves; handled is false for one that is for the list of a page or not about moves.
func (m *View) moveAction(id kittui.ActionID) (cmd tea.Cmd, handled bool) {
	switch {
	case m.mv.profilePages():
		return m.profileAction(id)
	case m.mv == nil && id == ActCtlMove && m.open:
		return m.openMoveSelect(), true
	case (m.mv == nil || m.mv.page != movePageMoves) && id == ActCtlMoves && m.mover() != nil:
		return m.openMoves(), true
	case m.mv == nil:
		return nil, false
	case m.mv.page == movePagePreview && id == actEnter:
		return m.askMoveStart(), true
	case m.mv.page == movePageProgress && id == ActCtlMoveCancel:
		return m.askMoveCancel(), true
	}
	return nil, false
}

// openListed opens the entry of the list of a page, as enter or a double click does.
func (m *View) openListed(id kittui.ItemID) tea.Cmd {
	switch {
	case id == "":
		return nil
	case m.mv.page == movePageSelect:
		return m.chooseTarget()
	case m.mv.page == movePageTarget:
		return m.openPreview(id)
	case m.mv.page == pageProfileHosts:
		return m.chooseProfile()
	case m.mv.page == pageProfilePick:
		return m.openPicked(id)
	}
	return m.openProgressOf(id)
}

// moveUpdate gives a key to the list of a page. The page of the stacks goes on with enter wherever the cursor is.
func (m *View) moveUpdate(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if m.mv.list == nil {
		return nil, false
	}
	// On a row that ticks several hosts the list itself does nothing on enter.
	if m.keys.Is(msg, actEnter, m.Input()) {
		if cmd, handled := m.profileAction(actEnter); handled {
			return cmd, true
		}
	}
	open, handled := m.mv.list.Update(msg)
	m.keepProfileTicks()
	return m.openListed(open), handled
}

func (m *View) moveClick(res kittui.MouseResult) tea.Cmd {
	if m.mv.list == nil {
		return nil
	}
	open, _ := m.mv.list.Click(res)
	m.keepProfileTicks()
	return m.openListed(open)
}

// buildMoveList makes the list of the shown page again, with the text in force and the ticks kept.
func (m *View) buildMoveList() {
	u := m.mv
	if u == nil || u.text() {
		return
	}
	was := u.list
	var ticked []kittui.ItemID
	if was != nil {
		ticked = was.Ticked()
	}
	var err error
	switch u.page {
	case movePageSelect:
		err = m.fillSelect(u)
	case movePageTarget:
		err = m.fillTargets(u)
	case pageProfileHosts:
		err = m.fillProfileHosts(u)
	case pageProfilePick:
		err = m.fillProfiles(u)
	default:
		err = m.fillMoves(u)
	}
	if err != nil {
		m.Fail(err)
		return
	}
	if was != nil {
		tuiparts.Remember(was).Restore(u.list)
		// A stack or a host that is gone takes no tick.
		for _, id := range ticked {
			_, stack := u.stacks[id]
			_, host := u.hosts[id]
			if stack && u.page == movePageSelect || host && u.page == pageProfileHosts {
				_ = u.list.SetTicked(append(u.list.Ticked(), id))
			}
		}
		m.keepProfileTicks()
	}
}

// moveList is a list of a page of a move in the look of the list of the hosts.
func (m *View) moveList(columns []kittui.Column, ticks bool, empty kittui.TextID) (*kittui.List, error) {
	keys := tuiparts.ListKeys()
	keys.Toggle = tuiparts.ActToggle
	l, err := kittui.NewList(kittui.ListSpec{Menu: true, Columns: columns, Keys: keys, Search: kittui.SearchByKey, Empty: empty, Ticks: ticks},
		m.keys, m.Text())
	if err == nil {
		l.SetFocused(true)
	}
	return l, err
}

// moveHints are the buttons of the shown page.
func (m *View) moveHints() []kittui.Hint {
	u := m.mv
	switch u.page {
	case movePageSelect:
		return []kittui.Hint{{Action: actEnter, Label: textKeyMoveNext, Priority: 1},
			{Action: tuiparts.ActToggle, Label: textKeyMoveTick, Priority: 1}}
	case movePageTarget:
		return []kittui.Hint{{Action: actEnter, Label: textKeyMoveChoose, Priority: 1}}
	case movePagePreview:
		if m.canStart() {
			return []kittui.Hint{{Action: actEnter, Label: textKeyMoveStart, Priority: 1}}
		}
	case movePageProgress:
		if f := m.follows[u.id]; f != nil && f.move.State == control.MoveRunning {
			return []kittui.Hint{{Action: ActCtlMoveCancel, Label: textKeyMoveCancel, Priority: 2}}
		}
	case pageProfileHosts, pageProfilePick, pageProfilePreview, pageProfileResult:
		return m.profilePageHints()
	default:
		if len(u.moves) > 0 {
			return []kittui.Hint{{Action: actEnter, Label: textKeyMoveDetails, Priority: 1}}
		}
	}
	return nil
}

// moveFooter is the key line of the shown page.
func (m *View) moveFooter(common []kittui.Hint) []kittui.Hint {
	back := kittui.Hint{Action: actBack, Label: kittui.TextKeyBack, Priority: 1}
	if m.mv.text() {
		return append(append([]kittui.Hint{back}, common...), tuiparts.ScrollHints()...)
	}
	if m.mv.list != nil && m.mv.list.Searching() {
		return []kittui.Hint{{Action: actEnter, Label: tuiparts.TextFilterKeep}, {Action: actBack, Label: tuiparts.TextFilterClear}}
	}
	return append([]kittui.Hint{{Action: kittui.ActionSearch, Label: kittui.TextKeySearch, Priority: 1}, back}, common...)
}

// drawMove draws the shown page: a list below its head, or a scrolled text.
func (m *View) drawMove(width, height int) string {
	return m.CardsOver(m.mv.list, m.moveCards(), width, height, func(height int) string { return m.drawMovePage(width, height) })
}

// drawMovePage draws the page of the move shown.
func (m *View) drawMovePage(width, height int) string {
	u := m.mv
	switch u.page {
	case movePagePreview:
		return m.drawText(m.previewLines, width, height)
	case movePageProgress:
		return m.drawText(m.progressLines, width, height)
	case pageProfilePreview:
		return m.drawText(m.profilePreviewLines, width, height)
	case pageProfileResult:
		return m.drawText(m.profileResultLines, width, height)
	}
	head := m.moveHead(width)
	if u.list == nil {
		return joinLines(head, height)
	}
	rows := max(height-len(head), 1)
	return joinLines(append(head, m.ListView(u.list, width, rows, len(head))), height)
}

// The keys of the moves: the move of the stacks of the open host, the list of moves and the cancel of one.
const (
	ActCtlMove       kittui.ActionID = "ctlmove"
	ActCtlMoves      kittui.ActionID = "ctlmoves"
	ActCtlMoveCancel kittui.ActionID = "ctlmovecancel"
)
