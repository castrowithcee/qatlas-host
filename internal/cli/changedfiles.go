package cli

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// replaceChangedFlag is the name of the flag that gives up a change made by hand to a file of a recipe.
var replaceChangedFlag = strings.Trim(hostchange.OptionReplaceChanged, "-=")

func addReplaceChangedFlag(cmd *cobra.Command, values *[]string) {
	cmd.Flags().StringArrayVar(values, replaceChangedFlag, nil,
		"give up the change by hand to one file of a recipe, exactly as shown: <version>:<path> of the refusal (repeatable)")
}

// replaceArgs are the arguments of the action for the values of the flag.
func replaceArgs(values []string) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = hostchange.OptionReplaceChanged + v
	}
	return out
}

// showChangedFiles prints each file that the refused change would lose, with its difference.
func showChangedFiles(w io.Writer, changed []hostchange.FileChange) {
	for _, f := range changed {
		what := "would be overwritten"
		if f.Remove {
			what = "would be removed"
		}
		if f.Uncommitted {
			what += ", and its change is not committed"
		}
		_, _ = fmt.Fprintf(w, "\n%s %s. Lines with - are lost, lines with + are what qhost writes:\n", plainText(f.Path), what)
		for _, l := range f.Diff {
			_, _ = fmt.Fprintf(w, "  %s\n", plainText(l))
		}
	}
}

// changedFilesField is the file, version and difference of each in JSON, the paths elsewhere.
func changedFilesField(format output.Format, changed []hostchange.FileChange) output.Field {
	field := output.Field{Name: "changed_files", Value: changed}
	if format != output.FormatJSON {
		paths := make([]string, len(changed))
		for i, f := range changed {
			paths[i] = f.Path
		}
		field.Value = listValue(format, paths)
	}
	return field
}

// changedNextStep is what a person does about a refusal for files changed by hand.
func changedNextStep(changed []hostchange.FileChange) string {
	if slices.ContainsFunc(changed, func(f hostchange.FileChange) bool { return f.Uncommitted }) {
		return "Nothing was changed. Commit the change with 'sudo qhost source commit' or give it up with 'sudo qhost source discard', then try again."
	}
	options := make([]string, len(changed))
	for i, f := range changed {
		options[i] = hostchange.Command{Argv: []string{f.Option()}}.Display()
	}
	return "Nothing was changed. Keep your version, or give up exactly what is shown by repeating the command with " + strings.Join(options, " ") + "."
}
