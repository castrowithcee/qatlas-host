package roothelper

import (
	"context"
	"strings"
	"testing"
	"time"
)

func kernelFixture(t *testing.T, lines ...string) *fixture {
	f := newFixture(t)
	f.helper.KernelJournal = func(_ context.Context, since time.Time, each func([]byte) bool) error {
		f.since = append(f.since, since)
		for _, l := range lines {
			if !each([]byte(l)) {
				break
			}
		}
		return nil
	}
	return f
}

func TestOOMEventsHoldTheFieldsOnly(t *testing.T) {
	at := testNow.Add(-time.Minute)
	at2 := testNow.Add(-time.Second)
	j := func(m string) string { return journalLine(at, m) }
	f := kernelFixture(t,
		// Kernel 4.19 and later: the summary names the group, the next line the process.
		j("oom-kill:constraint=CONSTRAINT_MEMCG,nodemask=(null),cpuset=/,mems_allowed=0,oom_memcg=/system.slice/demo-app.service,task_memcg=/system.slice/demo-app.service,task=demo-worker,pid=4242,uid=1000"),
		j("Memory cgroup out of memory: Killed process 4242 (demo-worker) total-vm:1000kB, anon-rss:900kB, file-rss:0kB, shmem-rss:0kB, UID:1000 pgtables:100kB oom_score_adj:0"),
		// A process in a session scope of a user, with parentheses in the name.
		// The user manager unit is built from two parts so the line does not read as a mail address.
		j("oom-kill:constraint=CONSTRAINT_NONE,nodemask=(null),cpuset=/,mems_allowed=0,global_oom,task_memcg=/user.slice/user-1000.slice/user"+"@1000.service/app.slice/app-demo.scope,task=a(b),pid=7,uid=1000"),
		journalLine(at2, "Out of memory: Killed process 7 (a(b)) total-vm:1kB, anon-rss:1kB, file-rss:0kB, shmem-rss:0kB, UID:1000 pgtables:4kB oom_score_adj:0"),
		// Root control group: no unit.
		j("oom-kill:constraint=CONSTRAINT_NONE,nodemask=(null),cpuset=/,mems_allowed=0,global_oom,task_memcg=/,task=demo-root,pid=8,uid=0"),
		j("Out of memory: Killed process 8 (demo-root) total-vm:1kB"),
		// Old kernel without the summary, and a summary for another process ID.
		j("Killed process 9 (demo-old) total-vm:1kB, anon-rss:1kB, file-rss:0kB"),
		j("oom-kill:constraint=CONSTRAINT_NONE,nodemask=(null),cpuset=/,mems_allowed=0,global_oom,task_memcg=/system.slice/demo-other.service,task=x,pid=10,uid=0"),
		j("Out of memory: Killed process 11 (demo-late) total-vm:1kB"),
		// Not events.
		j("Out of memory: Kill process 12 (demo-pre) score 900 or sacrifice child"),
		j("oom_reaper: reaped process 4242 (demo-worker), now anon-rss:0kB"),
		j("Killed process 13"),
		`not json`,
	)
	resp, raw := f.serve(t, `{"task":"oom-events","args":{"since":`+sinceArg(-time.Hour)+`}}`)
	if resp.Error != "" {
		t.Fatalf("answer = %s", raw)
	}
	var got OOMEvents
	if err := decodeStrict(resp.Result, &got); err != nil {
		t.Fatal(err)
	}
	want := []OOMEvent{
		{Time: at.UTC(), Program: "demo-worker", Service: "demo-app.service"},
		{Time: at2.UTC(), Program: "a(b)", Service: "app-demo.scope"},
		{Time: at.UTC(), Program: "demo-root"},
		{Time: at.UTC(), Program: "demo-old"},
		{Time: at.UTC(), Program: "demo-late"},
	}
	if len(got.Events) != len(want) || got.Truncated {
		t.Fatalf("events = %+v", got)
	}
	for i := range want {
		if got.Events[i] != want[i] {
			t.Errorf("event %d = %+v, want %+v", i, got.Events[i], want[i])
		}
	}
	if strings.Contains(raw, "total-vm") || strings.Contains(raw, "pid") {
		t.Errorf("the answer carries log text: %s", raw)
	}
	if len(f.kept) != 1 || len(f.kept[0]) != 0 {
		t.Errorf("capabilities = %v, want none", f.kept)
	}
}

func TestOOMEventsInputAndBound(t *testing.T) {
	f := kernelFixture(t)
	for name, req := range map[string]string{
		"missing since":   `{"task":"oom-events"}`,
		"unknown field":   `{"task":"oom-events","args":{"since":` + sinceArg(-time.Hour) + `,"unit":"x"}}`,
		"future":          `{"task":"oom-events","args":{"since":` + sinceArg(time.Minute) + `}}`,
		"beyond lookback": `{"task":"oom-events","args":{"since":` + sinceArg(-MaxLookback-time.Hour) + `}}`,
	} {
		if resp, _ := f.serve(t, req); resp.Error != CodeInvalidRequest {
			t.Errorf("%s: error = %q", name, resp.Error)
		}
	}
	var lines []string
	for i := 0; i < maxOOMEvents+1; i++ {
		lines = append(lines, journalLine(testNow, "Out of memory: Killed process 1 (demo) total-vm:1kB"))
	}
	f = kernelFixture(t, lines...)
	resp, _ := f.serve(t, `{"task":"oom-events","args":{"since":`+sinceArg(-time.Hour)+`}}`)
	var got OOMEvents
	if err := decodeStrict(resp.Result, &got); err != nil || len(got.Events) != maxOOMEvents || !got.Truncated {
		t.Errorf("bound: %d events, truncated %v, %v", len(got.Events), got.Truncated, err)
	}
}

func TestUnitOfCgroup(t *testing.T) {
	for path, want := range map[string]string{
		"/system.slice/demo.service":     "demo.service",
		"/system.slice/demo.service/sub": "demo.service",
		"/system.slice/docker-abc.scope": "docker-abc.scope",
		"/":                              "",
		"/user.slice":                    "",
		"/system.slice/bad name.service": "",
		"/system.slice/-opt.service":     "",
	} {
		if got := unitOfCgroup(path); got != want {
			t.Errorf("unitOfCgroup(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestKernelJournalArguments(t *testing.T) {
	args := strings.Join(kernelJournalArgs(time.Unix(1767225600, 0)), " ")
	if !strings.Contains(args, "--since=@1767225600") || !strings.HasSuffix(args, "_TRANSPORT=kernel") || strings.Contains(args, "sshd") {
		t.Errorf("arguments = %q", args)
	}
}
