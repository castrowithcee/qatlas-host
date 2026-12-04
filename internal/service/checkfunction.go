package service

import (
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stackcheck"
)

// functionOf is the answer form of one function of a stack check; clean reduces each text taken from the
// working copy to what may reach a terminal.
func functionOf(f stackcheck.Function, clean func(string) string) control.StackFunction {
	out := control.StackFunction{
		Function: f.Name, Works: f.Works, Mode: f.Mode, Reason: clean(f.Reason), Action: clean(f.Action), Source: f.Source,
	}
	for _, n := range f.NotUpdated {
		out.NotUpdated = append(out.NotUpdated, control.NotUpdatedImage{
			Service: clean(n.Service), Image: clean(n.Image), Kind: n.Kind, Reason: clean(n.Reason), Fix: clean(n.Fix), Patch: clean(n.Patch), Newer: n.Newer,
		})
	}
	return out
}
