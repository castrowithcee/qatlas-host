package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// A collection is listed among the recipes under its title and opens its own view. It is no recipe: installing it
// asks the choices of its slots in one form and then runs `sudo qhost software install <collection>`, which makes
// one change per recipe, in order, so that a step that stops leaves the finished ones standing.

// collectionPrefix keeps the ID of a collection in the list apart from the names of recipes, which never hold it.
const collectionPrefix = "+"

// collectionRows are the collections of the build, read with the recipes.
func (m *Model) collectionRows() []recipe.Collection {
	if m.sw.found.cols == nil {
		return nil
	}
	return m.sw.found.cols.List()
}

// selectedCollection is the collection whose view is open, else the one marked in the list.
func (m *Model) selectedCollection() (recipe.Collection, bool) {
	p := &m.sw
	if !p.read || p.list == nil {
		return recipe.Collection{}, false
	}
	id := kittui.ItemID(p.open)
	if p.open == "" {
		id, _ = p.list.Selected()
	}
	name, ok := strings.CutPrefix(string(id), collectionPrefix)
	if !ok {
		return recipe.Collection{}, false
	}
	return m.sw.found.cols.Get(name)
}

// find answers from what the page has read of the host.
func (m *Model) find(rec recipe.Recipe) (recipe.Detection, error) {
	r, _ := m.recipeNamed(rec.Name)
	return r.det, nil
}

// collectionMembers is what the collection would do now. A question that qhost has no answer for yet shows its first
// option, because the view only describes; the form asks.
func (m *Model) collectionMembers(c recipe.Collection) []recipe.Member {
	reg := m.sw.found.reg
	members, err := c.PlanWith(reg, m.find, nil, nil)
	if err != nil {
		answers := map[string]string{}
		for _, s := range c.Slots {
			if s.Choice() {
				answers[s.Key] = s.Recipes[0]
			}
		}
		members, err = c.PlanWith(reg, m.find, answers, nil)
	}
	if err != nil {
		return nil
	}
	return members
}

// collectionState is the word of the list: installed when qhost leads every recipe, missing when none is there.
func (m *Model) collectionState(c recipe.Collection) string {
	id, kept, there := textRcpMissing, 0, 0
	members := m.collectionMembers(c)
	for _, mb := range members {
		switch mb.Do {
		case recipe.DoKeep:
			kept++
		case recipe.DoTakeOver:
			there++
		}
	}
	switch {
	case len(members) > 0 && kept == len(members):
		id = textRcpInstalled
	case kept+there > 0:
		id = textRcpPartial
	}
	return m.text.Lookup(id)
}

// collectionItems are the list rows of the collections.
func (m *Model) collectionItems() []kittui.ListItem {
	lang := string(m.lang)
	var items []kittui.ListItem
	for _, c := range m.collectionRows() {
		items = append(items, kittui.ListItem{ID: kittui.ItemID(collectionPrefix + c.Name),
			Cells: []string{c.Title.In(lang) + " (" + m.text.Lookup(textColCollection) + ")", m.collectionState(c), "", c.Summary.In(lang)}})
	}
	return items
}

// doWord is what happens to a recipe of a collection, in words.
func (m *Model) doWord(d recipe.Do) string {
	return m.text.Lookup(map[recipe.Do]kittui.TextID{recipe.DoInstall: textColDoInstall, recipe.DoTakeOver: textColDoTakeOver,
		recipe.DoKeep: textColDoKeep}[d])
}

// collectionLines is the view of a collection: what it is and, in order, what happens to each of its recipes.
func (m *Model) collectionLines(c recipe.Collection, width int) []string {
	t, lang := m.text, string(m.lang)
	out := append(m.wrapped(detailIndent, kittui.StyleText, c.Summary.In(lang), width), "")
	out = append(out, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textColNote), width)...)
	out = append(out, "", m.line(detailIndent, kittui.StyleActive, t.Lookup(textColSteps), width))
	for i, mb := range m.collectionMembers(c) {
		rec, _ := m.sw.found.reg.Get(mb.Recipe)
		line := t.Lookup(textColStepLine, i+1, rec.Title.In(lang), m.doWord(mb.Do))
		if s := c.Slots[i]; s.Choice() && !m.slotLed(s) {
			line = t.Lookup(textColStepLine, i+1, s.Label.In(lang), t.Lookup(textColChoice, m.slotOptions(s), m.doWord(mb.Do)))
		}
		out = append(out, m.wrapped(detailIndent, kittui.StyleText, line, width)...)
	}
	return out
}

// slotOptions are the titles of the recipes a question offers, joined with a slash.
func (m *Model) slotOptions(s recipe.Slot) string {
	var titles []string
	for _, n := range s.Recipes {
		rec, _ := m.sw.found.reg.Get(n)
		titles = append(titles, rec.Title.In(string(m.lang)))
	}
	return strings.Join(titles, " / ")
}

// slotLed says qhost leads one recipe of the slot already, which answers its question.
func (m *Model) slotLed(s recipe.Slot) bool {
	return slices.ContainsFunc(s.Recipes, func(n string) bool {
		r, ok := m.recipeNamed(n)
		return ok && r.det.Entry != nil && !r.det.Stale
	})
}

// canInstallCollection says some recipe of the collection still has to be installed or taken over.
func (m *Model) canInstallCollection(c recipe.Collection) bool {
	return slices.ContainsFunc(m.collectionMembers(c), func(mb recipe.Member) bool { return mb.Do != recipe.DoKeep })
}

// collectionInstall opens the form of the collection: the questions of its slots that qhost cannot answer, then the
// settings of the recipes they pick. With nothing to ask it shows the confirmation at once.
func (m *Model) collectionInstall(c recipe.Collection) tea.Cmd {
	lang := string(m.lang)
	var fields []kittui.FormField
	seen := map[string]bool{}
	for _, s := range c.Slots {
		if !s.Choice() || m.slotLed(s) {
			continue
		}
		f := kittui.FormField{ID: kittui.FieldID(s.Key), Kind: kittui.FieldChoice, Label: dataLabel(s.Label.In(lang)), Hint: dataLabel(s.Help.In(lang))}
		for _, n := range s.Recipes {
			rec, _ := m.sw.found.reg.Get(n)
			f.Choices = append(f.Choices, kittui.Choice{ID: kittui.ChoiceID(n), Text: rec.Title.In(lang)})
		}
		f.Value.Choice = f.Choices[0].ID
		fields = append(fields, f)
		// The settings of the recipes of the question come after it; a key two recipes share is asked once.
		for _, n := range s.Recipes {
			rec, _ := m.sw.found.reg.Get(n)
			for _, st := range rec.Settings {
				if !seen[st.Key] {
					seen[st.Key] = true
					fields = append(fields, kittui.FormField{ID: kittui.FieldID(st.Key), Kind: kittui.FieldText, Label: dataLabel(st.Label.In(lang)),
						Hint: dataLabel(st.Help.In(lang)), Value: kittui.FormValue{Text: st.Default}})
				}
			}
		}
	}
	if len(fields) == 0 {
		return m.askCollectionOver(c, nil, nil, nil, nil)
	}
	form := m.newSettingsForm(formRecipe, textTitleCollect, fields)
	if form == nil {
		return nil
	}
	title := c.Title.In(lang)
	form.form.SetLead(dataLabel(m.text.Lookup(textLeadCollect)))
	form.titleArg, form.rcp = title, &recipeForm{name: c.Name, collection: true}
	return m.openForm(form)
}

// submitCollection checks the answers as the root command does and asks for the change.
func (m *Model) submitCollection(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	t := m.text
	c, ok := m.sw.found.cols.Get(f.rcp.name)
	if !ok {
		f.problem(t.Lookup(textRcpGone), t.Lookup(textFormFix))
		return nil
	}
	choice, plain := map[string]string{}, map[string]string{}
	for _, s := range c.Slots {
		if s.Choice() && !m.slotLed(s) {
			choice[s.Key] = string(v[kittui.FieldID(s.Key)].Choice)
		}
	}
	for _, s := range c.Slots {
		for _, n := range s.Recipes {
			rec, _ := m.sw.found.reg.Get(n)
			if !s.Choice() || choice[s.Key] != n {
				continue
			}
			for _, st := range rec.Settings {
				if val := strings.TrimSpace(v[kittui.FieldID(st.Key)].Text); val != "" {
					plain[st.Key] = val
				}
			}
		}
	}
	members, err := c.PlanWith(m.sw.found.reg, m.find, choice, plain)
	if err != nil {
		f.problem(err.Error(), t.Lookup(textFormFix))
		return nil
	}
	return m.askCollectionOver(c, choice, plain, members, f)
}

// askCollectionOver asks for the collection once it is known which limits its new stacks go over; the form f, if any,
// closes once the confirmation is open.
func (m *Model) askCollectionOver(c recipe.Collection, choice, plain map[string]string, members []recipe.Member, f *settingsForm) tea.Cmd {
	if members == nil {
		var err error
		if members, err = c.PlanWith(m.sw.found.reg, m.find, choice, plain); err != nil {
			m.failure = m.text.Lookup(kittui.TextError, err.Error())
			return nil
		}
	}
	var brings []recipe.Recipe
	for _, mb := range members {
		if rec, _ := m.sw.found.reg.Get(mb.Recipe); mb.Do == recipe.DoInstall {
			brings = append(brings, rec)
		}
	}
	return m.withRecipesOver(brings, func(over []kittui.DialogLine) tea.Cmd {
		if m.askCollection(c, choice, plain, members, over) && f != nil {
			m.dropForm()
		}
		return nil
	})
}

// askCollection shows the sentence and the exact commands of every step; y hands the terminal to sudo, which runs
// them in order. over are lines for the end of the lead. It reports whether the confirmation is open.
func (m *Model) askCollection(c recipe.Collection, choice, plain map[string]string, members []recipe.Member, over []kittui.DialogLine) bool {
	t, lang := m.text, string(m.lang)
	args := []string{c.Name}
	for _, s := range c.Slots {
		if s.Choice() && choice[s.Key] != "" {
			args = append(args, s.Key+"="+choice[s.Key])
		}
	}
	args = append(args, settingArgs(plain)...)
	deploy := m.deploy != nil && !m.deploy.Installed()
	lead := []kittui.DialogLine{{Text: t.Lookup(textColNote)}}
	var commands []string
	for i, mb := range members {
		rec, _ := m.sw.found.reg.Get(mb.Recipe)
		lead = append(lead, kittui.DialogLine{Prefix: "  ", Text: t.Lookup(textColStepLine, i+1, rec.Title.In(lang), m.doWord(mb.Do)), Style: kittui.StyleHint})
		if mb.Do == recipe.DoKeep {
			continue
		}
		stepArgs, action := []string{mb.Recipe}, hostchange.ActionRecipeTakeOver
		if mb.Do == recipe.DoInstall {
			action = hostchange.ActionRecipeInstall
			stepArgs = append(stepArgs, settingArgs(mb.Settings)...)
			if _, container := rec.Stack(); container && deploy {
				stepArgs = append(stepArgs, hostchange.OptionEnableDeploy)
			}
		}
		plan, err := m.hostRegistry().Describe(action, stepArgs, nil)
		if err != nil {
			m.failure = t.Lookup(kittui.TextError, err.Error())
			return false
		}
		for _, cmd := range plan.Commands {
			commands = append(commands, cmd.Display())
		}
	}
	if deploy {
		args = append(args, hostchange.OptionEnableDeploy)
		lead = append(lead, kittui.DialogLine{Text: t.Lookup(textRcpEnableDeploy), Style: kittui.StyleWarn})
	}
	lead = append(lead, over...)
	question := t.Lookup(textAskCollect, c.Title.In(lang))
	ask := hostAsk{id: "software.install", args: args, question: question,
		apply: append(append([]string{"software", "install"}, args...), "--confirm", "--output", "json"),
		then:  func(bool) tea.Cmd { return m.readSoftware() }}
	run := func() tea.Cmd { return m.runHostChange(ask) }
	m.askChange(question, t.Lookup(textColConsequence), false, false, lead, commands,
		func() tea.Cmd { return m.beforeInstall(run, nil) }, nil)
	return m.modal != nil
}

// settingArgs are the settings as key=value arguments, in the order of their keys.
func settingArgs(values map[string]string) []string {
	var out []string
	for k, v := range values {
		out = append(out, k+"="+v)
	}
	slices.Sort(out)
	return out
}
