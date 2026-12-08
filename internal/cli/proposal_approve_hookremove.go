package cli

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// hostHooks lists the webhooks of the receiver for the host service without their hashes; a receiver that is not
// set up has none.
func hostHooks() ([]control.ProposalHookRemove, error) {
	cfg, err := deploySetup.host.ReadHooks()
	if err != nil {
		return nil, err
	}
	out := make([]control.ProposalHookRemove, 0, len(cfg.Hooks))
	for _, h := range cfg.Hooks {
		out = append(out, control.ProposalHookRemove{ID: h.ID, Stack: h.Stack, Instance: h.Instance})
	}
	return out, nil
}

// approveHookRemove reviews and applies a proposal of the kind hook-remove: it shows the webhook as it is now,
// asks, checks proposal and webhook again and removes it the way 'sudo qhost hook remove --yes' does. A webhook that
// is gone or that names another stack or instance than the proposal refuses. The question replaces the confirmation.
func approveHookRemove(c *cobra.Command, program *cobracli.Program, state *notRunning, _ *redact.Redactor,
	first control.ProposalShowResult, o approveOptions) error {
	var content control.ProposalHookRemove
	if json.Unmarshal(first.Content, &content) != nil || !control.ValidHookID(content.ID) {
		return unreadableContent(first.ID)
	}
	return approveServiceCmd(c, program, state, first, o, serviceCmdApproval{
		question: "Approve proposal " + first.ID + " and remove the webhook " + content.ID + "? Its secret address stops working and cannot be brought back.",
		effect:   func() (string, error) { return hookRemoveEffect(content) },
		apply: func() ([]output.Field, error) {
			err := removeHook(content.ID)
			recordLocal(c, control.LocalHookRemove, err)
			return []output.Field{{Name: "id", Value: content.ID}, {Name: "removed", Value: err == nil}}, err
		},
	})
}

// hookRemoveEffect shows the webhook and warns which stack loses which webhook, and whether it keeps another one.
// It never reads a hash or a secret.
func hookRemoveEffect(content control.ProposalHookRemove) (string, error) {
	cfg, err := deploySetup.host.ReadHooks()
	if err != nil {
		return "", hookFailure(err)
	}
	var found bool
	others := 0
	for _, h := range cfg.Hooks {
		switch {
		case h.ID == content.ID:
			if h.Stack != content.Stack || h.Instance != content.Instance {
				return "", usageFailure("the webhook "+plainText(content.ID)+" is another webhook than the one proposed; nothing was applied",
					"Reject the proposal with 'sudo qhost proposal reject <id>'.")
			}
			found = true
		case h.Stack == content.Stack && h.Instance == content.Instance:
			others++
		}
	}
	if !found {
		return "", usageFailure("no webhook has the ID "+plainText(content.ID)+" now; nothing was applied",
			"Reject the proposal with 'sudo qhost proposal reject <id>'.")
	}
	var out strings.Builder
	writeWrapped(&out, "  webhook:  ", content.ID)
	writeWrapped(&out, "  stack:    ", content.Stack)
	writeWrapped(&out, "  instance: ", content.Instance)
	if others == 0 {
		warnLines(&out, "the stack "+shortText(content.Stack)+" has no other webhook: afterwards a call can no longer make qhost check it at once or update it in automatic mode.")
	} else {
		warnLines(&out, "the secret address of this webhook stops working for the stack "+shortText(content.Stack)+
			"; "+strconv.Itoa(others)+" other webhook(s) of the stack stay.")
	}
	out.WriteString("Effect: the webhook is deleted from the configuration of the receiver; its secret address gets 404 within ten seconds " +
		"and cannot be brought back. A person can add a new webhook with 'sudo qhost hook add'. Nothing else changes.\n")
	return out.String(), nil
}
