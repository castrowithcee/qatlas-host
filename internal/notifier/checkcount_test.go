package notifier_test

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

func TestCheckFailedNamesTheWindowsInARowFromTheSecond(t *testing.T) {
	ev := notifier.Event{Type: notifier.EventCheckFailed, Stack: "web", Error: "APP_TAG: rate limited", SkippedInRow: 1}
	m := notifier.Message(ev)
	if strings.Contains(m.Text, "window in a row") || !strings.Contains(string(m.JSON), `"skipped_in_row":1`) {
		t.Fatalf("first window: %+v", m)
	}
	ev.SkippedInRow = 2
	m = notifier.Message(ev)
	if !strings.Contains(m.Text, "2. window in a row") || !strings.Contains(string(m.JSON), `"skipped_in_row":2`) {
		t.Fatalf("second window: %+v", m)
	}
}
