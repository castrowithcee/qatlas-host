package cli

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-kit/cobracli"
	"github.com/castrowithcee/qatlas-kit/output"
	"github.com/castrowithcee/qatlas-kit/redact"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/credentials"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/removal"
)

// warnLines writes each warning of a removal as lines of its own that start with WARNING, apart from the effect,
// broken at spaces so that no word is cut.
func warnLines(out *strings.Builder, texts ...string) {
	const prefix = "WARNING: "
	for _, t := range texts {
		line := prefix
		for _, word := range strings.Fields(plainText(t)) {
			if len(line) > len(prefix) && len(line)+1+len(word) > wrapWidth {
				out.WriteString(line + "\n")
				line = strings.Repeat(" ", len(prefix))
			}
			if !strings.HasSuffix(line, " ") {
				line += " "
			}
			line += word
		}
		out.WriteString(line + "\n")
	}
}

// approveNotifyRemove reviews and applies a proposal of the kind notify-remove or host-notify-remove: it shows the
// channel and what is missing without it, asks, checks proposal and channel again and removes the channel the way
// 'sudo qhost notify remove' does. The channel commands go to the service that stores the proposal.
func approveNotifyRemove(c *cobra.Command, program *cobracli.Program, state *notRunning, _ *redact.Redactor,
	first control.ProposalShowResult, o approveOptions) error {
	var content control.ProposalNotifyRemove
	if json.Unmarshal(first.Content, &content) != nil || !notifier.ValidName(content.Name) {
		return unreadableContent(first.ID)
	}
	return approveServiceCmd(c, program, state, first, o, serviceCmdApproval{
		question: "Approve proposal " + first.ID + " and remove the channel " + content.Name + "? Its stored credentials are deleted with it.",
		effect:   func() (string, error) { return notifyRemoveEffect(c, state, first.Kind, content) },
		apply: func() ([]output.Field, error) {
			err := notifyCall(c, state, control.NotifyRemoveCommand, control.NotifyNameArgs{Name: content.Name}, nil)
			return []output.Field{{Name: "name", Value: content.Name}, {Name: "removed", Value: err == nil}}, err
		},
	})
}

// notifyRemoveEffect names the channel without any secret part, warns about the events that reach no channel
// afterwards, and says what is deleted. A channel that is gone refuses. It only reads.
func notifyRemoveEffect(c *cobra.Command, state *notRunning, kind string, content control.ProposalNotifyRemove) (string, error) {
	var list control.NotifyListResult
	if err := notifyCall(c, state, control.NotifyListCommand, nil, &list); err != nil {
		return "", err
	}
	i := slices.IndexFunc(list.Channels, func(ch control.NotifyChannelInfo) bool { return ch.Name == content.Name })
	if i < 0 {
		return "", usageFailure("no channel named "+shortText(content.Name)+" exists now; nothing was applied",
			"Reject the proposal with 'sudo qhost proposal reject <id>'.")
	}
	ch := list.Channels[i]
	events, none := removal.ChannelLoss(list.Channels, ch.Name)
	var out strings.Builder
	writeWrapped(&out, "  channel:  ", ch.Name)
	writeWrapped(&out, "  type:     ", ch.Type)
	writeWrapped(&out, "  target:   ", channelTarget(ch))
	writeWrapped(&out, "  events:   ", strings.Join(ch.Events, ", "))
	switch {
	case none:
		warnLines(&out, "this is the last channel: afterwards no notification of any event is sent at all.")
	case len(events) > 0:
		warnLines(&out, "afterwards these events reach no channel: "+strings.Join(events, ", ")+".")
	}
	if kind == control.ProposalKindHostNotifyRemove {
		warnLines(&out, "deploy services that follow the channels of the host send nothing through it any more.")
	}
	out.WriteString("Effect: the channel and the credentials stored for it (an address or a token) are deleted and cannot be brought back. " +
		"A person can add the channel again with 'qhost notify add'. Nothing else changes.\n")
	return out.String(), nil
}

// approveGrantRemove reviews and applies a proposal of the kind grant-remove: it shows the grant as it is now,
// asks, checks proposal and grant again and removes the grant the way 'sudo qhost grant remove' does. A grant that
// is gone or that names another user, action or stack than the proposal refuses.
func approveGrantRemove(c *cobra.Command, program *cobracli.Program, state *notRunning, _ *redact.Redactor,
	first control.ProposalShowResult, o approveOptions) error {
	var content control.ProposalGrantRemove
	if json.Unmarshal(first.Content, &content) != nil || !control.ValidGrantID(content.ID) {
		return unreadableContent(first.ID)
	}
	return approveServiceCmd(c, program, state, first, o, serviceCmdApproval{
		question: "Approve proposal " + first.ID + " and remove the grant " + content.ID + "?",
		effect:   func() (string, error) { return grantRemoveEffect(c, state, content) },
		apply: func() ([]output.Field, error) {
			var res control.GrantRemoveResult
			err := credentialCall(c, state, control.GrantRemoveCommand, control.GrantRemoveArgs{ID: content.ID, Stack: content.Stack}, &res)
			return []output.Field{{Name: "id", Value: res.Grant.ID}, {Name: "user", Value: plainText(res.Grant.User)},
				{Name: "action", Value: res.Grant.Action}, {Name: "stack", Value: plainText(res.Grant.Stack)}, {Name: "removed", Value: err == nil}}, err
		},
	})
}

// grantRemoveEffect shows the grant and warns that the user needs sudo for the action afterwards. It only reads.
func grantRemoveEffect(c *cobra.Command, state *notRunning, content control.ProposalGrantRemove) (string, error) {
	var list control.GrantListResult
	if err := credentialCall(c, state, control.GrantListCommand, control.GrantListArgs{}, &list); err != nil {
		return "", err
	}
	i := slices.IndexFunc(list.Grants, func(g control.GrantInfo) bool { return g.ID == content.ID })
	if i < 0 {
		return "", usageFailure("no grant has the ID "+plainText(content.ID)+" now; nothing was applied",
			"Reject the proposal with 'sudo qhost proposal reject <id>'.")
	}
	g := list.Grants[i]
	if g.User != content.User || g.Action != content.Action || g.Stack != content.Stack {
		return "", usageFailure("the grant "+plainText(content.ID)+" is another grant than the one proposed; nothing was applied",
			"Reject the proposal with 'sudo qhost proposal reject <id>'.")
	}
	var out strings.Builder
	writeWrapped(&out, "  grant:    ", g.ID)
	writeWrapped(&out, "  user:     ", g.User)
	writeWrapped(&out, "  action:   ", g.Action)
	writeWrapped(&out, "  stack:    ", g.Stack)
	writeWrapped(&out, "  expires:  ", cmpExpires(g.Expires))
	warnLines(&out, "afterwards user "+shortText(g.User)+" can no longer take the action "+g.Action+" for the stack "+shortText(g.Stack)+
		" without sudo, in the terminal interface, on the command line and over MCP, and so can no agent under this account.")
	out.WriteString("Effect: the grant is deleted. A person can grant it again with 'sudo qhost grant add'. Nothing else changes.\n")
	return out.String(), nil
}

// cmpExpires names the expiry of a grant, "never" for none.
func cmpExpires(expires string) string {
	if expires == "" {
		return "never"
	}
	return expires
}

// approveCredentialDelete reviews and applies a proposal of the kind credential-delete: it shows the name of the
// credential, never its value, and what stops working without it, asks, checks proposal and credential again and
// deletes it the way 'sudo qhost credential delete' does.
func approveCredentialDelete(c *cobra.Command, program *cobracli.Program, state *notRunning, _ *redact.Redactor,
	first control.ProposalShowResult, o approveOptions) error {
	var content control.ProposalCredentialDelete
	if json.Unmarshal(first.Content, &content) != nil || !credentials.ValidName(content.Name) {
		return unreadableContent(first.ID)
	}
	return approveServiceCmd(c, program, state, first, o, serviceCmdApproval{
		question: "Approve proposal " + first.ID + " and delete the credential " + content.Name + "? It is lost.",
		effect:   func() (string, error) { return credentialDeleteEffect(c, state, content) },
		apply: func() ([]output.Field, error) {
			err := credentialCall(c, state, control.CredentialDeleteCommand, control.CredentialNameArgs{Name: content.Name}, nil)
			return []output.Field{{Name: "name", Value: content.Name}, {Name: "deleted", Value: err == nil}}, err
		},
	})
}

// credentialDeleteEffect names the credential and warns about what loses its login. It never reads a value.
func credentialDeleteEffect(c *cobra.Command, state *notRunning, content control.ProposalCredentialDelete) (string, error) {
	var list control.CredentialListResult
	if err := credentialCall(c, state, control.CredentialListCommand, nil, &list); err != nil {
		return "", err
	}
	if !slices.ContainsFunc(list.Credentials, func(e control.CredentialInfo) bool { return e.Name == content.Name }) {
		return "", usageFailure("no credential named "+shortText(content.Name)+" exists now; nothing was applied",
			"Reject the proposal with 'sudo qhost proposal reject <id>'.")
	}
	var out strings.Builder
	writeWrapped(&out, "  credential: ", content.Name)
	channel, ofChannel := removal.ChannelOfCredential(content.Name)
	switch {
	case ofChannel:
		warnLines(&out, "this holds the address, token or key of the channel "+shortText(channel)+": afterwards that channel can no longer send until a person enters it again.")
	case content.Name == removal.GitHubCredential:
		warnLines(&out, "afterwards release notes are asked from GitHub without a token, which allows far fewer requests; the notes of every stack can fail to load.")
	case removal.IsRegistryCredential(content.Name):
		var st control.StatusResult
		if err := credentialCall(c, state, control.StatusCommand, nil, &st); err != nil {
			return "", err
		}
		warnLines(&out, registryWarning(removal.RegistryStacks(content.Name, st.Engine.Stacks)))
	default:
		warnLines(&out, "afterwards whatever uses this credential by its name no longer finds it.")
	}
	out.WriteString("Effect: the credential is deleted and cannot be brought back. A person who knows the value can store it again with " +
		"'sudo qhost credential set'. The value is not shown here.\n")
	return out.String(), nil
}

// registryWarning says which stacks lose their registry login.
func registryWarning(stacks []string) string {
	if len(stacks) == 0 {
		return "afterwards this registry is asked without a login. No stack runs an image from it now."
	}
	return "afterwards the registry is asked without a login: the stacks " + strings.Join(stacks, ", ") +
		" can no longer pull or check updates of their images from it if it is private."
}
