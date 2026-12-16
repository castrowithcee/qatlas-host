package service

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/compose"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// An import is taken back completely: a stack at the root of its own local source that never ran, with volumes that
// were made before it, a subfolder that looks like a stack and a configuration Compose refuses.
func TestRemoveTakesBackAnImportThatNeverRan(t *testing.T) {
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

func TestRemoveIgnoresTheMarkOfAnImportOnceTheStackRan(t *testing.T) {
	r := newRemoveRig(t, kindLocal, map[string]string{"compose.yaml": "name: shop\n" + shopCompose, "examples/compose.yaml": "services: {}\n"})
	r.history("shop")
	r.restart()
	plan, err := r.handlePlan(r.ctx, json.RawMessage(`{"stack":"shop","imported":true}`))
	if err != nil || len(plan.(control.StackRemovePlan).Blocked) != 1 {
		t.Fatalf("plan = %+v, %v", plan, err)
	}
}
