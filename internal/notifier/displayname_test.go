package notifier_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

const shopName = "Shop production"

func TestAWebhookGetsTheDisplayNameAsOneMoreFieldAndNoOtherFieldChanges(t *testing.T) {
	ev := notifier.Event{Type: notifier.EventFailed, Stack: "web", Run: "r1", Commit: "0123456789abcdef", Error: "boom"}
	plain := notifier.Message(ev)
	ev.DisplayName, ev.HostName = shopName, "srv-4711.example.net"
	named := notifier.WithHostLine(notifier.Message(ev), ev)
	var p, n map[string]any
	if json.Unmarshal(plain.JSON, &p) != nil || json.Unmarshal(named.JSON, &n) != nil {
		t.Fatal("JSON")
	}
	if _, ok := p["display_name"]; ok {
		t.Fatalf("a name appeared without a name: %s", plain.JSON)
	}
	if n["display_name"] != shopName {
		t.Fatalf("named = %s", named.JSON)
	}
	delete(n, "display_name")
	if a, b := mustJSON(t, p), mustJSON(t, n); a != b {
		t.Fatalf("fields changed:\n%s\n%s", a, b)
	}
	if !strings.HasPrefix(named.Text, "Host: Shop production (srv-4711.example.net)\n") || named.Text != "Host: Shop production (srv-4711.example.net)\n"+plain.Text {
		t.Fatalf("text = %q", named.Text)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestTheDisplayNameIsReadAtEveryDeliveryAndNeverChangesAMessageWithout(t *testing.T) {
	r := newCollectRig(t, &chatSender{}, slack("chat", notifier.EventFailed))
	send := func() string {
		n := len(r.send.messages("chat"))
		if !r.d.Submit(notifier.Event{Type: notifier.EventFailed, Stack: "web", Run: "r1", Commit: "0123456789abcdef"}) {
			t.Fatal("event not taken")
		}
		return r.awaitMessages("chat", n+1)[n].Text
	}
	before := send()
	if strings.Contains(before, "Host:") {
		t.Fatalf("without a name: %q", before)
	}
	r.name.Store(shopName)
	if got := send(); got != "Host: Shop production (qhost-demo.example.test)\n"+before {
		t.Fatalf("with a name: %q", got)
	}
	r.name.Store("")
	if got := send(); got != before {
		t.Fatalf("name cleared again: %q", got)
	}
}

func TestEmailAndDigestShowTheDisplayNameWithTheHostNameEscaped(t *testing.T) {
	r := newCollectRig(t, &chatSender{}, smtpChannel("mail"), slack("chat"))
	r.name.Store(nasty)
	r.collect(notifier.Event{Type: notifier.EventUpdateAvailable, Subject: notifier.Subject{Area: "stack", Name: "web"}})
	r.clock.Advance(time.Minute)
	r.collect(notifier.Event{Type: notifier.EventContainerFailed, Stack: "web", Kind: "exited", Container: "web-app-1"})
	r.clock.Advance(4 * time.Minute)
	m := mailMessages(r, 1)[0]
	if strings.Contains(m.HTML, "<script>") || !strings.Contains(m.HTML, "&lt;script&gt;") ||
		!strings.Contains(m.HTML, "(qhost-demo.example.test)") {
		t.Fatalf("html:\n%s", m.HTML)
	}
	checkGolden(t, "digest_email_named.golden.html", m.HTML)
	chat := r.awaitMessages("chat", 1)[0]
	if !strings.HasPrefix(chat.Text, "Host: "+nasty+" (qhost-demo.example.test)\nSubject | State | Time") {
		t.Fatalf("digest text = %q", chat.Text)
	}
}

func TestAnImmediateEmailNamesTheHostInItsTableAndFirstLine(t *testing.T) {
	r := newCollectRig(t, &chatSender{}, smtpChannel("mail", notifier.EventFailed))
	r.name.Store(shopName + " | <b>")
	if !r.d.Submit(notifier.Event{Type: notifier.EventFailed, Stack: "web", Run: "r1", Commit: "0123456789abcdef"}) {
		t.Fatal("event not taken")
	}
	m := mailMessages(r, 1)[0]
	if !strings.Contains(m.HTML, "Shop production ¦ &lt;b&gt; (qhost-demo.example.test)") || strings.Contains(m.HTML, "<b>") {
		t.Fatalf("html:\n%s", m.HTML)
	}
	checkGolden(t, "event_email_named.golden.html", m.HTML)
}
