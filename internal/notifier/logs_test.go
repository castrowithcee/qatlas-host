package notifier_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"unicode/utf16"

	kitnotify "github.com/castrowithcee/qatlas-kit/notify"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

func lineEvent(n int, text string) notifier.Event {
	var lines []string
	for i := 0; i < n; i++ {
		lines = append(lines, text)
	}
	ev := rollbackFindings()
	ev.FindingsMore = 0
	ev.Findings[0].Lines = lines
	return ev
}

func TestMessageNeverCarriesLogLinesWithoutTheChannelSetting(t *testing.T) {
	m := notifier.Message(lineEvent(3, "secret-ish output"))
	if strings.Contains(m.Text, "secret-ish") || strings.Contains(string(m.JSON), "secret-ish") || strings.Contains(string(m.JSON), "log_lines") {
		t.Fatalf("message = %q / %s", m.Text, m.JSON)
	}
}

func TestMessageWithLogsHasTheLastTenLinesMaskedAndBounded(t *testing.T) {
	ev := lineEvent(0, "")
	for i := 0; i < 14; i++ {
		ev.Findings[0].Lines = append(ev.Findings[0].Lines, "row "+string(rune('a'+i)))
	}
	ev.Findings[0].Lines[13] = "%s %d \x1b[31m\nfake: line " + strings.Repeat("x", 500)
	m := notifier.MessageWithLogs(ev)
	if strings.Contains(m.Text, "row d\n") || !strings.Contains(m.Text, "| row e") || strings.Count(m.Text, "\n  | ") != 10 {
		t.Fatalf("text = %q", m.Text)
	}
	if strings.ContainsAny(m.Text, "\x1b") || strings.Contains(m.Text, "\nfake: line") || !strings.Contains(m.Text, "| %s %d �[31m�fake: line xxx") ||
		strings.Contains(m.Text, strings.Repeat("x", 300)) {
		t.Fatalf("text = %q", m.Text)
	}
	if !strings.Contains(m.Text, "qhost stack log web r1") || !strings.Contains(m.Text, "- db: running/unhealthy") {
		t.Fatalf("the findings or the hint are gone: %q", m.Text)
	}
	if !strings.Contains(string(m.JSON), `"log_lines"`) {
		t.Fatalf("json = %s", m.JSON)
	}
	for _, typ := range []string{notifier.EventFailed, notifier.EventContainerFailed} {
		ev.Type = typ
		if m := notifier.MessageWithLogs(ev); strings.Contains(m.Text, "row e") || strings.Contains(string(m.JSON), "log_lines") {
			t.Fatalf("%s has log lines: %q", typ, m.Text)
		}
	}
}

func TestMessageWithLogsShortensFromTheTopToTheLimitOfTheChannelKinds(t *testing.T) {
	ev := lineEvent(0, "")
	for i := 0; i < 10; i++ {
		ev.Findings[0].Lines = append(ev.Findings[0].Lines, string(rune('A'+i))+strings.Repeat("é", 299))
	}
	ev.Findings[1].Lines = ev.Findings[0].Lines
	m := notifier.MessageWithLogs(ev)
	units := 0
	for _, r := range m.Subject + "\n" + m.Text {
		units += utf16.RuneLen(r)
	}
	if units > 3900 {
		t.Fatalf("%d units", units)
	}
	if !strings.Contains(m.Text, "earlier log lines left out, the run log has them") || !strings.Contains(m.Text, "| J"+"é") ||
		strings.Contains(m.Text, "| A"+"é") || !strings.HasSuffix(strings.TrimSpace(m.Text), "(also in the TUI).") {
		t.Fatalf("text = %q", m.Text)
	}
	if strings.Count(string(m.JSON), "é") < 20*299 {
		t.Fatalf("the JSON lost lines: %d", len(m.JSON))
	}
}

func TestDispatcherSendsLogLinesOnlyToTheChannelsThatTurnedThemOn(t *testing.T) {
	list := []notifier.Channel{
		{Name: "off", Type: notifier.TypeWebhook, Events: notifier.AllEvents},
		{Name: "on", Type: notifier.TypeWebhook, Events: notifier.AllEvents, SendLogs: true},
	}
	fs := &textSender{}
	d, _ := dispatcher(t, fs, list, nil)
	d.Submit(lineEvent(2, "app says hi"))
	d.Close()
	if on, off := fs.text("https://hooks.example.test/on"), fs.text("https://hooks.example.test/off"); !strings.Contains(on, "app says hi") ||
		strings.Contains(off, "app says hi") || off != notifier.Message(lineEvent(2, "app says hi")).Text {
		t.Fatalf("on = %q\noff = %q", on, off)
	}
}

// textSender records the text that reaches each webhook address.
type textSender struct {
	mu  sync.Mutex
	got map[string]string
}

func (f *textSender) Send(_ context.Context, ch kitnotify.Channel, m kitnotify.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.got == nil {
		f.got = map[string]string{}
	}
	f.got[ch.(kitnotify.Webhook).URL] = m.Text
	return nil
}

func (f *textSender) text(url string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.got[url]
}
