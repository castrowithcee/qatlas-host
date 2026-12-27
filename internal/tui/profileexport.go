package tui

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/userfile"
)

// The Profiles page prints this host as a profile: `sudo qhost profile export` reads it and changes nothing, the sheet
// shows the result, and saving writes it for the person who operates the interface.

const (
	formProfileExportAdmin formKind = 965
	formProfileExportSave  formKind = 966
)

const actProfileExport kittui.ActionID = "profileexport"

func profileExportKeys() []kittui.Action {
	return []kittui.Action{act(actProfileExport, kittui.LevelLetter, textKeyProfileExport, "X")}
}

// profileOperator is who the saved file belongs to; tests replace it.
var profileOperator = func() (userfile.Person, error) { return userfile.Operator(userfile.Env{}) }

// exportAsRoot reads the profile of this host through sudo, with admin as its administrator or "" for the one the
// command finds.
func (m *Model) exportAsRoot(admin string) tea.Cmd {
	args := []string{"profile", "export", "--output", "json"}
	if admin != "" {
		args = append(args, "--admin", admin)
	}
	return m.runSudo(args, func(r sudoRun) tea.Cmd {
		var res struct {
			Profile string   `json:"profile"`
			Admins  []string `json:"admins"`
		}
		switch ok := r.decode(&res); {
		case ok && res.Profile != "":
			m.msgs.Settle("profile.export")
			m.showProfileExport(res.Profile)
		case ok && len(res.Admins) > 0 && admin == "":
			return m.openForm(m.exportAdminForm(res.Admins))
		default:
			m.failAs("profile.export", r.problem)
		}
		return nil
	})
}

func (m *Model) exportAdminForm(admins []string) *settingsForm {
	var choices []kittui.Choice
	for _, a := range admins {
		choices = append(choices, kittui.Choice{ID: kittui.ChoiceID(a), Text: kittui.Escape(a)})
	}
	f := m.newSettingsForm(formProfileExportAdmin, textTitleProfileExportAdmin,
		[]kittui.FormField{choiceField("admin", textFieldProfileAdmin, textHintProfileAdmin, choices, admins[0])})
	if f != nil {
		f.form.SetLead(textLeadProfileAdmin)
	}
	return f
}

func (m *Model) submitExportAdmin(v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	m.dropForm()
	return m.exportAsRoot(string(v["admin"].Choice))
}

// showProfileExport shows the profile; its comments at the top name what it does not carry.
func (m *Model) showProfileExport(text string) {
	t := m.text
	body := func(width int) []string { return m.offeredLines(text, width) }
	answers := []kittui.Answer{{Action: actYes, Label: textAnswerProfileSave}, {Action: actNo, Label: textAnswerClose}}
	m.askSheet(textTitleProfileExport, t.Lookup(textAskProfileExport), t.Lookup(textWhatProfileExport), body, answers, func() tea.Cmd {
		return m.openForm(m.exportSaveForm(text))
	})
}

func (m *Model) exportSaveForm(text string) *settingsForm {
	field := pathField("file", textFieldProfileSave, textHintProfileSave, kittui.PathFiles, nil)
	if p, err := profileOperator(); err == nil {
		field.Value = kittui.FormValue{Text: filepath.Join(p.Home, "host-profile.yaml")}
	}
	f := m.newSettingsForm(formProfileExportSave, textTitleProfileSave, []kittui.FormField{field})
	if f != nil {
		f.form.SetLead(textLeadProfileSave)
		f.exported = text
	}
	return f
}

// submitExportSave writes the file. One that exists is replaced only after a question, and a link never.
func (m *Model) submitExportSave(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	t := m.text
	path := strings.TrimSpace(v["file"].Text)
	if path == "" {
		f.problems(m.bad("file", textProblemRequired))
		return nil
	}
	path, err := filepath.Abs(path)
	if err != nil {
		f.problems(m.bad("file", textProblemProfileTarget))
		return nil
	}
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		m.saveExport(f, path, false)
	case err != nil || !info.Mode().IsRegular():
		f.problems(m.bad("file", textProblemProfileTarget))
	default:
		m.askQuestion(kittui.DialogSpec{Title: textTitleProfileSave, Question: t.Lookup(textAskProfileReplaceFile, kittui.Escape(path)),
			Consequence: t.Lookup(textWhatProfileReplaceFile),
			Answers:     []kittui.Answer{{Action: actYes, Label: textAnswerProfileReplace}, {Action: actNo, Label: textAnswerCancel}}},
			func() tea.Cmd { m.saveExport(f, path, true); return nil }, func() {})
	}
	return nil
}

func (m *Model) saveExport(f *settingsForm, path string, replace bool) {
	person, err := profileOperator()
	if err == nil {
		err = person.WritePath(path, []byte(f.exported), replace)
	}
	if err != nil {
		f.problem(m.text.Lookup(textProblemProfileSave, kittui.Escape(err.Error())), m.text.Lookup(textFormFix))
		return
	}
	m.dropForm()
	m.done(m.text.Lookup(textProfileSaved, kittui.Escape(strconv.Quote(path))))
}

const (
	textKeyProfileExport        kittui.TextID = "key.profileexport"
	textTitleProfileExport      kittui.TextID = "title.profileexport"
	textAskProfileExport        kittui.TextID = "ask.profileexport"
	textWhatProfileExport       kittui.TextID = "what.profileexport"
	textAnswerProfileSave       kittui.TextID = "answer.profilesave"
	textTitleProfileExportAdmin kittui.TextID = "title.profileexportadmin"
	textLeadProfileAdmin        kittui.TextID = "lead.profileadmin"
	textFieldProfileAdmin       kittui.TextID = "field.profileadmin"
	textHintProfileAdmin        kittui.TextID = "hint.profileadmin"
	textTitleProfileSave        kittui.TextID = "title.profilesave"
	textLeadProfileSave         kittui.TextID = "lead.profilesave"
	textFieldProfileSave        kittui.TextID = "field.profilesave"
	textHintProfileSave         kittui.TextID = "hint.profilesave"
	textProblemProfileTarget    kittui.TextID = "problem.profiletarget"
	textProblemProfileSave      kittui.TextID = "problem.profilesave"
	textAskProfileReplaceFile   kittui.TextID = "ask.profilereplacefile"
	textAnswerProfileReplace    kittui.TextID = "answer.profilereplace"
	textWhatProfileReplaceFile  kittui.TextID = "what.profilereplacefile"
	textProfileSaved            kittui.TextID = "profile.saved"
)

func profileExportEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyProfileExport:        "export host",
		textTitleProfileExport:      "This host as a profile",
		textAskProfileExport:        "Save this profile to a file?",
		textWhatProfileExport:       "The comment lines at the top name what the profile does not carry. Data and secrets are a matter of the backup.",
		textAnswerProfileSave:       "Save to file",
		textTitleProfileExportAdmin: "Choose the administrator",
		textLeadProfileAdmin:        "This host has several administrators and a profile names one.",
		textFieldProfileAdmin:       "Administrator",
		textHintProfileAdmin:        "the account the profile creates on other hosts",
		textTitleProfileSave:        "Save the profile",
		textLeadProfileSave:         "The file belongs to you with mode 0600. An existing file is replaced only after a question.",
		textFieldProfileSave:        "File",
		textHintProfileSave:         "the folder must exist",
		textProblemProfileTarget:    "This is a link or no file that can be replaced. Choose another file.",
		textProblemProfileSave:      "The profile cannot be saved: %s",
		textAskProfileReplaceFile:   "The file %s exists. Replace it?",
		textAnswerProfileReplace:    "Replace",
		textWhatProfileReplaceFile:  "Its content is lost.",
		textProfileSaved:            "Profile saved to %s.",
	}
}

func profileExportGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textKeyProfileExport:        "Host ausgeben",
		textTitleProfileExport:      "Dieser Host als Profil",
		textAskProfileExport:        "Dieses Profil in einer Datei speichern?",
		textWhatProfileExport:       "Die Kommentarzeilen am Anfang nennen, was das Profil nicht enthält. Daten und Geheimnisse sind Sache des Backups.",
		textAnswerProfileSave:       "In Datei speichern",
		textTitleProfileExportAdmin: "Administrator wählen",
		textLeadProfileAdmin:        "Dieser Host hat mehrere Administratoren, ein Profil nennt einen.",
		textFieldProfileAdmin:       "Administrator",
		textHintProfileAdmin:        "das Konto, das das Profil auf anderen Hosts anlegt",
		textTitleProfileSave:        "Profil speichern",
		textLeadProfileSave:         "Die Datei gehört dir und hat die Rechte 0600. Eine vorhandene Datei wird nur nach Rückfrage ersetzt.",
		textFieldProfileSave:        "Datei",
		textHintProfileSave:         "der Ordner muss vorhanden sein",
		textProblemProfileTarget:    "Das ist eine Verknüpfung oder keine ersetzbare Datei. Wähle eine andere Datei.",
		textProblemProfileSave:      "Das Profil lässt sich nicht speichern: %s",
		textAskProfileReplaceFile:   "Die Datei %s ist vorhanden. Ersetzen?",
		textAnswerProfileReplace:    "Ersetzen",
		textWhatProfileReplaceFile:  "Ihr Inhalt geht verloren.",
		textProfileSaved:            "Profil gespeichert in %s.",
	}
}
