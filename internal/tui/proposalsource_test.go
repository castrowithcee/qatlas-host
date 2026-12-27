package tui

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const (
	srcReason  = "Our bot changed the version of the demo stack."
	srcCompose = "diff --git a/demo-stack/compose.yaml b/demo-stack/compose.yaml\n--- a/demo-stack/compose.yaml\n+++ b/demo-stack/compose.yaml\n@@ -1 +1 @@\n-image: web:1\n+image: web:2\n"
)

// sourceContent is the stored content of a source-changes proposal for the two changed files of the demo folder.
func sourceContent(action, head string) string {
	raw, _ := json.Marshal(control.ProposalSourceChanges{Source: stackDir, Action: action, Files: []string{envFile, composeFile}, // sorted, as the service stores them
		Head: head, Hashes: map[string]string{composeFile: "h1", envFile: "h2"}})
	return string(raw)
}

// sourceBackend holds one open source-changes proposal whose head and files are still as proposed.
func sourceBackend(action, head string) *fakeBackend {
	b := changesBackend()
	b.folderList = control.SourceListResult{Sources: []control.SourceStatus{{ID: "srv-stacks-example", Path: stackDir, Head: commitA}}}
	b.diffs[composeFile] = srcCompose
	s := at(30, 18, 0)
	b.proposals = []control.ProposalInfo{{ID: "p-0030", Kind: control.ProposalKindSourceChanges, State: control.ProposalOpen,
		Fingerprint: "fp-p-0030", SubmitterUID: 1001, SubmitterName: "ana", Reason: srcReason, Submitted: s, Expires: s.Add(control.ProposalLifetime)}}
	b.proposalContents = map[string]string{"p-0030": sourceContent(action, head)}
	return b
}

func TestSourceChangesViewShowsStacksConsequenceAndFilesWithoutDiffForNonRoot(t *testing.T) {
	m := proposalOpen(t, sourceBackend(control.SourceChangesCommit, commitA), false, 0)
	contains(t, m, "local changes", "folder: "+stackDir, "action: commit these files", "files (2):", composeFile, envFile,
		"affected stacks: demo-stack", "a run deploys the affected stacks again", "Only root sees the diff")
	if s := m.render(); strings.Contains(s, "APP_VERSION") || strings.Contains(s, "image: web:2") || strings.Contains(s, "!!") {
		t.Fatalf("a diff or a warning shows without root:\n%s", s)
	}
	if !m.canApprove() {
		t.Fatal("approving is not offered")
	}
}

func TestSourceChangesViewShowsTheDiffOfEveryFileForRoot(t *testing.T) {
	m := proposalOpen(t, sourceBackend(control.SourceChangesCommit, commitA), true, 0)
	m.scrollArea(&m.pv.scroll).SetOffset(0)
	contains(t, m, "-APP_VERSION=1.4.2", "+APP_VERSION=1.5.0", "-image: web:1")
	send(m, "end")
	contains(t, m, "+image: web:2")
	if strings.Contains(m.render(), "Only root sees") {
		t.Fatal("root is told only root sees the diff")
	}
	if strings.Contains(m.pv.kind.sig, "APP_VERSION") {
		t.Fatal("a diff is part of the signature")
	}
}

func TestSourceChangesDiscardIsMarkedAsDeleting(t *testing.T) {
	m := proposalOpen(t, sourceBackend(control.SourceChangesDiscard, commitA), false, 0)
	contains(t, m, "action: DISCARD", "!! The local changes of these files are deleted")
	if strings.Contains(m.render(), "deploys the affected stacks") {
		t.Fatal("a discard promises a run")
	}
}

func TestSourceChangesWithAMovedHeadOrFileCannotBeApproved(t *testing.T) {
	moved := sourceBackend(control.SourceChangesCommit, commitB)
	m := proposalOpen(t, moved, false, 0)
	contains(t, m, "The folder changed since the proposal was submitted")
	if m.canApprove() {
		t.Fatal("approving is offered after the head moved")
	}
	gone := sourceBackend(control.SourceChangesCommit, commitA)
	gone.changes[stackDir] = gone.changes[stackDir][:1]
	if m = proposalOpen(t, gone, false, 0); m.canApprove() {
		t.Fatal("approving is offered after a file is no longer changed")
	}
}

func TestSourceChangesMasksControlCharactersOfPathsAndReason(t *testing.T) {
	b := sourceBackend(control.SourceChangesCommit, commitA)
	b.proposals[0].Reason = "look\x1b]0;title\x07 here"
	raw := sourceContent(control.SourceChangesCommit, commitA)
	b.proposalContents["p-0030"] = strings.ReplaceAll(raw, envFile, "demo-stack/a\\u001b[2Jb")
	b.changes[stackDir][0].Path = "demo-stack/a\x1b[2Jb"
	m := proposalOpen(t, b, false, 0)
	if s := m.render(); strings.ContainsAny(s, "\x1b\x07") {
		t.Fatalf("control characters reach the screen:\n%q", s)
	}
}

func TestSourceChangesApproveRunsTheCommandThroughSudo(t *testing.T) {
	b := sourceBackend(control.SourceChangesCommit, commitA)
	m, f := sudoProposalOpen(t, i18n.English, b, 0, map[string]string{
		"proposal approve": `{"proposal":"p-0030","path":"` + stackDir + `","commit":"2222222222222222222222222222222222222222","committed":["` + composeFile + `","` + envFile + `"]}`})
	args := []string{"proposal", "approve", "p-0030", "--fingerprint", "fp-p-0030", "--confirm", "--output", "json"}
	send(m, "y")
	says(t, m, "Approve proposal p-0030 and commit these files?", "affected stacks: demo-stack")
	showsCommand(t, m, args)
	if len(f.reqs) != 0 {
		t.Fatalf("sudo ran before the answer: %+v", f.reqs)
	}
	send(m, "y")
	wantCommands(t, m, f, args)
	contains(t, m, "Committed 2 files as 2222222")
}

func TestSourceChangesDiscardApproveSaysItDeletes(t *testing.T) {
	m, f := sudoProposalOpen(t, i18n.English, sourceBackend(control.SourceChangesDiscard, commitA), 0, map[string]string{
		"proposal approve": `{"proposal":"p-0030","path":"` + stackDir + `","discarded":["` + composeFile + `"]}`})
	send(m, "y")
	says(t, m, "Approve proposal p-0030 and DELETE the local changes of these files?", "cannot be brought back")
	send(m, "y")
	if len(commandsOf(f)) != 1 {
		t.Fatalf("commands %v", commandsOf(f))
	}
	contains(t, m, "Discarded the local changes of 1 files.")
}

func TestSourceChangesWithBadContentCannotBeShown(t *testing.T) {
	b := sourceBackend(control.SourceChangesCommit, commitA)
	b.proposalContents["p-0030"] = `{"source":"relative","action":"commit","files":["a"],"head":"x","hashes":{"a":"h"}}`
	m := proposalOpen(t, b, false, 0)
	contains(t, m, "cannot be read")
	if m.canApprove() {
		t.Fatal("approving is offered")
	}
}

func TestSourceChangesGoldens(t *testing.T) {
	for _, c := range []struct {
		prefix string
		action string
		root   bool
	}{
		{"proposals.view.sourcechanges", control.SourceChangesCommit, true},
		{"proposals.view.sourcechanges.user", control.SourceChangesCommit, false},
		{"proposals.view.sourcechanges.discard", control.SourceChangesDiscard, false},
	} {
		for name, lang := range goldenLangs {
			for size, dim := range goldenFormSizes {
				t.Run(c.prefix+"."+name+"."+size, func(t *testing.T) {
					m := proposalModel(t, lang, sourceBackend(c.action, commitA), c.root, dim[0], dim[1])
					send(m, "go:proposals", "enter")
					screen := m.render()
					checkScreen(t, screen, dim[0], dim[1])
					checkGolden(t, c.prefix+"."+name+"."+size+".golden", screen+"\n")
				})
			}
		}
	}
}

func TestGoldenProposalsApproveSourceChanges(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				m, _ := sudoProposalAt(t, lang, sourceBackend(control.SourceChangesDiscard, commitA), 0, nil, dim[0], dim[1])
				send(m, "y")
				screen := m.render()
				checkScreen(t, screen, dim[0], dim[1])
				checkGolden(t, "proposals.approve.sourcechanges."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}
