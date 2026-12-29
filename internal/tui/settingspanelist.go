package tui

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// paneRead is a read for a section of the settings; an answer of an earlier one is dropped.
type paneRead struct {
	part
	gen int
}

// paneReadMsg carries the answer of a read; take puts it into the model.
type paneReadMsg struct {
	of   *paneRead
	gen  int
	take func()
	err  error
}

func (msg paneReadMsg) applyTo(*Model) {
	if msg.gen != msg.of.gen {
		return
	}
	msg.of.part = part{err: msg.err, loaded: msg.err == nil}
	if msg.err == nil {
		msg.take()
	}
}

// start runs read off the event loop, without force only where nothing was read yet.
func (p *paneRead) start(force bool, read func() (take func(), err error)) tea.Cmd {
	if !force && (p.loading || p.loaded || p.err != nil) {
		return nil
	}
	p.gen++
	p.loading = true
	gen := p.gen
	return func() tea.Msg {
		take, err := read()
		return paneReadMsg{of: p, gen: gen, take: take, err: err}
	}
}

// paneList is a section of the settings that manages a list: its actions as buttons, what asks the person to act as cards,
// calm lines and the list. The search of the settings has the search key, so the list has none of its own.
type paneList struct {
	m    *Model
	list func() *kittui.List
	of   *paneRead
	read func(force bool) tea.Cmd
	// actions are those that act now and run runs one; opens says that enter opens the marked entry with open.
	actions func() []kittui.Hint
	run     func(kittui.ActionID) (tea.Cmd, bool)
	open    func(kittui.ItemID)
	opens   bool
	cards   func() []tuiparts.Card
	lines   func(width int) []string

	drawn   tuiparts.Cards
	marks   tuiparts.FoldMarks
	focused bool
}

// paneLists are the sections with a list. They last as long as the model, whatever builds the window anew.
func (m *Model) paneLists() map[kittui.SectionID]*paneList {
	s := m.set
	if s.pane.lists == nil {
		s.pane.lists = map[kittui.SectionID]*paneList{
			sectionChannels: {m: m, list: func() *kittui.List { return s.hostChannels.List }, of: &s.host, read: m.readHostChannels,
				actions: func() []kittui.Hint { return append(m.notifyButtons(true), m.vaultHints()...) },
				run: func(id kittui.ActionID) (tea.Cmd, bool) {
					if id == actVault {
						return m.hostVaultAction(), true
					}
					return m.notifyAction(id)
				},
				open: func(kittui.ItemID) {}, cards: m.vaultCards, lines: m.vaultLines},
			sectionStorage: {m: m, list: func() *kittui.List { return s.storeList }, of: &s.storage, read: m.readStorage,
				actions: m.storageHints, run: m.storageAction, open: m.openStore, opens: true, cards: m.storageCards,
				lines: func(int) []string { return nil }},
		}
	}
	return s.pane.lists
}

// readShownList reads what the section on screen lists, the first time it shows since the settings opened.
func (m *Model) readShownList() tea.Cmd {
	if !m.set.pane.open {
		return nil
	}
	if l := m.paneLists()[m.set.pane.view.Section()]; l != nil {
		return l.read(false)
	}
	return nil
}

func (p *paneList) keys() *kittui.Keymap { return p.m.keys.Page(onSettings) }

func (p *paneList) readable() bool { return p.of.loaded && p.of.err == nil }

// SetFocused implements the optional method of kittui.SettingsPart.
func (p *paneList) SetFocused(on bool) {
	if p.focused = on; !on {
		p.marks.Mark("")
	}
}

// Input implements the optional method of kittui.SettingsPart.
func (p *paneList) Input() kittui.InputFocus { return kittui.InputNavigation }

// Update implements kittui.SettingsPart.
func (p *paneList) Update(msg tea.KeyPressMsg) (kittui.ActionID, bool) {
	id, _ := p.keys().Match(msg, kittui.InputNavigation)
	return p.Act(id)
}

// Act implements the optional method of kittui.SettingsPart.
func (p *paneList) Act(id kittui.ActionID) (kittui.ActionID, bool) {
	switch {
	case id == "":
		return "", false
	case p.do(id):
		return "", true
	case p.marks.Current(nil) >= 0 && (id == actEnter || id == actUp || id == actDown):
		return "", p.actCard(id)
	case !p.readable():
		return "", id == actUp && p.marks.Last()
	case id == actLeft || id == actPageUp || id == actPageDown:
		return "", false // they lead to the sections, as from the fields of another one
	}
	p.marks.Mark("")
	open, handled := p.list().Act(id)
	if open != "" {
		p.open(open)
	}
	// Up above the first row leads to the cards first.
	return "", handled || id == actUp && p.marks.Last()
}

// actCard is Act while a card has the mark: enter folds it, up and down lead on.
func (p *paneList) actCard(id kittui.ActionID) bool {
	if id == actEnter {
		p.marks.Toggle(nil)
		return true
	}
	if p.marks.Move(id, nil) {
		return true
	}
	p.marks.Mark("")
	return id == actDown
}

// do runs an action of the section that acts now.
func (p *paneList) do(id kittui.ActionID) bool {
	var cmd tea.Cmd
	if id == actReload {
		cmd = p.read(true)
	} else {
		if !slices.ContainsFunc(p.actions(), func(h kittui.Hint) bool { return h.Action == id }) {
			return false
		}
		cmd, _ = p.run(id)
	}
	p.m.set.pane.cmds = append(p.m.set.pane.cmds, cmd)
	return true
}

// Click implements kittui.SettingsPart.
func (p *paneList) Click(r kittui.MouseResult) (kittui.ActionID, bool) {
	switch {
	case p.marks.Click(r):
	case r.Item == "" && r.Action != "":
		return p.Act(r.Action)
	case p.do(p.drawn.Click(r)):
	case p.readable():
		p.marks.Mark("")
		if open, _ := p.list().Click(r); open != "" {
			p.open(open)
		}
	}
	return "", true
}

// Wheel implements kittui.SettingsPart.
func (p *paneList) Wheel(steps int) {
	if p.readable() {
		p.list().Wheel(steps)
	}
}

// Hints implements kittui.SettingsPart.
func (p *paneList) Hints() []kittui.Hint {
	var hints []kittui.Hint
	_, entry := p.list().Selected()
	switch {
	case p.marks.Current(nil) >= 0:
		hints = append(hints, kittui.Hint{Action: actEnter, Label: kittui.TextSectionsFold})
	case p.opens && p.readable() && entry:
		hints = append(hints, kittui.Hint{Action: actEnter, Label: textKeyDetails})
	}
	return append(append(hints, p.actions()...), kittui.Hint{Action: actReload, Label: kittui.TextKeyReload},
		kittui.Hint{Action: actUp, Label: kittui.TextKeyUp, Kind: kittui.HintNavigation},
		kittui.Hint{Action: actDown, Label: kittui.TextKeyDown, Kind: kittui.HintNavigation})
}

// View implements kittui.SettingsPart.
func (p *paneList) View(styles kittui.Styles, width, height int) (string, []kittui.Target) {
	lines, targets := p.buttons(styles, width)
	place := func(block []string, ts []kittui.Target) {
		targets = append(targets, kittui.OffsetTargets(ts, 0, len(lines))...)
		lines = append(lines, block...)
	}
	cards := append(p.m.readCards("settings.read", p.of.part, textCardSetRead), p.cards()...)
	calm := p.lines(width)
	p.marks.Reset(0)
	look := tuiparts.CardLook{Styles: styles, Keys: p.keys(), Text: p.m.text, Width: width, Focused: p.focused}
	place(p.drawn.Above(look, &p.marks, cards, max(height-len(lines)-minListRows, 0), len(calm)), p.marks.Targets())
	place(calm, nil)
	switch rows := height - len(lines); {
	case !p.readable():
		place(p.m.partLines(p.of.part, width), nil)
	case rows > 0:
		p.list().SetFocused(p.focused && p.marks.Current(nil) < 0)
		view, ts := p.list().View(styles, width, rows)
		place(strings.Split(view, "\n"), ts)
	}
	return strings.Join(lines[:min(len(lines), max(height, 0))], "\n"), targets
}

// buttons are the actions as a row of buttons over the list, so that each can be clicked whatever has the focus.
func (p *paneList) buttons(styles kittui.Styles, width int) (lines []string, targets []kittui.Target) {
	const gap = "  "
	x := 0
	for _, h := range p.actions() {
		button := styles.Button(kittui.ButtonNormal, p.m.text.Lookup(h.Label), false)
		w := lipgloss.Width(button)
		switch {
		case len(lines) == 0:
			lines = []string{""}
		case x+len(gap)+w > width:
			lines, x = append(lines, ""), 0
		default:
			lines[len(lines)-1] += gap
			x += len(gap)
		}
		lines[len(lines)-1] += button
		targets = append(targets, kittui.Target{Rect: kittui.Rect{X: x, Y: len(lines) - 1, Width: w, Height: 1}, Zone: kittui.ZoneForm, Action: h.Action})
		x += w
	}
	if len(lines) > 0 {
		lines = append(lines, "")
	}
	return lines, targets
}

// paneMenu opens the context menu of the entry of a list under the pointer, with the actions of its section.
func (m *Model) paneMenu(r kittui.MouseResult) tea.Cmd {
	p := m.paneLists()[m.set.pane.view.Section()]
	if p == nil || !p.readable() {
		return nil
	}
	mark := func() bool { _, ok := p.list().MenuEntry(r); return ok }
	if !mark() {
		return nil
	}
	p.marks.Mark("")
	stack, _, err := m.windowStack()
	if err != nil {
		return nil
	}
	acts := func() []kittui.Hint {
		hints := p.Hints()
		return slices.DeleteFunc(hints, func(h kittui.Hint) bool {
			return h.Kind == kittui.HintNavigation || h.Action == actReload || h.Action == actAdd || h.Action == actVault
		})
	}
	err = stack.OpenContextMenu(kittui.ContextMenuSpec{X: r.X, Y: r.Y, Keys: menuKeys(), Actions: acts(), Acts: func(id kittui.ActionID) bool {
		return mark() && slices.ContainsFunc(acts(), func(h kittui.Hint) bool { return h.Action == id })
	}}, p.keys(), func(id kittui.ActionID) tea.Cmd { p.Act(id); return nil })
	if err != nil {
		m.fail(err.Error())
	}
	return nil
}
