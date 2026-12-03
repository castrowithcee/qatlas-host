package notifier

import (
	"fmt"
	"strings"
	"unicode"
)

// Finding is what qhost read from Docker about one container that was not ready before a rollback. It holds
// no text a container printed. The JSON names are stable.
type Finding struct {
	Service   string `json:"service"`
	State     string `json:"state"`
	Health    string `json:"health,omitempty"`
	ExitCode  int    `json:"exit_code"`
	OOMKilled bool   `json:"oom_killed"`
	Restarts  int    `json:"restarts"`
	// Lines are the last log lines of the container, already redacted by the engine, and Omitted counts the
	// older ones a message left out to fit its channel. A message without log lines has neither.
	Lines   []string `json:"log_lines,omitempty"`
	Omitted int      `json:"-"`
}

// maxLineRunes bounds one log line of a message.
const (
	maxLineRunes = 300
	maxLines     = 10
)

// mask replaces every character that is not printable, so a name cannot break the layout of a message.
func mask(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return unicode.ReplacementChar
	}, s)
}

// safeFindings returns the findings of the event with their text masked. Log lines stay only for a channel
// that turned them on, at most 10 of the last ones, each masked and bounded.
func safeFindings(ev Event) []Finding {
	out := make([]Finding, len(ev.Findings))
	for i, f := range ev.Findings {
		f.Service, f.State, f.Health = mask(f.Service), mask(f.State), mask(f.Health)
		lines := f.Lines
		if !ev.SendLogs {
			lines = nil
		} else if len(lines) > maxLines {
			lines = lines[len(lines)-maxLines:]
		}
		f.Lines = nil
		for _, l := range lines {
			f.Lines = append(f.Lines, boundLine(mask(l)))
		}
		out[i] = f
	}
	return out
}

func boundLine(s string) string {
	if r := []rune(s); len(r) > maxLineRunes {
		return string(r[:maxLineRunes-3]) + "..."
	}
	return s
}

// findingsText lists the containers that were not ready before a rollback of the run, and where the log is.
func findingsText(ev Event) []string {
	if len(ev.Findings) == 0 || (ev.Type != EventRolledBack && ev.Type != EventRollbackFailed) {
		return nil
	}
	lines := []string{"Containers that were not ready before the rollback:"}
	for _, f := range safeFindings(ev) {
		state := f.State
		if f.Health != "" {
			state += "/" + f.Health
		}
		line := fmt.Sprintf("- %s: %s, exit code %d, %s, %s", f.Service, state, f.ExitCode, oomText(f.OOMKilled), restarts(f.Restarts))
		lines = append(lines, line)
		lines = append(lines, logLinesText(f)...)
	}
	if ev.FindingsMore > 0 {
		lines = append(lines, fmt.Sprintf("and %d more", ev.FindingsMore))
	}
	return append(lines, "The full container log is in the run log: qhost stack log "+mask(ev.Stack)+" "+mask(ev.Run)+" (also in the TUI).")
}

func oomText(oom bool) string {
	if oom {
		return "killed for lack of memory"
	}
	return "not killed for lack of memory"
}

// logLinesText shows the log lines of a container below its finding, each behind a marker so a line of the
// container cannot pass for a line of the message.
func logLinesText(f Finding) []string {
	if len(f.Lines) == 0 && f.Omitted == 0 {
		return nil
	}
	var out []string
	if f.Omitted > 0 {
		out = append(out, fmt.Sprintf("  (%d earlier log lines left out, the run log has them)", f.Omitted))
	}
	if len(f.Lines) > 0 {
		out = append(out, "  Last log lines of "+f.Service+" (text of the container):")
	}
	for _, l := range f.Lines {
		out = append(out, "  | "+l)
	}
	return out
}
