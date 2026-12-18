package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func newNotifySet(program *cobracli.Program, state *notRunning) *cobra.Command {
	var a control.NotifySetArgs
	var engine string
	var sendLogs bool
	cmd := &cobra.Command{
		Use:   "set <name> [--events <list>] [--immediate-events <list>] [--send-logs[=false]] [--report off|daily|weekly] [type settings]",
		Short: "Change the settings of a notification channel; its secret parts stay as they are",
		Long: "set changes the settings of an existing channel that are not secret: --events, --immediate-events, --send-logs,\n" +
			"--report (a channel of the host only) and the settings of its type (smtp: --host, --port, --security, --from, --to and\n" +
			"--user; telegram: --chat-id and --base-url). Only the flags given change something; a list replaces the whole stored\n" +
			"list, and a setting cannot be cleared, only replaced." + notifySetLookHelp + " The result is checked like a new channel. When --events narrows\n" +
			"the events and --immediate-events is not given, the immediate events the channel no longer receives are dropped.\n\n" +
			"The name, the type and the secret parts cannot be changed, and a user cannot be added to an smtp channel\n" +
			"that has none, because its password cannot be set here: remove the channel and add it again.\n" +
			"--send-logs=false turns the log lines off; see the warning in 'qhost notify add --help'.",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) != 1 {
				return usageFailure("notify set takes exactly one argument, the channel name", "Run 'qhost notify set <name> --events <list>' or another flag.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			a.Name = args[0]
			if c.Flags().Changed("send-logs") {
				a.SendLogs = &sendLogs
			}
			if !settingGiven(c) {
				return usageFailure("notify set changes nothing without a setting", "Give at least one flag, for example --events failed,rolled-back.")
			}
			if err := routeNotify(c, engine); err != nil {
				return err
			}
			if a.SendLogs != nil && *a.SendLogs {
				fmt.Fprintln(c.ErrOrStderr(), "Warning: container log lines can contain secrets of the applications, and they leave this host in the notifications of this channel.")
			}
			var res control.NotifyChannelInfo
			if err := notifyCall(c, state, control.NotifySetCommand, a, &res); err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: channelFields(res)})
		},
	}
	f := cmd.Flags()
	f.StringSliceVar(&a.Events, "events", nil, "events the channel receives, comma separated; replaces the list")
	f.StringVar(&a.Host, "host", "", "smtp: server host name")
	f.IntVar(&a.Port, "port", 0, "smtp: server port")
	f.StringVar(&a.Security, "security", "", "smtp: starttls or tls")
	f.StringVar(&a.User, "user", "", "smtp: login name of a channel that has one")
	f.StringVar(&a.From, "from", "", "smtp: sender address")
	f.StringSliceVar(&a.To, "to", nil, "smtp: recipient addresses, comma separated or repeated; replaces the list")
	f.StringVar(&a.ChatID, "chat-id", "", "telegram: chat to write to")
	f.StringVar(&a.BaseURL, "base-url", "", "telegram: address of a Bot API server")
	deprecatedDigestWait(f, &a.DigestWait)
	f.StringSliceVar(&a.ImmediateEvents, "immediate-events", nil, "events sent at once, comma separated, among the events of the channel; replaces the list")
	f.BoolVar(&sendLogs, "send-logs", false, "add the last container log lines to rolled-back, rollback-failed and container-failed; --send-logs=false turns it off")
	f.StringVar(&a.Report, "report", "", "host channels: how often the security report is sent, off, daily or weekly")
	setLookFlags(f, &a)
	addEngineFlag(cmd, &engine, notifyEngineUsage, notifyEngineNote)
	return cmd
}

// settingGiven tells whether any flag that changes a setting was given.
func settingGiven(c *cobra.Command) bool {
	for _, name := range []string{"events", "host", "port", "security", "user", "from", "to", "chat-id", "base-url",
		"digest-wait", "immediate-events", "send-logs", "report", "sender-name", "accent-color", "footer", "logo"} {
		if c.Flags().Changed(name) {
			return true
		}
	}
	return false
}
