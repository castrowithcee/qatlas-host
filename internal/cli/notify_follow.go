package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// followEngineNote says which instance 'notify follow' reaches. Unlike the channel commands it never acts on the
// host: the setting belongs to one deploy service.
const followEngineNote = "Whether a service follows the host is a setting of that deploy service, so without --engine the command " +
	"does not act on the host but reaches " + instanceRule

func newNotifyFollow(program *cobracli.Program, state *notRunning) *cobra.Command {
	var engine string
	cmd := &cobra.Command{
		Use:   "follow [on|off]",
		Short: "Show or switch whether a deploy service follows the notification channels of the host",
		Long: "A deploy service that follows the host hands its events to the host service and sends none through its own\n" +
			"channels, which stay as they are and rest. Without an argument the command shows the setting; on and off switch\n" +
			"it and need sudo. A new deploy service of the system engine follows the host, the instance of a rootless engine\n" +
			"keeps its own channels. 'on' needs the drop folder the host service reads, which a service set up by this release\n" +
			"has. See 'qhost help notifications'.",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 1 || len(args) == 1 && args[0] != "on" && args[0] != "off" {
				return usageFailure("notify follow takes on, off or nothing", "Run 'qhost notify follow on' or 'qhost notify follow off'.")
			}
			return nil
		},
		RunE: func(c *cobra.Command, args []string) error {
			if err := routeInstance(c, engine); err != nil {
				return err
			}
			command, set := control.NotifyFollowShowCommand, any(nil)
			if len(args) == 1 {
				on := args[0] == "on"
				command, set = control.NotifyFollowSetCommand, control.NotifyFollowArgs{FollowHost: &on}
			}
			var res control.NotifyFollowInfo
			if err := notifyCall(c, state, command, set, &res); err != nil {
				return err
			}
			return output.Encode(c.OutOrStdout(), program.Format(), output.Object{Fields: []output.Field{
				{Name: "follow_host", Value: res.FollowHost}}})
		},
	}
	addEngineFlag(cmd, &engine, instanceEngineUsage, followEngineNote)
	return cmd
}

// followNote tells, after a list of the channels of an instance, that the instance follows the host. A service
// that does not know the setting answers an error, which leaves the list as it was.
func followNote(c *cobra.Command, state *notRunning) {
	var res control.NotifyFollowInfo
	if err := notifyCall(c, state, control.NotifyFollowShowCommand, nil, &res); err == nil && res.FollowHost {
		fmt.Fprintln(c.ErrOrStderr(), "Note: this instance follows the channels of the host, so the channels below rest. "+
			"See 'qhost notify follow --help'.")
	}
}
