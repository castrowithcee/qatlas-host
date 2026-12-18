package tui

import (
	"context"
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

type firstBackend struct {
	*fakeBackend
	first []string
}

func (b *firstBackend) DeployFirst(_ context.Context, stack string) (control.DeployResult, error) {
	b.first = append(b.first, stack)
	return control.DeployResult{ID: "r1", Stack: stack}, nil
}

func TestOnlyARefusalOfAStoppedStackAsksForItsFirstRun(t *testing.T) {
	b := &firstBackend{fakeBackend: demoBackend()}
	if _, err := deployByPerson(context.Background(), b, "demo-stack"); err != nil || len(b.first) != 0 {
		t.Fatalf("a running stack: %v, %q", err, b.first)
	}
	b.errs["deploy:demo-stack"] = control.NewError(control.CodePaused, "paused")
	if _, err := deployByPerson(context.Background(), b, "demo-stack"); err == nil || len(b.first) != 0 {
		t.Fatalf("a paused stack: %v, %q", err, b.first)
	}
	b.errs["deploy:demo-stack"] = control.NewError(control.CodeStackStopped, "stopped")
	if _, err := deployByPerson(context.Background(), b, "demo-stack"); err != nil || !slices.Equal(b.first, []string{"demo-stack"}) {
		t.Fatalf("a stopped stack: %v, %q", err, b.first)
	}
}
