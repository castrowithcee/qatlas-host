package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// setMouse replaces the map with the targets of the frame just drawn. The map is off while a key is captured and while
// the preference is off; a nil map acts on nothing.
func (m *Model) setMouse(targets []kittui.Target) {
	m.clicks.NoRightClick = !m.prefs.RightClick
	m.mouseMap = kittui.NewMouseMap(targets, m.mouseOn && m.input() != kittui.InputKeyCapture, &m.clicks)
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
	text    *kittui.TextView // set for a paste, as files is
	files   *fileView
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

// overlayOpen reports whether the period form covers the screen. A question or sheet has modalMouse, the help helpMouse.
func (m *Model) overlayOpen() bool {
	return m.filteringLogView() != nil
}

// filterMouse is the mouse while the period form of a log is open: only the form takes clicks and the wheel.
func (m *Model) filterMouse(lv *kittui.LogView, res kittui.MouseResult) tea.Cmd {
	if res.WheelSteps != 0 {
		lv.Wheel(res.WheelSteps)
		return nil
	}
	lv.Click(res)
	if m.clogShown() {
		return m.afterContainerLogKey()
	}
	m.refeedFilteredLog()
	return nil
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

// mouse acts on what a mouse event hit, at the cell of msg. A click takes the way of the key it stands for, so the mouse can never do more
// than a key does; a click on an area tab shows the area directly, as a letter typed into a field would be text.
func (m *Model) mouse(msg tea.MouseMsg, res kittui.MouseResult) tea.Cmd {
	if lv := m.filteringLogView(); lv != nil && !m.helpOpen && m.modal == nil && (res.Handled || res.Missed) {
		return m.filterMouse(lv, res)
	}
	if click := m.unfolded(); click != nil && res.WheelSteps == 0 && (res.Handled || res.Missed) {
		return click(res)
	}
	if !res.Handled {
		return nil
	}
	if m.doctorConfirming() {
		return m.doctorMouse(res)
	}
	if m.modal != nil && !m.helpOpen {
		return m.modalMouse(res)
	}
	if m.helpOpen {
		return m.helpMouse(res)
	}
	at := msg.Mouse()
	switch {
	case res.WheelSteps != 0 || res.Item != "":
		if p, ok := m.partAt(at.X, at.Y); ok {
			return m.partMouse(p, res)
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

// partMouse gives a turn of the wheel or a click on an item to the part it hit.
func (m *Model) partMouse(p mousePart, res kittui.MouseResult) tea.Cmd {
	wheel, form := res.WheelSteps != 0, p.form != nil && m.formTakesMouse(p.form)
	switch {
	case !wheel && p.click != nil:
		return p.click(res)
	case !wheel && form:
		return m.formClick(p.form, res)
	case !wheel:
	case p.list != nil:
		m.activateList(p.list)
		p.list.Wheel(res.WheelSteps)
	case p.log != nil:
		p.log.Wheel(res.WheelSteps)
	case p.scroll != nil:
		p.scroll(res.WheelSteps)
	case form:
		p.form.Wheel(res.WheelSteps)
	}
	return nil
}

// areaClick shows an area for a click on its tab, a choice of the path overlay and the command of the area. It
// never presses a key for the area: a focused text field would take that as typing.
func (m *Model) areaClick(area kittui.AreaID) tea.Cmd {
	m.sel.Clear()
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
	if m.openBar(res.Action) {
		return nil
	}
	if md.pickAction(res.Action) {
		if key, ok := m.keyOf(res.Action); ok {
			return m.press(key)
		}
	}
	if answer, _ := md.dialog.Click(res); answer != "" {
		return m.answer(answer)
	}
	return nil
}

// openBar opens the help or the action overview for a click on its button in the action bar; false for any other action.
func (m *Model) openBar(id kittui.ActionID) bool {
	switch id {
	case actHelp, actHelpF9:
		m.openHelp()
	case kittui.ActionActions, kittui.ActionActionsF4:
		m.openActionOverview()
	default:
		return false
	}
	return true
}

// unfolded is the click of the open form while it shows a list of values or a calendar, nil otherwise. A click beside
// either closes it, so the form gets every click then, wherever it lies.
func (m *Model) unfolded() func(kittui.MouseResult) tea.Cmd {
	if !m.formShown() || m.modal != nil || m.helpOpen || m.formBlocked() {
		return nil
	}
	f := m.set.form
	switch e := f.editor; {
	case e == nil && f.form.Unfolded():
		return func(res kittui.MouseResult) tea.Cmd {
			cmd, _ := m.formAct(f.form.Click(res))
			return cmd
		}
	case e != nil && e.entry != nil && e.entry.Unfolded():
		return func(res kittui.MouseResult) tea.Cmd { return m.entryClick(e, res) }
	}
	return nil
}

// formTakesMouse reports whether form is the open form and takes input now, as for the keyboard.
func (m *Model) formTakesMouse(form *kittui.Form) bool {
	return m.formShown() && m.set.form.form == form && !m.formBlocked() && m.modal == nil
}

// rowClick marks the clicked row and gives the rows the focus. A double click opens the row by pressing the key that
// opens one, so it takes the checks of that key.
func (m *Model) rowClick(list *kittui.List, res kittui.MouseResult) tea.Cmd {
	m.activateList(list)
	open, _ := list.Click(res)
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
	if text, copied := m.sel.CopyKey(msg); copied {
		return m.toClipboard(text)
	}
	m.sel.Clear()
	cmd := m.pressed(msg)
	return tea.Batch(cmd, m.fieldCopy())
}

func (m *Model) pressed(msg tea.KeyPressMsg) tea.Cmd {
	m.yesPressed = m.keys.Is(msg, actYes, kittui.InputNavigation)
	if cmd, taken := m.menuKey(msg); taken {
		return cmd
	}
	if m.navOpen() {
		return m.navKeyOpen(msg)
	}
	if m.cmdline == nil {
		if cmd, taken := m.messagesKey(msg); taken {
			return cmd
		}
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

// keyOf is a key press that triggers the action, or its second way, under the input focus of the screen.
func (m *Model) keyOf(id kittui.ActionID) (tea.KeyPressMsg, bool) {
	focus, keys := m.helpFocus(), m.pageKeys()
	for _, way := range append([]kittui.ActionID{id}, keys.SecondWays(id)...) {
		for _, name := range keys.Keys(way) {
			if msg, ok := parseKey(name); ok {
				if got, ok := keys.Match(msg, focus); ok && got == way {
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
