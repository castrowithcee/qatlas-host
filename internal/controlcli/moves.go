package controlcli

import (
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// moveHelp ends the long help of every command about a move.
const moveHelp = "\n\nThe control station keeps the move with what became of each stack, but no key and no archive. It needs the purpose area\n" +
	"control ('sudo qhost area on control'). The action log ('qhost audit') names the command and the id this host has on the\n" +
	"source. An administrator in the group qhost needs no sudo." + ownHelp

func newMoveCommand(program *cobracli.Program, env Env) *cobra.Command {
	group := &cobra.Command{
		Use:   "move",
		Short: "Move several stacks from one coupled host to another, one after the other",
		Long: "move leads several stacks from a source host to a target host, each with a handover of its own as in 'qhost control\n" +
			"handover', strictly one after the other. An administrator approves the export, the import and the removal of each stack\n" +
			"on the host concerned; the move goes on by itself as soon as that happened. When a stack fails or a proposal is\n" +
			"rejected, the source starts it again and the next one begins. A host that does not answer is no failure: the move waits\n" +
			"for it. The host service goes on in the background, also after a restart; your own control station has no service, so\n" +
			"there the move goes on only while 'start' or 'continue' runs.\n" +
			"'qhost control handover preview' compares the stacks with the target first. See 'qhost help stack-move'.",
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	group.AddCommand(newMoveStartCommand(program, env), newMoveListCommand(program, env),
		moveCommand(program, env, control.ControlMoveShowCommand, cobra.Command{Use: "show <id>",
			Short: "Show how a move stands, stack by stack",
			Long: "show tells what the control station knows and asks no host. step is waiting (for the stacks before it), check, start,\n" +
				"approve-export, export, transfer, approve-import, import, approve-removal, removal, back (the source gets the stack back)\n" +
				"or over, and on the host it happens on: with an approve- step an administrator there decides. result is moved, stays (on\n" +
				"the source, as it ran before), decide (an administrator has to look where the stack runs) or not-begun, and reason says\n" +
				"why. code and message say why the last try did not succeed; it is repeated. todo names what is left to do outside of\n" +
				"qhost for a stack that moved, such as its DNS records." + moveHelp}),
		moveCommand(program, env, control.ControlMoveContinueCommand, cobra.Command{Use: "continue <id>",
			Short: "Go on with a move",
			Long: "continue goes on with a move. Your own control station does so until the move is over or --wait is up, and Ctrl-C stops\n" +
				"it without harm: the next continue goes on where it stopped, and no stack ever gets a second handover. The host service\n" +
				"goes on by itself; there the command only makes it look at once, and --wait follows it for at most that long. When the\n" +
				"move is over and a stack did not move, the command fails." + moveHelp}),
		moveCommand(program, env, control.ControlMoveCancelCommand, cobra.Command{Use: "cancel <id>",
			Short: "Cancel a move: the current stack goes back, no other begins",
			Long: "cancel begins no other stack and ends the handover of the current one, after which the source starts it again when it ran\n" +
				"before. A stack that the target imports already is led to its end instead, since it would run on both hosts. Stacks that\n" +
				"moved stay on the target. --wait is that of continue." + moveHelp}))
	return group
}

func newMoveStartCommand(program *cobracli.Program, env Env) *cobra.Command {
	var a control.ControlMovePreviewArgs
	var engine, targetEngine string
	var wait time.Duration
	c := &cobra.Command{Use: "start <stack>...", Args: cobra.MinimumNArgs(1),
		Short: "Begin to move several stacks from one coupled host to another",
		Long: "start keeps the move of up to 30 stacks, in the order given, and begins with the first. Both hosts must have given this\n" +
			"host the role propose, run qhost " + control.StationMovePreviewSince + " or newer and answer now. What 'qhost control handover preview' finds does not\n" +
			"stop it, but a stack that the move check of the source blocks stays there. Nothing changes on a host until an\n" +
			"administrator there approves. --engine and --to-engine are those of the preview. The output names the id.\n" +
			"--wait is that of 'qhost control move continue'." + moveHelp}
	c.RunE = func(c *cobra.Command, args []string) error {
		b, err := env.openMove(c, "start", a.Source, a.Target)
		if err != nil {
			return err
		}
		defer b.Close()
		call := a
		if call.Stacks, err = moveSelection(c, b, a.Source, args, engine, targetEngine); err != nil {
			return err
		}
		var m control.ControlMove
		if err := b.Run(c.Context(), control.ControlMoveTimeout, control.ControlMoveStartCommand, call, &m); err != nil {
			return handoverFailure(b, err, a.Source)
		}
		return ledMove(c, program, b, control.ControlMoveStartCommand, m, wait)
	}
	addHandoverHosts(c, &a.Source, &engine, &a.Target, &targetEngine)
	addMoveWait(c, &wait)
	return c
}

func addMoveWait(c *cobra.Command, wait *time.Duration) {
	c.Flags().DurationVar(wait, "wait", 0, "follow the move for at most this long, such as 2h (default: not at all with the host service, to the end with your own control station)")
}

func newMoveListCommand(program *cobracli.Program, env Env) *cobra.Command {
	return &cobra.Command{Use: "list", Args: cobra.NoArgs,
		Short: "List the moves of stacks between coupled hosts, the newest first",
		Long: "list shows the last 20 moves: state is running, cancelling or done, moved, stays, decide and open count the stacks. It asks\n" +
			"no host." + moveHelp,
		RunE: func(c *cobra.Command, _ []string) error {
			b, err := env.openMove(c, "list", "-", "-")
			if err != nil {
				return err
			}
			defer b.Close()
			var res control.ControlMoveList
			if err := b.Run(c.Context(), control.ControlMoveTimeout, control.ControlMoveListCommand, struct{}{}, &res); err != nil {
				return moveFailure(b, err)
			}
			return output.Encode(c.OutOrStdout(), program.Format(), moveList(program.Format(), res.Moves))
		}}
}

// moveCommand completes c, which asks the backend command about the move its argument names.
func moveCommand(program *cobracli.Program, env Env, command string, c cobra.Command) *cobra.Command {
	var wait time.Duration
	c.Args = cobra.ExactArgs(1)
	c.RunE = func(c *cobra.Command, args []string) error {
		if !control.ValidMoveID(args[0]) {
			return clitext.UsageFailure("this is not the id of a move: "+clitext.Plain(args[0]), "'qhost control move list' shows the ids.")
		}
		b, err := env.openMove(c, c.Name(), "-", "-")
		if err != nil {
			return err
		}
		defer b.Close()
		var m control.ControlMove
		if err := b.Run(c.Context(), control.ControlMoveTimeout, command, control.ControlMoveArgs{ID: args[0]}, &m); err != nil {
			return moveFailure(b, err)
		}
		return ledMove(c, program, b, command, m, wait)
	}
	if command != control.ControlMoveShowCommand {
		addMoveWait(&c, &wait)
	}
	return &c
}

// openMove opens the backend for a command about a move from source to target.
func (e Env) openMove(c *cobra.Command, name, source, target string) (Backend, error) {
	return e.openCoupled(c, "move "+name, "-", func() error {
		wait, _ := c.Flags().GetDuration("wait")
		switch {
		case source == "" || target == "":
			return clitext.UsageFailure("--from and --to are required", "List the coupled hosts with 'qhost control hosts' and give the names of two.")
		case wait < 0:
			return clitext.UsageFailure("--wait must not be negative", "Give a time such as 2h.")
		}
		return nil
	})
}

// moveSelection are the stacks called names with their engines, as for the start of a handover.
func moveSelection(c *cobra.Command, b Backend, source string, names []string, engine, targetEngine string) ([]control.ControlMoveStack, error) {
	var out []control.ControlMoveStack
	for _, stack := range names {
		from, err := stackEngine(c.Context(), b, source, stack, engine)
		if err != nil {
			return nil, err
		}
		to := targetEngine
		if to == "" {
			to = from
		}
		out = append(out, control.ControlMoveStack{Stack: stack, SourceEngine: from, TargetEngine: to})
	}
	return out, nil
}

// moveFailure is handoverFailure with the next step for an id nobody knows.
func moveFailure(b Backend, err error) error {
	var remote *control.Error
	if errors.As(err, &remote) && remote.Code == control.CodeNotFound {
		return &cli.Failure{Code: output.CodeNotFound, Message: clitext.Plain(remote.Message), NextStep: "'qhost control move list' shows the ids.", Cause: err}
	}
	return handoverFailure(b, err, "-")
}

// ledMove follows m after command, writes how it stands then and what a person has to do, and fails when command led the
// move to its end and a stack did not move.
func ledMove(c *cobra.Command, program *cobracli.Program, b Backend, command string, m control.ControlMove, wait time.Duration) error {
	reads := command == control.ControlMoveShowCommand
	var late error
	if !reads {
		m, late = followMove(c, b, m, wait)
	}
	if err := output.Encode(c.OutOrStdout(), program.Format(), moveObject(program.Format(), m)); err != nil || late != nil {
		return errors.Join(err, late)
	}
	for _, line := range moveAdvice(b, m) {
		_, _ = fmt.Fprintln(c.ErrOrStderr(), clitext.Plain(line))
	}
	if reads || m.State != control.MoveOver || command == control.ControlMoveCancelCommand {
		return nil
	}
	var left []string
	for _, st := range m.Stacks {
		if st.Result != control.MoveResultMoved {
			left = append(left, st.Stack)
		}
	}
	if len(left) == 0 {
		return nil
	}
	return &cli.Failure{Code: output.CodeRuntime, Message: "the move is over, and did not move: " + strings.Join(left, ", "),
		NextStep: "Correct the cause named for each stack, then begin again with 'qhost control move start'."}
}

// followMove stays with m until it is over: with the own station, whose move only goes on so, or for wait. It says on
// standard error what each stack comes to.
func followMove(c *cobra.Command, b Backend, m control.ControlMove, wait time.Duration) (control.ControlMove, error) {
	if m.State == control.MoveOver || !b.Own() && wait == 0 {
		return m, nil
	}
	command := control.ControlMoveShowCommand
	if b.Own() {
		command = control.ControlMoveContinueCommand
		_, _ = fmt.Fprintln(c.ErrOrStderr(), "Your own control station has no service, so the move goes on only while this command runs. When it ends early, go on with '"+moveLine("continue", m)+"'.")
	}
	end, pause := time.Now().Add(wait), handoverPauseMin
	told := map[string]string{}
	for {
		tellMove(c.ErrOrStderr(), m, told)
		if m.State == control.MoveOver {
			return m, nil
		}
		if wait > 0 && !time.Now().Before(end) {
			return m, &cli.Failure{Code: output.CodeTimeout, Message: "the time of --wait is up; the move is not over", NextStep: "Go on with '" + moveLine("continue", m) + "'."}
		}
		if err := handoverPause(c.Context(), pause); err != nil {
			return m, b.Failure(err)
		}
		var now control.ControlMove
		if err := b.Run(c.Context(), control.ControlMoveTimeout, command, control.ControlMoveArgs{ID: m.ID}, &now); err != nil {
			return m, moveFailure(b, err)
		}
		if pause = min(2*pause, handoverPauseMax); !reflect.DeepEqual(now, m) {
			pause = handoverPauseMin
		}
		m = now
	}
}

// tellMove writes what changed since told, with what is left to do for a stack that just moved.
func tellMove(w io.Writer, m control.ControlMove, told map[string]string) {
	for _, st := range m.Stacks {
		key, now := st.Stack+" "+st.SourceEngine, moveStackText(m, st)
		if now == told[key] || st.Step == control.MoveStepWaiting {
			continue
		}
		told[key] = now
		_, _ = fmt.Fprintln(w, clitext.Plain(st.Stack+": "+now))
		for _, t := range st.Todo {
			_, _ = fmt.Fprintln(w, clitext.Plain(st.Stack+": "+moveTodoText(m, t)))
		}
	}
}

// moveLine is the command called name for m.
func moveLine(name string, m control.ControlMove) string {
	return "qhost control move " + name + " " + m.ID
}
