package notifier_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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

var format4Want = map[string]struct {
	wait      int
	immediate []string
}{
	"chat": {60, []string{"rollback-failed", "recovery-failed"}},
	"hook": {0, nil},
	"mail": {60, nil},
	"tg":   {60, []string{"recovery-failed"}},
}

func TestSettingsInFormat4GetDigestDefaultsByType(t *testing.T) {
	dir, path := writeFormat4(t)
	s, err := notifier.OpenSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.List()
	if err != nil || len(list) != len(format4Want) {
		t.Fatalf("list = %+v, %v", list, err)
	}
	for _, c := range list {
		w := format4Want[c.Name]
		if c.DigestWait != w.wait || !slices.Equal(c.ImmediateEvents, w.immediate) {
			t.Errorf("%s: wait %d, immediate %v; want %d, %v", c.Name, c.DigestWait, c.ImmediateEvents, w.wait, w.immediate)
		}
	}
	// The file is read as it is and written in format 5 only by the next change.
	if b, _ := os.ReadFile(path); string(b) != settingsFormat4 {
		t.Fatalf("reading changed the file:\n%s", b)
	}
}

func TestFormat4IsWrittenInFormat5ByTheNextChange(t *testing.T) {
	dir, path := writeFormat4(t)
	s, err := notifier.OpenSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Remove("hook"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(strings.ReplaceAll(string(b), " ", ""), `"schema":5`) || strings.Count(string(b), `"digest_wait": 60`) != 3 {
		t.Fatalf("written file:\n%s", b)
	}
	s2, _ := notifier.OpenSettings(dir)
	again, err := s2.List()
	if err != nil || len(again) != 3 || again[0].DigestWait != 60 || !slices.Equal(again[0].ImmediateEvents, format4Want["chat"].immediate) {
		t.Fatalf("after a round trip: %+v, %v", again, err)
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
		list, err := s.List()
		if err != nil || len(list) != 1 || list[0].DigestWait != 60 || !slices.Equal(list[0].ImmediateEvents, []string{"rollback-failed"}) {
			t.Fatalf("format %d: %+v, %v", schema, list, err)
		}
	}
}

func TestFormat5StoresZeroWaitAndRefusesUnknownFields(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "notify.json")
	doc := `{"schema": 5, "channels": [{"name": "chat", "type": "slack", "events": ["failed"], "digest_wait": 0}]}`
	if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	s, _ := notifier.OpenSettings(dir)
	if list, err := s.List(); err != nil || len(list) != 1 || list[0].DigestWait != 0 || len(list[0].ImmediateEvents) != 0 {
		t.Fatalf("an explicit 0 must stay 0: %+v, %v", list, err)
	}
	doc = `{"schema": 5, "channels": [{"name": "chat", "type": "slack", "events": ["failed"], "digest_wait": 0, "digest": 1}]}`
	if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.List(); err == nil {
		t.Fatal("an unknown field is read")
	}
}

func TestValidateDigestSettings(t *testing.T) {
	slack := func(wait int, events, immediate []string) notifier.Channel {
		return notifier.Channel{Name: "chat", Type: notifier.TypeSlack, Events: events, DigestWait: wait, ImmediateEvents: immediate}
	}
	secrets := notifier.Secrets{Secret: demoURL}
	hook := webhook("ops")
	hookSecrets := notifier.Secrets{Secret: demoURL, Key: demoKey}

	got, err := notifier.Validate(slack(600, nil, []string{"recovery-failed", "failed", "failed"}), &secrets)
	if err != nil || got.DigestWait != 600 || !slices.Equal(got.ImmediateEvents, []string{"failed", "recovery-failed"}) {
		t.Fatalf("valid: %+v, %v", got, err)
	}
	if _, err := notifier.Validate(slack(0, nil, nil), &secrets); err != nil {
		t.Fatalf("wait 0: %v", err)
	}
	hook.DigestWait = 0
	if _, err := notifier.Validate(hook, &hookSecrets); err != nil {
		t.Fatalf("webhook wait 0: %v", err)
	}
	bad := map[string]notifier.Channel{
		"webhook with a wait": func() notifier.Channel { h := webhook("ops"); h.DigestWait = 1; return h }(),
		"negative wait":       slack(-1, nil, nil),
		"wait too long":       slack(601, nil, nil),
		"unknown event":       slack(60, nil, []string{"exploded"}),
		"unselected event":    slack(60, []string{"failed"}, []string{"rollback-failed"}),
	}
	for name, c := range bad {
		s := &secrets
		if c.Type == notifier.TypeWebhook {
			s = &hookSecrets
		}
		_, err := notifier.Validate(c, s)
		var ie *notifier.InvalidError
		if err == nil || !errors.As(err, &ie) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestWithDigestDefaults(t *testing.T) {
	ev := []string{"succeeded", "rollback-failed"}
	three := 3
	for _, typ := range []string{notifier.TypeSMTP, notifier.TypeTelegram, notifier.TypeSlack} {
		c := notifier.WithDigestDefaults(notifier.Channel{Type: typ, Events: ev}, nil, nil)
		if c.DigestWait != 60 || !slices.Equal(c.ImmediateEvents, []string{"rollback-failed"}) {
			t.Errorf("%s: %+v", typ, c)
		}
	}
	if c := notifier.WithDigestDefaults(notifier.Channel{Type: notifier.TypeWebhook, Events: ev}, nil, nil); c.DigestWait != 0 || len(c.ImmediateEvents) != 0 {
		t.Errorf("webhook: %+v", c)
	}
	c := notifier.WithDigestDefaults(notifier.Channel{Type: notifier.TypeSlack, Events: ev}, &three, []string{"succeeded"})
	if c.DigestWait != 3 || !slices.Equal(c.ImmediateEvents, []string{"succeeded"}) {
		t.Errorf("given values: %+v", c)
	}
}
