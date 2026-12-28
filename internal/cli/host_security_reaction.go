package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/host/breakin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/tools"
)

// readReactionSetting reads the setting of the automatic reaction; tests replace it.
var readReactionSetting = func() (breakin.Setting, error) { return breakin.ReadSetting(breakin.SettingFile, 0) }

func init() {
	tools.Register("host.security.reaction", func(context.Context, json.RawMessage) (json.RawMessage, error) {
		res, err := reactionShow()
		return encodeResult(res, err)
	})
}

func newHostSecurityReactionCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	group := &cobra.Command{
		Use:   "reaction",
		Short: "Show or switch the automatic reaction to a suspicion of a break-in",
		Long: "The automatic reaction is off until an administrator switches it on. With it on, Qatlas Host answers a suspicion of a\n" +
			"break-in after a login over SSH at once and without asking: it ends exactly that login and blocks its address for a\n" +
			"while through CrowdSec or fail2ban. The block ends by itself, and 'sudo qhost host undo' lifts it before. An address\n" +
			"marked as known and the addresses of the host itself are never hit, and there are at most 10 reactions in an hour,\n" +
			"after that only messages and proposals. Accounts and SSH keys stay as they are until a person decides. The event\n" +
			"break-in-reaction tells the channels of the host what was done.\n" +
			"It can lock out an administrator too, for example after many mistyped passwords. Mark your own addresses first with\n" +
			"'sudo qhost host security known <address>'. show needs no sudo for an administrator in the group qhost, on and off do.",
	}
	group.AddCommand(&cobra.Command{
		Use:   "show",
		Short: "Show whether the automatic reaction is on and how long it blocks an address",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			res, err := reactionShow()
			if err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), res)
		},
	}, newReactionOnCommand(program, secrets), newReactionOffCommand(program, secrets))
	return group
}

func newReactionOnCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	var duration string
	cmd := &cobra.Command{
		Use:   "on [--duration <time>]",
		Short: "Switch the automatic reaction on or change how long it blocks an address (needs root)",
		Long: "on lets Qatlas Host end the login of a suspicion and block its address without asking. --duration is how long an address is\n" +
			"blocked: a number with the unit s, m or h, from 1m to 24h. Without it the time stays as it was set before, at first 1 hour.\n" +
			"It says what Qatlas Host then does by itself and asks; --confirm skips the question. The change is a journal entry that\n" +
			"'sudo qhost host undo' takes back.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := requireRoot("host security reaction on"); err != nil {
				return err
			}
			set, err := readReactionSetting()
			if err != nil {
				return reactionUnreadable(err)
			}
			set.On = true
			if duration != "" {
				if set.BlockTime, err = recipe.ParseDuration(duration); err != nil || breakin.CheckBlockTime(set.BlockTime) != nil {
					return usageFailure(fmt.Sprintf("%q is not how long an address can be blocked", duration), "Give a number with the unit s, m or h, from 1m to 24h, such as 2h.")
				}
			}
			return applyChange(c, program, secrets, clitext.ConsentOf(program, gate), hostChange{args: hostchange.SecurityReactionArgs(set),
				question: "Let Qatlas Host end suspicious logins and block their addresses without asking, which can lock you out too?"})
		},
	}
	cmd.Flags().StringVar(&duration, "duration", "", "how long an address is blocked, from 1m to 24h (at first 1h)")
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

func newReactionOffCommand(program *cobracli.Program, secrets *redact.Redactor) *cobra.Command {
	var gate *cobracli.Gate
	cmd := &cobra.Command{
		Use:   "off",
		Short: "Switch the automatic reaction off (needs root)",
		Long: "off lets Qatlas Host only report a suspicion and propose what to do. Blocks that stand end at their time. It asks; --confirm\n" +
			"skips the question. The change is a journal entry that 'sudo qhost host undo' takes back.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := requireRoot("host security reaction off"); err != nil {
				return err
			}
			return applyChange(c, program, secrets, clitext.ConsentOf(program, gate), hostChange{args: hostchange.SecurityReactionArgs(breakin.Setting{}),
				question: "Switch the automatic reaction off?"})
		},
	}
	gate = program.AddGate(cmd, cobracli.Gates{Change: true})
	return cmd
}

func reactionShow() (output.Object, error) {
	set, err := readReactionSetting()
	if err != nil {
		return output.Object{}, reactionUnreadable(err)
	}
	state := "off"
	if set.On {
		state = "on"
	}
	return output.Object{Fields: []output.Field{{Name: "reaction", Value: state}, {Name: "block_seconds", Value: int64(set.BlockTime / time.Second)},
		{Name: "max_per_hour", Value: breakin.MaxPerHour}, {Name: "file", Value: breakin.SettingFile}}}, nil
}

func reactionUnreadable(err error) error {
	return &cli.Failure{Code: output.CodeRuntime, Cause: err, Message: "the setting of the automatic reaction cannot be used, so the reaction is off: " + err.Error(),
		NextStep: "Read it as root or an administrator of the group qhost. If the file is damaged, move it away by hand, then switch the reaction on again."}
}
