package tui

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// The actions on a recipe. Install, take over and the settings open the form of the settings of the recipe first,
// where it has any; correct and remove ask at once. Every one asks with the sentence and the exact commands of `qhost
// host apply`. A secret setting never is an argument: where the form holds one, y runs `qhost software <verb>
// --secrets-stdin` instead, which hands it on standard input to the vault of the host service before the change.

// formRecipe is the form of the settings of a recipe.
const formRecipe formKind = formAutoUpdates + 1

const (
	actRecipeInstall  kittui.ActionID = "recipeinstall"
	actRecipeTakeOver kittui.ActionID = "recipetakeover"
)

// recipeKeys are the own actions of the area: i is the standard info action, so install takes I, and t and T belong
// to the log views, so take over takes o. F corrects, as it fixes a finding of the assessment.
func recipeKeys() []kittui.Action {
	return []kittui.Action{act(actRecipeInstall, kittui.LevelLetter, textKeyRcpInstall, "I"),
		act(actRecipeTakeOver, kittui.LevelLetter, textKeyRcpTakeOver, "o"),
		act(actRecipeCorrect, kittui.LevelLetter, textKeyRcpCorrect, "F"),
		act(actInstallAnyway, kittui.LevelConfirm, textAnswerInstallAnyway, "i")}
}

// recipeAct is one action on a recipe: its key, the host action, the verb of `qhost software`, the label of its key,
// its question and whether it applies to what the host has of the recipe.
type recipeAct struct {
	key     kittui.ActionID
	action  string
	verb    string
	label   kittui.TextID
	ask     kittui.TextID
	applies func(*Model, recipeRow) bool
}

var recipeActs = []recipeAct{
	{actRecipeInstall, hostchange.ActionRecipeInstall, "install", textKeyRcpInstall, textAskRcpInstall, (*Model).canInstall},
	{actRecipeTakeOver, hostchange.ActionRecipeTakeOver, "take-over", textKeyRcpTakeOver, textAskRcpTakeOver, (*Model).canTakeOver},
	{actRecipeCorrect, hostchange.ActionRecipeCorrect, "correct", textKeyRcpCorrect, textAskRcpCorrect, (*Model).canCorrect},
	{actEdit, hostchange.ActionRecipeConfigure, "configure", textKeyRcpConfigure, textAskRcpConfigure, (*Model).canConfigure},
	{actRemove, hostchange.ActionRecipeRemove, "remove", textKeyRcpRemove, textAskRcpRemove, (*Model).canRemove},
}

// The guards follow those of the root command, which checks them again on the host as it is then.

func (m *Model) canInstall(r recipeRow) bool {
	d := r.det
	return (d.Status == recipe.Missing || d.Status == recipe.Partial) && (d.Entry == nil || d.Stale) && m.installable(r)
}

func (m *Model) canTakeOver(r recipeRow) bool {
	_, container := r.rec.Stack()
	return r.det.Status == recipe.Foreign && !container
}

func (m *Model) canConfigure(r recipeRow) bool {
	d := r.det
	// A release has nothing to set up after its install.
	_, release := r.rec.Release()
	return !release && d.Entry != nil && d.Status != recipe.Missing && d.Status != recipe.Partial && len(r.rec.Settings) > 0
}

func (m *Model) canRemove(r recipeRow) bool {
	return r.det.Entry != nil && r.det.Status != recipe.Missing
}

// recipeForm is what the form of the settings is about.
type recipeForm struct {
	name string
	act  recipeAct
	// collection says name is a collection, which only install and its form belong to.
	collection bool
}

// recipeHints are the keys of the actions that apply to the recipe marked or open.
func (m *Model) recipeHints() []kittui.Hint {
	if c, ok := m.selectedCollection(); ok {
		if m.canInstallCollection(c) {
			return []kittui.Hint{{Action: actRecipeInstall, Label: textKeyRcpInstall, Priority: 3}}
		}
		return nil
	}
	r, ok := m.selectedRecipe()
	if !ok {
		return nil
	}
	var out []kittui.Hint
	for _, a := range recipeActs {
		if a.applies(m, r) {
			out = append(out, kittui.Hint{Action: a.key, Label: a.label, Priority: 3})
		}
	}
	return out
}

// softwareAction is the key of an action in the area; handled is false where it does not apply.
func (m *Model) softwareAction(id kittui.ActionID) (tea.Cmd, bool) {
	if c, ok := m.selectedCollection(); ok {
		if id != actRecipeInstall || !m.canInstallCollection(c) {
			return nil, false
		}
		return m.collectionInstall(c), true
	}
	r, ok := m.selectedRecipe()
	i := slices.IndexFunc(recipeActs, func(a recipeAct) bool { return a.key == id })
	if !ok || i < 0 || !recipeActs[i].applies(m, r) {
		return nil, false
	}
	a := recipeActs[i]
	if a.key == actRemove || a.key == actRecipeCorrect || len(r.rec.Settings) == 0 {
		return m.askRecipe(r, a, nil, nil, nil), true
	}
	return m.openRecipeForm(r, a), true
}

// openRecipeForm opens the form with the stored values, else the defaults. A secret field starts empty: an empty one
// leaves the vault as it is.
func (m *Model) openRecipeForm(r recipeRow, a recipeAct) tea.Cmd {
	lang := string(m.lang)
	fields := make([]kittui.FormField, 0, len(r.rec.Settings))
	secret := false
	for _, s := range r.rec.Settings {
		secret = secret || s.Secret()
		field := tuiparts.SettingField(s.Kind, s.Key, s.Label.In(lang), s.Help.In(lang), m.storedOrDefault(r, s), s.Choices)
		fields = append(fields, m.releaseUserField(r.rec, s, field))
	}
	form := m.newSettingsForm(formRecipe, textTitleRecipe, fields)
	if form == nil {
		return nil
	}
	title := r.rec.Title.In(lang)
	lead := m.text.Lookup(textLeadRecipe, title)
	if secret {
		lead += " " + m.text.Lookup(textLeadRecipeSecret)
	}
	form.form.SetLead(dataLabel(lead))
	form.titleArg, form.rcp = title, &recipeForm{name: r.rec.Name, act: a}
	return m.openForm(form)
}

func (m *Model) storedOrDefault(r recipeRow, s recipe.Setting) string {
	if r.det.Entry != nil {
		return cmp.Or(r.rec.Stored(r.det.Entry.Settings)[s.Key], s.Default)
	}
	return s.Default
}

// submitRecipe checks the values as the root command does and asks for the change.
func (m *Model) submitRecipe(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	if f.rcp.collection {
		return m.submitCollection(f, v)
	}
	t := m.text
	r, ok := m.recipeNamed(f.rcp.name)
	if !ok {
		f.problem(t.Lookup(textRcpGone), t.Lookup(textFormFix))
		return nil
	}
	plain, secret := map[string]string{}, map[string]string{}
	for _, s := range r.rec.Settings {
		val := v[kittui.FieldID(s.Key)]
		switch {
		case s.Secret() && val.Text != "":
			secret[s.Key] = val.Text
		case !s.Secret() && formSettingValue(s, val) != "":
			plain[s.Key] = formSettingValue(s, val)
		}
	}
	check := r.rec.CheckSecrets
	if f.rcp.act.key == actRecipeInstall {
		check = r.rec.RequireSecrets
	}
	_, err := r.rec.Check(plain)
	if err == nil {
		err = check(secret)
	}
	if err != nil {
		f.problem(err.Error(), t.Lookup(textFormFix))
		return nil
	}
	return m.askRecipe(r, f.rcp.act, plain, secret, f)
}

func (m *Model) recipeNamed(name string) (recipeRow, bool) {
	for _, r := range m.sw.found.rows {
		if r.rec.Name == name {
			return r, true
		}
	}
	return recipeRow{}, false
}

// askRecipe asks for the action with the settings given; the form f, if any, closes once the confirmation is open.
func (m *Model) askRecipe(r recipeRow, a recipeAct, plain, secret map[string]string, f *settingsForm) tea.Cmd {
	var brings []recipe.Recipe
	if a.key == actRecipeInstall {
		brings = append(brings, r.rec)
	}
	return m.withRecipesOver(brings, func(over []kittui.DialogLine) tea.Cmd {
		if m.askHost(m.recipeAsk(r, a, plain, secret, over), f) && f != nil {
			m.dropForm()
		}
		return nil
	})
}

// recipeAsk is the change of the action; over are lines for the end of its lead.
func (m *Model) recipeAsk(r recipeRow, a recipeAct, plain, secret map[string]string, over []kittui.DialogLine) hostAsk {
	t := m.text
	args := []string{r.rec.Name}
	for _, s := range r.rec.Settings {
		if v := plain[s.Key]; v != "" {
			args = append(args, s.Key+"="+v)
		}
	}
	lead := m.recipeLead(r, a, plain, secret)
	if _, container := r.rec.Stack(); container && a.key == actRecipeInstall && m.deploy != nil && !m.deploy.Installed() {
		args = append(args, hostchange.OptionEnableDeploy)
		lead = append(lead, kittui.DialogLine{Text: t.Lookup(textRcpEnableDeploy), Style: kittui.StyleWarn})
	}
	ask := hostAsk{id: a.action, args: args, question: t.Lookup(a.ask, r.rec.Title.In(string(m.lang))), lead: append(lead, over...),
		danger: a.key == actRemove, then: func(bool) tea.Cmd { return m.readSoftware() }}
	if len(secret) > 0 {
		ask.secret, _ = json.Marshal(secret)
		for _, v := range secret {
			ask.mask = append(ask.mask, []byte(v))
		}
		ask.apply = append(append([]string{"software", a.verb}, args...), "--secrets-stdin", "--confirm", "--output", "json")
	}
	return ask
}

// recipeLead are the lines of the question above the commands: what the action does, the settings it writes, old
// and new where they change, and the secret settings that go to the vault first, by name only.
func (m *Model) recipeLead(r recipeRow, a recipeAct, plain, secret map[string]string) []kittui.DialogLine {
	t := m.text
	_, container := r.rec.Stack()
	note := map[kittui.ActionID]kittui.TextID{actRecipeInstall: textRcpInstallNote, actRecipeTakeOver: textRcpTakeOverNote,
		actRecipeCorrect: textRcpCorrectNote,
		actEdit:          textRcpConfigureNote, actRemove: textRcpRemoveNote}[a.key]
	if a.key == actRemove && container {
		note = textRcpRemoveStackNote
	}
	lead := []kittui.DialogLine{{Text: t.Lookup(recipeText(r.rec, note))}}
	if a.key == actRecipeCorrect {
		return append(lead, m.correctionLead(r.pending)...)
	}
	var keys []string
	for _, s := range r.rec.Settings {
		old, now := m.storedOrDefault(r, s), plain[s.Key]
		switch {
		case s.Secret() && secret[s.Key] != "":
			keys = append(keys, s.Key)
		case s.Secret(), a.key == actRemove:
		case a.key == actEdit && old != cmp.Or(now, s.Default):
			now = cmp.Or(now, s.Default)
			lead = append(lead, kittui.DialogLine{Prefix: "  ", Text: t.Lookup(textRcpChange, s.Key, old, now), Style: kittui.StyleHint})
		case a.key != actEdit && now != "":
			lead = append(lead, kittui.DialogLine{Prefix: "  ", Text: s.Key + "=" + now, Style: kittui.StyleHint})
		}
	}
	if len(keys) > 0 {
		lead = append(lead, kittui.DialogLine{Text: t.Lookup(textRcpVaultFirst, strings.Join(keys, ", ")), Style: kittui.StyleWarn})
	}
	return lead
}
