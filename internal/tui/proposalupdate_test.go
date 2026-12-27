package tui

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const updVersionRow = 0

// updVersionContent is the content of an update-version proposal for the stack demo-stack, bound to head.
func updVersionContent(version, head string) string {
	raw, _ := json.Marshal(control.ProposalUpdateVersion{Stack: "demo-stack", Variable: "APP_VERSION", Version: version,
		Base: control.ProposalUpdateVersionBase{Version: "1.4.0", Head: head}})
	return string(raw)
}

// updVersionBackend holds one open update-version proposal. The stack demo-stack is at 1.4.0, its ceiling is 1.4.2 and 2.1.0
// is the newer major version.
func updVersionBackend(content string) *fakeBackend {
	b := proposalBackend()
	s := at(30, 18, 0)
	b.proposals = []control.ProposalInfo{{ID: "p-0030", Kind: control.ProposalKindUpdateVersion, State: control.ProposalOpen, Fingerprint: "fp-p-0030",
		SubmitterUID: 1001, SubmitterName: "ana", Submitted: s, Expires: s.Add(control.ProposalLifetime),
		Reason: "The new major version fixes the export we need."}}
	b.proposalContents = map[string]string{"p-0030": content}
	b.updates = control.UpdatesResult{Stacks: []control.StackUpdates{{Name: "demo-stack", Items: []control.UpdateInfo{
		{Variable: "APP_VERSION", Image: "example/app", Current: "1.4.0", Selected: "1.4.2", MajorAvailable: "2.1.0", Status: "update"}}}}}
	b.changelogs = map[string]control.ChangelogResult{"demo-stack": {Stack: "demo-stack", Items: []control.ChangelogInfo{
		{Variable: "APP_VERSION", Current: "1.4.0", Target: "2.1.0", Source: "example/app", Link: "https://example.invalid/app/releases"}}}}
	return b
}

func TestUpdateViewShowsMoveMajorWarningStepsAndNotes(t *testing.T) {
	m := proposalOpen(t, updVersionBackend(updVersionContent("2.1.0", commitA)), false, updVersionRow)
	contains(t, m, "update to a version", "stack: demo-stack", "variable: APP_VERSION", "move: 1.4.0 -> 2.1.0")
	containsFlat(t, m, "above the ceiling of the stack", "Qatlas Host does not detect changes in how the app is built or configured",
		"Steps: the new version is pulled", "release notes: https://example.invalid/app/releases",
		"why proposed: The new major version fixes the export we need.")
}

func TestUpdateViewWithinTheCeilingHasNoWarning(t *testing.T) {
	m := proposalOpen(t, updVersionBackend(updVersionContent("1.4.2", commitA)), false, updVersionRow)
	containsFlat(t, m, "within the ceiling of the stack")
	if strings.Contains(flat(m.render()), "does not detect") {
		t.Fatal("a version within the ceiling warns about structure")
	}
}

func TestUpdateViewMasksControlCharacters(t *testing.T) {
	b := updVersionBackend(updVersionContent("2.1.0", commitA))
	b.proposals[0].Reason = "look\x1b]0;title\x07 here"
	b.changelogs["demo-stack"] = control.ChangelogResult{Stack: "demo-stack", Items: []control.ChangelogInfo{
		{Variable: "APP_VERSION", Link: "https://example.invalid/\x1b[31mred"}}}
	m := proposalOpen(t, b, false, updVersionRow)
	if screen := m.render(); strings.ContainsAny(screen, "\x1b\x07") {
		t.Fatalf("control characters reach the screen:\n%q", screen)
	}
}

func TestUpdateWithAChangedBindingCannotBeApproved(t *testing.T) {
	for name, want := range map[string]string{
		"head":    "no longer at the commit this proposal was made for",
		"version": "no longer has the version this proposal was made for",
	} {
		b := updVersionBackend(updVersionContent("2.1.0", commitA))
		if name == "head" {
			b.status.Engine.Sources[0].Head = commitB
		} else {
			b.updates.Stacks[0].Items[0].Current = "1.4.1"
		}
		m := proposalOpen(t, b, false, updVersionRow)
		containsFlat(t, m, want)
		if m.canApprove() {
			t.Fatalf("%s: approving is offered", name)
		}
	}
}

func TestUpdateWithUnreadableContentCannotBeShown(t *testing.T) {
	m := proposalOpen(t, updVersionBackend(`{"stack":"demo-stack","version":"2.1.0"}`), false, updVersionRow)
	if m.canApprove() {
		t.Fatal("approving is offered")
	}
	contains(t, m, "cannot be read")
}

func TestUpdateApproveRunsTheCommandWithTheFingerprint(t *testing.T) {
	b := updVersionBackend(updVersionContent("2.1.0", commitA))
	m, f := sudoProposalOpen(t, i18n.English, b, updVersionRow, map[string]string{
		"proposal approve": `{"proposal":"p-0030","stack":"demo-stack","variable":"APP_VERSION","version":"2.1.0","result":"updated"}`})
	send(m, "y")
	args := []string{"proposal", "approve", "p-0030", "--fingerprint", "fp-p-0030", "--confirm", "--output", "json"}
	says(t, m, "Approve proposal p-0030 and update the stack", "above the ceiling", "does not detect changes")
	showsCommand(t, m, args)
	if len(f.reqs) != 0 {
		t.Fatalf("sudo ran before the answer: %+v", f.reqs)
	}
	send(m, "y")
	wantCommands(t, m, f, args)
	contains(t, m, "The stack demo-stack is updated: APP_VERSION is now at 2.1.0")
	if len(b.updateArgs) != 0 || len(b.proposalApproves) != 0 {
		t.Fatalf("the service was called directly: %+v %+v", b.updateArgs, b.proposalApproves)
	}
}

func TestGoldenProposalsViewUpdate(t *testing.T) { goldenUpdateProposal(t, "proposals.view.update") }

func TestGoldenProposalsApproveUpdate(t *testing.T) {
	goldenUpdateProposal(t, "proposals.approve.update", "y")
}

// goldenUpdateProposal draws the update-version proposal after keys, opened from the list.
func goldenUpdateProposal(t *testing.T, prefix string, keys ...string) {
	t.Helper()
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m := proposalModel(t, lang, updVersionBackend(updVersionContent("2.1.0", commitA)), false, dim[0], dim[1])
				m.euid = func() int { return 1000 }
				m.root = (&fakeRoot{}).hook()
				send(m, "go:proposals", "enter")
				send(m, keys...)
				screen := m.render()
				checkScreen(t, screen, dim[0], dim[1])
				checkGolden(t, prefix+"."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}
