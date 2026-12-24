package tui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// The inputs of a step of a profile: its public keys, shown in the confirmation, and the initial password of a new
// administrator, which a person enters in a masked form.

const formProfilePassword formKind = 997

func profileStep(s control.ProfileStep) profile.Step {
	return profile.Step{Action: s.Action, Args: s.Args, Keys: s.Keys, Password: s.Password, Port: (*profile.PortUse)(s.Port)}
}

// stepKeyLines names the user and each key of the step by comment and fingerprint.
func (m *Model) stepKeyLines(s control.ProfileStep) []kittui.DialogLine {
	var out []kittui.DialogLine
	for _, line := range s.Keys {
		k, err := hostchange.ParseKey(line)
		if err != nil {
			continue
		}
		out = append(out, kittui.DialogLine{Text: m.text.Lookup(textDriftKey, s.Args[0],
			kittui.Escape(k.Type+" "+k.Comment), k.Fingerprint)})
	}
	return out
}

func (m *Model) openDriftPassword(b profile.Source, step control.ProfileStep) {
	f := m.newSettingsForm(formProfilePassword, textTitleDriftPassword, []kittui.FormField{
		maskedField(fieldUserFirst, textFieldInitial, textHintInitial),
		maskedField(fieldUserRepeat, textFieldRepeat, textHintRepeat),
	})
	if f == nil {
		return
	}
	m.set.profilePage.pending, m.set.profilePage.from = step, b
	f.form.SetLead(textLeadDriftPassword)
	m.openForm(f)
}

func (m *Model) submitDriftPassword(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	password := v[fieldUserFirst].Text
	if ps := m.secretProblems(password, v[fieldUserRepeat].Text); len(ps) > 0 {
		f.problems(ps...)
		return nil
	}
	p := m.set.profilePage
	if m.askDriftStep(p.from, p.pending, password, f) {
		m.dropForm()
	}
	return nil
}

const (
	textDriftKey           kittui.TextID = "drift.key"
	textDriftAdminMissing  kittui.TextID = "drift.admin.missing"
	textDriftAdminRight    kittui.TextID = "drift.admin.right"
	textDriftAdminKey      kittui.TextID = "drift.admin.key"
	textDriftAdminByHand   kittui.TextID = "drift.admin.byhand"
	textTitleDriftPassword kittui.TextID = "title.driftpassword"
	textLeadDriftPassword  kittui.TextID = "lead.driftpassword"
)

func profileAdminEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textDriftKey:           "SSH key of %s: %s %s",
		textDriftAdminMissing:  "administrator %s is missing",
		textDriftAdminRight:    "%s has no administrator rights",
		textDriftAdminKey:      "SSH key %s is missing",
		textDriftAdminByHand:   "administrator %s is set up by hand",
		textTitleDriftPassword: "New administrator",
		textLeadDriftPassword:  "The password serves sudo. It must be changed at the first login.",
	}
}

func profileAdminGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textDriftKey:           "SSH-Schlüssel von %s: %s %s",
		textDriftAdminMissing:  "Administrator %s fehlt",
		textDriftAdminRight:    "%s hat keine Admin-Rechte",
		textDriftAdminKey:      "SSH-Schlüssel %s fehlt",
		textDriftAdminByHand:   "Administrator %s wird von Hand eingerichtet",
		textTitleDriftPassword: "Neuer Administrator",
		textLeadDriftPassword:  "Das Passwort dient sudo. Bei der ersten Anmeldung muss es geändert werden.",
	}
}
