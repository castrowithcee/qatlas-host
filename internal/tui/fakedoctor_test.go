package tui

import (
	"context"

	"github.com/castrowithcee/qatlas-kit/output"
)

// fakeDoctor is a doctor with nothing to report, for the diagnostic package of the fake backend.
func fakeDoctor(context.Context) (output.Result, error) { return output.Object{}, nil }
