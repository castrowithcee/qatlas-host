package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
)

// approveNotifyTest reviews and applies a proposal of the kind notify-test or host-notify-test: it shows the
// channel and where it sends to as they are now, asks, checks proposal and channel again and sends one test
// message the way 'qhost notify test' does. The channel commands go to the service that stores the proposal.
func approveNotifyTest(c *cobra.Command, program *cobracli.Program, state *notRunning, _ *redact.Redactor,
	first control.ProposalShowResult, o approveOptions) error {
	var content control.ProposalNotifyTest
	if json.Unmarshal(first.Content, &content) != nil || !notifier.ValidName(content.Name) {
		return unreadableContent(first.ID)
	}
	return approveServiceCmd(c, program, state, first, o, serviceCmdApproval{
		question: "Approve proposal " + first.ID + " and send a test message through the channel " + content.Name + "?",
		effect:   func() (string, error) { return notifyTestEffect(c, state, content) },
		apply: func() ([]output.Field, error) {
			var res control.NotifyTestResult
			err := notifyCall(c, state, control.NotifyTestCommand, control.NotifyNameArgs{Name: content.Name}, &res)
			return []output.Field{{Name: "name", Value: res.Name}, {Name: "type", Value: res.Type}, {Name: "sent", Value: err == nil}}, err
		},
	})
}

// notifyTestEffect names the channel and its target without any secret part, and says that one message goes out
// to it. A channel that is gone refuses. It only reads.
func notifyTestEffect(c *cobra.Command, state *notRunning, content control.ProposalNotifyTest) (string, error) {
	var list control.NotifyListResult
	if err := notifyCall(c, state, control.NotifyListCommand, nil, &list); err != nil {
		return "", err
	}
	for _, ch := range list.Channels {
		if ch.Name != content.Name {
			continue
		}
		var out strings.Builder
		writeWrapped(&out, "  channel:  ", ch.Name)
		writeWrapped(&out, "  type:     ", ch.Type)
		writeWrapped(&out, "  target:   ", channelTarget(ch))
		out.WriteString("Effect: one short test message would be sent to this target now, once and without retries. " +
			"The target receives it from outside the host. Nothing else changes.\n")
		return out.String(), nil
	}
	return "", usageFailure("no channel named "+shortText(content.Name)+" exists now; nothing was applied",
		"Reject the proposal with 'sudo qhost proposal reject <id>'.")
}

// channelTarget says where a channel sends to, from the settings that are no secret. The address of a webhook or
// of a Slack channel and the token of a bot are secret parts and are never shown.
func channelTarget(ch control.NotifyChannelInfo) string {
	switch ch.Type {
	case control.NotifySMTP:
		return fmt.Sprintf("mail to %s through %s:%d", strings.Join(ch.To, ", "), ch.Host, ch.Port)
	case control.NotifyTelegram:
		return "Telegram chat " + ch.ChatID
	}
	return "the address kept in the credential store of the " + ch.Type + " channel (not shown)"
}
