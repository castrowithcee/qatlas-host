package cli

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/helptopics"
)

// shortHelpTables hold the short form of the commands, keyed by the command path without the program name
// ("" is the program itself). The Long of the command stays the complete text: the manpage and --agent show it,
// 'help' and --help show the short form.
var shortHelpTables = []map[string]string{sourceShortHelp, stackShortHelp, hostShortHelp, hookShortHelp, windowShortHelp, scheduleShortHelp, storageShortHelp, hostAdminShortHelp, proposalShortHelp, repoShortHelp, stackRunShortHelp, stackConfigShortHelp, networkShortHelp, programShortHelp, notifyShortHelp, vaultShortHelp, areaShortHelp, profileShortHelp, profileSourceShortHelp, controlShortHelp, softwareShortHelp, routeShortHelp, backupShortHelp, logsShortHelp, securityShortHelp, vpnShortHelp, vpnSSHShortHelp, netShowShortHelp}

// applyShortHelp moves the Long of each command that has a short form into its full help and sets the short form,
// wrapped to 80 columns and pointing to the manpage of the command, as Long. It runs once on the finished tree.
func applyShortHelp(root *cobra.Command) {
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		key := strings.TrimSpace(strings.TrimPrefix(c.CommandPath(), root.Name()))
		for _, table := range shortHelpTables {
			short, ok := table[key]
			if !ok {
				continue
			}
			if c.Annotations == nil {
				c.Annotations = map[string]string{}
			}
			c.Annotations[cobracli.FullHelpAnnotation] = c.Long
			page := strings.ReplaceAll(c.CommandPath(), " ", "-")
			c.Long = helptopics.Wrap(short+"\n\nThe complete text is in the manual: man "+page+".", 80)
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(root)
}
