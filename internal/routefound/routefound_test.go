package routefound

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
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

func TestParseCaddyKeepsSiteLabelsOnly(t *testing.T) {
	got := ParseCaddy(map[string]string{"caddy_1": "b.example.org", "caddy": "a.example.org", "caddy.reverse_proxy": "web:80", "caddyx": "no", "traefik.enable": "true"})
	if len(got) != 2 || got[0].Router != "caddy" || got[0].Rule != "a.example.org" || got[1].Router != "caddy_1" || got[0].Proxy != ProxyCaddy {
		t.Fatalf("%+v", got)
	}
	if got := ParseCaddy(map[string]string{"com.example.x": "1"}); got != nil {
		t.Errorf("foreign labels: %+v", got)
	}
}

func TestCaddyContainerShowsConfigurationAndSkipsOthersAndTheStackOfQhost(t *testing.T) {
	d := control.ContainerDetail{Kind: control.ContainerKindForeign, ContainerSummary: control.ContainerSummary{Image: "caddy:2.11.9@sha256:abc"},
		Mounts: []control.ContainerMount{{Type: "bind", Source: "/home/u/proxy/Caddyfile", Destination: "/etc/caddy/Caddyfile"}, {Type: "volume", Name: "data", Destination: "/data"}},
		Ports:  []control.ContainerPort{{PrivatePort: 80, PublicPort: 80}, {PrivatePort: 2019}}}
	got := CaddyContainer(d)
	if got == nil || got.Proxy != ProxyCaddy || got.Rule != "image caddy:2.11.9@sha256:abc, /etc/caddy/Caddyfile from /home/u/proxy/Caddyfile, published ports 80" {
		t.Fatalf("%+v", got)
	}
	d.Mounts = nil
	if got := CaddyContainer(d); got == nil || !strings.Contains(got.Rule, "default Caddyfile") {
		t.Errorf("no mount: %+v", got)
	}
	d.Kind, d.Project = control.ContainerKindOwn, recipe.CaddyRecipeName
	if got := CaddyContainer(d); got != nil {
		t.Errorf("the stack of qhost was found: %+v", got)
	}
	for _, image := range []string{"nginx:1", "example/caddy-extra:1", "lucaslorentz/caddy-docker-proxy:2"} {
		if got := CaddyContainer(control.ContainerDetail{ContainerSummary: control.ContainerSummary{Image: image}}); got != nil {
			t.Errorf("%s found: %+v", image, got)
		}
	}
	if got := CaddyContainer(control.ContainerDetail{ContainerSummary: control.ContainerSummary{Image: "ghcr.io/example/caddy:2"}}); got == nil {
		t.Error("the image of another registry is not found")
	}
}

func TestCollectFindsACaddyContainerAndCaddyLabelsInCompose(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "edge")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	compose := "services:\n  web:\n    image: example/web:1\n    labels:\n      caddy: a.example.org\n"
	if err := os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte(compose), 0o644); err != nil {
		t.Fatal(err)
	}
	f := fake{
		stacks: []control.StacksResult{{Dir: root, Stacks: []control.StackInfo{{Name: "edge", Folder: "edge"}}}},
		groups: []control.ContainerGroup{{Containers: []control.ContainerSummary{{Name: "proxy", EngineState: "running"}, {Name: "caddy-caddy-1", EngineState: "running"}}}},
		details: map[string]control.ContainerDetail{
			"proxy":         {Kind: control.ContainerKindSingle, ContainerSummary: control.ContainerSummary{Name: "proxy", Image: "caddy:2"}},
			"caddy-caddy-1": {Kind: control.ContainerKindOwn, Project: "caddy", ContainerSummary: control.ContainerSummary{Name: "caddy-caddy-1", Image: "caddy:2"}},
		},
	}
	r := Collect(context.Background(), f)
	if len(r.Found) != 2 || r.Found[0].Stack != "" || r.Found[0].Container != "proxy" || r.Found[1].Stack != "edge" || r.Found[1].Rule != "a.example.org" {
		t.Fatalf("%+v", r.Found)
	}
}
