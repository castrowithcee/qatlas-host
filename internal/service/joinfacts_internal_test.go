package service

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-kit/docker"

	"github.com/castrowithcee/qatlas-host/internal/appnet"
	"github.com/castrowithcee/qatlas-host/internal/compose"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

type countingDocker struct {
	probeDocker
	calls int
}

func (c *countingDocker) List(ctx context.Context) ([]docker.Container, error) {
	c.calls++
	return c.probeDocker.List(ctx)
}

type fakeProber struct {
	exists bool
	calls  int
}

func (p *fakeProber) ProxyNetworkExists(context.Context, stacks.Stack, compose.Logger) (bool, error) {
	p.calls++
	return p.exists, nil
}

func joinFixture(t *testing.T, join bool, networks []string) (*repoService, stacks.Stack, *countingDocker, *fakeProber) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "demo")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte("services:\n  app:\n    image: nginx\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	st := stacks.Stack{Name: "demo", Folder: "demo", Dir: dir, ComposeFiles: []string{"compose.yaml"}}
	store := appnet.Open(t.TempDir())
	if join {
		if err := store.Set(st, "app"); err != nil {
			t.Fatal(err)
		}
	}
	labels := map[string]string{projectLabel: "demo", serviceLabel: "app"}
	det := docker.Details{Container: docker.Container{ID: "c1", Name: "demo-app-1", Labels: labels}}
	for _, n := range networks {
		det.Networks = append(det.Networks, docker.Network{Name: n})
	}
	d := &countingDocker{probeDocker: probeDocker{list: []docker.Container{{ID: "c1", Name: "demo-app-1", State: "running", Labels: labels}},
		details: map[string]docker.Details{"c1": det}}}
	p := &fakeProber{exists: true}
	return &repoService{joins: store, netProbe: p, hostFacts: hostFacts{docker: d}}, st, d, p
}

func TestJoinFactsFindContainersOutsideTheNetworkAndAMissingNetwork(t *testing.T) {
	ctx := context.Background()
	r, st, _, p := joinFixture(t, true, []string{"demo_default"})
	got := r.joinFacts(ctx, []stacks.Stack{st})["demo"]
	if len(got.NotConnected) != 1 || got.NotConnected[0] != "demo-app-1" || got.File == "" || got.Network != "qhost-proxy-demo" {
		t.Fatalf("facts = %+v", got)
	}
	if r, st, _, _ := joinFixture(t, true, []string{"demo_default", "qhost-proxy-demo"}); len(r.joinFacts(ctx, []stacks.Stack{st})) != 0 {
		t.Fatal("a connected container must give no fact")
	}
	p.exists = false
	if got := r.joinFacts(ctx, []stacks.Stack{st})["demo"]; !got.NetworkMissing || len(got.NotConnected) != 0 {
		t.Fatalf("facts = %+v", got)
	}
}

func TestJoinFactsCarryTheProblemOfTheFileWithoutAskingTheEngine(t *testing.T) {
	r, st, d, p := joinFixture(t, true, nil)
	if err := os.WriteFile(filepath.Join(st.Dir, "compose.yaml"), []byte("services:\n  other:\n    image: nginx\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := r.joinFacts(context.Background(), []stacks.Stack{st})["demo"]
	if got.Problem == "" || d.calls != 0 || p.calls != 0 {
		t.Fatalf("facts = %+v, docker calls %d, network calls %d", got, d.calls, p.calls)
	}
}

func TestStackWithoutJoinCausesNoEngineCall(t *testing.T) {
	r, st, d, p := joinFixture(t, false, nil)
	if got := r.joinFacts(context.Background(), []stacks.Stack{st}); len(got) != 0 || d.calls != 0 || p.calls != 0 {
		t.Fatalf("facts = %+v, docker calls %d, network calls %d", got, d.calls, p.calls)
	}
}
