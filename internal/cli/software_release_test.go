package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-host/internal/host/toolrelease"
	"github.com/castrowithcee/qatlas-host/internal/host/toolrelease/toolreleasetest"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

func TestSoftwareShowsTheVersionOfARelease(t *testing.T) {
	useHostFixture(t, 0)
	toolreleasetest.New(t) // has the look into the home run in this process
	home := t.TempDir()
	st := recipe.NewState().With(recipes.ArgusRecipeName, &recipe.Entry{Origin: recipe.OriginInstalled, Version: "v0.4.0", Settings: map[string]string{"user": "ada"}})
	useSoftwareEnv(t, nil, st)
	host := softwareEnv.pkg().FS.(fstest.MapFS)
	host["etc/passwd"] = &fstest.MapFile{Data: []byte("ada:x:1001:1001::" + home + ":/bin/sh\n")}
	host["etc/group"] = &fstest.MapFile{Data: []byte("ada:x:1001:\n")}
	if _, out, _ := run(t, "software", "show", "argus", "--output", "json"); !strings.Contains(out, `"stale":true`) && !strings.Contains(out, `"stale": true`) {
		t.Errorf("without the program: %s", out)
	}
	bin := filepath.Join(home, ".local/bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "qargus"), []byte("#!/bin/sh\necho qargus v0.5.0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, out, errOut := run(t, "software", "show", "argus", "--output", "json"); !strings.Contains(out, "qargus v0.5.0") || !strings.Contains(out, "user (text): ada") {
		t.Errorf("%s %s", out, errOut)
	}
}

func TestSoftwareAsUserWorksWithoutBeingAnAdministrator(t *testing.T) {
	home := t.TempDir()
	req, err := json.Marshal(toolrelease.Request{Job: "look", Home: home, Prefix: filepath.Join(home, ".local"), Program: "demotool", Entries: []string{"bin/demotool"}})
	if err != nil {
		t.Fatal(err)
	}
	useStdin(t, strings.NewReader(string(req)+"\n"))
	code, out, errOut := run(t, "software", "as-user")
	var rep toolrelease.Report
	if code != 0 || json.Unmarshal([]byte(out), &rep) != nil || len(rep.Missing) != 5 {
		t.Fatalf("%d %s %s", code, out, errOut)
	}
	useStdin(t, strings.NewReader("{}\n"))
	if code, _, _ := run(t, "software", "as-user"); code == 0 {
		t.Fatal("a request without a place was accepted")
	}
}
