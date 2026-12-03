package notifier_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

func rollbackFindings() notifier.Event {
	return notifier.Event{Type: notifier.EventRolledBack, Stack: "web", Run: "r1", Commit: "0123456789abcdef", Error: "containers not ready in time",
		Findings: []notifier.Finding{
			{Service: "api", State: "restarting", ExitCode: 1, Restarts: 5},
			{Service: "db", State: "running", Health: "unhealthy", ExitCode: 0, OOMKilled: true, Restarts: 1},
		}, FindingsMore: 3}
}

func TestRollbackMessageNamesEachContainerAndTheRunLog(t *testing.T) {
	for _, typ := range []string{notifier.EventRolledBack, notifier.EventRollbackFailed} {
		ev := rollbackFindings()
		ev.Type = typ
		text := notifier.Message(ev).Text
		for _, want := range []string{
			"- api: restarting, exit code 1, not killed for lack of memory, 5 restarts",
			"- db: running/unhealthy, exit code 0, killed for lack of memory, 1 restart\n",
			"and 3 more", "qhost stack log web r1"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: text lacks %q:\n%s", typ, want, text)
			}
		}
	}
}

func TestRollbackWebhookHasTheFindingsAsAField(t *testing.T) {
	var got struct {
		Findings     []map[string]any `json:"findings"`
		FindingsMore int              `json:"findings_more"`
	}
	if err := json.Unmarshal(notifier.Message(rollbackFindings()).JSON, &got); err != nil || len(got.Findings) != 2 || got.FindingsMore != 3 {
		t.Fatalf("json = %v, %v", got, err)
	}
	f := got.Findings[1]
	if f["service"] != "db" || f["state"] != "running" || f["health"] != "unhealthy" || f["exit_code"] != float64(0) ||
		f["oom_killed"] != true || f["restarts"] != float64(1) {
		t.Fatalf("finding = %v", f)
	}
}

func TestMessageWithoutFindingsIsUnchanged(t *testing.T) {
	m := notifier.Message(notifier.Event{Type: notifier.EventRolledBack, Stack: "web", Run: "r1", Commit: "0123456789abcdef"})
	if strings.Contains(m.Text, "not ready") || strings.Contains(string(m.JSON), "findings") {
		t.Fatalf("message = %q / %s", m.Text, m.JSON)
	}
	other := rollbackFindings()
	other.Type = notifier.EventFailed
	if m := notifier.Message(other); strings.Contains(m.Text, "api") || strings.Contains(string(m.JSON), "findings") {
		t.Fatalf("failed run lists findings: %q / %s", m.Text, m.JSON)
	}
}

func TestFindingNamesAreMaskedAndNeverReplaced(t *testing.T) {
	ev := rollbackFindings()
	ev.Findings = []notifier.Finding{{Service: "ap\x1b[31mi\nfake: line", State: "exit\x00ed"}}
	ev.FindingsMore = 0
	m := notifier.Message(ev)
	if strings.ContainsAny(m.Text, "\x1b\x00") || strings.Contains(m.Text, "\nfake: line") || !strings.Contains(m.Text, "ap\uFFFD[31mi\uFFFDfake: line") {
		t.Fatalf("text = %q", m.Text)
	}
	if strings.Contains(string(m.JSON), `\u001b`) || strings.Contains(string(m.JSON), `\n`) {
		t.Fatalf("json = %s", m.JSON)
	}
}
