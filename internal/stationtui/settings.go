package stationtui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// deviceFields are the preferences this interface has. The others of the file belong to the interface of a host and stay.
var deviceFields = []kittui.FieldID{uiprefs.FieldTheme, uiprefs.FieldLanguage, uiprefs.FieldIcons, uiprefs.FieldPictures, uiprefs.FieldMouse, uiprefs.FieldRightClick, uiprefs.FieldStatusBar, uiprefs.FieldFooter}

// buildSettings makes the settings with the preferences in force. All of them apply at once.
func (m *model) buildSettings() error {
	schema, err := PrefsSchema()
	if err != nil {
		return err
	}
	sections, err := tuiparts.DeviceSections(uiprefs.Settings{Schema: schema}, m.prefs, m.Tooltips, func(id kittui.FieldID) bool {
		return slices.Contains(deviceFields, id) || id == uiprefs.FieldReleaseCheck && m.SelfUpdate != nil
	}, m.applySetting)
	if err != nil {
		return err
	}
	m.sections = sections
	m.settings, err = kittui.NewSettings(kittui.SettingsSpec{Sections: sections, Keys: tuiparts.SettingsKeys()}, m.keys.Page(onSettings), m.text)
	return err
}

// openSettings opens the settings over the page, which stays as it is.
func (m *model) openSettings() {
	m.settingsWindow = m.windows.OpenSettings(m.settings, func(act kittui.ActionID) tea.Cmd {
		if act == kittui.ActionBack {
			m.settingsWindow = nil
		}
		return nil
	}).Screen(string(areaPlatform))
}

// applySetting checks, saves and puts in force one confirmed change. Nothing changes unless the write succeeded.
func (m *model) applySetting(id kittui.FieldID, v kittui.FormValue) []kittui.FormProblem {
	t := m.text
	refuse := func(cause string) []kittui.FormProblem { return []kittui.FormProblem{{Field: id, Cause: cause}} }
	if m.SavePrefs == nil {
		return refuse(t.Lookup(textSettingsCannotSave))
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
		return refuse(t.Lookup(textSettingsSaveFailed, err.Error()))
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

// appliedCmd hands out the commands of the changed settings since the last call.
func (m *model) appliedCmd() tea.Cmd {
	cmds := m.applied
	m.applied = nil
	return tea.Batch(cmds...)
}
