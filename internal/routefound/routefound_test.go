package routefound

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

type fake struct {
	stacks     []control.StacksResult
	groups     []control.ContainerGroup
	details    map[string]control.ContainerDetail
	stacksErr  error
	detailsErr map[string]error
}

func (f fake) Stacks(context.Context) ([]control.StacksResult, error) { return f.stacks, f.stacksErr }
func (f fake) Containers(context.Context) ([]control.ContainerGroup, error) {
	return f.groups, nil
}
func (f fake) Container(_ context.Context, name string) (control.ContainerDetail, error) {
	return f.details[name], f.detailsErr[name]
}

func TestParseKeepsTraefikRoutersOnly(t *testing.T) {
	got := Parse(map[string]string{"traefik.enable": "true", "traefik.http.routers.web.rule": "Host(`a.example.org`)",
		"traefik.http.routers.api.rule": "Host(`b.example.org`)", "traefik.http.routers.web.tls": "true", "other": "x"})
	if len(got) != 2 || got[0].Router != "api" || got[1].Rule != "Host(`a.example.org`)" || got[1].Enable != "true" {
		t.Fatalf("%+v", got)
	}
	if got := Parse(map[string]string{"traefik.enable": "false"}); len(got) != 1 || got[0].Router != "" || got[0].Enable != "false" {
		t.Errorf("enable only: %+v", got)
	}
	if got := Parse(map[string]string{"com.example.x": "1"}); got != nil {
		t.Errorf("foreign labels: %+v", got)
	}
}

func TestCollectReadsComposeAndRunningContainersAndMergesTheSame(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "shop")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	compose := "services:\n  web:\n    image: example/web:1\n    labels:\n      - traefik.enable=true\n      - traefik.http.routers.web.rule=Host(`a.example.org`)\n  db:\n    image: example/db:1\n"
	if err := os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte(compose), 0o644); err != nil {
		t.Fatal(err)
	}
	f := fake{
		stacks: []control.StacksResult{{Dir: root, Stacks: []control.StackInfo{{Name: "shop", Folder: "shop"}}}},
		groups: []control.ContainerGroup{{Containers: []control.ContainerSummary{
			{Name: "shop-web-1", EngineState: "running"}, {Name: "old-1", EngineState: "exited"}, {Name: "gone-1", EngineState: "running"}}}},
		details: map[string]control.ContainerDetail{"shop-web-1": {Project: "shop", ContainerSummary: control.ContainerSummary{Name: "shop-web-1"},
			Labels: map[string]string{"com.docker.compose.service": "web", "traefik.http.routers.web.rule": "Host(`a.example.org`)", "traefik.enable": "true"}}},
		detailsErr: map[string]error{"gone-1": errors.New("no such container")},
	}
	r := Collect(context.Background(), f)
	if len(r.Found) != 1 {
		t.Fatalf("found %+v", r.Found)
	}
	got := r.Found[0]
	if got.Stack != "shop" || got.Service != "web" || got.Container != "shop-web-1" || !got.InCompose || !got.Running {
		t.Errorf("%+v", got)
	}
	if len(r.Notes) != 1 {
		t.Errorf("notes %v", r.Notes)
	}
}

func TestCollectKeepsGoingWhenTheStacksCannotBeRead(t *testing.T) {
	r := Collect(context.Background(), fake{stacksErr: errors.New("service down")})
	if len(r.Found) != 0 || len(r.Notes) != 1 {
		t.Errorf("%+v", r)
	}
}
