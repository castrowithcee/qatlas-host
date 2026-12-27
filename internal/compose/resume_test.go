package compose

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

func TestStartWaitsForADependencyToBeHealthy(t *testing.T) {
	const app, db = `{"ID":"c-app","Service":"app","State":"running"}`, `{"ID":"c-db","Service":"db","State":"running","Health":"`
	r := &fakeRunner{
		ps:      []string{app + "\n" + db + `healthy"}`, db + `starting"}`, db + `starting"}`, db + `healthy"}`},
		outputs: map[string]string{"config": `{"services":{"app":{"depends_on":{"db":{"condition":"service_healthy"}}},"db":{}}}`},
	}
	x := &Executor{Runner: r, healthPoll: time.Millisecond}
	st := stacks.Stack{Name: "demo", Dir: t.TempDir(), ComposeFiles: []string{"compose.yaml"}}
	groups, err := x.RunningContainers(context.Background(), st, &fakeLog{})
	if err != nil {
		t.Fatal(err)
	}
	r.calls = nil
	if err := x.StartContainers(context.Background(), st, &fakeLog{}, groups); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range r.calls {
		if c.Args[0] == "start" {
			got = append(got, strings.Join(c.Args, " "))
		} else {
			got = append(got, commandVerb(c.Args))
		}
	}
	if want := []string{"start c-db", "ps", "ps", "ps", "start c-app"}; !slices.Equal(got, want) {
		t.Fatalf("calls %q, want %q", got, want)
	}
}

func TestStartGoesOnWithTheOtherContainersWhenOneFails(t *testing.T) {
	r := &fakeRunner{}
	groups := []StartGroup{{IDs: []string{"c-db"}, Await: []string{"c-db"}}, {IDs: []string{"c-app"}}}
	x := &Executor{Runner: failingStart{r, "c-db"}}
	err := x.StartContainers(context.Background(), stacks.Stack{Name: "demo", Dir: t.TempDir()}, &fakeLog{}, groups)
	if err == nil || len(r.calls) != 1 || r.calls[0].Args[1] != "c-app" {
		t.Fatalf("err %v, calls %v", err, r.calls)
	}
}

// failingStart fails the start of one container and hands every other call on.
type failingStart struct {
	next *fakeRunner
	id   string
}

func (f failingStart) Run(ctx context.Context, c Command) (Result, error) {
	if slices.Contains(c.Args, f.id) {
		return Result{}, &ExitError{Code: 1}
	}
	return f.next.Run(ctx, c)
}

func TestStartAndCheckExceptLeaveTheContainersOff(t *testing.T) {
	const app, side = `{"ID":"c-app","Service":"app","State":"exited"}`, `{"ID":"c-side","Service":"side","State":"exited"}`
	const once = `{"ID":"c-once","Service":"app","State":"exited","Labels":"a=b,com.docker.compose.oneoff=True"}`
	r := &fakeRunner{ps: []string{app + "\n" + side + "\n" + once}, outputs: map[string]string{"config": `{"services":{}}`}}
	d := &Deployer{Exec: &Executor{Runner: r}}
	d.Checker = &Checker{Exec: d.Exec}
	st := stacks.Stack{Name: "demo", Dir: t.TempDir(), ComposeFiles: []string{"compose.yaml"}}
	if err := d.StartExcept(context.Background(), st, []string{"c-side"}, nil); err != nil {
		t.Fatal(err)
	}
	if last := r.calls[len(r.calls)-1].Args; !slices.Equal(last, []string{"start", "c-app"}) {
		t.Fatalf("last call %q", last)
	}
	r.ps = []string{strings.Replace(app, "exited", "running", 1) + "\n" + side}
	if err := d.CheckExcept(context.Background(), st, []string{"c-side"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := d.CheckExcept(context.Background(), st, []string{"c-app", "c-side"}, nil); err != nil {
		t.Fatalf("a stack whose containers are all left off: %v", err)
	}
	if err := d.CheckExcept(context.Background(), st, nil, nil); err == nil {
		t.Fatal("a container that is off and not left out passed the check")
	}
}
