package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// askUnclear asks, for each choosable file the plan leaves out, whether the first commit takes it. Anything but y
// or yes is no, so an unreadable answer leaves the file out. It asks for the first listLimit files only: the
// rest stays out unless --include names it. It returns the paths answered with yes. Standard input is read byte
// by byte so that the answers after it still reach the next question.
func askUnclear(c *cobra.Command, res control.SourceInspectResult) ([]string, error) {
	var chosen []string
	asked := 0
	for _, e := range res.Excluded {
		if !control.SourceChoosable(e) {
			continue
		}
		if asked == listLimit {
			_, _ = fmt.Fprintf(c.ErrOrStderr(), "More files can be chosen; name them with --include <path>.\n")
			break
		}
		asked++
		what := "a file mounted writable, which may hold data"
		switch {
		case e.Reason == control.SourceExcludedSecretsFile:
			what = "the file of a secret"
		case e.Reason == control.SourceExcludedNotReferenced:
			what = "a file no stack refers to"
		}
		why := e.Reason
		if e.Stack != "" {
			why += ", stack " + e.Stack
		}
		_, _ = fmt.Fprintf(c.ErrOrStderr(), "%s is %s (%s). Take it into the first commit? [y/N] ", e.Path, what, why)
		answer := strings.ToLower(strings.TrimSpace(readLine(stdinStream())))
		if answer == "y" || answer == "yes" {
			chosen = append(chosen, e.Path)
		}
	}
	return chosen, nil
}

// readLine reads up to the next newline without reading beyond it.
func readLine(r io.Reader) string {
	var sb strings.Builder
	buf := make([]byte, 1)
	for {
		n, err := r.Read(buf)
		if n == 1 {
			if buf[0] == '\n' {
				break
			}
			sb.WriteByte(buf[0])
		}
		if err != nil {
			break
		}
	}
	return sb.String()
}

// excludedText is a left-out entry as the text formats list it: the reason, the stack it concerns and whether
// the file can be chosen with --include.
func excludedText(e control.SourceExcluded) string {
	value := e.Path + ": " + e.Reason
	if e.Stack != "" {
		value += " (stack " + e.Stack + ")"
	}
	if e.Selectable {
		value += " (can be chosen with --include)"
	}
	return value
}
