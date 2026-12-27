package doctor

import (
	"context"
	"path/filepath"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/host/breakin"
)

const areaReaction = "reaction to a break-in"

// registerBreakInReaction checks the units of the reaction to a suspicion of a break-in as registerHelper does those of the
// root helper, and that its setting can be read: one in doubt counts as off.
func registerBreakInReaction(reg *kit.Registry, env Env) error {
	r := deploysetup.BreakInReaction()
	units := kit.Check{ID: "reaction-unit", Title: "units of the reaction to a suspicion of a break-in", Area: areaReaction,
		Run: env.socketUnits("reaction-unit.content", "the unit is missing, so a suspicion of a break-in is only reported, also with the automatic reaction on",
			unitContent{r.SocketPath, r.SocketUnit}, unitContent{r.TemplatePath, r.TemplateUnit})}
	return register(reg, withPlan(units, "Bring the units of the reaction to a suspicion of a break-in to this release",
		func(ctx context.Context) (deploysetup.Plan, error) { return env.deployHost().PlanBreakInReaction(ctx) }),
		kit.Check{ID: "reaction-setting", Title: "setting of the automatic reaction to a suspicion of a break-in", Area: areaReaction,
			NeedsRoot: true, Run: env.reactionSetting})
}

func (e Env) reactionSetting(context.Context) ([]kit.Finding, error) {
	owner, err := e.rootID()
	if err != nil {
		return nil, err
	}
	if _, err := breakin.ReadSetting(filepath.Join(e.Root, breakin.SettingFile), owner); err != nil {
		return []kit.Finding{{ID: "reaction-setting.file", Severity: kit.SeverityError, Subject: breakin.SettingFile,
			Cause: "the automatic reaction to a suspicion of a break-in counts as off: " + e.strip(err),
			NextStep: "Use the qhost version that wrote the file. If it is damaged, move it away by hand and switch the reaction on again with " +
				"'sudo qhost host security reaction on'."}}, nil
	}
	return nil, nil
}
