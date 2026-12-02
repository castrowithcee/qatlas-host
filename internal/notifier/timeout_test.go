package notifier_test

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

func TestTimeoutCauseIsNamedInTheMessage(t *testing.T) {
	for typ, tail := range map[string]string{
		notifier.EventFailed:         "",
		notifier.EventRolledBack:     "rolled back",
		notifier.EventRollbackFailed: "rollback failed too",
	} {
		m := notifier.Message(notifier.Event{Type: typ, Stack: "web", Run: "r1", Commit: "0123456789abcdef", Cause: notifier.CauseTimeout, Error: "timeout: x"})
		if !strings.Contains(m.Text, "exceeded its time limit") || !strings.Contains(m.Text, tail) || !strings.Contains(string(m.JSON), `"cause":"timeout"`) {
			t.Errorf("%s: %q / %s", typ, m.Text, m.JSON)
		}
	}
}
