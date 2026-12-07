package notifier_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

const settingsFormat4 = `{
  "schema": 4,
  "channels": [
    {"name": "chat", "type": "slack", "events": ["rolled-back", "rollback-failed", "recovery-failed"]},
    {"name": "hook", "type": "webhook", "events": ["succeeded", "rollback-failed"]},
    {"name": "mail", "type": "smtp", "events": ["succeeded"], "host": "mail.example.test", "from": "qhost@example.test", "to": ["ops@example.test"]},
    {"name": "tg", "type": "telegram", "events": ["failed", "recovery-failed"], "chat_id": "-100123"}
  ]
}
`

func writeFormat4(t *testing.T) (dir, path string) {
	t.Helper()
	dir = t.TempDir()
	path = filepath.Join(dir, "notify.json")
	if err := os.WriteFile(path, []byte(settingsFormat4), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, path
}

func TestSettingsInFormat4LoadWithoutImmediateEvents(t *testing.T) {
	dir, path := writeFormat4(t)
	s, err := notifier.OpenSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.List()
	if err != nil || len(list) != 4 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	for _, c := range list {
		if len(c.ImmediateEvents) != 0 {
			t.Errorf("%s: immediate %v", c.Name, c.ImmediateEvents)
		}
	}
	// The file is read as it is and written in format 5 only by the next change.
	if b, _ := os.ReadFile(path); string(b) != settingsFormat4 {
		t.Fatalf("reading changed the file:\n%s", b)
	}
}

func TestEveryOlderSettingsFormatIsRead(t *testing.T) {
	for schema := 1; schema <= 4; schema++ {
		dir := t.TempDir()
		doc := fmt.Sprintf(`{"schema": %d, "channels": [{"name": "chat", "type": "slack", "events": ["failed", "rollback-failed"]}]}`, schema)
		if err := os.WriteFile(filepath.Join(dir, "notify.json"), []byte(doc), 0o600); err != nil {
			t.Fatal(err)
		}
		s, err := notifier.OpenSettings(dir)
		if err != nil {
			t.Fatal(err)
		}
		if list, err := s.List(); err != nil || len(list) != 1 {
			t.Fatalf("format %d: %+v, %v", schema, list, err)
		}
	}
}

const settingsWithWait = `{"schema": 5, "channels": [
  {"name": "chat", "type": "slack", "events": ["succeeded", "ready"], "digest_wait": 120, "immediate_events": ["succeeded"]},
  {"name": "hook", "type": "webhook", "events": ["succeeded"], "digest_wait": 0}
]}`

func TestSettingsWithAQuietTimeLoadAndCollectByTheNewRule(t *testing.T) {
	for name, open := range map[string]func(dir string) (*notifier.Settings, error){
		"instance": notifier.OpenSettings,
		"host":     notifier.OpenHostSettings,
	} {
		dir := t.TempDir()
		file, doc := "notify.json", settingsWithWait
		if name == "host" {
			file, doc = notifier.HostSettingsFile, strings.Replace(settingsWithWait, `"schema": 5`, `"schema": 1`, 1)
		}
		path := filepath.Join(dir, file)
		if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
			t.Fatal(err)
		}
		s, err := open(dir)
		if err != nil {
			t.Fatal(err)
		}
		list, err := s.List()
		if err != nil || len(list) != 2 {
			t.Fatalf("%s: list = %+v, %v", name, list, err)
		}
		// The quiet time is gone: the channel collects for the fixed window, and its own immediate event stays.
		r := newCollectRig(t, &chatSender{}, list[0])
		r.collect(notifier.Event{Type: notifier.EventReady, Stack: "web"})
		r.d.Submit(notifier.Event{Type: notifier.EventSucceeded, Stack: "web", Run: "r1"})
		r.awaitMessages("chat", 1)
		r.clock.Advance(notifier.CollectWindow - time.Second)
		if got := r.send.messages("chat"); len(got) != 1 {
			t.Fatalf("%s: sent before the window ended: %+v", name, got)
		}
		r.clock.Advance(time.Second)
		r.awaitMessages("chat", 2)
		// The next change writes the channel without the quiet time.
		if err := s.Remove("hook"); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(path); strings.Contains(string(b), "digest_wait") {
			t.Fatalf("%s: the quiet time is written again:\n%s", name, b)
		}
	}
}

func TestSettingsRefuseUnknownFieldsOfAChannel(t *testing.T) {
	dir := t.TempDir()
	doc := `{"schema": 5, "channels": [{"name": "chat", "type": "slack", "events": ["failed"], "digest_wait": 0, "digest": 1}]}`
	if err := os.WriteFile(filepath.Join(dir, "notify.json"), []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	s, _ := notifier.OpenSettings(dir)
	if _, err := s.List(); err == nil {
		t.Fatal("an unknown field is read")
	}
}

func TestValidateImmediateEvents(t *testing.T) {
	slack := func(events, immediate []string) notifier.Channel {
		return notifier.Channel{Name: "chat", Type: notifier.TypeSlack, Events: events, ImmediateEvents: immediate}
	}
	secrets := notifier.Secrets{Secret: demoURL}
	got, err := notifier.Validate(slack(nil, []string{"recovery-failed", "failed", "failed"}), &secrets)
	if err != nil || !slices.Equal(got.ImmediateEvents, []string{"failed", "recovery-failed"}) {
		t.Fatalf("valid: %+v, %v", got, err)
	}
	for name, c := range map[string]notifier.Channel{
		"unknown event":    slack(nil, []string{"exploded"}),
		"unselected event": slack([]string{"failed"}, []string{"rollback-failed"}),
	} {
		_, err := notifier.Validate(c, &secrets)
		var ie *notifier.InvalidError
		if err == nil || !errors.As(err, &ie) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
