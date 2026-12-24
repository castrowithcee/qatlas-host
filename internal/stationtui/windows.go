package stationtui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/controlview"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
	"github.com/castrowithcee/qatlas-host/tuidocs/own"
)

// Everything that stands over the screen is a window of one stack, which alone gives it input and draws it.

func (m *model) buildWindows() (err error) {
	m.windows, err = kittui.NewWindowStack(kittui.WindowStackSpec{ForceQuit: kittui.ActionForceQuit, OnForceQuit: func() tea.Cmd { return tea.Quit },
		Back: kittui.ActionBack, Help: kittui.ActionHelp, NewHelp: m.newHelp, Overview: overviewKeys(), OverviewCloseOutside: true}, m.keys, m.text)
	return err
}

// buildLines makes the command line and the overlay of the navigation.
func (m *model) buildLines() (err error) {
	if m.cmdline, err = kittui.NewCommandLine(kittui.CommandLineSpec{Commands: m.commands(), CloseOutside: true, Keys: kittui.CommandLineKeys{
		Up: tuiparts.ActUp, Down: tuiparts.ActDown, Next: tuiparts.ActNext, Prev: tuiparts.ActPrev, Enter: tuiparts.ActEnter, Back: kittui.ActionBack}},
		m.keys, m.text); err != nil {
		return err
	}
	m.pathnav, err = kittui.NewPathNav(kittui.PathNavKeys{Up: tuiparts.ActUp, Down: tuiparts.ActDown, PageUp: tuiparts.ActPageUp, PageDown: tuiparts.ActPageDown,
		First: tuiparts.ActFirst, Last: tuiparts.ActLast, Left: tuiparts.ActLeft, Right: tuiparts.ActRight, Enter: tuiparts.ActEnter,
		Back: kittui.ActionBack, CloseOutside: true}, m.keys, m.text)
	return err
}

func overviewKeys() kittui.ActionOverviewKeys {
	return kittui.ActionOverviewKeys{Up: tuiparts.ActUp, Down: tuiparts.ActDown, PageUp: tuiparts.ActPageUp, PageDown: tuiparts.ActPageDown,
		First: tuiparts.ActFirst, Last: tuiparts.ActLast, Enter: tuiparts.ActEnter, Search: kittui.ActionSearch, Back: kittui.ActionBack,
		Overview: kittui.ActionActions}
}

func (m *model) failed(err error) {
	if err != nil {
		m.message = &kittui.Message{Kind: kittui.MessageError, Text: m.text.Lookup(kittui.TextError, err.Error())}
	}
}

func (m *model) warn(id kittui.TextID) {
	m.message = &kittui.Message{Kind: kittui.MessageWarning, Text: m.text.Lookup(id)}
}

// openDialog opens a dialog under the help page of its title. answer says with done whether it closes.
func (m *model) openDialog(spec kittui.DialogSpec, answer func(kittui.ActionID) (cmd tea.Cmd, done bool)) {
	if d := m.newDialog(spec); d != nil {
		m.windows.Open(d, answer).Screen(tuiparts.TitleScreen(spec.Title))
	}
}

// openWholeDialog is openDialog in the whole workspace, so that long lines stay whole and a terminal selects them without a
// frame.
func (m *model) openWholeDialog(spec kittui.DialogSpec, answer func(kittui.ActionID) (cmd tea.Cmd, done bool)) {
	if d := m.newDialog(spec); d != nil {
		m.windows.Open(wholeDialog{d}, answer).Screen(tuiparts.TitleScreen(spec.Title))
	}
}

// wholeDialog never fits over the screen, so the window stack puts it into the workspace.
type wholeDialog struct{ *kittui.Dialog }

func (wholeDialog) Overlay(kittui.Styles, string, int, int, kittui.Rect) (string, []kittui.Target, bool) {
	return "", nil, false
}

// newDialog is a dialog of spec that scrolls, nil where spec makes none.
func (m *model) newDialog(spec kittui.DialogSpec) *kittui.Dialog {
	spec.Keys = kittui.DialogKeys{Enter: tuiparts.ActEnter, Up: tuiparts.ActUp, Down: tuiparts.ActDown, PageUp: tuiparts.ActPageUp,
		PageDown: tuiparts.ActPageDown, First: tuiparts.ActFirst, Last: tuiparts.ActLast}
	d, err := kittui.NewDialog(spec, m.pageKeys(), m.text)
	if err != nil {
		m.failed(err)
		return nil
	}
	return d
}

// openWindowForm opens a form in a window; save gets it on save and closes it with m.form where the values are taken.
func (m *model) openWindowForm(title, lead kittui.TextID, fields []kittui.FormField, save func(*kittui.Form) tea.Cmd) {
	form, err := kittui.NewForm(kittui.FormSpec{Title: title, Lead: lead, Fields: fields, Keys: tuiparts.FormKeys(), Buttons: []kittui.FormButton{
		{Action: kittui.ActionSave, Label: textKeyContinue, Primary: true}, {Action: kittui.ActionBack, Label: kittui.TextKeyDiscard}}}, m.pageKeys(), m.text)
	if err != nil {
		m.failed(err)
		return
	}
	m.enter = nil
	m.form = m.windows.Open(form, func(act kittui.ActionID) (tea.Cmd, bool) {
		switch act {
		case kittui.ActionSave:
			return save(form), false
		case kittui.ActionBack:
			if m.busy == "" {
				m.formOpen = nil // it may hold a token
			}
			return nil, m.busy == ""
		}
		return nil, false
	}).Screen(tuiparts.TitleScreen(title))
}

// newHelp is the help on the page of the first of screens that has one, then on that of the page.
func (m *model) newHelp(screens ...string) *kittui.Help {
	h, err := kittui.NewHelp(kittui.HelpSpec{Pages: own.FS, Lang: uiprefs.Language(m.prefs.Language), Keys: tuiparts.HelpKeys(), CloseOutside: true},
		m.pageKeys(), m.text)
	if err != nil {
		m.failed(err)
		return nil
	}
	page := string(m.area)
	if m.area == areaControl && m.phase != phaseOpen {
		page = "start"
	}
	if state := m.ctl.HelpState(); state != "" && page == string(areaControl) {
		screens = append(screens, page+"/"+state)
	}
	h.OpenScreen(append(screens, page)...)
	return h
}

func (m *model) openHelp() {
	if h := m.newHelp(); h != nil {
		m.windows.Open(h, func(act kittui.ActionID) (tea.Cmd, bool) {
			if act == kittui.ActionBack || act == kittui.ActionHelp {
				return nil, true
			}
			return m.run(act), true // the line to the action overview
		})
	}
}

func (m *model) openOverview() {
	spec := kittui.ActionOverviewSpec{Keys: overviewKeys(), CloseOutside: true}
	for _, h := range unique(m.footerHints()) {
		row := kittui.ActionOverviewRow{Action: h.Action, Name: h.Label}
		switch h.Action {
		case kittui.ActionLock, actHost, kittui.ActionMenu, kittui.ActionCommand, kittui.ActionHelp, kittui.ActionQuit:
			spec.Everywhere = append(spec.Everywhere, h.Action)
		default:
			spec.Screen = append(spec.Screen, row)
		}
	}
	o, err := kittui.NewActionOverview(spec, m.pageKeys(), m.text)
	if err != nil {
		m.failed(err)
		return
	}
	m.windows.Open(o, func(act kittui.ActionID) (tea.Cmd, bool) {
		if act == kittui.ActionBack || act == kittui.ActionActions {
			return nil, true
		}
		return m.runHint(act), true
	})
}

// runHint runs the action of a hint of the page as its key does, where the content of the page answers it.
func (m *model) runHint(act kittui.ActionID) tea.Cmd {
	if m.zone == kittui.ZoneForm {
		if done, handled := m.general.Act(act); handled || done != "" {
			return m.generalAnswer(done)
		}
	}
	if m.zone == kittui.ZoneRows {
		if m.phase == phaseOpen {
			if cmd, handled := m.ctl.Act(act); handled {
				return cmd
			}
		} else if open, handled := m.start.Act(act); handled {
			return m.choose(open)
		}
	}
	return m.run(act)
}

// commands are the main points and the actions of the station.
func (m *model) commands() []kittui.Command {
	var cmds []kittui.Command
	for _, a := range m.areas() {
		title := m.text.Lookup(a.Title)
		cmds = append(cmds, kittui.Command{Name: strings.ToLower(title), Kind: kittui.CommandGo, Description: textCmdOpen, DescriptionArgs: []any{title},
			Area: a.ID, Available: kittui.Always})
	}
	open := func(kittui.Context) (bool, string) {
		return m.phase == phaseOpen, m.text.Lookup(textCmdLocked)
	}
	for _, c := range []struct {
		name      kittui.TextID
		action    kittui.ActionID
		text      kittui.TextID
		available func(kittui.Context) (bool, string)
	}{
		{textCmdPair, kittui.ActionNew, controlview.TextKeyPair, open},
		{textCmdReload, kittui.ActionReload, kittui.TextKeyReload, open},
		{textCmdDevice, controlview.ActCtlDevice, controlview.TextKeyCtlDevice, open},
		{textCmdRekey, actRekey, controlview.TextKeyRekey, open},
		{textCmdPassphrase, actPassphrase, textKeyPassphrase, open},
		{textCmdLock, kittui.ActionLock, kittui.TextKeyLock, open},
		{textCmdHelp, kittui.ActionHelp, kittui.TextKeyHelp, kittui.Always},
		{textCmdQuit, kittui.ActionQuit, kittui.TextKeyQuit, kittui.Always},
	} {
		cmds = append(cmds, kittui.Command{Name: m.text.Lookup(c.name), Kind: kittui.CommandDo, Description: c.text, Action: c.action, Available: c.available})
	}
	if m.OffersHost {
		cmds = append(cmds, kittui.Command{Name: m.text.Lookup(textCmdHost), Kind: kittui.CommandDo, Description: textKeyHost, Action: actHost, Available: kittui.Always})
	}
	return cmds
}

func (m *model) openCommandLine() {
	m.cmdline.Reset()
	m.cmdline.SetContext(kittui.Context{Area: m.area, Tab: m.tab(), Zone: m.zone, Focus: kittui.InputNavigation})
	m.windows.OpenCommandLine(m.cmdline, func(c kittui.Command) tea.Cmd {
		if c.Area != "" {
			m.openArea(c.Area)
			return nil
		}
		if c.Action != kittui.ActionLock && c.Action != kittui.ActionHelp && c.Action != kittui.ActionQuit && c.Action != actHost {
			m.openArea(areaControl)
		}
		return m.run(c.Action)
	})
}
