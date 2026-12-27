package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// demoFindings is demoAnomalies with an open suspicion, open findings of every kind with numbers that are used by
// several lists, and a comparison of the program files that is too old.
func demoFindings(t *testing.T) *fakeAnomalies {
	t.Helper()
	h := demoAnomalies(t)
	h.res.Suspicions = []control.HostSuspicion{{ID: 1, Time: at(30, 9, 30), User: "deploy", Address: "203.0.113.9", Failures: 14, BannedBy: "fail2ban"}}
	h.res.Findings = []control.HostTraceFinding{
		{ID: 1, Time: at(30, 9, 40), Kind: "unit", Path: "/etc/systemd/system/demo-helper.service", User: "root"},
		{ID: 2, Time: at(29, 11, 0), Kind: "cron", Path: "/etc/cron.d/demo", User: "ben", Gone: true},
		{ID: 3, Time: at(29, 10, 0), Kind: "root-account", Path: "/etc/passwd", User: "demo0"},
		{ID: 4, Time: at(29, 9, 0), Kind: "preload", Path: "/etc/ld.so.preload", User: "root", Target: "/usr/local/lib/demo.so"},
	}
	h.res.Programs = []control.HostProgramFinding{{ID: 2, Time: at(30, 3, 0), Path: "/usr/bin/demo", Package: "demo-tools"}}
	h.res.ProgramCheck = &control.HostProgramCheck{Started: at(27, 3, 0), Finished: at(27, 3, 10), Outcome: "incomplete", Reason: "unread",
		Compared: 1234, AgeSeconds: 84 * 3600, Stale: true}
	return h
}

func TestAnomaliesPageListsSuspicionsThenFindingsThenHistory(t *testing.T) {
	m, _ := anomaliesModel(t, i18n.English, 1000, demoFindings(t))
	screen := flat(m.render())
	last := -1
	for _, w := range []string{"BREAK-IN SUSPECTED", "new service or timer", "program changed", "new cron job", "new account with root rights", "new preloaded library", "many failed logins"} {
		i := strings.Index(screen, w)
		if i < 0 || i < last {
			t.Fatalf("%q is missing or out of order:\n%s", w, m.render())
		}
		last = i
	}
	if len(m.sec.an.byID) != 1+4+1+4 {
		t.Fatalf("rows %d: IDs of the lists must not fall together", len(m.sec.an.byID))
	}
	for _, w := range []string{"14 failed logins before, banned by fail2ban)", "84 hours ago", "some programs could not be read"} {
		if !strings.Contains(screen, w) {
			t.Errorf("the page lacks %q:\n%s", w, m.render())
		}
	}
}

func TestAnomaliesClearSuspicionPassesTheReasonAfterTheSeparator(t *testing.T) {
	for _, reason := range []string{"-h", "--output x", `it's "me"; $(id) & ü`} {
		h := demoFindings(t)
		m, f := anomaliesModel(t, i18n.English, 1000, h)
		f.report = `{"cleared":1}`
		send(m, "down", "x")
		if m.set.form == nil {
			t.Fatalf("no form:\n%s", m.render())
		}
		send(m, "ctrl+s")
		if m.modal != nil || !strings.Contains(flat(m.render()), "Give a reason.") {
			t.Fatalf("an empty reason was accepted:\n%s", m.render())
		}
		send(m, typed(reason)...)
		send(m, "ctrl+s")
		if m.modal == nil || len(f.reqs) != 0 {
			t.Fatalf("no question:\n%s", m.render())
		}
		send(m, "y")
		want := []string{"host", "security", "clear", "--output", "json", "--", "1", reason}
		if !slices.ContainsFunc(f.reqs, func(r HostRequest) bool { return slices.Equal(r.Args, want) }) {
			t.Fatalf("requests %v, want one with %q", f.reqs, want)
		}
		if h.reads != 2 || !strings.Contains(flat(m.render()), "is cleared.") {
			t.Fatalf("reads %d:\n%s", h.reads, m.render())
		}
	}
}

func TestAnomaliesAcceptAndCheckRunTheirCommands(t *testing.T) {
	h := demoFindings(t)
	m, f := anomaliesModel(t, i18n.English, 1000, h)
	f.report = `{"accepted":2}`
	send(m, "down", "down", "down", "M") // the program file, whose number a finding has too
	if m.modal == nil || !strings.Contains(flat(m.render()), "$ sudo qhost host security accept 2 --output json") {
		t.Fatalf("no question:\n%s", m.render())
	}
	send(m, "y")
	f.report = `{"state":"waiting","note":"it was started already"}`
	send(m, "G")
	if m.modal == nil || !strings.Contains(flat(m.render()), "$ sudo qhost host security check --output json") {
		t.Fatalf("no question:\n%s", m.render())
	}
	send(m, "y")
	for _, want := range [][]string{{"host", "security", "accept", "2", "--output", "json"}, {"host", "security", "check", "--output", "json"}} {
		if !slices.ContainsFunc(f.reqs, func(r HostRequest) bool { return slices.Equal(r.Args, want) }) {
			t.Fatalf("requests %v, want one with %q", f.reqs, want)
		}
	}
	if !strings.Contains(flat(m.render()), "waits for its turn") {
		t.Fatalf("no answer for a waiting comparison:\n%s", m.render())
	}
}

func TestAnomaliesSayWhatTheComparisonLeftOut(t *testing.T) {
	for want, c := range map[string]*control.HostProgramCheck{
		"cannot be read":        {Unreadable: true},
		"were not compared yet": {},
		"failed: it took too":   {Outcome: "failed", Reason: "time-limit", Finished: at(30, 3, 0)},
		"complete, 7 programs":  {Outcome: "complete", Compared: 7, Finished: at(30, 3, 0)},
	} {
		h := demoFindings(t)
		h.res.ProgramCheck = c
		m, _ := anomaliesModel(t, i18n.English, 1000, h)
		if !strings.Contains(flat(m.render()), want) {
			t.Errorf("the page lacks %q:\n%s", want, m.render())
		}
	}
}

func TestOverviewShowsSuspicionsAndLeadsToThePage(t *testing.T) {
	m := overviewModel(t, i18n.English, wideWidth, overviewRows)
	withWatchRead(t, m)
	screen := flat(m.render())
	for _, w := range []string{"Break-in suspected", "deploy from 203.0.113.9", "Open findings"} {
		if !strings.Contains(screen, w) {
			t.Errorf("the overview lacks %q:\n%s", w, m.render())
		}
	}
	selectKey(t, m, "sec:suspicion:1")
	send(m, "enter")
	if m.area != areaSecurity || m.sec.page != secAnomalies {
		t.Fatalf("area %s, page %v", m.area, m.sec.page)
	}
}

func TestOverviewReadsTheSecurityWatch(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 40)
	h := demoFindings(t)
	m.hostProps = h
	send(m, "go:system", "go:overview")
	if h.reads == 0 || !strings.Contains(flat(m.render()), "Break-in suspected") {
		t.Fatalf("reads %d:\n%s", h.reads, m.render())
	}
}

func TestGoldenSecurityFindings(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m := newTestModel(t, lang, demoBackend(), dim[0], dim[1])
				m.euid = func() int { return 1000 }
				m.hostProps = demoFindings(t)
				send(m, "tab:security/anomalies", "down")
				screen := m.render()
				checkScreen(t, screen, dim[0], dim[1])
				checkGolden(t, "security.findings."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}

func TestGoldenOverviewSuspicion(t *testing.T) {
	goldenOverviewScreens(t, "overview.suspicion", func(m *Model) { withWatchRead(t, m) })
}

// withWatchRead lets the model read the invented findings.
func withWatchRead(t *testing.T, m *Model) {
	t.Helper()
	m.hostProps = demoFindings(t)
	drain(m, m.readAnomalies())
}
