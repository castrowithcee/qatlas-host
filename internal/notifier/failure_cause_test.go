package notifier_test

import (
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/resourcecheck"
)

func failureEvent(kind string, f notifier.Finding) notifier.Event {
	return notifier.Event{Type: notifier.EventContainerFailed, Stack: "web", Kind: kind, Container: "web-app-1",
		Since: time.Date(2026, 5, 4, 3, 0, 0, 0, time.UTC), Findings: []notifier.Finding{f}}
}

func TestContainerFailedMessageNamesTheCause(t *testing.T) {
	const head = "Container web-app-1 of stack web "
	unhealthy := failureEvent("unhealthy", notifier.Finding{Service: "app", State: "running", Health: "unhealthy", Restarts: 1,
		Probes: []notifier.Probe{{ExitCode: 1, Output: "refused"}, {ExitCode: -1, Output: "cannot fork\x1b"}}, Lines: []string{"worker started"}})
	for name, tt := range map[string]struct {
		ev   notifier.Event
		logs bool
		want string
	}{
		"unhealthy without logs": {unhealthy, false, head + "is unhealthy.\nSince: 2026-05-04T03:00:00Z\n" +
			"State: running/unhealthy, not killed for lack of memory, 1 restart\nLast healthcheck results:\n  | exit code 1\n  | exit code -1"},
		"unhealthy with logs": {unhealthy, true, head + "is unhealthy.\nSince: 2026-05-04T03:00:00Z\n" +
			"State: running/unhealthy, not killed for lack of memory, 1 restart\nLast healthcheck results:\n  | exit code 1: refused\n" +
			"  | exit code -1: cannot fork�\n  Last log lines of app (text of the container):\n  | worker started"},
		"exited": {failureEvent("exited", notifier.Finding{Service: "app", State: "exited", ExitCode: 3, Restarts: 2}), false,
			head + "has exited.\nSince: 2026-05-04T03:00:00Z\nState: exited, exit code 3, not killed for lack of memory, 2 restarts"},
		"restart loop": {failureEvent("restart-loop", notifier.Finding{Service: "app", State: "running", ExitCode: 78, Restarts: 5}), false,
			head + "is restarting in a loop.\nSince: 2026-05-04T03:00:00Z\nState: running, last exit code 78, not killed for lack of memory, 5 restarts"},
	} {
		m := notifier.Message(tt.ev)
		if tt.logs {
			m = notifier.MessageWithLogs(tt.ev)
		}
		if m.Text != tt.want {
			t.Errorf("%s: text\n%s\nwant\n%s", name, m.Text, tt.want)
		}
		if got := strings.Contains(string(m.JSON), "refused"); got != (tt.logs) {
			t.Errorf("%s: json = %s", name, m.JSON)
		}
		if !strings.Contains(string(m.JSON), `"findings":[{"service":"app"`) {
			t.Errorf("%s: json without the finding: %s", name, m.JSON)
		}
	}
}

func TestContainerFailedMessageNamesTheResourceAtItsLimit(t *testing.T) {
	ev := failureEvent("unhealthy", notifier.Finding{Service: "app", State: "running", Health: "unhealthy",
		Resources: &resourcecheck.Check{Bottlenecks: []resourcecheck.Bottleneck{{Kind: resourcecheck.Pids, Used: 253, Limit: 256, Hits: 12}}}})
	ev.Cause = resourcecheck.Pids
	m := notifier.Message(ev)
	for _, want := range []string{"is unhealthy, its process limit is reached (pids).",
		"\nProcess limit: 253 of 256 in use, 12 could not start since the container started.\nOpen files cannot be determined."} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("text lacks %q:\n%s", want, m.Text)
		}
	}
	if !strings.Contains(string(m.JSON), `"cause":"pids"`) || !strings.Contains(string(m.JSON), `"bottlenecks":[{"kind":"pids","used":253,"limit":256,"hits":12}]`) {
		t.Errorf("json = %s", m.JSON)
	}
	killed := failureEvent("exited", notifier.Finding{Service: "app", State: "exited", ExitCode: 137, OOMKilled: true,
		Resources: &resourcecheck.Check{Skipped: resourcecheck.SkippedNotRunning}})
	killed.Cause = notifier.CauseOOM
	if text := notifier.Message(killed).Text; !strings.Contains(text, "killed for lack of memory (oom)") || !strings.Contains(text, "does not run any more") {
		t.Errorf("text:\n%s", text)
	}
	// An event file of an instance is not trusted: an unknown check is left out.
	ev.Findings[0].Resources = &resourcecheck.Check{Skipped: "\x1b[31m"}
	if m := notifier.Message(ev); strings.Contains(string(m.JSON), "resources") || strings.Contains(m.Text, "Open files") {
		t.Errorf("a foreign check is shown: %s", m.JSON)
	}
}
