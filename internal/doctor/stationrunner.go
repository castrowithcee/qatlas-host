package doctor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"strings"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/stationperms"
	"github.com/castrowithcee/qatlas-host/internal/stationrecords"
	"github.com/castrowithcee/qatlas-host/internal/stationrun"
)

const areaStationRunner = "station runner"

// registerStationRunner checks the units of the station runners as registerHelper does those of the root helper, and
// that its files can be read. A file in doubt permits nothing, so it never makes the host less safe; the control
// stations then only propose.
func registerStationRunner(reg *kit.Registry, env Env) error {
	var want []unitContent
	for _, r := range deploysetup.StationRunners() {
		want = append(want, unitContent{r.SocketPath, r.SocketUnit}, unitContent{r.TemplatePath, r.TemplateUnit})
	}
	units := kit.Check{ID: "station-runner-unit", Title: "units of the station runner", Area: areaStationRunner,
		Run: env.socketUnits("station-runner-unit.content", "the unit is missing, so every order of a control station that needs it needs an approval", want...)}
	return register(reg, withPlan(units, "Bring the units of the station runner to this release",
		func(ctx context.Context) (deploysetup.Plan, error) { return env.deployHost().PlanStationRunner(ctx) }),
		kit.Check{ID: "station-permissions", Title: "what the control stations may run without an approval", Area: areaStationRunner,
			NeedsRoot: true, Run: env.stationPermissions},
		kit.Check{ID: "station-couplings", Title: "which grants belong to the present control stations", Area: areaStationRunner,
			NeedsRoot: true, Run: env.stationCouplings},
		kit.Check{ID: "station-orders", Title: "used orders of the control stations", Area: areaStationRunner,
			NeedsRoot: true, Run: env.stationOrders})
}

func (e Env) rootID() (uint32, error) {
	if e.LookupUser == nil {
		return 0, nil
	}
	return e.LookupUser("root")
}

func (e Env) stationCouplings(context.Context) ([]kit.Finding, error) {
	owner, err := e.rootID()
	if err != nil {
		return nil, err
	}
	if _, err := stationperms.Coupling(filepath.Join(e.Root, stationperms.CouplingsPath), owner, ""); err != nil {
		return []kit.Finding{{ID: "station-couplings.file", Severity: kit.SeverityError, Subject: stationperms.CouplingsPath,
			Cause: "no grant of a control station counts and none can be invited: " + e.strip(err),
			NextStep: "Set the file aside with 'sudo qhost doctor station-couplings.file', which keeps it, then grant again with 'qhost grant add'. If the " +
				"folder is the cause, give it to root and take the right to write from everybody else.",
			Repair: e.couplingsRepair(owner)}}, nil
	}
	return nil, nil
}

// couplingsRepair sets the file aside and starts a new one: without any, a grant that has no mark would count again.
func (e Env) couplingsRepair(owner uint32) *kit.Repair {
	rep := e.asideRepair(stationperms.CouplingsPath, "")
	if rep == nil {
		return nil
	}
	aside := rep.Run
	rep.Summary = "Move the file " + stationperms.CouplingsPath + " aside, which keeps it, and start a new one, so that every grant of a control station ends"
	rep.Run = func(ctx context.Context) error {
		if err := aside(ctx); err != nil {
			return err
		}
		return stationperms.RestartCouplings(filepath.Join(e.Root, stationperms.CouplingsPath), owner)
	}
	return rep
}

func (e Env) stationPermissions(context.Context) ([]kit.Finding, error) {
	owner, err := e.rootID()
	if err != nil {
		return nil, err
	}
	finding := func(id, subject string, err error) kit.Finding {
		return kit.Finding{ID: "station-permissions." + id, Severity: kit.SeverityError, Subject: subject,
			Cause: "no control station may run anything without an approval: " + e.strip(err)}
	}
	folder, err := stationperms.OpenFolder(filepath.Join(e.Root, path.Dir(stationperms.FilePath)), owner)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		f := finding("folder", path.Dir(stationperms.FilePath), err)
		f.NextStep = "Give the folder to root and take the right to write from everybody else, then run 'qhost doctor' again."
		return []kit.Finding{f}, nil
	}
	_ = folder.Close()
	if _, err := stationperms.Read(filepath.Join(e.Root, stationperms.FilePath), owner); err != nil {
		f := finding("file", stationperms.FilePath, err)
		f.NextStep = "Set the file aside with 'sudo qhost doctor station-permissions.file', which keeps it, then permit again with 'qhost control permission add'."
		f.Repair = e.asideRepair(stationperms.FilePath, "")
		return []kit.Finding{f}, nil
	}
	return nil, nil
}

func (e Env) stationOrders(context.Context) ([]kit.Finding, error) {
	err := stationrecords.CheckMark(filepath.Join(e.Root, stationrun.DefaultDir))
	if err == nil {
		return nil, nil
	}
	return []kit.Finding{{ID: "station-orders.removed-until", Severity: kit.SeverityError, Subject: stationrun.DefaultDir,
		Cause: "every order of a control station needs an approval, because the time up to which used orders were removed cannot be read: " + e.strip(err),
		NextStep: "Use the qhost version that wrote the file. If it is damaged, make sure that the clock of this host is right, then move " +
			"the file away by hand."}}, nil
}

func (e Env) strip(err error) string {
	if e.Root == "" {
		return err.Error()
	}
	return strings.ReplaceAll(fmt.Sprint(err), e.Root, "")
}
