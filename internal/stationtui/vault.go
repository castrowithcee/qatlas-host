package stationtui

import (
	"context"
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/vault"

	"github.com/castrowithcee/qatlas-host/internal/controlview"
	"github.com/castrowithcee/qatlas-host/internal/ownstation"
	"github.com/castrowithcee/qatlas-host/internal/tuiparts"
)

// phase is what there is of the station.
type phase int

const (
	phaseAbsent phase = iota
	phaseLocked
	phaseOpen
)

// vaultState is the station and what the model holds of it. Locked, it holds nothing.
type vaultState struct {
	phase phase
	// busy names the work under way, whose answer may still come; empty for none.
	busy kittui.TextID
	// gen counts the locks. An answer of a command that began before the last one is dropped.
	gen     int
	station keeper
	session source
	live    context.Context // ends with stop, and with it every question to the station
	stop    context.CancelFunc
	// secret is what the command of the open question reads, such as a token.
	secret []byte
	// enter is what enter does in a field of the open form of passphrases; nil in every other form.
	enter func(*kittui.Form) tea.Cmd
	// keyShown says the recovery key is on the screen, which nothing shows again.
	keyShown bool
	// before are the messages that stood when the station was opened, which the lock keeps.
	before map[string]bool
}

// The fields of the forms about the passphrase.
const (
	fieldCurrent = "current"
	fieldNew     = "new"
	fieldRepeat  = "repeat"
)

// The choices of the page while the station is absent or locked.
const (
	rowSetup  kittui.ItemID = "setup"
	rowUnlock kittui.ItemID = "unlock"
	rowReset  kittui.ItemID = "reset"
	rowHost   kittui.ItemID = "host"
)

// buildStart makes the list of these choices.
func (m *model) buildStart() error {
	list, err := kittui.NewList(kittui.ListSpec{Menu: true, Columns: []kittui.Column{{Title: textColStart}}, Keys: tuiparts.ListKeys(),
		Empty: tuiparts.TextNoValue}, m.keys.Page(onControl), m.text)
	if err != nil {
		return err
	}
	rows := []kittui.ItemID{rowSetup}
	if m.phase != phaseAbsent {
		rows = []kittui.ItemID{rowUnlock, rowReset}
	}
	if m.OffersHost {
		rows = append(rows, rowHost)
	}
	items := make([]kittui.ListItem, len(rows))
	for i, r := range rows {
		items[i] = kittui.ListItem{ID: r, Cells: []string{m.text.Lookup(kittui.TextID("start." + string(r)))}}
	}
	m.start, m.startRows = list, len(items)
	return list.SetItems(items)
}

// drawStart draws the choices with the sentence on what they are about.
func (m *model) drawStart(width, height int) string {
	head := textStartAbsent
	if m.phase == phaseLocked {
		head = textStartLocked
	}
	top := append(tuiparts.Wrapped(m.styles, tuiparts.Margin, kittui.StyleText, m.text.Lookup(head), width), "")
	rows := m.startRows + 2
	var foot []string
	if m.phase == phaseAbsent {
		foot = append([]string{""}, tuiparts.Wrapped(m.styles, tuiparts.Margin, kittui.StyleHint, m.text.Lookup(textStartAdvice), width)...)
	}
	if len(top)+rows+len(foot) > height {
		foot = nil
	}
	rows = max(min(rows, height-len(top)), 1)
	return joined(height, top, []string{shell{m: m}.ListView(m.start, width, rows, len(top))}, foot)
}

// choose opens what a choice is about.
func (m *model) choose(row kittui.ItemID) tea.Cmd {
	switch row {
	case rowSetup:
		m.openVaultForm(textTitleSetup, textLeadSetup, m.submitSetup, newPassphrase()...)
	case rowUnlock:
		m.openUnlock()
	case rowReset:
		m.openVaultForm(textTitleReset, textLeadReset, m.submitReset, append([]kittui.FormField{tuiparts.MaskedField(fieldCurrent, textFieldRecovery, textHintRecovery)}, newPassphrase()...)...)
	case rowHost:
		return m.run(actHost)
	}
	return nil
}

func newPassphrase() []kittui.FormField {
	return []kittui.FormField{tuiparts.MaskedField(fieldNew, textFieldNew, textHintNew), tuiparts.MaskedField(fieldRepeat, textFieldRepeat, textHintRepeat)}
}

func (m *model) openUnlock() {
	m.openVaultForm(textTitleUnlock, textLeadUnlock, m.submitUnlock, tuiparts.MaskedField(fieldCurrent, textFieldPassphrase, textHintPassphrase))
}

func (m *model) openChange() {
	m.openVaultForm(textTitleChange, textLeadChange, m.submitChange,
		append([]kittui.FormField{tuiparts.MaskedField(fieldCurrent, textFieldCurrent, textHintPassphrase)}, newPassphrase()...)...)
}

// openVaultForm opens a form of passphrases, whose values submit gets.
func (m *model) openVaultForm(title, lead kittui.TextID, submit func(form *kittui.Form, current, next string) tea.Cmd, fields ...kittui.FormField) {
	save := func(form *kittui.Form) tea.Cmd {
		v := form.Values()
		current, next := v[fieldCurrent].Text, v[fieldNew].Text
		if _, asks := v[fieldCurrent]; asks && current == "" {
			return m.formProblem(form, fieldCurrent, textProblemEmpty)
		}
		if _, asks := v[fieldNew]; asks {
			switch {
			case next == "":
				return m.formProblem(form, fieldNew, textProblemEmpty)
			case v[fieldRepeat].Text != next:
				return m.formProblem(form, fieldRepeat, textProblemDiffer)
			}
		}
		if m.busy != "" {
			m.warn(tuiparts.TextActionBusy)
			return nil
		}
		return submit(form, current, next)
	}
	m.openWindowForm(title, lead, fields, save)
	last := fields[len(fields)-1].ID
	m.enter = func(form *kittui.Form) tea.Cmd {
		if form.Focused() == last {
			return save(form)
		}
		form.Act(tuiparts.ActNext)
		return nil
	}
}

// vaultEnter is enter in a field of an open form of passphrases, which moves on and saves in the last field, as every
// question for a passphrase does. The form itself leaves the key without effect there.
func (m *model) vaultEnter(msg tea.KeyPressMsg) (cmd tea.Cmd, taken bool) {
	form, ok := m.windows.Top().(*kittui.Form)
	if !ok || m.enter == nil || form.Input() != kittui.InputText || !m.keys.Is(msg, tuiparts.ActEnter, kittui.InputText) {
		return nil, false
	}
	return m.enter(form), true
}

func (m *model) formProblem(form *kittui.Form, field string, cause kittui.TextID) tea.Cmd {
	form.SetProblems([]kittui.FormProblem{{Field: kittui.FieldID(field), Cause: m.text.Lookup(cause), NextStep: m.text.Lookup(tuiparts.TextFormFix)}})
	return nil
}

// vaultMsg is the end of the work on the passphrase or of the opening of the station.
type vaultMsg struct {
	gen  int
	form *kittui.Form
	// station is the open station, nil after a failure and after a change of the passphrase.
	station keeper
	session source
	live    context.Context
	stop    context.CancelFunc
	key     string // the recovery key a new station shows once
	err     error
}

// openStation runs open on a fresh station off the event loop, since deriving a key takes a second. A station that did
// not open is closed again.
func (m *model) openStation(form *kittui.Form, open func(keeper) (recoveryKey string, err error)) tea.Cmd {
	m.busy = textBusyOpen
	gen, dir, start := m.gen, m.Dir, m.newStation
	ctx, stop := context.WithCancel(m.ctx)
	return func() tea.Msg {
		msg := vaultMsg{gen: gen, form: form, live: ctx, stop: stop}
		if msg.station, msg.session, msg.err = start(ctx, dir); msg.err == nil {
			msg.key, msg.err = open(msg.station)
		}
		if msg.err != nil && msg.key == "" {
			stop()
			if msg.station != nil {
				msg.station.Close()
				msg.station, msg.session = nil, nil
			}
		}
		return msg
	}
}

func (m *model) submitSetup(form *kittui.Form, _, next string) tea.Cmd {
	return m.openStation(form, func(s keeper) (string, error) { return s.Create(next) })
}

func (m *model) submitUnlock(form *kittui.Form, current, _ string) tea.Cmd {
	return m.openStation(form, func(s keeper) (string, error) {
		if err := s.Unlock(current); err != nil {
			return "", err
		}
		return s.EnsureRecoveryKey()
	})
}

func (m *model) submitReset(form *kittui.Form, recovery, next string) tea.Cmd {
	recovery = strings.Join(strings.Fields(recovery), "") // the dialog that showed the key wraps it
	return m.openStation(form, func(s keeper) (string, error) {
		if err := s.ResetPassphrase(recovery, next); err != nil {
			return "", err
		}
		return "", s.Unlock(next)
	})
}

func (m *model) submitChange(form *kittui.Form, current, next string) tea.Cmd {
	m.busy = textBusyChange
	gen, s := m.gen, m.station
	return func() tea.Msg { return vaultMsg{gen: gen, form: form, err: s.ChangePassphrase(current, next)} }
}

// takeVault takes the end of the work: the open station, the changed passphrase, or the reason at its form.
func (m *model) takeVault(msg vaultMsg) tea.Cmd {
	if msg.gen != m.gen {
		return closing(msg.station, msg.stop)
	}
	m.busy = ""
	for _, id := range []kittui.FieldID{fieldCurrent, fieldNew, fieldRepeat} {
		_ = msg.form.SetValue(id, kittui.FormValue{}) // a form has only some of them, and none keeps what was typed
	}
	if msg.err != nil && msg.key == "" {
		return m.vaultFailed(msg)
	}
	m.form.Close()
	if msg.station == nil {
		m.say(kittui.MessageResult, m.text.Lookup(textPassphraseChanged))
		return nil
	}
	m.phase, m.station, m.session, m.live, m.stop = phaseOpen, msg.station, msg.session, msg.live, msg.stop
	m.area, m.zone = areaControl, kittui.ZoneRows
	m.before = m.msgs.Known()
	msg.station.Poll()
	if msg.key != "" {
		m.showRecoveryKey(msg.key)
	}
	return tea.Batch(m.ctl.Read(false), m.ctl.ResumeMoves())
}

// vaultFailed names the reason of a failure at the form. A station that was made without its recovery key is there from
// then on, and opening it makes the key.
func (m *model) vaultFailed(msg vaultMsg) tea.Cmd {
	cause, field := m.text.Lookup(textProblemVault, msg.err.Error()), kittui.FieldID("")
	switch {
	case errors.Is(msg.err, vault.ErrWrongPassphrase):
		cause, field = m.text.Lookup(textProblemPassphrase), fieldCurrent
	case errors.Is(msg.err, vault.ErrWrongRecoveryKey):
		cause, field = m.text.Lookup(textProblemRecovery), fieldCurrent
	case errors.Is(msg.err, ownstation.ErrRemains):
		cause = m.text.Lookup(textProblemRemains, m.Dir)
	}
	if exists, err := ownstation.Exists(m.Dir); m.phase == phaseAbsent && err == nil && exists {
		m.phase = phaseLocked
		m.form.Close()
		m.failed(m.buildStart())
		m.say(kittui.MessageError, cause)
		return nil
	}
	msg.form.SetProblems([]kittui.FormProblem{{Field: field, Cause: cause, NextStep: m.text.Lookup(tuiparts.TextFormFix)}})
	return nil
}

// showRecoveryKey shows the key until the person says that it is kept. Only a click or the key of the answer does.
func (m *model) showRecoveryKey(key string) {
	m.keyShown = true
	m.openDialog(kittui.DialogSpec{Title: textTitleRecovery, Question: m.text.Lookup(textRecoveryQuestion), Notice: true,
		Details: []kittui.DialogLine{{Text: key}, {Text: m.text.Lookup(textRecoveryNote)}},
		Answers: []kittui.Answer{{Action: tuiparts.ActYes, Label: textAnswerKept}}}, func(answer kittui.ActionID) (tea.Cmd, bool) {
		if answer != tuiparts.ActYes {
			if d, ok := m.windows.Top().(*kittui.Dialog); ok {
				d.SetMessage(&kittui.Message{Kind: kittui.MessageWarning, Text: m.text.Lookup(textRecoveryFirst)})
			}
			return nil, false
		}
		m.keyShown = false
		return nil, true
	})
}

// canLock says the station can be locked now. It waits while the recovery key is on the screen, which would be lost.
func (m *model) canLock() bool { return m.phase == phaseOpen && !m.keyShown }

// lock drops the key and everything read with it from the model and ends the work on the network.
func (m *model) lock() tea.Cmd {
	cmd := closing(m.station, m.stop)
	clear(m.secret)
	// Messages of the open station may name what its vault holds.
	m.msgs.Forget(m.before)
	m.vaultState = vaultState{phase: phaseLocked, gen: m.gen + 1}
	m.ctl = controlview.New(shell{m, m.gen})
	m.form, m.formOpen = nil, nil
	if err := m.buildStation(); err != nil {
		m.failed(err)
		return cmd
	}
	m.area, m.zone = areaControl, kittui.ZoneRows
	m.say(kittui.MessageResult, m.text.Lookup(textLocked))
	return cmd
}

// closing ends what a station does at once and closes it off the event loop, since that waits for the network.
func closing(s keeper, stop context.CancelFunc) tea.Cmd {
	if stop != nil {
		stop()
	}
	if s == nil {
		return nil
	}
	return func() tea.Msg {
		s.Close()
		return nil
	}
}

// close locks the station at the end of the program.
func (m *model) close() {
	if cmd := closing(m.station, m.stop); cmd != nil {
		cmd()
	}
	clear(m.secret)
}
