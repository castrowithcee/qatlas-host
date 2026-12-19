package backuprun

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
	"github.com/castrowithcee/qatlas-host/internal/host/ownermap"
	"github.com/castrowithcee/qatlas-host/internal/idmap"
)

func demoEngines() Engines {
	ids := ownermap.Namespace{UID: idmap.Map{{Inside: 0, Outside: 1000, Count: 1}, {Inside: 1, Outside: 100000, Count: 65536}}, GID: idmap.Map{{Inside: 0, Outside: 1001, Count: 1}}}
	return Engines{Format: EnginesFormat, Engines: []Engine{{User: "alice", Namespace: ids, Volumes: "/home/alice/v", Stacks: []EngineStack{{Name: "shop", Dir: "/srv/shop"}}}}}
}

func TestTheRecordOfTheEnginesComesBackAsItWasWritten(t *testing.T) {
	file := filepath.Join(t.TempDir(), "engines.json")
	if r, err := ReadEngines(file); err != nil || len(r.Engines) != 0 {
		t.Errorf("no file: %+v, %v", r, err)
	}
	for range 2 {
		if err := WriteEngines(file, demoEngines()); err != nil {
			t.Fatal(err)
		}
	}
	if info, err := os.Stat(file); err != nil || info.Mode() != 0o600 {
		t.Errorf("mode %v, %v", info.Mode(), err)
	}
	if got, err := ReadEngines(file); err != nil || !reflect.DeepEqual(got, demoEngines()) {
		t.Errorf("%+v, %v", got, err)
	}
	if err := WriteEngines(filepath.Join(t.TempDir(), "gone", "engines.json"), demoEngines()); !os.IsNotExist(err) {
		t.Errorf("a missing folder: %v", err)
	}
}

func TestARecordNoEngineCanHaveIsRefused(t *testing.T) {
	for _, doc := range formatnumtest.Cases("format", EnginesFormat, `"engines":[]`) {
		_, err := ParseEngines([]byte(doc))
		formatnumtest.Refused(t, err, EnginesPath)
	}
	good := `{"format":1,"engines":[{"user":"alice","uid_map":[{"inside":0,"outside":1000,"count":1}],"gid_map":[{"inside":0,"outside":1000,"count":1}],"volumes":"/v","stacks":[{"name":"shop","dir":"/srv/shop"}]}]}`
	if _, err := ParseEngines([]byte(good)); err != nil {
		t.Fatal(err)
	}
	for old, bad := range map[string]string{`"alice"`: `"../alice"`, `"outside":1000`: `"outside":0`, `"count":1`: `"count":0`, `"/v"`: `"v"`, `"/srv/shop"`: `"/srv/../etc"`, `"shop"`: `""`, `[{"name"`: `{"name"`} {
		if _, err := ParseEngines([]byte(strings.ReplaceAll(good, old, bad))); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
}
