package compose

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

type fakeLog struct{ lines []string }

func (l *fakeLog) Step(name string) { l.lines = append(l.lines, "step "+name) }
func (l *fakeLog) Printf(format string, args ...any) {
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}
func (l *fakeLog) text() string { return strings.Join(l.lines, "\n") }

// fakeRunner records commands and answers ps with the next scripted listing.
type fakeRunner struct {
	calls    []Command
	ps       []string // successive answers to ps; the last repeats
	psStderr string   // what ps writes to standard error
	failOn   string   // compose verb that fails with exit 1
	outputs  map[string]string
}

func (r *fakeRunner) Run(_ context.Context, c Command) (Result, error) {
	r.calls = append(r.calls, c)
	verb := commandVerb(c.Args)
	if verb == "ps" {
		out := ""
		if len(r.ps) > 0 {
			out = r.ps[0]
			if len(r.ps) > 1 {
				r.ps = r.ps[1:]
			}
		}
		if c.Stdout == nil {
			return Result{Output: []byte(r.psStderr + out)}, nil
		}
		if _, err := io.WriteString(c.Stdout, out); err != nil {
			return Result{}, err
		}
		return Result{Output: []byte(r.psStderr)}, nil
	}
	if r.failOn != "" && verb == r.failOn {
		return Result{Output: []byte("boom")}, &ExitError{Code: 1}
	}
	if c.Stdout != nil {
		_, err := io.WriteString(c.Stdout, r.outputs[verb])
		return Result{}, err
	}
	return Result{Output: []byte(r.outputs[verb])}, nil
}

// commandVerb is the first word after the last -f pair of a compose command line.
func commandVerb(args []string) string {
	verb := ""
	for i := 0; i < len(args); i++ {
		if args[i] == "-f" {
			i++
			verb = ""
			if i+1 < len(args) {
				verb = args[i+1]
			}
		}
	}
	return verb
}

type fakeClock struct {
	t      time.Time
	sleeps int
}

func (c *fakeClock) Now() time.Time { return c.t }
func (c *fakeClock) Sleep(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.sleeps++
	c.t = c.t.Add(d)
	return nil
}

func newStack(t *testing.T, withSecrets bool) stacks.Stack {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("APP_TAG=1.0.0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if withSecrets {
		if err := os.WriteFile(filepath.Join(dir, "secrets.env"), []byte("DEMO_PASSWORD=not-a-real-secret\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return stacks.Stack{Name: "demo-stack", Dir: dir, ComposeFiles: []string{"compose.yaml", "compose.override.yaml"}}
}

func newDeployer(r *fakeRunner) (*Deployer, *fakeClock) {
	clk := &fakeClock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	x := &Executor{Runner: r, Env: []string{"PATH=/bin"}}
	return &Deployer{Exec: x, Checker: &Checker{Exec: x, Now: clk.Now, Sleep: clk.Sleep,
		Deadline: time.Minute, Interval: 5 * time.Second}}, clk
}

// deploy runs the steps a run takes after the stop and backup, in the engine's order.
func (d *Deployer) deploy(ctx context.Context, st stacks.Stack, log Logger) error {
	if err := d.Exec.Pull(ctx, st, log); err != nil {
		return err
	}
	if err := d.Exec.Up(ctx, st, log); err != nil {
		return err
	}
	if err := d.Checker.Check(ctx, st, log); err != nil {
		return fmt.Errorf("check failed: %w", err)
	}
	return nil
}

const runningJSON = `{"Name":"demo-stack-web-1","Service":"web","State":"running","Health":"healthy"}
{"Name":"demo-stack-db-1","Service":"db","State":"running","Health":""}`

func globalArgs(st stacks.Stack) []string {
	return []string{"compose", "--project-name", "demo-stack", "--project-directory", st.Dir,
		"--env-file", ".env", "--env-file", "secrets.env", "-f", "compose.yaml", "-f", "compose.override.yaml"}
}

func TestDeployCommandSequence(t *testing.T) {
	st := newStack(t, true)
	r := &fakeRunner{ps: []string{runningJSON}}
	d, _ := newDeployer(r)
	log := &fakeLog{}
	if err := d.deploy(context.Background(), st, log); err != nil {
		t.Fatalf("deploy: %v\n%s", err, log.text())
	}
	want := [][]string{
		append(globalArgs(st), "pull"),
		append(globalArgs(st), "up", "-d", "--remove-orphans"),
		append(globalArgs(st), "ps", "--all", "--format", "json"),
	}
	if len(r.calls) != len(want) {
		t.Fatalf("calls = %d, want %d", len(r.calls), len(want))
	}
	for i, c := range r.calls {
		if c.Name != "docker" || c.Dir != st.Dir || strings.Join(c.Args, "\x00") != strings.Join(want[i], "\x00") {
			t.Errorf("call %d = %s %q (dir %s)", i, c.Name, c.Args, c.Dir)
		}
		if strings.Join(c.Env, ",") != "PATH=/bin" {
			t.Errorf("call %d env = %q", i, c.Env)
		}
	}
	if strings.Contains(log.text(), "not-a-real-secret") {
		t.Error("secret value in log")
	}
}

func TestStopCommand(t *testing.T) {
	st := newStack(t, true)
	r := &fakeRunner{}
	d, _ := newDeployer(r)
	if err := d.Exec.Stop(context.Background(), st, &fakeLog{}); err != nil {
		t.Fatal(err)
	}
	if got := r.calls[0].Args; got[len(got)-1] != "stop" || len(got) != len(globalArgs(st))+1 {
		t.Errorf("args = %q", got)
	}
}

func TestProjectDownKeepsTheVolumesAndProjectUpStartsDetached(t *testing.T) {
	st := newStack(t, true)
	r := &fakeRunner{}
	d, _ := newDeployer(r)
	if err := d.ProjectDown(context.Background(), st, &fakeLog{}); err != nil {
		t.Fatal(err)
	}
	if err := d.ProjectUp(context.Background(), st, &fakeLog{}); err != nil {
		t.Fatal(err)
	}
	n := len(globalArgs(st))
	if got := strings.Join(r.calls[0].Args[n:], " "); got != "down --remove-orphans" {
		t.Errorf("down args = %q", r.calls[0].Args)
	}
	if got := strings.Join(r.calls[1].Args[n:], " "); got != "up -d --remove-orphans" {
		t.Errorf("up args = %q", r.calls[1].Args)
	}
}

func TestStartAndRestartCommands(t *testing.T) {
	st := newStack(t, true)
	r := &fakeRunner{}
	d, _ := newDeployer(r)
	if err := d.Exec.Start(context.Background(), st, &fakeLog{}); err != nil {
		t.Fatal(err)
	}
	if err := d.Exec.Restart(context.Background(), st, &fakeLog{}); err != nil {
		t.Fatal(err)
	}
	for i, verb := range []string{"start", "restart"} {
		if got := r.calls[i].Args; got[len(got)-1] != verb || len(got) != len(globalArgs(st))+1 {
			t.Errorf("%s args = %q", verb, got)
		}
	}
}

func TestDeployWithoutSecretsEnvPassesOnlyEnv(t *testing.T) {
	st := newStack(t, false)
	r := &fakeRunner{ps: []string{runningJSON}}
	d, _ := newDeployer(r)
	if err := d.deploy(context.Background(), st, &fakeLog{}); err != nil {
		t.Fatal(err)
	}
	want := []string{"compose", "--project-name", "demo-stack", "--project-directory", st.Dir,
		"--env-file", ".env", "-f", "compose.yaml", "-f", "compose.override.yaml", "pull"}
	if got := r.calls[0].Args; strings.Join(got, "\x00") != strings.Join(want, "\x00") {
		t.Errorf("args = %q", got)
	}
}

func TestDeployWithoutAnyEnvFilePassesNone(t *testing.T) {
	st := newStack(t, false)
	_ = os.Remove(filepath.Join(st.Dir, ".env"))
	r := &fakeRunner{ps: []string{runningJSON}}
	d, _ := newDeployer(r)
	if err := d.deploy(context.Background(), st, &fakeLog{}); err != nil {
		t.Fatal(err)
	}
	for _, c := range r.calls {
		if strings.Contains(strings.Join(c.Args, " "), "--env-file") {
			t.Errorf("env file passed: %q", c.Args)
		}
	}
}

func TestProjectNameIsLeftToComposeOnlyWhenDerived(t *testing.T) {
	has := func(args []string) bool { return strings.Contains(strings.Join(args, " "), "--project-name") }
	x := &Executor{Env: []string{"PATH=/bin"}}

	st := newStack(t, true)
	st.NameDerived = true
	c, err := x.command(st, st.Name, 0, "ps")
	if err != nil || has(c.Args) {
		t.Fatalf("derived name: err = %v, args = %q", err, c.Args)
	}
	if c, _ = x.command(st, "other-name", 0, "ps"); !has(c.Args) {
		t.Errorf("a different name must be forced: %q", c.Args)
	}

	st.NameDerived = false
	if c, _ = x.command(st, st.Name, 0, "ps"); !has(c.Args) {
		t.Errorf("a name qhost did not derive must be forced: %q", c.Args)
	}

	// secrets.env is passed after .env and wins in Compose, so a name there needs the explicit flag.
	st = newStack(t, true)
	st.NameDerived = true
	if err := os.WriteFile(filepath.Join(st.Dir, "secrets.env"), []byte("COMPOSE_PROJECT_NAME=elsewhere\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if c, _ = x.command(st, st.Name, 0, "ps"); !has(c.Args) {
		t.Errorf("COMPOSE_PROJECT_NAME in secrets.env must force the name: %q", c.Args)
	}
}

func TestSymlinkedSecretsRejected(t *testing.T) {
	st := newStack(t, false)
	if err := os.Symlink("/etc/hostname", filepath.Join(st.Dir, "secrets.env")); err != nil {
		t.Fatal(err)
	}
	r := &fakeRunner{}
	d, _ := newDeployer(r)
	if err := d.deploy(context.Background(), st, &fakeLog{}); err == nil || len(r.calls) != 0 {
		t.Fatalf("err = %v calls = %d", err, len(r.calls))
	}
}

func TestUnsafeNamesRefused(t *testing.T) {
	for _, name := range []string{"Demo", "demo stack", "-demo", "demo;rm", "", "../demo", "demo.stack"} {
		st := newStack(t, true)
		st.Name = name
		r := &fakeRunner{}
		d, _ := newDeployer(r)
		if err := d.deploy(context.Background(), st, &fakeLog{}); err == nil || len(r.calls) != 0 {
			t.Errorf("name %q: err = %v calls = %d", name, err, len(r.calls))
		}
	}
	for _, f := range []string{"/etc/passwd", "../x.yaml", "-f", "a/../b.yaml", "", "a\\b"} {
		st := newStack(t, true)
		st.ComposeFiles = []string{f}
		r := &fakeRunner{}
		d, _ := newDeployer(r)
		if err := d.deploy(context.Background(), st, &fakeLog{}); err == nil || len(r.calls) != 0 {
			t.Errorf("file %q: err = %v calls = %d", f, err, len(r.calls))
		}
	}
}

func TestBrokenStackNotDeployed(t *testing.T) {
	st := newStack(t, true)
	st.Err = errors.New("bad rules")
	r := &fakeRunner{}
	d, _ := newDeployer(r)
	if err := d.deploy(context.Background(), st, &fakeLog{}); err == nil || len(r.calls) != 0 {
		t.Fatalf("err = %v", err)
	}
}

func TestStepFailureStopsRun(t *testing.T) {
	for _, tc := range []struct {
		failOn string
		calls  int
	}{{"pull", 1}, {"up", 2}} {
		st := newStack(t, true)
		r := &fakeRunner{failOn: tc.failOn, ps: []string{runningJSON}}
		d, _ := newDeployer(r)
		log := &fakeLog{}
		err := d.deploy(context.Background(), st, log)
		var ee *ExitError
		if !errors.As(err, &ee) || len(r.calls) != tc.calls {
			t.Errorf("%s: err = %v calls = %d", tc.failOn, err, len(r.calls))
		}
		if !strings.Contains(log.text(), "boom") {
			t.Errorf("%s: output not logged", tc.failOn)
		}
	}
}

func TestContainerStates(t *testing.T) {
	web := func(state, health string) string {
		return fmt.Sprintf(`{"Service":"web","State":%q,"Health":%q,"ExitCode":3}`, state, health)
	}
	tests := []struct {
		name    string
		ps      []string
		wantErr string // empty: success
		sleeps  int
	}{
		{"running", []string{web("running", "")}, "", 0},
		{"healthy", []string{web("running", "healthy")}, "", 0},
		{"array form", []string{`[` + web("running", "healthy") + `]`}, "", 0},
		{"exited", []string{web("exited", "")}, "exited with code 3", 0},
		{"unhealthy", []string{web("running", "unhealthy")}, "unhealthy", 0},
		{"starting then healthy", []string{web("running", "starting"), web("running", "starting"), web("running", "healthy")}, "", 2},
		{"created then running", []string{web("created", ""), web("running", "")}, "", 1},
		{"stays starting", []string{web("running", "starting")}, "not ready in time: web=running/starting", 12},
		{"none", []string{""}, "no containers", 12},
		{"bad output", []string{"not json"}, "unexpected output", 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			st := newStack(t, true)
			r := &fakeRunner{ps: tc.ps}
			d, clk := newDeployer(r)
			err := d.Checker.Check(context.Background(), st, &fakeLog{})
			switch {
			case tc.wantErr == "" && err != nil:
				t.Fatalf("err = %v", err)
			case tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)):
				t.Fatalf("err = %v, want %q", err, tc.wantErr)
			}
			if errors.Is(err, engine.ErrNotReady) {
				t.Errorf("a container state is never a not-ready: %v", err)
			}
			if clk.sleeps != tc.sleeps {
				t.Errorf("sleeps = %d, want %d", clk.sleeps, tc.sleeps)
			}
		})
	}
}

func TestContainerCheckReadsOnlyStandardOutput(t *testing.T) {
	const warning = `The "DEMO_SECRET" variable is not set. Defaulting to a blank string.` + "\n"
	running := `{"Service":"web","State":"running","Health":""}`
	st := newStack(t, true)
	log := &fakeLog{}
	d, _ := newDeployer(&fakeRunner{ps: []string{running}, psStderr: warning})
	if err := d.Checker.Check(context.Background(), st, log); err != nil {
		t.Fatalf("a warning on standard error must not fail the check: %v", err)
	}
	if !strings.Contains(log.text(), strings.TrimSpace(warning)) {
		t.Errorf("the run log must name the warning:\n%s", log.text())
	}

	d, _ = newDeployer(&fakeRunner{ps: []string{"not json"}, psStderr: warning})
	if err := d.Checker.Check(context.Background(), st, &fakeLog{}); err == nil || !strings.Contains(err.Error(), "unexpected output") {
		t.Errorf("bad output: %v", err)
	}

	d, _ = newDeployer(&fakeRunner{ps: []string{strings.Repeat(" ", maxPSOutput) + running}})
	if err := d.Checker.Check(context.Background(), st, &fakeLog{}); err == nil || !strings.Contains(err.Error(), "the container listing is too large") {
		t.Errorf("a listing over the limit: %v", err)
	}
}

func TestContainerCheckCanBeDisabled(t *testing.T) {
	st := newStack(t, true)
	st.Rules = &stacks.Rules{Check: stacks.Check{Containers: false}}
	r := &fakeRunner{}
	d, _ := newDeployer(r)
	if err := d.Checker.Check(context.Background(), st, &fakeLog{}); err != nil || len(r.calls) != 0 {
		t.Fatalf("err = %v calls = %d", err, len(r.calls))
	}
}

func TestContextCancelStopsWaiting(t *testing.T) {
	st := newStack(t, true)
	r := &fakeRunner{ps: []string{`{"Service":"web","State":"running","Health":"starting"}`}}
	d, _ := newDeployer(r)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := d.Checker.Check(ctx, st, &fakeLog{}); err == nil {
		t.Fatal("want error")
	}
}

func TestHTTPCheck(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			w.WriteHeader(200)
		case "/flaky":
			if hits.Add(1) < 3 {
				w.WriteHeader(503)
				return
			}
			w.WriteHeader(204)
		case "/redirect":
			http.Redirect(w, r, "/ok", http.StatusFound)
		default:
			w.WriteHeader(500)
		}
	}))
	defer srv.Close()

	tests := []struct {
		name    string
		path    string
		status  int
		wantErr string
		sleeps  int
	}{
		{"ok", "/ok", 200, "", 0},
		{"retries until ok", "/flaky", 204, "", 2},
		{"wrong status", "/bad", 200, "status 500, want 200", 3},
		{"redirect is judged, not followed", "/redirect", 200, "status 302, want 200", 3},
		{"redirect expected", "/redirect", 302, "", 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			hits.Store(0)
			st := newStack(t, true)
			st.Rules = &stacks.Rules{Check: stacks.Check{HTTP: &stacks.HTTPCheck{URL: srv.URL + tc.path, Status: tc.status, ReadyWithin: 15 * time.Second, RequestTimeout: 10 * time.Second}}}
			r := &fakeRunner{}
			d, clk := newDeployer(r)
			d.Checker.Interval = 5 * time.Second
			err := d.Checker.Check(context.Background(), st, &fakeLog{})
			switch {
			case tc.wantErr == "" && err != nil:
				t.Fatalf("err = %v", err)
			case tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)):
				t.Fatalf("err = %v, want %q", err, tc.wantErr)
			}
			if got := errors.Is(err, engine.ErrNotReady); got != (tc.wantErr != "") {
				t.Errorf("not-ready = %v for %v", got, err)
			}
			if clk.sleeps != tc.sleeps {
				t.Errorf("sleeps = %d, want %d", clk.sleeps, tc.sleeps)
			}
		})
	}
}

func TestCanceledHTTPCheckIsNotReady(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(503) }))
	defer srv.Close()
	st := newStack(t, true)
	st.Rules = &stacks.Rules{Check: stacks.Check{HTTP: &stacks.HTTPCheck{URL: srv.URL, Status: 200, ReadyWithin: time.Hour, RequestTimeout: time.Second}}}
	d, _ := newDeployer(&fakeRunner{})
	ctx, cancel := context.WithCancel(context.Background())
	d.Checker.Sleep = func(context.Context, time.Duration) error { cancel(); return ctx.Err() }
	err := d.Checker.Check(ctx, st, &fakeLog{})
	if !errors.Is(err, engine.ErrNotReady) || !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}

func TestHTTPCheckRunsAfterContainers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) }))
	defer srv.Close()
	st := newStack(t, true)
	st.Rules = &stacks.Rules{Check: stacks.Check{Containers: true, HTTP: &stacks.HTTPCheck{URL: srv.URL, Status: 200, ReadyWithin: time.Second, RequestTimeout: time.Second}}}
	r := &fakeRunner{ps: []string{`{"Service":"web","State":"exited"}`}}
	d, _ := newDeployer(r)
	if err := d.Checker.Check(context.Background(), st, &fakeLog{}); err == nil || errors.Is(err, engine.ErrNotReady) {
		t.Fatalf("an exited container must fail before the probe and is not a not-ready: %v", err)
	}
}

func TestParseProductionEnv(t *testing.T) {
	getenv := func(k string) string {
		return map[string]string{"HOME": "/home/demo", "DOCKER_HOST": "tcp://example.invalid:1",
			"DOCKER_CONFIG": "/elsewhere/docker", "QHOST_STATE_DIR": "/elsewhere"}[k]
	}
	env := ProductionEnv(getenv, "/var/lib/demo", "")
	got := strings.Join(env, " ")
	for _, want := range []string{"HOME=/home/demo", "DOCKER_CONFIG=/var/lib/demo/docker", "QHOST_STATE_DIR=/var/lib/demo",
		"PATH=/var/lib/demo/docker/bin:" + fixedPath, "DOCKER_HOST=unix:///var/run/docker.sock"} {
		if !slicesContain(env, want) {
			t.Errorf("env lacks %q: %q", want, env)
		}
	}
	if strings.Contains(got, "example.invalid") || strings.Contains(got, "/elsewhere") {
		t.Errorf("env takes over the service environment: %q", env)
	}
	got = strings.Join(ProductionEnv(getenv, "/var/lib/demo", "/run/user/1000/docker.sock"), " ")
	if !strings.Contains(got, "DOCKER_HOST=unix:///run/user/1000/docker.sock") || strings.Contains(got, "example.invalid") {
		t.Errorf("named socket: %q", got)
	}
}

func TestNewPassesTheSocketToEveryDockerCall(t *testing.T) {
	d := New(nil, "/var/lib/demo", "/run/demo/docker.sock")
	want := "DOCKER_HOST=unix:///run/demo/docker.sock"
	if !slicesContain(d.Exec.Env, want) || d.Checker.Exec != d.Exec {
		t.Errorf("deployer env = %q", d.Exec.Env)
	}
	if !slicesContain(New(nil, "/var/lib/demo", "").Exec.Env, "DOCKER_HOST=unix:///var/run/docker.sock") {
		t.Error("empty socket must mean the default")
	}
}

func TestEveryComposeCallCarriesTheSocket(t *testing.T) {
	st := newStack(t, true)
	r := &fakeRunner{ps: []string{runningJSON}}
	d, _ := newDeployer(r)
	d.Exec.Env = ProductionEnv(func(string) string { return "" }, "/var/lib/demo", "/run/demo/docker.sock")
	ctx := context.Background()
	log := &fakeLog{}
	_ = d.deploy(ctx, st, log)
	_ = d.Exec.Stop(ctx, st, log)
	_ = d.Exec.Start(ctx, st, log)
	_ = d.Exec.Restart(ctx, st, log)
	_ = d.Checker.Check(ctx, st, &fakeLog{})
	_, _ = d.Exec.VolumeNames(ctx, st, log)
	if len(r.calls) < 6 {
		t.Fatalf("only %d calls", len(r.calls))
	}
	for _, c := range r.calls {
		if !slicesContain(c.Env, "DOCKER_HOST=unix:///run/demo/docker.sock") {
			t.Errorf("call %v has env %q", c.Args, c.Env)
		}
	}
}

func slicesContain(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func TestVolumeNamesReadsOnlyTheNames(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{".env": "A=1\n", "secrets.env": "TOKEN=invented\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	st := stacks.Stack{Name: "demo", Dir: dir, ComposeFiles: []string{"compose.yaml"}}
	for name, tc := range map[string]struct {
		out     string
		want    map[string]string
		wantErr bool
	}{
		"scoped and external": {`{"volumes":{"db":{"name":"demo_db"},"shared":{"name":"shared-vol","external":true}}}`,
			map[string]string{"db": "demo_db", "shared": "shared-vol"}, false},
		"none":      {`{"name":"demo"}`, map[string]string{}, false},
		"no name":   {`{"volumes":{"db":{}}}`, nil, true},
		"not json":  {`oops`, nil, true},
		"too large": {strings.Repeat(" ", maxConfigOutput+1), nil, true},
	} {
		t.Run(name, func(t *testing.T) {
			r := &stdoutRunner{out: tc.out}
			x := &Executor{Runner: r}
			got, err := x.VolumeNames(context.Background(), st, &fakeLog{})
			if (err != nil) != tc.wantErr || fmt.Sprint(got) != fmt.Sprint(tc.want) {
				t.Fatalf("got %v, %v", got, err)
			}
			if !strings.HasSuffix(strings.Join(r.args, " "), "config --format json") {
				t.Fatalf("args = %v", r.args)
			}
		})
	}
}

// stdoutRunner answers on the command's Stdout, as docker does for `compose config`.
type stdoutRunner struct {
	out  string
	args []string
}

func (r *stdoutRunner) Run(_ context.Context, c Command) (Result, error) {
	r.args = c.Args
	_, err := c.Stdout.Write([]byte(r.out))
	return Result{Output: []byte("warning on stderr")}, err
}

func TestRunningSeesStartedContainers(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{".env": "A=1\n", "secrets.env": "TOKEN=invented\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	st := stacks.Stack{Name: "demo", Dir: dir, ComposeFiles: []string{"compose.yaml"}}
	for out, want := range map[string]bool{
		"": false, `{"Service":"app","State":"exited"}`: false, `{"Service":"app","State":"running"}`: true,
	} {
		x := &Executor{Runner: &fakeRunner{ps: []string{out}}}
		if got, err := x.Running(context.Background(), st, &fakeLog{}); err != nil || got != want {
			t.Fatalf("ps %q: %v, %v", out, got, err)
		}
	}
}

type fakeBackups struct {
	created, restored []string
	err               error
}

func (b *fakeBackups) Create(_ context.Context, st stacks.Stack, commit string, log Logger) (string, error) {
	log.Step("backup")
	b.created = append(b.created, st.Name+"@"+commit)
	return "backup-1", b.err
}

func (b *fakeBackups) Exists(stacks.Stack, string) (bool, error) { return true, nil }

func (b *fakeBackups) Restore(_ context.Context, st stacks.Stack, id string, _ Logger) error {
	b.restored = append(b.restored, st.Name+"/"+id)
	return b.err
}

func TestDeployerSteps(t *testing.T) {
	st := newStack(t, true)
	r := &fakeRunner{ps: []string{runningJSON}}
	d, _ := newDeployer(r)
	ctx := context.Background()
	// a nil run log discards the lines
	for _, step := range []func() error{
		func() error { return d.Stop(ctx, st, nil) },
		func() error { return d.Pull(ctx, st, nil, nil) },
		func() error { return d.Up(ctx, st, nil) },
		func() error { return d.Check(ctx, st, nil) },
	} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	var verbs []string
	for _, c := range r.calls {
		verbs = append(verbs, commandVerb(c.Args))
	}
	if strings.Join(verbs, " ") != "stop pull up ps" {
		t.Fatalf("verbs = %v", verbs)
	}
	r.ps = []string{`{"Name":"demo-stack-web-1","Service":"web","State":"exited","ExitCode":1}`}
	if err := d.Check(ctx, st, nil); err == nil || !strings.HasPrefix(err.Error(), "check failed: ") {
		t.Fatalf("check err = %v", err)
	}
}

func TestDeployerBackupNeedsRulesAndBackups(t *testing.T) {
	st := newStack(t, true)
	d, _ := newDeployer(&fakeRunner{})
	ctx := context.Background()
	commit := strings.Repeat("a", 40)
	if _, err := d.Backup(ctx, st, commit, nil); !errors.Is(err, engine.ErrNoBackup) {
		t.Fatalf("without backups: %v", err)
	}
	if err := d.Restore(ctx, st, "backup-1", nil); !errors.Is(err, engine.ErrNoBackup) {
		t.Fatalf("restore without backups: %v", err)
	}
	b := &fakeBackups{}
	d.Backups = b
	if _, err := d.Backup(ctx, st, commit, nil); !errors.Is(err, engine.ErrNoBackup) || len(b.created) != 0 {
		t.Fatalf("without rules: %v %v", err, b.created)
	}
	st.Rules = &stacks.Rules{Backup: &stacks.Backup{Paths: []string{"data/db"}}}
	id, err := d.Backup(ctx, st, commit, nil)
	if err != nil || id != "backup-1" || len(b.created) != 1 || b.created[0] != "demo-stack@"+commit {
		t.Fatalf("backup = %q %v %v", id, err, b.created)
	}
	if err := d.Restore(ctx, st, id, nil); err != nil || len(b.restored) != 1 || b.restored[0] != "demo-stack/backup-1" {
		t.Fatalf("restore = %v %v", err, b.restored)
	}
}

func TestInputsOfMatchesTheDeployCall(t *testing.T) {
	dir := t.TempDir()
	st := stacks.Stack{Name: "demo", Dir: dir, ComposeFiles: []string{"compose.yaml", "compose.override.yaml"}}
	in, err := InputsOf(st)
	if err != nil || in.Project != "demo" || len(in.EnvFiles) != 0 ||
		strings.Join(in.ComposeFiles, "|") != filepath.Join(dir, "compose.yaml")+"|"+filepath.Join(dir, "compose.override.yaml") {
		t.Fatalf("inputs = %+v, %v", in, err)
	}
	for _, f := range []string{".env", "secrets.env"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("DEMO_KEY=invented\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	in, err = InputsOf(st)
	if err != nil || strings.Join(in.EnvFiles, "|") != filepath.Join(dir, ".env")+"|"+filepath.Join(dir, "secrets.env") {
		t.Fatalf("inputs with env files = %+v, %v", in, err)
	}
	if _, err := InputsOf(stacks.Stack{Name: "demo", Dir: dir, ComposeFiles: []string{"../x.yaml"}}); err == nil {
		t.Fatal("a compose file outside the folder was accepted")
	}
	if _, err := InputsOf(stacks.Stack{Name: "Bad Name", Dir: dir, ComposeFiles: []string{"compose.yaml"}}); err == nil {
		t.Fatal("an invalid project name was accepted")
	}
}

func TestExtraComposeFilesComeLast(t *testing.T) {
	st := newStack(t, true)
	extra := filepath.Join(t.TempDir(), "net.yml")
	st.ExtraComposeFiles = []string{extra}
	x := &Executor{}
	c, err := x.command(st, st.Name, 0, "ps")
	if err != nil {
		t.Fatal(err)
	}
	want := append(globalArgs(st), "-f", extra, "ps")
	if strings.Join(c.Args, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("args = %q, want %q", c.Args, want)
	}
	in, err := InputsOf(st)
	if err != nil || in.ComposeFiles[len(in.ComposeFiles)-1] != extra {
		t.Fatalf("inputs = %+v, %v", in, err)
	}
	for _, bad := range []string{"", "net.yml", "/a/../net.yml", "/a//net.yml", "-/net.yml", "/a/n\x00.yml", "/a/n\n.yml", "/a/n\x7f.yml"} {
		st.ExtraComposeFiles = []string{bad}
		if _, err := x.command(st, st.Name, 0, "ps"); err == nil {
			t.Errorf("extra file %q accepted", bad)
		}
		if _, err := InputsOf(st); err == nil {
			t.Errorf("InputsOf accepted %q", bad)
		}
	}
}

func TestHTTPCheckJudgesBodyText(t *testing.T) {
	const secret = "tok-ZZ-demo-secret"
	long := strings.Repeat("a", 64<<10) + "late-marker"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/long":
			_, _ = io.WriteString(w, long)
		default:
			_, _ = io.WriteString(w, "Migration is in progress "+secret)
		}
	}))
	defer srv.Close()
	tests := []struct {
		name, path, contains, excludes, wantErr string
	}{
		{"both met", "/", "in progress", "ready", ""},
		{"status right, text missing", "/", "ready", "", "does not contain the expected text"},
		{"excluded text present", "/", "", "in progress", "contains the excluded text"},
		{"case counts", "/", "migration", "", "does not contain the expected text"},
		{"text behind 64 KiB", "/long", "late-marker", "", "does not contain the expected text"},
		{"excluded behind 64 KiB is not seen", "/long", "", "late-marker", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			st := newStack(t, true)
			st.Rules = &stacks.Rules{Check: stacks.Check{HTTP: &stacks.HTTPCheck{URL: srv.URL + tc.path, Status: 200,
				ReadyWithin: time.Second, RequestTimeout: time.Second, Contains: tc.contains, Excludes: tc.excludes}}}
			d, _ := newDeployer(&fakeRunner{})
			log := &fakeLog{}
			err := d.Checker.Check(context.Background(), st, log)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("err = %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want %q", err, tc.wantErr)
			}
			for _, s := range []string{err.Error(), log.text()} {
				for _, leak := range []string{secret, "Migration", "progress"} {
					if strings.Contains(s, leak) {
						t.Errorf("message leaks the response (%q): %s", leak, s)
					}
				}
			}
		})
	}
}

func TestDeployerBacksUpTheDefaultUnlessSwitchedOff(t *testing.T) {
	st := newStack(t, true)
	if err := os.MkdirAll(filepath.Join(st.Dir, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	d, _ := newDeployer(&fakeRunner{})
	b := &fakeBackups{}
	d.Backups = b
	if !d.WillBackup(st) {
		t.Fatal("the default of a stack without settings is not planned")
	}
	st.Rules = &stacks.Rules{}
	if !d.WillBackup(st) {
		t.Fatal("the default is not planned")
	}
	if _, err := d.Backup(context.Background(), st, strings.Repeat("a", 40), nil); err != nil || len(b.created) != 1 {
		t.Fatalf("default backup: %v %v", err, b.created)
	}
	off := false
	d.HostBackupOff = func() bool { return !off }
	if d.WillBackup(st) {
		t.Fatal("the host switch does not stop the backup")
	}
	if _, err := d.Backup(context.Background(), st, strings.Repeat("a", 40), nil); !errors.Is(err, engine.ErrNoBackup) || len(b.created) != 1 {
		t.Fatalf("host off: %v %v", err, b.created)
	}
	off = true
	st.Rules = &stacks.Rules{BackupOff: true}
	if d.WillBackup(st) {
		t.Fatal("backup.enabled: false does not stop the backup")
	}
}
