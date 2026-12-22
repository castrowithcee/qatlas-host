package tui

import (
	"encoding/json"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/backupforeign"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// A target is set up in three forms: its name and kind, then its address and access, then its key. The last form
// shows the key of the backups once and refuses to go on until the person types its last group back; only then
// comes the question of the change, which hands the key, the confirmation and the access to `host apply` on standard
// input. Leaving a form drops all of it, and the next attempt makes a new key.

const (
	formBackupTarget formKind = 910
	formBackupAccess formKind = 911
	formBackupKey    formKind = 912
	// formBackupAdopt and formBackupAdoptKey take over a backup that was found: its choice, name and kind, then the key
	// the repository has used so far, typed once.
	formBackupAdopt    formKind = 919
	formBackupAdoptKey formKind = 920
)

// The choices of the first form beyond the kinds themselves: SFTP is offered once for each way to log in.
const (
	bkChoiceSFTPKey      = "sftp-key"
	bkChoiceSFTPPassword = "sftp-password"
)

// borgKinds are the kinds of target borg can keep a repository on.
var borgKinds = map[backuptarget.Kind]bool{backuptarget.KindLocal: true, backuptarget.KindSFTP: true}

// newBackupKey makes the key of the backups; tests replace it with a fixed placeholder.
var newBackupKey = backuptarget.NewKey

// backupDraft is what the forms of a new target collected. key is the key the last form shows; it lives only as long
// as that form.
type backupDraft struct {
	name, choice, tool string
	target             backuptarget.Target
	access             backuptarget.Access
	key                string
	// found is the backup that is taken over; nil for a new target.
	found *backupforeign.Finding
	// existing says the repository exists and its key is asked for.
	existing bool
}

// backupChoice is how a choice of the first form maps to a target: its kind and login, the fields that are settings
// of the target and the fields that must not be empty.
type backupChoice struct {
	kind               backuptarget.Kind
	auth               string
	settings, required []string
}

var backupChoices = map[string]backupChoice{
	string(backuptarget.KindLocal): {backuptarget.KindLocal, "", []string{"path"}, []string{"path"}},
	bkChoiceSFTPKey: {backuptarget.KindSFTP, backuptarget.AuthKey, []string{"host", "port", "user", "path"},
		[]string{"host", "user", "path", "private_key"}},
	bkChoiceSFTPPassword: {backuptarget.KindSFTP, backuptarget.AuthPassword, []string{"host", "port", "user", "path"},
		[]string{"host", "user", "path", "password"}},
	string(backuptarget.KindS3): {backuptarget.KindS3, "", []string{"endpoint", "bucket", "path"},
		[]string{"endpoint", "bucket", "key_id", "secret_key"}},
	string(backuptarget.KindREST): {backuptarget.KindREST, "", []string{"url", "user"}, []string{"url"}},
}

// backupNameKindFields are the name and kind of a target, the fields of the first form.
func backupNameKindFields() []kittui.FormField {
	return []kittui.FormField{
		textField("name", textFieldName, textHintBkName, ""),
		{ID: "kind", Kind: kittui.FieldChoice, Label: textFieldBkKind, Hint: textHintBkKind, Choices: []kittui.Choice{
			choice(string(backuptarget.KindLocal), textBkChoiceLocal), choice(bkChoiceSFTPKey, textBkChoiceSFTPKey),
			choice(bkChoiceSFTPPassword, textBkChoiceSFTPPassword), choice(string(backuptarget.KindS3), textBkChoiceS3),
			choice(string(backuptarget.KindREST), textBkChoiceREST)}},
	}
}

// backupToolField chooses the tool of a new target.
func backupToolField() kittui.FormField {
	return kittui.FormField{ID: "tool", Kind: kittui.FieldChoice, Label: textFieldBkTool, Hint: textHintBkTool, Choices: []kittui.Choice{
		choice(string(backuptarget.ToolRestic), textBkToolRestic), choice(string(backuptarget.ToolBorg), textBkToolBorg)}}
}

func (m *Model) backupTargetForm() *settingsForm {
	f := m.newSettingsForm(formBackupTarget, textTitleBkTarget, append(backupNameKindFields(), backupToolField(), backupRepoField()))
	if f != nil {
		f.form.SetLead(textLeadBkTarget)
	}
	return f
}

// backupAccessFields are the fields of the second form for a choice of the first; secrets are masked.
func backupAccessFields(choice string) []kittui.FormField {
	server := []kittui.FormField{textField("host", textFieldBkServer, textHintBkServer, ""), textField("port", textFieldPort, textHintBkPort, "22"),
		textField("user", textFieldUser, textHintBkSFTPUser, ""), textField("path", textFieldBkRemotePath, textHintBkRemotePath, "")}
	switch choice {
	case string(backuptarget.KindLocal):
		return []kittui.FormField{textField("path", textFieldBkFolder, textHintBkFolder, "")}
	case bkChoiceSFTPKey:
		return append(server, kittui.FormField{ID: "private_key", Kind: kittui.FieldMaskedBlock, Label: textFieldBkPrivateKey, Hint: textHintBkPrivateKey})
	case bkChoiceSFTPPassword:
		return append(server, maskedField("password", textFieldPassword, textHintBkSFTPPassword))
	case string(backuptarget.KindS3):
		return []kittui.FormField{textField("endpoint", textFieldBkEndpoint, textHintBkEndpoint, ""),
			textField("bucket", textFieldBkBucket, textHintBkBucket, ""), textField("path", textFieldBkPrefix, textHintBkPrefix, ""),
			maskedField("key_id", textFieldBkKeyID, textHintBkKeyID), maskedField("secret_key", textFieldBkSecretKey, textHintBkSecretKey)}
	}
	return []kittui.FormField{textField("url", textFieldBkURL, textHintBkURL, ""), textField("user", textFieldUser, textHintBkRESTUser, ""),
		maskedField("password", textFieldPassword, textHintBkRESTPassword)}
}

func (m *Model) backupAccessForm(d backupDraft) *settingsForm {
	f := m.newSettingsForm(formBackupAccess, textTitleBkAccess, backupAccessFields(d.choice))
	if f != nil {
		f.form.SetLead(textLeadBkAccess)
		f.titleArg, f.bk = d.name, &d
	}
	return f
}

func (m *Model) backupKeyForm(d backupDraft) *settingsForm {
	f := m.newSettingsForm(formBackupKey, textTitleBkKey, []kittui.FormField{
		{ID: "key", Kind: kittui.FieldReadOnly, Label: textFieldBkKey, Value: kittui.FormValue{Text: d.key}},
		textField("confirm", textFieldBkConfirm, textHintBkConfirm, ""),
	})
	if f != nil {
		f.form.SetLead(textLeadBkKey)
		f.titleArg, f.bk = d.name, &d
	}
	return f
}

func (m *Model) submitBackupForm(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	switch f.kind {
	case formBackupTarget, formBackupAdopt:
		return m.submitBackupTarget(f, v)
	case formBackupAdoptKey:
		return m.submitBackupAdoptKey(f, v)
	case formBackupAttachKey:
		return m.submitBackupAttachKey(f, v)
	case formBackupAccess:
		return m.submitBackupAccess(f, v)
	case formBackupEnable:
		return m.submitBackupEnable(f, v)
	case formBackupRestore:
		return m.submitBackupRestore(f, v)
	case formBackupCompare:
		return m.submitBackupCompare(v)
	case formBackupRestoreStack:
		return m.submitBackupRestoreStack(f, v)
	case formBackupExport:
		return m.submitBackupExport(f, v)
	case formBackupImport:
		return m.submitBackupImport(f, v)
	case formGuideVault:
		return m.submitGuideVault(f, v)
	case formBackupImportPick:
		return m.submitBackupImportPick(f, v)
	}
	return m.submitBackupKey(f, v)
}

func (m *Model) submitBackupTarget(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	name, tool := strings.TrimSpace(v["name"].Text), string(v["tool"].Choice)
	var found *backupforeign.Finding
	if f.kind == formBackupAdopt {
		found = m.chosenForeign(string(v["found"].Choice))
		tool = foundTool(found)
	}
	switch _, taken := m.bk.st.Targets[name]; {
	case f.kind == formBackupAdopt && tool == "":
		f.problems(m.bad("found", textProblemBkfChoose))
	case !backuptarget.ValidName(name):
		f.problems(m.bad("name", textProblemBkName))
	case taken:
		f.problems(m.bad("name", textProblemBkTaken))
	case backuptarget.Tool(tool) == backuptarget.ToolBorg && !borgKinds[backupChoices[string(v["kind"].Choice)].kind]:
		f.problems(m.borgKindProblem(f.kind))
	default:
		return m.openForm(m.backupAccessForm(backupDraft{name: name, choice: string(v["kind"].Choice), tool: tool, found: found,
			existing: v["repository"].Choice == bkRepoExisting}))
	}
	return nil
}

// backupSettings are the settings of a target of the choice c with the tool and the texts of the access form.
func backupSettings(tool string, c backupChoice, text func(string) string) []string {
	var settings []string
	if tool == string(backuptarget.ToolBorg) {
		settings = append(settings, "tool=borg")
	}
	if c.auth != "" {
		settings = append(settings, "auth="+c.auth)
	}
	for _, id := range c.settings {
		if s := text(id); s != "" {
			settings = append(settings, id+"="+s)
		}
	}
	return settings
}

// submitBackupAccess checks the target and its access as the action will, then makes the key and shows it, or asks for
// the key of a repository that exists.
func (m *Model) submitBackupAccess(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	d := *f.bk
	c := backupChoices[d.choice]
	text := func(id string) string { return strings.TrimSpace(v[kittui.FieldID(id)].Text) }
	var ps []kittui.FormProblem
	for _, id := range c.required {
		if text(id) == "" {
			ps = append(ps, m.bad(id, textProblemRequired))
		}
	}
	if c.kind == backuptarget.KindREST && text("user") == "" && v["password"].Text != "" {
		ps = append(ps, m.bad("password", textProblemPasswordNoUser))
	}
	if len(ps) > 0 {
		f.problems(ps...)
		return nil
	}
	target, err := backuptarget.ParseArgs(string(c.kind), backupSettings(d.tool, c, text))
	if err != nil {
		f.problem(err.Error(), m.text.Lookup(textFormFix))
		return nil
	}
	d.target = target
	d.access = backuptarget.Access{Password: v["password"].Text, PrivateKey: v["private_key"].Text, KeyID: v["key_id"].Text,
		SecretKey: v["secret_key"].Text}
	content, err := backuptarget.AccessContent(target, d.access)
	clear(content)
	if err == nil && d.found == nil && !d.existing {
		d.key, err = newBackupKey()
	}
	if err != nil {
		f.problem(err.Error(), m.text.Lookup(textFormFix))
		return nil
	}
	switch {
	case d.found != nil:
		return m.openForm(m.backupAdoptKeyForm(d))
	case d.existing:
		return m.openForm(m.backupAttachKeyForm(d))
	}
	return m.openForm(m.backupKeyForm(d))
}

// submitBackupKey goes on only with the last group of the key typed back, then asks the change. The form closes with
// the question, and with it the key on the screen.
func (m *Model) submitBackupKey(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	d := f.bk
	typed := strings.TrimSpace(v["confirm"].Text)
	if typed != backuptarget.ConfirmPart(d.key) {
		f.problems(m.bad("confirm", textProblemBkConfirm))
		return nil
	}
	in := backuptarget.Input{Key: d.key, Confirm: typed, Access: d.access}
	secret, err := json.Marshal(in)
	if err != nil {
		f.problem(err.Error(), m.text.Lookup(textFormFix))
		return nil
	}
	a := hostAsk{id: hostchange.ActionBackupAddTarget, args: append([]string{d.name}, d.target.Args()...), secret: secret,
		mask:     append(in.Secrets(), secretLines([]byte(d.access.PrivateKey))...),
		question: m.text.Lookup(textAskBkAdd, d.name, kittui.Escape(d.target.Repository()), d.target.Program()),
		then:     func(bool) tea.Cmd { return tea.Batch(m.readBackupTargets(), m.refreshGuide()) }}
	if m.askHost(a, f) {
		m.dropForm()
	}
	return nil
}
