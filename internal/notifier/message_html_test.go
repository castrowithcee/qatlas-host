package notifier_test

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	kitnotify "github.com/castrowithcee/qatlas-kit/notify"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	golden := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(golden, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("HTML differs from %s:\ngot:\n%s\nwant:\n%s", golden, got, want)
	}
}

func smtpChannel(name string, immediate ...string) notifier.Channel {
	return notifier.Channel{Name: name, Type: notifier.TypeSMTP, Events: notifier.AllEvents, ImmediateEvents: immediate,
		Host: "mail.example.test", From: "qhost@example.test", To: []string{"ops@example.test"}}
}

func mailMessages(r *collectRig, n int) []kitnotify.Message {
	r.t.Helper()
	waitFor(r.t, func() bool {
		r.send.mu.Lock()
		defer r.send.mu.Unlock()
		return len(r.send.got["smtp://mail.example.test"]) >= n
	}, "the email")
	r.send.mu.Lock()
	defer r.send.mu.Unlock()
	return append([]kitnotify.Message(nil), r.send.got["smtp://mail.example.test"]...)
}

// nasty is a value with every character the HTML must escape.
const nasty = `<script>alert("x")</script> & 'q'`

func TestDigestEmailCarriesAnEscapedHTMLTable(t *testing.T) {
	r := newCollectRig(t, &chatSender{}, smtpChannel("mail"), slack("chat"))
	r.collect(notifier.Event{Type: notifier.EventUpdateAvailable, Subject: notifier.Subject{Area: "stack", Name: nasty}})
	r.clock.Advance(time.Minute)
	r.collect(notifier.Event{Type: notifier.EventContainerFailed, Stack: "web", Kind: "exited", Container: "web-app-1"})
	r.clock.Advance(4 * time.Minute)
	m := mailMessages(r, 1)[0]
	if strings.Contains(m.HTML, "<script>") || !strings.Contains(m.HTML, "&lt;script&gt;") {
		t.Fatalf("value not escaped:\n%s", m.HTML)
	}
	if m.Text == "" || strings.Contains(m.Text, "<table") {
		t.Fatalf("text = %q", m.Text)
	}
	checkGolden(t, "digest_email.golden.html", m.HTML)
	if got := r.awaitMessages("chat", 1)[0]; got.HTML != "" {
		t.Fatalf("a chat message carries HTML: %s", got.HTML)
	}
}

func TestImmediateEmailCarriesAnHTMLTableWithOneRow(t *testing.T) {
	r := newCollectRig(t, &chatSender{}, smtpChannel("mail", notifier.EventFailed))
	if !r.d.Submit(notifier.Event{Type: notifier.EventFailed, Stack: "web", Run: "r1", Commit: "0123456789abcdef", Error: nasty}) {
		t.Fatal("event not taken")
	}
	m := mailMessages(r, 1)[0]
	if strings.Count(m.HTML, "<tr>") != 2 || strings.Contains(m.HTML, "<script>") {
		t.Fatalf("html:\n%s", m.HTML)
	}
	checkGolden(t, "event_email.golden.html", m.HTML)
}

func TestEmailFallsBackToTextWhenTheHTMLIsTooLarge(t *testing.T) {
	r := newCollectRig(t, &chatSender{}, smtpChannel("mail", notifier.EventFailed))
	big := strings.Repeat("<&>", kitnotify.MaxHTML)
	if !r.d.Submit(notifier.Event{Type: notifier.EventFailed, Stack: "web", Run: "r1", Error: big}) {
		t.Fatal("event not taken")
	}
	m := mailMessages(r, 1)[0]
	if m.HTML != "" || !strings.Contains(m.Text, "Run r1 failed") {
		t.Fatalf("html %d bytes, text %q", len(m.HTML), m.Text)
	}
}
