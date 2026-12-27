package stationtui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// deviceFields are the preferences this interface has. The others of the file belong to the interface of a host and stay.
var deviceFields = []kittui.FieldID{uiprefs.FieldTheme, uiprefs.FieldLanguage, uiprefs.FieldNavigation, uiprefs.FieldIcons, uiprefs.FieldMouse, uiprefs.FieldFooter}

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
	form, err := kittui.NewForm(kittui.FormSpec{Fields: fields, Keys: tuiparts.FormKeys(), Buttons: []kittui.FormButton{
		{Action: kittui.ActionSave, Label: tuiparts.TextKeySave, Primary: true}, {Action: kittui.ActionBack, Label: kittui.TextKeyDiscard}}}, m.keys.Page(onGeneral), m.text)
	if err == nil {
		m.general = form
	}
	return err
}

// generalAnswer runs what the form reported.
func (m *model) generalAnswer(act kittui.ActionID) tea.Cmd {
	switch act {
	case kittui.ActionSave:
		return m.saveGeneral()
	case kittui.ActionBack:
		if !m.general.Changed() {
			m.move(act)
			return nil
		}
		m.openDialog(kittui.DialogSpec{Title: textTitleDiscard, Question: m.text.Lookup(textAskDiscard), Consequence: m.text.Lookup(textWhatDiscard),
			Answers: []kittui.Answer{{Action: tuiparts.ActYes, Label: textAnswerDiscard}, {Action: tuiparts.ActNo, Label: tuiparts.TextAnswerCancel}},
			Default: tuiparts.ActNo, Danger: tuiparts.ActYes}, func(answer kittui.ActionID) (tea.Cmd, bool) {
			if answer == tuiparts.ActYes {
				m.failed(m.buildGeneral())
				m.move(kittui.ActionBack)
			}
			return nil, true
		})
	}
	return nil
}

// saveGeneral writes the values and puts them in force. Nothing changes unless the write succeeded.
func (m *model) saveGeneral() tea.Cmd {
	t := m.text
	if m.SavePrefs == nil {
		m.general.SetProblems([]kittui.FormProblem{{Cause: t.Lookup(textGeneralCannotSave)}})
		return nil
	}
	schema, err := PrefsSchema()
	if err != nil {
		m.failed(err)
		return nil
	}
	next, problems := uiprefs.Settings{Schema: schema}.Take(m.prefs, m.general.Values(), t)
	if len(problems) > 0 {
		m.general.SetProblems(problems)
		return nil
	}
	if err := m.SavePrefs(next); err != nil {
		m.general.SetProblems([]kittui.FormProblem{{Cause: t.Lookup(textGeneralSaveFailed, err.Error())}})
		return nil
	}
	focused := m.general.Focused()
	m.prefs = next
	if err := m.rebuildText(); err != nil {
		m.failed(err)
		return nil
	}
	m.general.Focus(focused)
	m.say(kittui.MessageResult, m.text.Lookup(textGeneralSaved))
	m.restyle()
	return m.askColors()
}
