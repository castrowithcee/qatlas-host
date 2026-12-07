package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const cleanRow = 3

// addCleanProposal adds a proposal of the given kind below those of kindsBackend and a webhook receiver that is set up.
func addCleanProposal(kind string) func(*fakeBackend) {
	return func(b *fakeBackend) {
		s := at(30, 15, 0)
		b.proposals = append(b.proposals, control.ProposalInfo{ID: "p-0040", Kind: kind, State: control.ProposalOpen, Fingerprint: "fp-p-0040",
			SubmitterUID: 1001, SubmitterName: "ana", Submitted: s, Expires: s.Add(control.ProposalLifetime), Reason: "disk is filling up"})
		b.proposalContents["p-0040"] = `{}`
		b.hook = HookServiceInfo{SetUp: true, Running: true, Listen: "127.0.0.1:8099", Hooks: 2}
	}
}

func TestCleanProposalViewsSayWhatIsDeletedAndWhatIsKept(t *testing.T) {
	for kind, want := range map[string][]string{
		control.ProposalKindStorageClean: {"storage cleanup", "deploy service of this engine", "deleted for good", "cannot be restored",
			"Backups, run history, channels and settings are not touched", "inside their retention are kept"},
		control.ProposalKindHostStorageClean: {"host storage cleanup", "host service", "usage history", "deleted for good", "cannot be restored",
			"Backups, channels and settings are not touched"},
	} {
		b := kindsBackend()
		addCleanProposal(kind)(b)
		containsFlat(t, proposalOpen(t, b, true, cleanRow), want...)
		noProposalChange(t, b)
	}
}

func TestHookRefreshProposalViewSaysWhatHappensToTheReceiver(t *testing.T) {
	b := kindsBackend()
	addCleanProposal(control.ProposalKindHookRefresh)(b)
	m := proposalOpen(t, b, true, cleanRow)
	containsFlat(t, m, "webhook refresh", "listens on 127.0.0.1:8099, 2 hooks", "not reachable for a moment", "unit file differs", "Hooks, secrets and the address stay as they are")
	noProposalChange(t, b)

	b = kindsBackend()
	addCleanProposal(control.ProposalKindHookRefresh)(b)
	b.hook = HookServiceInfo{}
	m = proposalOpen(t, b, true, cleanRow)
	containsFlat(t, m, "not set up any more")
	send(m, "A")
	if m.modal != nil {
		t.Fatalf("a question opened:\n%s", m.render())
	}
}

func TestCleanProposalContentWithAMemberIsNotShown(t *testing.T) {
	b := kindsBackend()
	addCleanProposal(control.ProposalKindStorageClean)(b)
	b.proposalContents["p-0040"] = `{"all":true}`
	m := proposalOpen(t, b, true, cleanRow)
	if strings.Contains(flat(m.render()), "deleted for good") {
		t.Fatalf("the effect of unreadable content is shown:\n%s", m.render())
	}
}

func TestCleanApproveRunsTheCommandWithTheFingerprintShown(t *testing.T) {
	for kind, tc := range map[string]struct{ question, reply, done string }{
		control.ProposalKindStorageClean: {"Approve proposal p-0040 and delete the expired data of the deploy service of this engine for good?",
			`{"proposal":"p-0040","service":"system","freed_bytes":10}`, "The expired data of the deploy service is deleted"},
		control.ProposalKindHookRefresh: {"Approve proposal p-0040 and restart the webhook receiver?",
			`{"proposal":"p-0040","unit_written":false,"restarted":true}`, "The webhook receiver is restarted"},
	} {
		t.Run(kind, func(t *testing.T) {
			b := kindsBackend()
			addCleanProposal(kind)(b)
			m, f := sudoProposalOpen(t, i18n.English, b, cleanRow, map[string]string{"proposal approve": tc.reply})
			m.euid = func() int { return 0 }
			send(m, "A")
			args := approveArgsOf("p-0040")
			says(t, m, tc.question, "reads the proposal and what it acts on again")
			showsCommand(t, m, args)
			if len(f.reqs) != 0 {
				t.Fatalf("sudo ran before the answer: %+v", f.reqs)
			}
			send(m, "y")
			wantCommands(t, m, f, args)
			if got := b.actions(); slices.ContainsFunc(got, func(a string) bool { return strings.HasPrefix(a, "proposalapprove") }) {
				t.Fatalf("the service was called directly: %v", got)
			}
			contains(t, m, tc.done)
		})
	}
}

func TestHostCleanProposalsAskForTheCommandAtTheHostService(t *testing.T) {
	for kind, question := range map[string]string{
		control.ProposalKindHostStorageClean: "Approve proposal h-0010 and delete the expired data of the host service for good?",
		control.ProposalKindHookRefresh:      "Approve proposal h-0010 and restart the webhook receiver?",
	} {
		t.Run(kind, func(t *testing.T) {
			m, _ := systemModel(t, i18n.English, wideWidth, 40)
			b := m.backend.(*fakeBackend)
			info := hostCleanInfo(kind)
			b.proposals = append(b.proposals, info)
			b.proposalContents = map[string]string{"h-0010": `{}`}
			b.hook = HookServiceInfo{SetUp: true, Listen: "127.0.0.1:8099", Hooks: 1}
			toProposalsPage(t, m, &fakeHostProposals{list: []control.ProposalInfo{info}})
			send(m, "enter", "y")
			says(t, m, question)
			showsCommand(t, m, approveArgsOf("h-0010"))
			if got := b.proposalEngines; len(got) == 0 || got[0] != "show:h-0010@host" {
				t.Fatalf("proposal calls %v", got)
			}
		})
	}
}

func hostCleanInfo(kind string) control.ProposalInfo {
	return control.ProposalInfo{ID: "h-0010", Kind: kind, State: control.ProposalOpen, Fingerprint: "fp-h-0010", SubmitterUID: 1001,
		SubmitterName: "ana", Submitted: at(30, 15, 0), Expires: at(30, 15, 0).Add(control.ProposalLifetime), Reason: "disk is filling up"}
}

func TestGoldenProposalsViewStorageClean(t *testing.T) {
	goldenKindsWith(t, "proposals.view.clean", cleanRow, addCleanProposal(control.ProposalKindStorageClean))
}

func goldenHostClean(t *testing.T, prefix, kind string) {
	goldenSystem(t, prefix, func(t *testing.T, m *Model) {
		b := m.backend.(*fakeBackend)
		info := hostCleanInfo(kind)
		b.proposals = append(b.proposals, info)
		b.proposalContents = map[string]string{"h-0010": `{}`}
		b.hook = HookServiceInfo{SetUp: true, Running: true, Listen: "127.0.0.1:8099", Hooks: 2}
		toProposalsPage(t, m, &fakeHostProposals{list: []control.ProposalInfo{info}})
		send(m, "enter")
	})
}

func TestGoldenProposalsViewHostStorageClean(t *testing.T) {
	goldenHostClean(t, "proposals.view.hostclean", control.ProposalKindHostStorageClean)
}

func TestGoldenProposalsViewHookRefresh(t *testing.T) {
	goldenHostClean(t, "proposals.view.hook", control.ProposalKindHookRefresh)
}
