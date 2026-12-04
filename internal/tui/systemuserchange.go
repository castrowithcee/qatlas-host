package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// --- change ---

// The changes the choice offers, by the id of its row.
const (
	chgEnable       = "enable"
	chgAdminOn      = "admin-on"
	chgAdminOff     = "admin-off"
	chgDockerOn     = "docker-on"
	chgDockerOff    = "docker-off"
	chgAddGroups    = "add-groups"
	chgRemoveGroups = "remove-groups"
	chgSecret       = "password"
	chgAddKey       = "add-key"
	chgRemoveKey    = "remove-key"
	chgLock         = "lock"
	chgUnlock       = "unlock"
)

var changeTexts = map[string]kittui.TextID{
	chgEnable: textChgEnable, chgAdminOn: textChgAdminOn, chgAdminOff: textChgAdminOff, chgDockerOn: textChgDockerOn,
	chgDockerOff: textChgDockerOff, chgAddGroups: textChgAddGroups, chgRemoveGroups: textChgRemoveGroups,
	chgSecret: textChgSecret, chgAddKey: textChgAddKey, chgRemoveKey: textChgRemoveKey, chgLock: textChgLock,
	chgUnlock: textChgUnlock,
}

// changesFor are the changes the user offers, in a fixed order.
func (m *Model) changesFor(u hostadmin.User) []string {
	var ids []string
	if u.Admin && !u.Enabled {
		ids = append(ids, chgEnable)
	}
	if u.Admin {
		ids = append(ids, chgAdminOff)
	} else {
		ids = append(ids, chgAdminOn)
	}
	if u.Docker {
		ids = append(ids, chgDockerOff)
	} else {
		ids = append(ids, chgDockerOn)
	}
	if len(m.groupChoices(true, func(g string) bool { return g == u.PrimaryGroup || slices.Contains(u.Groups, g) })) > 0 {
		ids = append(ids, chgAddGroups)
	}
	if len(furtherGroupsOf(u)) > 0 {
		ids = append(ids, chgRemoveGroups)
	}
	ids = append(ids, chgSecret, chgAddKey)
	if u.SSHKeys == nil || len(u.SSHKeys) > 0 {
		ids = append(ids, chgRemoveKey)
	}
	// An unread lock state offers both; a password lock without the end of the account offers both too, so it
	// can be completed or released.
	fully := u.Locked != nil && *u.Locked && u.Expired != nil && *u.Expired
	clean := u.Locked != nil && !*u.Locked && (u.Expired == nil || !*u.Expired)
	if !fully {
		ids = append(ids, chgLock)
	}
	if !clean {
		ids = append(ids, chgUnlock)
	}
	return ids
}

// openChanges opens the choice of a change for the marked user.
func (m *Model) openChanges() tea.Cmd {
	u, ok := m.selectedUser()
	if !ok {
		return nil
	}
	list, err := kittui.NewList(kittui.ListSpec{Columns: []kittui.Column{{Title: textColChange}}, Keys: listKeys(),
		Search: kittui.SearchByKey, Wrap: true, Empty: textUsersEmpty}, m.keys, m.text)
	if err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
		return nil
	}
	var items []kittui.ListItem
	for _, id := range m.changesFor(u) {
		items = append(items, kittui.ListItem{ID: kittui.ItemID(id), Cells: []string{m.text.Lookup(changeTexts[id])}})
	}
	if err := list.SetItems(items); err != nil {
		m.failure = m.text.Lookup(kittui.TextError, err.Error())
		return nil
	}
	list.SetFocused(true)
	m.sys.changes, m.sys.changeFor = list, u
	m.setZone(kittui.ZoneRows)
	return nil
}

// riskOf names why a change of the user and of the groups it involves asks in red: root, a system account or a
// system group. It is empty for a change of regular accounts and groups only.
func (m *Model) riskOf(u hostadmin.User, groups []string) string {
	var parts []string
	if u.UID == 0 || u.Name == "root" {
		parts = append(parts, m.text.Lookup(textRiskRoot))
	} else if u.System {
		parts = append(parts, m.text.Lookup(textRiskAccount))
	}
	if slices.ContainsFunc(groups, m.systemGroup) {
		parts = append(parts, m.text.Lookup(textRiskGroup))
	}
	return strings.Join(parts, " ")
}

// selfGuard gives the early message of the rules the root action enforces for the person behind the interface
// and for the last administrator; empty where none applies.
func (m *Model) selfGuard(u hostadmin.User, self kittui.TextID, admin bool) string {
	if uid := m.humanUID(); uid != 0 && uid == u.UID {
		return m.text.Lookup(self)
	}
	if !admin || !u.Admin || !u.Enabled {
		return ""
	}
	for _, o := range m.sys.users {
		if o.Name != u.Name && o.Admin && o.Enabled && (o.Expired == nil || !*o.Expired) && (o.Locked == nil || !*o.Locked) {
			return ""
		}
	}
	return m.text.Lookup(textLastAdmin, u.Name)
}

// pickChange runs the change chosen for the user: a form where it needs input, else the confirmation.
func (m *Model) pickChange(id string) tea.Cmd {
	s := m.sys
	u := s.changeFor
	s.changes = nil
	t := m.text
	a := hostAsk{args: []string{u.Name}, risk: m.riskOf(u, nil)}
	switch id {
	case chgEnable:
		a.id, a.question, a.self = hostchange.ActionUserEnable, t.Lookup(textAskEnable, u.Name), u.UID == m.humanUID()
	case chgAdminOn:
		a.id, a.args, a.question, a.note = hostchange.ActionUserSetAdmin, append(a.args, "on"), t.Lookup(textAskAdminOn, u.Name), t.Lookup(textHostPowerNote)
		a.self = u.UID == m.humanUID()
	case chgAdminOff:
		if msg := m.selfGuard(u, textSelfAdmin, true); msg != "" {
			m.warn(msg)
			return nil
		}
		a.id, a.args, a.question = hostchange.ActionUserSetAdmin, append(a.args, "off"), t.Lookup(textAskAdminOff, u.Name)
		if !u.Enabled {
			a.args = append(a.args, "without-qhost")
		}
	case chgDockerOn:
		a.id, a.args, a.question, a.note = hostchange.ActionUserSetDocker, append(a.args, "on"), t.Lookup(textAskDockerOn, u.Name), t.Lookup(textHostPowerNote)
	case chgDockerOff:
		a.id, a.args, a.question = hostchange.ActionUserSetDocker, append(a.args, "off"), t.Lookup(textAskDockerOff, u.Name)
	case chgLock:
		if msg := m.selfGuard(u, textSelfLock, true); msg != "" {
			m.warn(msg)
			return nil
		}
		a.id, a.question, a.note = hostchange.ActionUserLock, t.Lookup(textAskLock, u.Name), t.Lookup(textLockStays)
	case chgUnlock:
		a.id, a.question = hostchange.ActionUserUnlock, t.Lookup(textAskUnlock, u.Name)
	case chgAddGroups, chgRemoveGroups:
		return m.openForm(m.userGroupsForm(u, id == chgAddGroups))
	case chgSecret:
		return m.openForm(m.userForm(formUserSecret, textTitleUserSecret, userForm{user: u}, []kittui.FormField{
			maskedField(fieldUserFirst, textFieldNewSecret, textHintNewSecret),
			maskedField(fieldUserRepeat, textFieldRepeat, textHintRepeat),
			choiceField(fieldUserMust, textFieldMust, textHintMust, []kittui.Choice{choice(choiceYes, textYes), choice(choiceNo, textNo)}, choiceYes),
		}))
	case chgAddKey:
		return m.openForm(m.userForm(formUserKeyAdd, textTitleAddKey, userForm{user: u}, []kittui.FormField{
			{ID: fieldUserKeys, Kind: kittui.FieldMaskedBlock, Label: textFieldKey, Hint: textHintKey},
		}))
	case chgRemoveKey:
		if u.SSHKeys == nil {
			return m.readUserKeys(u, func(u hostadmin.User) tea.Cmd { return m.openForm(m.userKeyRemoveForm(u)) })
		}
		return m.openForm(m.userKeyRemoveForm(u))
	default:
		return nil
	}
	m.askHost(a, nil)
	return nil
}

func (m *Model) userGroupsForm(u hostadmin.User, add bool) *settingsForm {
	title, label, hint := textTitleAddGroups, textFieldAddTo, textHintAddTo
	var choices []kittui.Choice
	if add {
		choices = m.groupChoices(true, func(g string) bool { return g == u.PrimaryGroup || slices.Contains(u.Groups, g) })
	} else {
		title, label, hint = textTitleRemoveGroups, textFieldRemoveFrom, textHintRemoveFrom
		for _, g := range furtherGroupsOf(u) {
			choices = append(choices, kittui.Choice{ID: kittui.ChoiceID(g), Label: dataLabel(g)})
		}
	}
	return m.userForm(formUserGroups, title, userForm{user: u, add: add}, []kittui.FormField{
		{ID: fieldUserGroups, Kind: kittui.FieldMultiple, Label: label, Hint: hint, Choices: choices},
	})
}

func (m *Model) userKeyRemoveForm(u hostadmin.User) *settingsForm {
	if len(u.SSHKeys) == 0 {
		m.warn(m.text.Lookup(textNoKeys, u.Name))
		return nil
	}
	var choices []kittui.Choice
	for _, k := range u.SSHKeys {
		choices = append(choices, kittui.Choice{ID: kittui.ChoiceID(k.Fingerprint), Label: dataLabel(strings.TrimSpace(k.Fingerprint + " " + k.Comment))})
	}
	return m.userForm(formUserKeyRemove, textTitleRemoveKey, userForm{user: u}, []kittui.FormField{
		choiceField(fieldUserKeyOf, textFieldKeyOf, textHintKeyOf, choices, string(choices[0].ID)),
	})
}

func (m *Model) submitUserGroups(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	u, t := f.user.user, m.text
	var groups []string
	for _, g := range v[fieldUserGroups].Selected {
		groups = append(groups, string(g))
	}
	if len(groups) == 0 {
		f.problems(m.bad(fieldUserGroups, textProblemTickOne))
		return nil
	}
	a := hostAsk{id: hostchange.ActionUserAddGroups, args: append([]string{u.Name}, groups...),
		question: t.Lookup(textAskAddGroups, u.Name, strings.Join(groups, ", ")), risk: m.riskOf(u, groups)}
	if !f.user.add {
		a.id, a.question = hostchange.ActionUserRemoveGroups, t.Lookup(textAskRemoveGroups, u.Name, strings.Join(groups, ", "))
	}
	if m.askHost(a, f) {
		m.dropForm()
	}
	return nil
}

func (m *Model) submitUserSecret(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	u := f.user.user
	if ps := m.secretProblems(v[fieldUserFirst].Text, v[fieldUserRepeat].Text); len(ps) > 0 {
		f.problems(ps...)
		return nil
	}
	a := hostAsk{id: hostchange.ActionUserSetPassword, args: []string{u.Name}, secret: []byte(v[fieldUserFirst].Text),
		question: m.text.Lookup(textAskSecret, u.Name), risk: m.riskOf(u, nil)}
	if v[fieldUserMust].Choice == choiceYes {
		a.args, a.question = append(a.args, "must-change"), m.text.Lookup(textAskSecretMust, u.Name)
	}
	if m.askHost(a, f) {
		m.dropForm()
	}
	return nil
}

func (m *Model) submitUserKeyAdd(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	u := f.user.user
	keys, problem := parseKeys(v[fieldUserKeys].Text)
	if problem == "" && len(keys) != 1 {
		problem = textProblemKeyOne
	}
	if problem != "" {
		f.problems(m.bad(fieldUserKeys, problem, maxFormKeys))
		return nil
	}
	a := hostAsk{id: hostchange.ActionUserAddKey, args: []string{u.Name}, secret: []byte(keys[0]),
		question: m.text.Lookup(textAskAddKey, u.Name), risk: m.riskOf(u, nil)}
	if m.askHost(a, f) {
		m.dropForm()
	}
	return nil
}

func (m *Model) submitUserKeyRemove(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	u, fp := f.user.user, string(v[fieldUserKeyOf].Choice)
	a := hostAsk{id: hostchange.ActionUserRemoveKey, args: []string{u.Name, fp},
		question: m.text.Lookup(textAskRemoveKey, fp, u.Name), risk: m.riskOf(u, nil)}
	if m.askHost(a, f) {
		m.dropForm()
	}
	return nil
}
