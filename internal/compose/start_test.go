package compose

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"
	"text/template"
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

// networkRunner answers the listings of containers and networks; ups are the answers to each up, nil when it works.
type networkRunner struct {
	ps, needs, networks string
	ups                 []error
	upArgs              []string
}

func (r *networkRunner) Run(_ context.Context, c Command) (Result, error) {
	line, out := strings.Join(c.Args, " "), ""
	switch {
	case strings.Contains(line, " up "):
		r.upArgs = append(r.upArgs, line[strings.Index(line, " up ")+1:])
		err := r.ups[0]
		r.ups = r.ups[1:]
		return Result{}, err
	case strings.HasSuffix(line, "config --format json"):
		out = `{"services":{"app":{},"worker":{}}}`
	case strings.Contains(line, " ps "):
		out = r.ps
	case strings.HasPrefix(line, "container inspect"):
		out = r.needs
	case strings.HasPrefix(line, "network ls"):
		out = r.networks
	}
	if c.Stdout != nil {
		_, err := io.WriteString(c.Stdout, out)
		return Result{}, err
	}
	return Result{Output: []byte(out)}, nil
}

func TestNetworkGone(t *testing.T) {
	const app = `{"ID":"a1","Service":"app","State":"exited"}` + "\n"
	const running = `{"ID":"b1","Service":"worker","State":"running"}` + "\n"
	const oneoff = `{"ID":"c1","Service":"worker","State":"running","Labels":"com.docker.compose.oneoff=True"}` + "\n"
	const orphan = `{"ID":"d1","Service":"old","State":"exited"}` + "\n"
	const present = "id1\nweb_default\n"
	for name, tc := range map[string]struct {
		ps, needs, networks string
		want                bool
	}{
		"gone":                      {app, "id1\n\n", "id2\nother\n", true},
		"made again under its name": {app, "id1\n\n", "id2\nweb_default\n", true},
		"present":                   {app + oneoff, "id1\n\n", present, false},
		"never started, by name":    {app, "web_default\n\n", present, false},
		"no network":                {app, "\n", present, false},
		"another container runs":    {app + running, "id1\n", "", false},
		"only of a former service":  {orphan, "id1\n", "", false},
		"no containers":             {"", "", "", false},
	} {
		r := &networkRunner{ps: tc.ps, needs: tc.needs, networks: tc.networks}
		got, err := (&Executor{Runner: r}).NetworkGone(context.Background(), newStack(t, false), &fakeLog{})
		if err != nil || got != tc.want {
			t.Errorf("%s: %v, %v", name, got, err)
		}
	}
}

func TestNeededNetworks(t *testing.T) {
	type network struct{ NetworkID string }
	var c struct {
		NetworkSettings struct{ Networks map[string]*network }
	}
	c.NetworkSettings.Networks = map[string]*network{"bridge": {"old"}, "web_default": {"id1"}, "web_new": {}}
	var out strings.Builder
	if err := template.Must(template.New("").Parse(neededNetworks)).Execute(&out, c); err != nil {
		t.Fatal(err)
	}
	if got := strings.Fields(out.String()); !slices.Equal(got, []string{"bridge", "id1", "web_new"}) {
		t.Fatalf("needed = %q", got)
	}
}

func TestRecreateKeepsVolumesAndUpdatesNothing(t *testing.T) {
	r := &networkRunner{ups: []error{nil}}
	if err := (&Executor{Runner: r}).Recreate(context.Background(), newStack(t, false), &fakeLog{}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.upArgs, []string{"up -d --force-recreate --pull missing"}) {
		t.Fatalf("up = %q", r.upArgs)
	}
}

func TestARolloutRecreatesContainersOnlyForAGoneNetwork(t *testing.T) {
	failed := &ExitError{Code: 1}
	const ps = `{"ID":"a1","Service":"app","State":"exited"}` + "\n" + `{"ID":"b1","Service":"worker","State":"running"}` + "\n"
	for name, tc := range map[string]struct {
		networks string
		ups      []error
		calls    int
		ok       bool
	}{
		"works":             {"id2\n", []error{nil}, 1, true},
		"network gone":      {"id2\n", []error{failed, nil}, 2, true},
		"another cause":     {"id1\n", []error{failed}, 1, false},
		"still not working": {"id2\n", []error{failed, failed}, 2, false},
	} {
		r := &networkRunner{ps: ps, needs: "id1\n", networks: tc.networks, ups: tc.ups}
		err := (&Deployer{Exec: &Executor{Runner: r}}).Up(context.Background(), newStack(t, false), nil)
		if (err == nil) != tc.ok || len(r.upArgs) != tc.calls {
			t.Errorf("%s: %v, up = %q", name, err, r.upArgs)
		}
		if tc.calls == 2 && r.upArgs[1] != "up -d --remove-orphans --force-recreate" {
			t.Errorf("%s: second up = %q", name, r.upArgs[1])
		}
	}
}
