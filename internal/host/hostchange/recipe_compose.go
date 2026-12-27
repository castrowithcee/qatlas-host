package hostchange

import (
	"context"
	"encoding/json"
)

// recipeJournalState is the journal state of a recipe action.
type recipeJournalState struct {
	Parts []recipePartState `json:"parts"`
}

type recipePartState struct {
	Kind  string          `json:"kind"`
	State json.RawMessage `json:"state,omitempty"`
}

// composed is a recipe action under construction: its parts and the state each one captured.
type composed struct {
	parts  []recipePart
	states []recipePartState
}

// composePlan joins the parts in order. guard runs first, in the capture, and refuses a state of the host the
// action does not apply to.
func composePlan(sentence string, guard func(context.Context) error, parts []recipePart) Plan {
	c := &composed{parts: parts, states: make([]recipePartState, len(parts))}
	plan := Plan{Sentence: sentence, PartialSteps: true}
	for i, p := range parts {
		c.states[i].Kind = p.kind
		plan.Commands = append(plan.Commands, p.plan.Commands...)
		plan.Live = plan.Live || p.plan.Live
		plan.Redact = append(plan.Redact, p.plan.Redact...)
		if plan.NotReversible == "" {
			plan.NotReversible = p.plan.NotReversible
		}
	}
	plan.Resolve = c.resolve
	plan.Capture = func(ctx context.Context) (json.RawMessage, error) {
		if guard != nil {
			if err := guard(ctx); err != nil {
				return nil, err
			}
		}
		return c.each(ctx, func(p Plan) func(context.Context) (json.RawMessage, error) { return p.Capture })
	}
	plan.Seal = func(ctx context.Context) (json.RawMessage, error) {
		return c.each(ctx, func(p Plan) func(context.Context) (json.RawMessage, error) { return p.Seal })
	}
	plan.Check = func(ctx context.Context) error {
		for _, p := range parts {
			if p.plan.Check != nil {
				if err := p.plan.Check(ctx); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return plan
}

// resolve joins the commands of the parts, each part's own where it resolves them after the capture.
func (c *composed) resolve(ctx context.Context) ([]Command, error) {
	var cmds []Command
	for _, p := range c.parts {
		if p.plan.Resolve == nil {
			cmds = append(cmds, p.plan.Commands...)
			continue
		}
		r, err := p.plan.Resolve(ctx)
		if err != nil {
			return nil, err
		}
		cmds = append(cmds, r...)
	}
	return cmds, nil
}

// each runs one step (capture or seal) of every part that has it, keeps the returned state per part and returns
// the journal state of the whole action.
func (c *composed) each(ctx context.Context, step func(Plan) func(context.Context) (json.RawMessage, error)) (json.RawMessage, error) {
	for i, p := range c.parts {
		f := step(p.plan)
		if f == nil {
			continue
		}
		s, err := f(ctx)
		if err != nil {
			return nil, err
		}
		c.states[i].State = s
	}
	return json.Marshal(recipeJournalState{Parts: c.states})
}

// inverseParts builds the undo from the journal: the inverse of every part, last part first.
func (a recipeActions) inverseParts(prev json.RawMessage) (Plan, error) {
	var js recipeJournalState
	if err := decodeState(prev, &js); err != nil {
		return Plan{}, err
	}
	plan := Plan{PartialSteps: true}
	var checks []func(context.Context) error
	for i := len(js.Parts) - 1; i >= 0; i-- {
		p, err := a.inversePart(js.Parts[i])
		if err != nil {
			return Plan{}, err
		}
		plan.Commands = append(plan.Commands, p.Commands...)
		plan.Live = plan.Live || p.Live
		plan.Redact = append(plan.Redact, p.Redact...)
		if p.Check != nil {
			checks = append(checks, p.Check)
		}
	}
	plan.Sentence = "Take the recipe change back: restore the previous state of what it changed, in reverse order."
	noteUncommitted(&plan, js.Parts)
	plan.Check = func(ctx context.Context) error {
		for _, c := range checks {
			if err := c(ctx); err != nil {
				return err
			}
		}
		return nil
	}
	return plan, nil
}
