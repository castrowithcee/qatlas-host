package service_test

import (
	"encoding/json"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestTheMovePreviewAnswersOnlyAStationOfTheRolePropose(t *testing.T) {
	r := startHandover(t)
	args := control.StationMovePreviewArgs{Engine: control.EngineSystem, Stack: handoverStack}
	_, err := r.ask(exampleStation, control.StationRoleRead, "office", control.StationMovePreviewCommand, args)
	wantCode(t, err, control.CodeNotAllowed)
	ask := func(args control.StationMovePreviewArgs) control.StationMovePreview {
		t.Helper()
		raw, err := r.ask(exampleStationPropose, control.StationRolePropose, "office", control.StationMovePreviewCommand, args)
		var got control.StationMovePreview
		if err != nil || json.Unmarshal(raw, &got) != nil {
			t.Fatalf("%+v: %s, %v", args, raw, err)
		}
		if _, ok := got.Checked(args); !ok {
			t.Fatalf("the answer does not pass its check: %s", raw)
		}
		return got
	}
	if got := ask(args); got.Stack.Name != handoverStack || got.Stack.Load != nil || got.Stack.Size != nil {
		t.Errorf("stack %+v", got.Stack)
	}
	ask(control.StationMovePreviewArgs{Engine: control.EngineSystem})
	args.Stack = "no-such"
	_, err = r.ask(exampleStationPropose, control.StationRolePropose, "office", control.StationMovePreviewCommand, args)
	wantCode(t, err, control.CodeNoSuchStack)
}
