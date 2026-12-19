package doctor

import (
	"context"
	"io/fs"

	kit "github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/doctor/syscheck"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
)

const areaStationChannels = "stacks for control stations"

// registerStationChannels checks the channels through which the control stations ask the deploy services for their
// stacks, where a deploy service and an account of the control stations are set up.
func registerStationChannels(reg *kit.Registry, env Env) error {
	instances, err := deploysetup.Instances(env.Root)
	if err != nil || (len(instances) == 0 && !env.deploySetUp()) {
		return err
	}
	ruleCheck := kit.Check{ID: "stations-rule", Title: "tmpfiles rule of the channels for control stations", Area: areaStationChannels}
	rule, dirs, err := env.deployHost().StationFolders()
	if err != nil {
		ruleCheck.Run = func(context.Context) ([]kit.Finding, error) { return nil, err }
		return register(reg, ruleCheck)
	}
	if len(dirs) == 0 {
		return nil
	}
	var specs []syscheck.PathSpec
	slugs := slugger{}
	for _, d := range dirs {
		spec := syscheck.PathSpec{ID: slugs.of(d.Path), Path: d.Path, Dir: true, Owner: d.Owner, Group: d.Group, Mode: fs.ModeDir | 0o755}
		if d.Channel {
			spec.Mode = fs.ModeDir | fs.ModeSetgid | 0o750
		}
		specs = append(specs, spec)
	}
	plan := env.foldersRepair(instances)
	return register(reg,
		plan(syscheck.NewTmpfiles(ruleCheck, syscheck.TmpfilesSpec{Path: deploysetup.StationsTmpfilesConf, Want: rule, Root: env.Root, Runner: env.Run})),
		plan(syscheck.NewPaths(kit.Check{ID: "stations-folders", Title: "channels of the deploy services for control stations", Area: areaStationChannels}, env.paths(specs...))),
	)
}
