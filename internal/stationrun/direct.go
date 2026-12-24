package stationrun

import (
	"context"
	"fmt"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
	"github.com/castrowithcee/qatlas-host/internal/stationrecords"
)

// check is what must be true of the target of an action for an order to run it, on top of the rules the plan of the
// action has. It returns the arguments the action runs with and how long no other order may do the same again.
type check func(ctx context.Context, r *Runner, args []string) (run []string, gap time.Duration, err error)

// direct holds the check of each action. An action that is missing here never runs.
var direct = map[string]check{
	hostchange.ActionServiceRestart:          directRestart,
	hostchange.ActionPackagesRefresh:         directPackages,
	hostchange.ActionPackagesUpgrade:         directPackages,
	hostchange.ActionPackagesUpgradeSecurity: directPackages,
	hostchange.ActionRecipeInstall:           directRecipe(false),
	hostchange.ActionRecipeConfigure:         directRecipe(true),
	hostchange.ActionProfileReceive:          directProfile,
}

// needsApproval is the refusal of an order that may be fine but was not shown to be, with the reason for the log.
func needsApproval(reason error) error {
	return fmt.Errorf("%w: %w", &Error{control.CodeOrderNeedsApproval}, reason)
}

// directPackages leaves the check of the arguments to the plan: an update takes no option, and the plan for security
// updates runs only with packages that have one.
func directPackages(_ context.Context, _ *Runner, args []string) ([]string, time.Duration, error) {
	return args, minGap, nil
}

func directRecipe(configure bool) check {
	return func(_ context.Context, _ *Runner, args []string) ([]string, time.Duration, error) {
		if err := recipes.CheckDirect(args, configure); err != nil {
			return nil, 0, needsApproval(err)
		}
		return args, minGap, nil
	}
}

// allSecurity reports whether an order asks for the security updates without a name, as a control station does, which
// does not know the packages of the host.
func allSecurity(action string, args []string) bool {
	return action == hostchange.ActionPackagesUpgradeSecurity && len(args) == 0
}

// securityUpdates are the packages with a security update that can be installed now. Reading them may take longer than
// an answer has, so it happens after the order is claimed.
func (r *Runner) securityUpdates(ctx context.Context) ([]string, error) {
	overview, err := pkgmgr.Read(ctx, r.Packages)
	if err != nil {
		return nil, err
	}
	if !overview.Supported {
		return nil, hostchange.Refusef("%v", pkgmgr.ErrUnsupported)
	}
	var names []string
	for _, u := range overview.Updates {
		if u.Security && !u.Held {
			names = append(names, u.Package)
		}
	}
	return names, nil
}

// restartNeeded reports whether the host needs a restart after an update. It is only told, never done.
func (r *Runner) restartNeeded(action string) bool {
	if action != hostchange.ActionPackagesUpgrade && action != hostchange.ActionPackagesUpgradeSecurity {
		return false
	}
	backend := pkgmgr.Detect(r.Packages)
	if backend == nil {
		return false
	}
	reboot, err := backend.Reboot(r.Packages)
	if err != nil {
		r.logf("whether the host needs a restart cannot be read: %v", err)
	}
	return err == nil && reboot.Required
}

// stateOf is what a control station gets to know about an order.
func stateOf(rec stationrecords.Record) State {
	s := rec.Answer()
	s.Ports = portsOf(rec.Action, rec.Args)
	return s
}

// portsOf returns the ports the software of an order needs open.
func portsOf(action string, args []string) []string {
	if action != hostchange.ActionRecipeInstall && action != hostchange.ActionRecipeConfigure || len(args) == 0 {
		return nil
	}
	ports, _ := recipes.Direct(args[0])
	return ports
}
