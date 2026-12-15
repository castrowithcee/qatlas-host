package notifier_test

import (
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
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
