package notifier

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestChangeTakenBackIsUrgentAndOnlyForTheHost(t *testing.T) {
	if !slices.Contains(urgentEvents, EventChangeTakenBack) {
		t.Fatal("not urgent")
	}
	smtp := Channel{Name: "mail", Type: TypeSMTP, Events: HostEvents}
	if waits(smtp, EventChangeTakenBack) {
		t.Error("a digest channel collects it")
	}
	if _, err := Validate(Channel{Name: "ops", Type: TypeTelegram, ChatID: "-1001", Events: []string{EventChangeTakenBack}}, nil); err == nil {
		t.Fatal("an instance channel selected change-taken-back")
	}
}

func TestHostChannelFormat2GetsChangeTakenBack(t *testing.T) {
	dir := t.TempDir()
	doc := strings.ReplaceAll(channelsDoc("2"), `"check-failed"]}`, `"check-failed","reboot-required"]}`)
	if err := os.WriteFile(filepath.Join(dir, HostSettingsFile), []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := OpenHostSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := eventsOf(t, s, "all"); !slices.Equal(got, defaultEvents(HostEvents)) {
		t.Fatalf("all = %v", got)
	}
	if got := eventsOf(t, s, "some"); !slices.Equal(got, []string{"failed", "ready"}) {
		t.Fatalf("some = %v", got)
	}
}

func TestChangeTakenBackMessage(t *testing.T) {
	ev := Event{Type: EventChangeTakenBack, Action: "demo.set", Sentence: "Set alpha to new.", JournalID: "20300102T020304.000000Z-aabbcc",
		Time: time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)}
	m := Message(ev)
	for _, want := range []string{"demo.set", "Set alpha to new.", ev.JournalID, "2030-01-02T03:04:05Z", "was taken back"} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("text lacks %q: %s", want, m.Text)
		}
	}
	ev.Cause = CauseRevertFailed
	if m := Message(ev); !strings.Contains(m.Text, "taking it back failed") || !strings.Contains(m.Subject, "could not") {
		t.Errorf("failed: %q %q", m.Subject, m.Text)
	}
}
