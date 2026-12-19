package doctor

import (
	"context"
	"io/fs"
	"path"

	kit "github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/doctor/syscheck"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
)

const areaEvents = "drop folders for events"

// foldersRepair gives a check of folders that every setup plans for all deploy services its repair: the setup of the
// system service or, on a host with only rootless instances, that of the first of them.
func (e Env) foldersRepair(instances []deploysetup.Instance) func(kit.Check) kit.Check {
	planFn, summary := e.deployHost().Plan, "Bring the deploy service to the setup of this release with the steps of 'qhost deploy-service setup'"
	if !e.deploySetUp() {
		user := instances[0].User()
		summary = "Bring the deploy instance of " + user + " to the setup of this release with the steps of 'qhost deploy-service setup --rootless " + user + "'"
		planFn = func(ctx context.Context) (deploysetup.Plan, error) { return e.deployHost().PlanInstance(ctx, user) }
	}
	return func(c kit.Check) kit.Check { return withPlan(c, summary, planFn) }
}

// registerEvents checks the drop folders of the deploy instances where a deploy service or an instance is set up;
// without either there is nothing to check.
func registerEvents(reg *kit.Registry, env Env) error {
	instances, err := deploysetup.Instances(env.Root)
	if err != nil || (len(instances) == 0 && !env.deploySetUp()) {
		return err
	}
	plan := env.foldersRepair(instances)
	area := func(id, title string) kit.Check { return kit.Check{ID: id, Title: title, Area: areaEvents} }
	rule, dirs, err := env.deployHost().EventsFolders()
	if err != nil {
		c := area("events-rule", "tmpfiles rule of the drop folders")
		c.Run = func(context.Context) ([]kit.Finding, error) { return nil, err }
		return register(reg, c)
	}
	// The root folder is entered by everybody; the others belong to root (system) or the user, and to the group of
	// the host service, which removes through it.
	var specs []syscheck.PathSpec
	slugs := slugger{}
	for i, d := range dirs {
		spec := syscheck.PathSpec{ID: slugs.of(d), Path: d, Dir: true, Owner: "root", Group: control.ServiceGroup, Mode: fs.ModeDir | fs.ModeSetgid | 0o770}
		switch {
		case i == 0:
			spec.Mode = fs.ModeDir | 0o751
		case d != deploysetup.SystemEventsDir():
			spec.Owner = path.Base(d)
		}
		specs = append(specs, spec)
	}
	return register(reg,
		plan(syscheck.NewTmpfiles(area("events-rule", "tmpfiles rule of the drop folders"),
			syscheck.TmpfilesSpec{Path: deploysetup.EventsTmpfilesConf, Want: rule, Root: env.Root, Runner: env.Run})),
		plan(syscheck.NewPaths(area("events-folders", "drop folders for events"), env.paths(specs...))),
	)
}
