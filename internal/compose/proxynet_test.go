package compose

import (
	"context"
	"errors"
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

// netEngine scripts the docker calls of RemoveProxyNetwork and records the verbs it saw.
type netEngine struct {
	exists     bool
	own        string // answer of docker ps
	foreign    string // containers still connected after the disconnects
	disconnect map[string]string
	verbs      []string
	removed    []string
}

func (e *netEngine) Run(_ context.Context, c Command) (Result, error) {
	e.verbs = append(e.verbs, c.Args[0]+" "+c.Args[1])
	switch {
	case slices.Equal(c.Args[:2], []string{"network", "ls"}):
		if !slices.Contains(c.Args, "label=io.qhost.proxy-network=demo") {
			return Result{}, errors.New("the label filter is missing")
		}
		if e.exists {
			return Result{Output: []byte("qhost-proxy-demo\n")}, nil
		}
	case c.Args[0] == "ps":
		if !slices.Contains(c.Args, "label=com.docker.compose.project=demo") || !slices.Contains(c.Args, "network=qhost-proxy-demo") {
			return Result{}, errors.New("ps is not limited to the stack")
		}
		return Result{Output: []byte(e.own)}, nil
	case slices.Equal(c.Args[:2], []string{"network", "disconnect"}):
		e.removed = append(e.removed, c.Args[3])
		if out, bad := e.disconnect[c.Args[3]]; bad {
			return Result{Output: []byte(out)}, &ExitError{Code: 1}
		}
	case slices.Equal(c.Args[:2], []string{"network", "rm"}):
		if e.foreign != "" {
			return Result{Output: []byte("network qhost-proxy-demo id x has active endpoints")}, &ExitError{Code: 1}
		}
	case slices.Equal(c.Args[:2], []string{"network", "inspect"}):
		return Result{Output: []byte(e.foreign)}, nil
	}
	return Result{}, nil
}

func remove(t *testing.T, e *netEngine) (bool, string, error) {
	t.Helper()
	st, joins := joinedStack(t)
	x := &Executor{Runner: e, Env: []string{"PATH=/bin"}, Joins: joins}
	return x.RemoveProxyNetwork(context.Background(), st, &fakeLog{})
}

func TestLeaveDisconnectsOnlyTheContainersOfTheStackThenRemoves(t *testing.T) {
	e := &netEngine{exists: true, own: "demo-web-1\ndemo-db-1\n"}
	found, note, err := remove(t, e)
	if err != nil || !found || note != "" {
		t.Fatalf("found = %v, note = %q, err = %v", found, note, err)
	}
	if !slices.Equal(e.removed, []string{"demo-web-1", "demo-db-1"}) {
		t.Fatalf("disconnected %v", e.removed)
	}
	want := "network ls|ps -a|network disconnect|network disconnect|network rm"
	if got := strings.Join(e.verbs, "|"); got != want {
		t.Fatalf("calls = %s, want %s", got, want)
	}
}

func TestForeignContainerKeepsTheNetworkAndIsNamed(t *testing.T) {
	e := &netEngine{exists: true, own: "demo-web-1\n", foreign: "proxy\n"}
	found, note, err := remove(t, e)
	if err != nil || !found {
		t.Fatalf("found = %v, err = %v", found, err)
	}
	for _, sub := range []string{"proxy", "docker network rm qhost-proxy-demo"} {
		if !strings.Contains(note, sub) {
			t.Fatalf("note %q lacks %q", note, sub)
		}
	}
	if !slices.Equal(e.removed, []string{"demo-web-1"}) {
		t.Fatalf("disconnected %v: a foreign container was touched", e.removed)
	}
}

func TestFailedDisconnectIsANoteNotAnError(t *testing.T) {
	e := &netEngine{exists: true, own: "demo-web-1\n", foreign: "demo-web-1\n", disconnect: map[string]string{"demo-web-1": "permission denied\nmore"}}
	found, note, err := remove(t, e)
	if err != nil || !found {
		t.Fatalf("found = %v, err = %v", found, err)
	}
	for _, sub := range []string{"demo-web-1 could not be disconnected", "permission denied", "docker network rm qhost-proxy-demo"} {
		if !strings.Contains(note, sub) {
			t.Fatalf("note %q lacks %q", note, sub)
		}
	}
	if strings.Contains(note, "more") {
		t.Fatalf("note %q holds more than the first line", note)
	}
}

func TestStackWithoutANetworkMakesOnlyTheOneQuery(t *testing.T) {
	e := &netEngine{}
	found, note, err := remove(t, e)
	if err != nil || found || note != "" || strings.Join(e.verbs, "|") != "network ls" {
		t.Fatalf("found = %v, note = %q, err = %v, calls = %v", found, note, err, e.verbs)
	}
}

func TestOtherFailureOfRemovingTheNetworkIsAnError(t *testing.T) {
	st, joins := joinedStack(t)
	x := &Executor{Env: []string{"PATH=/bin"}, Joins: joins, Runner: funcRunner(func(c Command) (Result, error) {
		if c.Args[1] == "rm" {
			return Result{Output: []byte("permission denied")}, &ExitError{Code: 1}
		}
		return Result{Output: []byte("qhost-proxy-demo\n")}, nil
	})}
	if _, _, err := x.RemoveProxyNetwork(context.Background(), st, &fakeLog{}); err == nil {
		t.Fatal("another failure was swallowed")
	}
}

func TestProductionDeployerReadsTheJoinsOfItsStateDirectory(t *testing.T) {
	if New(nil, t.TempDir(), "").Exec.Joins == nil {
		t.Fatal("the production executor has no joins")
	}
}

func TestProxyStackMakesTheNetworkOfEachStackItsComposeFilesJoin(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "traefik")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"compose.yaml": "services:\n  traefik:\n    image: traefik\n",
		"compose.override.yaml": "services:\n  traefik:\n    networks: [default, qhost-proxy-shop, qhost-proxy-blog]\n" +
			"networks:\n  qhost-proxy-shop:\n    external: true\n  qhost-proxy-blog:\n    external: true\n",
	}
	for n, c := range files {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(c), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	st := stacks.Stack{Name: "traefik", Folder: "traefik", Dir: dir, ComposeFiles: []string{"compose.yaml", "compose.override.yaml"}}
	have := map[string]bool{"qhost-proxy-blog": true}
	var created []string
	r := funcRunner(func(c Command) (Result, error) {
		switch {
		case slices.Equal(c.Args[:2], []string{"network", "ls"}):
			for n := range have {
				if slices.Contains(c.Args, "name=^"+n+"$") || slices.Contains(c.Args, "name=^qhost-proxy-") {
					return Result{Output: []byte(n + "\n")}, nil
				}
			}
		case slices.Equal(c.Args[:2], []string{"network", "create"}):
			created = append(created, strings.Join(c.Args[2:], " "))
		}
		return Result{}, nil
	})
	x := &Executor{Runner: r, Env: []string{"PATH=/bin"}, Joins: appnet.Open(t.TempDir())}
	if err := x.EnsureProxyNetwork(context.Background(), st, &fakeLog{}); err != nil {
		t.Fatal(err)
	}
	if len(created) != 1 || created[0] != "--label io.qhost.proxy-network=shop qhost-proxy-shop" {
		t.Fatalf("created %q", created)
	}
}
