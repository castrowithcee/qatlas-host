package controlserve

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// noSuchEngineText refuses to begin a handover on an engine that is unknown, off or cannot be reached.
const noSuchEngineText = "this host has no such engine for a stack"

// Handovers answers a question of control.StationHandoverQuestion, with its arguments as decoded for the question, from the
// deploy service of the engine they name. As in StackProposals an engine that is unknown or off is told by nothing: the
// refusal, a *control.Error, is the one of a stack or a handover that does not exist. Every answer of a service is checked.
func Handovers(ctx context.Context, question string, args any, sources []StackSource) (json.RawMessage, error) {
	call, ok := args.(control.StationHandoverCall)
	if !ok || !call.Valid() {
		return nil, control.ErrHandover(control.CodeInvalid)
	}
	engine, id := call.Target()
	unknown := control.CodeNotFound
	if question == control.StationHandoverExportCommand {
		unknown = control.CodeNoSuchStack
	}
	if read, ok := args.(control.StationHandoverReadArgs); ok {
		var p control.StationHandoverPiece
		if err := callEngine(ctx, question, engine, args, unknown, "", sources, &p); err != nil {
			return nil, err
		}
		return checkedHandover(p.Checked(engine, read))
	}
	var h control.StationHandover
	if err := callEngine(ctx, question, engine, args, unknown, "", sources, &h); err != nil {
		return nil, err
	}
	return checkedHandover(h.Checked(engine, id))
}

func checkedHandover(v any, ok bool) (json.RawMessage, error) {
	if !ok {
		return nil, errors.New("the answer of the deploy service is not one to the question")
	}
	return json.Marshal(v)
}

// handoverRefusal is the answer for a refusal with code: the fixed text of the code and nothing of the host. A code that is
// none of a handover, which a rootless instance can send, is an internal one.
func handoverRefusal(question, code string) control.Response {
	if question == control.StationHandoverOpenCommand && code == control.CodeNotFound {
		return failure(code, noSuchEngineText)
	}
	if text, ok := control.StationHandoverText(code); ok {
		return failure(code, text)
	}
	return failure(control.CodeInternal, "the host did not answer the question")
}
