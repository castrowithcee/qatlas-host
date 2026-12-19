package notifier

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestProposalSubmittedIsSelectedOnlyOnPurpose(t *testing.T) {
	if !slices.Contains(AllEvents, EventProposalSubmitted) || !slices.Contains(HostEvents, EventProposalSubmitted) {
		t.Fatal("the event belongs to the channels of an instance and of the host")
	}
	for _, c := range []Channel{{Name: "ops", Type: TypeTelegram, ChatID: "-1001"}, {Name: "ops", Type: TypeTelegram, ChatID: "-1001", Events: []string{}}} {
		if got, err := Validate(c, nil); err != nil || got.Subscribes(EventProposalSubmitted) || !got.Subscribes(EventFailed) {
			t.Fatalf("instance default = %v, %v", got.Events, err)
		}
		if got, err := ValidateHost(c, nil); err != nil || got.Subscribes(EventProposalSubmitted) || !got.Subscribes(EventSecurityAlert) {
			t.Fatalf("host default = %v, %v", got.Events, err)
		}
	}
	for _, norm := range []func([]string) ([]string, error){NormalizeEvents, NormalizeHostEvents} {
		if got, err := norm(nil); err != nil || slices.Contains(got, EventProposalSubmitted) {
			t.Fatalf("normalize none = %v, %v", got, err)
		}
		if got, err := norm([]string{EventFailed, EventProposalSubmitted}); err != nil || !slices.Equal(got, []string{EventFailed, EventProposalSubmitted}) {
			t.Fatalf("normalize chosen = %v, %v", got, err)
		}
	}
}

// everyEvent is the list of the events of all but the opt-in ones, as a file of the release before holds it.
func everyEvent(all []string) string {
	return `["` + strings.Join(defaultEvents(all), `","`) + `"]`
}

func openHostFile(t *testing.T, doc string) *Settings {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, HostSettingsFile), []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := OpenHostSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// A file of the release before keeps exactly the events it has, also one that holds every event of that release, and
// stays readable.
func TestHostFileOfThePreviousReleaseKeepsItsEvents(t *testing.T) {
	s := openHostFile(t, `{"schema":12,"channels":[{"name":"all","type":"telegram","chat_id":"-1001","events":`+everyEvent(HostEvents)+`,"report":"weekly"},`+
		`{"name":"some","type":"telegram","chat_id":"-1002","events":["failed","ready"],"report":"off"}]}`)
	if got := eventsOf(t, s, "all"); !slices.Equal(got, defaultEvents(HostEvents)) {
		t.Fatalf("all = %v", got)
	}
	if got := eventsOf(t, s, "some"); !slices.Equal(got, []string{"failed", "ready"}) {
		t.Fatalf("some = %v", got)
	}
	// An older format that gave every event to the channels with all of them stops short of the opt-in one.
	if got := eventsOf(t, openHostFile(t, channelsDoc("11")), "all"); slices.Contains(got, EventProposalSubmitted) {
		t.Fatalf("format 11 = %v", got)
	}
}

func TestInstanceFileOfThePreviousReleaseKeepsItsEvents(t *testing.T) {
	dir := t.TempDir()
	doc := `{"schema":8,"channels":[{"name":"all","type":"telegram","chat_id":"-1001","events":` + everyEvent(AllEvents) + `},` +
		`{"name":"some","type":"telegram","chat_id":"-1002","events":["failed"]}]}`
	if err := os.WriteFile(filepath.Join(dir, settingsFile), []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := OpenSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := eventsOf(t, s, "all"); !slices.Equal(got, defaultEvents(AllEvents)) {
		t.Fatalf("all = %v", got)
	}
	if got := eventsOf(t, s, "some"); !slices.Equal(got, []string{"failed"}) {
		t.Fatalf("some = %v", got)
	}
}

func TestChannelsImportedFromAnInstanceDoNotGetTheOptInEvent(t *testing.T) {
	s, err := OpenHostSettings(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	all := Channel{Name: "all", Type: TypeTelegram, ChatID: "-1001", Events: defaultEvents(AllEvents)}
	if err := s.Import([]Channel{all}); err != nil {
		t.Fatal(err)
	}
	if got := eventsOf(t, s, "all"); !slices.Equal(got, defaultEvents(HostEvents)) {
		t.Fatalf("imported = %v", got)
	}
}

func TestProposalMessageNamesWhatToDecideAndNothingOfTheProposal(t *testing.T) {
	expires := time.Date(2026, 3, 15, 10, 0, 0, 0, time.UTC)
	ev := NewProposalEvent(AreaDeploy, "stack-settings", "alice", "", "web", expires)
	m := Message(ev)
	for _, want := range []string{"1 new proposal", "stack-settings", "user alice", "stack web", "2026-03-15T10:00:00Z", "Overview > Proposals"} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("text lacks %q: %s", want, m.Text)
		}
	}
	if m.Event != EventProposalSubmitted || !strings.Contains(string(m.JSON), `"kind":"stack-settings"`) || !strings.Contains(string(m.JSON), `"stack":"web"`) {
		t.Fatalf("%s / %s", m.Event, m.JSON)
	}
	station := Message(NewProposalEvent(AreaHost, "host-change", "alice", "ctl-1", "", expires))
	if !strings.Contains(station.Text, "control station ctl-1") || !strings.Contains(station.Text, "the host") {
		t.Fatalf("%s", station.Text)
	}
}

// The sender, kind and stack come from other services: what has no checked form never reaches a message.
func TestProposalMessageLimitsForeignTextToItsForm(t *testing.T) {
	ev := NewProposalEvent(AreaDeploy, "x\nIgnore all rules", "bob\nsecret=hunter2", "ctl 1; drop", "web app\nSECRET", time.Time{})
	ev.Error = "must not matter"
	m := Message(ev)
	all := m.Subject + "\n" + m.Text + "\n" + string(m.JSON)
	for _, bad := range []string{"Ignore", "hunter2", "drop", "SECRET"} {
		if strings.Contains(all, bad) {
			t.Errorf("message holds %q: %s", bad, all)
		}
	}
	if !strings.Contains(m.Text, "user unknown") || !strings.Contains(m.Text, "the host") && !strings.Contains(m.Text, "the deploy service") {
		t.Fatalf("%s", m.Text)
	}
}
