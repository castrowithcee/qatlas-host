package notifier

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestHostChannelOfFormat6GetsTheResourceEventsOnUpdate(t *testing.T) {
	dir := t.TempDir()
	old := strings.Replace(oldAll, "]", `,"reboot-required","change-taken-back","oom-killed","service-failed","service-recovered",`+
		`"login-new-origin","login-root","login-failures","admin-added","ssh-key-added","port-opened","backup-failed","backup-done"]`, 1)
	doc := strings.Replace(channelsDoc("6"), oldAll, old, 1)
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

func TestOnlyCriticalResourceEventsAreUrgentAndOnlyForChannelsOfTheHost(t *testing.T) {
	for _, e := range format7Events {
		if slices.Contains(urgentEvents, e) != (e == EventResourceCritical) || slices.Contains(AllEvents, e) || !slices.Contains(HostEvents, e) {
			t.Errorf("%s: urgent %v, instance %v, host %v", e, slices.Contains(urgentEvents, e), slices.Contains(AllEvents, e), slices.Contains(HostEvents, e))
		}
	}
	if !waits(Channel{Type: TypeSMTP}, EventResourceWarning) || waits(Channel{Type: TypeSMTP}, EventResourceCritical) {
		t.Fatal("a warning must be collected and a critical one sent at once")
	}
}

func TestAResolvedResourceDropsItsWarningAndCriticalMessage(t *testing.T) {
	subject := func(mount string) Subject { return Subject{Area: "disk", Name: mount} }
	ev := func(typ, mount string) Event { return Event{Type: typ, Subject: subject(mount)} }
	got := Settled([]Event{ev(EventResourceWarning, "/"), ev(EventResourceWarning, "/srv"), ev(EventResourceCritical, "/"), ev(EventResourceResolved, "/")})
	if want := []bool{true, false, true, true}; !slices.Equal(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
}

func TestResourceMessagesNameValueThresholdAndHoldTime(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	base := Event{Resource: ResourceDisk, Mount: "/srv", Value: 91.25, Threshold: 85, Hold: 5 * time.Minute, Time: at}
	for name, c := range map[string]struct {
		ev   Event
		want []string
	}{
		"warning":  {withType(base, EventResourceWarning), []string{"Disk space on /srv is at 91.2%", "warning threshold of 85.0%", "at least 5m0s", "cannot write any more", "2026-01-02T03:04:05Z"}},
		"critical": {withType(base, EventResourceCritical), []string{"critically low", "critical threshold of 85.0%"}},
		"eased":    {func() Event { e := withType(base, EventResourceWarning); e.Cause = CauseEased; return e }(), []string{"improved", "still above the warning threshold"}},
		"resolved": {func() Event {
			e := withType(base, EventResourceResolved)
			e.Since = at.Add(-time.Hour)
			return e
		}(), []string{"fine again", "lasted 1h0m0s"}},
		"gone":          {func() Event { e := withType(base, EventResourceResolved); e.Cause = CauseGone; return e }(), []string{"is gone"}},
		"load":          {Event{Type: EventResourceWarning, Resource: ResourceLoad, Value: 1.62, Threshold: 1.5, Time: at}, []string{"CPU load is at 1.62 times the number of cores", "answer slowly"}},
		"inodes":        {Event{Type: EventResourceCritical, Resource: ResourceInodes, Mount: "/", Value: 97, Threshold: 95, Time: at}, []string{"Inodes on /", "inode"}},
		"memory":        {Event{Type: EventResourceWarning, Resource: ResourceMemory, Value: 91, Threshold: 90, Time: at}, []string{"Memory with swap is at 91.0%", "out-of-memory"}},
		"forecast":      {Event{Type: EventResourceWarning, Resource: ResourceForecast, Mount: "/srv", Value: 3.2, Threshold: 7, Time: at}, []string{"forecast to fill up", "full in 3 days", "less than the 7 days"}},
		"forecast over": {Event{Type: EventResourceResolved, Resource: ResourceForecast, Mount: "/srv", Value: 20, Threshold: 7, Time: at}, []string{"not forecast to fill up any more"}},
	} {
		m := Message(c.ev)
		all := m.Subject + "\n" + m.Text
		for _, w := range c.want {
			if !strings.Contains(all, w) {
				t.Errorf("%s: %q is missing in %q", name, w, all)
			}
		}
		if m.Event != c.ev.Type || !strings.Contains(string(m.JSON), `"resource":"`+c.ev.Resource+`"`) || !strings.Contains(string(m.JSON), `"value":`) {
			t.Errorf("%s: %s %s", name, m.Event, m.JSON)
		}
	}
}

func withType(e Event, typ string) Event { e.Type = typ; return e }
