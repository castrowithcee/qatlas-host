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
}

// mask replaces every character that is not printable, so a name cannot break the layout of a message.
func mask(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return unicode.ReplacementChar
	}, s)
}

// safeFindings returns the findings with their text masked.
func safeFindings(fs []Finding) []Finding {
	out := make([]Finding, len(fs))
	for i, f := range fs {
		f.Service, f.State, f.Health = mask(f.Service), mask(f.State), mask(f.Health)
		out[i] = f
	}
	return out
}

// findingsText lists the containers that were not ready before a rollback of the run, and where the log is.
func findingsText(ev Event) []string {
	if len(ev.Findings) == 0 || (ev.Type != EventRolledBack && ev.Type != EventRollbackFailed) {
		return nil
	}
	lines := []string{"Containers that were not ready before the rollback:"}
	for _, f := range safeFindings(ev.Findings) {
		state := f.State
		if f.Health != "" {
			state += "/" + f.Health
		}
		line := fmt.Sprintf("- %s: %s, exit code %d, %s, %s", f.Service, state, f.ExitCode, oomText(f.OOMKilled), restarts(f.Restarts))
		lines = append(lines, line)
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
