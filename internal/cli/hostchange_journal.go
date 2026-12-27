package cli

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

func newHostJournalCommand(program *cobracli.Program) *cobra.Command {
	return &cobra.Command{
		Use:   "journal",
		Short: "List the latest changes of the host (needs root)",
		Long: fmt.Sprintf("Lists the latest %d changes, and beside them as many that control stations or qhost itself made without an approval,\n"+
			"newest first, with what an undo of each would do. revert_at is the deadline\n"+
			"after which the root helper takes a change back, confirmed_at when a new login confirmed it; both are empty\n"+
			"when they do not apply. automatic marks a change that Qatlas Host made by itself, as the reaction to a suspicion of a break-in. not_restored marks a change with a deadline that did not succeed and was not taken\n"+
			"back, second_attempt_at its one further attempt and next_step what to do. The journal is readable by root only.", hostchange.KeepEntries),
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := requireRoot("host journal"); err != nil {
				return err
			}
			journal, err := changeEnv.openJournal()
			if err != nil {
				return hostError("host journal", err)
			}
			entries, err := journal.List()
			if err != nil {
				return hostError("host journal", err)
			}
			registry := changeEnv.registry()
			result := output.Collection{Columns: []string{"id", "time", "action", "sentence", "result", "reversible",
				"sudo_uid", "station", "automatic", "undo_sentence", "undo_commands", "revert_at", "confirmed_at", "not_restored", "second_attempt_at", "next_step"}}
			for _, e := range entries {
				reversible := e.Reversible && (e.Result == hostchange.ResultApplied || e.NotRestored) && e.UndoneBy == ""
				undoSentence, undoCommands := undoPlan(registry, e, reversible)
				result.Rows = append(result.Rows, output.Row{
					"id": e.ID, "time": e.Time.UTC().Format(time.RFC3339), "action": e.Action, "sentence": e.Sentence,
					"result": e.Result, "reversible": reversible, "sudo_uid": int64(e.SudoUID), "station": e.Station, "automatic": e.Automatic,
					"undo_sentence": undoSentence, "undo_commands": listValueSep(program.Format(), undoCommands, "; "),
					"revert_at": timeField(e.RevertAt), "confirmed_at": timeField(e.ConfirmedAt),
					"not_restored": e.NotRestored, "second_attempt_at": timeField(e.SecondAttemptAt()), "next_step": e.NotRestoredNote(),
				})
			}
			return output.Encode(c.OutOrStdout(), program.Format(), result)
		},
	}
}

// undoPlan is the text of the undo of a reversible entry: the sentence and the displayed commands of its
// inverse, secrets as placeholders. An inverse that cannot be built leaves both empty, so no undo is offered.
func undoPlan(registry *hostchange.Registry, e hostchange.Entry, reversible bool) (string, []string) {
	def, ok := registry.Lookup(e.Action)
	if !reversible || !ok || def.Inverse == nil {
		return "", []string{}
	}
	plan, err := def.Inverse(e.Previous)
	if err != nil {
		return "", []string{}
	}
	commands := make([]string, len(plan.Commands))
	for i, c := range plan.Commands {
		commands[i] = c.Display()
	}
	return plan.Sentence, commands
}
