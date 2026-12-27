package hostchange

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/areas"
)

func TestAreaOnSwitchesTheAreaAndUndoPutsTheChoiceBack(t *testing.T) {
	for name, before := range map[string]string{"off": `{"schema":1,"areas":{"deploy":false}}` + "\n", "no file": ""} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			// areas.Write refuses a folder that others can write.
			if err := os.Chmod(dir, 0o750); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "areas.json")
			if before != "" {
				if err := os.WriteFile(path, []byte(before), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			switchOnAndUndo(t, path)
			got, err := os.ReadFile(path)
			if before == "" && !os.IsNotExist(err) || before != "" && string(got) != before {
				t.Fatalf("after the undo %q, %v", got, err)
			}
		})
	}
}

// switchOnAndUndo runs the action on the file at path, as the runner does, and takes it back.
func switchOnAndUndo(t *testing.T, path string) {
	t.Helper()
	ctx := context.Background()
	r := NewRegistry()
	if err := RegisterAreaActions(r, AreaHost{File: path}); err != nil {
		t.Fatal(err)
	}
	plan, err := r.Describe(ActionAreaOn, []string{areas.Deploy}, nil)
	if err != nil {
		t.Fatal(err)
	}
	sameList(t, "commands", displays(plan.Commands), []string{qhostProgram + " area on deploy"})
	_, err = plan.Capture(ctx)
	if err == nil {
		// What the command does.
		err = areas.Write(path, areas.Deploy, true)
	}
	if err != nil {
		t.Fatal(err)
	}
	state, err := plan.Seal(ctx)
	if err == nil {
		err = plan.Check(ctx)
	}
	if err != nil {
		t.Fatal(err)
	}
	def, _ := r.Lookup(ActionAreaOn)
	back, err := def.Inverse(state)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range back.Commands {
		if err := runFileStep(c, fileOps{chown: func(int, int, int) error { return nil }}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAreaOnTakesDeployOnlyAndNamesTheSetup(t *testing.T) {
	r := NewRegistry()
	if err := RegisterAreaActions(r, AreaHost{File: "/invented/areas.json"}); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{nil, {areas.Control}, {"demo-unknown"}, {areas.Deploy, "--other"}} {
		if _, err := r.Describe(ActionAreaOn, args, nil); err == nil {
			t.Errorf("%q was planned", args)
		}
	}
	plan, err := r.Describe(ActionAreaOn, []string{areas.Deploy, OptionEnableDeploy}, nil)
	if err != nil {
		t.Fatal(err)
	}
	sameList(t, "commands", displays(plan.Commands),
		[]string{qhostProgram + " deploy-service setup --confirm --yes", qhostProgram + " area on deploy"})
}
