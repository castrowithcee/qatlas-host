package tui

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// The settings of the device and of the host stand in a window over the page shown, which stays below as it is. A new
// section, with fields or as a kittui.SettingsPart, goes into paneSections. A question stands over the window as over a
// page, and so does a form in m.set.form, which the window has for itself while it is open.

// The sections of the window beside those of the preferences.
const (
	sectionHost     kittui.SectionID = "host"
	sectionSchedule kittui.SectionID = "schedule"
	sectionChannels kittui.SectionID = "hostnotifications"
	sectionStorage  kittui.SectionID = "storage"
	sectionAreas    kittui.SectionID = "areas"
)

type fieldValues = map[kittui.FieldID]kittui.FormValue

// settingsPane is the window of the settings and what it covers.
type settingsPane struct {
	view *kittui.Settings
	open bool
	// page is the form of the page below, gen the last write that page started.
	page *settingsForm
	gen  int
	// shape names the sections view was built from, held are their values in force and saves the fields that wait for a save.
	shape string
	held  fieldValues
	saves map[kittui.FieldID]bool
	// sent are the values of the last save, settled the fields the host holds as they were sent, however they were typed.
	sent    fieldValues
	settled map[kittui.FieldID]bool
	// cmds are the commands of changes that take effect at once and of the actions of a section with a list.
	cmds  []tea.Cmd
	lists map[kittui.SectionID]*paneList
}

// paneSections are the sections of the window with the values in force.
func (m *Model) paneSections() ([]kittui.SettingsSection, error) {
	sections, err := m.deviceSections()
	if err != nil {
		return nil, err
	}
	// Without a service that answers there is no setting of the host.
	if m.hasHostSettings() {
		sections = append(sections, kittui.SettingsSection{ID: sectionHost, Title: textPageHostSettings, Fields: m.hostFields()})
	}
	lists := m.paneLists()
	return append(sections, kittui.SettingsSection{ID: sectionSchedule, Title: textPageSchedule, Fields: m.scheduleFields()},
		kittui.SettingsSection{ID: sectionChannels, Title: textPageHostNotify, Lead: textLeadHostNotify, Part: lists[sectionChannels]},
		kittui.SettingsSection{ID: sectionStorage, Title: textPageStorage, Lead: textLeadStorage, Part: lists[sectionStorage]},
		kittui.SettingsSection{ID: sectionAreas, Title: textPageAreas, Fields: m.areaFields()}), nil
}

// paneChange is one change of a save: the fields it belongs to and its question, which runs then once it has ended, however
// it ended.
type paneChange struct {
	fields []kittui.FieldID
	ask    func(then func())
}

// paneChanges are the changes values asks for against what the host holds now, or the problems that keep them from being saved.
func (m *Model) paneChanges(values fieldValues) (changes []paneChange, problems []kittui.FormProblem) {
	for _, part := range []func(fieldValues) ([]paneChange, []kittui.FormProblem){m.hostChanges, m.scheduleChanges, m.areaChanges} {
		c, p := part(values)
		changes, problems = append(changes, c...), append(problems, p...)
	}
	return changes, problems
}

// openSettings opens the window over the page at section; an empty or an unknown one leaves it at the section it showed last.
func (m *Model) openSettings(section kittui.SectionID) tea.Cmd {
	p := &m.set.pane
	if !p.open {
		sections, err := m.paneSections()
		if err == nil {
			err = p.build(sections, m.keys.Page(onSettings), m.text)
		}
		if err != nil {
			m.fail(err.Error())
			return nil
		}
		p.page, p.gen, p.open, m.set.form = m.set.form, m.set.gen, true, nil
		for _, l := range m.paneLists() {
			l.of.part = part{}
		}
		m.set.vault.part = part{}
	}
	p.view.Show(section)
	cmds := []tea.Cmd{m.readScheduleSetting()}
	if m.hostProps != nil {
		cmds = append(cmds, m.readFreeSwitch())
	}
	return tea.Batch(cmds...)
}

// closePane gives the screen back to the page.
func (m *Model) closePane() {
	p := &m.set.pane
	p.open, m.set.form, p.page = false, p.page, nil
}

// relocalizePane puts the window and the form of the page below into the language in force.
func (m *Model) relocalizePane() {
	p := &m.set.pane
	if p.view != nil {
		p.view.SetTranslator(m.text)
	}
	if p.page != nil {
		p.page.form.SetTranslator(m.text)
	}
	m.win.stack = nil // it holds the translator before
}

// onPage runs f as if the window were closed: for the drawing of the page below and for answers that belong to it.
func onPage[T any](m *Model, f func() T) T {
	p := &m.set.pane
	if !p.open {
		return f()
	}
	own := m.set.form
	p.open, m.set.form = false, p.page
	defer func() { p.open, p.page, m.set.form = true, m.set.form, own }()
	return f()
}

// build makes the view of sections at the section and the field the view before showed.
func (p *settingsPane) build(sections []kittui.SettingsSection, keys *kittui.Keymap, text kittui.Translator) error {
	view, err := kittui.NewSettings(kittui.SettingsSpec{Sections: sections, Keys: tuiparts.SettingsKeys()}, keys, text)
	if err != nil {
		return err
	}
	p.shape, p.held, p.saves = shapeOf(sections), fieldValues{}, map[kittui.FieldID]bool{}
	for _, s := range sections {
		for _, f := range s.Fields {
			p.held[f.ID] = f.Value
			p.saves[f.ID] = s.Apply == nil
		}
	}
	if was := p.view; was != nil && view.Show(was.Section()) {
		field := was.Focused()
		if !inContent(was) {
			view.Act(actPrev) // from the first field back to the sections
		}
		for range p.held {
			if field == "" || view.Focused() == field {
				break
			}
			view.Act(actDown)
		}
	}
	p.view = view
	return nil
}

// inContent reports whether the focus is past the sections: only there the hints name the keys that page through them.
func inContent(view *kittui.Settings) bool {
	return slices.ContainsFunc(view.Hints(), func(h kittui.Hint) bool { return h.Action == actPageDown })
}

// shapeOf names what the view cannot change once it is built: the sections and the fields with their texts.
func shapeOf(sections []kittui.SettingsSection) string {
	var b strings.Builder
	for _, s := range sections {
		fmt.Fprintf(&b, "%q\n", s.ID)
		for _, f := range s.Fields {
			fmt.Fprintf(&b, "%q %q %q %q %q\n", f.ID, f.Kind, f.Label, f.LabelText, f.Hint)
		}
	}
	return b.String()
}

// waiting are the typed values that are not saved.
func (p *settingsPane) waiting() fieldValues {
	out := fieldValues{}
	for id, v := range p.view.Values() {
		if p.saves[id] && !reflect.DeepEqual(v, p.held[id]) && !(p.settled[id] && reflect.DeepEqual(v, p.sent[id])) {
			out[id] = v
		}
	}
	return out
}

// syncPane brings the window to the settings in force. What a person typed and did not save stays.
func (m *Model) syncPane() {
	p := &m.set.pane
	if !p.open {
		return
	}
	sections, err := m.paneSections()
	if err != nil {
		return
	}
	waiting := p.waiting()
	if shapeOf(sections) == p.shape {
		p.follow(sections, waiting)
		return
	}
	fields := map[kittui.FieldID]bool{}
	for _, s := range sections {
		for _, f := range s.Fields {
			fields[f.ID] = true
		}
	}
	for id := range waiting {
		if !fields[id] {
			return // the section went, as with a service that stopped; its input stays until it is saved or dropped
		}
	}
	if m.paneCovered() {
		return // the question of the kit belongs to the view it stands over
	}
	if err := p.build(sections, m.keys.Page(onSettings), m.text); err != nil {
		m.fail(err.Error())
		return
	}
	p.settled = nil
	for id, v := range waiting {
		_ = p.view.SetValue(id, v) // the field was of the same view a moment ago
	}
}

// follow gives the view the values of sections, which has the fields it was built with, and puts waiting back on top.
func (p *settingsPane) follow(sections []kittui.SettingsSection, waiting fieldValues) {
	shown := p.view.Values()
	moved := len(p.settled) > 0
	for _, s := range sections {
		for _, f := range s.Fields {
			if reflect.DeepEqual(f.Value, p.held[f.ID]) {
				continue
			}
			p.held[f.ID] = f.Value
			moved = moved || p.saves[f.ID]
			if !p.saves[f.ID] && !reflect.DeepEqual(f.Value, shown[f.ID]) {
				_ = p.view.SetValue(f.ID, f.Value)
			}
		}
	}
	if !moved {
		return
	}
	p.settled = nil
	// The first call ends the save the view reported, whose values the second one would take in place of these.
	p.view.MarkSaved()
	for id := range p.saves {
		if p.saves[id] && !reflect.DeepEqual(shown[id], p.held[id]) {
			_ = p.view.SetValue(id, p.held[id])
		}
	}
	p.view.MarkSaved()
	for id, v := range waiting {
		if !reflect.DeepEqual(v, p.held[id]) {
			_ = p.view.SetValue(id, v)
		}
	}
}

// paneCmd brings the window up to date after a message and hands out the commands of the changes that applied at once.
func (m *Model) paneCmd() tea.Cmd {
	m.syncPane()
	p := &m.set.pane
	cmds := append(p.cmds, m.readShownList())
	p.cmds = nil
	return tea.Batch(cmds...)
}

// paneAnswer runs what the window reported.
func (m *Model) paneAnswer(act kittui.ActionID) tea.Cmd {
	switch act {
	case actSave:
		m.savePane()
	case actBack:
		m.closePane()
	}
	return nil
}

// savePane asks for every change, one question after the other. What the host then holds counts as saved, and the input of a
// change that was declined or failed stays.
func (m *Model) savePane() {
	p := &m.set.pane
	if m.settingsBusy() {
		m.info(m.text.Lookup(textActionBusy))
		return
	}
	p.sent = p.view.Values()
	changes, problems := m.paneChanges(p.sent)
	if len(problems) > 0 {
		p.view.SetProblems(problems)
		return
	}
	var asks []func(then func())
	for _, c := range changes {
		asks = append(asks, c.ask)
	}
	askInOrder(append(asks, func(func()) {
		p.settled = map[kittui.FieldID]bool{}
		for id := range p.sent {
			p.settled[id] = true
		}
		left, _ := m.paneChanges(p.sent)
		for _, c := range left {
			for _, id := range c.fields {
				delete(p.settled, id)
			}
		}
	}))
}

// askInOrder runs the questions of one save one after the other: each starts the next once it ended, however it
// ended, so that none is lost.
func askInOrder(asks []func(then func())) {
	if len(asks) > 0 {
		asks[0](func() { askInOrder(asks[1:]) })
	}
}
