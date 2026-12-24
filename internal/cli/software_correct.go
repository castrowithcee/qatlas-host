package cli

import (
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

func newSoftwareCorrectCommand(program *cobracli.Program, state *notRunning, secrets *redact.Redactor) *cobra.Command {
	cmd := newSoftwareChangeCommand(program, state, secrets, "correct", hostchange.ActionRecipeCorrect, false,
		"Apply the corrections of this release to a tool that qhost leads (needs root)")
	cmd.Long = "Brings a tool that qhost leads to what this release of qhost sets up. 'qhost software list' says available under\n" +
		"correction where there is something to correct, needs-root where only root can read the file that tells (correction_unread),\n" +
		"and nothing where there is nothing; 'qhost software show <recipe>' also names what changes and which services or which stack\n" +
		"restart. The settings in the state file are used, so none has to be given again, and secret settings stay where they are.\n" +
		"Without --confirm the command shows the corrections, the exact commands and what restarts, and changes nothing (exit code 2).\n" +
		"A recipe without a correction is refused. An image version that is higher already stays, and a file changed by hand is shown\n" +
		"and refused until the command is repeated with --replace-changed=<version>:<path> for exactly the content shown. The change\n" +
		"is a journal entry that 'sudo qhost host undo' takes back, after which the correction is offered again. An update of qhost\n" +
		"never applies a correction by itself, and no agent may propose it."
	return cmd
}

// correctionFields say whether this release corrects what is on the host, what applying that changes and what restarts.
func correctionFields(f output.Format, p recipe.Pending) []output.Field {
	changes := []string{}
	for _, c := range p.Changes {
		changes = append(changes, c.EN)
	}
	return []output.Field{
		{Name: "correction", Value: p.State()},
		{Name: "correction_changes", Value: listValueSep(f, changes, " ")},
		{Name: "correction_restarts", Value: listValueSep(f, p.Restarts, ", ")},
		{Name: "correction_unread", Value: p.Unread},
	}
}
