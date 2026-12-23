package compose

import (
	"context"
	"slices"
	"strings"
	"testing"
)

func TestMissingContainers(t *testing.T) {
	const config = `{"services":{"app":{},"worker":{"deploy":{"replicas":2}},"off":{"scale":0}}}`
	const app = `{"Service":"app"}` + "\n"
	const worker = `{"Service":"worker"}` + "\n"
	const oneoff = `{"Service":"worker","Labels":"com.docker.compose.oneoff=True"}` + "\n"
	for name, tc := range map[string]struct {
		ps   string
		want bool
	}{
		"all missing":     {"", true},
		"one of several":  {app + worker + oneoff, true},
		"one service":     {worker + worker, true},
		"none is missing": {app + worker + worker, false},
	} {
		r := &fakeRunner{outputs: map[string]string{"config": config}, ps: []string{tc.ps}}
		got, err := (&Executor{Runner: r}).MissingContainers(context.Background(), newStack(t, false), &fakeLog{})
		if err != nil || got != tc.want {
			t.Errorf("%s: %v, %v", name, got, err)
		}
	}
}

func TestCreateRecreatesAndUpdatesNothing(t *testing.T) {
	r := &fakeRunner{}
	if err := (&Executor{Runner: r}).Create(context.Background(), newStack(t, false), &fakeLog{}); err != nil {
		t.Fatal(err)
	}
	args := r.calls[len(r.calls)-1].Args
	if !slices.Contains(args, "--no-recreate") || !strings.HasSuffix(strings.Join(args, " "), "up -d --no-recreate --pull missing") {
		t.Fatalf("args = %q", args)
	}
}
