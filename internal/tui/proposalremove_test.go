package tui

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const (
	removeChannelRow    = 3
	removeGrantRow      = 4
	removeCredentialRow = 5
)

// addRemoveProposals adds a notify-remove, a grant-remove and a credential-delete proposal below those of
// kindsBackend. The channel ops is the only one that takes the event failed, the grant is one of ana, and the
// credential is the login of a registry that the stack demo pulls from.
func addRemoveProposals(b *fakeBackend) {
	info := func(id, kind string, hour int) control.ProposalInfo {
		s := at(30, hour, 0)
		return control.ProposalInfo{ID: id, Kind: kind, State: control.ProposalOpen, Fingerprint: "fp-" + id,
			SubmitterUID: 1001, SubmitterName: "ana", Submitted: s, Expires: s.Add(control.ProposalLifetime)}
	}
	b.proposals = append(b.proposals, info("p-0050", control.ProposalKindNotifyRemove, 15),
		info("p-0051", control.ProposalKindGrantRemove, 14), info("p-0052", control.ProposalKindCredentialDelete, 13))
	b.proposals[removeChannelRow].Reason = "the channel is not read any more"
	b.proposalContents["p-0050"] = `{"name":"ops"}`
	b.proposalContents["p-0051"] = `{"id":"g-0123abcd","user":"ana","action":"stack.restart","stack":"demo"}`
	b.proposalContents["p-0052"] = `{"name":"registry.registry.example.test-5000"}`
	b.notify = []control.NotifyChannelInfo{
		{Name: "ops", Type: control.NotifyWebhook, BaseURL: "https://secret.example.test/x", Events: []string{"failed", "succeeded"}},
		{Name: "mail", Type: control.NotifySMTP, Events: []string{"succeeded"}}}
	b.grants = map[string][]control.GrantInfo{"demo": {{Grant: control.Grant{ID: "g-0123abcd", User: "ana", Action: "stack.restart", Stack: "demo"}}}}
	b.creds = []control.CredentialInfo{{Name: "registry.registry.example.test-5000"}}
	b.status.Engine.Stacks = []control.StackStatus{{Name: "demo",
		Images: []control.FingerprintInfo{{Image: "registry.example.test:5000/team/demo:1.0"}}}}
}

func removeBackend() *fakeBackend {
	b := kindsBackend()
	addRemoveProposals(b)
	return b
}

func TestRemoveViewsSayWhatIsRemovedAndWarnWhatIsMissingAfterwards(t *testing.T) {
	b := removeBackend()
	m := proposalOpen(t, b, true, removeChannelRow)
	containsFlat(t, m, "channel removal", "channel: ops", "the channel is not read any more", "channel ops (webhook) is removed",
		"cannot be brought back", "the address kept in the credential store, which is not shown here",
		"WARNING: Afterwards these events reach no channel: failed.")
	if strings.Contains(flat(m.render()), "secret.example.test") {
		t.Fatalf("an address shows:\n%s", m.render())
	}
	m = proposalOpen(t, b, true, removeGrantRow)
	containsFlat(t, m, "grant removal", "grant g-0123abcd: user ana, action stack.restart, stack demo", "The grant g-0123abcd is removed",
		"WARNING: Afterwards ana needs sudo for the action stack.restart on the stack demo", "every agent under this account")
	m = proposalOpen(t, b, true, removeCredentialRow)
	containsFlat(t, m, "credential deletion", "credential: registry.registry.example.test-5000", "cannot be brought back",
		"WARNING: Afterwards the registry is asked without a login. The stacks demo can no longer pull")
	noProposalChange(t, b)
}

func TestRemoveViewWarnsForTheLastChannelAndOtherCredentials(t *testing.T) {
	b := removeBackend()
	b.notify = b.notify[:1]
	containsFlat(t, proposalOpen(t, b, true, removeChannelRow), "WARNING: This is the last channel. Afterwards no notification")

	for name, tc := range map[string]struct {
		cred, warn string
		stacks     []control.StackStatus
	}{
		"github":        {"github.com", "WARNING: Afterwards release notes are asked from GitHub without a token", nil},
		"channel":       {"notify.ops.key", "WARNING: This holds the address, token or key of the channel ops.", nil},
		"other":         {"deploy-token", "WARNING: Afterwards whatever uses this credential by its name no longer finds it.", nil},
		"unused":        {"registry.docker.io", "No stack runs an image from it now.", b.status.Engine.Stacks},
		"private stack": {"registry.registry.example.test-5000", "The stacks demo", b.status.Engine.Stacks},
	} {
		t.Run(name, func(t *testing.T) {
			b := removeBackend()
			b.proposalContents["p-0052"] = `{"name":"` + tc.cred + `"}`
			b.creds = []control.CredentialInfo{{Name: tc.cred}}
			containsFlat(t, proposalOpen(t, b, true, removeCredentialRow), tc.warn)
		})
	}
}

func TestRemoveViewIsGermanWithItsWarning(t *testing.T) {
	b := removeBackend()
	m := proposalModel(t, i18n.German, b, true, wideWidth, 40)
	send(m, "go:proposals", "down", "down", "down", "enter")
	containsFlat(t, m, "Kanal entfernen", "WARNUNG: Danach erreichen diese Ereignisse keinen Kanal mehr: failed.")
}

func TestRemoveContentWithAnotherShapeIsNotShown(t *testing.T) {
	for name, tc := range map[string]struct {
		id, content string
		row         int
	}{
		"bad grant id":     {"p-0051", `{"id":"../g","user":"ana","action":"stack.restart","stack":"demo"}`, removeGrantRow},
		"unknown action":   {"p-0051", `{"id":"g-0123abcd","user":"ana","action":"stack.delete","stack":"demo"}`, removeGrantRow},
		"bad credential":   {"p-0052", `{"name":"../x"}`, removeCredentialRow},
		"credential value": {"p-0052", `{"name":"github.com","value":"example-secret"}`, removeCredentialRow},
	} {
		t.Run(name, func(t *testing.T) {
			b := removeBackend()
			b.proposalContents[tc.id] = tc.content
			m := proposalOpen(t, b, true, tc.row)
			if strings.Contains(flat(m.render()), "WARNING") || strings.Contains(m.render(), "example-secret") {
				t.Fatalf("unreadable content is shown:\n%s", m.render())
			}
		})
	}
}

func TestRemoveProposalCannotBeApprovedWhenWhatItNamesIsGone(t *testing.T) {
	for name, tc := range map[string]struct {
		row   int
		gone  func(*fakeBackend)
		shows string
	}{
		"channel":    {removeChannelRow, func(b *fakeBackend) { b.notify = nil }, "The channel does not exist any more"},
		"grant":      {removeGrantRow, func(b *fakeBackend) { b.grants = nil }, "The grant does not exist any more"},
		"other user": {removeGrantRow, func(b *fakeBackend) { b.grants["demo"][0].User = "bob" }, "another grant than the one proposed"},
		"credential": {removeCredentialRow, func(b *fakeBackend) { b.creds = nil }, "The credential does not exist any more"},
	} {
		t.Run(name, func(t *testing.T) {
			b := removeBackend()
			tc.gone(b)
			m := proposalOpen(t, b, true, tc.row)
			containsFlat(t, m, tc.shows)
			send(m, "A")
			noProposalChange(t, b)
			if m.modal != nil {
				t.Fatalf("a question opened:\n%s", m.render())
			}
		})
	}
}

func TestRemoveApproveRunsTheCommandWithTheFingerprintShown(t *testing.T) {
	for name, tc := range map[string]struct {
		row      int
		id       string
		question string
		reply    string
		done     string
	}{
		"channel": {removeChannelRow, "p-0050", "Approve proposal p-0050 and remove the channel ops? Its stored credentials are deleted with it.",
			`{"proposal":"p-0050","name":"ops","removed":true}`, "The channel ops is removed"},
		"grant": {removeGrantRow, "p-0051", "Approve proposal p-0051 and remove the grant g-0123abcd?",
			`{"proposal":"p-0051","id":"g-0123abcd","removed":true}`, "The grant g-0123abcd is removed"},
		"credential": {removeCredentialRow, "p-0052", "Approve proposal p-0052 and delete the credential registry.registry.example.test-5000? It is lost.",
			`{"proposal":"p-0052","name":"registry.registry.example.test-5000","deleted":true}`, "is deleted"},
	} {
		for who, root := range map[string]bool{"root": true, "no root": false} {
			t.Run(name+"."+who, func(t *testing.T) {
				b := removeBackend()
				m, f := sudoProposalOpen(t, i18n.English, b, tc.row, map[string]string{"proposal approve": tc.reply})
				if root {
					m.euid = func() int { return 0 }
				}
				send(m, "A")
				args := approveArgsOf(tc.id)
				says(t, m, tc.question, "reads the proposal and what it acts on again")
				showsCommand(t, m, args)
				if len(f.reqs) != 0 {
					t.Fatalf("sudo ran before the answer: %+v", f.reqs)
				}
				send(m, "y")
				wantCommands(t, m, f, args)
				if got := b.actions(); slices.ContainsFunc(got, func(a string) bool {
					return strings.HasPrefix(a, "proposalapprove") || strings.HasPrefix(a, "notifyremove") ||
						strings.HasPrefix(a, "credentialdelete")
				}) {
					t.Fatalf("the service was called directly: %v", got)
				}
				contains(t, m, tc.done)
			})
		}
	}
}

func TestHostChannelRemovalProposalWarnsAndAsksForTheCommandAtTheHost(t *testing.T) {
	m, _ := systemModel(t, i18n.English, wideWidth, 40)
	b := m.backend.(*fakeBackend)
	info := control.ProposalInfo{ID: "h-0011", Kind: control.ProposalKindHostNotifyRemove, State: control.ProposalOpen,
		Fingerprint: "fp-h-0011", SubmitterUID: 1001, SubmitterName: "ana", Submitted: at(30, 15, 0), Expires: at(30, 15, 0).Add(control.ProposalLifetime)}
	b.proposals = append(b.proposals, info)
	raw, _ := json.Marshal(control.ProposalNotifyRemove{Name: "ops"})
	b.proposalContents = map[string]string{"h-0011": string(raw)}
	b.notify = []control.NotifyChannelInfo{{Name: "ops", Type: control.NotifySlack, Events: []string{"failed"}}}
	toProposalsPage(t, m, &fakeHostProposals{list: []control.ProposalInfo{info}})
	contains(t, m, "host channel removal")
	send(m, "enter")
	containsFlat(t, m, "channel ops (slack) is removed", "WARNING: This is the last channel", "WARNING: Deploy services that follow the channels of the host")
	send(m, "y")
	says(t, m, "Approve proposal h-0011 and remove the channel ops?")
	showsCommand(t, m, approveArgsOf("h-0011"))
	if got := b.proposalEngines; len(got) == 0 || got[0] != "show:h-0011@host" {
		t.Fatalf("proposal calls %v", got)
	}
}

func TestGoldenProposalsViewNotifyRemove(t *testing.T) {
	goldenKindsWith(t, "proposals.view.rmchannel", removeChannelRow, addRemoveProposals)
}

func TestGoldenProposalsViewGrantRemove(t *testing.T) {
	goldenKindsWith(t, "proposals.view.rmgrant", removeGrantRow, addRemoveProposals)
}

func TestGoldenProposalsViewCredentialDelete(t *testing.T) {
	goldenKindsWith(t, "proposals.view.rmcredential", removeCredentialRow, addRemoveProposals)
}
