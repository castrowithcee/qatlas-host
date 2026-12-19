package controlserve

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// StacksTimeout bounds the answer of one deploy service to the question for its stacks.
const StacksTimeout = 10 * time.Second

// StackSource is a deploy service that has a channel for the role of the station. Private tells that it belongs to a
// user who is no administrator of the host: a station learns of it only through its stacks, so it stays unmentioned
// when it does not answer.
type StackSource struct {
	Engine  string
	Private bool
	// Ask asks it for its stacks; a refusal is a *control.Error.
	Ask func(ctx context.Context) (control.StationStacksResult, error)
	// Call sends it a question about proposals for stacks and returns its answer; a refusal is a *control.Error.
	Call func(ctx context.Context, command string, args any) (json.RawMessage, error)
}

// Stacks asks every source at the same time and joins what they answer, of which only checked values pass. A source
// that does not answer in time marks the result as incomplete; one that does not answer control stations leaves no
// trace.
func Stacks(ctx context.Context, sources []StackSource) control.StationStacksResult {
	ctx, cancel := context.WithTimeout(ctx, StacksTimeout)
	defer cancel()
	answers := make(chan control.StationStacksResult, len(sources))
	for _, s := range sources {
		go func() { answers <- askStacks(ctx, s) }()
	}
	out := control.StationStacksResult{Stacks: []control.StationStack{}}
	for range sources {
		out = out.Join(<-answers)
	}
	return out
}

func askStacks(ctx context.Context, s StackSource) control.StationStacksResult {
	res, err := s.Ask(ctx)
	var refused *control.Error
	switch {
	case err == nil:
		return res.Checked(s.Engine)
	case s.Private, errors.As(err, &refused) && refused.Code == control.CodeStationsOff:
		return control.StationStacksResult{}
	}
	return control.StationStacksResult{Unanswered: true}
}
