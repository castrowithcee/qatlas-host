package notifier

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	kitnotify "github.com/castrowithcee/qatlas-kit/notify"
)

func TestHostChannelOfFormat7GetsTheSecurityAlertsAndReportWeekly(t *testing.T) {
	dir := t.TempDir()
	prior := strings.Replace(oldAll, "]", `,"reboot-required","change-taken-back","oom-killed","service-failed","service-recovered",`+
		`"login-new-origin","login-root","login-failures","admin-added","ssh-key-added","port-opened","backup-failed","backup-done","resource-warning","resource-critical","resource-resolved"]`, 1)
	doc := strings.Replace(channelsDoc("7"), oldAll, prior, 1)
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
	list, err := s.List()
	if err != nil || len(list) != 2 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	for _, c := range list {
		if c.Report != ReportWeekly {
			t.Errorf("%s report = %q", c.Name, c.Report)
		}
	}
}

func TestOlderFormatsLoadWithTheReportSettingWeekly(t *testing.T) {
	for _, schema := range []string{"1", "2", "3", "4", "5", "6"} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, HostSettingsFile), []byte(channelsDoc(schema)), 0o600); err != nil {
			t.Fatal(err)
		}
		s, err := OpenHostSettings(dir)
		if err != nil {
			t.Fatal(err)
		}
		c, err := s.Get("some")
		if err != nil || c.Report != ReportWeekly {
			t.Fatalf("format %s: %+v, %v", schema, c, err)
		}
	}
}

func TestReportSettingIsValidatedForTheChannelsOfTheHostOnly(t *testing.T) {
	base := Channel{Name: "ops", Type: TypeTelegram, ChatID: "-1001"}
	got, err := ValidateHost(base, nil)
	if err != nil || got.Report != ReportWeekly {
		t.Fatalf("default: %+v, %v", got, err)
	}
	for _, r := range []string{ReportOff, ReportDaily, ReportWeekly} {
		c := base
		c.Report = r
		if got, err := ValidateHost(c, nil); err != nil || got.Report != r {
			t.Errorf("%s: %+v, %v", r, got, err)
		}
	}
	c := base
	c.Report = "hourly"
	if _, err := ValidateHost(c, nil); err == nil {
		t.Error("an unknown report setting was accepted")
	}
	c.Report = ReportDaily
	if _, err := Validate(c, nil); err == nil {
		t.Error("a channel of an instance took the report setting")
	}
	if got, err := Validate(base, nil); err != nil || got.Report != "" {
		t.Errorf("instance without report: %+v, %v", got, err)
	}
}

func TestSecurityEventsAreSelectableForTheHostOnlyAndTheReportIsNot(t *testing.T) {
	for _, e := range []string{EventSecurityAlert, EventSecurityFinding} {
		if slices.Contains(AllEvents, e) || !slices.Contains(HostEvents, e) {
			t.Errorf("%s is not an event of the host only", e)
		}
	}
	if slices.Contains(HostEvents, EventSecurityReport) {
		t.Error("the report is selectable")
	}
	if slices.Contains(urgentEvents, EventSecurityFinding) || !slices.Contains(urgentEvents, EventSecurityAlert) {
		t.Error("only the alert goes at once")
	}
}

var reportAt = time.Date(2026, 3, 9, 6, 0, 0, 0, time.UTC)

func demoReport() *SecurityReport {
	return &SecurityReport{
		Period: ReportWeekly, From: reportAt.AddDate(0, 0, -7), To: reportAt, Score: 72, History: []int{60, 66, 72},
		Open:        SecurityOpen{Critical: 1, Important: 2, Note: 3},
		WithoutRoot: true,
		New:         []SecurityFinding{{ID: "ssh-root-login", Subject: "SSH allows root login", Urgency: "critical", Why: "demo"}},
		Fixed:       []SecurityFinding{{ID: "ufw-off", Subject: "Firewall is off", Urgency: "important"}},
		Anomalies:   []SecurityCount{{Kind: EventLoginFailures, Count: 3}, {Kind: EventPortOpened, Count: 1}},
		Recent:      []SecurityAnomaly{{Time: reportAt, Kind: EventLoginFailures, Address: "192.0.2.7"}},
		Bans:        []SecurityBans{{Tool: "fail2ban", Begun: 9, Count: 2, Jails: []SecurityBanGroup{{Name: "sshd", Count: 2}}, Origins: []SecurityBanGroup{{Name: "192.0.2.0/24", Count: 1}, {Name: "198.51.100.0/24", Count: 1}}, Addresses: []string{"192.0.2.7", "198.51.100.4"}}, {Tool: "crowdsec", State: BanNotRunning}},
		Updates:     &SecurityUpdates{Pending: 5, Security: 2, RebootRequired: true},
		Notes:       []string{"the firewall could not be read"},
	}
}

func TestReportMessageSaysWhatTheReportHolds(t *testing.T) {
	m := Message(Event{Type: EventSecurityReport, Report: demoReport()})
	if m.Event != EventSecurityReport || !strings.Contains(m.Subject, "weekly security report, score 72 of 100") {
		t.Fatalf("subject = %q", m.Subject)
	}
	for _, want := range []string{"last 7 days", "60, 66, 72", "1 critical, 2 important, 3 notes", "[critical] SSH allows root login",
		"Findings fixed", "3x failed logins", "192.0.2.7", "fail2ban: 9 bans began in this period, 2 blocked now", "Bans in this period per jail: sshd 2", "Most frequent origins in this period (networks): 192.0.2.0/24 1, 198.51.100.0/24 1", "crowdsec: 0 bans began in this period, 0 blocked now (the tool is not running)",
		"Updates waiting: 5, of which 2", "needs a restart", "checks that need root were not made", "firewall could not be read", "qhost security assess"} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("text lacks %q:\n%s", want, m.Text)
		}
	}
	for _, want := range []string{`"period":"weekly"`, `"score":72`, `"history":[60,66,72]`, `"tool":"fail2ban"`, `"reboot_required":true`} {
		if !strings.Contains(string(m.JSON), want) {
			t.Errorf("json lacks %q: %s", want, m.JSON)
		}
	}
}

func TestReportListsAreCutAndTheTextFitsTheLimit(t *testing.T) {
	r := demoReport()
	r.New, r.Recent, r.Bans[0].Addresses = nil, nil, nil
	for i := range 60 {
		r.New = append(r.New, SecurityFinding{Subject: strings.Repeat("x", 100) + string(rune('a'+i%26)), Urgency: "note"})
		r.Fixed = append(r.Fixed, SecurityFinding{Subject: strings.Repeat("y", 100), Urgency: "note"})
		r.Recent = append(r.Recent, SecurityAnomaly{Time: reportAt, Kind: EventPortOpened, Detail: strings.Repeat("z", 100)})
		r.Bans[0].Addresses = append(r.Bans[0].Addresses, "192.0.2.1")
	}
	r.Bans[0].Count = 60
	m := Message(Event{Type: EventSecurityReport, Report: r})
	if n := textUnits(m); n > kitnotify.MaxText-textMargin {
		t.Fatalf("text has %d units", n)
	}
	if !strings.Contains(m.Text, "more") || strings.Count(m.Text, "- [note]") > 2*maxReportList {
		t.Fatalf("lists not cut:\n%s", m.Text)
	}
	if n := strings.Count(string(m.JSON), `"subject"`); n > 2*maxReportList {
		t.Fatalf("the JSON lists %d findings", n)
	}
	if !strings.Contains(string(m.JSON), `"new_more":40`) {
		t.Fatalf("json: %s", m.JSON)
	}
}

func TestReportHTMLEscapesForeignTextAndKeepsTheNotes(t *testing.T) {
	r := demoReport()
	r.Notes = []string{`<script>alert("x")</script>`}
	m := Message(Event{Type: EventSecurityReport, Report: r})
	h := reportHTML(m, Event{Type: EventSecurityReport, Report: r}, htmlLook{})
	if h == "" || strings.Contains(h, "<script>") || !strings.Contains(h, "&lt;script&gt;") {
		t.Fatalf("html:\n%s", h)
	}
	for _, want := range []string{"<h2", "<li", "Updates waiting: 5", "checks that need root were not made", "crowdsec: 0"} {
		if !strings.Contains(h, want) {
			t.Errorf("html lacks %q", want)
		}
	}
	if strings.Contains(h, "<table") {
		t.Error("a report has no table")
	}
}

func TestFindingMessagesNameTheFindingWhyItCountsAndWhatToDo(t *testing.T) {
	f := &SecurityFinding{ID: "ssh-root-login", Subject: "SSH allows root login", Urgency: "critical", Why: "Anyone who guesses the password owns the host."}
	for _, typ := range []string{EventSecurityAlert, EventSecurityFinding} {
		m := Message(Event{Type: typ, Issue: f, Time: reportAt})
		for _, want := range []string{"SSH allows root login", "Why it matters: Anyone who guesses", "qhost security assess", "Security page", "Finding: ssh-root-login"} {
			if !strings.Contains(m.Text, want) {
				t.Errorf("%s: text lacks %q:\n%s", typ, want, m.Text)
			}
		}
		if !strings.Contains(string(m.JSON), `"issue":{"id":"ssh-root-login"`) {
			t.Errorf("%s: json %s", typ, m.JSON)
		}
	}
	if m := Message(Event{Type: EventSecurityAlert, Issue: f}); !strings.Contains(m.Subject, "critical security finding") {
		t.Errorf("subject = %q", m.Subject)
	}
}

func TestReportTextWithTheLongestHostLineStaysWithinTheLimit(t *testing.T) {
	// The length of the findings moves the cut of the lists across the limit, so some length lands where only the
	// host line makes the text too long.
	for size := 20; size <= 200; size += 3 {
		r := demoReport()
		r.New, r.Recent = nil, nil
		for i := range 60 {
			r.New = append(r.New, SecurityFinding{Subject: strings.Repeat("x", size) + string(rune('a'+i%26)), Urgency: "note"})
			r.Fixed = append(r.Fixed, SecurityFinding{Subject: strings.Repeat("y", size), Urgency: "note"})
		}
		ev := Event{Type: EventSecurityReport, Report: r, DisplayName: strings.Repeat("N", 64), HostName: strings.Repeat("h", 63) + ".example.net"}
		m := WithHostLine(Message(ev), ev)
		if !strings.HasPrefix(m.Text, "Host: "+ev.DisplayName+" ("+ev.HostName+")\n") {
			t.Fatalf("text starts %q", m.Text[:80])
		}
		if n := textUnits(m); n > kitnotify.MaxText-textMargin {
			t.Fatalf("size %d: text has %d units", size, n)
		}
	}
}
