package cli

import (
	"context"
	"fmt"
	"io"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
)

const stationChannelsName = "station-stack-channels"

// stationChannelsTransition gives the deploy services of earlier releases their channels for the control stations:
// the units, where an installer left those of the earlier release, the rule and the folders. The services open the
// channels at their next start, which the update gives them after its transitions and the installer through
// restartForStationChannels. A host without a deploy service has nothing to do; its setup makes the channels. The
// accounts of the control stations must exist, so it comes after their transitions.
var stationChannelsTransition = transition{
	name: stationChannelsName,
	done: func(_ context.Context, root string) (bool, error) { return deployHost(root).StationChannelsCurrent() },
	apply: func(ctx context.Context, root string) error {
		if err := deployHost(root).RefreshStationChannels(ctx, func(fn func(context.Context) error) { onUndo(ctx, fn) }); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(reportOf(ctx), "%s: made %s and its folders; each deploy service takes its channels at its next start\n",
			stationChannelsName, deploysetup.StationsTmpfilesConf)
		return nil
	},
	paths: func(context.Context, string) ([]string, []string) { return deploysetup.StationChannelPaths(), nil },
}

// restartForStationChannels restarts the deploy services after the installer ran the transition, since the installer
// itself restarts the host service only. A failure is a warning: the services keep running as they were.
func restartForStationChannels(ctx context.Context, root string, applied []string, w io.Writer) {
	if !slices.Contains(applied, stationChannelsName) {
		return
	}
	if err := deployHost(root).RestartServices(ctx); err != nil {
		_, _ = fmt.Fprintf(w, "warning: the deploy services were not all restarted, so control stations do not see their stacks yet: %v\n", err)
	}
}
