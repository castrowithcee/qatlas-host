package compose

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// listRunner answers listings by the last --filter of the call on standard output, with a warning on standard error.
func listRunner(answers map[string]string, calls *[]string) funcRunner {
	return func(c Command) (Result, error) {
		*calls = append(*calls, strings.Join(c.Args, " "))
		i := slices.Index(c.Args, "--filter")
		if i < 0 {
			return Result{}, nil
		}
		key := c.Args[0] + " " + c.Args[i+1]
		if c.Args[0] != "ps" {
			key = c.Args[0]
		}
		_, _ = io.WriteString(c.Stdout, answers[key])
		return Result{Output: []byte("WARNING: something\n")}, nil
	}
}

func TestProjectPartsKeepsOthersApart(t *testing.T) {
	own := "id1\tshop-web-1,other/alias\tshop\t/srv/stacks/shop\n"
	var calls []string
	d := &Deployer{Exec: &Executor{Runner: listRunner(map[string]string{
		"ps label=com.docker.compose.project=shop":                         own + "id2\tshop-old-1\tshop\t/opt/shop\n",
		"ps label=com.docker.compose.project.working_dir=/srv/stacks/shop": own + "id3\tx-1\tx\t/srv/stacks/shop\n",
		"volume":                  "shop_db\nshop_files\n",
		"network":                 "shop_default\n",
		"ps volume=shop_db":       own,
		"ps volume=shop_files":    own + "id9\tblog-app-1\tblog\t/srv/stacks/blog\n",
		"ps network=shop_default": own,
	}, &calls)}}
	p, err := d.ProjectParts(context.Background(), "shop", "/srv/stacks/shop", &fakeLog{})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Containers) != 1 || p.Containers[0].ID != "id1" || p.Containers[0].Name != "shop-web-1" {
		t.Fatalf("containers = %+v", p.Containers)
	}
	if len(p.Elsewhere) != 2 || p.Elsewhere[0].ID != "id2" || p.Elsewhere[1].ID != "id3" {
		t.Fatalf("elsewhere = %+v", p.Elsewhere)
	}
	if len(p.Volumes) != 2 || p.Volumes[0].Users != nil || !slices.Equal(p.Volumes[1].Users, []string{"blog-app-1"}) {
		t.Fatalf("volumes = %+v", p.Volumes)
	}
	if len(p.Networks) != 1 || p.Networks[0].Name != "shop_default" {
		t.Fatalf("networks = %+v", p.Networks)
	}
	if all := strings.Join(calls, "\n"); strings.Contains(all, " rm") || strings.Contains(all, "stop") {
		t.Fatalf("a listing changed something: %s", all)
	}
}

func TestProjectPartsRefusesAnInvalidName(t *testing.T) {
	d := &Deployer{Exec: &Executor{Runner: &fakeRunner{}}}
	if _, err := d.ProjectParts(context.Background(), "Shop x", "/srv", &fakeLog{}); err == nil {
		t.Fatal("an invalid project name was accepted")
	}
}

func TestRemoveCallsNameExactlyWhatTheyGet(t *testing.T) {
	var calls []string
	d := &Deployer{Exec: &Executor{Runner: listRunner(nil, &calls)}}
	ctx, log := context.Background(), &fakeLog{}
	for _, err := range []error{d.RemoveContainers(ctx, []string{"id1", "id2"}, log), d.RemoveVolumes(ctx, []string{"shop_db"}, log),
		d.RemoveNetworks(ctx, []string{"shop_default"}, log), d.RemoveContainers(ctx, nil, log), d.RemoveVolumes(ctx, nil, log)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"stop id1 id2", "rm -f -v id1 id2", "volume rm shop_db", "network rm shop_default"}
	if !slices.Equal(calls, want) {
		t.Fatalf("calls = %q, want %q", calls, want)
	}
	if err := d.RemoveVolumes(ctx, []string{"-f"}, log); err == nil || len(calls) != len(want) {
		t.Fatalf("a flag passed as a volume: %v, %q", err, calls)
	}
}

func TestExternalNamesComeFromTheRenderedConfiguration(t *testing.T) {
	st, _ := joinedStack(t)
	d := &Deployer{Exec: &Executor{Runner: funcRunner(func(c Command) (Result, error) {
		_, _ = io.WriteString(c.Stdout, `{"services":{"web":{"environment":{"TOKEN":"invented"}}},
			"volumes":{"db":{"name":"demo_db"},"media":{"name":"media","external":true}},
			"networks":{"default":{"name":"demo_default"},"proxy":{"name":"proxy","external":true}}}`)
		return Result{}, nil
	})}}
	vols, nets, err := d.ExternalNames(context.Background(), st, &fakeLog{})
	if err != nil || !slices.Equal(vols, []string{"media"}) || !slices.Equal(nets, []string{"proxy"}) {
		t.Fatalf("external = %v, %v, %v", vols, nets, err)
	}
	if _, _, err := d.ExternalNames(context.Background(), stacks.Stack{Name: "demo", Dir: st.Dir}, &fakeLog{}); err == nil {
		t.Fatal("a stack without compose files was rendered")
	}
}
