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
// trace. The error is control.ErrNotAllowed for a station that is no longer coupled, which the services tell at once.
func Stacks(ctx context.Context, sources []StackSource) (control.StationStacksResult, error) {
	ctx, ended := context.WithCancelCause(ctx)
	defer ended(nil)
	ctx, cancel := context.WithTimeout(ctx, StacksTimeout)
	defer cancel()
	answers := make(chan control.StationStacksResult, len(sources))
	for _, s := range sources {
		go func() { answers <- askStacks(ctx, s, ended) }()
	}
	out := control.StationStacksResult{Stacks: []control.StationStack{}}
	for range sources {
		out = out.Join(<-answers)
	}
	return out, refusedStation(ctx)
}

// refusedStation is control.ErrNotAllowed when a deploy service said that the station is not coupled.
func refusedStation(ctx context.Context) error {
	var refused *control.Error
	if errors.As(context.Cause(ctx), &refused) {
		return refused
	}
	return nil
}

// notCoupled ends the question when err is the refusal of a station that is not coupled. A private service is not trusted
// with it.
func notCoupled(s StackSource, err error, ended context.CancelCauseFunc) {
	var refused *control.Error
	if !s.Private && errors.As(err, &refused) && refused.Code == control.CodeNotAllowed {
		ended(control.ErrNotAllowed())
	}
}

func askStacks(ctx context.Context, s StackSource, ended context.CancelCauseFunc) control.StationStacksResult {
	res, err := s.Ask(ctx)
	notCoupled(s, err, ended)
	var refused *control.Error
	switch {
	case err == nil:
		return res.Checked(s.Engine)
	case s.Private, errors.As(err, &refused) && refused.Code == control.CodeStationsOff:
		return control.StationStacksResult{}
	}
	return control.StationStacksResult{Unanswered: true}
}
