package tui

import (
	"encoding/json"
	"slices"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore/guided"
)

// Running a step. The command of the step notes what became of it, so the page shows the progress read afterwards and
// not what the run printed: a run whose terminal or session died is seen the same way.

// formGuideVault asks for what opens the vault of the old server.
const formGuideVault formKind = 942

// The ways to open the vault of the old server.
const (
	guideByPassphrase  = "passphrase"
	guideByRecoveryKey = "recovery"
)

// maxGuideArgs is the most arguments of a command that a small question shows; a longer one gets a sheet.
const maxGuideArgs = 14

// askGuideRun asks to run the step with the ticked entries, for the vault after its secret.
func (m *Model) askGuideRun() tea.Cmd {
	g := &m.bk.guide
	if g.open == guided.StepQhost && slices.Contains(m.guideTicked(), hostchange.RestoreQhostVault) {
		f := m.newSettingsForm(formGuideVault, textTitleGdVault, []kittui.FormField{
			{ID: "way", Kind: kittui.FieldChoice, Label: textFieldGdWay, Hint: textHintGdWay, Choices: []kittui.Choice{
				choice(guideByPassphrase, textGdByPassphrase), choice(guideByRecoveryKey, textGdByRecovery)}},
			maskedField("secret", textFieldGdSecret, textHintGdSecret)})
		if f != nil {
			f.form.SetLead(textLeadGdVault)
		}
		return m.openForm(f)
	}
	m.askGuideStep(nil)
	return nil
}

// submitGuideVault takes the secret of the vault and asks to run the step. The form closes with the question, and the
// secret goes with every answer: it only ever reaches the standard input of the command.
func (m *Model) submitGuideVault(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	secret := []byte(v["secret"].Text)
	if len(secret) == 0 {
		f.problems(m.bad("secret", textProblemRequired))
		return nil
	}
	more := []string{"--stdin"}
	if v["way"].Choice == guideByRecoveryKey {
		more = append(more, "--recovery-key")
	}
	m.dropForm()
	m.askGuideStep(secret, more...)
	return nil
}

// askGuideStep asks to run the open step with the ticked entries.
func (m *Model) askGuideStep(secret []byte, more ...string) {
	g, t := &m.bk.guide, m.text
	id, ids := g.open, m.guideTicked()
	step, _ := guided.Lookup(id)
	args := step.Args(g.view.Target, g.view.Snapshot, hostrestore.Choose(g.step.entries, ids), true, append(more, "--output", "json")...)
	what := textWhatGdRun
	switch {
	case step.Deadline:
		what = textWhatGdTimed
	case id == guided.StepQhost:
		what = textWhatGdQhost
	case id == guided.StepStacks:
		what = textWhatGdStacks
	}
	added := m.guideAdded(ids)
	a := sudoAsk{lead: added, danger: id == guided.StepStacks && len(added) > 0, title: textTitleGdRun, question: t.Lookup(textAskGdRun, t.Lookup(guideTitle(id)), len(ids)), consequence: t.Lookup(what), args: args,
		run: func() tea.Cmd { return m.runGuideStep(id, args, secret) }, drop: func() { clear(secret) }}
	if len(args) > maxGuideArgs {
		a.body = func(width int) []string {
			var lines []string
			for _, l := range added {
				lines = append(lines, m.wrapped(detailMargin, l.Style, l.Text, width)...)
			}
			return lines
		}
	}
	m.askSudo(a)
}

// maxGuideAdded is how many entries the question names that the step leaves out by itself.
const maxGuideAdded = 6

// guideAdded names the ticked entries that the step leaves out by itself, with the reason to think twice.
func (m *Model) guideAdded(ids []string) []kittui.DialogLine {
	var lines []kittui.DialogLine
	more := 0
	for _, e := range m.bk.guide.step.entries {
		switch {
		case e.Selected || !slices.Contains(ids, e.ID):
			continue
		case len(lines) == maxGuideAdded:
			more++
			continue
		}
		text := m.guideName(e.ID, e.Kind, e.Name)
		if why := m.guideFirst(e.Reason); why != "" && why != m.guideReason(leftOutUnlessTicked) {
			text += ": " + why
		}
		lines = append(lines, kittui.DialogLine{Text: kittui.Escape(text), Style: kittui.StyleWarn})
	}
	if more > 0 {
		lines = append(lines, kittui.DialogLine{Text: m.text.Lookup(textGdMoreAdded, more), Style: kittui.StyleWarn})
	}
	return lines
}

// runGuideStep runs the command of the step. One without a secret shows its progress in the terminal.
func (m *Model) runGuideStep(id guided.ID, args []string, secret []byte) tea.Cmd {
	g := &m.bk.guide
	if m.sys.busy {
		clear(secret)
		m.warn(m.text.Lookup(textActionBusy))
		return nil
	}
	g.running, g.step.problem = id, ""
	req := HostRequest{Args: args, Secret: secret, Live: len(secret) == 0}
	return m.runHost(req, func(out []byte, err error) tea.Cmd {
		return m.guideStepRan(id, out, err)
	})
}

// guideStepRan reads the progress after the run. What the progress does not know, as a password of sudo that was not
// given, stands on the page.
func (m *Model) guideStepRan(id guided.ID, out []byte, err error) tea.Cmd {
	g := &m.bk.guide
	g.running = ""
	problem := ""
	if err != nil {
		problem = m.sudoProblem(out, err)
	}
	if g.open == id {
		g.step = guideStep{gen: g.step.gen + 1}
	}
	var service tea.Cmd
	if id == guided.StepQhost {
		service = m.awaitHostService()
	}
	read := m.changeGuide(guideArgs(), func() tea.Cmd {
		if g.open == id && problem != "" && m.guideStepView(id).Error == "" {
			g.step.problem = problem
		}
		return m.readRevert()
	})
	return tea.Batch(service, read)
}

// noteGuideNothing notes a step whose entries leave nothing to take over, which its command does without a change, and
// goes on.
func (m *Model) noteGuideNothing() tea.Cmd {
	g := &m.bk.guide
	step, _ := guided.Lookup(g.open)
	return m.runGuide(step.Args(g.view.Target, g.view.Snapshot, hostrestore.Selection{}, true, "--output", "json"), func(r sudoRun) tea.Cmd {
		if !json.Valid(r.out) || r.code != "" {
			g.step.problem = r.problem
			return nil
		}
		return m.changeGuide(guideArgs(), m.goOnGuide)
	})
}

// skipGuideStep leaves the step out and goes on.
func (m *Model) skipGuideStep() tea.Cmd {
	return m.changeGuide(guideArgs("skip", string(m.bk.guide.open)), m.goOnGuide)
}

// finishGuideStep marks the step as done, which only the person can tell, and goes on.
func (m *Model) finishGuideStep(more ...string) tea.Cmd {
	return m.changeGuide(guideArgs(append([]string{"done", string(m.bk.guide.open)}, more...)...), m.goOnGuide)
}

// askGuideConfirm asks to confirm the change that waits, from this login. The command refuses one that began before the
// change.
func (m *Model) askGuideConfirm(s guided.StepView) {
	t := m.text
	m.askChange(t.Lookup(textAskGdConfirm, t.Lookup(guideTitle(s.ID))), t.Lookup(textRevertWhat, m.alertTime(s.RevertAt)), false, false, nil,
		[]string{"qhost host confirm " + s.Entry}, func() tea.Cmd { return m.runRevertConfirm(s.Entry) }, nil)
}
