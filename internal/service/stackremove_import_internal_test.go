package service

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/compose"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// An import is taken back completely: a stack at the root of its own local source that never ran, with volumes that
// were made before it, a subfolder that looks like a stack and a configuration Compose refuses.
func TestRemoveTakesBackAnImportThatNeverRan(t *testing.T) {
	for _, rootless := range []bool{false, true} {
		takesBackAnImport(t, rootless)
	}
}

func takesBackAnImport(t *testing.T, rootless bool) {
	r := newRemoveRig(t, kindLocal, map[string]string{"compose.yaml": "name: shop\n" + shopCompose, ".env": "A=1\n", ".gitignore": "data/\nsecrets.env\n",
		"examples/compose.yaml": "services: {}\n", ".qatlas/qhost/shop.yaml": "version: 2\n"})
	src := r.eng.sources()[0]
	if err := src.eng.MarkStopped([]string{"shop"}, true); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(r.dir, "data", "rows"), "rows")
	put(t, filepath.Join(r.dir, "secrets.env"), "TOKEN=invented-value-1\n")
	put(t, r.state("restore/shop/db.sql"), "dump")
	r.docker.parts = compose.ProjectParts{Volumes: []compose.ProjectObject{{Name: "shop_db"}}}
	r.docker.fail["external"] = errors.New("the configuration is not valid")

	if p := r.getPlan(); len(p.Blocked) != 2 || !p.Root {
		t.Fatalf("plan = %+v", p)
	}
	r.rootless = rootless
	args := control.StackRemoveArgs{Stack: "shop", Confirm: "shop", Finish: true, Imported: true}
	plan, err := r.handlePlan(r.ctx, json.RawMessage(`{"stack":"shop","imported":true}`))
	if err != nil {
		t.Fatal(err)
	}
	p := plan.(control.StackRemovePlan)
	if len(p.Blocked) != 0 || len(p.Volumes) != 1 || !p.Dumps {
		t.Fatalf("plan of an import = %+v", p)
	}
	args.Fingerprint = p.Fingerprint
	raw, _ := json.Marshal(args)
	res, err := r.handleRemove(r.ctx, raw)
	if err != nil || !res.(*control.StackRemoveResult).Complete {
		t.Fatalf("remove = %+v, %v", res, err)
	}
	r.importGone()
	conf, rev, err := r.eng.load()
	if err == nil {
		err = r.eng.remove(src, conf, rev)
	}
	if err != nil {
		t.Fatal(err)
	}
	r.wantGone(r.state(filepath.Join(sourcesDir, sourceID(r.dir))))
	if r.eng.hasStack("shop") {
		t.Error("the name is still taken")
	}
}

// importGone checks that a removal left nothing but the repository of the source.
func (r *removeRig) importGone() {
	r.t.Helper()
	if len(r.docker.parts.Volumes) != 0 {
		r.t.Errorf("volumes are left: %+v", r.docker.parts)
	}
	left, _ := os.ReadDir(r.dir)
	for _, e := range left {
		if e.Name() != ".git" && e.Name() != ".qatlas" {
			r.t.Errorf("%s is left", e.Name())
		}
	}
	r.wantGone(r.state("restore/shop"), r.state("removals/shop.json"), filepath.Join(r.dir, ".qatlas/qhost/shop.yaml"))
}

// The import joins a service to the network with the proxy before the first run, which makes the network.
func TestRemoveTakesBackTheJoinOfAnImport(t *testing.T) {
	const compose = "services:\n  web:\n    image: registry.example.test/app:1.0.0\n"
	for name, folder := range map[string]string{"a source of its own": stacks.RootFolder, "a source that exists": "shop"} {
		for _, network := range []bool{false, true} {
			files := map[string]string{"compose.yaml": "name: shop\n" + compose}
			if folder == "shop" {
				files = map[string]string{"shop/compose.yaml": compose, "blog/compose.yaml": compose}
			}
			r := newRemoveRig(t, kindLocal, files)
			if err := r.eng.sources()[0].eng.MarkStopped([]string{"shop"}, true); err != nil {
				t.Fatal(err)
			}
			st, err := r.eng.LoadStack(r.ctx, "shop")
			if err != nil || st.Folder != folder {
				t.Fatalf("%s: %+v, %v", name, st, err)
			}
			if err := r.joins.Set(st, "web"); err != nil {
				t.Fatal(err)
			}
			r.docker.proxy = network
			plan, err := r.handlePlan(r.ctx, json.RawMessage(`{"stack":"shop","imported":true}`))
			if err != nil || plan.(control.StackRemovePlan).ProxyNetwork != "qhost-proxy-shop" {
				t.Fatalf("%s: plan = %+v, %v", name, plan, err)
			}
			raw, _ := json.Marshal(control.StackRemoveArgs{Stack: "shop", Confirm: "shop", Finish: true, Imported: true, Fingerprint: plan.(control.StackRemovePlan).Fingerprint})
			res, err := r.handleRemove(r.ctx, raw)
			if err != nil || !res.(*control.StackRemoveResult).Complete {
				t.Fatalf("%s: remove = %+v, %v", name, res, err)
			}
			r.wantGone(r.joins.Path(st))
			if r.docker.proxy {
				t.Errorf("%s: the network with the proxy is left", name)
			}
		}
	}
}

func TestRemoveIgnoresTheMarkOfAnImportOnceTheStackRan(t *testing.T) {
	r := newRemoveRig(t, kindLocal, map[string]string{"compose.yaml": "name: shop\n" + shopCompose, "examples/compose.yaml": "services: {}\n"})
	r.history("shop")
	r.restart()
	plan, err := r.handlePlan(r.ctx, json.RawMessage(`{"stack":"shop","imported":true}`))
	if err != nil || len(plan.(control.StackRemovePlan).Blocked) != 1 {
		t.Fatalf("plan = %+v, %v", plan, err)
	}
	r.rootless = true
	_, err = r.handlePlan(r.ctx, json.RawMessage(`{"stack":"shop","imported":true}`))
	r.wantCode(err, control.CodeInvalid, "rootless")
}
