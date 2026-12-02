package cli

import (
	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// applySettingsProposal writes what the approved proposal changes. It reads the settings again and refuses,
// for good, when a section the proposal names changed since the proposal was submitted; then it writes the
// current settings with the named sections replaced, the way 'qhost stack settings set' does.
func applySettingsProposal(c *cobra.Command, state *notRunning, content control.ProposalStackSettings) (control.StackSettingsSetResult, error) {
	var res control.StackSettingsSetResult
	var cur control.StackSettingsResult
	if err := credentialCall(c, state, control.StackSettingsGetCommand, control.StackSettingsArgs{Stack: content.Stack}, &cur); err != nil {
		return res, err
	}
	stale, err := content.Stale(cur.Settings)
	if err != nil {
		return res, err
	}
	if stale != "" {
		return res, usageFailure((&control.StaleSectionError{Section: stale}).Error()+"; nothing was applied",
			"Ask for a new proposal that starts from the settings as they are now.")
	}
	merged, err := content.Merge(cur.Settings)
	if err != nil {
		return res, err
	}
	err = remoteCall(c, state, control.StackSettingsTimeout, control.StackSettingsSetCommand,
		control.StackSettingsSetArgs{Stack: content.Stack, Settings: merged}, &res)
	return res, err
}
