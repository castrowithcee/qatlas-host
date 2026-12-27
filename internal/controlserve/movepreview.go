package controlserve

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// MovePreview answers control.StationMovePreviewCommand from the deploy service of the engine its arguments name. An
// engine that is unknown or off is told by nothing but control.CodeNotFound. The answer of a service is checked.
func MovePreview(ctx context.Context, args any, sources []StackSource) (json.RawMessage, error) {
	a, ok := args.(control.StationMovePreviewArgs)
	if !ok || !control.ValidStationEngine(a.Engine) || a.Stack != "" && !control.ValidStationStackName(a.Stack) {
		return nil, control.NewError(control.CodeInvalid, "the engine or the stack is not valid")
	}
	var got control.StationMovePreview
	if err := callEngine(ctx, control.StationMovePreviewCommand, a.Engine, a, control.CodeNotFound, noSuchEngineText, sources, &got); err != nil {
		return nil, err
	}
	got, ok = got.Checked(a)
	if !ok {
		return nil, errors.New("the answer of the deploy service is not one to the question")
	}
	return json.Marshal(got)
}

// movePreviewRefusal is the answer for a refusal with code: a fixed text and nothing of the host.
func movePreviewRefusal(code string) control.Response {
	switch code {
	case control.CodeNoSuchStack:
		return failure(code, noSuchStackText)
	case control.CodeNotFound:
		return failure(code, noSuchEngineText)
	}
	return failure(control.CodeInternal, "the host did not answer the question")
}
