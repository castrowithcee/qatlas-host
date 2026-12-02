package cli

import (
	"io"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// addQuiet reports whether --yes has answered the question of a text format: the preview is then not shown in
// full, only the warnings and what stops. JSON and TOON are never quiet. A command without --yes is not either.
func addQuiet(c *cobra.Command, program *cobracli.Program) bool {
	yes, err := c.Flags().GetBool("yes")
	return err == nil && yes && !structuredFormat(program.Format())
}

// showAddInspection writes the inspected case of a folder to notice in a text format, unless it is quiet.
func showAddInspection(program *cobracli.Program, notice io.Writer, quiet bool, res control.SourceInspectResult) error {
	if structuredFormat(program.Format()) || quiet {
		return nil
	}
	if res.Case == control.SourceCaseFiles {
		// The preview lists the files, what is left out and the lines for .gitignore, limited to the first ones.
		res.PlannedFiles, res.Excluded, res.Ignore = nil, nil, nil
	}
	return output.Encode(notice, program.Format(), sourceResult(program.Format(), res))
}
