package tui

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"golang.org/x/crypto/ssh"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// Users are created, changed and deleted on System > Users with a, e (or enter) and x. Each form collects one
// change and checks what it can before anything leaves the form; the confirmation follows, and the root command
// checks it all again.

// Limits the root actions enforce too; checking them here only saves a round through sudo.
const (
	maxFormSecret = 256
	maxFormKeys   = 16
)

// The forms of the users page.
const (
	formUserCreate    formKind = formProposalSecrets + 1
	formUserGroups    formKind = formUserCreate + 1
	formUserSecret    formKind = formUserGroups + 1
	formUserKeyAdd    formKind = formUserSecret + 1
	formUserKeyRemove formKind = formUserKeyAdd + 1
	formUserDelete    formKind = formUserKeyRemove + 1
)

// The fields of the user forms. The masked fields carry neutral names; their values are read once, when the
// person saves.
const (
	fieldUserName   = "name"
	fieldUserFirst  = "first"
	fieldUserRepeat = "repeat"
	fieldUserAdmin  = "admin"
	fieldUserDocker = "docker"
	fieldUserGroups = "groups"
	fieldUserKeys   = "keys"
	fieldUserMust   = "must"
	fieldUserKeyOf  = "fingerprint"
	fieldUserHome   = "home"
)

// The values of the yes and no choices of the user forms.
const (
	choiceYes = "yes"
	choiceNo  = "no"
)

// userForm is what a form of the users page is about: the user and, for the groups form, whether it adds.
type userForm struct {
	user hostadmin.User
	add  bool
}

// accountName is the user and group name the root actions accept.
var accountName = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)

func yesNoChoices() []kittui.Choice {
	return []kittui.Choice{choice(choiceNo, textNo), choice(choiceYes, textYes)}
}

func choiceField(id string, label, hint kittui.TextID, choices []kittui.Choice, value string) kittui.FormField {
	return kittui.FormField{ID: kittui.FieldID(id), Kind: kittui.FieldChoice, Label: label, Hint: hint, Choices: choices,
		Value: kittui.FormValue{Choice: kittui.ChoiceID(value)}}
}

// dataLabel turns a name of the host into a choice label: the catalog has no text for it, so it stands as it is,
// with no brace a key placeholder could take.
func dataLabel(s string) kittui.TextID {
	return kittui.TextID(strings.NewReplacer("{", "(", "}", ")").Replace(s))
}

// groupChoices are the further groups a user may be put into, by name: existing and without a switch of their
// own. A new user gets only regular groups.
func (m *Model) groupChoices(withSystem bool, skip func(string) bool) []kittui.Choice {
	var names []string
	for _, g := range m.sys.groups {
		if (withSystem || !g.System) && !fixedGroup(g.Name) && accountName.MatchString(g.Name) && (skip == nil || !skip(g.Name)) {
			names = append(names, g.Name)
		}
	}
	slices.Sort(names)
	choices := make([]kittui.Choice, len(names))
	for i, n := range names {
		choices[i] = kittui.Choice{ID: kittui.ChoiceID(n), Label: dataLabel(n)}
	}
	return choices
}

func (m *Model) userForm(kind formKind, title kittui.TextID, ctx userForm, fields []kittui.FormField) *settingsForm {
	f := m.newSettingsForm(kind, title, fields)
	if f != nil {
		f.user = &ctx
	}
	return f
}

// --- create ---

func (m *Model) userCreateForm() *settingsForm {
	fields := []kittui.FormField{
		textField(fieldUserName, textFieldUserName, textHintUserName, ""),
		maskedField(fieldUserFirst, textFieldInitial, textHintInitial),
		maskedField(fieldUserRepeat, textFieldRepeat, textHintRepeat),
		choiceField(fieldUserAdmin, textFieldAdmin, textHintAdmin, yesNoChoices(), choiceNo),
		choiceField(fieldUserDocker, textFieldDocker, textHintDocker, yesNoChoices(), choiceNo),
	}
	if groups := m.groupChoices(false, nil); len(groups) > 0 {
		fields = append(fields, kittui.FormField{ID: fieldUserGroups, Kind: kittui.FieldMultiple, Label: textFieldGroups,
			Hint: textHintGroups, Choices: groups})
	}
	fields = append(fields, kittui.FormField{ID: fieldUserKeys, Kind: kittui.FieldMaskedBlock, Label: textFieldKeys, Hint: textHintKeys})
	f := m.userForm(formUserCreate, textTitleNewUser, userForm{}, fields)
	if f != nil {
		f.form.SetLead(textLeadNewUser)
	}
	return f
}

// secretProblems checks the two entries of a password pair.
func (m *Model) secretProblems(first, repeat string) []kittui.FormProblem {
	switch {
	case first == "":
		return []kittui.FormProblem{m.bad(fieldUserFirst, textProblemSecretEmpty)}
	case len(first) > maxFormSecret || !utf8.ValidString(first) || strings.ContainsFunc(first, func(r rune) bool { return r < 0x20 || r == 0x7f }):
		return []kittui.FormProblem{m.bad(fieldUserFirst, textProblemSecretBad, maxFormSecret)}
	case first != repeat:
		return []kittui.FormProblem{m.bad(fieldUserRepeat, textProblemSecretMismatch)}
	}
	return nil
}

// parseKeys checks the public keys of a block, one per line, the way the root action does: a public key in
// authorized_keys format without options. Blank lines are left out.
func parseKeys(block string) (lines []string, problem kittui.TextID) {
	seen := map[string]bool{}
	for _, l := range strings.Split(strings.ReplaceAll(block, "\r\n", "\n"), "\n") {
		if l = strings.TrimSpace(l); l == "" {
			continue
		}
		pub, _, options, rest, err := ssh.ParseAuthorizedKey([]byte(l))
		if err != nil || len(rest) > 0 || len(options) > 0 {
			return nil, textProblemKeyBad
		}
		fp := ssh.FingerprintSHA256(pub)
		if seen[fp] {
			return nil, textProblemKeyTwice
		}
		seen[fp] = true
		lines = append(lines, l)
	}
	if len(lines) > maxFormKeys {
		return nil, textProblemKeysMax
	}
	return lines, ""
}

func (m *Model) submitUserCreate(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	name := strings.TrimSpace(v[fieldUserName].Text)
	var ps []kittui.FormProblem
	switch _, exists := m.findUser(name); {
	case !accountName.MatchString(name) || name == "root":
		ps = append(ps, m.bad(fieldUserName, textProblemUserName))
	case exists:
		ps = append(ps, m.bad(fieldUserName, textProblemUserTaken))
	}
	ps = append(ps, m.secretProblems(v[fieldUserFirst].Text, v[fieldUserRepeat].Text)...)
	keys, problem := parseKeys(v[fieldUserKeys].Text)
	if problem != "" {
		ps = append(ps, m.bad(fieldUserKeys, problem, maxFormKeys))
	}
	if len(ps) > 0 {
		f.problems(ps...)
		return nil
	}
	admin, docker := v[fieldUserAdmin].Choice == choiceYes, v[fieldUserDocker].Choice == choiceYes
	args := []string{name}
	if admin {
		args = append(args, "admin")
	}
	if docker {
		args = append(args, "docker")
	}
	var risky bool
	for _, g := range v[fieldUserGroups].Selected {
		args = append(args, "group="+string(g))
		risky = risky || m.systemGroup(string(g))
	}
	secret, err := json.Marshal(hostchange.CreateInput{Password: v[fieldUserFirst].Text, Keys: keys})
	if err != nil {
		f.problem(err.Error(), m.text.Lookup(textFormFix))
		return nil
	}
	a := hostAsk{id: hostchange.ActionUserCreate, args: args, secret: secret, mask: [][]byte{[]byte(v[fieldUserFirst].Text)},
		question: m.text.Lookup(textAskCreateUser, name)}
	if admin || docker {
		a.note = m.text.Lookup(textHostPowerNote)
	}
	if risky {
		a.risk = m.text.Lookup(textRiskGroup)
	}
	if m.askHost(a, f) {
		m.dropForm()
	}
	return nil
}

// fixedGroup is a group with a switch of its own, never one of the further groups.
func fixedGroup(name string) bool {
	return name == hostadmin.GroupAdmin || name == hostadmin.GroupDocker || name == hostadmin.GroupQhost
}

// furtherGroupsOf are the groups of a user besides its primary group and the groups of the switches.
func furtherGroupsOf(u hostadmin.User) []string {
	var gs []string
	for _, g := range u.Groups {
		if g != u.PrimaryGroup && !fixedGroup(g) {
			gs = append(gs, g)
		}
	}
	slices.Sort(gs)
	return gs
}

// adminText is the Admin cell: an administrator without the group qhost has no access to qhost yet.
func (m *Model) adminText(u hostadmin.User) string {
	switch {
	case u.Admin && !u.Enabled:
		return m.text.Lookup(textAdminNoAccess)
	case u.Admin:
		return m.text.Lookup(textYes)
	}
	return m.text.Lookup(textNo)
}

// loginText says whether the account can log in; only root can read it.
func (m *Model) loginText(u hostadmin.User) string {
	switch {
	case u.Locked == nil:
		return m.text.Lookup(textLoginUnknown)
	case *u.Locked:
		return m.text.Lookup(textLoginLocked)
	case u.Expired != nil && *u.Expired:
		return m.text.Lookup(textLoginExpired)
	}
	return m.text.Lookup(textLoginActive)
}
