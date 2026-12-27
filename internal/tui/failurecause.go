package tui

import (
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

// shownFailureLines is how many of the last log lines of a failed container the stack detail shows.
const shownFailureLines = 3

// failureOf is the container failure the status reports for a stack, nil when it reports none.
func (m *Model) failureOf(engine, stack string) *control.FailureInfo {
	if st := m.statusOf(engine, stack); st != nil {
		return st.Failure
	}
	return nil
}

// failureText is the kind, container and start of a failure as one line; the kind falls back to the raw word.
func (m *Model) failureText(f control.FailureInfo) string {
	t := m.text
	kind := f.Kind
	if id, ok := failureKinds[f.Kind]; ok {
		kind = t.Lookup(id)
	}
	container := f.Container
	if container == "" {
		container = t.Lookup(textNoValue)
	}
	return t.Lookup(textFailureLine, kind, container, f.Since.In(m.loc).Format(lastRunLayout))
}

// failureReason is the cause of a failure in a few words, empty when none is known.
func (m *Model) failureReason(f control.FailureInfo) string {
	t, d := m.text, f.Finding
	switch {
	case f.Cause == notifier.CauseOOM:
		return t.Lookup(textFailureMemory)
	case causeTexts[f.Cause] != "":
		return t.Lookup(causeTexts[f.Cause])
	case d == nil:
		return ""
	case f.Kind == "unhealthy" && len(d.Probes) > 0:
		return t.Lookup(textFailureProbe, d.Probes[len(d.Probes)-1].ExitCode)
	case d.State != "running" || d.ExitCode != 0:
		return t.Lookup(textFailureExit, d.ExitCode)
	}
	return ""
}

// failureCauseLines are the rows below the failure of a stack: the cause with the restarts, the output of the last
// healthcheck and the last log lines. The text of the container has the secrets of the stack replaced.
func (m *Model) failureCauseLines(f control.FailureInfo, row func(label string, style kittui.TextStyle, value string) string) []string {
	t, d := m.text, f.Finding
	var parts []string
	if r := m.failureReason(f); r != "" {
		parts = append(parts, r)
	}
	if d != nil {
		if f.Cause != "" && d.ExitCode != 0 {
			parts = append(parts, t.Lookup(textFailureExit, d.ExitCode))
		}
		parts = append(parts, t.Lookup(textFailureRestarts, d.Restarts))
	}
	if len(parts) == 0 {
		return nil
	}
	out := []string{row(kittui.Escape(t.Lookup(textDetailCause)), kittui.StyleFail, strings.Join(parts, ", "))}
	if d == nil {
		return out
	}
	for _, l := range m.resourceTexts(d.Resources) {
		out = append(out, row("", kittui.StyleText, l))
	}
	if n := len(d.Probes); n > 0 && d.Probes[n-1].Output != "" {
		out = append(out, row("", kittui.StyleText, t.Lookup(textFailureProbeText, d.Probes[n-1].Output)))
	}
	for _, l := range d.Lines[max(len(d.Lines)-shownFailureLines, 0):] {
		out = append(out, row("", kittui.StyleHint, t.Lookup(textFailureLog, l)))
	}
	return out
}

// attentionWord is why a stack needs attention, with the cause of a container failure where it is known.
func (m *Model) attentionWord(r stackRow, reason kittui.TextID) string {
	word := m.text.Lookup(reason)
	if r.state != stateContainerFailed && r.state != stateRepairHalted {
		return word
	}
	if f := m.failureOf(r.engine, r.name); f != nil {
		if cause := m.failureReason(*f); cause != "" {
			word += ": " + cause
		}
	}
	return word
}

// repairOf is the automatic repair the status reports for a stack, nil when it reports none.
func (m *Model) repairOf(engine, stack string) *control.RepairInfo {
	for i, st := range m.snap.status.Engine.Stacks {
		if st.Name == stack && inEngine(st.Engine, engine) && primary(m.snap.status.Engine.Stacks, i) {
			return st.Repair
		}
	}
	return nil
}

// repairText is the repair state as one line: halted, or the attempts made and the next one due.
func (m *Model) repairText(r control.RepairInfo) (kittui.TextStyle, string) {
	t := m.text
	switch {
	case r.Halted != nil:
		return kittui.StyleFail, t.Lookup(textRepairHalted, r.Halted.Since.In(m.loc).Format(lastRunLayout), r.Attempts, r.Max)
	case !r.Next.IsZero():
		return kittui.StyleWarn, t.Lookup(textRepairNext, r.Attempts, r.Max, r.Next.In(m.loc).Format(lastRunLayout))
	}
	return kittui.StyleWarn, t.Lookup(textRepairAttempts, r.Attempts, r.Max)
}
