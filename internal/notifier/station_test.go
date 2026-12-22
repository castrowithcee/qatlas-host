package notifier

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestHostChannelOfFormat13GetsStationActionOnUpdate(t *testing.T) {
	old := slices.DeleteFunc(slices.Clone(HostEvents), func(e string) bool { return e == EventStationAction || e == EventProposalSubmitted })
	s := openHostFile(t, `{"schema":13,"channels":[{"name":"all","type":"telegram","chat_id":"-1001","events":`+everyEvent(old)+`,"report":"weekly"},`+
		`{"name":"some","type":"telegram","chat_id":"-1002","events":["failed","ready"],"report":"off"}]}`)
	if got := eventsOf(t, s, "all"); !slices.Contains(got, EventStationAction) || slices.Contains(got, EventProposalSubmitted) {
		t.Errorf("all = %v", got)
	}
	if got := eventsOf(t, s, "some"); !slices.Equal(got, []string{"failed", "ready"}) {
		t.Errorf("some = %v", got)
	}
	if slices.Contains(AllEvents, EventStationAction) {
		t.Error("a deploy service offers the event of the host")
	}
}

func TestStationActionMessageNamesStationActionAndOutcome(t *testing.T) {
	ev := Event{Type: EventStationAction, Station: "desk", Action: "service.restart", Unit: "demo-web.service", JournalID: "20300102T030405.000000Z-abcdef",
		Time: time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)}
	for cause, want := range map[string]string{"": " done", CauseActionFailed: " failed", CauseActionUnclear: " unclear"} {
		ev.Cause = cause
		m := Message(ev)
		if m.Subject != "Control station desk: service.restart demo-web.service"+want || !strings.Contains(m.Text, ev.JournalID) {
			t.Errorf("%q: %q\n%s", cause, m.Subject, m.Text)
		}
		for _, part := range []string{`"station":"desk"`, `"action":"service.restart"`, `"unit":"demo-web.service"`, `"at":"2030-01-02T03:04:05Z"`} {
			if !strings.Contains(string(m.JSON), part) {
				t.Errorf("%q: JSON %s has no %s", cause, m.JSON, part)
			}
		}
		if got := stateOf(ev); got != "service.restart by control station desk:"+want {
			t.Errorf("state %q", got)
		}
	}
}
