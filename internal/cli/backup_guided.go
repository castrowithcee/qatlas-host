package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore/guided"
)

// guidedDir holds the progress of the guided restore, guidedMarker says that it is not finished and guidedBackupOn tells
// whether the regular backup is on; tests replace them.
var (
	guidedDir      = guided.DefaultDir
	guidedMarker   = guided.DefaultMarker
	guidedBackupOn = func() (bool, error) {
		_, err := os.Stat(backuprun.ServicePath)
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return err == nil, err
	}
	guidedBootID = func() string { return lineOf("/proc/sys/kernel/random/boot_id") }
)

func lineOf(path string) string {
	data, _ := os.ReadFile(path)
	return strings.TrimSpace(string(data))
}

// restoreGuide leads the restore of this server; scrub removes the secret input of the present run, nil without one.
func restoreGuide(scrub func(string) string) guided.Guide {
	return guided.Guide{Dir: guidedDir, Marker: guidedMarker, MachineID: lineOf("/etc/machine-id"), BootID: guidedBootID(), Now: changeEnv.now, Scrub: scrub,
		Journal: func() (guided.Journal, error) {
			j, err := changeEnv.openJournal()
			if err != nil {
				return nil, err
			}
			return j, nil
		},
		Targets: func() ([]string, error) {
			st, err := backuptarget.Read(backupTargetsFile())
			return slices.Sorted(maps.Keys(st.Targets)), err
		},
		BackupOn: guidedBackupOn,
	}
}

// restorePending says that a guided restore is not finished. Every user can ask.
func restorePending() bool {
	_, err := os.Lstat(guidedMarker)
	return err == nil
}

// noteGuided warns when the progress of the guided restore could not be kept. The step itself goes on.
func noteGuided(c *cobra.Command, err error) {
	if err != nil {
		_, _ = fmt.Fprintf(c.ErrOrStderr(), "warning: the guided restore did not note this step: %s\n", plainText(err.Error()))
	}
}

const backupGuidedLong = "restore-host shows how far the restore of a whole host is and what comes next. Nothing is locked: each step can be\n" +
	"left out and run later, and one that fails holds back no other. The progress survives an abort, a restart and a new\n" +
	"login. It lies in " + guided.DefaultDir + ", readable by root only, holds no key and no passphrase, and is\n" +
	"never taken to another server. While a step is open, the empty file " + guided.DefaultMarker + " lets the\n" +
	"interface offer to go on; it says nothing else.\n\n" +
	"state is open, running, done, skipped, failed or waiting. waiting means that the change stands and is taken back\n" +
	"unless a new login confirms it in time. A step that was cut off is open again: run it once more, it reads its\n" +
	"entries anew and changes nothing twice. note says what became of the last run. The command below the table goes on\n" +
	"with the next step.\n\n" +
	"The way on a fresh server, after 'sudo qhost setup'. <t> is the target and <s> the snapshot:\n\n" +
	"   1. target: sudo qhost backup target add <t> <kind> [key=value]... --existing --confirm, with the key you saved\n" +
	"   2. snapshot: sudo qhost backup target snapshots <t> --confirm, then sudo qhost backup restore-host start <t> <s>\n" +
	"   3. compare: sudo qhost backup compare <t> <s> shows possible conflicts and the plan. It never locks anything\n" +
	"   4. old-server-off: switch the old server off. Two servers with the same stacks, VPN keys or SSH keys disturb\n" +
	"      each other\n" +
	"   5. packages: sudo qhost backup restore-packages <t> <s>\n" +
	"   6. recipes: sudo qhost backup restore-recipes <t> <s>, with Docker\n" +
	"   7. accounts: sudo qhost backup restore-accounts <t> <s>\n" +
	"   8. data: sudo qhost backup restore-data <t> <s>\n" +
	"   9. services: sudo qhost backup restore-services <t> <s>\n" +
	"  10. qhost: sudo qhost backup restore-qhost <t> <s>, asks for the passphrase of the old vault\n" +
	"  11. deploy: sudo qhost backup restore-deploy <t> <s>\n" +
	"  12. stacks: sudo qhost backup restore-stacks <t> <s>\n" +
	"  13. firewall: sudo qhost backup restore-firewall <t> <s>\n" +
	"  14. ssh: sudo qhost backup restore-ssh <t> <s>\n" +
	"  15. stations: sudo qhost backup restore-stations <t> <s>\n" +
	"  16. backup: sudo qhost backup enable <t> --confirm\n" +
	"  17. doctor: sudo qhost doctor\n" +
	"  18. reboot: restart the server and look at it again. A restart after the last change counts by itself\n\n" +
	"The commands of steps 5 to 15 list their entries first and change nothing. Choose with --skip and --add, then run\n" +
	"them again with --confirm; only that is noted here. Confirm steps 13 and 14 from a new login with\n" +
	"'sudo qhost host confirm <id>'. Mark steps 3, 4 and 17 with 'sudo qhost backup restore-host done <step>'.\n\n" +
	"It reads the progress as root. An agent cannot run this command."

func newBackupGuidedCommand(program *cobracli.Program) *cobra.Command {
	call := func(use, short, long string, args cobra.PositionalArgs, change func(g guided.Guide, args []string) error) *cobra.Command {
		return &cobra.Command{Use: use, Short: short, Long: long, Args: args, RunE: func(c *cobra.Command, args []string) error {
			return runGuided(c, program, func(g guided.Guide) error { return change(g, args) })
		}}
	}
	group := call("restore-host", "Show how far the restore of a whole host is and what comes next (needs root)", backupGuidedLong, cobra.NoArgs,
		func(guided.Guide, []string) error { return nil })
	group.AddCommand(
		call("start <target> <snapshot>", "Start the guided restore of this server from a snapshot (needs root)",
			"start notes the backup target and the snapshot this server is restored from and shows the steps. It restores nothing.\n"+
				"The same snapshot again keeps the progress. For another one discard the progress first. An agent cannot run it.",
			cobra.ExactArgs(2), func(g guided.Guide, args []string) error { return g.Start(args[0], args[1]) }),
		call("skip <step>...", "Leave out steps of the guided restore (needs root)",
			"skip marks steps as left out, so the restore goes on with the next one. Run the command of a step at any time to do\n"+
				"it after all. An agent cannot run it.",
			cobra.MinimumNArgs(1), func(g guided.Guide, args []string) error { return g.Skip(stepIDs(args)...) }),
		newBackupGuidedDoneCommand(program),
		newBackupGuidedDiscardCommand(program))
	return group
}

func newBackupGuidedDoneCommand(program *cobracli.Program) *cobra.Command {
	var plan hostrestore.Selection
	cmd := &cobra.Command{
		Use:   "done <step>...",
		Short: "Mark steps of the guided restore as done that only you can tell about (needs root)",
		Long: "done marks compare, old-server-off, doctor or reboot as done. Every other step is done once its command ran with\n" +
			"--confirm.\n\n" +
			"With the step compare alone, --skip and --add keep your choice in the plan: parts to leave out and parts to take\n" +
			"although the plan leaves them out, each by its id. The interface presets the entries of the later steps with it. The\n" +
			"commands of the steps take --skip and --add of their own. An agent cannot run it.",
		Args: cobra.MinimumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			ids := stepIDs(args)
			alone := len(ids) == 1 && ids[0] == guided.StepCompare
			if !alone && len(plan.Skip)+len(plan.Add) > 0 {
				return usageFailure("--skip and --add belong to the step compare alone", "Run it with 'done compare'.")
			}
			return runGuided(c, program, func(g guided.Guide) error {
				if alone {
					return g.Compared(plan)
				}
				return g.Finish(ids...)
			})
		},
	}
	cmd.Flags().StringArrayVar(&plan.Skip, "skip", nil, "leave out the part of the plan with this id (repeatable)")
	cmd.Flags().StringArrayVar(&plan.Add, "add", nil, "take the part of the plan with this id although it is left out by default (repeatable)")
	return cmd
}

func newBackupGuidedDiscardCommand(program *cobracli.Program) *cobra.Command {
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "discard",
		Short: "Forget the progress of the guided restore (needs root)",
		Long: "discard deletes the progress of the guided restore, also one that is damaged or comes from another server. Nothing\n" +
			"that was restored changes, and a new start reads every step again. A change of the firewall or of SSH that waits for\n" +
			"its confirmation still waits. Without --confirm it stops with exit code 2. An agent cannot run it.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := requireRoot("backup restore-host discard"); err != nil {
				return err
			}
			const question = "What was restored stays, and a new start reads every step again. Delete the progress of the guided restore on this host?"
			nothingToShow := func() error { return nil }
			return clitext.ConsentOf(program, gate).Change(c.ErrOrStderr(), question, nothingToShow, func() error {
				if err := restoreGuide(nil).Discard(); err != nil {
					return guidedFailure(err)
				}
				return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{{Name: "discarded", Value: true}}})
			})
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

func stepIDs(args []string) []guided.ID {
	ids := make([]guided.ID, len(args))
	for i, a := range args {
		ids[i] = guided.ID(a)
	}
	return ids
}

// runGuided makes a change of the progress and shows it.
func runGuided(c *cobra.Command, program *cobracli.Program, change func(guided.Guide) error) error {
	if err := requireRoot("backup restore-host"); err != nil {
		return err
	}
	g := restoreGuide(nil)
	if err := change(g); err != nil {
		return guidedFailure(err)
	}
	v, err := g.Read()
	if err != nil {
		return guidedFailure(err)
	}
	return printGuided(c, program, v)
}

func guidedFailure(err error) error {
	const discard = "Forget the progress with 'sudo qhost backup restore-host discard --confirm', then start again. What is restored stays."
	var arg *hostchange.ArgumentError
	switch {
	case errors.As(err, &arg):
		return usageFailure(arg.Error(), "Run 'sudo qhost backup restore-host' for the steps and 'qhost backup target list' for the targets.")
	case errors.Is(err, guided.ErrUnusable):
		return &cli.Failure{Code: output.CodeConfigInvalid, Message: err.Error(), Cause: err, NextStep: discard}
	case errors.Is(err, guided.ErrOtherSnapshot):
		return &cli.Failure{Code: output.CodeRuntime, Message: err.Error(), Cause: err, NextStep: "Go on with it, see 'sudo qhost backup restore-host'. Or: " + discard}
	case errors.Is(err, guided.ErrNotStarted):
		return &cli.Failure{Code: output.CodeNotFound, Message: err.Error(), Cause: err,
			NextStep: "Start it with 'sudo qhost backup restore-host start <target> <snapshot>'."}
	}
	return &cli.Failure{Code: output.CodeRuntime, Message: "the progress of the guided restore could not be read or kept: " + err.Error(), Cause: err,
		NextStep: "Fix what the message names, then run the command again."}
}

// printGuided prints the whole view for a program and a table with the next step below for a person.
func printGuided(c *cobra.Command, program *cobracli.Program, v guided.View) error {
	if f := program.Format(); f != output.FormatTable && f != output.FormatCompact {
		data, err := json.Marshal(v)
		if err != nil {
			return err
		}
		var all map[string]any
		if err := json.Unmarshal(data, &all); err != nil {
			return err
		}
		var fields []output.Field
		for _, name := range []string{"target", "snapshot", "started", "next", "steps"} {
			fields = append(fields, output.Field{Name: name, Value: all[name]})
		}
		return output.Encode(c.OutOrStdout(), f, output.Object{Fields: fields})
	}
	rows := make([]output.Row, len(v.Steps))
	for i, s := range v.Steps {
		rows[i] = output.Row{"step": string(s.ID), "title": s.Title, "state": string(s.State), "note": guidedNote(s)}
	}
	err := output.Encode(c.OutOrStdout(), program.Format(), output.Collection{Columns: []string{"step", "title", "state", "note"}, Rows: rows})
	if err != nil {
		return err
	}
	w := c.ErrOrStderr()
	if v.Snapshot != "" {
		_, _ = fmt.Fprintf(w, "Snapshot %s of the target %s.\n", v.Snapshot, v.Target)
	}
	next, ok := v.Step(v.Next)
	if !ok {
		return nil
	}
	_, _ = fmt.Fprintf(w, "Next is %s:\n", next.ID)
	for _, line := range next.Commands {
		_, _ = fmt.Fprintf(w, "  %s\n", plainText(line))
	}
	return nil
}

var guidedCauses = map[guided.Cause]string{
	guided.Interrupted: "cut off while it ran, run it again",
	guided.Overdue:     "the time to confirm is over, it is taken back now",
	guided.TakenBack:   "its change was taken back, run it again",
	guided.Unknown:     "its change is no longer in the journal, run it again to see what is left",
	guided.TargetGone:  "the target of this restore is not connected any more",
	guided.Unfinished:  "its change did not finish and cannot be confirmed, the host takes it back",
}

// guidedNote says in a few words what to know about a step.
func guidedNote(s guided.StepView) string {
	var notes []string
	if s.State == guided.Waiting && s.Cause == "" {
		notes = append(notes, "confirm it from a new login until "+s.RevertAt.UTC().Format(time.RFC3339))
	}
	if text := guidedCauses[s.Cause]; text != "" {
		if s.Cause == guided.Unfinished {
			text += " at " + s.RevertAt.UTC().Format(time.RFC3339)
		}
		notes = append(notes, text)
	}
	if s.Error != "" {
		notes = append(notes, s.Error)
	}
	if n := s.Counts; n != (guided.Counts{}) {
		text := fmt.Sprintf("%d applied, %d present, %d skipped", n.Applied, n.Present, n.Skipped)
		if n.Missed > 0 {
			text += fmt.Sprintf(" (%d although chosen)", n.Missed)
		}
		notes = append(notes, text)
	}
	if s.State == guided.Open && len(s.Before) > 0 {
		before := make([]string, len(s.Before))
		for i, id := range s.Before {
			before[i] = string(id)
		}
		notes = append(notes, "builds on "+strings.Join(before, ", "))
	}
	return plainText(strings.Join(notes, ". "))
}
