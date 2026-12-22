package engine

import (
	"context"
	"errors"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// ErrOrderEnded is an action of an order that did not stand any more when its turn came; nothing of it began.
var ErrOrderEnded = errors.New("the order does not stand any more")

type orderKey struct{}

type order struct {
	by     string
	stands func() bool
}

// OrderedBy returns ctx for something that by ordered; the run logs of an update name it. stands is asked before each update
// step and before anything WithStack runs, also after a wait, and nothing begins once it answers false.
func OrderedBy(ctx context.Context, by string, stands func() bool) context.Context {
	return context.WithValue(ctx, orderKey{}, order{by, stands})
}

// OrderStands reports whether what runs with ctx may still begin; true without an order.
func OrderStands(ctx context.Context) bool {
	o, ok := ctx.Value(orderKey{}).(order)
	return !ok || o.stands()
}

// ordered is fn, which WithStack runs with the slot of the stack, for what may be an order.
func ordered(fn func(context.Context, stacks.Stack, string) error) func(context.Context, stacks.Stack, string) error {
	return func(ctx context.Context, st stacks.Stack, deployed string) error {
		if !OrderStands(ctx) {
			return ErrOrderEnded
		}
		return fn(ctx, st, deployed)
	}
}
