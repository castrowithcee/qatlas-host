package service_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func intPtr(n int) *int { return &n }

func credentialNames(t *testing.T, h *harness) []string {
	t.Helper()
	var stored control.CredentialListResult
	if err := h.call(control.CredentialListCommand, nil, &stored); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range stored.Credentials {
		names = append(names, c.Name)
	}
	slices.Sort(names)
	return names
}

func listChannel(t *testing.T, h *harness, name string) control.NotifyChannelInfo {
	t.Helper()
	var list control.NotifyListResult
	if err := h.call(control.NotifyListCommand, nil, &list); err != nil {
		t.Fatal(err)
	}
	for _, c := range list.Channels {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no channel %s in %+v", name, list)
	return control.NotifyChannelInfo{}
}

// notifySet changes a channel and returns the answer, decoded into a fresh value because it omits empty fields.
func notifySet(t *testing.T, h *harness, a control.NotifySetArgs) control.NotifyChannelInfo {
	t.Helper()
	var res control.NotifyChannelInfo
	if err := h.call(control.NotifySetCommand, a, &res); err != nil {
		t.Fatal(err)
	}
	return res
}

func TestNotifySetChangesSettingsAndKeepsSecretsAndTheRest(t *testing.T) {
	rcv := newReceiver(t)
	h := startWith(t, nil, withNotify(rcv))
	add := control.NotifyAddArgs{Name: "chat", Type: control.NotifySlack, Secret: rcv.url("/ok"),
		Events: []string{"failed", "rollback-failed"}, SendLogs: true}
	if err := h.call(control.NotifyAddCommand, add, nil); err != nil {
		t.Fatal(err)
	}
	before := credentialNames(t, h)

	res := notifySet(t, h, control.NotifySetArgs{Name: "chat", DigestWait: intPtr(0)})
	if res.DigestWait != 0 || !res.SendLogs || !slices.Equal(res.Events, []string{"failed", "rollback-failed"}) ||
		!slices.Equal(res.ImmediateEvents, []string{"rollback-failed"}) {
		t.Fatalf("only the wait may change: %+v", res)
	}
	// Narrowing the events drops the immediate event the channel no longer receives.
	res = notifySet(t, h, control.NotifySetArgs{Name: "chat", Events: []string{"succeeded"}})
	if !slices.Equal(res.Events, []string{"succeeded"}) || len(res.ImmediateEvents) != 0 || res.DigestWait != 0 {
		t.Fatalf("events: %+v", res)
	}
	off := false
	notifySet(t, h, control.NotifySetArgs{Name: "chat", SendLogs: &off})
	if got := listChannel(t, h, "chat"); got.SendLogs || got.Type != control.NotifySlack {
		t.Fatalf("after send-logs off: %+v", got)
	}
	if after := credentialNames(t, h); !slices.Equal(before, after) {
		t.Fatalf("credentials %v became %v", before, after)
	}
	// The secret still works: a test message reaches the receiver.
	if err := h.call(control.NotifyTestCommand, control.NotifyNameArgs{Name: "chat"}, nil); err != nil {
		t.Fatalf("test after set: %v", err)
	}
	if got := rcv.seen("/ok"); len(got) != 1 {
		t.Fatalf("receiver saw %d requests", len(got))
	}
}

func TestNotifySetChangesTheTargetOfAnSMTPChannel(t *testing.T) {
	h := startWith(t, nil)
	add := control.NotifyAddArgs{Name: "mail", Type: control.NotifySMTP, Host: "mail.example.test", From: "qhost@example.test",
		To: []string{"ops@example.test"}, User: "qhost", Secret: mailPassword}
	if err := h.call(control.NotifyAddCommand, add, nil); err != nil {
		t.Fatal(err)
	}
	var res control.NotifyChannelInfo
	set := control.NotifySetArgs{Name: "mail", To: []string{"dev@example.test", "ops@example.test"}, Port: 2525, Security: "tls"}
	if err := h.call(control.NotifySetCommand, set, &res); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.To, set.To) || res.Port != 2525 || res.Security != "tls" || res.Host != "mail.example.test" ||
		res.From != "qhost@example.test" || res.User != "qhost" || res.DigestWait != 60 {
		t.Fatalf("result = %+v", res)
	}
	if !slices.Contains(credentialNames(t, h), "notify.mail") {
		t.Fatal("the password is gone")
	}
}

func TestNotifySetRefusesWhatAddRefusesAndWhatCannotChange(t *testing.T) {
	rcv := newReceiver(t)
	h := startWith(t, nil, withNotify(rcv))
	addWebhook(t, h, "hook", rcv.url("/ok"), "failed")
	if err := h.call(control.NotifyAddCommand, control.NotifyAddArgs{Name: "chat", Type: control.NotifySlack, Secret: rcv.url("/ok")}, nil); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string]control.NotifySetArgs{
		"webhook with a wait":          {Name: "hook", DigestWait: intPtr(5)},
		"wait too long":                {Name: "chat", DigestWait: intPtr(601)},
		"unknown event":                {Name: "chat", Events: []string{"nonsense"}},
		"immediate event not received": {Name: "chat", Events: []string{"failed"}, ImmediateEvents: []string{"succeeded"}},
		"setting of another type":      {Name: "chat", Host: "mail.example.test"},
		"user without a password":      {Name: "chat", User: "qhost"},
	} {
		before := listChannel(t, h, args.Name)
		wantCode(t, h.call(control.NotifySetCommand, args, nil), control.CodeInvalid)
		if after := listChannel(t, h, args.Name); !slices.Equal(before.Events, after.Events) || before.DigestWait != after.DigestWait {
			t.Errorf("%s: a refused change was stored: %+v became %+v", name, before, after)
		}
	}
	wantCode(t, h.call(control.NotifySetCommand, control.NotifySetArgs{Name: "missing", DigestWait: intPtr(1)}, nil), control.CodeNoSuchChannel)
	// Name and type are not arguments, and neither is a secret.
	wantCode(t, h.call(control.NotifySetCommand, map[string]any{"name": "chat", "type": "webhook"}, nil), control.CodeBadRequest)
	wantCode(t, h.call(control.NotifySetCommand, map[string]any{"name": "chat", "secret": hookToken}, nil), control.CodeBadRequest)
}

func TestNotifySetChangesAChannelTakenOverFromFormat4(t *testing.T) {
	h := newHarness(t)
	if err := os.MkdirAll(h.state, 0o700); err != nil {
		t.Fatal(err)
	}
	doc := `{"schema": 4, "channels": [{"name": "chat", "type": "slack", "events": ["failed", "recovery-failed"]}]}`
	if err := os.WriteFile(filepath.Join(h.state, "notify.json"), []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	h.run(nil)
	if got := listChannel(t, h, "chat"); got.DigestWait != 60 {
		t.Fatalf("taken over: %+v", got)
	}
	var res control.NotifyChannelInfo
	if err := h.call(control.NotifySetCommand, control.NotifySetArgs{Name: "chat", DigestWait: intPtr(300)}, &res); err != nil {
		t.Fatal(err)
	}
	if res.DigestWait != 300 || !slices.Equal(res.ImmediateEvents, []string{"recovery-failed"}) {
		t.Fatalf("result = %+v", res)
	}
	raw, _ := os.ReadFile(filepath.Join(h.state, "notify.json"))
	if !strings.Contains(string(raw), `"schema": 5`) || strings.Contains(string(raw), hookToken) {
		t.Fatalf("notify.json = %s", raw)
	}
}
