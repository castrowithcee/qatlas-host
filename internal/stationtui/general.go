package stationtui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// deviceFields are the preferences this interface has. The others of the file belong to the interface of a host and stay.
var deviceFields = []kittui.FieldID{uiprefs.FieldTheme, uiprefs.FieldLanguage, uiprefs.FieldNavigation, uiprefs.FieldIcons, uiprefs.FieldMouse, uiprefs.FieldRightClick, uiprefs.FieldFooter}

// buildGeneral makes the form of Settings > General with the preferences in force.
func (m *model) buildGeneral() error {
	schema, err := PrefsSchema()
	if err != nil {
		return err
	}
	fields, err := uiprefs.Settings{Schema: schema}.Fields(m.prefs)
	if err != nil {
		return err
	}
	fields = slices.DeleteFunc(fields, func(f kittui.FormField) bool {
		return !slices.Contains(deviceFields, f.ID) && (f.ID != uiprefs.FieldReleaseCheck || m.SelfUpdate == nil)
	})
	after := slices.IndexFunc(fields, func(f kittui.FormField) bool { return f.ID == uiprefs.FieldRightClick })
	fields = slices.Insert(fields, after+1, m.Tooltips.Field())
	keys := tuiparts.FormKeys()
	keys.Save = "" // the preferences of the device take effect at once
	form, err := kittui.NewForm(kittui.FormSpec{Fields: fields, Keys: keys, Apply: m.applyGeneral}, m.keys.Page(onGeneral), m.text)
	if err == nil {
		m.general = form
	}
	return err
}

// generalAnswer runs what the form reported.
func (m *model) generalAnswer(act kittui.ActionID) tea.Cmd {
	if act == kittui.ActionBack {
		m.move(act)
	}
	return nil
}

// applyGeneral checks, saves and puts in force one confirmed change. Nothing changes unless the write succeeded.
func (m *model) applyGeneral(id kittui.FieldID, v kittui.FormValue) []kittui.FormProblem {
	t := m.text
	refuse := func(cause string) []kittui.FormProblem { return []kittui.FormProblem{{Field: id, Cause: cause}} }
	if m.SavePrefs == nil {
		return refuse(t.Lookup(textGeneralCannotSave))
	}
	schema, err := PrefsSchema()
	if err != nil {
		return refuse(err.Error())
	}
	next, problems := uiprefs.Settings{Schema: schema}.TakeOne(m.prefs, id, v, t)
	if len(problems) > 0 {
		return problems
	}
	oldTips := m.Tooltips.Off
	m.Tooltips.Change(m.Tooltips.Take(id, v))
	if err := m.SavePrefs(next); err != nil {
		m.Tooltips.Change(oldTips)
		return refuse(t.Lookup(textGeneralSaveFailed, err.Error()))
	}
	relang := uiprefs.Language(next.Language) != uiprefs.Language(m.prefs.Language)
	m.prefs = next
	if relang {
		if err := m.rebuildText(); err != nil {
			m.failed(err)
		}
	}
	m.restyle()
	m.applied = append(m.applied, m.askColors())
	return nil
}

// appliedCmd hands out the commands of the changes of Settings > General since the last call.
func (m *model) appliedCmd() tea.Cmd {
	cmds := m.applied
	m.applied = nil
	return tea.Batch(cmds...)
}
