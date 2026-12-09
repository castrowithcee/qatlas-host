package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostlogs"
)

// journalLine is one line of journalctl --output=json.
func journalLine(at time.Time, prio int, unit, msg string) string {
	return fmt.Sprintf(`{"__REALTIME_TIMESTAMP":"%d","PRIORITY":"%d","_SYSTEMD_UNIT":"%s","MESSAGE":%q}`, at.UnixMicro(), prio, unit, msg)
}

// fakeJournal makes the command run as euid and read the given lines; it returns the arguments of every reading.
func fakeJournal(t *testing.T, euid int, lines ...string) *[][]string {
	t.Helper()
	oldEuid, oldReader := logsEuid, logsReader
	t.Cleanup(func() { logsEuid, logsReader = oldEuid, oldReader })
	var calls [][]string
	logsEuid = func() int { return euid }
	logsReader = hostlogs.Reader{Exec: func(_ context.Context, argv []string) ([]byte, []byte, error) {
		calls = append(calls, argv)
		return []byte(strings.Join(lines, "\n")), nil, nil
	}}
	return &calls
}

func testJournal() []string {
	now := time.Now()
	return []string{
		journalLine(now.Add(-1*time.Minute), 3, "demo.service", "Failed with result 'exit-code'."),
		journalLine(now.Add(-2*time.Minute), 4, "demo.service", "slow start"),
		journalLine(now.Add(-3*time.Minute), 3, "kernel", "Out of memory: Killed process 42 (demo)"),
		journalLine(now.Add(-4*time.Minute), 6, "other.service", "started"),
	}
}

func TestLogsSummaryGroupsAndExplains(t *testing.T) {
	calls := fakeJournal(t, 0, testJournal()...)
	code, stdout, stderr := run(t, "logs")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	for _, want := range []string{"Errors: 2, warnings: 1", "demo.service", "kernel", "The memory ran out", "What it means:"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, "other.service") {
		t.Errorf("an info entry is in the summary:\n%s", stdout)
	}
	if argv := strings.Join((*calls)[0], " "); !strings.Contains(argv, "--priority=4") {
		t.Errorf("the summary reads without the limit on the severity: %s", argv)
	}
}

func TestLogsSummaryJSONIsTheTypesOfThePackage(t *testing.T) {
	fakeJournal(t, 0, testJournal()...)
	code, stdout, stderr := run(t, "logs", "--output", "json")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	var s hostlogs.Summary
	if err := json.Unmarshal([]byte(stdout), &s); err != nil {
		t.Fatalf("%v: %s", err, stdout)
	}
	if s.Errors != 2 || s.Warnings != 1 || len(s.Groups) != 2 || s.Groups[0].Service != "demo.service" {
		t.Errorf("summary = %+v", s)
	}
	if len(s.Groups[1].Explanations) == 0 || s.Groups[1].Explanations[0].Title.DE == "" {
		t.Errorf("explanations = %+v", s.Groups[1])
	}
}

func TestLogsFullFiltersByServiceAndPages(t *testing.T) {
	calls := fakeJournal(t, 0, testJournal()...)
	code, stdout, stderr := run(t, "logs", "--full", "--service", "demo", "--output", "json", "--page-size", "1", "--page", "2", "--level", "warning")
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
	var p hostlogs.Page
	if err := json.Unmarshal([]byte(stdout), &p); err != nil {
		t.Fatalf("%v: %s", err, stdout)
	}
	if p.Total != 2 || p.Pages != 2 || p.Page != 2 || len(p.Entries) != 1 || p.Entries[0].Message != "slow start" {
		t.Errorf("page = %+v", p)
	}
	if argv := strings.Join((*calls)[0], " "); !strings.Contains(argv, "--priority=4") {
		t.Errorf("the chosen severity is not read: %s", argv)
	}
	_, stdout, _ = run(t, "logs", "--full", "--text", "memory")
	if !strings.Contains(stdout, "Out of memory") || strings.Contains(stdout, "slow start") || !strings.Contains(stdout, "Page 1 of 1, 1 entries match.") {
		t.Errorf("text filter:\n%s", stdout)
	}
}

func TestLogsNeedsRootAndReadsNothingWithout(t *testing.T) {
	calls := fakeJournal(t, 1000, testJournal()...)
	for _, args := range [][]string{{"logs"}, {"logs", "--full"}} {
		code, _, stderr := run(t, args...)
		if code == 0 || !strings.Contains(stderr, "needs root") || !strings.Contains(stderr, "sudo") {
			t.Errorf("%v: code %d, stderr %q", args, code, stderr)
		}
	}
	if len(*calls) != 0 {
		t.Errorf("the journal was read without root: %v", *calls)
	}
}

func TestLogsRejectsBadFlags(t *testing.T) {
	fakeJournal(t, 0, testJournal()...)
	for _, args := range [][]string{
		{"logs", "--service", "demo"}, {"logs", "--full", "--level", "loud"}, {"logs", "--full", "--page", "0"},
		{"logs", "--full", "--page-size", "1001"}, {"logs", "--since", "yesterday"}, {"logs", "--since", "1h", "--until", "2h"},
	} {
		if code, _, stderr := run(t, args...); code != 2 {
			t.Errorf("%v: code %d, stderr %q", args, code, stderr)
		}
	}
}
