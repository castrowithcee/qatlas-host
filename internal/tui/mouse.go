package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// setMouse replaces the map with the targets of the frame just drawn. The map is off while a key or text is
// captured and while the preference is off; a nil map acts on nothing. An open form and the open help are the
// exceptions for text: the fields of the form and the hits of the help search are the targets, and the input
// filter keeps mouse reports out of the text.
func (m *Model) setMouse(targets []kittui.Target) {
	in := m.input()
	on := in == kittui.InputNavigation || in == kittui.InputText && (m.formShown() || m.helpOpen)
	if m.modal != nil && !m.helpOpen {
		// The dialog decides, not the form behind it: its own text input takes no click.
		on = m.modal.dialog.Input() == kittui.InputNavigation
	}
	m.mouseMap = kittui.NewMouseMap(targets, m.mouseOn && on)
}

// formShown reports whether a form of the Settings, Stacks, Proposals or System area or of the detail is open.
func (m *Model) pageFormArea() bool {
	switch m.area {
	case areaStacks, areaContainers, areaProposals, areaInbox, areaSystem, areaSecurity:
		return true
	}
	return false
}

func (m *Model) formShown() bool {
	return (m.area == areaSettings || m.area == areaDetail || m.area == areaStacks || m.area == areaContainers || m.area == areaProposals || m.area == areaInbox ||
		m.area == areaSystem || m.area == areaControl || m.area == areaBackups || m.area == areaSoftware || m.area == areaSecurity || m.area == areaNetwork) && m.set.form != nil
}

// formFocused reports whether the open form takes the keys. A page form shares the screen with the tab lines and
// takes keys only while it has the focus; every other form takes them all.
func (m *Model) formFocused() bool {
	return m.formShown() && (!m.set.form.isPage() || m.focus() == kittui.ZoneForm)
}

// formInput is the input focus of the open form: a page form takes keys only while it has the focus.
func (m *Model) formInput() kittui.InputFocus {
	if !m.formFocused() {
		return kittui.InputNavigation
	}
	return m.set.form.input()
}

// mousePart is a widget of the workspace that takes clicks and the wheel itself: a list, a log view, a form
// or a scrolled text, with its place on the screen.
type mousePart struct {
	rect    kittui.Rect
	list    *kittui.List
	click   func(kittui.MouseResult) tea.Cmd // a click on a target of the part, as a list or a file browser takes it
	log     *kittui.LogView
	form    *kittui.Form
	scroll  func(steps int) // a scrolled text; it takes the wheel only
	targets []kittui.Target
}

// listView draws list at row y of the workspace and registers it for the mouse. It is the one way a list
// is drawn, so no list is left without its targets.
func (m *Model) listView(list *kittui.List, width, height, y int) string {
	view, targets := list.View(m.styles, width, height)
	m.parts = append(m.parts, mousePart{rect: kittui.Rect{Y: y, Width: width, Height: height}, list: list, targets: targets,
		click: m.listClick(list)})
	return view
}

// listClick is the click of a list part, which marks the clicked row of list.
func (m *Model) listClick(list *kittui.List) func(kittui.MouseResult) tea.Cmd {
	return func(res kittui.MouseResult) tea.Cmd { return m.rowClick(list, res) }
}

// formPart registers the form drawn at row y of the workspace with its targets.
func (m *Model) formPart(form *kittui.Form, targets []kittui.Target, width, height, y int) {
	m.parts = append(m.parts, mousePart{rect: kittui.Rect{Y: y, Width: width, Height: height}, form: form, targets: targets})
}

// logPart registers the log view drawn at row y of the workspace with the targets its View returned: the
// wheel scrolls it, and a click on a button takes the way of the key it stands for.
func (m *Model) logPart(view *kittui.LogView, targets []kittui.Target, width, height, y int) {
	m.parts = append(m.parts, mousePart{rect: kittui.Rect{Y: y, Width: width, Height: height}, log: view, targets: targets})
}

// textPart registers the scrolled text drawn at row y of the workspace for the wheel. The wheel moves the
// text only; the focus stays where it is.
func (m *Model) textPart(scroll func(steps int), width, height, y int) {
	m.parts = append(m.parts, mousePart{rect: kittui.Rect{Y: y, Width: width, Height: height}, scroll: scroll})
}

// partTargets are the targets of the registered parts as the screen shows them, and the parts themselves
// moved to their place on the screen.
func (m *Model) partTargets(room kittui.Rect) (targets []kittui.Target, parts []mousePart) {
	for _, p := range m.parts {
		// A part taller than the room, as a list under a long text, takes no click below it: the footer lies there.
		for _, t := range kittui.OffsetTargets(p.targets, room.X, room.Y+p.rect.Y) {
			if t.Rect.Y < room.Y+room.Height {
				targets = append(targets, t)
			}
		}
		p.rect.X += room.X
		p.rect.Y += room.Y
		parts = append(parts, p)
	}
	return targets, parts
}

// partAt is the part drawn on the cell.
func (m *Model) partAt(x, y int) (mousePart, bool) {
	for _, p := range slices.Backward(m.mouseParts) {
		r := p.rect
		if x >= r.X && x < r.X+r.Width && y >= r.Y && y < r.Y+r.Height {
			return p, true
		}
	}
	return mousePart{}, false
}

// overlayOpen reports whether the period form covers the screen. Its targets are the only ones in the map
// then, and they are not acted on yet. A question or sheet has modalMouse, the help helpMouse.
func (m *Model) overlayOpen() bool {
	return m.filteringLogView() != nil
}

// formClick acts on a click in the open settings form; a click on a list field opens its editor like Enter.
func (m *Model) formClick(form *kittui.Form, res kittui.MouseResult) tea.Cmd {
	act, handled := form.Click(res)
	if m.set.form.isPage() {
		m.setZone(kittui.ZoneForm)
	}
	if act == actEnter && handled && m.openEditor(m.set.form) {
		return nil
	}
	cmd, _ := m.formAct(act, handled)
	return cmd
}

// mouse acts on one mouse event. A click takes the way of the key it stands for, so the mouse can never do more
// than a key does; a click on an area tab shows the area directly, as a letter typed into a field would be text.
func (m *Model) mouse(msg tea.MouseMsg) tea.Cmd {
	res := m.mouseMap.Handle(msg)
	if !res.Handled {
		return nil
	}
	if m.doctorConfirming() {
		return m.doctorMouse(res)
	}
	if m.modal != nil {
		return m.modalMouse(res)
	}
	if m.overlayOpen() {
		return nil
	}
	if m.helpOpen {
		return m.helpMouse(res)
	}
	at := msg.Mouse()
	switch {
	case res.WheelSteps != 0:
		if p, ok := m.partAt(at.X, at.Y); ok {
			switch {
			case p.list != nil:
				m.activateList(p.list)
				p.list.Wheel(res.WheelSteps)
			case p.log != nil:
				p.log.Wheel(res.WheelSteps)
			case p.scroll != nil:
				p.scroll(res.WheelSteps)
			case p.form != nil && m.formTakesMouse(p.form):
				p.form.Wheel(res.WheelSteps)
			}
		}
	case res.Item != "":
		if p, ok := m.partAt(at.X, at.Y); ok {
			switch {
			case p.click != nil:
				return p.click(res)
			case p.form != nil && m.formTakesMouse(p.form):
				return m.formClick(p.form, res)
			}
		}
	case res.Tab != "":
		return m.tabClick(res.Area, res.Tab, res.Section)
	case res.Area != "":
		return m.areaClick(res.Area)
	case res.Action != "":
		return m.actionClick(res.Action)
	case res.Zone != "":
		if slices.Contains(m.zones(), res.Zone) {
			if res.Zone != kittui.ZoneForm && m.formFocused() && m.set.form.isPage() {
				return m.leaveForm(func() tea.Cmd { m.setZone(res.Zone); return nil })
			}
			m.setZone(res.Zone)
		}
	}
	return nil
}

// areaClick shows an area for a click on its tab, a choice of the path overlay and the command of the area. It
// never presses a key for the area: a focused text field would take that as typing.
func (m *Model) areaClick(area kittui.AreaID) tea.Cmd {
	m.sel.Clear()
	m.notice, m.result, m.keep = "", "", ""
	return m.enterArea(area)
}

// modalMouse is the mouse while a question or sheet is open: only the answers of its dialog and the entries of a sheet
// take clicks, and the wheel scrolls a sheet or the details of the dialog, never the screen behind. An answer takes the way of its key.
func (m *Model) modalMouse(res kittui.MouseResult) tea.Cmd {
	md := m.modal
	if res.WheelSteps != 0 {
		if md.sheet() {
			md.wheel(res.WheelSteps)
		} else {
			md.dialog.Wheel(res.WheelSteps)
		}
		return nil
	}
	if md.clickPick(res.Item) {
		return nil
	}
	if res.Action == actHelp || md.pickAction(res.Action) {
		if key, ok := m.keyOf(res.Action); ok {
			return m.press(key)
		}
	}
	if answer, _ := md.dialog.Click(res); answer != "" {
		m.notice, m.result = "", ""
		return m.answer(answer)
	}
	return nil
}

// answerTargets are the targets of ts that give one of hints; the rest of a frame behind a dialog or the help
// takes no click.
func answerTargets(hints []kittui.Hint, ts []kittui.Target) []kittui.Target {
	var out []kittui.Target
	for _, h := range hints {
		for _, t := range ts {
			if t.Action == h.Action {
				out = append(out, t)
			}
		}
	}
	return out
}

// formTakesMouse reports whether form is the open form and takes input now, as for the keyboard.
func (m *Model) formTakesMouse(form *kittui.Form) bool {
	return m.formShown() && m.set.form.form == form && !m.formBlocked() && m.modal == nil
}

// rowClick marks the clicked row and gives the rows the focus. A second click on the marked row opens it by
// pressing the key that opens a row, so it takes the checks of that key.
func (m *Model) rowClick(list *kittui.List, res kittui.MouseResult) tea.Cmd {
	m.activateList(list)
	open, _ := list.Click(res) // reads the focus as it was before this click
	if slices.Contains(m.zones(), kittui.ZoneRows) {
		m.setZone(kittui.ZoneRows)
	}
	if open == "" {
		return nil
	}
	if key, ok := m.keyOf(res.Action); ok {
		return m.press(key)
	}
	return nil
}

// helpMouse is the mouse while the help or the action overview is open: only it takes clicks and the wheel. A key of the list
// closes it, as the key does.
func (m *Model) helpMouse(res kittui.MouseResult) tea.Cmd {
	if res.WheelSteps != 0 {
		m.helpPart().Wheel(res.WheelSteps)
		return nil
	}
	act, _ := m.helpPart().Click(res)
	return m.helpAnswer(act, nil)
}

// press runs one key press; the keyboard and the mouse both come here.
func (m *Model) press(msg tea.KeyPressMsg) tea.Cmd {
	m.sel.Clear()
	m.yesPressed = m.keys.Is(msg, actYes, kittui.InputNavigation)
	if m.navOpen() {
		return m.navKeyOpen(msg)
	}
	if cmd, taken := m.commandKey(msg); taken {
		return cmd
	}
	if cmd, taken := m.workKey(msg); taken {
		return cmd
	}
	if cmd, taken := m.doctorKey(msg); taken {
		return cmd
	}
	cmd := m.keyFromOverview(msg)
	m.refeedFilteredLog()
	return cmd
}

func (m *Model) pressName(name string) tea.Cmd {
	if msg, ok := parseKey(name); ok {
		return m.press(msg)
	}
	return nil
}

// keyOf is a key press that triggers the action under the input focus of the screen.
func (m *Model) keyOf(id kittui.ActionID) (tea.KeyPressMsg, bool) {
	focus := m.input()
	for _, a := range m.pageKeys().Actions() {
		if a.ID != id {
			continue
		}
		for _, name := range a.DefaultKeys {
			if msg, ok := parseKey(name); ok {
				if got, ok := m.pageKeys().Match(msg, focus); ok && got == id {
					return msg, true
				}
			}
		}
	}
	return tea.KeyPressMsg{}, false
}

var namedKeys = map[string]rune{
	"esc": tea.KeyEscape, "enter": tea.KeyEnter, "tab": tea.KeyTab, "space": tea.KeySpace, "up": tea.KeyUp,
	"down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight, "home": tea.KeyHome, "end": tea.KeyEnd,
	"pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown, "backspace": tea.KeyBackspace, "delete": tea.KeyDelete,
}

// parseKey builds the key press a key table names ("esc", "ctrl+c", "f2", "P"); false where the name does
// not come back as itself.
func parseKey(name string) (tea.KeyPressMsg, bool) {
	var key tea.Key
	rest := name
	for {
		mod, tail, found := strings.Cut(rest, "+")
		if !found || tail == "" {
			break
		}
		switch mod {
		case "ctrl":
			key.Mod |= tea.ModCtrl
		case "shift":
			key.Mod |= tea.ModShift
		case "alt":
			key.Mod |= tea.ModAlt
		default:
			return tea.KeyPressMsg{}, false
		}
		rest = tail
	}
	var n int
	runes := []rune(rest)
	switch code, named := namedKeys[rest]; {
	case named:
		key.Code = code
		if code == tea.KeySpace {
			key.Text = " "
		}
	case len(runes) == 1:
		key.Code = runes[0]
		if key.Mod&^tea.ModShift == 0 {
			key.Text = rest
		}
	default:
		if _, err := fmt.Sscanf(rest, "f%d", &n); err != nil || n < 1 || n > 63 {
			return tea.KeyPressMsg{}, false
		}
		key.Code = tea.KeyF1 + rune(n-1)
	}
	msg := tea.KeyPressMsg(key)
	return msg, kittui.KeyName(msg) == name
}
