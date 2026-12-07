package cli

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// approveWindowReset reviews and applies a proposal of the kind window-reset: it shows the own window of the
// deploy service that stores the proposal, asks, checks proposal and window again and removes the window the way
// 'qhost window reset --engine' does. A service that has no own window any more refuses.
func approveWindowReset(c *cobra.Command, program *cobracli.Program, state *notRunning, _ *redact.Redactor,
	first control.ProposalShowResult, o approveOptions) error {
	engine := targetOf(c.Context()).id()
	return approveServiceCmd(c, program, state, first, o, serviceCmdApproval{
		question: "Approve proposal " + first.ID + " and remove the own window of the engine " + engine + "?",
		effect:   func() (string, error) { return windowResetEffect(c, state, engine) },
		apply: func() ([]output.Field, error) {
			var res control.WindowResult
			err := credentialCall(c, state, control.WindowResetCommand, nil, &res)
			return append([]output.Field{{Name: "engine", Value: engine}}, windowFields(res)...), err
		},
	})
}

// windowResetEffect shows the own window that would be removed. It only reads.
func windowResetEffect(c *cobra.Command, state *notRunning, engine string) (string, error) {
	var cur control.WindowResult
	if err := credentialCall(c, state, control.WindowShowCommand, nil, &cur); err != nil {
		return "", err
	}
	if cur.Origin != control.WindowOriginOwn {
		return "", usageFailure("the engine "+plainText(engine)+" follows the host window already; nothing was applied",
			"Reject the proposal with 'sudo qhost proposal reject <id>'.")
	}
	var out strings.Builder
	writeWrapped(&out, "  engine:   ", engine)
	writeWrapped(&out, "  window:   ", strings.Join(cur.Days, ",")+" "+cur.Start+" for "+cur.Duration+", zone "+cur.Zone)
	out.WriteString("Effect: the own window of this engine would be removed. Its maintenance runs then follow the host window, " +
		"or the default window while the host has none. The host window is not touched.\n")
	return out.String(), nil
}
