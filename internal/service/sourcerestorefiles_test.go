package service_test

import (
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/service"
)

func (h *harness) restoreFiles(dir, commit string, files ...string) (control.SourceRestoreFilesResult, error) {
	var res control.SourceRestoreFilesResult
	err := h.call(control.SourceRestoreFilesCommand, control.SourceRestoreFilesArgs{Path: dir, Files: files, Commit: commit, SudoUID: 1000}, &res)
	return res, err
}

func TestRestoreFilesCommitsTheEarlierStateAndNoRunTakesTheChangeInTheFolder(t *testing.T) {
	clock := &svcClock{now: noon}
	dep := &fakeDeployer{}
	h := startWith(t, dep, func(c *service.Config) { c.Git = nil }, withDocker(&fakeDocker{}), withClock(clock, nil))
	dir := localRepo(t, map[string]string{
		"web/compose.yaml": confCompose, "web/.env": "WEB_VERSION=1.2.3\n", "db/compose.yaml": webCompose, "db/.env": "WEB_VERSION=1.0.0\n",
	})
	if _, err := h.sourceAdd(dir); err != nil {
		t.Fatal(err)
	}
	before := headOf(t, dir)
	h.advanceUntil(clock, time.Hour, "web deployed", func(st control.StatusResult) bool { return deployedAndFree(st, "web", before) })
	writeTree(t, dir, map[string]string{"web/.env": "WEB_VERSION=2.0.0\n"})
	changed, err := h.commitPaths(dir, before, "web/.env")
	if err != nil {
		t.Fatal(err)
	}
	h.advanceUntil(clock, time.Hour, "the change deployed", func(st control.StatusResult) bool { return deployedAndFree(st, "web", changed.Commit) })
	pulls := dep.pullsOf("web")

	const hand = "WEB_VERSION=1.2.3\nHAND=1\n"
	writeTree(t, dir, map[string]string{"web/.env": hand})
	res, err := h.restoreFiles(dir, before, "web/.env", "web/compose.yaml")
	if err != nil || res.Commit != headOf(t, dir) || res.Commit == changed.Commit {
		t.Fatalf("restore = %+v, %v", res, err)
	}
	if again, err := h.restoreFiles(dir, before, "web/.env"); err != nil || again.Commit != "" {
		t.Fatalf("a second time = %+v, %v", again, err)
	}
	// db runs at a commit of its own, so the service looked at the source after the restore.
	writeTree(t, dir, map[string]string{"db/.env": "WEB_VERSION=2.0.0\n"})
	other, err := h.commitPaths(dir, res.Commit, "db/.env")
	if err != nil {
		t.Fatal(err)
	}
	h.advanceUntil(clock, time.Hour, "db deployed", func(st control.StatusResult) bool { return deployedAndFree(st, "db", other.Commit) })
	if n := dep.pullsOf("web"); n != pulls || fileText(t, filepath.Join(dir, "web/.env")) != hand {
		t.Fatalf("%d runs of web, want %d", n, pulls)
	}
	if left, err := h.changes(dir); err != nil || len(left.Changes) != 1 || left.Changes[0].Path != "web/.env" {
		t.Fatalf("changes %+v, %v", left, err)
	}
}

func TestRestoreFilesRefusals(t *testing.T) {
	p := &peers{}
	h, dir := changesHarness(t, withPeers(t, p, &atomic.Pointer[control.Registry]{}))
	head := headOf(t, dir)
	for code, args := range map[string][]string{
		control.CodeNotFound:   {strings.Repeat("a", 40), "web/.env"},
		control.CodeInvalid:    {head},
		control.CodeNotChanged: {head, "../web/.env"},
	} {
		_, err := h.restoreFiles(dir, args[0], args[1:]...)
		wantCode(t, err, code)
	}
	_, err := h.restoreFiles(dir, "main", "web/.env")
	wantCode(t, err, control.CodeInvalid)
	_, err = h.restoreFiles(dir, head, "web/secrets.env")
	wantCode(t, err, control.CodeInvalid)
	_, err = h.restoreFiles(dir+"-other", head, "web/.env")
	wantCode(t, err, control.CodeNoSuchSource)
	p.as(exampleAdmin)
	_, err = h.restoreFiles(dir, head, "web/.env")
	wantCode(t, err, control.CodeNotRoot)
	p.as(0)
	if headOf(t, dir) != head {
		t.Fatal("a refusal moved the branch")
	}
}
