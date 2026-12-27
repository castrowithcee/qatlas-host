package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// SelfUpdateStatus is what the release server says about qhost itself.
type SelfUpdateStatus struct {
	Installed, Latest string
	Available         bool
}

// SelfUpdateCheck asks for the newest release without installing anything; it needs no root.
type SelfUpdateCheck func(ctx context.Context) (SelfUpdateStatus, error)

// selfUpdateMsg carries the answer of the check that U starts.
type selfUpdateMsg struct {
	status SelfUpdateStatus
	err    error
}

// selfUpdateArgs install the newest release; the command needs root and asks no question of its own.
var selfUpdateArgs = []string{"update", "--confirm", "--yes", "--output", "json"}

// beginSelfUpdate checks for a newer release of qhost off the event loop; the installation is asked afterwards.
func (m *Model) beginSelfUpdate() tea.Cmd {
	if m.selfCheck == nil {
		m.info(m.text.Lookup(textSelfUpdateNone))
		return nil
	}
	if m.settingsBusy() || m.busy() {
		m.info(m.text.Lookup(textActionBusy))
		return nil
	}
	m.info(m.text.Lookup(textSelfUpdateChecking))
	ctx, check := m.ctx, m.selfCheck
	return func() tea.Msg {
		st, err := check(ctx)
		return selfUpdateMsg{status: st, err: err}
	}
}

// applySelfUpdateCheck says that qhost is current, or asks to install the newer release.
func (m *Model) applySelfUpdateCheck(msg selfUpdateMsg) {
	t := m.text
	m.msgs.Drop()
	switch {
	case msg.err != nil:
		m.msgs.Report(m.now(), "selfupdate.check", kittui.MessageError, m.errorText(msg.err))
	case !msg.status.Available:
		m.msgs.Settle("selfupdate.check")
		m.done(t.Lookup(textSelfUpdateCurrent, msg.status.Installed))
	default:
		m.msgs.Settle("selfupdate.check")
		m.askSelfUpdate(msg.status)
	}
}

// askSelfUpdate asks to install the release: through sudo, or directly as root. The run keeps the interface on
// screen once sudo has checked the password, as an update of stacks does.
func (m *Model) askSelfUpdate(st SelfUpdateStatus) {
	t := m.text
	question := t.Lookup(textAskSelfUpdate, st.Installed, st.Latest)
	consequence := t.Lookup(textWhatSelfUpdate)
	run := func() tea.Cmd {
		return m.runHost(HostRequest{Args: selfUpdateArgs, EmptyInput: true}, func(out []byte, err error) tea.Cmd {
			return m.selfUpdated(sudoRun{out: out, problem: m.sudoProblem(out, err), code: commandCode(err)})
		})
	}
	if m.euid() == 0 {
		cmd := hostchange.Command{Argv: append([]string{"qhost"}, selfUpdateArgs...)}.Display()
		m.askLines(textTitleSelfUpdate, question, t.Lookup(textSelfUpdateRemote)+" "+consequence,
			[]kittui.DialogLine{{Prefix: "$ ", Text: cmd, Style: kittui.StyleHint}}, false, run)
		return
	}
	m.askSudo(sudoAsk{title: textTitleSelfUpdate, question: question, consequence: consequence,
		remote: t.Lookup(textSelfUpdateRemote), args: selfUpdateArgs, run: run})
}

// selfUpdated reports the end of the installation. The running interface keeps the old program, so it names the
// restart and offers to quit; it never restarts itself.
func (m *Model) selfUpdated(r sudoRun) tea.Cmd {
	t := m.text
	var v struct {
		Version string `json:"version"`
		Updated bool   `json:"updated"`
	}
	switch {
	case !r.decode(&v):
		m.msgs.Report(m.now(), "selfupdate.run", kittui.MessageError, m.errorText(sudoProblem(r.problem)))
	case !v.Updated:
		m.msgs.Settle("selfupdate.run")
		m.done(t.Lookup(textSelfUpdateCurrent, v.Version))
	default:
		m.msgs.Settle("selfupdate.run")
		m.updatedTo = v.Version
		m.askQuestion(kittui.DialogSpec{Title: textTitleSelfUpdate, Question: t.Lookup(textSelfUpdateDone, v.Version),
			Consequence: t.Lookup(textSelfUpdateRestart),
			Answers:     []kittui.Answer{{Action: actYes, Label: textAnswerQuit}, {Action: actNo, Label: textAnswerClose}}},
			m.quitNow, func() {})
	}
	return nil
}
