package tui

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The Host channels page shows the vault that encrypts the credentials of the host service above its channels:
// whether it is open, locked, or missing while credentials lie unencrypted. The vault key sets it up, opens a
// locked one and changes an open one. Every change is the public command `qhost vault …` run as root, and the
// passphrase or the recovery key that a person pastes into a hidden field reaches it on standard input only, as
// every secret of this interface does; it is never an argument, and it is not kept once the command ran.

// VaultBackend is the part of the Backend that reads the vault of the host service. The status needs no root and
// carries no key.
type VaultBackend interface {
	VaultStatus(ctx context.Context) (control.VaultStatusResult, error)
}

// The vault forms are kinds above the ones counted from formCred.
const (
	formVaultSetup  formKind = 900
	formVaultUnlock formKind = 901
	formVaultChange formKind = 902
)

// The choices of the forms.
const (
	vaultModeMachine = "machine"
	vaultModeStrict  = "strict"
	vaultKindPass    = "pass"
	vaultKindRecov   = "recovery"
	vaultActOn       = "stricton"
	vaultActOff      = "strictoff"
	vaultActPass     = "pass"
	vaultActRecov    = "recovery"
	vaultActRenew    = "renew"
)

// readVault reads the status for the Host channels page; a second read of its own leaves the list of channels alone.
func (m *Model) readVault(force bool) tea.Cmd {
	s := m.set
	if s.vault.loading || s.vault.loaded && !force {
		return nil
	}
	b, ok := m.backend.(VaultBackend)
	if !ok {
		return nil
	}
	s.vault.loading = true
	s.gen++
	gen, ctx := s.gen, m.settingsCtx()
	return func() tea.Msg {
		info, err := b.VaultStatus(ctx)
		return settingsLoadMsg{gen: gen, page: pageHostNotify, res: info, err: err, vault: true}
	}
}

// settingsLoaded takes the answer of a read of a Settings page: the vault status here, the rest by page.
func (m *Model) settingsLoaded(msg settingsLoadMsg) {
	if msg.vault {
		m.applyVaultLoad(msg)
		return
	}
	m.applySettingsLoad(msg)
}

func (m *Model) applyVaultLoad(msg settingsLoadMsg) {
	s := m.set
	if s.page != pageHostNotify {
		s.vault.loading = false
		return
	}
	s.vault = part{err: msg.err, loaded: msg.err == nil}
	if info, ok := msg.res.(control.VaultStatusResult); ok && msg.err == nil {
		s.vaultInfo = info
	}
}

// vaultLines are the lines above the channels of the host: the state of the vault and what to do about it. A
// service that does not know the vault, an older one, shows none.
func (m *Model) vaultLines(width int) []string {
	s, t := m.set, m.text
	if s.page != pageHostNotify {
		return nil
	}
	var remote *control.Error
	switch {
	case s.vault.err != nil && errors.As(s.vault.err, &remote) && remote.Code == control.CodeUnknownCommand:
		return nil
	case s.vault.err != nil:
		return m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textVaultUnreadable, m.errorText(s.vault.err)), width)
	case !s.vault.loaded:
		return nil
	}
	lines := m.vaultStateLines(width)
	if s.vaultInfo.RenewKeys {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textVaultRenew), width)...)
	}
	return lines
}

func (m *Model) vaultStateLines(width int) []string {
	t, info := m.text, m.set.vaultInfo
	switch {
	case info.State == control.VaultLocked:
		return m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textVaultLocked, m.vaultReason(info.Reason)), width)
	case info.State == control.VaultNone && info.Plain > 0:
		return m.wrapped(detailIndent, kittui.StyleWarn, t.Lookup(textVaultPlain, info.Plain), width)
	case info.State == control.VaultNone:
		return m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textVaultNone), width)
	case info.Strict:
		return m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textVaultOpenStrict), width)
	}
	return m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textVaultOpenMachine), width)
}

func (m *Model) vaultReason(reason string) string {
	id := textVaultReasonFailed
	switch reason {
	case control.VaultReasonStrict:
		id = textVaultReasonStrict
	case control.VaultReasonNoMachineKey:
		id = textVaultReasonNoKey
	case control.VaultReasonWrongMachineKey:
		id = textVaultReasonWrong
	}
	return m.text.Lookup(id)
}

// vaultHints is the key of the vault, once its state is read.
func (m *Model) vaultHints() []kittui.Hint {
	if m.set.page != pageHostNotify || !m.set.vault.loaded {
		return nil
	}
	return []kittui.Hint{{Action: actVault, Label: textKeyVault, Priority: 3}}
}

func (m *Model) vaultBar() []kittui.BarAction {
	if m.set.page != pageHostNotify || !m.set.vault.loaded {
		return nil
	}
	return []kittui.BarAction{barAction(actVault, textKeyVault, kittui.ButtonNormal)}
}

// vaultKeys is the key of the vault, a letter-level action of the Host channels page.
func vaultKeys() []kittui.Action {
	return []kittui.Action{act(actVault, kittui.LevelLetter, textKeyVault, "$")}
}

// vaultKey acts on the vault key, which only the Host channels page has and only while no form is open.
func (m *Model) vaultKey(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	if m.set.page != pageHostNotify || m.set.form != nil {
		return nil, false
	}
	if id, ok := m.pageKeys().Match(msg, kittui.InputNavigation); !ok || id != actVault {
		return nil, false
	}
	return m.hostVaultAction()
}

// hostVaultAction opens the form that fits the state of the vault.
func (m *Model) hostVaultAction() (tea.Cmd, bool) {
	s := m.set
	switch {
	case !s.vault.loaded:
		m.warn(m.text.Lookup(textVaultWaiting))
	case s.vaultInfo.State == control.VaultNone:
		return m.openForm(m.vaultSetupForm()), true
	case s.vaultInfo.State == control.VaultLocked:
		return m.openForm(m.vaultUnlockForm()), true
	default:
		return m.openForm(m.vaultChangeForm()), true
	}
	return nil, true
}

func (m *Model) vaultSetupForm() *settingsForm {
	return m.newSettingsForm(formVaultSetup, textTitleVaultSetup, []kittui.FormField{
		maskedField("passphrase", textFieldVaultPass, textHintVaultPass),
		maskedField("repeat", textFieldVaultRepeat, textHintVaultPass),
		{ID: "mode", Kind: kittui.FieldChoice, Label: textFieldVaultMode, Hint: textHintVaultMode,
			Choices: []kittui.Choice{choice(vaultModeMachine, textVaultModeMachine), choice(vaultModeStrict, textVaultModeStrict)}},
	})
}

func (m *Model) vaultUnlockForm() *settingsForm {
	return m.newSettingsForm(formVaultUnlock, textTitleVaultUnlock, []kittui.FormField{
		{ID: "kind", Kind: kittui.FieldChoice, Label: textFieldVaultKind, Hint: textHintVaultSecret,
			Choices: []kittui.Choice{choice(vaultKindPass, textVaultKindPass), choice(vaultKindRecov, textVaultKindRecovery)}},
		maskedField("secret", textFieldVaultSecret, textHintVaultSecret),
	})
}

func (m *Model) vaultChangeForm() *settingsForm {
	actions := []kittui.Choice{choice(vaultActOn, textVaultActStrictOn), choice(vaultActOff, textVaultActStrictOff),
		choice(vaultActPass, textVaultActPass), choice(vaultActRecov, textVaultActRecovery)}
	if m.set.vaultInfo.RenewKeys {
		actions = append(actions, choice(vaultActRenew, textVaultActRenew))
	}
	return m.newSettingsForm(formVaultChange, textTitleVaultChange, []kittui.FormField{
		{ID: "action", Kind: kittui.FieldChoice, Label: textFieldVaultAction, Hint: textHintVaultAction, Choices: actions},
		maskedField("passphrase", textFieldVaultPass, textHintVaultSecret),
		maskedField("new", textFieldVaultNew, textHintVaultNew),
		maskedField("repeat", textFieldVaultRepeat, textHintVaultNew),
	})
}

// submitVault checks a vault form and asks to run its command.
func (m *Model) submitVault(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	value := func(id string) string { return v[kittui.FieldID(id)].Text }
	var problems []kittui.FormProblem
	need := func(ids ...string) {
		for _, id := range ids {
			if value(id) == "" {
				problems = append(problems, m.bad(id, textProblemVaultEmpty))
			}
		}
	}
	same := func(a, b string) {
		if value(a) != "" && value(a) != value(b) {
			problems = append(problems, m.bad(b, textProblemVaultRepeat))
		}
	}
	var c vaultRun
	switch f.kind {
	default:
		return nil
	case formVaultSetup:
		need("passphrase", "repeat")
		same("passphrase", "repeat")
		c = vaultRun{kind: "setup", ask: textAskVaultSetup, what: textWhatVaultSetup, done: textDoneVaultSetup,
			args: []string{"vault", "setup", "--stdin", "--output", "json"}, input: value("passphrase")}
		if v["mode"].Choice == vaultModeStrict {
			c.args = []string{"vault", "setup", "--strict", "--stdin", "--output", "json"}
		}
	case formVaultUnlock:
		need("secret")
		c = vaultRun{kind: "unlock", ask: textAskVaultUnlock, what: textWhatVaultUnlock, done: textDoneVaultUnlock,
			args: []string{"vault", "unlock", "--stdin", "--output", "json"}, input: value("secret")}
		if v["kind"].Choice == vaultKindRecov {
			c.args = []string{"vault", "unlock", "--recovery-key", "--stdin", "--output", "json"}
		}
	case formVaultChange:
		need("passphrase")
		c = m.vaultChangeRun(string(v["action"].Choice), value, need, same)
	}
	if len(problems) > 0 {
		f.problems(problems...)
		return nil
	}
	m.askVault(c)
	return nil
}

// vaultChangeRun is the command of the change form for the action chosen.
func (m *Model) vaultChangeRun(action string, value func(string) string, need func(...string), same func(a, b string)) vaultRun {
	switch action {
	case vaultActOn, vaultActOff:
		ask, what, done, word := textAskVaultStrictOn, textWhatVaultStrictOn, textDoneVaultStrictOn, "on"
		if action == vaultActOff {
			ask, what, done, word = textAskVaultStrictOff, textWhatVaultStrictOff, textDoneVaultStrictOff, "off"
		}
		return vaultRun{kind: "strict", ask: ask, what: what, done: done, danger: action == vaultActOn,
			args: []string{"vault", "strict", "--stdin", "--output", "json", "--", word}, input: value("passphrase")}
	case vaultActPass:
		need("new", "repeat")
		same("new", "repeat")
		return vaultRun{kind: "passphrase", ask: textAskVaultPass, what: textWhatVaultPass, done: textDoneVaultPass,
			args: []string{"vault", "passphrase", "--stdin", "--output", "json"}, input: value("passphrase") + "\n" + value("new")}
	case vaultActRenew:
		return vaultRun{kind: "recovery", ask: textAskVaultRenew, what: textWhatVaultRenew, done: textDoneVaultRenew, danger: true,
			args: []string{"vault", "renew-keys", "--stdin", "--output", "json"}, input: value("passphrase")}
	}
	return vaultRun{kind: "recovery", ask: textAskVaultRecovery, what: textWhatVaultRecovery, done: textDoneVaultRecovery, danger: true,
		args: []string{"vault", "recovery", "--stdin", "--output", "json"}, input: value("passphrase")}
}

// vaultRun is one command of the vault with the secret it reads on standard input.
type vaultRun struct {
	kind            string
	ask, what, done kittui.TextID
	danger          bool
	args            []string
	input           string
}

// askVault asks for the confirmation and runs the command as root, with or without sudo.
func (m *Model) askVault(c vaultRun) {
	if m.settingsBusy() {
		m.warn(m.text.Lookup(textActionBusy))
		return
	}
	var gen int
	m.askSudo(sudoAsk{title: textTitleVaultChange, question: m.text.Lookup(c.ask), consequence: m.text.Lookup(c.what), danger: c.danger,
		args: c.args, input: secretInput(c.input),
		begin: func() { gen = m.beginSetting(); m.workBegin(opVault, "") },
		done: func(r sudoRun) tea.Cmd {
			msg := settingMsg{gen: gen, op: opVault}
			if res, ok := decodeVault(c)(r); ok {
				msg.res = res
			} else {
				msg.err = sudoFailed(r.problem, r.code)
			}
			return m.applySetting(msg)
		}})
}

// vaultDone is the answer of a command of the vault. recovery is the new recovery key, shown once.
type vaultDone struct {
	done     kittui.TextID
	recovery string
}

func (d vaultDone) finish(m *Model, done func(string, ...string)) tea.Cmd {
	var details []string
	if d.recovery != "" {
		details = []string{m.text.Lookup(textVaultRecoveryKey, kittui.Escape(d.recovery)), m.text.Lookup(textVaultRecoveryOnce)}
	}
	done(m.text.Lookup(d.done), details...)
	m.set.vault = part{}
	return m.loadPage(true)
}

// decodeVault reads what `qhost vault …` prints as JSON; a setup and a new recovery key must carry the key.
func decodeVault(c vaultRun) func(sudoRun) (any, bool) {
	return func(r sudoRun) (any, bool) {
		var v struct {
			Recovery string `json:"recovery_key"`
			State    string `json:"state"`
			Strict   *bool  `json:"strict"`
			Changed  bool   `json:"changed"`
		}
		if !r.decode(&v) {
			return nil, false
		}
		ok := map[string]bool{"setup": v.Recovery != "", "recovery": v.Recovery != "", "unlock": v.State != "",
			"strict": v.Strict != nil, "passphrase": v.Changed}[c.kind]
		return vaultDone{done: c.done, recovery: v.Recovery}, ok
	}
}
