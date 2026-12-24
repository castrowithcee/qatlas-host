package controlview

import (
	"cmp"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// The forms for the updates and the recipes of a coupled host. A recipe takes two: which one and what to do with it, then
// its settings. Nothing here reads a host, so the settings start with their defaults.

// The choices of the field "what" of both forms.
const (
	updatesAll      = "all"
	updatesSecurity = "security"
	updatesRefresh  = "refresh"

	recipeInstall   = "install"
	recipeConfigure = "configure"
)

// openCtlUpdates opens the form of the updates. Security updates alone have no proposal, so they are offered only where
// the host permits them.
func (m *View) openCtlUpdates() tea.Cmd {
	choices := []kittui.Choice{choice(updatesAll, textCtlUpdatesAll)}
	title, lead := textTitleCtlUpdates, textLeadCtlUpdates
	if m.permitted(actionSecurity) {
		choices = append(choices, choice(updatesSecurity, textCtlUpdatesSecurity))
	}
	if m.permitted(actionUpgrade) {
		title, lead = textTitleCtlDirectUpdates, textLeadCtlDirectUpdates
	}
	choices = append(choices, choice(updatesRefresh, textCtlUpdatesRefresh))
	return m.openCtlForm(formCtlUpdates, title, lead,
		[]kittui.FormField{choiceField("what", textFieldCtlUpdates, textHintCtlUpdates, choices, updatesAll)})
}

// updatesChange is the change the choice what of the form names.
func (m *View) updatesChange(a control.ControlProposeArgs, what string) ctlChange {
	t, host := m.Text(), kittui.Escape(a.Host)
	c := ctlChange{args: a}
	switch what {
	case updatesRefresh:
		c.args.Refresh, c.question = true, t.Lookup(textAskCtlRefresh, host)
		return c
	case updatesSecurity:
		c.security = true
	default:
		c.args.Updates, c.question = true, t.Lookup(textAskCtlUpdates, host)
	}
	c.lead = []string{t.Lookup(textCtlNoRestart)}
	return c
}

// openCtlRecipe offers the recipes that can be installed or set up from here.
func (m *View) openCtlRecipe() tea.Cmd {
	t, lead := m.Text(), textLeadCtlRecipe
	runs := m.permitted(actionInstall) || m.permitted(actionConfigure)
	if runs {
		lead = textLeadCtlDirectRecipe
	}
	var choices []kittui.Choice
	for _, name := range recipes.Default().Names() {
		if install, configure := recipes.Elsewhere(name); !install && !configure {
			continue
		}
		label := name
		if _, listed := recipes.Direct(name); runs && listed {
			label = t.Lookup(textCtlRecipeDirect, name)
		}
		choices = append(choices, kittui.Choice{ID: kittui.ChoiceID(name), Label: dataLabel(label)})
	}
	if len(choices) == 0 {
		m.Warn(t.Lookup(textCtlNoRecipes))
		return nil
	}
	return m.openCtlForm(formCtlRecipe, textTitleCtlRecipe, lead, []kittui.FormField{
		choiceField("recipe", textFieldCtlRecipe, textHintCtlRecipe, choices, string(choices[0].ID)),
		choiceField("what", textFieldCtlRecipeDo, textHintCtlRecipeDo,
			[]kittui.Choice{choice(recipeInstall, textCtlRecipeInstall), choice(recipeConfigure, textCtlRecipeConfigure)}, recipeInstall)})
}

// submitCtlRecipe takes the recipe and what to do with it, and asks for the settings where the recipe has any.
func (m *View) submitCtlRecipe(f *Form, a control.ControlProposeArgs, name string, configure bool) tea.Cmd {
	a.Recipe, a.Configure = name, configure
	var problems []kittui.FormProblem
	switch canInstall, canConfigure := recipes.Elsewhere(name); {
	case configure && !canConfigure:
		problems = append(problems, m.bad("what", textProblemCtlNoSettings, name))
	case !configure && !canInstall:
		problems = append(problems, m.bad("what", textProblemCtlSecret, name))
	}
	settings := recipes.ElsewhereFields(name, configure)
	if len(problems) > 0 || len(settings) == 0 || !validCtlReason(a.Reason) {
		return m.askChange(f, m.recipeChange(a, problems...))
	}
	fields := make([]kittui.FormField, len(settings))
	for i, s := range settings {
		fields[i] = tuiparts.SettingField(s.Kind, s.Key, s.Label.In(m.Lang()), s.Help.In(m.Lang()), s.Default, s.Choices)
	}
	t, action := m.Text(), actionInstall
	lead := t.Lookup(textLeadCtlSetInstall, name)
	if configure {
		action, lead = actionConfigure, t.Lookup(textLeadCtlSetConfigure, name)
	}
	next := &Form{kind: formCtlRecipeSet, Title: textTitleCtlRecipeSet, Fields: fields, args: a}
	how := textCtlByProposal
	if _, listed := recipes.Direct(name); listed && m.mayRun(f, action) {
		how, next.direct = textCtlByOrder, f.direct
	}
	next.Lead = dataLabel(lead + " " + t.Lookup(how))
	m.DropForm()
	m.OpenForm(next)
	return nil
}

// submitRecipeSettings takes the settings. A setup names all of them, since the host takes the default for one it does not
// get. An install names what differs from the default, which a host of an earlier release takes as well.
func (m *View) submitRecipeSettings(f *Form, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	a := f.args
	a.Settings = nil
	for _, s := range recipes.ElsewhereFields(a.Recipe, a.Configure) {
		if value := cmp.Or(tuiparts.SettingValue(s.Kind, v[kittui.FieldID(s.Key)]), s.Default); a.Configure || value != s.Default {
			a.Settings = append(a.Settings, s.Key+"="+value)
		}
	}
	if err := recipes.CheckElsewhereSettings(a.Recipe, a.Settings, a.Configure); err != nil {
		m.Problems(kittui.FormProblem{Cause: kittui.Escape(err.Error()), NextStep: m.Text().Lookup(tuiparts.TextFormFix)})
		return nil
	}
	return m.askChange(f, m.recipeChange(a))
}

// recipeChange is the change of a recipe, with its settings and the ports it needs as the lines of the question.
func (m *View) recipeChange(a control.ControlProposeArgs, problems ...kittui.FormProblem) ctlChange {
	t := m.Text()
	ask := textAskCtlRecipe
	if a.Configure {
		ask = textAskCtlRecipeSet
	}
	c := ctlChange{args: a, problems: problems, question: t.Lookup(ask, kittui.Escape(a.Host), a.Recipe)}
	for _, s := range a.Settings {
		key, value, _ := strings.Cut(s, "=")
		if value == "" {
			value = t.Lookup(textCtlSetEmpty)
		}
		c.lead = append(c.lead, key+": "+kittui.Escape(value))
	}
	switch all := len(recipes.ElsewhereFields(a.Recipe, false)); {
	case a.Configure:
		c.lead = append(c.lead, t.Lookup(textCtlSetReplaces))
		if kept := recipes.KeptElsewhere(a.Recipe); len(kept) > 0 {
			c.lead = append(c.lead, t.Lookup(textCtlSetKept, strings.Join(kept, ", ")))
		}
	case len(a.Settings) < all:
		c.lead = append(c.lead, t.Lookup(textCtlSetDefaults))
	}
	if ports, _ := recipes.Direct(a.Recipe); len(ports) > 0 {
		c.lead = append(c.lead, t.Lookup(textCtlNeedsPorts, strings.Join(ports, ", ")))
	}
	return c
}

// recipeArgs are the arguments of 'qhost control propose' for the recipe of a. Each setting begins with its key, so none is
// taken for an option.
func recipeArgs(a control.ControlProposeArgs) []string {
	args := slices.Concat([]string{"recipe", a.Recipe}, a.Settings)
	if a.Configure {
		args = append(args, "--configure")
	}
	return args
}
