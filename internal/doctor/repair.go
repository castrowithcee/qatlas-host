package doctor

import (
	"context"
	"slices"

	kit "github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/doctor/syscheck"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
)

// repairable are the checks whose findings keep or gain a repair. Every repair needs root and runs only after the
// confirmation of 'qhost doctor --fix'; a check not listed here reports only.
var repairable = map[string]bool{
	"host-run-dir": true, "host-state-dir": true,
	"deploy-unit": true, "deploy-active": true, "deploy-rule": true, "deploy-channel": true,
	"deploy-config-dir": true, "deploy-state-dir": true, "deploy-remains": true, "deploy-stored": true,
	"transitions":     true,
	"binary-replaced": true, "binary-replaced-deploy": true,
}

func (e Env) runner() syscheck.Runner {
	if e.Run != nil {
		return e.Run
	}
	return syscheck.ExecRunner
}

// editFindings wraps a check so that edit may change its findings after each run, which gives them a repair.
func editFindings(c kit.Check, edit func(ctx context.Context, fs []kit.Finding)) kit.Check {
	run := c.Run
	c.Run = func(ctx context.Context) ([]kit.Finding, error) {
		fs, err := run(ctx)
		if err == nil {
			edit(ctx, fs)
		}
		return fs, err
	}
	return c
}

func problem(f kit.Finding) bool {
	return f.Severity == kit.SeverityError || f.Severity == kit.SeverityWarning
}

// restartAfter lets the repairs of the check restart the service once they have run.
func (e Env) restartAfter(c kit.Check, service string) kit.Check {
	return editFindings(c, func(_ context.Context, fs []kit.Finding) {
		for i, f := range fs {
			if f.Repair == nil {
				continue
			}
			r := *f.Repair
			r.Display = append(slices.Clone(r.Display), "systemctl restart "+service)
			inner := f.Repair.Run
			r.Run = func(ctx context.Context) error {
				if err := inner(ctx); err != nil {
					return err
				}
				return e.runner()(ctx, "systemctl", "restart", service)
			}
			fs[i].Repair = &r
		}
	})
}

// deployPlan gives the problems of a check of the deploy service the steps 'deploy-service setup' plans for the
// host as it is. When the plan has nothing to do, the repair the check had stays. The repair plans again when it
// runs, so a second finding of the same plan finds its steps done.
func (e Env) deployPlan(c kit.Check) kit.Check {
	return editFindings(c, func(ctx context.Context, fs []kit.Finding) {
		if !slices.ContainsFunc(fs, problem) {
			return
		}
		plan, err := e.deployHost().Plan(ctx)
		if err != nil || plan.Empty() {
			return
		}
		rep := &kit.Repair{
			Summary:   "Bring the deploy service to the setup of this release with the steps of 'qhost deploy-service setup'",
			Display:   plan.Commands(),
			NeedsRoot: true,
			Run: func(ctx context.Context) error {
				p, err := e.deployHost().Plan(ctx)
				if err != nil {
					return err
				}
				return p.Apply(ctx)
			},
		}
		for i, f := range fs {
			if problem(f) {
				fs[i].Repair = rep
			}
		}
	})
}

// transitionRepair makes the pending transition. A step only the start step of the deploy service runs is made by
// a restart of that service, which needs the service of the earlier release to be gone.
func (e Env) transitionRepair(t Transition) *kit.Repair {
	if t.StartOnly {
		return &kit.Repair{
			Summary:   "Restart the deploy service, whose start step runs the transition " + t.Name,
			Display:   []string{"systemctl restart " + deploysetup.Service},
			NeedsRoot: true,
			Run:       func(ctx context.Context) error { return e.runner()(ctx, "systemctl", "restart", deploysetup.Service) },
		}
	}
	if e.ApplyTransition == nil {
		return nil
	}
	return &kit.Repair{
		Summary:   "Run the transition " + t.Name + " of this release, as the update does",
		Display:   []string{"qhost update migrate: transition " + t.Name},
		NeedsRoot: true,
		Run:       func(ctx context.Context) error { return e.ApplyTransition(ctx, t.Name) },
	}
}
