package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	tagversion "github.com/castrowithcee/qatlas-host/internal/version"
)

// aboveCeiling is an update --version that goes beyond what the stack updates to by itself.
type aboveCeiling struct {
	stack, variable, current, target, ceiling string
	http                                      *control.StackHTTPSettings
}

// confirmAboveCeiling shows what a --version above the ceiling of the stack means and asks before it starts.
// A target within the ceiling asks nothing; what cannot be judged here is left to the service to refuse.
func confirmAboveCeiling(c *cobra.Command, program *cobracli.Program, state *notRunning, stack, target, variable string) error {
	jump, found, err := findCeilingJump(c, state, stack, target, variable)
	if err != nil || !found {
		return err
	}
	info := readJumpNotes(c, state, jump)
	w := c.ErrOrStderr()
	printCeilingJump(w, jump, info)
	if yes, _ := c.Flags().GetBool("yes"); yes {
		return nil
	}
	if program.Agent() || !stdinIsTerminal() {
		return &cli.Failure{Code: output.CodeConfirmationRequired, Usage: true,
			Message:  fmt.Sprintf("the update of %s to %s is above the ceiling and needs an explicit answer", plainText(stack), plainText(target)),
			NextStep: "Review the notes above, then repeat this request with --yes."}
	}
	if !askYes(c, "Update "+plainText(stack)+" to "+plainText(target)+"?") {
		return &cli.Failure{Code: output.CodeConfirmationDeclined, Message: "the update was not confirmed; nothing was changed",
			NextStep: "Run the command again to start it."}
	}
	return nil
}

// findCeilingJump reads the settings and the current version of the variable and reports whether target lies
// above the ceiling. A stack without settings, an unknown or ambiguous variable is not judged here.
func findCeilingJump(c *cobra.Command, state *notRunning, stack, target, variable string) (aboveCeiling, bool, error) {
	var settings control.StackSettingsResult
	if err := remoteCall(c, state, remoteCallLimit, control.StackSettingsGetCommand, control.StackSettingsArgs{Stack: stack}, &settings); err != nil {
		return aboveCeiling{}, false, err
	}
	if settings.Settings == nil || settings.Settings.Update == nil {
		return aboveCeiling{}, false, nil
	}
	var list control.StacksResult
	if err := remoteCall(c, state, remoteCallLimit, control.StacksListCommand, nil, &list); err != nil {
		return aboveCeiling{}, false, err
	}
	jump := aboveCeiling{stack: stack, target: target, ceiling: settings.Settings.Update.Ceiling}
	if s := settings.Settings.Check; s != nil {
		jump.http = s.HTTP
	}
	for _, s := range list.Stacks {
		if s.Name != stack {
			continue
		}
		for _, img := range s.Images {
			switch {
			case variable != "" && img.Var != variable:
			case jump.variable != "" && jump.variable != img.Var:
				// Several variables and none named: the service refuses.
				return jump, false, nil
			default:
				jump.variable, jump.current = img.Var, img.Version
			}
		}
	}
	return jump, jump.current != "" && tagversion.AboveCeiling(jump.current, target, jump.ceiling), nil
}

// readJumpNotes asks the service for the release notes up to the target. Any failure leaves them unread, which
// the display says; it never stops the update.
func readJumpNotes(c *cobra.Command, state *notRunning, jump aboveCeiling) *control.ChangelogInfo {
	var res control.ChangelogResult
	err := callFor(c.Context(), control.ChangelogTimeout+client.CallTimeout, targetOf(c.Context()).endpoint(),
		control.ChangelogShowCommand, control.ChangelogArgs{Stack: jump.stack, Version: jump.target, Variable: jump.variable}, &res)
	if err != nil || len(res.Items) == 0 {
		return nil
	}
	return &res.Items[0]
}

// httpSentence says what the HTTP check of the stack proves, from its settings.
func httpSentence(h *control.StackHTTPSettings) string {
	if h == nil {
		return "The check of this stack only proves that the containers run; a success does not prove a working migration."
	}
	where := h.URL
	if where == "" {
		where = fmt.Sprintf("%s:%d%s", h.Service, h.Port, h.Path)
	}
	if h.Contains == "" {
		return fmt.Sprintf("The HTTP check of this stack only proves that %s answers.", plainText(where))
	}
	return fmt.Sprintf("The HTTP check of this stack only proves that %s contains %q.", plainText(where), plainText(h.Contains))
}

func printCeilingJump(w io.Writer, jump aboveCeiling, info *control.ChangelogInfo) {
	ceiling := jump.ceiling
	if ceiling == "" {
		ceiling = tagversion.CeilingMinor
	}
	_, _ = fmt.Fprintf(w, "%s: %s %s -> %s is above the ceiling (%s), which qhost does not take by itself.\n",
		plainText(jump.stack), plainText(jump.variable), plainText(jump.current), plainText(jump.target), ceiling)
	_, _ = fmt.Fprintln(w, "qhost does not detect changes to the structure of an app, such as new required services in its compose files.")
	_, _ = fmt.Fprintln(w, httpSentence(jump.http))
	if info == nil || len(info.Releases) == 0 {
		_, _ = fmt.Fprintln(w, "Release notes not read.")
		if info != nil && info.Link != "" {
			_, _ = fmt.Fprintf(w, "Read them at %s (from GitHub, not from qhost).\n", plainText(info.Link))
		}
		return
	}
	_, _ = fmt.Fprintln(w, "Releases above the ceiling (text from GitHub, not from qhost):")
	for _, r := range info.Releases {
		if !tagversion.AboveCeiling(jump.current, r.Version, jump.ceiling) {
			continue
		}
		_, _ = fmt.Fprintf(w, "  %s %s\n", plainText(r.Version), plainText(r.URL))
		for _, line := range strings.Split(r.Excerpt, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				_, _ = fmt.Fprintf(w, "    %s\n", plainText(line))
			}
		}
	}
	if info.Link != "" {
		_, _ = fmt.Fprintf(w, "All release notes: %s\n", plainText(info.Link))
	}
}
