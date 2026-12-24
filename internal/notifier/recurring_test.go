package notifier

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSettingsInFormat6GiveContainerFailedChannelsRecurringFailure(t *testing.T) {
	dir := t.TempDir()
	doc := `{"schema":6,"channels":[{"name":"alerts","type":"webhook","events":["container-failed"]},{"name":"quiet","type":"webhook","events":["failed"]}]}`
	if err := os.WriteFile(filepath.Join(dir, settingsFile), []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := OpenSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := eventsOf(t, s, "alerts"); !slices.Equal(got, []string{"container-failed", "stopped-outside", "stacks-held", "recurring-failure"}) {
		t.Fatalf("alerts = %v", got)
	}
	if got := eventsOf(t, s, "quiet"); !slices.Equal(got, []string{"failed"}) {
		t.Fatalf("quiet = %v", got)
	}
}

func TestHostChannelOfFormat10GetsRecurringFailureOnUpdate(t *testing.T) {
	dir := t.TempDir()
	all := slices.DeleteFunc(slices.Clone(HostEvents), func(e string) bool { return e == EventRecurringFailure || e == EventProposalSubmitted })
	doc := strings.Replace(channelsDoc("10"), oldAll, `["`+strings.Join(all, `","`)+`"]`, 1)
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

	// A channel that chose the single failures needs the event that replaces them.
	dir = t.TempDir()
	doc = strings.Replace(channelsDoc("10"), oldAll, `["container-failed","reboot-required"]`, 1)
	if err := os.WriteFile(filepath.Join(dir, HostSettingsFile), []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	if s, err = OpenHostSettings(dir); err != nil {
		t.Fatal(err)
	}
	if got := eventsOf(t, s, "all"); !slices.Equal(got, []string{"container-failed", "stopped-outside", "stacks-held", "recurring-failure", "reboot-required"}) {
		t.Fatalf("chosen = %v", got)
	}
}

func TestRecurringFailureNamesTheTimesAndTheCommonCause(t *testing.T) {
	if !waits(Channel{Type: TypeSMTP}, EventRecurringFailure) {
		t.Fatal("an e-mail channel does not collect it")
	}
	ev := Event{Type: EventRecurringFailure, Stack: "shop", Container: "shop-web-1", Time: time.Date(2030, 3, 6, 3, 1, 0, 0, time.UTC),
		Recurring: &RecurringInfo{Usual: "03:00", Failures: []RecurringTime{{At: "2030-03-04 03:00"}, {At: "2030-03-05 14:10", Other: true}}}}
	has := func(m string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(m, w) {
				t.Fatalf("%q is missing in\n%s", w, m)
			}
		}
	}
	m := Message(ev)
	if m.Subject != "Stack shop: container shop-web-1 fails again and again around 03:00 UTC" {
		t.Fatal(m.Subject)
	}
	has(m.Text, "- 2030-03-04 03:00 UTC\n", "- 2030-03-05 14:10 UTC (another time than usual)", "scheduled job inside the container",
		"does not report every single failure", "every 7 days")
	has(string(m.JSON), `"container":"shop-web-1"`, `"usual":"03:00"`, `"other_time":true`)
	ev.Recurring.Summary, ev.Recurring.More = true, 3
	has(Message(ev).Text, "failed 5 times since the last message", "and 3 earlier ones")
	if got := stateOf(ev); got != "fails again and again" {
		t.Fatalf("state = %q", got)
	}
}

func TestHostChannelOfFormat11StaysReadableWithoutALook(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, HostSettingsFile), []byte(channelsDoc("11")), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := OpenHostSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.Get("some")
	if err != nil || !slices.Equal(c.Events, []string{"failed", "ready"}) || c.SenderName != "" || c.Logo {
		t.Fatalf("some = %+v, %v", c, err)
	}
}
