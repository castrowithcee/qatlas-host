package movebatch

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func outcomes(list []Result) []string {
	var out []string
	for _, r := range list {
		out = append(out, r.Path+"="+r.Outcome)
	}
	return out
}

func never(context.Context, string) (string, error) { return "", nil }

func TestRunGoesOnAfterAProjectWasTakenBackCompletely(t *testing.T) {
	var tried []string
	got := Run(context.Background(), []string{"/a", "/b", "/c"}, never, func(_ context.Context, p string) Result {
		tried = append(tried, p)
		if p == "/b" {
			return Result{Outcome: RolledBack, Reason: "deploy failed"}
		}
		return Result{Outcome: Moved}
	})
	want := []string{"/a=moved", "/b=rolled-back", "/c=moved"}
	if !slices.Equal(outcomes(got), want) || !slices.Equal(tried, []string{"/a", "/b", "/c"}) {
		t.Fatalf("results %v, tried %v", outcomes(got), tried)
	}
	if got[1].Reason != "deploy failed" || Summary(got) != "2 moved, 1 rolled-back" {
		t.Fatalf("%+v, %s", got[1], Summary(got))
	}
}

func TestRunStopsAfterAnIncompleteWayBackAndNamesTheRest(t *testing.T) {
	var tried []string
	got := Run(context.Background(), []string{"/a", "/b", "/c"}, never, func(_ context.Context, p string) Result {
		tried = append(tried, p)
		if p == "/b" {
			return Result{Outcome: RollbackIncomplete, Remaining: []string{"mv /x /b"}}
		}
		return Result{Outcome: Moved}
	})
	want := []string{"/a=moved", "/b=rollback-incomplete", "/c=not-attempted"}
	if !slices.Equal(outcomes(got), want) || len(tried) != 2 || got[1].Remaining[0] != "mv /x /b" {
		t.Fatalf("results %v, tried %v", outcomes(got), tried)
	}
}

func TestRunSkipsAProjectThatIsBlockedOnTheSecondLook(t *testing.T) {
	var tried []string
	recheck := func(_ context.Context, p string) (string, error) {
		switch p {
		case "/b":
			return "blocked: target-exists", nil
		case "/c":
			return "", errors.New("service not reachable")
		}
		return "", nil
	}
	got := Run(context.Background(), []string{"/a", "/b", "/c", "/d"}, recheck, func(_ context.Context, p string) Result {
		tried = append(tried, p)
		return Result{Outcome: Moved}
	})
	want := []string{"/a=moved", "/b=skipped", "/c=skipped", "/d=moved"}
	if !slices.Equal(outcomes(got), want) || !slices.Equal(tried, []string{"/a", "/d"}) {
		t.Fatalf("results %v, tried %v", outcomes(got), tried)
	}
	if got[1].Reason != "blocked: target-exists" || got[2].Reason != "service not reachable" {
		t.Fatalf("reasons %q, %q", got[1].Reason, got[2].Reason)
	}
}

func TestRunDoesNotStartTheNextProjectAfterTheContextEnded(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	got := Run(ctx, []string{"/a", "/b"}, never, func(context.Context, string) Result {
		cancel()
		return Result{Outcome: Moved}
	})
	if want := []string{"/a=moved", "/b=not-attempted"}; !slices.Equal(outcomes(got), want) {
		t.Fatalf("results %v", outcomes(got))
	}
}
