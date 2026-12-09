package hostlogs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)

func jline(offset time.Duration, prio, unit, ident, msg string) string {
	b, _ := json.Marshal(map[string]string{
		"__REALTIME_TIMESTAMP": itoa(t0.Add(offset).UnixMicro()), "PRIORITY": prio,
		"_SYSTEMD_UNIT": unit, "SYSLOG_IDENTIFIER": ident, "MESSAGE": msg,
	})
	return string(b)
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

// fakeExec returns the lines as the output of journalctl and records the command line.
func fakeExec(got *[]string, lines ...string) Exec {
	return func(_ context.Context, argv []string) ([]byte, []byte, error) {
		*got = argv
		return []byte(strings.Join(lines, "\n") + "\n"), nil, nil
	}
}

func TestReadBuildsBoundedCommand(t *testing.T) {
	var argv []string
	q := Query{Since: t0, Until: t0.Add(time.Hour), Limit: 10, MaxPriority: PriorityWarning}
	if _, err := (Reader{Exec: fakeExec(&argv)}).Read(context.Background(), q); err != nil {
		t.Fatal(err)
	}
	want := []string{"journalctl", "--output=json", "--no-pager", "--reverse", "--lines=11",
		"--since=2026-03-01 10:00:00 UTC", "--until=2026-03-01 11:00:00 UTC", "--priority=4"}
	if !slices.Equal(argv, want) {
		t.Fatalf("argv = %q, want %q", argv, want)
	}
	if _, err := (Reader{Exec: fakeExec(&argv)}).Read(context.Background(), Query{}); err != nil || !slices.Contains(argv, "--lines=5001") {
		t.Fatalf("default limit: %q %v", argv, err)
	}
}

func TestReadParsesEntries(t *testing.T) {
	var argv []string
	byteMsg := `{"__REALTIME_TIMESTAMP":"1772359200000000","PRIORITY":"3","SYSLOG_IDENTIFIER":"demo-app","MESSAGE":[104,105,255]}`
	noPrio := `{"__REALTIME_TIMESTAMP":"1772359200000000","_SYSTEMD_UNIT":"demo.service"}`
	// The instance number of the template unit worker is formatted in, as systemd numbers instances.
	scope := fmt.Sprintf(`{"__REALTIME_TIMESTAMP":"1772359200000000","PRIORITY":"3","_SYSTEMD_UNIT":"init.scope","UNIT":"worker@%d.service","MESSAGE":"x"}`, 7)
	res, err := (Reader{Exec: fakeExec(&argv, jline(0, "4", "web.service", "web", "slow"), byteMsg, noPrio, scope)}).Read(context.Background(), Query{})
	if err != nil {
		t.Fatal(err)
	}
	e := res.Entries
	if len(e) != 4 || e[0].Service != "web.service" || e[0].Level() != "warning" || !e[0].Time.Equal(t0) {
		t.Fatalf("entries = %+v", e)
	}
	if e[1].Service != "demo-app" || e[1].Message != "hi�" {
		t.Errorf("byte message: %+v", e[1])
	}
	if e[2].Priority != PriorityInfo || e[2].Message != "" {
		t.Errorf("no priority: %+v", e[2])
	}
	if e[3].Service != "worker@.service" {
		t.Errorf("init.scope: %+v", e[3])
	}
}

func TestReadTruncatesAndFails(t *testing.T) {
	var argv []string
	lines := []string{jline(3, "3", "a.service", "a", "c"), jline(2, "3", "a.service", "a", "b"), jline(1, "3", "a.service", "a", "a")}
	res, err := (Reader{Exec: fakeExec(&argv, lines...)}).Read(context.Background(), Query{Limit: 2})
	if err != nil || !res.Truncated || len(res.Entries) != 2 {
		t.Fatalf("truncate: %+v %v", res, err)
	}
	fail := func(context.Context, []string) ([]byte, []byte, error) {
		return nil, []byte("no access\n"), errors.New("exit status 1")
	}
	if _, err := (Reader{Exec: fail}).Read(context.Background(), Query{}); err == nil || !strings.Contains(err.Error(), "no access") {
		t.Errorf("exec error: %v", err)
	}
	if _, err := (Reader{Exec: fakeExec(&argv, "not json")}).Read(context.Background(), Query{}); err == nil {
		t.Error("bad line: want error")
	}
	for _, q := range []Query{{Limit: -1}, {MaxPriority: 8}} {
		if _, err := (Reader{Exec: fakeExec(&argv)}).Read(context.Background(), q); err == nil {
			t.Errorf("%+v: want error", q)
		}
	}
}

func entries() []Entry {
	return []Entry{
		{t0.Add(5 * time.Minute), PriorityWarning, "web.service", "upstream slow"},
		{t0.Add(4 * time.Minute), PriorityErr, "db.service", "write failed: No space left on device"},
		{t0.Add(3 * time.Minute), PriorityInfo, "web.service", "started"},
		{t0.Add(2 * time.Minute), PriorityCrit, "db.service", "disk full again"},
		{t0.Add(1 * time.Minute), PriorityErr, "kernel", "Out of memory: Killed process 4242 (demo-app) total-vm:1kB"},
		{t0, PriorityErr, "db.service", "Failed with result 'exit-code'."},
	}
}

func TestSummarize(t *testing.T) {
	s := Summarize(Result{Entries: entries(), Truncated: true}, t0, t0.Add(time.Hour))
	if s.Errors != 4 || s.Warnings != 1 || !s.Truncated || len(s.Groups) != 3 {
		t.Fatalf("summary = %+v", s)
	}
	db := s.Groups[0]
	if db.Service != "db.service" || db.Errors != 3 || !db.First.Equal(t0) || !db.Last.Equal(t0.Add(4*time.Minute)) {
		t.Errorf("db group = %+v", db)
	}
	if db.Example.Message != "disk full again" { // the crit entry is the most severe
		t.Errorf("example = %+v", db.Example)
	}
	b, _ := json.Marshal(Summarize(Result{}, t0, t0))
	if !strings.Contains(string(b), `"groups":[]`) {
		t.Errorf("empty summary json = %s", b)
	}
}

func TestSummarizeExplanations(t *testing.T) {
	s := Summarize(Result{Entries: entries()}, t0, t0.Add(time.Hour))
	var ids []string
	for _, x := range s.Groups[0].Explanations {
		ids = append(ids, x.ID)
	}
	if !slices.Equal(ids, []string{"disk-full", "service-failed"}) {
		t.Errorf("explanations = %v", ids)
	}
	if k := s.Groups[1]; k.Service != "kernel" || len(k.Explanations) != 1 || k.Explanations[0].ID != "out-of-memory" {
		t.Errorf("kernel group = %+v", k)
	}
	if w := s.Groups[2]; w.Explanations == nil || len(w.Explanations) != 0 {
		t.Errorf("web group must have an empty list: %+v", w)
	}
}

func TestExplainPatterns(t *testing.T) {
	cases := map[string]string{
		"out-of-memory":  "demo-app invoked oom-killer: gfp_mask=0x140cca",
		"disk-full":      "open /var/lib/demo: no space left on device",
		"disk-io-error":  "blk_update_request: I/O error, dev sda, sector 123",
		"service-failed": "demo.service: Failed to start Demo application.",
		"program-crash":  "Process 4242 (demo-app) of user 1000 dumped core.",
	}
	for id, msg := range cases {
		got := Explain([]string{"unrelated", msg})
		if len(got) == 0 || got[0].ID != id {
			t.Errorf("%s: %q explained as %+v", id, msg, got)
		}
	}
	if got := Explain([]string{"connection reset by peer"}); len(got) != 0 {
		t.Errorf("unknown message explained: %+v", got)
	}
}

func TestPatternTextsAreComplete(t *testing.T) {
	seen := map[string]bool{}
	for _, pt := range patterns {
		if seen[pt.ID] {
			t.Errorf("duplicate id %s", pt.ID)
		}
		seen[pt.ID] = true
		for _, x := range []string{pt.Title.EN, pt.Title.DE, pt.Text.EN, pt.Text.DE} {
			if x == "" {
				t.Errorf("%s: a text is empty", pt.ID)
			}
		}
		if pt.Text.In("de") != pt.Text.DE || pt.Text.In("fr") != pt.Text.EN {
			t.Errorf("%s: language choice", pt.ID)
		}
	}
}

func TestFilter(t *testing.T) {
	es := entries()
	count := func(f Filter) int { return len(f.Apply(es)) }
	if n := count(Filter{}); n != 6 {
		t.Errorf("zero filter = %d", n)
	}
	if n := count(Filter{Service: "db"}); n != 3 {
		t.Errorf("service without suffix = %d", n)
	}
	if n := count(Filter{Service: "kernel"}); n != 1 {
		t.Errorf("service = %d", n)
	}
	if n := count(Filter{MaxPriority: PriorityErr}); n != 4 {
		t.Errorf("priority = %d", n)
	}
	if n := count(Filter{Since: t0.Add(2 * time.Minute), Until: t0.Add(4 * time.Minute)}); n != 2 {
		t.Errorf("time (since inclusive, until exclusive) = %d", n)
	}
	if n := count(Filter{Text: "DISK"}); n != 1 {
		t.Errorf("text = %d", n)
	}
	if n := count(Filter{Text: "kernel"}); n != 1 {
		t.Errorf("text matches the service = %d", n)
	}
	if n := count(Filter{Service: "db", Text: "failed", MaxPriority: PriorityErr}); n != 2 {
		t.Errorf("combined = %d", n)
	}
}

func TestPaginate(t *testing.T) {
	es := entries()
	p := Paginate(es, 2, 4)
	if p.Page != 2 || p.Pages != 2 || p.Total != 6 || len(p.Entries) != 2 {
		t.Errorf("page 2 = %+v", p)
	}
	if p := Paginate(es, 99, 4); p.Page != 2 {
		t.Errorf("clamp high = %d", p.Page)
	}
	if p := Paginate(es, 0, 0); p.Page != 1 || p.Size != 1 || len(p.Entries) != 1 {
		t.Errorf("clamp low = %+v", p)
	}
	e := Paginate(nil, 1, 10)
	b, _ := json.Marshal(e)
	if e.Pages != 1 || !strings.Contains(string(b), `"entries":[]`) {
		t.Errorf("empty = %s", b)
	}
}

func TestEntryJSONShape(t *testing.T) {
	b, _ := json.Marshal(Entry{Time: t0, Priority: 3, Service: "demo.service", Message: "m"})
	want := `{"time":"2026-03-01T10:00:00Z","priority":3,"service":"demo.service","message":"m"}`
	if string(b) != want {
		t.Errorf("json = %s", b)
	}
}
