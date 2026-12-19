package hostchange

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// rootlessExport is an export of the stack shop of the rootless engine of alice.
func rootlessExport(t *testing.T) (w *exportWorld, file string) {
	t.Helper()
	w = newExportWorld(t)
	w.engine = &RootlessEngine{User: "alice", Volumes: newVols, IDs: idsOf(t, newIDs, newIDs)}
	w.parts.Dumps = "/var/lib/qhost-deploy-alice/export/shop"
	w.parts.Volumes = []StackVolume{{Name: "shop_db", Mountpoint: newVols + "/shop_db/_data"}}
	return w, filepath.Join(w.out, "shop.tar.age")
}

func TestAnExportOfARootlessStackReachesItsEngineOnly(t *testing.T) {
	w, file := rootlessExport(t)
	res, err := w.apply("shop", file, StackExportKeepRunning, "engine=rootless:alice")
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%+v, %v", res, err)
	}
	if want := []string{"engine rootless:alice", "check", "engine rootless:alice", "prepare shop", "finish c0ffee"}; !slices.Equal(w.calls, want) {
		t.Errorf("calls = %v", w.calls)
	}
	if !strings.Contains(res.Entry.Sentence, "rootless engine rootless:alice") || !strings.Contains(res.Entry.NotReversible, "--engine rootless:alice") ||
		!strings.Contains(res.Entry.Commands[0], "keep-running shop "+file+" rootless:alice") {
		t.Errorf("entry = %+v", res.Entry)
	}
	w.clean(t, res)
}

func TestAnExportOfARootlessStackRefusesFoldersElsewhere(t *testing.T) {
	for name, change := range map[string]func(w *exportWorld){
		"a volume of the system engine": func(w *exportWorld) { w.parts.Volumes[0].Mountpoint = volumeData("shop_db") },
		"the dumps of another service":  func(w *exportWorld) { w.parts.Dumps = DeployExportDir + "/shop" },
	} {
		w, file := rootlessExport(t)
		change(w)
		w.abortErr = errors.New("no engine")
		res, err := w.apply("shop", file, "engine=rootless:alice")
		if err != nil || res.Entry.Result != ResultFailed || !strings.Contains(res.Entry.Error, "lie in") || !strings.Contains(res.Entry.Error, "stack start shop --engine rootless:alice") {
			t.Errorf("%s: %+v, %v", name, res, err)
		}
		w.empty(t)
	}
	w, file := rootlessExport(t)
	w.engine = nil
	if _, err := w.apply("shop", file, "engine=rootless:bob"); err == nil || slices.Contains(w.calls, "prepare shop") {
		t.Errorf("an engine that is not there: %v", err)
	}
	for _, args := range [][]string{{"engine=system"}, {"engine="}, {"engine=rootless:alice", "engine=rootless:bob"}, {StackExportKeepRunning, StackExportKeepRunning}} {
		if _, err := parseStackExport(append([]string{"shop", "/srv/x.tar.age"}, args...)); err == nil {
			t.Errorf("%q was taken", args)
		}
	}
}
