package notifier_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

const settingsFormat4Updates = `{
  "schema": 4,
  "channels": [
    {"name": "alerts", "type": "webhook", "events": ["failed", "update-available"]},
    {"name": "quiet", "type": "webhook", "events": ["failed"]}
  ]
}
`

func TestSettingsInFormat4GiveUpdateAvailableChannelsPatchAvailable(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "notify.json")
	if err := os.WriteFile(path, []byte(settingsFormat4Updates), 0o600); err != nil {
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
	if want := []string{"failed", "update-available", "patch-available"}; !slices.Equal(list[0].Events, want) {
		t.Fatalf("alerts = %v, want %v", list[0].Events, want)
	}
	if want := []string{"failed"}; !slices.Equal(list[1].Events, want) {
		t.Fatalf("quiet = %v, want %v", list[1].Events, want)
	}
}

func TestPatchAvailableIsSelectableAndHasATextAndWebhookFields(t *testing.T) {
	got, err := notifier.NormalizeEvents([]string{"ready", "patch-available"})
	if err != nil || !slices.Equal(got, []string{"patch-available", "ready"}) {
		t.Fatalf("events = %v, %v", got, err)
	}
	if all, _ := notifier.NormalizeEvents(nil); !slices.Contains(all, "patch-available") {
		t.Fatalf("a channel without a selection lacks patch-available: %v", all)
	}
	m := notifier.Message(notifier.Event{Type: notifier.EventPatchAvailable, Stack: "web", Patches: []notifier.PatchItem{
		{Service: "app", Image: "registry.example.test/app", Current: "1.2.3", Available: "1.2.5"}}})
	if m.Event != "patch-available" || !strings.Contains(m.Subject, "web") ||
		!strings.Contains(m.Text, "app (registry.example.test/app): 1.2.3 -> 1.2.5") ||
		!strings.Contains(string(m.JSON), `"patches":[{"service":"app","image":"registry.example.test/app","current":"1.2.3","available":"1.2.5"}]`) {
		t.Fatalf("message = %+v", m)
	}
}

func TestSeenInFormat1IsReadAndKeptUntilTheNextMark(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "notify-updates.json")
	doc := `{"schema": 1, "versions": {"web": {"WEB_TAG": "2.0.0"}}}`
	if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := notifier.OpenSeen(dir)
	if err != nil {
		t.Fatal(err)
	}
	old := notifier.Item{Variable: "WEB_TAG", Available: "2.0.0"}
	patch := notifier.Item{Variable: notifier.PatchKey("app"), Available: "1.2.5"}
	fresh, err := s.Fresh("web", []notifier.Item{old, patch})
	if err != nil || len(fresh) != 1 || fresh[0] != patch {
		t.Fatalf("fresh = %+v, %v", fresh, err)
	}
	if b, _ := os.ReadFile(path); string(b) != doc {
		t.Fatalf("reading changed the file:\n%s", b)
	}
	if err := s.Mark("web", fresh); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	flat := strings.ReplaceAll(string(b), " ", "")
	if !strings.Contains(flat, `"schema":2`) || !strings.Contains(flat, `"WEB_TAG":"2.0.0"`) || !strings.Contains(flat, `"service:app":"1.2.5"`) {
		t.Fatalf("written file:\n%s", b)
	}
}
