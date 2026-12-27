package doctor

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/packaging"
)

const areaHelper = "root helper"

// registerHelper checks that the units of the root helper are installed as this release ships them. The repair is
// the plan of the update: write the units that differ, reload systemd and start the socket.
func registerHelper(reg *kit.Registry, env Env) error {
	c := kit.Check{ID: "helper-unit", Title: "units of the root helper", Area: areaHelper,
		Run: env.socketUnits("helper-unit.content", "the unit is missing, so the host service cannot read logins and SSH keys",
			unitContent{deploysetup.HelperSocketPath(), packaging.HelperSocketUnit},
			unitContent{deploysetup.HelperTemplatePath(), packaging.HelperServiceUnit})}
	return register(reg, withPlan(c, "Bring the units of the root helper to this release",
		func(ctx context.Context) (deploysetup.Plan, error) { return env.deployHost().PlanHelper(ctx) }))
}

type unitContent struct {
	path string
	want []byte
}

// socketUnits reports each unit that is missing, with the cause missing, or differs from this release.
func (e Env) socketUnits(id, missing string, units ...unitContent) func(context.Context) ([]kit.Finding, error) {
	return func(context.Context) ([]kit.Finding, error) {
		var out []kit.Finding
		for _, u := range units {
			got, err := os.ReadFile(filepath.Join(e.Root, u.path))
			cause := "the installed unit differs from the unit embedded in this release"
			switch {
			case errors.Is(err, fs.ErrNotExist):
				cause = missing
			case err != nil:
				return nil, err
			case bytes.Equal(got, u.want):
				continue
			}
			out = append(out, kit.Finding{ID: id, Severity: kit.SeverityError, Subject: u.path, Cause: cause,
				NextStep: "Run 'sudo qhost doctor " + id + "' or 'sudo qhost update migrate'."})
		}
		return out, nil
	}
}
