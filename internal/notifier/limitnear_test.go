package notifier

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSettingsInFormat5GiveContainerFailedChannelsResourceLimitNear(t *testing.T) {
	dir := t.TempDir()
	doc := `{"schema":5,"channels":[` +
		`{"name":"alerts","type":"webhook","events":["failed","container-failed"]},` +
		`{"name":"quiet","type":"webhook","events":["failed"]}]}`
	if err := os.WriteFile(filepath.Join(dir, settingsFile), []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := OpenSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := eventsOf(t, s, "alerts"); !slices.Equal(got, []string{"failed", "container-failed", "stopped-outside", "stacks-held", "resource-limit-near", "recurring-failure"}) {
		t.Fatalf("alerts = %v", got)
	}
	if got := eventsOf(t, s, "quiet"); !slices.Equal(got, []string{"failed"}) {
		t.Fatalf("quiet = %v", got)
	}
}

func TestHostChannelOfFormat9GetsResourceLimitNearOnUpdate(t *testing.T) {
	dir := t.TempDir()
	// What a channel with every event of the release before had: the instance events without the new one, then the host ones.
	prior := strings.Replace(oldAll, "]", `,"reboot-required","change-taken-back","oom-killed","service-failed","service-recovered",`+
		`"login-new-origin","login-root","login-failures","admin-added","ssh-key-added","port-opened","backup-failed","backup-done",`+
		`"resource-warning","resource-critical","resource-resolved","security-alert","security-finding","backup-check-failed"]`, 1)
	doc := strings.Replace(channelsDoc("9"), oldAll, prior, 1)
	if err := os.WriteFile(filepath.Join(dir, HostSettingsFile), []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := OpenHostSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := eventsOf(t, s, "all"); !slices.Equal(got, defaultEvents(HostEvents)) || !slices.Contains(got, EventResourceLimitNear) {
		t.Fatalf("all = %v", got)
	}
	if got := eventsOf(t, s, "some"); !slices.Equal(got, []string{"failed", "ready"}) {
		t.Fatalf("some = %v", got)
	}
}

// A channel of the first format that had all the events then gets every event added since, the new one included;
// the events the instances had before it are not mistaken for the ones it lacks.
func TestHostChannelOfFormat1GetsEveryLaterEventIncludingResourceLimitNear(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, HostSettingsFile), []byte(channelsDoc("1")), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := OpenHostSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := eventsOf(t, s, "all"); !slices.Equal(got, defaultEvents(HostEvents)) {
		t.Fatalf("all = %v", got)
	}
}

func TestResourceLimitNearIsCollectedAndMessagesWhatToDo(t *testing.T) {
	if slices.Contains(urgentEvents, EventResourceLimitNear) || !slices.Contains(AllEvents, EventResourceLimitNear) || !slices.Contains(HostEvents, EventResourceLimitNear) {
		t.Fatal("resource-limit-near is not a collected event of the instances and the host")
	}
	if !waits(Channel{Type: TypeSMTP}, EventResourceLimitNear) {
		t.Fatal("an e-mail channel does not collect it")
	}
	at := time.Date(2030, 3, 4, 12, 0, 0, 0, time.UTC)
	ev := Event{Type: EventResourceLimitNear, Stack: "shop", Container: "shop-web-1", Resource: "memory", Time: at,
		Limit: &LimitInfo{Peak: 900 << 20, Limit: 1000 << 20, Percent: 90, Suggested: 2048 << 20, Compose: "mem_limit: 2g", Last: "2030-03-04 11:59"}}
	m := Message(ev)
	if m.Subject != "Stack shop: container shop-web-1 is near its memory limit" ||
		!strings.Contains(m.Text, "used up to 900 MiB, 90% of its memory limit of 1000 MiB") ||
		!strings.Contains(m.Text, "Suggestion: set mem_limit: 2g in the compose file, which is 2 GiB.") ||
		!strings.Contains(string(m.JSON), `"container":"shop-web-1"`) || !strings.Contains(string(m.JSON), `"compose":"mem_limit: 2g"`) {
		t.Fatalf("%q\n%s\n%s", m.Subject, m.Text, m.JSON)
	}
	ev.Limit.Refused, ev.Limit.Preliminary = 3, true
	if m := Message(ev); !strings.Contains(m.Text, "refused 3 new processes") || !strings.Contains(m.Text, "first estimate") {
		t.Fatalf("%s", m.Text)
	}
	if got := stateOf(ev); got != "near its memory limit" {
		t.Fatalf("state = %q", got)
	}
	if s := subjectOf(ev); s.Area != "container" || s.Name != "shop-web-1 of stack shop" {
		t.Fatalf("subject = %+v", s)
	}
}
