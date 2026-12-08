package notifier

import (
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

const oldAll = `["succeeded","failed","rolled-back","rollback-failed","container-failed","recovered","recovery-failed","update-available","patch-available","not-ready","ready","check-failed"]`

func channelsDoc(schema string) string {
	return `{"schema":` + schema + `,"channels":[` +
		`{"name":"all","type":"telegram","chat_id":"-1001","events":` + oldAll + `},` +
		`{"name":"some","type":"telegram","chat_id":"-1002","events":["failed","ready"]}]}`
}

func eventsOf(t *testing.T, s *Settings, name string) []string {
	t.Helper()
	c, err := s.Get(name)
	if err != nil {
		t.Fatal(err)
	}
	return c.Events
}

func TestHostChannelWithAllEventsGetsRebootRequiredOnUpdate(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, HostSettingsFile), []byte(channelsDoc("1")), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := OpenHostSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := eventsOf(t, s, "all"); !slices.Equal(got, HostEvents) {
		t.Fatalf("all = %v", got)
	}
	if got := eventsOf(t, s, "some"); !slices.Equal(got, []string{"failed", "ready"}) {
		t.Fatalf("some = %v", got)
	}
}

func TestInstanceChannelsDoNotSelectRebootRequired(t *testing.T) {
	if _, err := Validate(Channel{Name: "ops", Type: TypeTelegram, ChatID: "-1001", Events: []string{EventRebootRequired}}, nil); err == nil {
		t.Fatal("an instance channel selected reboot-required")
	}
	if c, err := Validate(Channel{Name: "ops", Type: TypeTelegram, ChatID: "-1001"}, nil); err != nil || slices.Contains(c.Events, EventRebootRequired) {
		t.Fatalf("%v %v", c.Events, err)
	}
	if c, err := ValidateHost(Channel{Name: "ops", Type: TypeTelegram, ChatID: "-1001"}, nil); err != nil || !slices.Equal(c.Events, HostEvents) {
		t.Fatalf("%v %v", c.Events, err)
	}
}

// A binary of the release before reboot-required cannot hold the new word in a file it reads: it refuses the
// format number of the file and leaves the file unchanged, instead of refusing the word as an invalid channel.
func TestHostSettingsWithRebootRequiredAreRefusedByTheFormerFormat(t *testing.T) {
	dir := t.TempDir()
	s, err := OpenHostSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	c, err := ValidateHost(Channel{Name: "ops", Type: TypeTelegram, ChatID: "-1001"}, &Secrets{Secret: rand.Text()})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Add(c); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, HostSettingsFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Schema int `json:"schema"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil || doc.Schema != 2 || !strings.Contains(string(raw), EventRebootRequired) {
		t.Fatalf("schema %d, %v, %s", doc.Schema, err, raw)
	}
	// The former release read format 1 only.
	if err := formatnum.CheckJSON(path, "schema", raw, 1); err == nil {
		t.Fatal("the former format read the new file")
	}
}

func TestRebootRequiredMessage(t *testing.T) {
	m := Message(Event{Type: EventRebootRequired, Packages: []string{"libc6", "linux-image-6.1"}})
	if m.Event != EventRebootRequired || !strings.Contains(m.Text, "libc6, linux-image-6.1") || !strings.Contains(m.Subject, "restart") {
		t.Fatalf("%+v", m)
	}
	if m := Message(Event{Type: EventRebootRequired, Cause: CauseKernel}); !strings.Contains(m.Text, "newer kernel") {
		t.Fatalf("%+v", m)
	}
}
