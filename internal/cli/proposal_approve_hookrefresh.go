package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
)

// approveHookRefresh reviews and applies a proposal of the kind hook-service-refresh: it shows the webhook
// receiver as it is set up now, asks, checks proposal and receiver again and refreshes it the way 'sudo qhost
// hook-service refresh' does. A receiver that is not set up any more refuses.
func approveHookRefresh(c *cobra.Command, program *cobracli.Program, state *notRunning, _ *redact.Redactor,
	first control.ProposalShowResult, o approveOptions) error {
	return approveServiceCmd(c, program, state, first, o, serviceCmdApproval{
		question: "Approve proposal " + first.ID + " and restart the webhook receiver with the unit of this program?",
		effect:   hookRefreshEffect,
		apply: func() ([]output.Field, error) {
			res, err := runHookRefresh(c)
			return []output.Field{{Name: "unit_written", Value: res.UnitWritten}, {Name: "restarted", Value: res.Restarted}}, err
		},
	})
}

// hookRefreshEffect shows the receiver and says what the refresh does to it. It only reads.
func hookRefreshEffect() (string, error) {
	root := deploySetup.host.Root
	if !deploysetup.HookInstalled(root) {
		return "", usageFailure("the webhook receiver is not set up; nothing was applied",
			"Reject the proposal with 'sudo qhost proposal reject <id>'.")
	}
	var out strings.Builder
	if cfg, err := deploysetup.HookConfig(root); err == nil {
		writeWrapped(&out, "  receiver: ", fmt.Sprintf("set up, listens on %s, %d hooks", cfg.Listen, len(cfg.Hooks)))
	} else {
		writeWrapped(&out, "  receiver: ", "set up, its configuration cannot be read")
	}
	out.WriteString("Effect: the webhook receiver would be restarted, so it is not reachable for a moment and a call in that moment " +
		"is lost. If its unit file differs from the one built into this program, the file is rewritten and systemd reloads its " +
		"units first. Hooks, secrets and the address stay as they are.\n")
	return out.String(), nil
}
