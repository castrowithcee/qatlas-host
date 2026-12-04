package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const mergeCommit = "3333333333333333333333333333333333333333"

// As root the preview and the merge are service calls, the merge bound to the commits the preview showed.
func TestMergeRemoteAsRootPreviewsThenMerges(t *testing.T) {
	b := divergedBackend()
	m := newTestModel(t, i18n.English, b, wideWidth, 40)
	m.euid = func() int { return 0 }
	onFolder(t, m, stackDir)
	contains(t, m, "merge remote")
	send(m, "_", "y")
	says(t, m, "Merge the remote into 1 local commit(s) of", "local tweak", "Deployed again: web")
	if len(b.merges) != 1 || b.merges[0].Head != "" {
		t.Fatalf("calls before the answer: %+v", b.merges)
	}
	send(m, "y")
	if len(b.merges) != 2 || b.merges[1] != (control.SourceMergeRemoteArgs{Path: stackDir, Head: commitA, Remote: commitB}) {
		t.Fatalf("calls %+v", b.merges)
	}
	contains(t, m, mergeCommit)
}

// Without root both steps run the command through sudo, the second with the commits of the preview.
func TestMergeRemoteWithoutRootRunsTheCommandTwice(t *testing.T) {
	b := divergedBackend()
	m, f := sudoDetailModel(t, i18n.English, b, wideWidth, 40)
	f.report = `{"path":"` + stackDir + `","head":"` + commitA + `","remote":"` + commitB + `","commits":[{"id":"` + commitA +
		`","author":"Ada","subject":"local tweak"}],"redeploy":["web"]}`
	onFolder(t, m, stackDir)
	send(m, "_")
	says(t, m, "sudo qhost source merge-remote --output json -- "+stackDir)
	send(m, "y")
	says(t, m, "local tweak", "sudo qhost source merge-remote --head "+commitA+" --remote "+commitB)
	f.report = `{"path":"` + stackDir + `","head":"` + commitA + `","remote":"` + commitB + `","merged":true,"commit":"` + mergeCommit + `"}`
	send(m, "y")
	contains(t, m, mergeCommit)
}

// A folder whose poll has no such failure offers nothing.
func TestMergeRemoteIsOnlyOfferedForADivergedFolder(t *testing.T) {
	b := foldersBackend()
	m := newTestModel(t, i18n.English, b, wideWidth, 40)
	m.euid = func() int { return 0 }
	onFolder(t, m, stackDir)
	send(m, "_")
	contains(t, m, "no commits its remote lacks")
	if len(b.merges) != 0 {
		t.Fatalf("calls %+v", b.merges)
	}
}
