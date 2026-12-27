package tui

import (
	"errors"
	"strings"
	"testing"
)

// inbox are the titles of the messages, the newest first.
func inbox(m *Model) []string {
	var titles []string
	for _, e := range m.msgs.Inbox.Entries() {
		titles = append(titles, e.Title)
	}
	return titles
}

func TestAFailureStaysInTheMessagesUntilItsCauseIsGone(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	m.done("saved")
	m.info("nothing to do")
	if got := inbox(m); len(got) != 0 {
		t.Fatalf("a success or information is in the messages: %q", got)
	}
	m.apply(refreshMsg{err: errors.New("the service is down")})
	if toldFailure(m) == "" || len(inbox(m)) != 1 {
		t.Fatalf("toast %+v, messages %q", m.msgs.Toast(), inbox(m))
	}
	m.msgs.Drop()
	m.apply(refreshMsg{err: errors.New("the service is down")})
	if got := inbox(m); len(got) != 1 {
		t.Fatalf("after the toast: %q", got)
	}
	m.apply(refreshMsg{snap: m.snap})
	if got := inbox(m); len(got) != 0 {
		t.Fatalf("the cause is gone, the messages are %q", got)
	}
}

func TestAClickOnTheNumberOfMessagesOpensThem(t *testing.T) {
	m := newSettingsModel(t, settingsBackend())
	m.warn("the disk is nearly full")
	m.msgs.Drop()
	m.mouseOn = true
	m.render()
	clickOn(t, m, "1 message")
	if m.msgs.window == nil || !strings.Contains(flat(m.render()), "the disk is nearly full") {
		t.Fatalf("the window is not open:\n%s", m.render())
	}
	send(m, "esc")
	if m.msgs.window != nil {
		t.Fatal("esc leaves the window open")
	}
	send(m, "!")
	send(m, "delete")
	if len(m.msgs.Inbox.Entries()) != 0 {
		t.Fatalf("messages %q", inbox(m))
	}
	if _, ok := m.msgs.Inbox.Mark(m.text); ok || m.msgs.window == nil {
		t.Fatal("removing the last message closed the window or left its number")
	}
}
