package deploysetup

import (
	"context"
	"os"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/programcheck"
	"github.com/castrowithcee/qatlas-host/internal/schedule"
	"github.com/castrowithcee/qatlas-host/internal/window"
	"github.com/castrowithcee/qatlas-host/packaging"
)

// ProgramCheckTimer is the timer of the comparison of the installed programs with their packages for the schedule s, and
// its OnCalendar value.
func ProgramCheckTimer(s schedule.Schedule) (content, calendar string, err error) {
	calendar, err = pkgmgr.OnCalendar(window.EveryDay.Names(), s.ProgramCheck(), s.Zone)
	return programcheck.Timer(calendar), calendar, err
}

// WantedProgramCheckTimer is the timer for the schedule of this host. While the schedule cannot be read, which only root and
// the group qhost may, the timer that is there stays.
func (h Host) WantedProgramCheckTimer() ([]byte, error) {
	s, _, err := schedule.Read(schedule.Paths{File: h.path(schedule.FilePath), Window: h.path(window.HostFilePath), State: h.path(stateDir)})
	if err != nil {
		if data, readErr := os.ReadFile(h.path(programcheck.TimerPath)); readErr == nil {
			return data, nil
		}
		s = schedule.Default()
	}
	content, _, err := ProgramCheckTimer(s)
	return []byte(content), err
}

// PlanProgramCheck returns the steps that bring the units of the comparison of the installed programs to this program, see
// planUnits. The turn in the line of heavy tasks is one of them, because the service does not start without it.
func (h Host) PlanProgramCheck(ctx context.Context) (Plan, error) {
	timer, err := h.WantedProgramCheckTimer()
	if err != nil {
		return Plan{}, err
	}
	return h.planUnits(ctx, "Set up the daily comparison of the installed programs with their packages: a timer that starts one "+
		"locked-down process as root without network, which only reads and tells the host service which programs differ.",
		unitFile{HeavyTurnUnitPath(), packaging.HeavyTurnUnit}, unitFile{programcheck.ServicePath, packaging.ProgramCheckUnit},
		unitFile{programcheck.TimerPath, timer}), nil
}

// RefreshProgramCheck carries out PlanProgramCheck, as RefreshHelper does for the root helper.
func (h Host) RefreshProgramCheck(ctx context.Context) error {
	plan, err := h.PlanProgramCheck(ctx)
	if err != nil {
		return err
	}
	return plan.Apply(ctx)
}
