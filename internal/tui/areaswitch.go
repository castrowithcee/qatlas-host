package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The purpose area Deployment is shown or hidden as a whole. Hiding it only takes its screens out of the interface:
// the stacks, runs and containers areas and the Settings tabs of the deploy service instances. No service stops
// and nothing is removed. The choice is the file only root writes (see DeploySetup); without a deploy setup in the
// model, as in tests of other screens, Deployment is always shown.

// deployAreas are the areas that belong to Deployment, the stack detail among them; deployPages are its Settings tabs.
var (
	deployAreas = []kittui.AreaID{areaStacks, areaRuns, areaContainers, areaDetail}
	deployPages = []settingsPage{pageCreds, pageWindow, pageNotify, pageHooks, pageBackups}
)

// deployShown reports whether Deployment is shown.
func (m *Model) deployShown() bool { return m.deploy == nil || m.choice.On }

func (m *Model) areaHidden(id kittui.AreaID) bool {
	return !m.deployShown() && slices.Contains(deployAreas, id)
}

func (m *Model) pageHidden(p settingsPage) bool {
	return !m.deployShown() && slices.Contains(deployPages, p)
}

// shownCount is the number of areas of the tab line for the host side deploy.
func shownCount(deploy DeploySetup) int {
	if deploy == nil || deploy.Area().On {
		return len(areas())
	}
	n := 0
	for _, a := range areas() {
		if !slices.Contains(deployAreas, a.ID) {
			n++
		}
	}
	return n
}

// readChoice reads the choice again. A screen that became hidden is left for the first one that is not, and the
// digit keys are bound again for the areas that are shown.
func (m *Model) readChoice() tea.Cmd {
	if m.deploy == nil {
		return nil
	}
	m.choice = m.deploy.Area()
	if m.areaHidden(m.area) {
		m.area, m.ov.from = areaOverview, ""
	}
	if m.set != nil && m.pageHidden(m.set.page) {
		m.set.page, m.set.form = pageGeneral, nil
	}
	return m.rekey()
}

// rekey builds the key tables and what holds them again when the number of shown areas changed; a model that is
// still being built has them right already.
func (m *Model) rekey() tea.Cmd {
	n := len(m.shownAreas())
	if n == m.keyAreas || m.set == nil {
		return nil
	}
	keys, all, err := newKeymaps(m.charset, n)
	if err != nil {
		return nil
	}
	m.keys, m.allKeys, m.keyAreas = keys, all, n
	return m.relocalize(m.lang)
}

// startArea reads the choice and shows the area the interface starts in, when it is shown.
func (m *Model) startArea(id kittui.AreaID) {
	m.readChoice()
	if slices.ContainsFunc(m.shownAreas(), func(a kittui.Area) bool { return a.ID == id }) {
		m.area = id
	}
}

// filterAreas takes the hidden areas and Settings tabs out of as, in place of a copy of the full list.
func (m *Model) filterAreas(as []kittui.Area) []kittui.Area {
	out := make([]kittui.Area, 0, len(as))
	for _, a := range as {
		if m.areaHidden(a.ID) {
			continue
		}
		if a.ID == areaSettings {
			a.Tabs = slices.DeleteFunc(slices.Clone(a.Tabs), func(t kittui.Tab) bool { return m.pageHidden(settingsPage(t.ID)) })
		}
		out = append(out, a)
	}
	return out
}

// shownAreas are the areas of the tab line.
func (m *Model) shownAreas() []kittui.Area { return m.filterAreas(areas()) }

// areaKey is the key that opens the area id, taken from its place in the tab line.
func (m *Model) areaKey(id kittui.AreaID) string {
	i := slices.IndexFunc(m.shownAreas(), func(a kittui.Area) bool { return a.ID == id })
	if i < 0 || i >= len(areaKeys) {
		return ""
	}
	return areaKeys[i]
}

// areaDone is the answer of a change of the choice.
type areaDone struct{ on bool }

func (d areaDone) finish(m *Model, done func(string, ...string)) tea.Cmd {
	rekeyed := m.readChoice()
	if d.on && !m.deploy.Installed() {
		// The choice is made; without a deploy service the setup follows, as it does from the stacks area.
		m.afterWrite()
		return tea.Batch(rekeyed, m.beginSetup(), m.reloadNow())
	}
	text := textDoneAreaOff
	if d.on {
		text = textDoneAreaOn
	}
	done(m.text.Lookup(text))
	return tea.Batch(rekeyed, m.reloadNow())
}

func (m *Model) areaLines(width int) []string {
	t := m.text
	state, body, style := t.Lookup(textAreaOn), t.Lookup(textAreaOnBody), kittui.StyleText
	switch {
	case m.choice.Problem != "":
		state, body, style = t.Lookup(textAreaUnusable), t.Lookup(textAreaProblem, kittui.Escape(m.choice.Problem)), kittui.StyleFail
	case !m.deployShown():
		state, body, style = t.Lookup(textAreaOff), t.Lookup(textAreaOffBody), kittui.StyleWarn
	case m.deploy != nil && !m.deploy.Installed():
		body += " " + t.Lookup(textAreaOnNoService)
	}
	return m.framed(t.Lookup(textAreaDeployment), state, width, 0, func(width int) []string { return m.wrapped(detailIndent, style, body, width) })
}

// areaHints are the keys of the page: the switch, once the choice can be written.
func (m *Model) areaHints() []kittui.Hint {
	if m.deploy == nil || m.choice.Problem != "" {
		return nil
	}
	label := textKeyAreaOff
	if !m.deployShown() {
		label = textKeyAreaOn
	}
	return []kittui.Hint{{Action: actEdit, Label: label, Priority: 3}}
}

// areaAction switches Deployment: e asks to flip the choice.
func (m *Model) areaAction(id kittui.ActionID) (cmd tea.Cmd, handled bool) {
	if id != actEdit || m.deploy == nil || m.choice.Problem != "" {
		return nil, false
	}
	m.askArea(!m.deployShown())
	return nil, true
}

// askArea asks to show Deployment (on) or hide it. Hiding says that a deploy service that is set up keeps running.
func (m *Model) askArea(on bool) {
	t, set := m.text, m.deploy.Installed()
	question, consequence, command := textAskAreaOff, textWhatAreaOff, "off"
	switch {
	case on && set:
		question, consequence, command = textAskAreaOn, textWhatAreaOn, "on"
	case on:
		question, consequence, command = textAskAreaOn, textWhatAreaOnSetup, "on"
	case !set:
		consequence = textWhatAreaOffNoService
	}
	m.askSetting(settingChange{title: textTitleAreas, question: t.Lookup(question), consequence: t.Lookup(consequence),
		op: opAreas,
		direct: func(Backend) (any, error) {
			return areaDone{on}, m.deploy.SetArea(m.ctx, on)
		},
		args: []string{"area", command, "deploy", "--output", "json"},
		decode: func(r sudoRun) (any, bool) {
			var v struct {
				Deploy string `json:"deploy"`
			}
			return areaDone{on}, r.decode(&v) && v.Deploy == command
		}})
}
