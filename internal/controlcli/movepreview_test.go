package controlcli

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestThePreviewNamesTheBlocksAndAHostThatCannotTakePart(t *testing.T) {
	res := control.ControlMovePreview{Source: control.ControlMoveHost{Host: "old.example"},
		Target: control.ControlMoveHost{Host: "new.example", Version: "v0.11.0", Reason: control.MoveHostTooOld, NeedsVersion: control.StationMovePreviewSince},
		Stacks: []control.ControlMoveStackView{{ControlMoveStack: control.ControlMoveStack{Stack: "web", SourceEngine: "system"},
			Data: &control.StationMoveStack{Name: "web", Blocks: []string{"run-active"}}}}}
	var b strings.Builder
	if err := output.Encode(&b, output.FormatJSON, movePreviewObject(output.FormatJSON, res)); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"old.example: ready", "needs qhost " + control.StationMovePreviewSince, "web (system): blocked (run-active)"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("%s lacks %q", b.String(), want)
		}
	}
}
