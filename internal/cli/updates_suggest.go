package cli

import (
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// suggestFlags are the values of the flags of 'stack updates --suggest'.
type suggestFlags struct {
	suggest         bool
	variable, regex string
}

// checkSuggestUsage refuses the flags of --suggest without it and --suggest with another mode.
func checkSuggestUsage(f suggestFlags, refresh, changelog bool, args []string) error {
	switch {
	case !f.suggest && (f.variable != "" || f.regex != ""):
		return usageFailure("--var and --filter need --suggest", "Run 'qhost stack updates --suggest <stack> [--var <VAR>] [--filter <regex>]'.")
	case f.suggest && len(args) != 1:
		return usageFailure("--suggest needs exactly one stack", "Run 'qhost stack updates --suggest <stack>'.")
	case f.suggest && (refresh || changelog):
		return usageFailure("--suggest does not combine with --refresh or --changelog", "Use one of them.")
	}
	return nil
}

func addSuggestFlags(cmd *cobra.Command, f *suggestFlags) {
	cmd.Flags().BoolVar(&f.suggest, "suggest", false, "suggest the tag filter of the stack's image version variables and preview the registry tags that pass it")
	cmd.Flags().StringVar(&f.variable, "var", "", "with --suggest: the image version variable to show; default every one")
	cmd.Flags().StringVar(&f.regex, "filter", "", "with --suggest: preview this filter (a regular expression) instead of the suggested one")
}

func runSuggest(c *cobra.Command, program *cobracli.Program, state *notRunning, stack string, f suggestFlags) error {
	var res control.UpdatesSuggestResult
	a := control.UpdatesSuggestArgs{Stack: stack, Variable: f.variable, Filter: f.regex}
	if err := remoteCall(c, state, control.SuggestTimeout+client.CallTimeout, control.UpdatesSuggestCommand, a, &res); err != nil {
		return err
	}
	return output.Encode(c.OutOrStdout(), program.Format(), output.Collection{Columns: suggestColumns, Rows: suggestRows(res)})
}

var suggestColumns = []string{"stack", "variable", "current", "filter", "suggested", "sentence", "selected", "changelog_source", "tags", "tags_omitted", "error"}

// suggestRows makes one row per variable. The texts come from registries and stack files; the service has
// already made them printable, and output.Encode masks control characters once more.
func suggestRows(res control.UpdatesSuggestResult) []output.Row {
	rows := make([]output.Row, 0, len(res.Variables))
	for _, v := range res.Variables {
		row := output.Row{"stack": res.Stack, "variable": v.Variable, "current": v.Current, "filter": v.Filter, "suggested": v.Suggested,
			"sentence": v.Sentence, "selected": v.Selected, "changelog_source": v.ChangelogSource, "tags": strings.Join(v.Tags, " "),
			"error": v.Error}
		if v.TagsOmitted > 0 {
			row["tags_omitted"] = strconv.Itoa(v.TagsOmitted)
		}
		rows = append(rows, row)
	}
	return rows
}
