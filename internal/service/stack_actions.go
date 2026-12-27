package service

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"

	"github.com/castrowithcee/qatlas-host/internal/backup"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
)

// registerStackActionCommands registers stack.start, stack.stop and stack.restart. Only stacks of the working
// copy are accepted; anything else is answered as no such stack.
func registerStackActionCommands(r *control.Registry, eng *sourceSet, redact func(stack, text string) string, log *slog.Logger) error {
	handler := func(action string) control.Handler {
		return func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a control.StackActionArgs
			if err := decodeArgs(raw, &a); err != nil {
				return nil, err
			}
			if !backup.ValidStack(a.Stack) {
				return nil, control.NewError(control.CodeInvalid, "the stack name is not valid")
			}
			if a.Recreate && action != engine.ActionStart {
				return nil, control.NewError(control.CodeInvalid, "only a start creates containers anew")
			}
			ctx, cancel := context.WithTimeout(ctx, control.StackActionTimeout)
			defer cancel()
			act := func() error { return eng.StackAction(ctx, a.Stack, action) }
			if a.Recreate {
				act = func() error { return eng.StartRecreating(ctx, a.Stack) }
			}
			err := act()
			if err != nil {
				ans := stackActionAnswer(err, func(t string) string { return redact(a.Stack, t) })
				result := "failed"
				var ce *control.Error
				if errors.As(ans, &ce) {
					result = ce.Code
				}
				log.Info("stack action", "action", action, "target", a.Stack, "result", result)
				return nil, ans
			}
			log.Info("stack action", "action", action, "target", a.Stack, "result", "ok")
			return control.StackActionResult{Stack: printable(a.Stack), Action: action, Stopped: action == engine.ActionStop}, nil
		}
	}
	for command, action := range map[string]string{
		control.StackStartCommand: engine.ActionStart, control.StackStopCommand: engine.ActionStop,
		control.StackRestartCommand: engine.ActionRestart,
	} {
		if err := r.Register(command, inStack(changing(noticed(eng, action, handler(action))), stackField)); err != nil {
			return err
		}
	}
	return nil
}

// stackActionAnswer maps the refusals of the engine to their fixed answers and a failed Compose call to
// CodeStackAction with its redacted text.
func stackActionAnswer(err error, redact func(string) string) error {
	var ce *control.Error
	if ans := runsAnswer(err); errors.As(ans, &ce) {
		return ans
	}
	return control.NewError(control.CodeStackAction, printable(redact(err.Error())))
}
