package tui

import (
	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// Replacing the pinned host key of the git server of a folder: the host key is read first, and when it differs
// from the pinned one a sheet shows both fingerprints. The new fingerprint has to be typed in before the last
// question, so that neither yes nor a stray key replaces a key.

// actRekey starts replacing the pinned host key of the marked folder.
const actRekey kittui.ActionID = "rekey"

// formRekey asks for the new fingerprint.
const formRekey formKind = formNotifyEdit + 1

const opRekey = opReturn

func rekeyKeys() []kittui.Action {
	return []kittui.Action{act(actRekey, kittui.LevelLetter, textKeyRekey, "H")}
}

// rekeyFlow is the host key read for a folder and what the person confirmed of it.
type rekeyFlow struct {
	url, engine, path string
	probe             control.RepoProbeResult
}

// rekeyProbed is the answer of reading the host key for a rekey; neither the host nor the service changed.
type rekeyProbed struct{ flow *rekeyFlow }

// rekeyed is the answer of the replacement.
type rekeyed struct{ control.RepoRekeyResult }

func (m *Model) askFolderRekey() tea.Cmd {
	f, ok := m.selectedFolder()
	if _, can := m.backend.(RekeyBackend); !can {
		return nil
	}
	switch {
	case !ok:
		m.warn(m.text.Lookup(textChooseOne))
		return nil
	case f.Kind != control.SourceKindRemote:
		m.warn(m.text.Lookup(textRekeyLocal))
		return nil
	}
	t, flow := m.text, &rekeyFlow{url: f.URL, engine: f.Engine, path: f.Path}
	ctx := m.engineCtx(f.Engine)
	m.askSetting(settingChange{title: textTitleRekey, question: t.Lookup(textAskProbe, f.URL), remote: t.Lookup(textSudoRemoteGit),
		consequence: t.Lookup(textWhatRekeyProbe), op: opProbe, name: f.Path,
		direct: func(b Backend) (any, error) {
			res, err := b.(RekeyBackend).RepoProbeChanged(ctx, flow.url)
			flow.probe = res
			return rekeyProbed{flow}, err
		},
		args: m.engineArgs(f.Engine, []string{"repo", "probe", "--output", "json", "--", f.URL}),
		decode: func(r sudoRun) (any, bool) {
			if !r.decode(&flow.probe) || flow.probe.Fingerprint == "" {
				return nil, false
			}
			return rekeyProbed{flow}, true
		}})
	return nil
}

func (r rekeyProbed) finish(m *Model, _ func(string, ...string)) tea.Cmd {
	t, flow := m.text, r.flow
	p := flow.probe
	if !p.Changed || p.PinnedFingerprint == "" {
		m.tell(textTitleRekey, t.Lookup(textRekeyUnchanged, kittui.Escape(flow.url)), nil)
		return nil
	}
	body := func(width int) []string {
		lines := m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textDetailRekeyPinned, p.PinnedFingerprint), width)
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textDetailRekeyPresented, p.Fingerprint), width)...)
		return append(append(lines, ""), m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textRekeyWarning), width)...)
	}
	cont := []kittui.Answer{{Action: actYes, Label: textAnswerContinue}, {Action: actNo, Label: textAnswerCancel}}
	m.askSheet(textTitleRekey, t.Lookup(textAskRekeyChanged, kittui.Escape(flow.url)), t.Lookup(textWhatRekeyChanged), body, cont,
		func() tea.Cmd { return m.openForm(m.rekeyForm(flow)) })
	return nil
}

func (m *Model) rekeyForm(flow *rekeyFlow) *settingsForm {
	f := m.newSettingsForm(formRekey, textTitleRekey, []kittui.FormField{textField("fingerprint", textFieldRekeyFingerprint, textHintRekeyFingerprint, "")})
	if f != nil {
		f.rekey = flow
	}
	return f
}

// submitRekey takes the typed fingerprint only when it is the one the server presented; the service compares
// both fingerprints again with the file and the server.
func (m *Model) submitRekey(f *settingsForm, typed string) tea.Cmd {
	flow, t := f.rekey, m.text
	if flow == nil || typed != flow.probe.Fingerprint {
		f.problems(m.bad("fingerprint", textProblemRekeyFingerprint))
		return nil
	}
	args := control.RepoRekeyArgs{URL: flow.url, From: flow.probe.PinnedFingerprint, To: flow.probe.Fingerprint}
	ctx := m.engineCtx(flow.engine)
	m.askSetting(settingChange{title: textTitleRekey, question: t.Lookup(textAskRekey, kittui.Escape(flow.url)),
		consequence: t.Lookup(textWhatRekey), op: opRekey, name: flow.path,
		details: []string{t.Lookup(textDetailRekeyPinned, args.From), t.Lookup(textDetailRekeyPresented, args.To)},
		direct: func(b Backend) (any, error) {
			res, err := b.(RekeyBackend).RepoRekey(ctx, args)
			return rekeyed{res}, err
		},
		args: m.engineArgs(flow.engine, []string{"repo", "rekey", "--from", args.From, "--to", args.To, "--output", "json", "--", flow.url}),
		decode: func(r sudoRun) (any, bool) {
			var v control.RepoRekeyResult
			if !r.decode(&v) || v.To == "" {
				return nil, false
			}
			return rekeyed{v}, true
		}})
	return nil
}

func (r rekeyed) finish(m *Model, done func(string, ...string)) tea.Cmd {
	t := m.text
	done(t.Lookup(textDoneRekeyed, kittui.Escape(r.Host)), t.Lookup(textDetailRekeyPinned, r.From),
		t.Lookup(textDetailRekeyPresented, r.To), t.Lookup(textDetailRekeyBackup, kittui.Escape(r.Backup)))
	return m.reloadNow()
}
