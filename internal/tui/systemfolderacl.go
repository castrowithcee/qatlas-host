package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// The access list of a folder is changed one entry at a time: the form picks the ACL (the folder itself or the
// default of what is created inside), one user or group and what it may do. Several changes are several runs,
// each with its own confirmation and its own undo.

// The form of the access list.
const formHostACL formKind = formUserLock + 1

// The fields of the access list form.
const (
	fieldACLScope = "aclscope"
	fieldACLWho   = "aclwho"
	fieldACLMay   = "aclmay"
	fieldACLBelow = "aclbelow"
)

// The two ACLs of a folder, as an edit names them.
const (
	aclScopeAccess  = "access"
	aclScopeDefault = "default"
)

// What the "may" choice of the form stands for: the three-letter value of an edit, or the word that removes.
const (
	aclMayNothing = "---"
	aclMayRead    = "r-x"
	aclMayWrite   = "rwx"
	aclMayRemove  = "remove"
)

// aclWords names what perms grant in words.
func (m *Model) aclWords(p hostadmin.ACLPerms) string {
	var w []string
	for _, x := range []struct {
		on bool
		id kittui.TextID
	}{{p.Read, textACLRead}, {p.Write, textACLWrite}, {p.Execute, textACLExecute}} {
		if x.on {
			w = append(w, m.text.Lookup(x.id))
		}
	}
	if len(w) == 0 {
		w = append(w, m.text.Lookup(textLevelNothing))
	}
	return strings.Join(w, ", ")
}

// aclShown is perms in words with the familiar letters after them.
func (m *Model) aclShown(p hostadmin.ACLPerms) string {
	return fmt.Sprintf("%s (%s)", m.aclWords(p), p)
}

// aclEntryLine is one named entry: what it holds and, where the mask holds it down, what it really grants.
func (m *Model) aclEntryLine(e hostadmin.ACLEntry) (kittui.TextID, []any) {
	plain, limited := textACLEntryUser, textACLLimitedUser
	if e.Kind == "group" {
		plain, limited = textACLEntryGroup, textACLLimitedGroup
	}
	if e.Effective != e.Perms {
		return limited, []any{e.Name, m.aclWords(e.Perms), e.Perms, m.aclWords(e.Effective), e.Effective}
	}
	return plain, []any{e.Name, m.aclWords(e.Perms), e.Perms}
}

// aclLines show the ACLs of a folder: the entries that apply to it, the default of what is created inside, and
// the note that the group level limits every entry.
func (m *Model) aclLines(f hostadmin.Folder, width int) []string {
	t := m.text
	// An entry with its limit is long, so a line wraps.
	line := func(style kittui.TextStyle, id kittui.TextID, args ...any) []string {
		return m.wrapped(detailIndent, style, t.Lookup(id, args...), width)
	}
	section := func(head kittui.TextID, a *hostadmin.ACLSet) []string {
		out := line(kittui.StyleText, head)
		if len(a.Entries) == 0 {
			return append(out, line(kittui.StyleHint, textFolderACLNone)...)
		}
		for _, e := range a.Entries {
			id, args := m.aclEntryLine(e)
			out = append(out, line(kittui.StyleText, id, args...)...)
		}
		return out
	}
	var lines []string
	if f.AccessACL != nil {
		lines = append(lines, section(textFolderACLHead, f.AccessACL)...)
	}
	if f.DefaultACL != nil {
		lines = append(lines, section(textFolderACLDefaultHead, f.DefaultACL)...)
	}
	if f.AccessACL == nil && f.DefaultACL == nil {
		return line(kittui.StyleWarn, textFolderACL)
	}
	if f.GroupIsMask {
		lines = append(lines, line(kittui.StyleWarn, textFolderACLMask)...)
	}
	return lines
}

// aclEntryOf is the named entry of kind and name in a, if there is one.
func aclEntryOf(a *hostadmin.ACLSet, kind, name string) (hostadmin.ACLEntry, bool) {
	if a == nil {
		return hostadmin.ACLEntry{}, false
	}
	for _, e := range a.Entries {
		if e.Kind == kind && e.Name == name {
			return e, true
		}
	}
	return hostadmin.ACLEntry{}, false
}

// aclWhoChoices are the users and groups to choose from: the accounts a root action accepts, and every name
// that has an entry already, so that it can always be changed or removed.
func (m *Model) aclWhoChoices(f hostadmin.Folder) []kittui.Choice {
	t := m.text
	var ids []string
	add := func(kind string, names []string) {
		for _, n := range names {
			ids = append(ids, kind+":"+n)
		}
	}
	var users, groups []string
	for _, u := range m.sys.users {
		users = append(users, u.Name)
	}
	for _, g := range m.sys.groups {
		groups = append(groups, g.Name)
	}
	for _, a := range []*hostadmin.ACLSet{f.AccessACL, f.DefaultACL} {
		if a == nil {
			continue
		}
		for _, e := range a.Entries {
			if e.Kind == "group" {
				groups = append(groups, e.Name)
			} else {
				users = append(users, e.Name)
			}
		}
	}
	keep := func(names []string) []string {
		slices.Sort(names)
		return slices.DeleteFunc(slices.Compact(names), func(n string) bool { return !accountName.MatchString(n) })
	}
	add("user", keep(users))
	add("group", keep(groups))
	choices := make([]kittui.Choice, len(ids))
	for i, id := range ids {
		kind, name, _ := strings.Cut(id, ":")
		choices[i] = kittui.Choice{ID: kittui.ChoiceID(id), Label: dataLabel(t.Lookup(whoText(kind), name))}
	}
	return choices
}

// openACLChange opens the form that changes one entry of the access list of the folder shown.
func (m *Model) openACLChange() tea.Cmd {
	f, ok := m.changeableFolder()
	if !ok {
		return m.openFolderChange()
	}
	who := m.aclWhoChoices(f)
	if len(who) == 0 {
		m.warn(m.text.Lookup(textACLNoNames))
		return nil
	}
	first := string(who[0].ID)
	if f.AccessACL != nil && len(f.AccessACL.Entries) > 0 {
		e := f.AccessACL.Entries[0]
		first = e.Kind + ":" + e.Name
	}
	scope := []kittui.Choice{
		{ID: aclScopeAccess, Label: textACLScopeAccess},
		{ID: aclScopeDefault, Label: textACLScopeDefault},
	}
	may := []kittui.Choice{
		{ID: aclMayNothing, Label: textLevelNothing},
		{ID: aclMayRead, Label: textLevelRead},
		{ID: aclMayWrite, Label: textLevelReadWrite},
		{ID: aclMayRemove, Label: textACLRemove},
	}
	form := m.newSettingsForm(formHostACL, textTitleChangeACL, []kittui.FormField{
		choiceField(fieldACLScope, textFieldACLScope, textHintACLScope, scope, aclScopeAccess),
		choiceField(fieldACLWho, textFieldACLWho, textHintACLWho, who, first),
		choiceField(fieldACLMay, textFieldACLMay, textHintACLMay, may, aclMayRead),
		choiceField(fieldACLBelow, textFieldBelow, textHintFolderBelow, yesNoChoices(), choiceNo),
	})
	if form == nil {
		return nil
	}
	form.folder, form.titleArg = &f, realPath(f)
	lead := textLeadACL
	if folderSystemPath(f) {
		lead = textLeadFolderSystem
	}
	form.form.SetLead(lead)
	return m.openForm(form)
}

func (m *Model) submitACLChange(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	t, folder := m.text, *f.folder
	path := realPath(folder)
	scope, who, may := string(v[fieldACLScope].Choice), string(v[fieldACLWho].Choice), string(v[fieldACLMay].Choice)
	kind, name, _ := strings.Cut(who, ":")
	set := folder.AccessACL
	if scope == aclScopeDefault {
		set = folder.DefaultACL
	}
	old, had := aclEntryOf(set, kind, name)
	oldText, newText := t.Lookup(textACLNoEntry), t.Lookup(textACLNoEntry)
	if had {
		oldText = m.aclShown(old.Perms)
	}
	if may == aclMayRemove && !had {
		f.problem(t.Lookup(textACLNoSuchEntry, t.Lookup(whoText(kind), name)), t.Lookup(textACLFix))
		return nil
	}
	if may != aclMayRemove {
		newText = m.aclShown(hostadmin.ACLPermsOf(permBits(may)))
	}
	req := hostchange.ACLRequest{Path: path, Edits: []string{scope + ":" + who + "=" + may},
		Recursive: v[fieldACLBelow].Choice == choiceYes, SystemPath: folderSystemPath(folder)}
	scopeText := t.Lookup(textACLScopeAccess)
	if scope == aclScopeDefault {
		scopeText = t.Lookup(textACLScopeDefault)
	}
	a := hostAsk{id: hostchange.ActionFolderSetACL, args: hostchange.ACLArgs(req),
		question: t.Lookup(textAskACL, path, scopeText, t.Lookup(whoText(kind), name), oldText, newText)}
	if scope == aclScopeAccess && may != aclMayRemove {
		a.note = t.Lookup(textACLMaskNote)
	}
	if req.Recursive && !m.countBelow(f, &a, path) {
		return nil
	}
	if req.SystemPath {
		a.risk = t.Lookup(textRiskFolderSystem)
	}
	if m.askHost(a, f) {
		m.dropForm()
	}
	return nil
}

func whoText(kind string) kittui.TextID {
	if kind == "group" {
		return textACLWhoGroup
	}
	return textACLWhoUser
}

// permBits is the value of the "may" choice as permission bits.
func permBits(may string) uint16 {
	var bits uint16
	for i, c := range []byte(may) {
		if c != '-' {
			bits |= []uint16{hostadmin.ACLRead, hostadmin.ACLWrite, hostadmin.ACLExecute}[i]
		}
	}
	return bits
}
