package service

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stackcheck"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// checkStack adds the stack check of the project to the preview, with the data the preview has loaded: the
// plan of the commit is the git view, and the source says whether the commit is pushed. Findings inform; they
// never block. text redacts what a rule's text may quote.
func (m *mover) checkStack(ctx context.Context, st stacks.Stack, v verdict, text func(string) string) error {
	m.warnFixedTags(st)
	remote := m.src.conf.Kind == control.SourceKindRemote
	reports, err := stackcheck.Check(ctx, []stacks.Stack{st}, v.view, remote, m.s.repo.checkOptions(ctx)...)
	if err != nil {
		return gitFailure(err)
	}
	rep := reports[0]
	out := &control.SourceStack{
		Name: printable(rep.Stack), Folder: printable(st.Folder),
		Functions: make([]control.StackFunction, 0, len(rep.Functions)), Findings: make([]control.CheckFinding, 0, len(rep.Findings)),
	}
	for _, f := range rep.Functions {
		out.Functions = append(out.Functions, control.StackFunction{
			Function: f.Name, Works: f.Works, Mode: f.Mode, Reason: text(f.Reason), Action: text(f.Action), Source: f.Source,
		})
	}
	for _, f := range rep.Findings {
		out.Findings = append(out.Findings, control.CheckFinding{
			Stack: printable(f.Stack), Rule: f.Rule, Severity: f.Severity, Cause: text(f.Cause), Fix: text(f.Fix),
		})
	}
	m.res.Stack = out
	return nil
}

// warnFixedTags names the images that stay deploy only. The stack counts as deploy only when no image has a
// version variable; otherwise qhost updates the others.
func (m *mover) warnFixedTags(st stacks.Stack) {
	var fixed []string
	for _, f := range st.Findings {
		if f.Kind == stacks.FindingFixedTag {
			fixed = append(fixed, printable(f.Service+": "+f.Image))
		}
	}
	if len(fixed) == 0 {
		return
	}
	reason := "images with a fixed tag cannot be updated by qhost, so the stack counts as deploy only ('qhost stack check' shows the update line)"
	if len(st.Images) > 0 {
		reason = "images with a fixed tag cannot be updated by qhost and stay deploy only; the images with a version variable can be updated ('qhost stack check' shows the update line)"
	}
	m.warn(control.MoveFixedTags, reason,
		"Write the version as a variable in the compose file and set it in .env if updates are wanted.", fixed...)
}
