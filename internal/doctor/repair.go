package doctor

import (
	"context"
	"slices"
	"strings"

	kit "github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/doctor/syscheck"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
)

// repairable are the checks whose findings keep or gain a repair. Every repair needs root and runs only after the
// confirmation of 'qhost doctor'; a check not listed here reports only.
var repairable = map[string]bool{
	"host-run-dir": true, "host-state-dir": true,
	"deploy-unit": true, "deploy-active": true, "deploy-rule": true, "deploy-channel": true, "deploy-channel-files": true,
	"deploy-config-dir": true, "deploy-state-dir": true, "deploy-remains": true, "deploy-stored": true, "deploy-credentials": true,
	"transitions":     true,
	"host-journal":    true,
	"binary-replaced": true, "binary-replaced-deploy": true,
	"helper-unit": true, "program-check-unit": true, "file-check-unit": true, "station-runner-unit": true, "reaction-unit": true, "station-permissions": true, "station-couplings": true,
	"sudo-link": true,
	"hook-unit": true, "hook-active": true, "hook-rule": true, "hook-config-dir": true, "hook-folders": true,

	"hook-config": true,
	"events-rule": true, "events-folders": true, "stations-rule": true, "stations-folders": true,
	"selinux": true,
}

// instanceRepairable are the kinds of the checks of a rootless instance that offer a repair; the engine and the
// groups of the user have none, since nothing is repaired at Docker or at the groups of a user.
var instanceRepairable = map[string]bool{"unit": true, "active": true, "linger": true, "channel": true, "state": true, "stored": true, "credentials": true}

// folderRepairable are the kinds of the checks of the stack folders of an engine that offer a repair; the report
// of 'stack check' has none.
var folderRepairable = map[string]bool{"grant": true, "git": true, "data": true, "owners": true, "selinux": true}

// isRepairable reports whether the check keeps the repairs of its findings.
func isRepairable(id string) bool {
	if rest, ok := strings.CutPrefix(id, "instance-"); ok {
		return instanceRepairable[rest[strings.LastIndex(rest, "-")+1:]]
	}
	if rest, ok := strings.CutPrefix(id, "folders-"); ok {
		return folderRepairable[rest[strings.LastIndex(rest, "-")+1:]]
	}
	return repairable[id]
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
				// Before the repair, so that a run that holds the restart back leaves everything as it was.
				if err := e.waitNoRun(ctx, service); err != nil {
					return err
				}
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
	return withPlan(c, "Bring the deploy service to the setup of this release with the steps of 'qhost deploy-service setup'",
		e.deployHost().Plan)
}

// withPlan is deployPlan for any setup plan.
func withPlan(c kit.Check, summary string, planFn func(context.Context) (deploysetup.Plan, error)) kit.Check {
	return editFindings(c, func(ctx context.Context, fs []kit.Finding) {
		if !slices.ContainsFunc(fs, problem) {
			return
		}
		plan, err := planFn(ctx)
		if err != nil || plan.Empty() {
			return
		}
		rep := &kit.Repair{
			Summary:   summary,
			Display:   plan.Commands(),
			NeedsRoot: true,
			Run: func(ctx context.Context) error {
				p, err := planFn(ctx)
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
			Run:       func(ctx context.Context) error { return e.restart(ctx, deploysetup.Service) },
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
