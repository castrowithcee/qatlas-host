package notifier_test

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

func TestCancelledCauseIsNamedInTheMessage(t *testing.T) {
	for typ, tail := range map[string]string{
		notifier.EventFailed:         "",
		notifier.EventRolledBack:     "rolled back",
		notifier.EventRollbackFailed: "rollback failed too",
	} {
		m := notifier.Message(notifier.Event{Type: typ, Stack: "web", Run: "r1", Commit: "0123456789abcdef", Cause: notifier.CauseCancelled, Error: "cancelled: x"})
		if !strings.Contains(m.Text, "Run r1 was cancelled at commit 0123456789ab") || !strings.Contains(m.Text, tail) || !strings.Contains(string(m.JSON), `"cause":"cancelled"`) {
			t.Errorf("%s: %q / %s", typ, m.Text, m.JSON)
		}
	}
}
