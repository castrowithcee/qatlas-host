package tui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	"github.com/castrowithcee/qatlas-kit/output"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/hostrestore/guided"
)

// The third page of Backups leads through the restore of a whole host. It keeps no progress of its own: the commands
// `backup restore-host` and `backup restore-…` read and note it as root, so the page goes on where the restore stands,
// also in a new login. The overview lists the steps, and each step has a page of its own in place of the list.

// bkWhole is the page that leads through the restore of a whole host.
const bkWhole backupPage = "whole"

// The actions of the page beyond the standard ones: the next step, and a step that is done once more.
const (
	actGuideNext  kittui.ActionID = "guidenext"
	actGuideAgain kittui.ActionID = "guideagain"
)

func guideKeys() []kittui.Action {
	return []kittui.Action{act(actGuideNext, kittui.LevelLetter, textKeyGdNext, "N"), act(actGuideAgain, kittui.LevelLetter, textKeyGdAgain, "a")}
}

// guideState is the restore as it was read last and the page shown.
type guideState struct {
	view          guided.View
	read, reading bool
	// err is why the progress could not be read; unusable says that only discarding it helps.
	err      string
	unusable bool
	list     *kittui.List
	lang     i18n.Lang
	// open is the step whose page is shown; empty shows the overview.
	open guided.ID
	step guideStep
	// running is the step this interface runs right now.
	running guided.ID
	svc     guideService
	checked guideCheck
}

// guideShown says that the page is on the screen.
func (m *Model) guideShown() bool { return m.area == areaBackups && m.bk.page == bkWhole }

// guideArgs are the arguments of a command of the progress, which prints the restore as it stands then.
func guideArgs(more ...string) []string {
	return append(append([]string{"backup", "restore-host"}, more...), "--output", "json")
}

// runGuide runs a command as root while the interface stays on the screen; sudo asks for the password first where it
// has to. Where sudo keeps no password, the command runs on the terminal, which asks once more.
func (m *Model) runGuide(args []string, done func(sudoRun) tea.Cmd) tea.Cmd {
	if m.sys.busy {
		m.warn(m.text.Lookup(textActionBusy))
		return nil
	}
	return m.runHost(HostRequest{Args: args, EmptyInput: true}, func(out []byte, err error) tea.Cmd {
		if ranWithoutPrompt(err) && noCredential(stderrLines(err)) {
			return m.runSudo(args, done)
		}
		return done(sudoRun{out: out, problem: m.sudoProblem(out, err), code: commandCode(err)})
	})
}

// readGuide reads the progress again.
func (m *Model) readGuide() tea.Cmd {
	return m.changeGuide(guideArgs(), nil)
}

// changeGuide runs a command of the progress and takes over what it prints. then runs after it when the progress could
// be read.
func (m *Model) changeGuide(args []string, then func() tea.Cmd) tea.Cmd {
	g := &m.bk.guide
	if g.reading {
		return nil
	}
	cmd := m.runGuide(args, func(r sudoRun) tea.Cmd {
		g.reading = false
		resume := m.restore.resume
		m.restore.resume = false
		m.readRestorePending()
		var v guided.View
		if !r.decode(&v) || r.code != "" || len(v.Steps) == 0 {
			g.err, g.unusable = r.problem, r.code == string(output.CodeConfigInvalid)
			return nil
		}
		g.view, g.read, g.err, g.unusable = v, true, "", false
		m.fillGuide()
		if g.open != "" && !g.step.read {
			m.fillGuideStep()
		}
		if resume {
			return m.openGuideStep(v.Next)
		}
		if then == nil {
			return nil
		}
		return then()
	})
	g.reading = cmd != nil
	return cmd
}

// refreshGuide reads the progress again after a change that another page made. While the page is not shown it is only
// forgotten, so that no password is asked for out of the blue.
func (m *Model) refreshGuide() tea.Cmd {
	g := &m.bk.guide
	if !g.read {
		return nil
	}
	if !m.guideShown() {
		g.read = false
		return nil
	}
	return m.readGuide()
}

// enterGuide is the page when it opens: an interface that runs as root reads on its own, any other waits for the person,
// since sudo may ask for the password.
func (m *Model) enterGuide() tea.Cmd {
	if g := &m.bk.guide; g.read || g.err != "" || m.euid() != 0 || m.root.run == nil {
		return nil
	}
	return m.readGuide()
}

// reloadGuide is the reload key on the page.
func (m *Model) reloadGuide() tea.Cmd {
	if !m.guideShown() {
		return nil
	}
	return m.readGuide()
}

// guideStepView is a step as it was read last.
func (m *Model) guideStepView(id guided.ID) guided.StepView {
	s, _ := m.bk.guide.view.Step(id)
	return s
}

// guideNext is the step to go on with after the one shown: the first open one behind it, else what the progress names.
// A step that failed or waits for its confirmation holds back no other.
func (m *Model) guideNext() guided.ID {
	g := &m.bk.guide
	behind := false
	for _, s := range g.view.Steps {
		if behind && s.State == guided.Open {
			return s.ID
		}
		behind = behind || s.ID == g.open
	}
	if g.view.Next == g.open {
		return ""
	}
	return g.view.Next
}

// goOnGuide opens the next step, or the overview when none is left.
func (m *Model) goOnGuide() tea.Cmd {
	return m.openGuideStep(m.guideNext())
}

// guideOverdue says that the time to confirm a waiting step is over, also when the progress was read before that.
func (m *Model) guideOverdue(s guided.StepView) bool {
	return s.State == guided.Waiting && (s.Cause == guided.Overdue || !m.now().Before(s.RevertAt))
}

// guideLeft is the time left to confirm a step, in words.
func (m *Model) guideLeft(at time.Time) string {
	d := at.Sub(m.now())
	if d < time.Minute {
		return m.text.Lookup(textRevertLeftSec, int(d.Seconds())+1)
	}
	return m.text.Lookup(textRevertLeftMin, int((d+time.Minute-1)/time.Minute))
}

// guideHelpState is the state of the page for the help: the step shown.
func (m *Model) guideHelpState() string {
	if !m.guideShown() {
		return ""
	}
	return string(m.bk.guide.open)
}

// guideView draws the page.
func (m *Model) guideView(width, height int) string {
	g := &m.bk.guide
	switch {
	case g.err != "":
		return m.guideLines(m.guideProblem(width), height)
	case !g.read && g.reading:
		return m.line(detailMargin, kittui.StyleHint, m.text.Lookup(textGdReading), width)
	case !g.read:
		return m.guideLines(m.wrapped(detailMargin, kittui.StyleText, m.text.Lookup(textGdIntro), width), height)
	case g.open != "":
		return m.guideStepPage(width, height)
	}
	return m.guideOverview(width, height)
}

func (m *Model) guideLines(lines []string, height int) string {
	return strings.Join(lines[:min(len(lines), max(height, 0))], "\n")
}

// guideProblem says why there is nothing to show and what helps.
func (m *Model) guideProblem(width int) []string {
	g, t := &m.bk.guide, m.text
	head, then := textGdUnread, textGdUnreadThen
	if g.unusable {
		head, then = textGdUnusable, textGdUnusableThen
	}
	lines := append(m.wrapped(detailMargin, kittui.StyleFail, t.Lookup(head), width), "")
	lines = append(append(lines, m.wrapped(detailMargin, kittui.StyleText, g.err, width)...), "")
	return append(lines, m.wrapped(detailMargin, kittui.StyleHint, t.Lookup(then), width)...)
}
