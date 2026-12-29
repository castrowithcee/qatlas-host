package tui

import (
	"fmt"
	"slices"
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// fieldSudoForget is the General field of the idle time after which sudo is made to forget the password.
const fieldSudoForget = "sudo_forget"

// DefaultSudoMinutes is the idle time of a device whose preferences do not name one.
const DefaultSudoMinutes = 5

// SudoMinutes are the idle times Settings > General offers, in minutes.
var SudoMinutes = []int{1, 2, 5, 10, 15, 30, 60}

// SudoForget is how the interface makes sudo forget the password it remembers. The idle time lives beside the
// preferences of uiprefs, which does not know it.
type SudoForget struct {
	// Minutes is the idle time loaded from the device; zero takes DefaultSudoMinutes.
	Minutes int
	// Forget makes sudo forget the password of this terminal; nil leaves sudo alone.
	Forget func() error
	// SetMinutes tells the device store the idle time that the next save of the preferences writes; nil when there
	// is nothing to tell.
	SetMinutes func(int)
}

// sudoIdleMsg wakes the interface when the idle time may have run out.
type sudoIdleMsg struct{}

// sudoState is what the interface knows about the remembered sudo password.
type sudoState struct {
	SudoForget
	// last is the latest input or end of a root command; armed says a wake-up is pending.
	last  time.Time
	armed bool
	// forgotten is set once the idle time ran out; the next input clears it, so a quiet interface calls sudo once.
	forgotten bool
}

// forgetsSudo says the interface is to make sudo forget: it has a way to, and it does not run as root, where
// sudo remembers nothing.
func (m *Model) forgetsSudo() bool { return m.sudo.Forget != nil && m.euid() != 0 }

func (m *Model) sudoLimit() time.Duration {
	if m.sudo.Minutes <= 0 {
		return DefaultSudoMinutes * time.Minute
	}
	return time.Duration(m.sudo.Minutes) * time.Minute
}

// sudoSeen notes input and the end of a root command, which renew what sudo remembers, and arms the wake-up.
func (m *Model) sudoSeen(msg tea.Msg) tea.Cmd {
	if !m.forgetsSudo() {
		return nil
	}
	switch msg.(type) {
	case tea.KeyPressMsg, tea.MouseMsg, tea.PasteMsg, hostRanMsg:
		m.sudo.last, m.sudo.forgotten = m.now(), false
	}
	return m.sudoArm()
}

// sudoArm schedules the wake-up for the end of the idle time, unless one is pending.
func (m *Model) sudoArm() tea.Cmd {
	s := &m.sudo
	if s.armed || s.forgotten || !m.forgetsSudo() {
		return nil
	}
	if s.last.IsZero() {
		s.last = m.now()
	}
	s.armed = true
	return m.after(max(s.last.Add(m.sudoLimit()).Sub(m.now()), time.Second), func(time.Time) tea.Msg { return sudoIdleMsg{} })
}

// step forgets the password once the idle time is over and otherwise waits for the rest. Nothing shows: the next
// action as root asks as usual. After forgetting, the next input arms the wake-up again.
func (sudoIdleMsg) step(m *Model) tea.Cmd {
	m.sudo.armed = false
	if !m.forgetsSudo() {
		return nil
	}
	if m.now().Sub(m.sudo.last) < m.sudoLimit() {
		return m.sudoArm()
	}
	m.sudo.forgotten = true
	m.dropLogs() // the system log was read under the password sudo now forgets
	forget := m.sudo.Forget
	return func() tea.Msg {
		_ = forget() // a failure leaves the password to sudo's own timeout
		return nil
	}
}

// forgetSudoOnQuit makes sudo forget the password as the interface ends.
func (m *Model) forgetSudoOnQuit() {
	if m.forgetsSudo() {
		_ = m.sudo.Forget()
	}
}

// sudoField is the General choice of the idle time. As root there is nothing to forget, and the hint says so.
func (m *Model) sudoField() kittui.FormField {
	cur := m.sudo.Minutes
	if !slices.Contains(SudoMinutes, cur) {
		cur = DefaultSudoMinutes
	}
	var choices []kittui.Choice
	for _, n := range SudoMinutes {
		// The label is the number with the unit min, the same in both languages; the catalog has no text for it.
		choices = append(choices, choice(strconv.Itoa(n), kittui.TextID(fmt.Sprintf("%d min", n))))
	}
	hint := textHintSudo
	if m.euid() == 0 {
		hint = textHintSudoRoot
	}
	return kittui.FormField{ID: fieldSudoForget, Kind: kittui.FieldChoice, Label: textFieldSudo, Hint: hint, Choices: choices,
		Value: kittui.FormValue{Choice: kittui.ChoiceID(strconv.Itoa(cur))}}
}

// takeSudoField returns the chosen idle time of the submitted form, the current one for an unknown value.
func (m *Model) takeSudoField(v map[kittui.FieldID]kittui.FormValue) int {
	n, err := strconv.Atoi(string(v[fieldSudoForget].Choice))
	if err != nil || !slices.Contains(SudoMinutes, n) {
		return m.sudo.Minutes
	}
	return n
}

// setSudoMinutes hands a changed idle time to the device store before the preferences are saved.
func (m *Model) setSudoMinutes(n int) {
	m.sudo.Minutes = n
	if m.sudo.SetMinutes != nil {
		m.sudo.SetMinutes(n)
	}
}
