package tui

import (
	"encoding/json"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// stackKindFirstRow is the row of the first of the two proposals below those of kindsBackend: stack-promote, then
// stack-datadir.
const stackKindFirstRow = 3

// stackKindBackend adds an open stack-promote and an open stack-datadir proposal below those of kindsBackend. The
// stack demo has a missing directory, and the promotion of mail-relay to it sets one version.
func stackKindBackend() *fakeBackend {
	b := kindsBackend()
	b.status = control.StatusResult{Engine: control.EngineStatus{Stacks: []control.StackStatus{{Name: "demo", Findings: []control.FindingInfo{
		{Kind: findingDataDirMissing, Dirs: []control.DirInfo{{Path: "data/db", Owner: "999:999", Container: "999:999"}, {Path: "logs", Owner: "999:999"}}}}}}}}
	add := func(id, kind string, hour int, content any) {
		s := at(30, hour, 0)
		b.proposals = append(b.proposals, control.ProposalInfo{ID: id, Kind: kind, State: control.ProposalOpen,
			Fingerprint: "fp-" + id, SubmitterUID: 1001, SubmitterName: "ana", Submitted: s, Expires: s.Add(control.ProposalLifetime)})
		raw, _ := json.Marshal(content)
		b.proposalContents[id] = string(raw)
	}
	add("p-0020", control.ProposalKindStackPromote, 15, control.ProposalStackPromote{Stack: "demo", Source: "mail-relay", Reason: "release the tested version"})
	add("p-0021", control.ProposalKindStackDatadir, 14, control.ProposalStackDatadir{Stack: "demo", Mode: "0750", Reason: "after the import"})
	return b
}

func TestPromoteViewShowsTheSourceCommitAndTheVersionsInPlainWords(t *testing.T) {
	b := stackKindBackend()
	m := proposalOpen(t, b, true, stackKindFirstRow)
	contains(t, m, "stack promote", "stack: demo", "source: mail-relay", "release the tested version",
		"Effect if applied now", promoteCommit, "APP_VERSION: 1.4.2 -> 1.5.0", "not from its working copy", "rolled back", "approve", "reject")
	if len(b.proposalActs) != 0 || len(b.promotes) != 0 {
		t.Fatalf("something changed: %v %v", b.proposalActs, b.promotes)
	}
}

func TestPromoteApproveRunsTheCommandThroughSudoBoundToTheShownCommit(t *testing.T) {
	b := stackKindBackend()
	m, f := sudoProposalOpen(t, i18n.English, b, stackKindFirstRow, map[string]string{
		"proposal approve": `{"proposal":"p-0020","stack":"demo","source":"mail-relay","run":"20261101T040000Z-00000003","result":"succeeded"}`})
	send(m, "A")
	args := approveArgsOf("p-0020")
	says(t, m, "Approve proposal p-0020 and promote the versions of mail-relay to the stack demo?", promoteCommit, "APP_VERSION: 1.4.2 -> 1.5.0")
	showsCommand(t, m, args)
	if len(f.reqs) != 0 || len(b.promotes) != 0 {
		t.Fatalf("something ran before the answer: %+v %v", f.reqs, b.promotes)
	}
	send(m, "y")
	wantCommands(t, m, f, args)
	if len(b.promotes) != 0 || len(b.proposalApproves) != 0 {
		t.Fatalf("the service was called directly: %v %v", b.promotes, b.proposalApproves)
	}
	contains(t, m, "Promoted the versions of mail-relay to the stack demo.")
}

func TestPromoteCannotBeApprovedWithNothingToSet(t *testing.T) {
	b := stackKindBackend()
	b.promoteCheck = &control.PromoteCheckResult{Stack: "demo", Source: "mail-relay", SourceCommit: promoteCommit}
	m := proposalOpen(t, b, true, stackKindFirstRow)
	contains(t, m, "already has the versions of the source")
	send(m, "A")
	if len(b.proposalApproves) != 0 {
		t.Fatal("an approval went through")
	}
}

func TestDatadirViewShowsTheDirectoriesOwnerModeAndTheRun(t *testing.T) {
	b := stackKindBackend()
	m := proposalOpen(t, b, true, stackKindFirstRow+1)
	contains(t, m, "data directories", "stack: demo", "owner: the one the finding proposes", "mode: 0750", "after the import",
		"data/db", "logs", "owner 999:999", "mode 0750", "No existing directory is changed", "a run of the stack starts", "approve", "reject")
	if len(b.proposalActs) != 0 {
		t.Fatalf("something changed: %v", b.proposalActs)
	}
}

func TestDatadirApproveRunsTheCommandThroughSudo(t *testing.T) {
	b := stackKindBackend()
	m, f := sudoProposalOpen(t, i18n.English, b, stackKindFirstRow+1, map[string]string{
		"proposal approve": `{"proposal":"p-0021","stack":"demo","owner":"999:999","mode":"0750","created":"logs, data/db","run":"20261101T040000Z-00000003"}`})
	send(m, "A")
	args := approveArgsOf("p-0021")
	says(t, m, "Approve proposal p-0021 and create the missing data directories as 999:999 with mode 0750 and deploy the stack demo?")
	showsCommand(t, m, args)
	if len(f.reqs) != 0 {
		t.Fatalf("sudo ran before the answer: %+v", f.reqs)
	}
	send(m, "y")
	wantCommands(t, m, f, args)
	contains(t, m, "Created the data directories of the stack demo and started a run.")
}

func TestDatadirCannotBeApprovedWithoutADirectoryOrAnOwner(t *testing.T) {
	b := stackKindBackend()
	b.status.Engine.Stacks[0].Findings = nil
	m := proposalOpen(t, b, true, stackKindFirstRow+1)
	contains(t, m, "no missing data directory now")
	send(m, "A")
	if len(b.proposalApproves) != 0 {
		t.Fatal("an approval went through")
	}

	b = stackKindBackend()
	b.status.Engine.Stacks[0].Findings[0].Dirs[0].Owner = "1000:1000"
	m = proposalOpen(t, b, true, stackKindFirstRow+1)
	contains(t, m, "proposes no single owner")
	send(m, "A")
	if len(b.proposalApproves) != 0 {
		t.Fatal("an approval went through")
	}
}

func TestGoldenProposalsViewStackKinds(t *testing.T) {
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			for i, kind := range []string{"promote", "datadir"} {
				t.Run(name+"."+size+"."+kind, func(t *testing.T) {
					m := proposalModel(t, lang, stackKindBackend(), true, dim[0], dim[1])
					send(m, "go:proposals")
					for range stackKindFirstRow + i {
						send(m, "down")
					}
					send(m, "enter")
					screen := m.render()
					checkScreen(t, screen, dim[0], dim[1])
					checkGolden(t, "proposals.view."+kind+"."+name+"."+size+".golden", screen+"\n")
				})
			}
		}
	}
}
