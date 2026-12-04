package doctor

import (
	"context"
	"io/fs"
	"path"

	kit "github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/doctor/syscheck"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/packaging"
)

const areaHook = "webhook receiver"

// registerHook checks the webhook receiver when it is set up, and says so as an info finding when it is not. The
// repairs are the steps 'hook-service setup' plans for the host as it is, with the address it has.
func registerHook(reg *kit.Registry, env Env) error {
	area := func(id, title string) kit.Check { return kit.Check{ID: id, Title: title, Area: areaHook} }
	if !deploysetup.HookInstalled(env.Root) {
		c := area("hook-setup", "webhook receiver")
		c.Run = func(context.Context) ([]kit.Finding, error) {
			return []kit.Finding{{Severity: kit.SeverityInfo, Subject: "webhook receiver",
				Cause:    "the webhook receiver is not set up, so it is not checked",
				NextStep: "Run 'sudo qhost hook-service setup' to set it up, if you want it."}}, nil
		}
		return register(reg, c)
	}
	plan := func(c kit.Check) kit.Check {
		return withPlan(c, "Bring the webhook receiver to the setup of this release with the steps of 'qhost hook-service setup'",
			func(ctx context.Context) (deploysetup.Plan, error) { return env.deployHost().PlanHook(ctx, "") })
	}
	return register(reg,
		plan(syscheck.NewUnit(area("hook-unit", "unit of the webhook receiver"), syscheck.UnitSpec{
			Service: deploysetup.HookService, Path: deploysetup.HookUnitPath(), Want: packaging.HookUnit, Root: env.Root,
			Validate: deploysetup.ValidateHookUnit, Runner: env.Run,
		})),
		plan(syscheck.NewState(area("hook-active", "state of the webhook receiver in systemd"), syscheck.StateSpec{
			Service: deploysetup.HookService, Query: env.Query, Runner: env.Run,
		})),
		plan(env.hookRule(area("hook-rule", "tmpfiles rule of the marker folders"))),
		plan(syscheck.NewPaths(area("hook-config-dir", "settings directory of the webhook receiver"), env.paths(syscheck.PathSpec{
			ID: "dir", Path: deploysetup.HookConfigDir, Dir: true, Owner: "root", Group: deploysetup.HookService, Mode: fs.ModeDir | 0o755,
		}))),
		env.hookConfig(area("hook-config", "configuration file of the webhook receiver")),
		plan(env.hookFolders(area("hook-folders", "marker folders of the webhook receiver"))),
	)
}

// hookRule compares the tmpfiles file with the rule the setup would write for the instances of the host. A rule
// that cannot be worked out, for lack of the account files, is the error of the check.
func (e Env) hookRule(base kit.Check) kit.Check {
	rule, _, err := e.deployHost().HookFolders()
	if err != nil {
		base.Run = func(context.Context) ([]kit.Finding, error) { return nil, err }
		return base
	}
	return syscheck.NewTmpfiles(base, syscheck.TmpfilesSpec{Path: deploysetup.HookTmpfilesConf, Want: rule, Root: e.Root, Runner: e.Run})
}

// hookFolders checks the folder of the receiver and the marker folder of each instance: the receiver owns them, the
// folders of the instances admit their group and nobody else.
func (e Env) hookFolders(base kit.Check) kit.Check {
	_, dirs, err := e.deployHost().HookFolders()
	if err != nil {
		base.Run = func(context.Context) ([]kit.Finding, error) { return nil, err }
		return base
	}
	slugs := slugger{}
	var specs []syscheck.PathSpec
	for i, d := range dirs {
		mode := fs.ModeDir | 0o770
		if i == 0 {
			mode = fs.ModeDir | 0o755 // the root folder, which everybody may enter
		}
		specs = append(specs, syscheck.PathSpec{ID: slugs.of(path.Base(d)), Path: d, Dir: true, Owner: deploysetup.HookService, Mode: mode})
	}
	return syscheck.NewPaths(base, e.paths(specs...))
}
