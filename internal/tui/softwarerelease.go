package tui

import (
	"path"
	"slices"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/toolrelease"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// confirmingUser is the choice that leaves the user setting of a release empty. No user has this name.
const confirmingUser = "-"

// recipeHostUsers are the regular users of the host that the setting s accepts; none where the accounts cannot be read.
func (m *Model) recipeHostUsers(s recipe.Setting) []string {
	users := m.sys.users
	if !m.sys.loaded {
		var err error
		if users, err = m.accountsReader().Users(); err != nil {
			return nil
		}
	}
	var names []string
	for _, u := range users {
		if !u.System && (s.Valid == nil || s.Valid(u.Name) == nil) {
			names = append(names, u.Name)
		}
	}
	slices.Sort(names)
	return names
}

// releaseUserField turns the field of the user of a release into a choice of the users of the host. Every other field,
// and this one where no user can be read, stays as it is.
func (m *Model) releaseUserField(rec recipe.Recipe, s recipe.Setting, f kittui.FormField) kittui.FormField {
	rel, ok := rec.Release()
	if !ok || s.Key != rel.UserSetting {
		return f
	}
	names := m.recipeHostUsers(s)
	if len(names) == 0 {
		return f
	}
	choice := confirmingUser
	if slices.Contains(names, f.Value.Text) {
		choice = f.Value.Text
	}
	f.Kind, f.Value, f.Hint = kittui.FieldChoice, kittui.FormValue{Choice: kittui.ChoiceID(choice)}, textRcpUserHint
	f.Choices = []kittui.Choice{{ID: confirmingUser, Label: textRcpConfirming}}
	for _, n := range names {
		f.Choices = append(f.Choices, kittui.Choice{ID: kittui.ChoiceID(n), Text: n})
	}
	return f
}

// formSettingValue is what the person gave in the field of the setting s, which is not masked.
func formSettingValue(s recipe.Setting, v kittui.FormValue) string {
	switch v.Choice {
	case "":
		return tuiparts.SettingValue(s.Kind, v)
	case confirmingUser:
		return ""
	}
	return string(v.Choice)
}

// releaseSource says where the tool of a release comes from, for which user and to which path.
func (m *Model) releaseSource(r recipeRow, rel recipe.Release, field func(kittui.TextID, []string)) {
	stored := ""
	if r.det.Entry != nil {
		stored = r.det.Entry.Settings[rel.UserSetting]
	}
	user, program := m.text.Lookup(textRcpConfirming), path.Join("~/.local/bin", rel.Program)
	// Without a tool that is there, nobody knows yet who confirms the install.
	if stored != "" || rel.UserSetting == "" || r.det.Status == recipe.Foreign {
		if t, err := toolrelease.Resolve(m.accountsReader(), rel, stored, m.euid()); err == nil {
			user, program = t.User, t.Program(rel)
		} else if stored != "" {
			user = stored
		}
	}
	field(textRcpRepository, []string{rel.Repository})
	if rel.UserSetting != "" {
		field(textRcpUser, []string{user})
	}
	field(textRcpProgram, []string{program})
}

// releaseTexts are the sentences and notes of a recipe of packages that speak of packages, by their text for a release.
var releaseTexts = map[kittui.TextID]kittui.TextID{
	textRcpSayStale: textRelSayStale, textRcpSayMissing: textRelSayMissing, textRcpSayForeign: textRelSayForeign,
	textRcpSayInstalled: textRelSayInstalled, textRcpInstallNote: textRelInstallNote,
	textRcpTakeOverNote: textRelTakeOverNote, textRcpRemoveNote: textRelRemoveNote,
}

// recipeText is id, or for a release its sentence about the program.
func recipeText(rec recipe.Recipe, id kittui.TextID) kittui.TextID {
	if _, ok := rec.Release(); ok {
		if alt, ok := releaseTexts[id]; ok {
			return alt
		}
	}
	return id
}
