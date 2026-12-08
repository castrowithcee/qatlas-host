package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// The package actions refresh the package list and install updates. Their command lines come from the package
// manager backend of the host (internal/host/pkgmgr), so another package manager brings its own.
const (
	ActionPackagesRefresh         = "packages.refresh"
	ActionPackagesUpgrade         = "packages.upgrade"
	ActionPackagesUpgradeSecurity = "packages.upgrade-security"
)

const notReversiblePackages = "installed updates are not taken back: the previous versions are not kept"

// packageState is the journal state of a package action; nothing needs it for an undo.
type packageState struct {
	Backend  string   `json:"backend"`
	Packages []string `json:"packages,omitempty"`
}

// RegisterPackageActions adds the package actions, reading the host through env.
func RegisterPackageActions(r *Registry, env pkgmgr.Env) error {
	a := packageActions{env}
	for _, d := range []struct {
		id string
		op pkgmgr.Operation
	}{
		{ActionPackagesRefresh, pkgmgr.OpRefresh},
		{ActionPackagesUpgrade, pkgmgr.OpUpgradeAll},
		{ActionPackagesUpgradeSecurity, pkgmgr.OpUpgradeSecurity},
	} {
		if err := r.Register(Definition{ID: d.id, Plan: func(args []string, _ []byte) (Plan, error) { return a.plan(d.id, d.op, args) }}); err != nil {
			return err
		}
	}
	return nil
}

type packageActions struct{ env pkgmgr.Env }

func (a packageActions) plan(id string, op pkgmgr.Operation, args []string) (Plan, error) {
	if op == pkgmgr.OpUpgradeSecurity && len(args) == 0 {
		return Plan{}, Argf("%s needs the names of the packages to update, as the page of updates lists them", id)
	}
	if op != pkgmgr.OpUpgradeSecurity && len(args) > 0 {
		return Plan{}, Argf("%s takes no arguments", id)
	}
	// Detecting the backend reads /etc/os-release only; the command lines depend on it.
	backend, argv, err := pkgmgr.Commands(a.env, op, args)
	switch {
	case errors.Is(err, pkgmgr.ErrUnsupported):
		return Plan{}, Refusef("%v", err)
	case err != nil:
		return Plan{}, Argf("%v", err)
	}
	cmds := make([]Command, len(argv))
	for i, v := range argv {
		cmds[i] = Command{Argv: v}
	}
	wait := " If another update is running, it waits for it to finish, however long that takes."
	if lw := pkgmgr.LockWaitFor(backend); lw > 0 {
		wait = fmt.Sprintf(" If another update is running, it waits up to %d minutes for it to finish.", int(lw.Minutes()))
	}
	plan := Plan{Commands: cmds, Live: true, NotReversible: notReversiblePackages}
	switch op {
	case pkgmgr.OpRefresh:
		plan.Sentence = fmt.Sprintf("Refresh the list of available packages with %s. Nothing is installed.", backend) + wait
		plan.NotReversible = "refreshing the list changes no package: there is nothing to undo"
	case pkgmgr.OpUpgradeAll:
		plan.Sentence = fmt.Sprintf("Install all available updates with %s. Updates that %s keeps back stay as they are. Installed updates cannot be undone.", backend, backend) + wait
	default:
		plan.Sentence = fmt.Sprintf("Install the security updates of %d packages with %s. Installed updates cannot be undone.", len(args), backend) + wait
		plan.Capture = func(ctx context.Context) (json.RawMessage, error) { return a.captureSecurity(ctx, backend, args) }
	}
	return plan, nil
}

// captureSecurity refuses a package that is not a security update to install now, so that this action never
// installs or updates anything else.
func (a packageActions) captureSecurity(ctx context.Context, backend string, names []string) (json.RawMessage, error) {
	ov, err := pkgmgr.Read(ctx, a.env)
	if err != nil {
		return nil, fmt.Errorf("read the updates: %w", err)
	}
	ok := map[string]bool{}
	for _, u := range ov.Updates {
		ok[u.Package] = u.Security && !u.Held
	}
	for _, n := range names {
		if !ok[n] {
			return nil, Refusef("%s is not a security update that can be installed now", n)
		}
	}
	return json.Marshal(packageState{Backend: backend, Packages: names})
}
