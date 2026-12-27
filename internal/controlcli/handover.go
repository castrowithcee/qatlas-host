package controlcli

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// handoverHelp ends the long help of every command about a handover that began.
const handoverHelp = "\n\n--id, --from and --to are those of 'qhost control handover start', --engine and --to-engine as well when they were\n" +
	"given there. This host keeps nothing of a handover: it asks both hosts each time, so any of its administrators can go on\n" +
	"at any time with these values. Both hosts must have given this host the role propose, and it needs the purpose area\n" +
	"control ('sudo qhost area on control'). The action log ('qhost audit') names the command and the id this host has on the\n" +
	"source. An administrator in the group qhost needs no sudo." + ownHelp

func newHandoverCommand(program *cobracli.Program, env Env) *cobra.Command {
	group := &cobra.Command{
		Use:   "handover",
		Short: "Move a stack from one coupled host to another; an administrator of each host approves every step",
		Long: "handover leads the move of a stack from a source host to a target host, both coupled to this host as a control station.\n" +
			"The target makes a key for this one move, the source encrypts the stack for it, and this host passes the archive on\n" +
			"through its memory without being able to read it. Three steps are proposals that an administrator approves on the host:\n" +
			"the export on the source, which stops the stack there, the import on the target and, once the stack runs on the target,\n" +
			"its removal from the source. preview compares several stacks with the target first, start begins, continue does the next step, show tells how it stands and cancel ends it. When\n" +
			"a step fails, is rejected or expires, the source starts the stack again, but never while it may run on the target.\n" +
			"See 'qhost help stack-move'.",
		RunE: func(c *cobra.Command, _ []string) error { return c.Help() },
	}
	group.AddCommand(newHandoverPreviewCommand(program, env), newHandoverStartCommand(program, env), newHandoverContinueCommand(program, env),
		handoverCommand(program, env, control.ControlHandoverShowCommand, cobra.Command{Use: "show",
			Short: "Show how a handover stands on both hosts and what it needs next",
			Long: "show asks both hosts and changes nothing. source_state and target_state are the states of both sides; next is approve (an\n" +
				"administrator of the host on decides on a proposal), wait (that host works, or the archive is on its way), transfer,\n" +
				"propose-import, propose-removal or end (the next 'qhost control handover continue' does it), retry (a host did not\n" +
				"answer), cancel (it cannot go on), decide (an administrator has to look where the stack runs) or done." + handoverHelp}),
		handoverCommand(program, env, control.ControlHandoverCancelCommand, cobra.Command{Use: "cancel",
			Short: "End a handover; the source starts the stack again when it ran before",
			Long: "cancel ends the handover on the target first, which makes an import impossible, then on the source, which deletes the\n" +
				"archive and starts the stack again when it ran before the export. When the import runs or succeeded, or the target does\n" +
				"not answer and may have the whole archive, the source is left as it is: the stack would run on both hosts. It can be\n" +
				"repeated." + handoverHelp}))
	return group
}

func newHandoverStartCommand(program *cobracli.Program, env Env) *cobra.Command {
	var a control.ControlHandoverStartArgs
	c := &cobra.Command{Use: "start <stack>", Args: cobra.ExactArgs(1),
		Short: "Begin the move of a stack from one coupled host to another",
		Long: "start has the host --to make a key for the move and proposes the export of <stack> to the host --from, both named as\n" +
			"'qhost control hosts' shows them. Nothing changes until an administrator of --from approves; then the stack stops there\n" +
			"and stays stopped until the handover ends. The output names the id, and standard error the command that goes on. A\n" +
			"handover expires after 48 hours.\n" +
			"--engine is the engine of the stack on the source; without it the system engine is meant when it has the stack or no\n" +
			"engine has it. --to-engine is the one on the target, by default of the same name. A stack of the system engine goes only\n" +
			"into a system engine, one of a rootless engine only into a rootless engine." + handoverHelp}
	c.RunE = func(c *cobra.Command, args []string) error {
		a.Stack = args[0]
		b, err := env.openHandover(c, "start", a.Source, a.Target, "", false)
		if err != nil {
			return err
		}
		defer b.Close()
		start := a
		if start.SourceEngine, err = stackEngine(c.Context(), b, a.Source, a.Stack, a.SourceEngine); err != nil {
			return err
		}
		start.TargetEngine = cmp.Or(a.TargetEngine, start.SourceEngine)
		var st control.ControlHandover
		if err := b.Run(c.Context(), control.ControlHandoverTimeout, control.ControlHandoverStartCommand, start, &st); err != nil {
			return handoverFailure(b, err, a.Source)
		}
		known := control.ControlHandoverArgs{ID: st.ID, Source: a.Source, SourceEngine: start.SourceEngine, Target: a.Target, TargetEngine: start.TargetEngine}
		return showHandover(c, program, b, control.ControlHandoverStartCommand, known, st)
	}
	addHandoverHosts(c, &a.Source, &a.SourceEngine, &a.Target, &a.TargetEngine)
	return c
}

func newHandoverContinueCommand(program *cobracli.Program, env Env) *cobra.Command {
	var wait time.Duration
	c := handoverStep(program, env, control.ControlHandoverContinueCommand, cobra.Command{Use: "continue",
		Short: "Do the next step of a handover, if one is possible now",
		Long: "continue asks both hosts and does the one step their states allow: it starts the transfer of the archive, proposes the\n" +
			"import, or hands the receipt of the target to the source and proposes the removal. After a failure, a rejection or an\n" +
			"expiry it ends the handover, the target first. Where a proposal waits for an administrator it only says so. It can be\n" +
			"repeated at any time, also after an answer was lost or this host was restarted: the transfer goes on where it stopped.\n" +
			"The host service transfers in the background and ends that with itself; a second call starts no second transfer. Your\n" +
			"own control station has no service: there the transfer runs as long as the command runs.\n" +
			"--wait goes on with every step until a proposal waits for an administrator, the handover is over or the time is up,\n" +
			"and shows the progress on standard error. When the handover ended without moving the stack, the command fails." + handoverHelp}, &wait)
	c.Flags().DurationVar(&wait, "wait", 0, "go on until an approval is missing or the handover is over, for at most this long, such as 30m")
	return c
}

func handoverCommand(program *cobracli.Program, env Env, command string, c cobra.Command) *cobra.Command {
	return handoverStep(program, env, command, c, new(time.Duration))
}

// handoverStep completes c, which asks the backend command about the handover its flags name and then follows it for wait.
func handoverStep(program *cobracli.Program, env Env, command string, c cobra.Command, wait *time.Duration) *cobra.Command {
	var a control.ControlHandoverArgs
	c.Args = cobra.NoArgs
	c.RunE = func(c *cobra.Command, _ []string) error {
		if *wait < 0 {
			return clitext.UsageFailure("--wait must not be negative", "Give a time such as 30m.")
		}
		b, err := env.openHandover(c, c.Name(), a.Source, a.Target, a.ID, true)
		if err != nil {
			return err
		}
		defer b.Close()
		var st control.ControlHandover
		if err := b.Run(c.Context(), control.ControlHandoverTimeout, command, a, &st); err != nil {
			return handoverFailure(b, err, a.Source)
		}
		if command == control.ControlHandoverContinueCommand {
			if st, err = followHandover(c, b, a, st, *wait); err != nil {
				return errors.Join(output.Encode(c.OutOrStdout(), program.Format(), handoverObject(program.Format(), st)), err)
			}
		}
		return showHandover(c, program, b, command, a, st)
	}
	addHandoverHosts(&c, &a.Source, &a.SourceEngine, &a.Target, &a.TargetEngine)
	c.Flags().StringVar(&a.ID, "id", "", "id of the handover, as 'qhost control handover start' showed it (required)")
	return &c
}

func addHandoverHosts(c *cobra.Command, source, sourceEngine, target, targetEngine *string) {
	c.Flags().StringVar(source, "from", "", "name of the coupled host that gives the stack away, as 'qhost control hosts' shows it (required)")
	c.Flags().StringVar(target, "to", "", "name of the coupled host that takes the stack (required)")
	c.Flags().StringVar(sourceEngine, "engine", "", "Docker engine of the stack on --from: "+engineIDs+" (default: "+control.EngineSystem+")")
	c.Flags().StringVar(targetEngine, "to-engine", "", "Docker engine on --to that takes the stack (default: the same as --engine)")
}

// openHandover opens the backend for a command about a handover between two coupled hosts.
func (e Env) openHandover(c *cobra.Command, name, source, target, id string, needsID bool) (Backend, error) {
	return e.openCoupled(c, "handover "+name, cmp.Or(source, target, "-"), func() error {
		switch {
		case source == "" || target == "":
			return clitext.UsageFailure("--from and --to are required", "List the coupled hosts with 'qhost control hosts' and give the names of two.")
		case needsID && id == "":
			return clitext.UsageFailure("--id is required", "'qhost control handover start' shows it, and 'qhost stack handover list' on either host as well.")
		}
		return nil
	})
}

// showHandover writes how the handover stands, then what a person has to do, or fails when command did not do its part.
func showHandover(c *cobra.Command, program *cobracli.Program, b Backend, command string, a control.ControlHandoverArgs, st control.ControlHandover) error {
	if err := output.Encode(c.OutOrStdout(), program.Format(), handoverObject(program.Format(), st)); err != nil {
		return err
	}
	if err := handoverOutcome(b, command, a, st); err != nil {
		return err
	}
	if advice := handoverAdvice(a, st); advice != "" {
		_, _ = fmt.Fprintln(c.ErrOrStderr(), advice)
	}
	return nil
}

func handoverObject(format output.Format, st control.ControlHandover) output.Object {
	text := func(s string) string { return clitext.Text(format, s) }
	expires := ""
	if st.Expires != nil {
		expires = clitext.Time(*st.Expires)
	}
	on := st.On
	switch on {
	case control.HandoverSource:
		on = st.Source.Host
	case control.HandoverTarget:
		on = st.Target.Host
	}
	return output.Object{Fields: []output.Field{{Name: "id", Value: text(st.ID)},
		{Name: "source", Value: text(st.Source.Host)}, {Name: "source_engine", Value: text(st.Source.Engine)}, {Name: "source_state", Value: text(stateOr(st.Source))},
		{Name: "target", Value: text(st.Target.Host)}, {Name: "target_engine", Value: text(st.Target.Engine)}, {Name: "target_state", Value: text(stateOr(st.Target))},
		{Name: "next", Value: text(st.Next)}, {Name: "on", Value: text(on)}, {Name: "reason", Value: text(st.Reason)},
		{Name: "fingerprint", Value: text(st.Fingerprint)}, {Name: "sha256", Value: text(st.SHA256)}, {Name: "size", Value: st.Size}, {Name: "received", Value: st.Received},
		{Name: "transferring", Value: st.Transferring}, {Name: "expires", Value: expires}, {Name: "code", Value: text(st.Code)}, {Name: "message", Value: text(st.Message)}}}
}

// stateOr is the state of a side, or that its host gave no answer.
func stateOr(s control.ControlHandoverSide) string { return cmp.Or(s.State, notAvailable) }

var plainWord = regexp.MustCompile(`^[A-Za-z0-9._:@-]+$`)

// shellWord is s as one word of a shell.
func shellWord(s string) string {
	if plainWord.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(clitext.Plain(s), "'", `'\''`) + "'"
}

// handoverLine is the command called name for the handover a.
func handoverLine(name string, a control.ControlHandoverArgs) string {
	line := "qhost control handover " + name + " --id " + a.ID + " --from " + shellWord(a.Source) + " --to " + shellWord(a.Target)
	if a.SourceEngine != "" && a.SourceEngine != control.EngineSystem {
		line += " --engine " + shellWord(a.SourceEngine)
	}
	if a.TargetEngine != "" && a.TargetEngine != cmp.Or(a.SourceEngine, control.EngineSystem) {
		line += " --to-engine " + shellWord(a.TargetEngine)
	}
	return line
}
