package cli

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/hostrestore"
)

const backupRestoreStacksLong = "restore-stacks brings the data of the stacks back from a snapshot, one stack after the other, each as\n" +
	"restore-stack does: its data folders, its volumes and its database dumps, then it starts the stack. Bind the\n" +
	"sources first with restore-deploy. Each stack that a deploy service of this server has is an entry.\n\n" +
	"Taken by default are the stacks that are stopped or were never deployed here. A stack that runs is left out\n" +
	"unless you name it with --add, because its data here is REPLACED; so a second run touches nothing that is back.\n" +
	"A stack of the old server that no deploy service here has is named.\n\n" +
	"After your yes it runs the action backup.restore-stacks as root and reports each stack as applied or skipped\n" +
	"with the reason. --confirm skips the question; where nobody can\n" +
	"answer, it changes nothing (exit code 2). A stack that fails stays\n" +
	"stopped and does not hold back the others. 'qhost backup restore-stack' restores a single one.\n\n" +
	"The files keep the numbers of their owners from the old server, since the containers run with them.\n\n" +
	"--skip and --add take the id of an entry and can be repeated. The snapshot counts as foreign input; an agent\n" +
	"cannot run this command."

func newBackupRestoreStacksCommand(program *cobracli.Program) *cobra.Command {
	return newRestoreStepCommand(program, "restore-stacks", "Bring the data of the stopped stacks back from a snapshot and start them, one after the other (needs root)",
		backupRestoreStacksLong, hostchange.ActionBackupRestoreStacks, stacksStep)
}

func stacksStep(ctx context.Context, target, snapshot string) ([]hostrestore.Entry, error) {
	rec, err := compareRecord(ctx, target, snapshot)
	if err != nil {
		return nil, err
	}
	old, err := hostrestore.Description(rec)
	if err != nil {
		return nil, err
	}
	targets, err := folders.engineTargets()
	if err != nil {
		return nil, err
	}
	var here []hostrestore.StackHere
	var open []string
	for _, a := range askEngines(ctx, targets) {
		if a.err != nil {
			open = append(open, uncheckedText(a))
			continue
		}
		here = append(here, stacksOf(a)...)
	}
	return hostrestore.Stacks(old, here, open), nil
}

// stacksOf are the stacks an engine can restore: not those that left their source or whose name another one has.
func stacksOf(a engineAnswer) []hostrestore.StackHere {
	var out []hostrestore.StackHere
	for i, s := range a.status.Engine.Stacks {
		if s.Removed || !control.Primary(a.status.Engine.Stacks, i) {
			continue
		}
		out = append(out, hostrestore.StackHere{Engine: a.engine(), Name: s.Name, Waits: s.Stopped != nil || s.StoppedOutside.AsAWhole() || s.Deployed == ""})
	}
	return out
}
