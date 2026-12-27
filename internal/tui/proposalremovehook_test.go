package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const removeHookRow = 3

// addRemoveHookProposal adds a hook-remove proposal below those of kindsBackend; the stack demo has the hook it names
// and, as the second one, another hook when more is true.
func addRemoveHookProposal(more bool) func(*fakeBackend) {
	return func(b *fakeBackend) {
		s := at(30, 15, 0)
		b.proposals = append(b.proposals, control.ProposalInfo{ID: "h-0060", Kind: control.ProposalKindHookRemove, State: control.ProposalOpen,
			Fingerprint: "fp-h-0060", SubmitterUID: 1001, SubmitterName: "ana", Submitted: s, Expires: s.Add(control.ProposalLifetime)})
		b.proposalContents["h-0060"] = `{"id":"h-0a1b2c3d","stack":"demo","instance":"system"}`
		b.hook.SetUp = true
		b.hooks = map[string][]HookInfo{"demo": {{ID: "h-0a1b2c3d"}}}
		if more {
			b.hooks["demo"] = append(b.hooks["demo"], HookInfo{ID: "h-11111111"})
		}
	}
}

func removeHookBackend(more bool) *fakeBackend {
	b := kindsBackend()
	addRemoveHookProposal(more)(b)
	return b
}

func TestRemoveHookViewSaysWhichStackLosesWhichWebhook(t *testing.T) {
	containsFlat(t, proposalOpen(t, removeHookBackend(false), true, removeHookRow), "webhook removal",
		"webhook h-0a1b2c3d: stack demo, instance system", "The webhook h-0a1b2c3d of the stack demo is removed", "cannot be brought back",
		"WARNING: The stack demo has no other webhook. Afterwards a call can no longer make Qatlas Host check it at once")
	containsFlat(t, proposalOpen(t, removeHookBackend(true), true, removeHookRow),
		"WARNING: The secret address of this webhook stops working for the stack demo. Other webhooks of the stack that stay: 1.")
	b := removeHookBackend(false)
	m := proposalModel(t, i18n.German, b, true, wideWidth, 40)
	send(m, "go:proposals", "down", "down", "down", "enter")
	containsFlat(t, m, "Webhook entfernen", "WARNUNG: Der Stack demo hat keinen weiteren Webhook.")
	noProposalChange(t, b)
}

func TestRemoveHookContentWithAnotherShapeIsNotShown(t *testing.T) {
	for name, content := range map[string]string{
		"bad id":    `{"id":"../x","stack":"demo","instance":"system"}`,
		"bad stack": `{"id":"h-0a1b2c3d","stack":"../demo","instance":"system"}`,
		"no stack":  `{"id":"h-0a1b2c3d"}`,
	} {
		t.Run(name, func(t *testing.T) {
			b := removeHookBackend(false)
			b.proposalContents["h-0060"] = content
			if m := proposalOpen(t, b, true, removeHookRow); strings.Contains(flat(m.render()), "WARNING") {
				t.Fatalf("unreadable content is shown:\n%s", m.render())
			}
		})
	}
}

func TestRemoveHookProposalCannotBeApprovedWhenTheWebhookIsGone(t *testing.T) {
	b := removeHookBackend(false)
	b.hooks["demo"] = nil
	m := proposalOpen(t, b, true, removeHookRow)
	containsFlat(t, m, "The webhook does not exist any more")
	send(m, "y")
	noProposalChange(t, b)
	if m.modal != nil {
		t.Fatalf("a question opened:\n%s", m.render())
	}
}

func TestRemoveHookApproveRunsTheCommandWithTheFingerprintShown(t *testing.T) {
	b := removeHookBackend(false)
	m, f := sudoProposalOpen(t, i18n.English, b, removeHookRow, map[string]string{"proposal approve": `{"proposal":"h-0060","id":"h-0a1b2c3d","removed":true}`})
	send(m, "y")
	args := approveArgsOf("h-0060")
	says(t, m, "Approve proposal h-0060 and remove the webhook h-0a1b2c3d? Its secret address stops working", "reads the proposal and what it acts on again")
	showsCommand(t, m, args)
	if len(f.reqs) != 0 {
		t.Fatalf("sudo ran before the answer: %+v", f.reqs)
	}
	send(m, "y")
	wantCommands(t, m, f, args)
	if got := b.actions(); slices.ContainsFunc(got, func(a string) bool {
		return strings.HasPrefix(a, "hookremove") || strings.HasPrefix(a, "proposalapprove")
	}) {
		t.Fatalf("the service was called directly: %v", got)
	}
	contains(t, m, "The webhook h-0a1b2c3d is removed")
}

func TestGoldenProposalsViewHookRemove(t *testing.T) {
	goldenKindsWith(t, "proposals.view.rmhook", removeHookRow, addRemoveHookProposal(true))
}
