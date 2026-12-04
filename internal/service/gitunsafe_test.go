package service_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
	"github.com/castrowithcee/qatlas-host/internal/service"
)

// unsafeGitBound binds the stacks folder on clock while git refuses its .git, and returns the status once the
// finding shows.
func unsafeGitBound(t *testing.T, clock *svcClock) (*harness, control.StatusResult) {
	t.Helper()
	// The failure monitor shares the clock; it has nothing to read here.
	quietMonitor := func(c *service.Config) { c.MonitorInterval = 24 * time.Hour }
	h := startWith(t, &fakeDeployer{}, withClock(clock, nil), quietMonitor)
	h.withKey()
	unsafe := fmt.Errorf("fetch: %w", &gitrepo.UnsafeError{Reason: ".git can be written by a group or by others"})
	h.git.SetFetchErrFor(h.dir, unsafe)
	if _, err := h.set(h.srv.Key().Fingerprint); err != nil {
		t.Fatal(err)
	}
	st := h.waitStatus("the finding is shown", func(st control.StatusResult) bool {
		return len(st.Engine.Sources) == 1 && st.Engine.Sources[0].GitUnsafe != ""
	})
	if got := st.Engine.Sources[0].GitUnsafe; !strings.Contains(got, ".git can be written") {
		t.Fatalf("finding = %q", got)
	}
	return h, st
}

func TestUnsafeGitIsAFindingOfTheSourceAndAnErrorCode(t *testing.T) {
	// At noon the default maintenance window is closed, so no stack can come from its registry check.
	_, st := unsafeGitBound(t, &svcClock{now: noon})
	if len(st.Engine.Stacks) != 0 {
		t.Fatalf("stacks = %+v", st.Engine.Stacks)
	}
}

// The stacks the maintenance window lists for a source come from its working copy, not from a poll, so they show
// next to the finding although no fetch got through; nothing of them is deployed.
func TestWindowListsTheStacksOfASourceWhoseGitIsUnsafe(t *testing.T) {
	opens := time.Date(noon.Year(), noon.Month(), noon.Day(), 3, 0, 0, 0, time.Local)
	clock := &svcClock{now: opens.Add(-30 * time.Minute)}
	h, _ := unsafeGitBound(t, clock)
	clock.awaitTimer(t, opens)
	clock.Advance(30 * time.Minute)
	st := h.waitStatus("the window stored its checks", func(st control.StatusResult) bool { return len(st.Engine.Stacks) > 0 })
	if src := st.Engine.Sources[0]; src.GitUnsafe == "" || src.Head != "" {
		t.Fatalf("source = %+v", src)
	}
	for _, s := range st.Engine.Stacks {
		if s.Deployed != "" || s.Pending != "" || s.LastRun != "" || s.ActiveRun != "" {
			t.Fatalf("stack %s was taken up by a poll: %+v", s.Name, s)
		}
	}
}

func TestDirectCommandsAnswerGitUnsafe(t *testing.T) {
	err := fmt.Errorf("status failed: %w", &gitrepo.UnsafeError{Reason: ".git is a link"})
	for name, answer := range map[string]func(error) error{"runs": service.GitUnsafeAnswer, "changes": service.ChangesAnswer} {
		got := answer(err)
		var ce *control.Error
		if !errors.As(got, &ce) || ce.Code != control.CodeGitUnsafe || !strings.Contains(ce.Message, ".git is a link") {
			t.Fatalf("%s: answer = %v", name, got)
		}
	}
	if service.GitUnsafeAnswer(errors.New("other")) != nil {
		t.Fatal("another error was answered as git-unsafe")
	}
}
