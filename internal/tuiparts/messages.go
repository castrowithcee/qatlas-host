package tuiparts

import (
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

const (
	// toastStep is how often a standing toast is drawn again, which moves its bar and takes it away at its end.
	toastStep = 200 * time.Millisecond
	// longToast is how long a warning or an error stands, whose sentence takes longer to read than a success.
	longToast = 2 * kittui.ToastDuration
)

// Messages is the one way a message takes to the person, whatever its kind: kittui.MessageResult for a success,
// MessageStatus for an information, MessageWarning and MessageError. Its text is plain and carries the word of its
// kind. The zero value holds none.
type Messages struct {
	// After starts the timer of the toast; nil takes tea.Tick.
	After func(time.Duration, func(time.Time) tea.Msg) tea.Cmd

	toast   kittui.Toast
	holds   map[string]string
	ticking bool
}

// toastTick is the timer of a standing toast.
type toastTick struct{}

// Tell shows a message in place of the one before.
func (s *Messages) Tell(now time.Time, kind kittui.MessageKind, text string) {
	s.toast = kittui.Toast{Kind: kind, Text: text, Shown: now}
	if kind == kittui.MessageWarning || kind == kittui.MessageError {
		s.toast.Duration = longToast
	}
}

// severity orders the kinds a message has.
var severity = map[kittui.MessageKind]int{kittui.MessageStatus: 1, kittui.MessageWarning: 2, kittui.MessageError: 3}

// Join is Tell for a message that comes together with another one. The one that still stands stays above it, and both
// have the more severe kind of the two.
func (s *Messages) Join(now time.Time, kind kittui.MessageKind, text string) {
	if s.toast.Active(now) {
		text = s.toast.Text + "\n" + text
		if severity[s.toast.Kind] > severity[kind] {
			kind = s.toast.Kind
		}
	}
	s.Tell(now, kind, text)
}

// Hold is Tell for a problem that a repeated read finds again and again until its cause is gone. It is told once, and
// again only when its text changes. Settle says that the cause is gone.
func (s *Messages) Hold(now time.Time, id string, kind kittui.MessageKind, text string) {
	if s.holds[id] == text {
		return
	}
	if s.holds == nil {
		s.holds = map[string]string{}
	}
	s.holds[id] = text
	s.Tell(now, kind, text)
}

// Settle ends the problem Hold told under id and takes its error away where that still stands. An unknown id is no error.
func (s *Messages) Settle(id string) {
	if text, held := s.holds[id]; held && s.toast.Text == text && s.toast.Kind == kittui.MessageError {
		s.Drop()
	}
	delete(s.holds, id)
}

// Toast is what FrameSpec.Toast draws.
func (s *Messages) Toast() kittui.Toast { return s.toast }

// Drop takes the toast away, such as a word on work that has ended.
func (s *Messages) Drop() { s.toast = kittui.Toast{} }

// Click closes the toast where r is a click on it and reports whether it was one.
func (s *Messages) Click(r kittui.MouseResult) bool { return s.toast.Click(r) }

// Cmd reads msg, every message the interface got, for the timer that draws a standing toast again, and starts that timer
// where one is due.
func (s *Messages) Cmd(msg tea.Msg, now time.Time) tea.Cmd {
	if _, ok := msg.(toastTick); ok {
		s.ticking = false
	}
	if s.ticking || !s.toast.Active(now) {
		return nil
	}
	s.ticking = true
	after := s.After
	if after == nil {
		after = tea.Tick
	}
	return after(toastStep, func(time.Time) tea.Msg { return toastTick{} })
}
