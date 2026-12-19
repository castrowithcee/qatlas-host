package hostservice

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	kitnotify "github.com/castrowithcee/qatlas-kit/notify"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/credentials"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/hostvault"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

// fakeSender records what the host service sends instead of reaching a network; fail, when set, makes every
// delivery fail with that error.
type fakeSender struct {
	mu   sync.Mutex
	sent []sentMessage
	fail error
}

type sentMessage struct {
	ch  kitnotify.Channel
	msg kitnotify.Message
}

func (f *fakeSender) Send(_ context.Context, ch kitnotify.Channel, m kitnotify.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, sentMessage{ch, m})
	return f.fail
}

func (f *fakeSender) messages() []sentMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.sent)
}

// inventedWebhook returns the arguments of a webhook channel whose secret parts are made up for this test run.
func inventedWebhook(name string, events ...string) control.NotifyAddArgs {
	a := control.NotifyAddArgs{Name: name, Type: control.NotifyWebhook, Events: events}
	a.Secret, a.Key = inventedURL("https"), rand.Text()
	return a
}

// inventedURL returns a made-up address on the example domain for this test run.
func inventedURL(scheme string) string {
	return scheme + "://hooks.example.test/" + strings.ToLower(rand.Text())
}

func startNotify(t *testing.T, peer *atomic.Uint32, sender notifier.Sender) env {
	t.Helper()
	return startWith(t, func(net.Conn) (uint32, error) { return peer.Load(), nil }, func(c *Config) { c.notifySender = sender })
}

// noSecret fails when one of the secrets is in text.
func noSecret(t *testing.T, where, text string, secrets ...string) {
	t.Helper()
	for _, s := range secrets {
		if strings.Contains(text, s) {
			t.Fatalf("%s holds a secret: %s", where, text)
		}
	}
}

func TestHostChannelsAreAddedChangedTestedAndRemovedWithoutADeployment(t *testing.T) {
	var peer atomic.Uint32
	sender := &fakeSender{}
	e := startNotify(t, &peer, sender)
	add := inventedWebhook("ops")
	addAndChange(t, e, add)
	peer.Store(4100) // an administrator reads without root
	var list control.NotifyListResult
	if err := e.do(control.NotifyListCommand, nil, &list); err != nil || len(list.Channels) != 1 || list.Channels[0].Name != "ops" {
		t.Fatalf("list = %+v, %v", list, err)
	}
	peer.Store(0)
	var tested control.NotifyTestResult
	if err := e.do(control.NotifyTestCommand, control.NotifyNameArgs{Name: "ops"}, &tested); err != nil || tested.Name != "ops" {
		t.Fatalf("test = %+v, %v", tested, err)
	}
	got := sender.messages()
	if len(got) != 1 || got[0].msg.Event != "test" {
		t.Fatalf("sent = %+v", got)
	}
	if w, _ := got[0].ch.(kitnotify.Webhook); w.URL != add.Secret || w.Key != add.Key {
		t.Fatal("the test message did not use the stored credentials")
	}
	creds := filepath.Join(e.stateDir, credentials.ValuesDir)
	if names := dirNames(t, creds); !slices.Equal(names, []string{"notify.ops", "notify.ops.key"}) {
		t.Fatalf("credentials = %v", names)
	}
	if err := e.do(control.NotifyRemoveCommand, control.NotifyNameArgs{Name: "ops"}, nil); err != nil {
		t.Fatal(err)
	}
	wantCode(t, e.do(control.NotifyTestCommand, control.NotifyNameArgs{Name: "ops"}, nil), control.CodeNoSuchChannel)
	if names := dirNames(t, creds); len(names) != 0 {
		t.Fatalf("credentials left after the removal: %v", names)
	}
	if err := e.do(control.NotifyListCommand, nil, &list); err != nil || len(list.Channels) != 0 {
		t.Fatalf("list after the removal = %+v, %v", list, err)
	}
	wantActions(t, e, auditlog.OperationNotifyRead, auditlog.OperationNotifyChange, auditlog.OperationNotifyTest)
}

// addAndChange adds the channel as root, refuses it a second time and narrows its events.
func addAndChange(t *testing.T, e env, add control.NotifyAddArgs) {
	t.Helper()
	if err := e.do(control.NotifyAddCommand, add, nil); err != nil {
		t.Fatal(err)
	}
	wantCode(t, e.do(control.NotifyAddCommand, add, nil), control.CodeChannelExists)
	var changed control.NotifyChannelInfo
	if err := e.do(control.NotifySetCommand, control.NotifySetArgs{Name: add.Name, Events: []string{"failed"}}, &changed); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(changed.Events, []string{"failed"}) || changed.Type != add.Type {
		t.Fatalf("changed = %+v", changed)
	}
}

// wantActions fails unless the action log has an entry of each action.
func wantActions(t *testing.T, e env, want ...string) {
	t.Helper()
	actions := map[string]bool{}
	for _, r := range e.entries(t) {
		actions[r.Entry.Action] = true
	}
	for _, a := range want {
		if !actions[a] {
			t.Errorf("the action log has no entry %s", a)
		}
	}
}

func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("%s: %v, %v", e.Name(), info, err)
		}
		out = append(out, e.Name())
	}
	return out
}

func TestOnlyRootChangesTheChannelsOfTheHost(t *testing.T) {
	var peer atomic.Uint32
	sender := &fakeSender{}
	e := startNotify(t, &peer, sender)
	if err := e.do(control.NotifyAddCommand, inventedWebhook("ops"), nil); err != nil {
		t.Fatal(err)
	}
	for uid, code := range map[uint32]string{4100: control.CodeNotRoot, 4102: control.CodeNotAdmin} {
		peer.Store(uid)
		wantCode(t, e.do(control.NotifyAddCommand, inventedWebhook("other"), nil), code)
		wantCode(t, e.do(control.NotifySetCommand, control.NotifySetArgs{Name: "ops", Events: []string{"failed"}}, nil), code)
		wantCode(t, e.do(control.NotifyRemoveCommand, control.NotifyNameArgs{Name: "ops"}, nil), code)
		wantCode(t, e.do(control.NotifyTestCommand, control.NotifyNameArgs{Name: "ops"}, nil), code)
	}
	peer.Store(0)
	var list control.NotifyListResult
	if err := e.do(control.NotifyListCommand, nil, &list); err != nil || len(list.Channels) != 1 || len(list.Channels[0].Events) != len(notifier.HostEvents)-len(notifier.OptInEvents) {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if len(sender.messages()) != 0 {
		t.Fatal("a refused test sent a message")
	}
}

func TestSecretsOfHostChannelsStayOutOfAnswersErrorsAndLogs(t *testing.T) {
	var peer atomic.Uint32
	add := inventedWebhook("ops")
	// A failure that quotes the address must reach no answer and no log as it is.
	sender := &fakeSender{fail: errors.New("post " + add.Secret + ": refused")}
	e := startNotify(t, &peer, sender)
	var added control.NotifyChannelInfo
	if err := e.do(control.NotifyAddCommand, add, &added); err != nil {
		t.Fatal(err)
	}
	var list json.RawMessage
	if err := e.do(control.NotifyListCommand, nil, &list); err != nil {
		t.Fatal(err)
	}
	answers, _ := json.Marshal(added)
	noSecret(t, "an answer", string(answers)+string(list), add.Secret, add.Key)
	err := e.do(control.NotifyTestCommand, control.NotifyNameArgs{Name: "ops"}, nil)
	if err == nil || !strings.Contains(err.Error(), redact.Marker) {
		t.Fatalf("test = %v", err)
	}
	noSecret(t, "the error of a test", err.Error(), add.Secret, add.Key)
	// A refused secret is not echoed either.
	bad := inventedWebhook("bad")
	bad.Secret = inventedURL("ftp")
	err = e.do(control.NotifyAddCommand, bad, nil)
	wantCode(t, err, control.CodeInvalid)
	noSecret(t, "the refusal of a channel", err.Error(), bad.Secret, bad.Key)
	settings, rerr := os.ReadFile(filepath.Join(e.stateDir, notifier.HostSettingsFile))
	if rerr != nil {
		t.Fatal(rerr)
	}
	noSecret(t, "the settings file", string(settings), add.Secret, add.Key)
	e.stop()
	noSecret(t, "the service log", e.logs.String(), add.Secret, add.Key, bad.Secret, bad.Key)
	for _, day := range dirFiles(t, LogDir(e.stateDir)) {
		raw, err := os.ReadFile(day)
		if err != nil {
			t.Fatal(err)
		}
		noSecret(t, "the action log", string(raw), add.Secret, add.Key, bad.Secret, bad.Key)
	}
}

func dirFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, filepath.Join(dir, e.Name()))
	}
	return out
}

// The dispatcher of the host takes an event the way a deploy instance would hand it on: only the channels
// that selected it get it, and a failed delivery logs no secret.
func TestEventsReachTheHostChannelsThatSelectedThem(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	logs := &lockedBuffer{}
	secrets := &redact.Redactor{}
	ops, quiet := inventedWebhook("ops", "failed"), inventedWebhook("quiet", "succeeded")
	sender := &fakeSender{fail: errors.New("post " + ops.Secret + ": refused")}
	creds, err := hostvault.Open(dir, secrets.Add, 0)
	if err != nil {
		t.Fatal(err)
	}
	n, err := newHostNotify(dir, filepath.Join(dir, "display-name.json"), "v9.9.9", creds, secrets, sender, slog.New(redactHandler{next: slog.NewTextHandler(logs, nil), r: secrets}))
	if err != nil {
		t.Fatal(err)
	}
	s := &server{notify: n}
	for _, a := range []control.NotifyAddArgs{ops, quiet} {
		raw, _ := json.Marshal(a)
		if _, err := s.notifyAdd(&call{args: raw}); err != nil {
			t.Fatal(err)
		}
	}
	if !n.submit(notifier.Event{Type: notifier.EventFailed, Stack: "web", Run: "run-1"}) {
		t.Fatal("no channel took the event")
	}
	if n.submit(notifier.Event{Type: notifier.EventReady, Stack: "web"}) {
		t.Fatal("an event no channel selected was taken")
	}
	n.close()
	got := sender.messages()
	if len(got) != 1 || got[0].msg.Event != notifier.EventFailed || got[0].ch.(kitnotify.Webhook).URL != ops.Secret {
		t.Fatalf("sent = %+v", got)
	}
	if !strings.Contains(logs.String(), "notification not delivered") {
		t.Fatalf("the failed delivery is not logged: %s", logs)
	}
	noSecret(t, "the service log", logs.String(), ops.Secret, ops.Key, quiet.Secret, quiet.Key)
}

// A credential store that is not private to the service leaves the channels of the host off with an answer,
// and the rest of the service goes on.
func TestTheServiceGoesOnWhenTheChannelsOfTheHostCannotBeUsed(t *testing.T) {
	e := startCfg(t, func(net.Conn) (uint32, error) { return 0, nil }, func(dir string, c *Config) {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, 0o750); err != nil {
			t.Fatal(err)
		}
		c.notifySender = &fakeSender{}
	})
	if err := e.status(); err != nil {
		t.Fatal(err)
	}
	wantCode(t, e.do(control.NotifyListCommand, nil, nil), control.CodeInternal)
	wantCode(t, e.do(control.NotifyAddCommand, inventedWebhook("ops"), nil), control.CodeInternal)
	if !strings.Contains(e.logs.String(), "the notification channels of the host cannot be used") {
		t.Fatalf("the log does not say why: %s", e.logs)
	}
}

func TestChannelOfTheHostTakesRebootRequiredOnlyThere(t *testing.T) {
	var peer atomic.Uint32
	e := startNotify(t, &peer, &fakeSender{})
	a := inventedWebhook("ops")
	a.Events = []string{notifier.EventRebootRequired}
	var added control.NotifyChannelInfo
	if err := e.do(control.NotifyAddCommand, a, &added); err != nil || len(added.Events) != 1 || added.Events[0] != notifier.EventRebootRequired {
		t.Fatalf("add = %+v, %v", added, err)
	}
	if _, err := notifier.NormalizeEvents([]string{notifier.EventRebootRequired}); err == nil {
		t.Fatal("a channel of a deploy service accepted reboot-required")
	}
}
