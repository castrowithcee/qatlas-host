package compose

import (
	"context"
	"os"
	"strings"
	"testing"
)

// envFileRunner records the content of the env file a pull is given next to the stack's own.
type envFileRunner struct {
	*fakeRunner
	content string
	path    string
}

func (r *envFileRunner) Run(ctx context.Context, c Command) (Result, error) {
	for i, a := range c.Args {
		if a == "--env-file" && strings.HasPrefix(c.Args[i+1], "/") {
			r.path = c.Args[i+1]
			b, err := os.ReadFile(r.path)
			if err != nil {
				return Result{}, err
			}
			r.content = string(b)
		}
	}
	return r.fakeRunner.Run(ctx, c)
}

func TestPullVersionsPassesTheNewValuesBetweenEnvAndSecrets(t *testing.T) {
	st := newStack(t, true)
	before, _ := os.ReadFile(st.Dir + "/.env")
	r := &envFileRunner{fakeRunner: &fakeRunner{}}
	x := &Executor{Runner: r, Env: []string{"PATH=/bin"}}
	if err := x.PullVersions(context.Background(), st, map[string]string{"DB_TAG": "5.0.0", "APP_TAG": "1.1.0"}, &fakeLog{}); err != nil {
		t.Fatal(err)
	}
	g := globalArgs(st)
	want := append(append(append(g[:7:7], "--env-file", r.path), g[7:]...), "pull")
	c := r.calls[0]
	if strings.Join(c.Args, "\x00") != strings.Join(want, "\x00") || strings.Join(c.Env, ",") != "PATH=/bin" {
		t.Fatalf("call = %q env %q\nwant %q", c.Args, c.Env, want)
	}
	if r.content != "APP_TAG='1.1.0'\nDB_TAG='5.0.0'\n" {
		t.Fatalf("env file = %q", r.content)
	}
	if after, _ := os.ReadFile(st.Dir + "/.env"); string(after) != string(before) {
		t.Fatalf(".env changed to %q", after)
	}
	if _, err := os.Stat(r.path); !os.IsNotExist(err) {
		t.Fatalf("the env file of the pull is left: %v", err)
	}

	// without secrets.env the file follows .env; without values the pull is the plain one
	st = newStack(t, false)
	r = &envFileRunner{fakeRunner: &fakeRunner{}}
	x.Runner = r
	if err := x.PullVersions(context.Background(), st, map[string]string{"APP_TAG": "1.1.0"}, &fakeLog{}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(r.calls[0].Args[6:10], " "); got != ".env --env-file "+r.path+" -f" {
		t.Fatalf("args = %q", r.calls[0].Args)
	}
	if err := x.PullVersions(context.Background(), st, nil, &fakeLog{}); err != nil || r.calls[1].Args[8] != "compose.yaml" {
		t.Fatalf("plain pull: %v %q", err, r.calls[1].Args)
	}
}

func TestPullVersionsRefusesVariablesThatSteerDocker(t *testing.T) {
	for _, set := range []map[string]string{
		{"DOCKER_HOST": "1.0"}, {"docker_config": "1.0"}, {"COMPOSE_FILE": "1.0"}, {"PATH": "1.0"}, {"HOME": "1.0"},
		{"https_proxy": "1.0"}, {"HTTP_PROXY": "1.0"}, {"No_Proxy": "1.0"}, {"ALL_PROXY": "1.0"},
		{"A-B": "1.0"}, {"1TAG": "1.0"}, {"": "1.0"}, {"TAG": ""}, {"TAG": "1.0\nDOCKER_HOST=x"}, {"TAG": "1.0'"},
	} {
		r := &fakeRunner{}
		x := &Executor{Runner: r, Env: []string{"PATH=/bin"}}
		err := x.PullVersions(context.Background(), newStack(t, false), set, &fakeLog{})
		if err == nil || !strings.HasPrefix(err.Error(), "pull: ") || len(r.calls) != 0 {
			t.Errorf("%q: err %v, calls %d", set, err, len(r.calls))
		}
	}
}
