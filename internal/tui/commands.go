package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The command line names the actions of the key table that trigger something on a screen, and the areas. A
// command runs through the key of its action or the click on the tab of its area, so it asks what they ask and
// does no more than they do.

func commandText(id kittui.ActionID, part string) kittui.TextID {
	return kittui.TextID("cmd." + string(id) + "." + part)
}

// commands are the commands in the language of the interface: the areas first, then the actions.
func (m *Model) commands() []kittui.Command {
	shown := m.shownAreas()
	cmds := make([]kittui.Command, 0, len(shown)+len(commandRows))
	for _, a := range shown {
		title := m.text.Lookup(a.Title)
		if a.Window {
			cmds = append(cmds, m.settingsCommands(a.ID, strings.ToLower(title))...)
			continue
		}
		cmds = append(cmds, kittui.Command{Name: strings.ToLower(title), Kind: kittui.CommandGo, Description: textCmdArea,
			DescriptionArgs: []any{title}, Area: a.ID, Available: kittui.Always})
	}
	for _, a := range shown {
		for _, t := range a.Tabs {
			area, page := m.text.Lookup(a.Title), m.text.Lookup(t.Title)
			cmds = append(cmds, kittui.Command{Name: strings.ToLower(area + " " + page), Kind: kittui.CommandGo,
				Description: textCmdTab, DescriptionArgs: []any{page, area}, Area: a.ID, Tab: t.ID,
				Available: kittui.Always})
		}
	}
	for _, r := range commandRows {
		names := strings.Split(m.text.Lookup(commandText(r.id, "name")), "|")
		cmds = append(cmds, kittui.Command{Name: names[0], Aliases: names[1:], Kind: commandKind(r.id), Description: commandText(r.id, "desc"),
			Action: r.id, Available: m.commandAvailable(r.id, r.home)})
	}
	return append(cmds, m.usageCommand())
}

// settingsCommands open the settings where the person left them and at each section.
func (m *Model) settingsCommands(area kittui.AreaID, name string) []kittui.Command {
	cmds := []kittui.Command{{Name: name, Kind: kittui.CommandGo, Description: textCmdSettings, Area: area, Available: kittui.Always}}
	sections, err := m.paneSections()
	if err != nil {
		m.fail(err.Error())
	}
	for _, s := range sections {
		title := m.text.Lookup(s.Title)
		var aliases []string
		if s.ID == sectionChannels {
			aliases = strings.Split(m.text.Lookup(textCmdVault), "|")
		}
		cmds = append(cmds, kittui.Command{Aliases: aliases, Name: name + " " + strings.ToLower(title), Kind: kittui.CommandGo, Description: textCmdSection,
			DescriptionArgs: []any{title}, Area: area, Tab: kittui.TabID(s.ID), Available: kittui.Always})
	}
	return cmds
}

// goActions are the actions whose command only opens something, where the others trigger or switch.
var goActions = map[kittui.ActionID]bool{
	actMenu: true, actDoctor: true, actContainerLogs: true, actServiceLog: true, actStackDetail: true, actFiles: true,
	actChanges: true, actHistory: true, actShowCommit: true, actRights: true, actBackup: true, actCompose: true,
	actCheckForm: true, actMoveCheck: true, actAdoptMulti: true, actStackExport: true, actStackImport: true, actShowBans: true, actHeld: true,
}

func commandKind(id kittui.ActionID) kittui.CommandKind {
	if goActions[id] {
		return kittui.CommandGo
	}
	return kittui.CommandDo
}

// commandAvailable is where the key of action id acts: the key line of the view offers it, as the help lists
// it. Elsewhere the reason names the area it belongs to, when there is one.
func (m *Model) commandAvailable(id kittui.ActionID, home kittui.AreaID) func(kittui.Context) (bool, string) {
	return func(kittui.Context) (bool, string) {
		if id == actDoctor || id == actSelfUpdate || id == kittui.ActionInbox {
			return true, ""
		}
		if slices.ContainsFunc(m.commandHints(), func(h kittui.Hint) bool { return h.Action == id }) {
			return true, ""
		}
		if place, ok := m.homePlace(home); ok && home != m.area && home != m.tabArea() {
			return false, m.text.Lookup(textCmdOpenArea, place)
		}
		if home == areaDetail && home != m.area {
			return false, m.text.Lookup(textCmdOpenDetail)
		}
		return false, m.text.Lookup(textCmdNotHere)
	}
}

// homePlace names the place an action acts: an area of the sidebar, or a list of Deployment under it.
func (m *Model) homePlace(home kittui.AreaID) (string, bool) {
	for _, a := range areas() {
		if a.ID == home {
			return m.text.Lookup(a.Title), true
		}
	}
	for _, l := range deployLists {
		if l.screen == home {
			return m.place(textAreaDeployment, l.title), true
		}
	}
	return "", false
}

// commandHints are the hints the help lists and two keys the screens leave out: the detail of a stack takes the
// versions of another stack, and the lists of the Settings pages search, each on its key without a hint.
func (m *Model) commandHints() []kittui.Hint {
	hints := m.helpScreen()
	if _, ok := m.detailStack(); ok && m.area == areaDetail && m.pick == nil && m.set.form == nil && m.modal == nil {
		hints = append(hints, kittui.Hint{Action: actPromote, Label: textKeyPromote})
	}
	hints = append(append(hints, m.removeHints()...), m.formKeyHints(hints)...)
	if l := m.set.activeList(); l != nil && m.area == areaSettings && m.focus() == kittui.ZoneRows {
		if _, ok := l.Selected(); ok {
			hints = append(hints, kittui.Hint{Action: actSearch, Label: kittui.TextKeySearch})
		}
	}
	return hints
}

// formKeyHints are the keys of the open form its own hints leave out: save while nothing has changed, and space on a
// choice, which opens the list as enter does.
func (m *Model) formKeyHints(shown []kittui.Hint) []kittui.Hint {
	if !m.formFocused() || m.modal != nil || m.set.form.editor != nil || m.set.form.form.Unfolded() || m.input() == kittui.InputKeyCapture {
		return nil
	}
	var hints []kittui.Hint
	if !slices.ContainsFunc(shown, func(h kittui.Hint) bool { return h.Action == actSave }) {
		hints = append(hints, kittui.Hint{Action: actSave, Label: textKeySave})
	}
	if slices.ContainsFunc(shown, func(h kittui.Hint) bool { return h.Action == actEnter && h.Label == kittui.TextKeyChoose }) {
		hints = append(hints, kittui.Hint{Action: actToggle, Label: kittui.TextKeyChoose})
	}
	return hints
}

// commandKey gives a key to the open command line, or opens it on its key; taken is false for any other key.
func (m *Model) commandKey(msg tea.KeyPressMsg) (cmd tea.Cmd, taken bool) {
	if m.cmdline != nil {
		line, done := m.cmdline.Update(msg)
		return m.commandDone(line, done), true
	}
	if id, ok := m.pageKeys().Match(msg, m.input()); !ok || id != actCommand || m.modal != nil || m.helpOpen {
		return nil, false
	}
	line, err := kittui.NewCommandLine(kittui.CommandLineSpec{Commands: m.commands(), Keys: kittui.CommandLineKeys{
		Up: actUp, Down: actDown, Next: actNext, Prev: actPrev, Enter: actEnter, Back: actBack}}, m.keys, m.text)
	if err != nil {
		m.fail(err.Error())
		return nil, true
	}
	line.SetContext(kittui.Context{Area: m.tabArea(), Tab: m.activeTab(), Zone: m.focus(), Focus: m.input()})
	m.cmdline = line
	return nil, true
}

// commandDone closes the line and runs the command it chose as the key of the action or the tab of the area would.
func (m *Model) commandDone(c kittui.Command, done bool) tea.Cmd {
	if !done {
		return nil
	}
	m.cmdline = nil
	if c.Tab != "" {
		return m.openTab(c.Area, c.Tab)
	}
	if c.Area != "" {
		return m.areaClick(c.Area)
	}
	if c.Action == kittui.ActionInbox {
		m.openMessages()
		return nil
	}
	if c.Action == actDoctor {
		return m.openDoctor("")
	}
	if c.Action == kittui.ActionUsage {
		return m.toggleUsage()
	}
	if key, ok := m.keyOf(c.Action); ok {
		return m.press(key)
	}
	return nil
}

// pointer gives a mouse event to the toast, the open command line, or the selection and the screen when it is closed.
func (m *Model) pointer(msg tea.MouseMsg) tea.Cmd {
	at := msg.Mouse()
	if _, click := msg.(tea.MouseClickMsg); click && at.Button == tea.MouseLeft && m.msgs.Click(m.mouseMap.Hit(at.X, at.Y)) {
		return nil
	}
	if m.cmdline == nil {
		return m.selectMouse(msg)
	}
	res := m.mouseMap.Handle(msg)
	if res.WheelSteps != 0 {
		m.cmdline.Wheel(res.WheelSteps)
		return nil
	}
	if !res.Handled {
		return nil
	}
	return m.commandDone(m.cmdline.Click(res))
}
