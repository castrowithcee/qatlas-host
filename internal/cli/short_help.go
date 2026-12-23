package cli

import (
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/controlcli"
)

// shortHelpTables hold the short form of the commands, keyed by the command path without the program name
// ("" is the program itself). The Long of the command stays the complete text: the manpage and --agent show it,
// 'help' and --help show the short form.
var shortHelpTables = []map[string]string{sourceShortHelp, stackShortHelp, hostShortHelp, hookShortHelp, windowShortHelp, scheduleShortHelp, storageShortHelp, hostAdminShortHelp, proposalShortHelp, repoShortHelp, stackRunShortHelp, stackConfigShortHelp, networkShortHelp, programShortHelp, notifyShortHelp, vaultShortHelp, areaShortHelp, profileShortHelp, profileSourceShortHelp, controlShortHelp, controlcli.ShortHelp, softwareShortHelp, routeShortHelp, backupShortHelp, logsShortHelp, securityShortHelp, vpnShortHelp, vpnSSHShortHelp, netShowShortHelp, stackLimitsShortHelp}

// applyShortHelp sets the short form of the commands that have one, on the finished tree.
func applyShortHelp(root *cobra.Command) { clitext.ApplyShortHelp(root, shortHelpTables...) }
