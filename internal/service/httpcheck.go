package service

import (
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// rootlessEngine tells whether the engine id of Config.Engine names a rootless engine.
func rootlessEngine(id string) bool { return id != "" && id != control.EngineSystem }

// checkHTTPTarget judges the HTTP check of settings about to be saved against the compose files of the stack.
func checkHTTPTarget(rootless bool) func(stacks.Stack, *stacks.Rules) error {
	return func(st stacks.Stack, r *stacks.Rules) error {
		if h := r.Check.HTTP; h != nil {
			return stacks.CheckHTTPTarget(st, *h, rootless)
		}
		return nil
	}
}
