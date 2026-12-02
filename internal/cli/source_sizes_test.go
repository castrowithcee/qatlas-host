package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// demoSize is a measurement with a low backup space.
func demoSize(stack string) control.StackSize {
	free := int64(100)
	return control.StackSize{Stack: stack, Measured: time.Date(2026, 5, 4, 3, 2, 1, 0, time.UTC),
		Data:     &control.SizePart{Bytes: 300},
		Volumes:  []control.VolumeSize{{Key: "db", Volume: stack + "_db", SizePart: control.SizePart{Bytes: 1000, AtLeast: true}}},
		Images:   []control.ImageSize{{Image: "registry.example.test/demo/web:1", SizePart: control.SizePart{Bytes: 5000}}},
		Expected: control.ExpectedBackup{SizePart: control.SizePart{Bytes: 7000}, From: control.ExpectedFromBackup},
		Free:     &free, Low: true}
}

func TestSourceMoveShowsTheSizesOfTheMovedStack(t *testing.T) {
	f := startMove(t, func(f *moveFake) { f.sizes = []control.StackSize{demoSize("myapp")} })
	code, stdout, stderr := run(t, "source", "move", f.path, "--into", f.into, "--yes", "--output", "json")
	var got struct {
		Moved bool                `json:"moved"`
		Sizes []control.StackSize `json:"sizes"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); code != 0 || err != nil || !got.Moved || len(got.Sizes) != 1 ||
		got.Sizes[0].Stack != "myapp" || got.Sizes[0].Data.Bytes != 300 || !got.Sizes[0].Volumes[0].AtLeast || !got.Sizes[0].Low {
		t.Fatalf("json: %d %q %q %v", code, stdout, stderr, err)
	}
}

func TestSourceMoveTextShowsTheSizesAndTheWarning(t *testing.T) {
	f := startMove(t, func(f *moveFake) { f.sizes = []control.StackSize{demoSize("myapp")} })
	code, stdout, stderr := run(t, "source", "move", f.path, "--into", f.into, "--yes")
	for _, want := range []string{"SIZE.MYAPP", "data 300B", "volumes at least 1000B (1)", "images 4.9K", "free 100B", "SIZE_WARNING.MYAPP", "little space"} {
		if code != 0 || !strings.Contains(stdout, want) {
			t.Errorf("code %d, output lacks %q:\n%s\n%s", code, want, stdout, stderr)
		}
	}
}

func TestSourceMoveSucceedsWhenTheMeasurementFails(t *testing.T) {
	f := startMove(t, func(f *moveFake) {
		f.sizeErr = control.NewError(control.CodeNoSizes, "stack sizes are not available in this version")
	})
	code, stdout, stderr := run(t, "source", "move", f.path, "--into", f.into, "--yes")
	if code != 0 || !strings.Contains(stdout, "moved") || !strings.Contains(stderr, "warning: the sizes of stack myapp could not be measured") {
		t.Fatalf("%d %q %q", code, stdout, stderr)
	}
}

func addWithSizes(inspect control.SourceInspectResult, sizes func(raw json.RawMessage) any, dir string) fakeHandlers {
	h := addHandlers(inspect)
	h[control.StacksListCommand] = func(json.RawMessage) any {
		return control.StacksResult{Dir: dir, Stacks: []control.StackInfo{
			{Name: "demo", Folder: "demo", SourceDir: dir},
			{Name: "elsewhere", Folder: "elsewhere", SourceDir: dir + "-other"},
			{Name: "broken", Folder: "broken", SourceDir: dir, Error: "unreadable"},
		}}
	}
	h[control.StackSizeMeasureCommand] = sizes
	return h
}

func TestSourceAddShowsTheSizesOfTheStacksOfTheSource(t *testing.T) {
	d := useFolderHost(t)
	d.useRootless(t)
	tree := newPermTree(t)
	svc := startFakeService(t, addWithSizes(localInspect(true), func(json.RawMessage) any {
		return control.StackSizeResult{Sizes: []control.StackSize{demoSize("demo")}}
	}, tree.dir))
	useStdin(t, strings.NewReader(""))
	code, stdout, stderr := run(t, "source", "add", tree.dir, "--yes", "--output", "json")
	var got struct {
		ID    string              `json:"id"`
		Sizes []control.StackSize `json:"sizes"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); code != 0 || err != nil || got.ID != "src-1" || len(got.Sizes) != 1 || got.Sizes[0].Stack != "demo" {
		t.Fatalf("json: %d %q %q %v", code, stdout, stderr, err)
	}
	if n := svc.count(control.StackSizeMeasureCommand); n != 1 {
		t.Fatalf("measured %d stacks, want only the readable one of the source", n)
	}
}

func TestSourceAddSucceedsWhenTheMeasurementFails(t *testing.T) {
	d := useFolderHost(t)
	d.useRootless(t)
	tree := newPermTree(t)
	startFakeService(t, addWithSizes(localInspect(true), func(json.RawMessage) any {
		return control.NewError(control.CodeNoSizes, "stack sizes are not available in this version")
	}, tree.dir))
	useStdin(t, strings.NewReader(""))
	code, stdout, stderr := run(t, "source", "add", tree.dir, "--yes")
	if code != 0 || !strings.Contains(stdout, "src-1") || !strings.Contains(stderr, "warning: the sizes of stack demo could not be measured") {
		t.Fatalf("%d %q %q", code, stdout, stderr)
	}
}
