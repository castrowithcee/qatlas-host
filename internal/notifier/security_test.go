package notifier

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestHostChannelOfFormat4GetsTheSecurityEventsOnUpdate(t *testing.T) {
	dir := t.TempDir()
	old := strings.Replace(oldAll, "]", `,"reboot-required","change-taken-back","oom-killed","service-failed","service-recovered"]`, 1)
	doc := strings.Replace(channelsDoc("4"), oldAll, old, 1)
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

func TestSecurityEventsAreForTheHostOnlyAndRootLoginsGoAtOnce(t *testing.T) {
	urgent := []string{EventLoginNewOrigin, EventLoginRoot, EventAdminAdded, EventSSHKeyAdded, EventBreakInSuspicion, EventRootAccessAdded, EventProgramChanged, EventSystemFilesChanged, EventBreakInReaction}
	for _, e := range format5Events {
		if slices.Contains(AllEvents, e) || !slices.Contains(HostEvents, e) {
			t.Errorf("%s: instance %v, host %v", e, slices.Contains(AllEvents, e), slices.Contains(HostEvents, e))
		}
		if got := !waits(Channel{Type: TypeSMTP}, e); got != slices.Contains(urgent, e) {
			t.Errorf("%s goes at once: %v", e, got)
		}
	}
}

func TestSecurityMessages(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, tc := range []struct {
		ev      Event
		subject string
		text    []string
		json    []string
	}{
		{Event{Type: EventLoginNewOrigin, User: "demo", Address: "192.0.2.7", Time: at}, "new address 192.0.2.7", []string{"demo", "192.0.2.7", "mark the address as known"}, []string{`"address":"192.0.2.7"`, `"user":"demo"`}},
		{Event{Type: EventLoginRoot, User: "root", Address: "192.0.2.7", Time: at}, "as root from 192.0.2.7", []string{"2026-01-02T03:04:05Z"}, []string{`"at":"2026-01-02T03:04:05Z"`}},
		{Event{Type: EventLoginFailures, Address: "192.0.2.7", Count: 12, Time: at}, "12 failed SSH logins from 192.0.2.7", []string{"12 SSH logins"}, []string{`"count":12`}},
		{Event{Type: EventAdminAdded, User: "demo", Time: at}, "new administrator demo", []string{"administrator group"}, []string{`"user":"demo"`}},
		{Event{Type: EventSSHKeyAdded, User: "demo", Detail: "SHA256:example", Time: at}, "new SSH key for demo", []string{"Fingerprint: SHA256:example"}, []string{`"detail":"SHA256:example"`}},
		{Event{Type: EventBreakInSuspicion, User: "demo", Address: "192.0.2.7", Detail: "12 failed logins in the 24 hours before", Count: 12, Time: at},
			"suspicion of a break-in from 192.0.2.7", []string{"after 12 failed logins in the 24 hours before", "2026-01-02T03:04:05Z"}, []string{`"user":"demo"`, `"count":12`}},
		{Event{Type: EventBreakInSuspicion, User: "demo", Address: "192.0.2.7", Detail: "12 failed logins in the 24 hours before", Proposals: 3, NoBlockingTool: true, Time: at},
			"suspicion of a break-in from 192.0.2.7", []string{"3 countermeasures are ready as proposals", "Overview > Proposals", "host apply --proposal", "software install fail2ban"}, []string{`"proposals":3`}},
		{Event{Type: EventBreakInSuspicion, User: "demo", Address: "192.0.2.7", Detail: "12 failed logins", Proposals: 3, Reacting: true, Time: at},
			"suspicion of a break-in from 192.0.2.7", []string{"Qatlas Host now ends this login and blocks the address by itself", "Everything else runs only when you approve"}, nil},
		{Event{Type: EventBreakInReaction, User: "demo", Address: "192.0.2.7", Time: at, Reaction: &ReactionInfo{Block: "done", Session: "done", Until: at.Add(time.Hour), BlockID: "20260102T030405.000000Z-000001"}},
			"automatic reaction to the login from 192.0.2.7", []string{"blocked the address 192.0.2.7 until 2026-01-02T04:04:05Z", "ended the session", "sudo qhost host undo 20260102T030405.000000Z-000001", "host security known 192.0.2.7"},
			[]string{`"until":"2026-01-02T04:04:05Z"`, `"block":"done"`, `"block_journal_id":"20260102T030405.000000Z-000001"`}},
		{Event{Type: EventBreakInReaction, User: "demo", Address: "192.0.2.7", Time: at, Reaction: &ReactionInfo{Block: "failed", Session: "done"}},
			"login from 192.0.2.7 failed in part", []string{"could not be blocked", "ended the session", "host security show"}, []string{`"block":"failed"`}},
		{Event{Type: EventBreakInReaction, User: "demo", Address: "192.0.2.7", Time: at, Reaction: &ReactionInfo{Block: "failed", Session: "failed"}},
			"login from 192.0.2.7 failed", []string{"may still be logged in"}, nil},
		{Event{Type: EventBreakInReaction, User: "demo", Address: "192.0.2.7", Time: at, Reaction: &ReactionInfo{Reason: "limit"}},
			"no automatic reaction to the login from 192.0.2.7", []string{"10 reactions in the last hour", "host security show"}, []string{`"reason":"limit"`}},
		{Event{Type: EventPortOpened, Detail: "tcp/8080", Time: at}, "new open port tcp/8080", []string{"listens on tcp/8080"}, []string{`"detail":"tcp/8080"`}},
	} {
		m := Message(tc.ev)
		if m.Event != tc.ev.Type || !strings.Contains(m.Subject, tc.subject) {
			t.Errorf("%s: subject %q", tc.ev.Type, m.Subject)
		}
		for _, want := range tc.text {
			if !strings.Contains(m.Text, want) {
				t.Errorf("%s: text %q lacks %q", tc.ev.Type, m.Text, want)
			}
		}
		for _, want := range tc.json {
			if !strings.Contains(string(m.JSON), want) {
				t.Errorf("%s: json %s lacks %q", tc.ev.Type, m.JSON, want)
			}
		}
	}
}

func TestASuspicionWithoutProposalsPromisesNone(t *testing.T) {
	m := Message(Event{Type: EventBreakInSuspicion, User: "demo", Address: "192.0.2.7", Detail: "12 failed logins in the 24 hours before"})
	if strings.Contains(m.Text, "roposal") || strings.Contains(m.Text, "fail2ban") || strings.Contains(string(m.JSON), "proposals") {
		t.Fatalf("text %q, json %s", m.Text, m.JSON)
	}
}
