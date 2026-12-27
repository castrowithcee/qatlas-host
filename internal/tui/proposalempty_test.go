package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
)

const emptyAdded = `{"id":"srv-empty-example","path":"` + emptyDir + `","kind":"local","head":"` + commitB + `","changed_paths":0}`

// emptyProposals is the proposal backend whose folder to add is the missing one: row 1 carries an address, row 0 none.
func emptyProposals() *fakeBackend {
	b := withEmptyDir(approveBackend())
	b.proposalContents["p-0004"] = `{"path":"` + emptyDir + `","url":"` + proposalURL + `"}`
	b.proposalContents["p-0005"] = `{"path":"` + emptyDir + `"}`
	b.proposals[0].Reason, b.proposals[1].Reason = "", ""
	return b
}

// A proposal with an address is a clone as before, although the folder without the address is the empty case.
func TestProposalApproveEmptyFolderWithAddressClonesAsRoot(t *testing.T) {
	b := emptyProposals()
	m := proposalOpen(t, b, true, 1)
	contains(t, m, "case: clone")
	send(m, "y")
	// The address is known, so the clone is not asked again: the host key is.
	contains(t, m, "Trust this host key for", proposalURL)
	send(m, "y")
	contains(t, m, "Approve proposal p-0004 and apply these changes to "+emptyDir+"?", "The host key is stored")
	send(m, "y")
	if len(b.sourceAdds) != 0 || len(b.repoSet) != 1 || b.repoSet[0].URL != proposalURL || b.repoSet[0].Dir != emptyDir {
		t.Fatalf("adds %+v, binds %+v", b.sourceAdds, b.repoSet)
	}
	if len(b.proposalResults) != 1 || !b.proposalResults[0].Applied || !slices.Contains(b.inspectURLs, proposalURL) {
		t.Fatalf("results %+v, inspect addresses %q", b.proposalResults, b.inspectURLs)
	}
}

func TestProposalApproveEmptyFolderWithAddressClonesWithoutRoot(t *testing.T) {
	b := emptyProposals()
	clone := strings.ReplaceAll(inspectJSON(t, b.inspectsURL[emptyDir], true, nil), effectExample, "effect-of-the-clone")
	m, f := sudoProposalOpen(t, i18n.English, b, 1, map[string]string{
		"source inspect": inspectJSON(t, b.inspects[emptyDir], true, nil), "repo probe": probeJSON, "proposal approve": cloneJSON})
	plain := f.reports
	f.reports = func(argv []string) string {
		if len(argv) > 3 && argv[2] == "source" && argv[3] == "inspect" && slices.Contains(argv, "--url") {
			return clone
		}
		return plain(argv)
	}
	send(m, "y")
	// The address is known, so the clone is not asked again: the host key is.
	contains(t, m, "Read the host key of the server of", proposalURL)
	send(m, "ctrl+s", "y", "y")
	args := approveArgsOf("p-0004", "--url", proposalURL, "--host-key-fingerprint", fingerprint, "--expect-effect", "effect-of-the-clone")
	showsCommand(t, m, args)
	send(m, "y")
	inspect := []string{"source", "inspect", "--url", proposalURL, "--output", "json", "--", emptyDir}
	wantCommands(t, m, f, inspectArgs(emptyDir), inspect, probeArgs(proposalURL), args)
	untouched(t, b)
}

// A proposal without an address offers the empty folder and nothing else; yes approves it.
func TestProposalApproveEmptyFolderWithoutAddressCreatesItAsRoot(t *testing.T) {
	b := emptyProposals()
	m := proposalOpen(t, b, true, 0)
	send(m, "y")
	contains(t, m, "Approve proposal p-0005 and apply these changes to "+emptyDir+"?", "no remote")
	if strings.Contains(m.render(), "clone a repository") {
		t.Fatalf("the clone is offered:\n%s", m.render())
	}
	send(m, "w")
	if m.set.form != nil {
		t.Fatal("the key for the clone had an effect")
	}
	send(m, "y")
	if len(b.sourceAdds) != 1 || b.sourceAdds[0].Path != emptyDir || b.sourceAdds[0].URL != "" || len(b.repoSet) != 0 {
		t.Fatalf("adds %+v, binds %+v", b.sourceAdds, b.repoSet)
	}
	if len(b.proposalApproves) != 1 || len(b.proposalResults) != 1 || !b.proposalResults[0].Applied {
		t.Fatalf("approves %+v, results %+v", b.proposalApproves, b.proposalResults)
	}
}

func TestProposalApproveEmptyFolderWithoutAddressCreatesItWithoutRoot(t *testing.T) {
	b := emptyProposals()
	m, f := sudoProposalOpen(t, i18n.English, b, 0, map[string]string{
		"source inspect": inspectJSON(t, b.inspects[emptyDir], true, nil), "proposal approve": emptyAdded})
	send(m, "y")
	says(t, m, "Approve proposal p-0005 and apply these changes to "+emptyDir+"?")
	args := approveArgsOf("p-0005", "--expect-effect", effectExample)
	showsCommand(t, m, args)
	if strings.Contains(m.render(), "clone a repository") {
		t.Fatalf("the clone is offered:\n%s", m.render())
	}
	send(m, "y")
	wantCommands(t, m, f, inspectArgs(emptyDir), args)
	untouched(t, b)
	contains(t, m, "The stack folder "+emptyDir+" is added")
}
