package tuiparts

import (
	"maps"
	"strings"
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
// kind. Warnings and errors also stay in Inbox until their cause is gone or the person removes them. The zero value
// holds none.
type Messages struct {
	// After starts the timer of the toast; nil takes tea.Tick.
	After func(time.Duration, func(time.Time) tea.Msg) tea.Cmd
	Inbox kittui.Inbox

	toast kittui.Toast
	// shown is the cause of the standing toast, empty where it has none or several.
	shown   string
	holds   map[string]string
	ticking bool
}

// toastTick is the timer of a standing toast.
type toastTick struct{}

// Tell shows a message in place of the one before. The same text told again stands once in the Inbox.
func (s *Messages) Tell(now time.Time, kind kittui.MessageKind, text string) {
	s.Report(now, "", kind, text)
}

// Report is Tell for a message about the cause id, such as an action on one thing or one read. It replaces the one
// before about that cause, and Settle takes it back once the cause is gone.
func (s *Messages) Report(now time.Time, id string, kind kittui.MessageKind, text string) {
	s.show(now, kind, text)
	s.shown = id
	s.keep(now, id, kind, text)
}

func (s *Messages) show(now time.Time, kind kittui.MessageKind, text string) {
	s.toast = kittui.Toast{Kind: kind, Text: text, Shown: now}
	if problem(kind) {
		s.toast.Duration = longToast
	}
}

func problem(kind kittui.MessageKind) bool {
	return kind == kittui.MessageWarning || kind == kittui.MessageError
}

// keep holds a warning or an error in the Inbox; any other word on a cause takes the one before back.
func (s *Messages) keep(now time.Time, id string, kind kittui.MessageKind, text string) {
	if !problem(kind) {
		if id != "" {
			s.Inbox.Remove(id)
		}
		return
	}
	if id == "" {
		id = "text:" + text
	}
	title, details, _ := strings.Cut(text, "\n")
	_ = s.Inbox.Put(kittui.InboxEntry{ID: id, Kind: kind, Title: title, Details: details, Time: now}) // only an empty text fails
}

// severity orders the kinds a message has.
var severity = map[kittui.MessageKind]int{kittui.MessageStatus: 1, kittui.MessageWarning: 2, kittui.MessageError: 3}

// Join is Tell for a message that comes together with another one. The one that still stands stays above it, and both
// have the more severe kind of the two. The Inbox keeps each on its own.
func (s *Messages) Join(now time.Time, kind kittui.MessageKind, text string) {
	s.keep(now, "", kind, text)
	if s.toast.Active(now) {
		text = s.toast.Text + "\n" + text
		if severity[s.toast.Kind] > severity[kind] {
			kind = s.toast.Kind
		}
	}
	s.show(now, kind, text)
	s.shown = ""
}

// Hold is Report for a problem that a repeated read finds again and again until its cause is gone. It is told once,
// and again only when its text changes.
func (s *Messages) Hold(now time.Time, id string, kind kittui.MessageKind, text string) {
	if s.holds[id] == text {
		return
	}
	if s.holds == nil {
		s.holds = map[string]string{}
	}
	s.holds[id] = text
	s.Report(now, id, kind, text)
}

// Settle says that the cause id is gone: its message leaves the Inbox, and its error the toast where that still
// stands. An unknown id is no error.
func (s *Messages) Settle(id string) {
	if id != "" && s.shown == id && s.toast.Kind == kittui.MessageError {
		s.Drop()
	}
	delete(s.holds, id)
	s.Inbox.Remove(id)
}

// Known are the causes the Inbox holds now, for Forget.
func (s *Messages) Known() map[string]bool {
	ids := map[string]bool{}
	for _, e := range s.Inbox.Entries() {
		ids[e.ID] = true
	}
	return ids
}

// Forget takes every message out of the Inbox that known does not name, such as one that names what a vault held
// which is locked now.
func (s *Messages) Forget(known map[string]bool) {
	for id := range s.Known() {
		if !known[id] {
			s.Inbox.Remove(id)
		}
	}
	maps.DeleteFunc(s.holds, func(id, _ string) bool { return !known[id] })
}

// Toast is what FrameSpec.Toast draws.
func (s *Messages) Toast() kittui.Toast { return s.toast }

// Drop takes the toast away, such as a word on work that has ended.
func (s *Messages) Drop() { s.toast, s.shown = kittui.Toast{}, "" }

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
