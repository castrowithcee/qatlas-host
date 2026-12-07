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
	c := kit.Check{ID: "helper-unit", Title: "units of the root helper", Area: areaHelper}
	c.Run = func(context.Context) ([]kit.Finding, error) {
		var out []kit.Finding
		for _, u := range []struct {
			path string
			want []byte
		}{{deploysetup.HelperSocketPath(), packaging.HelperSocketUnit}, {deploysetup.HelperTemplatePath(), packaging.HelperServiceUnit}} {
			got, err := os.ReadFile(filepath.Join(env.Root, u.path))
			cause := "the installed unit differs from the unit embedded in this release"
			switch {
			case errors.Is(err, fs.ErrNotExist):
				cause = "the unit is missing, so the host service cannot read logins and SSH keys"
			case err != nil:
				return nil, err
			case bytes.Equal(got, u.want):
				continue
			}
			out = append(out, kit.Finding{ID: "helper-unit.content", Severity: kit.SeverityError, Subject: u.path, Cause: cause,
				NextStep: "Run 'sudo qhost doctor --fix' or 'sudo qhost update migrate'."})
		}
		return out, nil
	}
	return register(reg, withPlan(c, "Bring the units of the root helper to this release",
		func(ctx context.Context) (deploysetup.Plan, error) { return env.deployHost().PlanHelper(ctx) }))
}
