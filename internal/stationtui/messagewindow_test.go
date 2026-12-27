package stationtui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestAFailureStaysInTheMessagesAndTheLockTakesThoseOfTheVault(t *testing.T) {
	st := demoStation()
	p := start(t, english, testConfig(t, english, existingDir(t), st))
	m := p.Model().(*model)
	m.failed(errors.New("the settings are damaged"))
	paste(p, passphrase)
	p.Press("ctrl+s")
	m.takeUpdated(errors.New("no network"))
	m.failed(errors.New("host demo-one does not answer"))
	p.Press("down")
	if got := len(m.msgs.Inbox.Entries()); got != 3 {
		t.Fatalf("%d messages: %+v", got, m.msgs.Inbox.Entries())
	}
	m.takeUpdated(nil)
	p.Press("down")
	if got := len(m.msgs.Inbox.Entries()); got != 2 {
		t.Fatalf("after the update succeeded: %+v", m.msgs.Inbox.Entries())
	}
	lines := strings.Split(ansi.Strip(m.screen), "\n")
	for y, line := range lines {
		if x := strings.Index(line, "2 messages"); x >= 0 {
			p.Send(tea.MouseClickMsg{X: len([]rune(line[:x])), Y: y, Button: tea.MouseLeft})
			break
		}
	}
	if !m.windows.Active() || !strings.Contains(ansi.Strip(m.screen), "host demo-one does not answer") {
		t.Fatalf("a click on the number did not open the messages:\n%s", ansi.Strip(m.screen))
	}
	p.Press("esc")
	p.Press("ctrl+l")
	for _, e := range m.msgs.Inbox.Entries() {
		if strings.Contains(e.Title, "demo-one") {
			t.Fatalf("the locked station still names a host: %+v", m.msgs.Inbox.Entries())
		}
	}
	if len(m.msgs.Inbox.Entries()) != 1 {
		t.Fatalf("messages after the lock: %+v", m.msgs.Inbox.Entries())
	}
}
