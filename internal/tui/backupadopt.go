package tui

import (
	"encoding/json"
	"errors"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/backupforeign"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// Taking over a backup that was found asks in three forms: which backup, its new name and kind; then the access of the
// repository, as for a new target; then the key the repository has used so far, typed once and never shown. Then
// comes the question of the change, which hands the key and the access to `host apply` on standard input.

var errNoStart = errors.New("the start time of the backup place is not readable")

// foundTool is the tool of the target that takes over the backup found: borg for borg and borgmatic, restic for restic
// and resticprofile; "" for none or one qhost cannot take over.
func foundTool(f *backupforeign.Finding) string {
	if f == nil {
		return ""
	}
	tool, _ := hostchange.AdoptTool(f.Tool)
	return string(tool)
}

// borgKindProblem is a kind that borg cannot reach: for a new target the tool is wrong, for a backup taken over, whose
// tool comes from the backup, the kind.
func (m *Model) borgKindProblem(k formKind) kittui.FormProblem {
	if k == formBackupAdopt {
		return m.bad("kind", textProblemBkfBorgKind)
	}
	return m.bad("tool", textProblemBkBorgKind)
}

// chosenForeign is the backup that was found with the id; nil if none.
func (m *Model) chosenForeign(id string) *backupforeign.Finding {
	for _, f := range m.bk.reg.foreign.Findings {
		if f.ID == id {
			return &f
		}
	}
	return nil
}

// openBackupAdopt opens the choice of the backup to take over; without one, or while qhost runs a backup itself, it
// says why not instead.
func (m *Model) openBackupAdopt() tea.Cmd {
	t, r := m.text, &m.bk.reg
	switch {
	case !m.bk.read || !r.read:
		m.warn(t.Lookup(textBkrReading))
		return nil
	case len(r.foreign.Findings) == 0:
		m.warn(t.Lookup(textBkfNone))
		return nil
	case r.res.Enabled:
		m.warn(t.Lookup(textBkfIsOn))
		return nil
	case r.placeProblem != "":
		m.warn(t.Lookup(textBkrNoPlaceWarn, r.placeProblem))
		return nil
	}
	var choices []kittui.Choice
	for _, f := range r.foreign.Findings {
		choices = append(choices, kittui.Choice{ID: kittui.ChoiceID(f.ID),
			Label: dataLabel(t.Lookup(textBkfChoice, f.ID, f.Tool, t.Lookup(foreignTriggerTexts[f.Trigger]), f.Source))})
	}
	f := m.newSettingsForm(formBackupAdopt, textTitleBkAdopt, append([]kittui.FormField{
		choiceField("found", textFieldBkfFound, textHintBkfFound, choices, "")}, backupNameKindFields()...))
	if f != nil {
		f.form.SetLead(textLeadBkAdopt)
	}
	return m.openForm(f)
}

func (m *Model) backupAdoptKeyForm(d backupDraft) *settingsForm {
	f := m.newSettingsForm(formBackupAdoptKey, textTitleBkAdoptKey, []kittui.FormField{
		maskedField("key", textFieldBkfKey, textHintBkfKey)})
	if f != nil {
		f.form.SetLead(textLeadBkAdoptKey)
		f.titleArg, f.bk = d.name, &d
	}
	return f
}

// submitBackupAdoptKey checks the key as the action will, then asks the change. The form closes with the question.
func (m *Model) submitBackupAdoptKey(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	d, t, r := f.bk, m.text, &m.bk.reg
	in := backuptarget.Input{Key: v["key"].Text, Access: d.access}
	secret, err := json.Marshal(in)
	if err == nil {
		_, err = backuptarget.ParseExistingInput(secret)
	}
	start, ok := r.startMinutes()
	if err != nil || !ok {
		zeroAll(secret)
		if err == nil {
			err = errNoStart
		}
		f.problem(err.Error(), t.Lookup(textFormFix))
		return nil
	}
	args := hostchange.BackupAdoptArgs(*d.found, d.name, r.place.Days, start, r.zone, d.target)
	a := hostAsk{id: hostchange.ActionBackupAdopt, args: args, secret: secret,
		mask: append(in.Secrets(), secretLines([]byte(d.access.PrivateKey))...),
		question: t.Lookup(textAskBkAdopt, d.found.ID, d.found.Tool, t.Lookup(foreignTriggerTexts[d.found.Trigger]), d.found.Source,
			d.name, kittui.Escape(d.target.Repository()), r.placeText()),
		note: t.Lookup(textNoteBkAdopt),
		then: func(bool) tea.Cmd { return tea.Batch(m.readBackupRegular(), m.readBackupTargets()) }}
	if m.askHost(a, f) {
		m.dropForm()
	}
	return nil
}
