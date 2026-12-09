package tui

import (
	"slices"
	"testing"
)

// The goldens of Monitoring > Logs: the way to read it, the summary, the full view of a service and the filter form.

// logsGoldenSteps reads the invented journal through the fake root hook and then presses keys.
func logsGoldenSteps(keys ...string) func(t *testing.T, m *Model) {
	return func(t *testing.T, m *Model) {
		sum := logsSummaryJSON(t)
		fake := &fakeRoot{reports: func(argv []string) string {
			if slices.Contains(argv, "--full") {
				return logsPageJSON(t, "demo-failing.service", 1, 2)
			}
			return sum
		}}
		m.root = fake.hook()
		send(m, "tab:monitoring/logs", "down")
		send(m, keys...)
	}
}

func TestGoldenLogsBeforeRead(t *testing.T) {
	goldenSystem(t, "logs.hint", logsGoldenSteps())
}

func TestGoldenLogsSummary(t *testing.T) {
	goldenSystem(t, "logs.summary", logsGoldenSteps("R"))
}

func TestGoldenLogsFull(t *testing.T) {
	goldenSystem(t, "logs.full", logsGoldenSteps("R", "enter"))
}

func TestGoldenLogsFilterForm(t *testing.T) {
	goldenSystem(t, "logs.filter", logsGoldenSteps("R", "enter", "f"))
}
