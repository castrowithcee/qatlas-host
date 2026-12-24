package tui

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/host/hostlogs"
)

// The invented journal of the tests: a demo service that failed and a demo program that warned.
var (
	logsSince = time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	logsUntil = logsSince.Add(24 * time.Hour)
	logsDemo  = []hostlogs.Entry{
		{Time: logsSince.Add(23 * time.Hour), Priority: hostlogs.PriorityErr, Service: "demo-failing.service",
			Message: "demo-failing.service: Failed with result 'exit-code'."},
		{Time: logsSince.Add(22 * time.Hour), Priority: hostlogs.PriorityErr, Service: "demo-failing.service",
			Message: "demo-failing.service: Main process exited, code=exited, status=1/FAILURE"},
		{Time: logsSince.Add(2 * time.Hour), Priority: hostlogs.PriorityWarning, Service: "demo-tool",
			Message: "demo-tool: the cache is older than a day"},
	}
)

// logsSummaryJSON is what qhost logs --output json prints for the invented journal.
func logsSummaryJSON(t *testing.T) string {
	t.Helper()
	raw, err := json.Marshal(hostlogs.Summarize(hostlogs.Result{Entries: logsDemo}, logsSince, logsUntil))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// logsPageJSON is a page of qhost logs --full --output json with the entries of service, or all.
func logsPageJSON(t *testing.T, service string, page, pages int) string {
	t.Helper()
	p := hostlogs.Paginate(hostlogs.Filter{Service: service}.Apply(logsDemo), 1, logsPageSize)
	p.Page, p.Pages = page, pages
	raw, err := json.Marshal(logsFull{Page: p})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// logsModel shows Monitoring > Logs of an interface without root over a fake root hook that answers qhost logs.
func logsModel(t *testing.T, lang i18n.Lang) (*Model, *fakeRoot) {
	t.Helper()
	m, f := systemModel(t, lang, wideWidth, 40)
	sum := logsSummaryJSON(t)
	f.reports = func(argv []string) string {
		if !slices.Contains(argv, "--full") {
			return sum
		}
		service := ""
		for _, a := range argv {
			if v, ok := strings.CutPrefix(a, "--service="); ok {
				service = v
			}
		}
		return logsPageJSON(t, service, 1, 3)
	}
	send(m, "tab:monitoring/logs", "down")
	return m, f
}

// logsArgs are the arguments of every qhost logs the interface asked for.
func logsArgs(f *fakeRoot) [][]string {
	var out [][]string
	for _, r := range f.reqs {
		if len(r.Args) > 0 && r.Args[0] == "logs" {
			out = append(out, r.Args)
		}
	}
	return out
}

func TestLogsStandUnderMonitoringAndReadNothingUnasked(t *testing.T) {
	m, f := logsModel(t, i18n.English)
	if m.tabArea() != areaMonitoring || m.page() != "monitoring/logs" {
		t.Fatalf("the page stands under %s as %s", m.tabArea(), m.page())
	}
	screen := flat(m.render())
	if len(f.reqs) != 0 || !strings.Contains(screen, "sudo qhost logs") || !strings.Contains(screen, "after 5 min") {
		t.Fatalf("the page read %v or does not show the way to read it:\n%s", f.reqs, screen)
	}
	if strings.Contains(screen, "demo-failing") {
		t.Fatalf("the page shows the journal before it was read:\n%s", screen)
	}
}

func TestLogsSummaryGroupsAndExplains(t *testing.T) {
	m, f := logsModel(t, i18n.English)
	send(m, "R")
	if got := logsArgs(f); len(got) != 1 || !slices.Equal(got[0], []string{"logs", "--output", "json"}) {
		t.Fatalf("read with %v, want one qhost logs --output json", got)
	}
	screen := flat(m.render())
	for _, want := range []string{"Errors: 2, warnings: 1", "demo-failing.service", "demo-tool", "A service failed",
		"systemd started or ran a service", "Read with: sudo qhost logs --output json"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the summary lacks %q:\n%s", want, screen)
		}
	}
}

func TestLogsSummaryExplainsInGerman(t *testing.T) {
	m, _ := logsModel(t, i18n.German)
	send(m, "R")
	screen := flat(m.render())
	for _, want := range []string{"Überwachung", "Ein Dienst ist fehlgeschlagen", "systemd hat einen Dienst gestartet"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the summary lacks %q:\n%s", want, screen)
		}
	}
}

// qhost logs leaves out the fields of a period without errors: missing means empty.
func TestLogsSummaryWithoutGroups(t *testing.T) {
	m, f := logsModel(t, i18n.English)
	f.reports = func([]string) string { return `{"since":"2026-03-01T10:00:00Z","until":"2026-03-02T10:00:00Z"}` }
	send(m, "R")
	if screen := flat(m.render()); !strings.Contains(screen, "Errors: 0, warnings: 0") || !strings.Contains(screen, "No errors or warnings") {
		t.Fatalf("the empty summary is not shown:\n%s", screen)
	}
}

func TestLogsEnterShowsTheEntriesOfTheService(t *testing.T) {
	m, f := logsModel(t, i18n.English)
	send(m, "R", "enter")
	got := logsArgs(f)
	want := []string{"logs", "--full", "--service=demo-failing.service", "--page=1", "--page-size=100", "--output", "json"}
	if len(got) != 2 || !slices.Equal(got[1], want) {
		t.Fatalf("read with %v, want %v last", got, want)
	}
	screen := flat(m.render())
	if !strings.Contains(screen, "Main process exited") || strings.Contains(screen, "demo-tool") {
		t.Fatalf("the full view does not show only the entries of the service:\n%s", screen)
	}
	if !strings.Contains(screen, "Page 1 of 3") || !strings.Contains(screen, "Service: demo-failing.service") {
		t.Fatalf("the full view does not name its page and filter:\n%s", screen)
	}
	send(m, "N")
	if last := logsArgs(f)[len(logsArgs(f))-1]; !slices.Contains(last, "--page=2") {
		t.Fatalf("N read %v, want page 2", last)
	}
	send(m, "esc")
	if m.sys.logs.showFull || !strings.Contains(flat(m.render()), "grouped by service") {
		t.Fatalf("esc does not lead back to the summary:\n%s", m.render())
	}
}

func TestLogsFilterFormReadsWithTheFilter(t *testing.T) {
	m, f := logsModel(t, i18n.English)
	send(m, "R", "f")
	if !m.formShown() || m.set.form.kind != formLogsFilter {
		t.Fatalf("f opens no filter form:\n%s", m.render())
	}
	// Service, severity (warnings and errors), since with a value qhost does not take.
	send(m, seq(typed("ssh"), keys("down", "right", "right", "down"), typed("yesterday"), keys("f2"))...)
	if len(logsArgs(f)) != 1 || !strings.Contains(flat(m.render()), `"yesterday" is neither a duration`) {
		t.Fatalf("the form took a period qhost refuses:\n%s", m.render())
	}
	send(m, seq(keys("backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace"),
		typed("2h"), keys("down", "down"), typed("refused"), keys("f2"))...)
	got := logsArgs(f)
	want := []string{"logs", "--full", "--since=2h", "--service=ssh", "--level=warning", "--text=refused", "--page=1", "--page-size=100", "--output", "json"}
	if len(got) != 2 || !slices.Equal(got[1], want) {
		t.Fatalf("read with %v, want %v last", got, want)
	}
}

func TestLogsDropWhatWasReadWhenSudoForgets(t *testing.T) {
	m, _ := logsModel(t, i18n.English)
	forgot := 0
	m.sudo.Forget = func() error { forgot++; return nil }
	send(m, "R")
	if !strings.Contains(flat(m.render()), "demo-failing.service") {
		t.Fatalf("not read:\n%s", m.render())
	}
	now := m.now().Add(time.Hour)
	m.now = func() time.Time { return now }
	drain(m, sudoIdleMsg{}.step(m))
	screen := flat(m.render())
	if forgot != 1 || strings.Contains(screen, "demo-failing.service") || !strings.Contains(screen, "sudo qhost logs") {
		t.Fatalf("the page still shows the journal after sudo forgot (%d):\n%s", forgot, screen)
	}
}

func TestLogsAsRootReadOnTheirOwn(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	m.euid = func() int { return 0 }
	f.root, f.report = true, logsSummaryJSON(t)
	send(m, "tab:monitoring/logs")
	if got := logsArgs(f); len(got) != 1 || !strings.Contains(flat(m.render()), "Read with: qhost logs --output json") {
		t.Fatalf("read with %v:\n%s", got, m.render())
	}
}

func TestMonitoringAsStartAreaOpensUsage(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	m.startArea(areaMonitoring)
	if m.area != areaSystem || m.page() != "monitoring/usage" {
		t.Fatalf("the start in Monitoring shows %s as %s", m.area, m.page())
	}
}
