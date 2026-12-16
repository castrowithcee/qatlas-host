package service

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
	"github.com/castrowithcee/qatlas-host/internal/stacksize"
)

// registerBackupSizeCommands registers the backup commands and the size commands of the same service.
func registerBackupSizeCommands(r *control.Registry, eng *sourceSet, cfg Config, redact func(string) string,
	register func(stacks.Stack), log *slog.Logger) error {
	if err := registerBackupCommands(r, eng, cfg.Backups, redact, register, log); err != nil {
		return err
	}
	return registerSizeCommands(r, eng, cfg.Sizes, log)
}

// background runs fn until ctx ends and returns the function that waits for it.
func background(ctx context.Context, fn func(context.Context)) (wait func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn(ctx)
	}()
	return func() { <-done }
}

// backgrounds runs each function like background and returns the function that waits for all of them.
func backgrounds(ctx context.Context, fns ...func(context.Context)) (wait func()) {
	waits := make([]func(), len(fns))
	for i, fn := range fns {
		waits[i] = background(ctx, fn)
	}
	return func() {
		for _, w := range waits {
			w()
		}
	}
}

// sizeCommands serves the two size commands of one service.
type sizeCommands struct {
	eng   *sourceSet
	sizes *stacksize.Service
	log   *slog.Logger
}

// registerSizeCommands registers stack.size.get and stack.size.measure. A service without sizes answers both
// with control.CodeNoSizes.
func registerSizeCommands(r *control.Registry, eng *sourceSet, sizes *stacksize.Service, log *slog.Logger) error {
	c := sizeCommands{eng: eng, sizes: sizes, log: log}
	if sizes != nil {
		sizes.Stacks = c.readableStacks
	}
	// Both are reads: they change no stack, container, volume or setting. Their only write is the stored last
	// measurement, a cache the service keeps for itself.
	commands := map[string]control.Command{
		control.StackSizeGetCommand:     inStack(reading(c.handleGet), stackField),
		control.StackSizeMeasureCommand: inStack(reading(c.handleMeasure), stackField),
	}
	for name, h := range commands {
		if err := r.Register(name, h); err != nil {
			return err
		}
	}
	return nil
}

// readableStacks lists the stacks of the quiet cycle: the owned stacks that can be read.
func (c sizeCommands) readableStacks() []stacks.Stack {
	owned, _, err := c.eng.ownedStacks()
	if err != nil {
		return nil
	}
	out := make([]stacks.Stack, 0, len(owned))
	for _, o := range owned {
		if o.st.Err == nil {
			out = append(out, o.st)
		}
	}
	return out
}

// args decodes and checks the arguments; the stack is required when need is set.
func (c sizeCommands) args(raw json.RawMessage, need bool) (control.StackSizeArgs, error) {
	var a control.StackSizeArgs
	if err := decodeArgs(raw, &a); err != nil {
		return a, err
	}
	if c.sizes == nil {
		return a, control.NewError(control.CodeNoSizes, "stack sizes are not available in this version")
	}
	if (need || a.Stack != "") && !backup.ValidStack(a.Stack) {
		return a, control.NewError(control.CodeInvalid, "the stack name is not valid")
	}
	return a, nil
}

func (c sizeCommands) handleGet(_ context.Context, raw json.RawMessage) (any, error) {
	a, err := c.args(raw, false)
	if err != nil {
		return nil, err
	}
	list, err := c.sizes.Get(a.Stack)
	if err != nil {
		c.log.Error("stack sizes cannot be read", "error", printable(err.Error()))
		return nil, control.NewError(control.CodeInternal, "the stored sizes cannot be read")
	}
	return control.StackSizeResult{Sizes: list}, nil
}

func (c sizeCommands) handleMeasure(ctx context.Context, raw json.RawMessage) (any, error) {
	a, err := c.args(raw, true)
	if err != nil {
		return nil, err
	}
	st, err := ownedStack(c.eng, a.Stack)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, control.StackSizeTimeout)
	defer cancel()
	m, err := c.sizes.Measure(ctx, st)
	if err != nil && m.Stack == "" {
		return nil, control.NewError(control.CodeBusy, "another measurement is running; try again")
	}
	if err != nil {
		c.log.Error("stack size cannot be stored", "stack", a.Stack, "error", printable(err.Error()))
	}
	return control.StackSizeResult{Sizes: []control.StackSize{m}}, nil
}

// ownedStack returns the stack of that name from the working copies without locking it: a measurement reads
// the folders and the engine and changes neither.
func ownedStack(eng *sourceSet, name string) (stacks.Stack, error) {
	owned, _, err := eng.ownedStacks()
	if err != nil {
		return stacks.Stack{}, err
	}
	for _, o := range owned {
		if o.st.Name != name {
			continue
		}
		if o.st.Err != nil {
			return stacks.Stack{}, control.NewError(control.CodeUnreadable, wayUnreadable)
		}
		return o.st, nil
	}
	return stacks.Stack{}, control.NewError(control.CodeNoSuchStack, "no such stack")
}
