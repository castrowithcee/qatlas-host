package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// Setting the source goes in steps. A folder on this host is asked at once. For an SSH address the host key of the
// server is read first, because the question that sets the source shows its fingerprint and yes confirms exactly that
// key. A key that differs from the one confirmed before is never confirmed by yes: a sheet names both fingerprints and
// the new one has to be typed in, so neither yes nor a stray key replaces a key.

// profileSourceFlow is the address a source is set for and the host key its server presented.
type profileSourceFlow struct {
	source string
	probe  control.RepoProbeResult
}

// profileSourceAnswer is what the commands of the profile source print that matters here.
type profileSourceAnswer struct {
	Set    bool   `json:"set"`
	Commit string `json:"commit"`
	Error  string `json:"error"`
}

func (m *Model) submitProfileSource(f *settingsForm, source string) tea.Cmd {
	if source == "" || strings.ContainsAny(source, " \t\r\n") {
		f.problems(m.bad("source", textProblemProfileSource))
		return nil
	}
	if strings.HasPrefix(source, "/") {
		m.askSourceSet(&profileSourceFlow{source: source})
	} else {
		m.askSourceProbe(&profileSourceFlow{source: source})
	}
	m.dropForm()
	return nil
}

// askSourceProbe asks to read the host key of the Git server with `sudo qhost profile source probe`.
func (m *Model) askSourceProbe(flow *profileSourceFlow) {
	t := m.text
	m.askSudo(sudoAsk{title: textTitleProfileSource, question: t.Lookup(textAskSourceProbe, kittui.Escape(flow.source)),
		remote: t.Lookup(textSudoRemoteGit), consequence: t.Lookup(textWhatSourceProbe),
		args: []string{"profile", "source", "probe", "--output", "json", "--", flow.source},
		done: func(r sudoRun) tea.Cmd { return m.sourceProbed(flow, r) }})
}

func (m *Model) sourceProbed(flow *profileSourceFlow, r sudoRun) tea.Cmd {
	if !r.decode(&flow.probe) || flow.probe.Fingerprint == "" {
		m.failure = m.text.Lookup(kittui.TextError, r.problem)
		return nil
	}
	if flow.probe.Changed {
		m.sourceHostKeyChanged(flow)
		return nil
	}
	m.askSourceSet(flow)
	return nil
}

// sourceHostKeyChanged shows both fingerprints and, on continue, asks for the new one to be typed.
func (m *Model) sourceHostKeyChanged(flow *profileSourceFlow) {
	t, p := m.text, flow.probe
	body := func(width int) []string {
		lines := m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textDetailRekeyPinned, p.PinnedFingerprint), width)
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textDetailRekeyPresented, p.Fingerprint), width)...)
		return append(append(lines, ""), m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textRekeyWarning), width)...)
	}
	cont := []kittui.Answer{{Action: actYes, Label: textAnswerContinue}, {Action: actNo, Label: textAnswerCancel}}
	m.askSheet(textTitleProfileSource, t.Lookup(textAskSourceChanged, kittui.Escape(flow.source)), t.Lookup(textWhatSourceChanged), body, cont,
		func() tea.Cmd {
			f := m.newSettingsForm(formProfileHostKey, textTitleProfileSource, []kittui.FormField{
				textField("fingerprint", textFieldRekeyFingerprint, textHintRekeyFingerprint, "")})
			if f != nil {
				f.src = flow
			}
			return m.openForm(f)
		})
}

// submitSourceHostKey goes on only with the fingerprint the server presented.
func (m *Model) submitSourceHostKey(f *settingsForm, typed string) tea.Cmd {
	if f.src == nil || typed != f.src.probe.Fingerprint {
		f.problems(m.bad("fingerprint", textProblemRekeyFingerprint))
		return nil
	}
	m.askSourceSet(f.src)
	m.dropForm()
	return nil
}

// askSourceSet asks to set the source with `sudo qhost profile source set`; for an address it shows the host key that
// the command takes along, so that yes confirms exactly that key.
func (m *Model) askSourceSet(flow *profileSourceFlow) {
	t, p := m.text, flow.probe
	ask := sudoAsk{title: textTitleProfileSource, question: t.Lookup(textAskSourceSetFolder, kittui.Escape(flow.source)),
		consequence: t.Lookup(textWhatSourceSetFolder), args: []string{"profile", "source", "set", "--confirm", "--output", "json", "--", flow.source}}
	remote := flow.probe.Fingerprint != ""
	if remote {
		ask.question, ask.consequence = t.Lookup(textAskSourceSetServer, kittui.Escape(flow.source)), t.Lookup(textWhatSourceSetServer)
		ask.args = []string{"profile", "source", "set", "--fingerprint", p.Fingerprint, "--confirm", "--output", "json", "--", flow.source}
		ask.lead = []kittui.DialogLine{{Text: t.Lookup(textLeadHostKey, kittui.Escape(probeTarget(p)), kittui.Escape(p.KeyType), kittui.Escape(p.Fingerprint)), Style: kittui.StyleText}}
		if p.Pinned {
			ask.lead = append(ask.lead, kittui.DialogLine{Text: t.Lookup(textLeadHostKeyPinned), Style: kittui.StyleHint})
		} else {
			ask.lead = append(ask.lead, kittui.DialogLine{Text: t.Lookup(textLeadHostKeyCompare), Style: kittui.StyleWarn})
		}
	}
	ask.done = func(r sudoRun) tea.Cmd { return m.sourceSet(r, remote) }
	m.askSudo(ask)
}

// probeTarget names the server of a probe, with its port where that is not the usual one.
func probeTarget(p control.RepoProbeResult) string {
	if p.Port != "" && p.Port != "22" {
		return p.Host + ":" + p.Port
	}
	return p.Host
}

func (m *Model) sourceSet(r sudoRun, remote bool) tea.Cmd {
	t := m.text
	var res profileSourceAnswer
	if !r.decode(&res) || !res.Set {
		m.failure = t.Lookup(kittui.TextError, r.problem)
		return nil
	}
	if remote {
		m.tell(textTitleProfileSource, t.Lookup(textDoneSourceSet), []string{t.Lookup(textDoneSourceKey)})
	} else {
		m.result = t.Lookup(textDoneSourceSetFolder)
	}
	return m.loadPage(true)
}

func (m *Model) askSourceRemove() {
	t := m.text
	m.askSudo(sudoAsk{title: textTitleProfileSourceRemove, question: t.Lookup(textAskSourceRemove), consequence: t.Lookup(textWhatSourceRemove),
		danger: true, args: []string{"profile", "source", "remove", "--confirm", "--output", "json"},
		done: func(r sudoRun) tea.Cmd {
			var res profileSourceAnswer
			if !r.decode(&res) {
				m.failure = t.Lookup(kittui.TextError, r.problem)
				return nil
			}
			m.result = t.Lookup(textDoneSourceRemoved)
			return m.loadPage(true)
		}})
}

func (m *Model) askSourceFetch() {
	t := m.text
	ask := sudoAsk{title: textTitleProfileSource, question: t.Lookup(textAskSourceFetch), consequence: t.Lookup(textWhatSourceFetch),
		args: []string{"profile", "source", "fetch", "--output", "json"}}
	if !m.set.profilePage.src.Local {
		ask.remote = t.Lookup(textSudoRemoteGit)
	}
	ask.done = func(r sudoRun) tea.Cmd {
		var res profileSourceAnswer
		// A source that cannot be read ends the command with a failure but still prints its state with the error.
		if !r.decode(&res) {
			m.failure = t.Lookup(kittui.TextError, r.problem)
			return nil
		}
		if res.Error != "" {
			m.tell(textTitleProfileSource, t.Lookup(textSourceFetchFailed), []string{kittui.Escape(res.Error)})
		} else {
			m.result = t.Lookup(textDoneSourceFetched, short(res.Commit))
		}
		return m.loadPage(true)
	}
	m.askSudo(ask)
}
