package service_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const editedEnv = "WEB_VERSION=9.9.9-private\n"

func submitChanges(t *testing.T, h *harness, p *peers, dir, action string, files ...string) (control.ProposalInfo, error) {
	t.Helper()
	p.as(exampleAdmin)
	defer p.as(0)
	content, _ := json.Marshal(control.ProposalSourceChangesInput{Source: dir, Action: action, Files: files})
	var info control.ProposalInfo
	err := h.call(control.ProposalSubmitCommand, control.ProposalSubmitArgs{Kind: control.ProposalKindSourceChanges,
		Content: content, Reason: "demo"}, &info)
	return info, err
}

func bindingOf(t *testing.T, h *harness, id string) (control.ProposalSourceChanges, control.ProposalShowResult) {
	t.Helper()
	var shown control.ProposalShowResult
	if err := h.call(control.ProposalShowCommand, control.ProposalIDArgs{ID: id}, &shown); err != nil {
		t.Fatal(err)
	}
	var c control.ProposalSourceChanges
	if err := json.Unmarshal(shown.Content, &c); err != nil {
		t.Fatal(err)
	}
	return c, shown
}

func TestSourceChangesProposalNeedsNoRootAndHoldsPathsAndHashesOnly(t *testing.T) {
	p := &peers{}
	var seen atomic.Pointer[control.Registry]
	h, dir := changesHarness(t, withPeers(t, p, &seen))
	head := headOf(t, dir)
	writeTree(t, dir, map[string]string{"web/.env": editedEnv})
	if err := os.Remove(filepath.Join(dir, "web/old.txt")); err != nil {
		t.Fatal(err)
	}

	info, err := submitChanges(t, h, p, dir, "commit", "web/old.txt", "web/.env", "web/.env")
	if err != nil {
		t.Fatal(err)
	}
	c, shown := bindingOf(t, h, info.ID)
	if c.Source != dir || c.Action != "commit" || c.Head != head || strings.Join(c.Files, ",") != "web/.env,web/old.txt" || !c.Valid() {
		t.Fatalf("content = %+v", c)
	}
	p.as(exampleAdmin)
	var list control.ProposalListResult
	if err := h.call(control.ProposalListCommand, nil, &list); err != nil {
		t.Fatal(err)
	}
	listed, _ := json.Marshal(list)
	if strings.Contains(string(shown.Content)+string(listed), "9.9.9") || len(list.Proposals) != 1 {
		t.Fatalf("a file content is in the proposal: %s %s", shown.Content, listed)
	}
	// Nothing was changed by submitting.
	if headOf(t, dir) != head || fileText(t, filepath.Join(dir, "web/.env")) != editedEnv {
		t.Fatal("submitting changed the folder")
	}
}

func TestSourceChangesProposalIsRefusedWhenCommitOrDiscardWouldRefuse(t *testing.T) {
	p := &peers{}
	var seen atomic.Pointer[control.Registry]
	h, dir := changesHarness(t, withPeers(t, p, &seen))
	writeTree(t, dir, map[string]string{"web/.env": editedEnv, "web/secrets.env": "TOKEN=demo\n"})
	if err := os.Symlink("/etc/hostname", filepath.Join(dir, "web/link")); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"web/secrets.env", "web/missing.txt", "../db/.env", "/etc/passwd", "web", "web/\x1b[2J"} {
		_, err := submitChanges(t, h, p, dir, "commit", "web/.env", bad)
		if err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	_, err := submitChanges(t, h, p, dir, "commit", "web/link")
	wantCode(t, err, control.CodeInvalid)
	_, err = submitChanges(t, h, p, dir+"-other", "commit", "web/.env")
	wantCode(t, err, control.CodeNoSuchSource)
	_, err = submitChanges(t, h, p, dir, "delete", "web/.env")
	wantCode(t, err, control.CodeInvalid)
	_, err = submitChanges(t, h, p, dir, "commit")
	wantCode(t, err, control.CodeInvalid)
	// A field of the binding cannot be set by a submitter.
	p.as(exampleAdmin)
	raw := `{"source":"` + dir + `","action":"commit","files":["web/.env"],"head":"` + headOf(t, dir) + `"}`
	err = h.call(control.ProposalSubmitCommand, control.ProposalSubmitArgs{Kind: control.ProposalKindSourceChanges, Content: json.RawMessage(raw)}, nil)
	wantCode(t, err, control.CodeInvalid)

	// A stack that does not load refuses the commit, not the discard.
	p.as(0)
	writeTree(t, dir, map[string]string{"web/compose.yaml": "services: [broken\n"})
	_, err = submitChanges(t, h, p, dir, "commit", "web/.env", "web/compose.yaml")
	wantCode(t, err, control.CodeUnreadable)
	if _, err = submitChanges(t, h, p, dir, "discard", "web/compose.yaml"); err != nil {
		t.Fatal(err)
	}
}

func TestSourceChangesBindingRefusesAChangedFileOrHeadWithProposalChanged(t *testing.T) {
	p := &peers{}
	var seen atomic.Pointer[control.Registry]
	h, dir := changesHarness(t, withPeers(t, p, &seen))
	writeTree(t, dir, map[string]string{"web/.env": editedEnv, "db/.env": "WEB_VERSION=2.0.0\n"})
	commit, err := submitChanges(t, h, p, dir, "commit", "web/.env")
	if err != nil {
		t.Fatal(err)
	}
	discard, err := submitChanges(t, h, p, dir, "discard", "db/.env")
	if err != nil {
		t.Fatal(err)
	}
	cc, _ := bindingOf(t, h, commit.ID)
	dc, _ := bindingOf(t, h, discard.ID)
	cb, db := cc.Binding(), dc.Binding()

	// A file that changed after the submission, by one byte.
	writeTree(t, dir, map[string]string{"web/.env": editedEnv + "#"})
	_, err = h.commitWith(dir, cc.Head, &cb, "web/.env")
	wantCode(t, err, control.CodeProposalChanged)
	if headOf(t, dir) != cc.Head {
		t.Fatal("a changed file was committed")
	}
	// The same content back again is the proposal again.
	writeTree(t, dir, map[string]string{"web/.env": editedEnv})
	res, err := h.commitWith(dir, cc.Head, &cb, "web/.env")
	if err != nil || res.Commit != headOf(t, dir) {
		t.Fatalf("commit = %+v, %v", res, err)
	}
	// The head moved with that commit, so the binding of the discard does not hold any more.
	var dres control.SourceDiscardResult
	err = h.call(control.SourceDiscardCommand, control.SourceDiscardArgs{Path: dir, Files: dc.Files, Binding: &db}, &dres)
	wantCode(t, err, control.CodeProposalChanged)
	if fileText(t, filepath.Join(dir, "db/.env")) != "WEB_VERSION=2.0.0\n" {
		t.Fatal("a changed head discarded the file")
	}
}

func TestSourceChangesDiscardRunsWithItsBinding(t *testing.T) {
	p := &peers{}
	var seen atomic.Pointer[control.Registry]
	h, dir := changesHarness(t, withPeers(t, p, &seen))
	writeTree(t, dir, map[string]string{"db/.env": "WEB_VERSION=2.0.0\n"})
	info, err := submitChanges(t, h, p, dir, "discard", "db/.env")
	if err != nil {
		t.Fatal(err)
	}
	c, _ := bindingOf(t, h, info.ID)
	b := c.Binding()
	var res control.SourceDiscardResult
	if err := h.call(control.SourceDiscardCommand, control.SourceDiscardArgs{Path: dir, Files: c.Files, Binding: &b}, &res); err != nil {
		t.Fatal(err)
	}
	if fileText(t, filepath.Join(dir, "db/.env")) != "WEB_VERSION=1.0.0\n" {
		t.Fatal("the file was not restored")
	}
}

func (h *harness) commitWith(dir, head string, b *control.SourceBinding, files ...string) (control.SourceCommitResult, error) {
	var res control.SourceCommitResult
	err := h.call(control.SourceCommitCommand, control.SourceCommitArgs{Path: dir, Files: files, Head: head, SudoUID: 1000, Binding: b}, &res)
	return res, err
}
