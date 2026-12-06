package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const followRef = "refs/qhost/kept/20261204T000000Z"

func divergedBackend() *fakeBackend {
	b := foldersBackend()
	b.status.Engine.Sources[0].PollError = "the working copy has commits the branch lacks; run 'sudo qhost source follow-remote <id|path>'"
	return b
}

// As root the preview and the follow are service calls, the follow bound to the commits the preview showed.
func TestFollowRemoteAsRootPreviewsThenFollows(t *testing.T) {
	b := divergedBackend()
	m := newTestModel(t, i18n.English, b, wideWidth, 40)
	m.euid = func() int { return 0 }
	onFolder(t, m, stackDir)
	contains(t, m, "follow remote")
	send(m, "o", "y")
	says(t, m, "Follow the remote of "+stackDir+" and leave 1 local commit(s) behind?", "local tweak", "Deployed again: web")
	if len(b.follows) != 1 || b.follows[0].Head != "" {
		t.Fatalf("calls before the answer: %+v", b.follows)
	}
	send(m, "y")
	if len(b.follows) != 2 || b.follows[1] != (control.SourceFollowRemoteArgs{Path: stackDir, Head: commitA, Remote: commitB}) {
		t.Fatalf("calls %+v", b.follows)
	}
	contains(t, m, followRef)
}

// Without root both steps run the command through sudo, the second with the commits of the preview.
func TestFollowRemoteWithoutRootRunsTheCommandTwice(t *testing.T) {
	b := divergedBackend()
	m, f := sudoDetailModel(t, i18n.English, b, wideWidth, 40)
	f.report = `{"path":"` + stackDir + `","head":"` + commitA + `","remote":"` + commitB + `","commits":[{"id":"` + commitA +
		`","author":"Ada","subject":"local tweak"}],"redeploy":["web"],"followed":false}`
	onFolder(t, m, stackDir)
	send(m, "o")
	says(t, m, "sudo qhost source follow-remote --output json -- "+stackDir)
	send(m, "y")
	says(t, m, "local tweak", "sudo qhost source follow-remote --head "+commitA+" --remote "+commitB)
	f.report = `{"path":"` + stackDir + `","head":"` + commitA + `","remote":"` + commitB + `","followed":true,"ref":"` + followRef + `"}`
	send(m, "y")
	contains(t, m, followRef)
}

// A folder whose poll has no such failure offers nothing.
func TestFollowRemoteIsOnlyOfferedForADivergedFolder(t *testing.T) {
	b := foldersBackend()
	m := newTestModel(t, i18n.English, b, wideWidth, 40)
	m.euid = func() int { return 0 }
	onFolder(t, m, stackDir)
	send(m, "o")
	contains(t, m, "no commits its remote lacks")
	if len(b.follows) != 0 {
		t.Fatalf("calls %+v", b.follows)
	}
}
