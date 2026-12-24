package routefound

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

func TestTheRoutesInTheLabelsOfAThousandStacksAreAllFoundAndJudged(t *testing.T) {
	const size = 1000
	var list []routes.Route
	var networks []string
	root := t.TempDir()
	f := fake{stacks: []control.StacksResult{{Dir: root}}, groups: make([]control.ContainerGroup, 1), details: map[string]control.ContainerDetail{}}
	add := func(d control.ContainerDetail) {
		d.EngineState = "running"
		f.details[d.Name] = d
		f.groups[0].Containers = append(f.groups[0].Containers, d.ContainerSummary)
	}
	for i := range size {
		name := fmt.Sprintf("shop-%04d", i)
		networks = append(networks, routes.NetworkName(name))
		list = append(list, routes.Route{Domain: "own-" + name + ".example.org", Cert: routes.CertACME,
			Target: routes.Target{Kind: routes.KindStack, Stack: name, Service: "web", Port: 8080}})
		write(t, "services:\n  web:\n    image: example/web:1\n    labels:\n      traefik.enable: \"true\"\n      "+
			rulePrefix+name+".rule: Host(`"+name+".example.org`)\n", root, name, "compose.yaml")
		f.stacks[0].Stacks = append(f.stacks[0].Stacks, control.StackInfo{Name: name, Folder: name, SourceDir: filepath.Clean(root)})
		add(app(name))
	}
	useProxy(t, "on", list...)
	add(proxyContainer(networks...))

	r := Collect(context.Background(), f)
	if len(r.Found) != size || len(r.Notes) != 0 {
		t.Fatalf("%d found, notes %v", len(r.Found), r.Notes)
	}
	for _, got := range r.Found {
		if !got.InCompose || !got.Running || got.Status.State != StateActive {
			t.Fatalf("%+v", got)
		}
	}
}
