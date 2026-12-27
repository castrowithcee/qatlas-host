package notifier_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

const settingsFormat2 = `{
  "schema": 2,
  "channels": [
    {"name": "alerts", "type": "webhook", "events": ["succeeded", "update-available", "ready"]},
    {"name": "quiet", "type": "webhook", "events": ["succeeded", "failed", "not-ready", "ready"]}
  ]
}
`

func TestSettingsInFormat2GiveUpdateAvailableChannelsCheckFailed(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "notify.json")
	if err := os.WriteFile(path, []byte(settingsFormat2), 0o600); err != nil {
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
	if want := []string{"succeeded", "update-available", "patch-available", "ready", "check-failed"}; !slices.Equal(list[0].Events, want) {
		t.Fatalf("alerts = %v, want %v", list[0].Events, want)
	}
	if want := []string{"succeeded", "failed", "not-ready", "ready"}; !slices.Equal(list[1].Events, want) {
		t.Fatalf("quiet = %v, want %v", list[1].Events, want)
	}
	if b, _ := os.ReadFile(path); string(b) != settingsFormat2 {
		t.Fatalf("a read changed the file:\n%s", b)
	}
	if err := s.Remove("quiet"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); !strings.Contains(strings.ReplaceAll(string(b), " ", ""), `"schema":10`) || !strings.Contains(string(b), "check-failed") {
		t.Fatalf("written file:\n%s", b)
	}
}

func TestCheckFailedIsSelectableAndHasAText(t *testing.T) {
	got, err := notifier.NormalizeEvents([]string{"check-failed", "ready"})
	if err != nil || !slices.Equal(got, []string{"ready", "check-failed"}) {
		t.Fatalf("events = %v, %v", got, err)
	}
	if all, _ := notifier.NormalizeEvents(nil); !slices.Contains(all, "check-failed") {
		t.Fatalf("a channel without a selection lacks check-failed: %v", all)
	}
	m := notifier.Message(notifier.Event{Type: notifier.EventCheckFailed, Stack: "web", Error: "APP_TAG: rate limited"})
	if m.Event != "check-failed" || !strings.Contains(m.Subject, "web") || !strings.Contains(m.Text, "Error: APP_TAG: rate limited") || !strings.Contains(string(m.JSON), `"error":"APP_TAG: rate limited"`) {
		t.Fatalf("message = %+v", m)
	}
}

const settingsFormat3 = `{
  "schema": 3,
  "channels": [
    {"name": "alerts", "type": "webhook", "events": ["rolled-back"], "send_logs": true}
  ]
}
`

func TestSettingsInFormat3HaveContainerLogsOffAndFormat4RoundTrips(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "notify.json")
	if err := os.WriteFile(path, []byte(settingsFormat3), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := notifier.OpenSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.List()
	if err != nil || len(list) != 1 || list[0].SendLogs {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if err := s.Add(notifier.Channel{Name: "logs", Type: notifier.TypeWebhook, Events: []string{"rolled-back"}, SendLogs: true}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(strings.ReplaceAll(string(b), " ", ""), `"schema":10`) {
		t.Fatalf("written file:\n%s", b)
	}
	s2, _ := notifier.OpenSettings(dir)
	list, _ = s2.List()
	if len(list) != 2 || list[0].SendLogs || !list[1].SendLogs {
		t.Fatalf("after a round trip: %+v", list)
	}
}
