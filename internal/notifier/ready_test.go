package notifier_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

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
	wantAlerts := []string{"succeeded", "failed", "update-available", "patch-available", "not-ready", "ready", "check-failed"}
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
	// only the newest format is written
	if err := s.Remove("quiet"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(strings.ReplaceAll(string(b), " ", ""), `"schema":10`) || !strings.Contains(string(b), "not-ready") {
		t.Fatalf("written file:\n%s", b)
	}
	if errs := notifier.CheckFormats(dir); len(errs) != 0 {
		t.Fatalf("format 3 refused: %v", errs)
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

func TestReadinessTextsOfTheMonitorAndOfANotReadyRollback(t *testing.T) {
	since := time.Date(2026, 5, 4, 3, 0, 0, 0, time.UTC)
	lost := notifier.Message(notifier.Event{Type: notifier.EventNotReady, Stack: "web", Since: since, Time: since})
	if !strings.Contains(lost.Subject, "not ready") || strings.Contains(lost.Subject, "started") ||
		!strings.Contains(lost.Text, "no longer passes its HTTP check") || !strings.Contains(lost.Text, "2026-05-04T03:00:00Z") {
		t.Fatalf("lost = %+v", lost)
	}
	back := notifier.Message(notifier.Event{Type: notifier.EventReady, Stack: "web", Since: since, Time: since.Add(90 * time.Second)})
	if !strings.Contains(back.Subject, "is ready") || !strings.Contains(back.Text, "1m30s") {
		t.Fatalf("ready = %+v", back)
	}
	halt := notifier.Message(notifier.Event{Type: notifier.EventNotReady, Stack: "web", Cause: notifier.CauseBackupMissing,
		Error: "the backup of the update is missing", Since: since})
	if !strings.Contains(halt.Text, "not rolled back: the backup of the update is missing") || !strings.Contains(string(halt.JSON), `"cause":"backup-missing"`) {
		t.Fatalf("halt = %+v", halt)
	}
	commit := strings.Repeat("a", 40)
	for typ, did := range map[string]string{notifier.EventRolledBack: "rolled the update back", notifier.EventRollbackFailed: "could not roll the update back"} {
		m := notifier.Message(notifier.Event{Type: typ, Stack: "web", Run: "r1", Commit: commit, Cause: notifier.CauseNotReady})
		if !strings.Contains(m.Text, "was not ready at the end of the observation time") || !strings.Contains(m.Text, did) ||
			!strings.Contains(string(m.JSON), `"cause":"not-ready"`) {
			t.Fatalf("%s = %+v", typ, m)
		}
	}
}
