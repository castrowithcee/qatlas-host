package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/ownunits"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// A recipe action is a sequence of parts, each one a building block of the recipe: a file written, packages
// installed or removed, a service turned on or off. A part is a Plan of its own with its own capture, check and
// undo; composePlan joins them, and the journal state of the action holds one state per part, tagged with its
// kind, so the undo needs nothing but the journal.
const (
	partFile        = "file"
	partRefresh     = "refresh"
	partPkgInstall  = "pkg-install"
	partPkgRemove   = "pkg-remove"
	partServiceUp   = "service-up"
	partServiceDown = "service-down"
	partRestart     = "restart"
	partState       = "state"
	partVerify      = "verify"
)

// unitReadTimeout bounds reading a unit while the undo is built.
const unitReadTimeout = 30 * time.Second

// noFileState is the journal state of a file part that wrote nothing, so the undo has nothing to put back.
const noFileState = "{}"

// recipeRun is what the parts of one recipe action learn at capture and use to resolve their commands: the
// entry of the state file and which packages the run installs or removes.
type recipeRun struct {
	entry     *recipe.Entry
	installed []string
	removable []string
	// unscheduled is what the state file keeps of the schedules of packages that the change switched off.
	unscheduled []recipe.Unscheduled
	// enableDeploy says the install may set up the deploy service first, which a container recipe needs.
	enableDeploy bool
}

// installedByQhost says the state file lists the recipe as installed by qhost, not taken over.
func (r *recipeRun) installedByQhost() bool {
	return r.entry != nil && r.entry.Origin == recipe.OriginInstalled
}

type recipePart struct {
	kind string
	plan Plan
}

func (a recipeActions) inversePart(ps recipePartState) (Plan, error) {
	switch ps.Kind {
	case partFile, partState:
		if string(ps.State) == noFileState {
			return Plan{}, nil
		}
		return inverseFileWrite(ps.State)
	case partRefresh, partVerify, partProxyDown, partProxyNetwork, partModuleLoad, partOwnData:
		return Plan{}, nil
	case partPkgInstall, partPkgRemove:
		return a.inversePackages(ps)
	case partServiceUp, partServiceDown, partRestart:
		return a.inverseService(ps)
	case partLogin:
		return inverseLogin(ps)
	case partModuleRemove:
		return inverseModuleRemove(ps.State)
	case partOwnRemove, partUnschedule, partReschedule:
		return inverseOwn(ps)
	case partCRB:
		return inverseCRB(ps)
	case partStackHead, partStackFolder, partStackCommit, partStackHalt, partStackFiles, partStackSecrets:
		return inverseStack(ps)
	case partProxyRoutes:
		return inverseProxyRoutes(ps)
	case partCrowdSecReader:
		return inverseReader(ps)
	case partCrowdSecCollections:
		return inverseCollections(ps)
	case partReleaseInstall, partReleaseRemove:
		return inverseRelease(ps)
	}
	return Plan{}, fmt.Errorf("the recorded state holds the unknown part %q", ps.Kind)
}

// inversePackages removes what an install added, or installs again what a removal took away.
func (a recipeActions) inversePackages(ps recipePartState) (Plan, error) {
	var st recipePkgState
	if err := decodeState(ps.State, &st); err != nil {
		return Plan{}, err
	}
	if len(st.Names) == 0 {
		return Plan{}, nil
	}
	if ps.Kind == partPkgInstall {
		return a.pkgPlan(pkgmgr.OpRemove, st.Names, false)
	}
	plan, err := a.pkgPlan(pkgmgr.OpInstall, st.Names, true)
	if err != nil {
		return Plan{}, err
	}
	plan.Commands, err = a.installCommands(st.Names, installMode{st.Ordered, st.Lean})
	return plan, err
}

// recipePkgState is the journal state of a package part: the packages the part changes, which the undo reverts.
type recipePkgState struct {
	Names []string `json:"names"`
	// Ordered has an install take the packages one after the other; see recipe.Package.RPMOrdered.
	Ordered bool `json:"ordered,omitempty"`
	// Lean has an install leave out what the packages only recommend; see recipe.Package.NoRecommends.
	Lean bool `json:"lean,omitempty"`
}

// pkgPlan installs (reinstall for an undo of a removal) or removes the packages. An install never upgrades a
// package that is there: it refuses when any of them is installed, because a foreign tool is taken over, not
// installed again.
func (a recipeActions) pkgPlan(op pkgmgr.Operation, names []string, undo bool) (Plan, error) {
	backend, argv, err := pkgmgr.Commands(a.env, op, names)
	switch {
	case errors.Is(err, pkgmgr.ErrUnsupported):
		return Plan{}, Refusef("%v", err)
	case err != nil:
		return Plan{}, Argf("%v", err)
	}
	plan := Plan{Commands: []Command{{Argv: argv[0]}}, Live: true, PartialSteps: true}
	list := strings.Join(names, ", ")
	if op == pkgmgr.OpRemove {
		keep := "Their configuration files stay."
		if !pkgmgr.RemoveKeepsAllConfig(backend) {
			keep = "Configuration files that were changed stay as .rpmsave files, the others are removed."
		}
		plan.Sentence = fmt.Sprintf("Remove the packages of the list %s that qhost installed, with %s. %s Packages qhost did not install stay.", list, backend, keep)
	} else {
		plan.Sentence = fmt.Sprintf("Install the packages %s with %s. A package that is installed already stays as it is and is not upgraded.", list, backend)
	}
	if undo || op == pkgmgr.OpRemove {
		plan.Sentence += " If they are installed again later, the version then available is installed."
	}
	return plan, nil
}

// installedAmong returns which of names are installed and which are missing.
func (a recipeActions) installedAmong(ctx context.Context, names []string) (have, missing []string, err error) {
	got, err := pkgmgr.Installed(ctx, a.env, names)
	if err != nil {
		return nil, nil, fmt.Errorf("read the installed packages: %w", err)
	}
	for _, n := range names {
		if _, ok := got[n]; ok {
			have = append(have, n)
		} else {
			missing = append(missing, n)
		}
	}
	return have, missing, nil
}

// commandsFor is the command of op for names, or none when there are no names.
func (a recipeActions) commandsFor(op pkgmgr.Operation, names []string) ([]Command, error) {
	if len(names) == 0 {
		return nil, nil
	}
	p, err := a.pkgPlan(op, names, false)
	return p.Commands, err
}

// installMode is how packages are installed, see recipePkgState.
type installMode struct{ ordered, lean bool }

// installCommands are the commands that install names: one for all, or one for each where they are ordered.
func (a recipeActions) installCommands(names []string, how installMode) ([]Command, error) {
	groups := [][]string{names}
	if how.ordered {
		groups = slices.Collect(slices.Chunk(names, 1))
	}
	var out []Command
	for _, g := range groups {
		cmds, err := a.commandsFor(pkgmgr.OpInstall, g)
		if err != nil {
			return nil, err
		}
		for _, c := range cmds {
			if i := slices.Index(c.Argv, "install"); how.lean && i >= 0 {
				c.Argv = slices.Insert(slices.Clone(c.Argv), i+1, "--no-install-recommends")
			}
			out = append(out, c)
		}
	}
	return out, nil
}

// installMode says how the packages of p are installed on this host.
func (a recipeActions) installMode(p recipe.Package) installMode {
	backend := pkgmgr.BackendName(a.env)
	return installMode{ordered: p.RPMOrdered && backend == "dnf", lean: p.NoRecommends && backend == "apt"}
}

// pkgInstallPart installs the packages that are missing. A package that is there already, such as a library
// other tools share, stays as it is and is not upgraded; the journal state names only what this run installs,
// so the undo and the removal later touch nothing else. When nothing is missing the tool is there already and
// is taken over, not installed.
func (a recipeActions) pkgInstallPart(p recipe.Package, run *recipeRun) (recipePart, error) {
	names, how := p.Names, a.installMode(p)
	plan, err := a.pkgPlan(pkgmgr.OpInstall, names, false)
	if err != nil {
		return recipePart{}, err
	}
	if plan.Commands, err = a.installCommands(names, how); err != nil {
		return recipePart{}, err
	}
	plan.Capture = func(ctx context.Context) (json.RawMessage, error) {
		_, missing, err := a.installedAmong(ctx, names)
		if err != nil {
			return nil, err
		}
		if len(missing) == 0 {
			return nil, Refusef("%s is installed already: take it over instead of installing it again", strings.Join(names, ", "))
		}
		run.installed = missing
		return json.Marshal(recipePkgState{Names: missing})
	}
	plan.Resolve = func(context.Context) ([]Command, error) { return a.installCommands(run.installed, how) }
	plan.Check = func(ctx context.Context) error {
		_, missing, err := a.installedAmong(ctx, names)
		if err != nil {
			return err
		}
		if len(missing) > 0 {
			return fmt.Errorf("%s is not installed after the installation", missing[0])
		}
		return nil
	}
	return recipePart{partPkgInstall, plan}, nil
}

// pkgRemovePart removes the packages qhost installed for the recipe and are still there; for a taken-over recipe
// that is none. The undo installs them again.
func (a recipeActions) pkgRemovePart(rec recipe.Recipe, run *recipeRun) (recipePart, error) {
	names := rec.Packages()
	var how installMode
	for _, s := range rec.Steps {
		if p, ok := s.(recipe.Package); ok {
			m := a.installMode(p)
			how = installMode{how.ordered || m.ordered, how.lean || m.lean}
		}
	}
	plan, err := a.pkgPlan(pkgmgr.OpRemove, names, false)
	if err != nil {
		return recipePart{}, err
	}
	plan.Capture = func(ctx context.Context) (json.RawMessage, error) {
		run.removable = nil
		if run.installedByQhost() {
			own := intersect(names, run.entry.Packages)
			have, _, err := a.installedAmong(ctx, own)
			if err != nil {
				return nil, err
			}
			run.removable = have
		}
		return json.Marshal(recipePkgState{Names: run.removable, Ordered: how.ordered, Lean: how.lean})
	}
	plan.Resolve = func(context.Context) ([]Command, error) { return a.commandsFor(pkgmgr.OpRemove, run.removable) }
	plan.Check = func(ctx context.Context) error {
		have, _, err := a.installedAmong(ctx, run.removable)
		if err != nil {
			return err
		}
		if len(have) > 0 {
			return fmt.Errorf("%s is still installed after the removal", have[0])
		}
		return nil
	}
	return recipePart{partPkgRemove, plan}, nil
}

// intersect returns the elements of a that b holds, in the order of a.
func intersect(a, b []string) []string {
	var out []string
	for _, x := range a {
		if slices.Contains(b, x) {
			out = append(out, x)
		}
	}
	return out
}

func (a recipeActions) refreshPart() (recipePart, error) {
	_, argv, err := pkgmgr.Commands(a.env, pkgmgr.OpRefresh, nil)
	if err != nil {
		if errors.Is(err, pkgmgr.ErrUnsupported) {
			return recipePart{}, Refusef("%v", err)
		}
		return recipePart{}, Argf("%v", err)
	}
	return recipePart{partRefresh, Plan{
		Sentence: "Refresh the list of available packages so that the new package source is read.",
		Commands: []Command{{Argv: argv[0]}}, Live: true,
	}}, nil
}

// recipeServiceState is the journal state of a service part.
type recipeServiceState struct {
	Unit   string `json:"unit"`
	Absent bool   `json:"absent,omitempty"`
	// Skip says the part did nothing because qhost did not set the service up (a taken-over recipe).
	Skip   bool   `json:"skip,omitempty"`
	Active string `json:"active_state,omitempty"`
	Boot   string `json:"unit_file_state,omitempty"`
}

func (a recipeActions) showService(ctx context.Context, unit string) (recipeServiceState, error) {
	s, err := a.rd.Show(ctx, unit)
	switch {
	case errors.Is(err, hostservices.ErrNotFound):
		return recipeServiceState{Unit: unit, Absent: true}, nil
	case err != nil:
		return recipeServiceState{}, Refusef("%v", err)
	}
	return recipeServiceState{Unit: unit, Active: s.Active, Boot: s.Boot}, nil
}

func (a recipeActions) unitOK(unit string) error {
	if err := hostservices.ValidUnit(unit); err != nil {
		return Argf("%v", err)
	}
	if ownunits.Is(unit) {
		return Refusef("%s is a service of qhost and is managed by qhost itself, not by a recipe", unit)
	}
	return nil
}

// serviceUpPart enables and starts the unit. The unit may not exist before the packages are installed, so the
// capture accepts an absent unit; the undo then turns it off again, unless it is still absent.
func (a recipeActions) serviceUpPart(unit string) (recipePart, error) {
	if err := a.unitOK(unit); err != nil {
		return recipePart{}, err
	}
	return recipePart{partServiceUp, Plan{
		Sentence: fmt.Sprintf("Start %s now and at every boot.", unit),
		Commands: []Command{{Argv: []string{"systemctl", "enable", "--now", "--", unit}}},
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			st, err := a.showService(ctx, unit)
			if err != nil {
				return nil, err
			}
			if !st.Absent && st.Boot != hostservices.BootEnabled && st.Boot != hostservices.BootDisabled {
				return nil, Refusef("%s cannot be turned on: its unit file state is %q, not enabled or disabled", unit, st.Boot)
			}
			return json.Marshal(st)
		},
		Check: func(ctx context.Context) error { return a.checkUnitRunning(ctx, unit, true) },
	}}, nil
}

func (a recipeActions) checkUnitRunning(ctx context.Context, unit string, atBoot bool) error {
	s, err := a.rd.Show(ctx, unit)
	if err != nil {
		return err
	}
	if err := startedOK(unit, s); err != nil {
		return err
	}
	if atBoot && s.Boot != hostservices.BootEnabled {
		return fmt.Errorf("%s is %q, not enabled, after the change", unit, s.Boot)
	}
	return nil
}

// serviceDownPart stops the unit and takes it out of the boot; the undo puts back what the capture saw. A unit
// that does not exist, or one that is neither enabled nor disabled, is refused rather than guessed at.
func (a recipeActions) serviceDownPart(unit string, run *recipeRun) (recipePart, error) {
	if err := a.unitOK(unit); err != nil {
		return recipePart{}, err
	}
	down := []Command{{Argv: []string{"systemctl", "disable", "--now", "--", unit}}}
	return recipePart{partServiceDown, Plan{
		Sentence: fmt.Sprintf("Stop %s and stop starting it at boot, if qhost installed the recipe.", unit),
		Commands: down,
		Resolve: func(context.Context) ([]Command, error) {
			if !run.installedByQhost() {
				return nil, nil
			}
			return down, nil
		},
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			if !run.installedByQhost() {
				return json.Marshal(recipeServiceState{Unit: unit, Skip: true})
			}
			st, err := a.showService(ctx, unit)
			if err != nil {
				return nil, err
			}
			if st.Absent || (st.Boot != hostservices.BootEnabled && st.Boot != hostservices.BootDisabled) {
				return nil, Refusef("%s cannot be turned off: its unit file state is %q, not enabled or disabled", unit, st.Boot)
			}
			return json.Marshal(st)
		},
		Check: func(ctx context.Context) error {
			if !run.installedByQhost() {
				return nil
			}
			s, err := a.rd.Show(ctx, unit)
			if errors.Is(err, hostservices.ErrNotFound) {
				return nil // the check runs after the package is gone, and its unit file with it
			}
			if err != nil {
				return err
			}
			if s.Active != "inactive" || s.Boot != hostservices.BootDisabled {
				return fmt.Errorf("%s is %s and %q after it was turned off", unit, s.Active, s.Boot)
			}
			return nil
		},
	}}, nil
}

// restartPart restarts a unit that runs, so that a changed configuration takes effect; a stopped unit stays
// stopped.
func restartPart(unit string) recipePart {
	return recipePart{partRestart, Plan{
		Sentence: fmt.Sprintf("Restart %s if it is running, so that it reads the new configuration.", unit),
		Commands: []Command{{Argv: []string{"systemctl", "try-restart", "--", unit}}},
	}}
}

func (a recipeActions) inverseService(ps recipePartState) (Plan, error) {
	if ps.Kind == partRestart {
		return Plan{}, nil
	}
	var st recipeServiceState
	if err := decodeState(ps.State, &st); err != nil {
		return Plan{}, err
	}
	if err := a.unitOK(st.Unit); err != nil {
		return Plan{}, fmt.Errorf("the recorded service cannot be restored: %w", err)
	}
	if st.Skip || (ps.Kind == partServiceUp && st.Absent && a.stillAbsent(st.Unit)) {
		return Plan{}, nil
	}
	argv := serviceBackArgv(ps.Kind == partServiceUp, st)
	if argv == nil {
		return Plan{}, nil
	}
	return Plan{Sentence: "Put the service " + st.Unit + " back as it was.", Commands: []Command{{Argv: argv}}}, nil
}

// stillAbsent says a unit the capture found absent is still not there, as after an install that failed before its
// packages, so there is nothing to turn off. A unit that cannot be read counts as there.
func (a recipeActions) stillAbsent(unit string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), unitReadTimeout)
	defer cancel()
	_, err := a.rd.Show(ctx, unit)
	return errors.Is(err, hostservices.ErrNotFound)
}

// serviceBackArgv is the command that puts a unit back as the capture saw it, nil when nothing changed. up is
// the part that turned the unit on, else the one that turned it off.
func serviceBackArgv(up bool, st recipeServiceState) []string {
	wasOn, wasRunning := st.Boot == hostservices.BootEnabled, running(hostservices.Service{Active: st.Active})
	if up {
		switch {
		case !wasOn && !wasRunning: // an absent unit counts as off in both ways
			return []string{"systemctl", "disable", "--now", "--", st.Unit}
		case !wasOn:
			return []string{"systemctl", "disable", "--", st.Unit}
		case !wasRunning:
			return []string{"systemctl", "stop", "--", st.Unit}
		}
		return nil
	}
	switch {
	case wasOn && wasRunning:
		return []string{"systemctl", "enable", "--now", "--", st.Unit}
	case wasOn:
		return []string{"systemctl", "enable", "--", st.Unit}
	case wasRunning:
		return []string{"systemctl", "start", "--", st.Unit}
	}
	return nil
}
