package service

import (
	"fmt"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/notifier"
	"github.com/castrowithcee/qatlas-host/internal/resourcecheck"
)

// failureDetail is an open failure as the text of its finding: since when, what and where, and the cause in short.
func failureDetail(f engine.Failure) string {
	detail := "since " + f.Since.UTC().Format(time.RFC3339) + ": " + f.Kind
	if f.Container != "" {
		detail += " " + f.Container
	}
	d := f.Finding
	if f.Cause == notifier.CauseOOM {
		detail += "; killed for lack of memory"
	} else if n := resourcecheck.Note(f.Cause); n != "" {
		detail += "; " + n
	}
	switch {
	case d == nil:
	case f.Kind == engine.FailureUnhealthy && len(d.Probes) > 0:
		p := d.Probes[len(d.Probes)-1]
		detail += fmt.Sprintf("; healthcheck exit code %d", p.ExitCode)
		if p.Output != "" {
			detail += ": " + p.Output
		}
	case d.State != "running" || d.ExitCode != 0:
		detail += fmt.Sprintf("; exit code %d, %d restarts", d.ExitCode, d.Restarts)
	}
	return detail
}

// failureInfo is an open failure for the clients. The stored text is redacted and bounded already.
func failureInfo(f engine.Failure) *control.FailureInfo {
	out := &control.FailureInfo{Kind: printable(f.Kind), Container: printable(f.Container), Since: f.Since, Cause: printable(f.Cause)}
	if d := f.Finding; d != nil {
		out.Finding = &control.FailureFinding{State: printable(d.State), Health: printable(d.Health), ExitCode: d.ExitCode,
			OOMKilled: d.OOMKilled, Restarts: d.Restarts, Resources: d.Resources}
		for _, p := range d.Probes {
			out.Finding.Probes = append(out.Finding.Probes, control.FailureProbe{ExitCode: p.ExitCode, Output: maskControl(p.Output)})
		}
		for _, l := range d.Lines {
			out.Finding.Lines = append(out.Finding.Lines, maskControl(l))
		}
	}
	return out
}
