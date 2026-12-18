package tui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// The setup from a shipped profile: once an administrator exists, the person picks the base and a role that come in the
// binary, and the page shows the same overview as for a file, with one confirmation. A shipped profile holds no
// administrator, key or password, so nothing is asked for beyond the choice.

const (
	formFsProfile formKind = 925

	fieldFsBase = "profilebase"
	fieldFsRole = "profilerole"
	choiceNone  = "none"
)

// fsProfileOK says a shipped profile can be chosen in this phase: an administrator exists and this login has a step to
// run or none is left.
func (m *Model) fsProfileOK(p setupPhase) bool {
	switch p {
	case setupStep, setupOffer, setupDone:
		return m.sec.setup.file == nil
	}
	return false
}

// fsProfileChoices are the shipped profiles of one layer, after the choice for none.
func fsProfileChoices(l profile.Layer) []kittui.Choice {
	out := []kittui.Choice{choice(choiceNone, textFsProfileNone)}
	for _, p := range profile.ShippedProfiles() {
		if p.Layer == l {
			out = append(out, choice(p.Name, kittui.TextID("fs.profile."+p.Name)))
		}
	}
	return out
}

// fsProfileForm asks for the base and the role.
func (m *Model) fsProfileForm() tea.Cmd {
	base := profile.ShippedProfiles()[0].Name
	f := m.newSettingsForm(formFsProfile, textTitleFsProfile, []kittui.FormField{
		choiceField(fieldFsBase, textFieldFsBase, textHintFsBase, fsProfileChoices(profile.LayerBase), base),
		choiceField(fieldFsRole, textFieldFsRole, textHintFsRole, fsProfileChoices(profile.LayerRole), choiceNone)})
	if f != nil {
		f.form.SetLead(textLeadFsProfile)
	}
	return m.openForm(f)
}

func (m *Model) submitFsProfile(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	base, role := string(v[fieldFsBase].Choice), string(v[fieldFsRole].Choice)
	if base == choiceNone {
		base = ""
	}
	if role == choiceNone {
		role = ""
	}
	if base == "" && role == "" {
		f.problem(m.text.Lookup(textProblemFsProfile), m.text.Lookup(textFormFix))
		return nil
	}
	data, err := profile.ShippedSetup(base, role)
	if err != nil {
		f.problem(err.Error(), m.text.Lookup(textFormFix))
		return nil
	}
	m.dropForm()
	m.sec.setup.profile = true
	return m.fsPlanFile(data)
}

// fsTitle is the title of the overview: a setup file or a shipped profile, whichever the page works on.
func (m *Model) fsTitle() kittui.TextID {
	if m.sec.setup.profile {
		return textTitleFsProfile
	}
	return textTitleFsFile
}

// fsWording picks the sentence for a setup file or for a shipped profile, whichever the page works on.
func (m *Model) fsWording(file, shipped kittui.TextID) string {
	if m.sec.setup.profile {
		return m.text.Lookup(shipped)
	}
	return m.text.Lookup(file)
}
