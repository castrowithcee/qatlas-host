package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The purpose area Deployment is shown or hidden as a whole. Hiding it only takes it and its screens out of the
// interface: Stacks, Changes, Runs, Containers, Proposals and the settings of the deploy service instances. No service stops
// and nothing is removed. The choice is the file only root writes (see DeploySetup); without a deploy setup in the
// model, as in tests of other screens, Deployment is always shown.

// deployAreas are Deployment and its screens, the stack detail among them; deployPages are its Settings pages.
var (
	deployAreas = []kittui.AreaID{areaDeployment, areaStacks, areaChanges, areaRuns, areaContainers, areaProposals, areaDetail}
	deployPages = []settingsPage{pageCreds, pageWindow, pageNotify, pageHooks, pageBackups, pageLimits}
)

// deployShown reports whether Deployment is shown.
func (m *Model) deployShown() bool { return m.deploy == nil || m.choice.On }

func (m *Model) areaHidden(id kittui.AreaID) bool {
	switch id {
	case areaControl:
		return !m.ctl.on
	}
	return !m.deployShown() && slices.Contains(deployAreas, id)
}

func (m *Model) pageHidden(p settingsPage) bool {
	if p == pageHost {
		return !m.hasHostSettings()
	}
	return !m.deployShown() && slices.Contains(deployPages, p)
}

// readChoice reads the choice again. A screen that became hidden is left for the first one that is not.
func (m *Model) readChoice() {
	m.readControlArea()
	if m.deploy != nil {
		m.choice = m.deploy.Area()
	}
	if m.areaHidden(m.area) {
		m.area, m.ov.from = areaOverview, ""
	}
	if m.set != nil && m.pageHidden(m.set.page) {
		m.set.page, m.set.form = pageGeneral, nil
	}
}

// startArea reads the choice and shows the area the interface starts in on its first sub-tab, when it is shown.
func (m *Model) startArea(id kittui.AreaID) {
	m.readChoice()
	for _, a := range m.shownAreas() {
		switch {
		case a.ID != id:
		case len(a.Tabs) > 0:
			m.area = screenOf(id, a.Tabs[0].ID)
			if m.area == areaSystem {
				m.sys.page = systemPage(a.Tabs[0].ID) // Host and Monitoring share the screen
			}
		default:
			m.area = id
		}
	}
}

// filterAreas takes the hidden areas out of as, and the hidden pages out of Settings.
func (m *Model) filterAreas(as []kittui.Area) []kittui.Area {
	as = slices.DeleteFunc(as, func(a kittui.Area) bool { return m.areaHidden(a.ID) })
	for i := range as {
		if as[i].ID == areaPlatform {
			as[i].Tabs = slices.DeleteFunc(as[i].Tabs, func(t kittui.Tab) bool { return m.pageHidden(settingsPage(t.ID)) })
		}
	}
	return as
}

// shownAreas are the areas of the tab line.
func (m *Model) shownAreas() []kittui.Area { return m.filterAreas(areas()) }

// areaDone is the answer of a change of the choice.
type areaDone struct{ on bool }

func (d areaDone) finish(m *Model, done func(string, ...string)) tea.Cmd {
	m.readChoice()
	if d.on && !m.deploy.Installed() {
		// The choice is made; without a deploy service the setup follows, as it does from the stacks area.
		m.afterWrite()
		return tea.Batch(m.beginSetup(), m.reloadNow())
	}
	text := textDoneAreaOff
	if d.on {
		text = textDoneAreaOn
	}
	done(m.text.Lookup(text))
	return m.reloadNow()
}

func (m *Model) areaLines(width int) []string {
	t := m.text
	body, style := t.Lookup(textAreaOnBody), kittui.StyleText
	switch {
	case m.choice.Problem != "":
		body, style = t.Lookup(textAreaProblem, kittui.Escape(m.choice.Problem)), kittui.StyleFail
	case !m.deployShown():
		body, style = t.Lookup(textAreaOffBody), kittui.StyleWarn
	case m.deploy != nil && !m.deploy.Installed():
		body += " " + t.Lookup(textAreaOnNoService)
	}
	return m.framed(t.Lookup(textAreaDeployment), "", width, 0, func(width int) []string { return m.wrapped(detailIndent, style, body, width) })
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
