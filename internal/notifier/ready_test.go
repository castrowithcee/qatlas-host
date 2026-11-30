package notifier_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

const settingsFormat1 = `{
  "schema": 1,
  "channels": [
    {"name": "alerts", "type": "webhook", "events": ["succeeded", "failed", "update-available"]},
    {"name": "quiet", "type": "webhook", "events": ["succeeded", "recovered"]}
  ]
}
`

func TestSettingsInFormat1GiveFailedChannelsTheReadinessEvents(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "notify.json")
	if err := os.WriteFile(path, []byte(settingsFormat1), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := notifier.OpenSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.List()
	if err != nil || len(list) != 2 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	wantAlerts := []string{"succeeded", "failed", "update-available", "not-ready", "ready"}
	if list[0].Name != "alerts" || !slices.Equal(list[0].Events, wantAlerts) {
		t.Fatalf("alerts = %+v, want %v", list[0], wantAlerts)
	}
	if list[1].Name != "quiet" || !slices.Equal(list[1].Events, []string{"succeeded", "recovered"}) {
		t.Fatalf("quiet = %+v", list[1])
	}
	if b, _ := os.ReadFile(path); string(b) != settingsFormat1 {
		t.Fatalf("a read changed the file:\n%s", b)
	}
	if errs := notifier.CheckFormats(dir); len(errs) != 0 {
		t.Fatalf("format 1 refused: %v", errs)
	}
	// only format 2 is written
	if err := s.Remove("quiet"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(strings.ReplaceAll(string(b), " ", ""), `"schema":2`) || !strings.Contains(string(b), "not-ready") {
		t.Fatalf("written file:\n%s", b)
	}
	if errs := notifier.CheckFormats(dir); len(errs) != 0 {
		t.Fatalf("format 2 refused: %v", errs)
	}
}

func TestReadinessEventsAreSelectableAndHaveTexts(t *testing.T) {
	got, err := notifier.NormalizeEvents([]string{"ready", "not-ready", "failed"})
	if err != nil || !slices.Equal(got, []string{"failed", "not-ready", "ready"}) {
		t.Fatalf("events = %v, %v", got, err)
	}
	ev := notifier.Event{Type: notifier.EventNotReady, Stack: "web", Run: "r1", Commit: strings.Repeat("a", 40)}
	if m := notifier.Message(ev); m.Event != "not-ready" || !strings.Contains(m.Subject, "not ready") || strings.Contains(m.Subject, "deployed") {
		t.Fatalf("not-ready message = %+v", m)
	}
	ev.Type = notifier.EventReady
	if m := notifier.Message(ev); m.Event != "ready" || !strings.Contains(m.Subject, "is ready") {
		t.Fatalf("ready message = %+v", m)
	}
}
