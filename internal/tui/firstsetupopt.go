package tui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	hostareas "github.com/castrowithcee/qatlas-host/internal/areas"
	"github.com/castrowithcee/qatlas-host/internal/host/firstsetup"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// The optional steps after the required ones: each one is offered with its recommendation, runs as root actions with
// the usual question and can be skipped with s. A skipped step stays open and is named on the closing list.

const (
	formFsAreas formKind = 922

	fieldFsAreas = "areas"
)

// fsOffered is the optional step that is offered now.
func (m *Model) fsOffered() firstsetup.Step {
	s := &m.sec.setup
	step, _ := s.st.NextOptional(s.skipped)
	return step
}

// fsOffer is the root actions of an optional step. The updates need the place of the host updates in the schedule: with
// none the step offers nothing but the way to skip it.
func (m *Model) fsOffer(step firstsetup.Step) []firstsetup.Action {
	s := &m.sec.setup
	if step != firstsetup.StepUpdates {
		return s.st.OptionalActions(step)
	}
	days, start, ok := m.fsUpdatesTime()
	if !ok {
		return nil
	}
	return []firstsetup.Action{s.st.AutoAction(days, start, s.sched.Zone)}
}

// fsUpdatesTime is the place of the host updates in the schedule as AutoAction takes it: the days and the start in
// minutes of the day.
func (m *Model) fsUpdatesTime() ([]string, int, bool) {
	place, ok := m.fsUpdatesPlace()
	var hour, minute int
	if !ok {
		return nil, 0, false
	}
	if _, err := fmt.Sscanf(place.Start, "%d:%d", &hour, &minute); err != nil {
		return nil, 0, false
	}
	return place.Days, hour*60 + minute, true
}

func (m *Model) fsUpdatesPlace() (SchedulePlace, bool) {
	return autoPage{sched: m.sec.setup.sched}.autoPlace()
}

// fsSkip is s on the page: it leaves the offered step for later.
func (m *Model) fsSkip() tea.Cmd {
	if p, _ := m.fsNext(); p == setupOffer {
		m.fsLeave(m.fsOffered())
	}
	return nil
}

// fsLeave takes the step out of the offers of this run.
func (m *Model) fsLeave(step firstsetup.Step) {
	s := &m.sec.setup
	if s.skipped == nil {
		s.skipped = map[firstsetup.Step]bool{}
	}
	s.skipped[step] = true
}

// fsOptionalAsk adds the sentence and the notes of the optional actions to their question.
func (m *Model) fsOptionalAsk(a firstsetup.Action, ask *hostAsk) {
	t, s := m.text, &m.sec.setup
	switch a.ID {
	case hostchange.ActionFirewallEnable:
		ports := make([]string, len(s.st.Ports))
		for i, p := range s.st.Ports {
			ports[i] = strconv.Itoa(p)
		}
		ask.question, ask.revertAfter = t.Lookup(textAskFsFirewall), sshRevertAfter
		ask.lead = []kittui.DialogLine{{Text: t.Lookup(textAskFsFwWhat, strings.Join(ports, ", "))},
			{Text: t.Lookup(textAskFsFwBack, sshRevertAfter), Style: kittui.StyleWarn}}
		ask.doneBack = func(string) string { return t.Lookup(textFsFwDone, sshRevertAfter) }
	case hostchange.ActionFirewallContainers:
		ask.question = t.Lookup(textAskFwContainers)
		// Asking is enough to leave the step: a refusal (no Docker service, another backend) means there is nothing to
		// turn on here, a no means the person wants none, and a run that works shows the step done.
		m.fsLeave(firstsetup.StepContainers)
	case hostchange.ActionUpdatesAutoSetup:
		place, _ := m.fsUpdatesPlace()
		req, _ := m.fsUpdatesRequest(a)
		ask.question = t.Lookup(textAskAuto, m.selectWord(req.Select), m.askBootWord(req.Reboot))
		ask.lead = m.autoAskLead(s.st.Auto, place, req)
	case hostchange.ActionRecipeInstall:
		ask.question = t.Lookup(textAskRcpInstall, a.Args[0])
		if slices.Contains(a.Args, hostchange.OptionEnableDeploy) {
			ask.lead = []kittui.DialogLine{{Text: t.Lookup(textRcpEnableDeploy), Style: kittui.StyleWarn}}
		}
		if a.Args[0] != firstsetup.BanRecipe {
			return
		}
		ask.lead = []kittui.DialogLine{{Text: t.Lookup(textAskFsBans, fail2banDefault("bantime"), fail2banDefault("maxretry"), fail2banDefault("findtime"))}}
	case hostchange.ActionRecipeTakeOver:
		ask.question = t.Lookup(textAskRcpTakeOver, a.Args[0])
	}
}

// fsUpdatesRequest reads the request back from the arguments of the action.
func (m *Model) fsUpdatesRequest(a firstsetup.Action) (hostchange.AutoSetupRequest, bool) {
	place, ok := m.fsUpdatesPlace()
	if !ok || len(a.Args) < 2 {
		return hostchange.AutoSetupRequest{}, false
	}
	return hostchange.AutoSetupRequest{Select: a.Args[0], Reboot: a.Args[1] == hostchange.WordReboot, Days: place.Days,
		Zone: m.sec.setup.sched.Zone, Install: slices.Contains(a.Args, "install")}, true
}

// fail2banDefault is the value a setting of the recipe has unless the person changes it.
func fail2banDefault(key string) string {
	for _, s := range recipes.Fail2ban().Settings {
		if s.Key == key {
			return s.Default
		}
	}
	return ""
}

// areaChoices are the purpose areas of the step with their labels.
var areaChoices = []struct {
	area  string
	label kittui.TextID
}{{hostareas.Deploy, textAreaDeployment}, {hostareas.Control, textAreaControl}}

// fsAreaOn is whether the area is shown now.
func (m *Model) fsAreaOn(area string) bool {
	if area == hostareas.Deploy {
		return m.deploy != nil && m.deploy.Area().On
	}
	m.readControlArea()
	return m.ctl.on
}

// fsAreasForm asks which purpose areas to show.
func (m *Model) fsAreasForm() tea.Cmd {
	if m.sec.setup.src.SetArea == nil {
		return nil
	}
	field := kittui.FormField{ID: fieldFsAreas, Kind: kittui.FieldMultiple, Label: textFieldFsAreas, Hint: textHintFsAreas}
	for _, c := range areaChoices {
		field.Choices = append(field.Choices, choice(c.area, c.label))
		if m.fsAreaOn(c.area) {
			field.Value.Selected = append(field.Value.Selected, kittui.ChoiceID(c.area))
		}
	}
	f := m.newSettingsForm(formFsAreas, textTitleFsAreas, []kittui.FormField{field})
	if f != nil {
		f.form.SetLead(textLeadFsAreas)
	}
	return m.openForm(f)
}

// fsAreaChange is one area to switch.
type fsAreaChange struct {
	area string
	on   bool
}

func (m *Model) submitFsAreas(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	t := m.text
	var changes []fsAreaChange
	var lines []kittui.DialogLine
	for _, c := range areaChoices {
		on := slices.Contains(v[fieldFsAreas].Selected, kittui.ChoiceID(c.area))
		if on == m.fsAreaOn(c.area) {
			continue
		}
		changes = append(changes, fsAreaChange{c.area, on})
		id := textFsAreaShow
		if !on {
			id = textFsAreaHide
		}
		lines = append(lines, kittui.DialogLine{Text: t.Lookup(id, t.Lookup(c.label))})
	}
	if len(changes) == 0 {
		m.dropForm()
		m.fsLeave(firstsetup.StepAreas)
		return nil
	}
	m.dropForm()
	m.askLines(textTitleFsAreas, t.Lookup(textAskFsAreas), t.Lookup(textWhatFsAreas), lines, false, func() tea.Cmd {
		return m.fsWriteAreas(changes)
	})
	return nil
}

// fsAreasMsg is the result of writing the choices.
type fsAreasMsg struct {
	changes []fsAreaChange
	err     error
}

func (m *Model) fsWriteAreas(changes []fsAreaChange) tea.Cmd {
	set := m.sec.setup.src.SetArea
	return func() tea.Msg {
		for _, c := range changes {
			if err := set(c.area, c.on); err != nil {
				return fsAreasMsg{changes, err}
			}
		}
		return fsAreasMsg{changes: changes}
	}
}

// step takes the result: a failure is shown, a success ends the step and, where Deployment is switched on without a
// deploy service, goes on with its setup.
func (msg fsAreasMsg) step(m *Model) tea.Cmd {
	if msg.err != nil {
		m.failure = m.text.Lookup(kittui.TextError, msg.err.Error())
		return nil
	}
	m.fsLeave(firstsetup.StepAreas)
	m.readChoice()
	cmds := []tea.Cmd{m.readFirstSetup()}
	if i := slices.Index(msg.changes, fsAreaChange{hostareas.Deploy, true}); i >= 0 && m.deploy != nil && !m.deploy.Installed() {
		cmds = append(cmds, m.beginSetup())
	}
	return tea.Batch(cmds...)
}
