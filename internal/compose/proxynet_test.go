package compose

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/appnet"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

type funcRunner func(Command) (Result, error)

func (f funcRunner) Run(_ context.Context, c Command) (Result, error) { return f(c) }

func joinedStack(t *testing.T) (stacks.Stack, *appnet.Store) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "demo")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte("services:\n  web:\n    image: nginx\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return stacks.Stack{Name: "demo", Folder: "demo", Dir: dir, ComposeFiles: []string{"compose.yaml"}}, appnet.Open(t.TempDir())
}

// lastFile returns the argument after the last -f of a command line.
func lastFile(args []string) string {
	i := slices.Index(args, "-f")
	for j := i; j >= 0 && j < len(args); j++ {
		if args[j] == "-f" {
			i = j
		}
	}
	return args[i+1]
}

func TestEveryComposeCallOfAJoinedStackGetsTheFileLast(t *testing.T) {
	st, joins := joinedStack(t)
	if err := joins.Set(st, "web"); err != nil {
		t.Fatal(err)
	}
	extra, err := joins.With(st)
	if err != nil {
		t.Fatal(err)
	}
	want := extra.ExtraComposeFiles[0]
	r := &fakeRunner{ps: []string{runningJSON}, outputs: map[string]string{"network": "demo-net"}}
	x := &Executor{Runner: r, Env: []string{"PATH=/bin"}, Joins: joins}
	log := &fakeLog{}
	ctx := context.Background()
	calls := map[string]func() error{
		"pull":    func() error { return x.Pull(ctx, st, log) },
		"pull-v":  func() error { return x.PullVersions(ctx, st, map[string]string{"APP_TAG": "2"}, log) },
		"up":      func() error { return x.Up(ctx, st, log) },
		"stop":    func() error { return x.Stop(ctx, st, log) },
		"down":    func() error { return x.Down(ctx, st, log) },
		"start":   func() error { return x.Start(ctx, st, log) },
		"restart": func() error { return x.Restart(ctx, st, log) },
		"ps":      func() error { _, err := x.Ps(ctx, st, log); return err },
		"config":  func() error { _, err := x.renderConfig(ctx, st, log); return err },
	}
	for name, run := range calls {
		r.calls = nil
		_ = run() // the answers are scripted for the arguments only
		seen := 0
		for _, c := range r.calls {
			if len(c.Args) > 0 && c.Args[0] == "compose" {
				seen++
				if got := lastFile(c.Args); got != want {
					t.Errorf("%s: last compose file = %s, want %s\n%q", name, got, want, c.Args)
				}
			}
		}
		if seen == 0 {
			t.Errorf("%s: no compose call", name)
		}
	}
}

func TestStackWithoutAJoinGetsTheSameCallsAsBefore(t *testing.T) {
	st, joins := joinedStack(t)
	var plainCalls [][]string
	r := &fakeRunner{}
	for _, x := range []*Executor{{Runner: r, Env: []string{"PATH=/bin"}}, {Runner: r, Env: []string{"PATH=/bin"}, Joins: joins}} {
		r.calls = nil
		if err := x.Up(context.Background(), st, &fakeLog{}); err != nil {
			t.Fatal(err)
		}
		var args [][]string
		for _, c := range r.calls {
			args = append(args, c.Args)
		}
		if plainCalls == nil {
			plainCalls = args
			continue
		}
		if len(args) != len(plainCalls) || strings.Join(args[0], "\x00") != strings.Join(plainCalls[0], "\x00") {
			t.Fatalf("with an empty store %q, without %q", args, plainCalls)
		}
	}
	if len(plainCalls) != 1 || plainCalls[0][0] != "compose" {
		t.Fatalf("calls = %q: Up made a call besides docker compose", plainCalls)
	}
}

func TestUpMakesTheMissingNetworkOnceAndOnlyForAJoinedStack(t *testing.T) {
	st, joins := joinedStack(t)
	if err := joins.Set(st, "web"); err != nil {
		t.Fatal(err)
	}
	exists := false
	var verbs []string
	r := funcRunner(func(c Command) (Result, error) {
		verbs = append(verbs, strings.Join(c.Args[:min(2, len(c.Args))], " "))
		switch {
		case slices.Equal(c.Args[:2], []string{"network", "ls"}) && exists:
			return Result{Output: []byte("qhost-proxy-demo\n")}, nil
		case slices.Equal(c.Args[:2], []string{"network", "create"}):
			exists = true
			if !slices.Contains(c.Args, "io.qhost.proxy-network=demo") || c.Args[len(c.Args)-1] != "qhost-proxy-demo" {
				t.Errorf("create = %q", c.Args)
			}
		}
		return Result{}, nil
	})
	x := &Executor{Runner: r, Env: []string{"PATH=/bin"}, Joins: joins}
	for range 2 {
		if err := x.Up(context.Background(), st, &fakeLog{}); err != nil {
			t.Fatal(err)
		}
	}
	want := "network ls|network create|compose --project-name|network ls|compose --project-name"
	if got := strings.Join(verbs, "|"); got != want {
		t.Fatalf("calls = %s, want %s", got, want)
	}
}

func TestNetworkInUseStaysAndIsReportedNotFailed(t *testing.T) {
	st, joins := joinedStack(t)
	r := funcRunner(func(c Command) (Result, error) {
		if c.Args[1] == "rm" {
			return Result{Output: []byte("Error response from daemon: error while removing network: network qhost-proxy-demo id x has active endpoints")}, &ExitError{Code: 1}
		}
		return Result{Output: []byte("qhost-proxy-demo\n")}, nil
	})
	x := &Executor{Runner: r, Env: []string{"PATH=/bin"}, Joins: joins}
	note, err := x.RemoveProxyNetwork(context.Background(), st, &fakeLog{})
	if err != nil || !strings.Contains(note, "docker network rm qhost-proxy-demo") {
		t.Fatalf("note = %q, err = %v", note, err)
	}
	other := funcRunner(func(c Command) (Result, error) {
		if c.Args[1] == "rm" {
			return Result{Output: []byte("permission denied")}, &ExitError{Code: 1}
		}
		return Result{Output: []byte("qhost-proxy-demo\n")}, nil
	})
	x.Runner = other
	if _, err := x.RemoveProxyNetwork(context.Background(), st, &fakeLog{}); err == nil {
		t.Fatal("another failure was swallowed")
	}
	gone := funcRunner(func(c Command) (Result, error) {
		if c.Args[1] == "rm" {
			t.Error("removed a network the engine does not have")
		}
		return Result{}, nil
	})
	x.Runner = gone
	if note, err := x.RemoveProxyNetwork(context.Background(), st, &fakeLog{}); err != nil || note != "" {
		t.Fatalf("note = %q, err = %v", note, err)
	}
}

func TestProductionDeployerReadsTheJoinsOfItsStateDirectory(t *testing.T) {
	if New(nil, t.TempDir(), "").Exec.Joins == nil {
		t.Fatal("the production executor has no joins")
	}
}
