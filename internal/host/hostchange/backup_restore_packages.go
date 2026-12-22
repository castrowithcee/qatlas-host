package hostchange

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// ActionBackupRestorePackages sets up package sources of a snapshot and installs packages of the old server:
// <target> <snapshot> [source:<file>]... [package:<name>]...
const ActionBackupRestorePackages = "backup.restore-packages"

// The prefixes of the entries of the step.
const (
	RestoreSourcePrefix  = "source:"
	RestorePackagePrefix = "package:"
)

const (
	stepRestorePackages = "backup-restore-packages"
	// maxRestoreEntries bounds the entries of one run.
	maxRestoreEntries = 5000
)

// restoreRun runs a program of the package manager as root and returns what it printed; tests replace it.
var restoreRun = func(ctx context.Context, argv []string) ([]byte, error) {
	return systemCommand(ctx, Command{Argv: argv}).CombinedOutput()
}

// restoreEntries splits the entries into the files of sources and the names of packages.
func restoreEntries(args []string) (sources, packages []string, err error) {
	if len(args) == 0 || len(args) > maxRestoreEntries {
		return nil, nil, Argf("name 1 to %d entries", maxRestoreEntries)
	}
	for _, a := range args {
		if f, ok := strings.CutPrefix(a, RestoreSourcePrefix); ok && (pkgmgr.ValidSourcePath("apt", f) || pkgmgr.ValidSourcePath("dnf", f)) {
			sources = append(sources, f)
		} else if n, ok := strings.CutPrefix(a, RestorePackagePrefix); ok && pkgmgr.ValidRestoreName(n) {
			packages = append(packages, n)
		} else {
			return nil, nil, Argf("%q is no entry; name %s<file of package sources> or %s<name>", a, RestoreSourcePrefix, RestorePackagePrefix)
		}
	}
	return unique(sources), unique(packages), nil
}

func planBackupRestorePackages(args []string, _ []byte) (Plan, error) {
	name, t, snapshot, err := restoreSource(ActionBackupRestorePackages, args)
	if err != nil {
		return Plan{}, err
	}
	sources, packages, err := restoreEntries(args[2:])
	if err != nil {
		return Plan{}, err
	}
	var what []string
	if len(sources) > 0 {
		what = append(what, fmt.Sprintf("set up the package sources %s of the snapshot, each after its signing key, and drop one the package list cannot be loaded with",
			strings.Join(sources, ", ")))
	}
	if len(packages) > 0 {
		what = append(what, "install these packages where a source offers them: "+strings.Join(packages, ", "))
	}
	return Plan{
		Sentence: fmt.Sprintf("From the snapshot %s of the backup target %s at %s, %s. Sources and packages that are here stay as they are, "+
			"and no package is removed. A package that no source offers is named and the others are installed.",
			snapshot, name, t.Repository(), strings.Join(what, ", then ")),
		Commands:      []Command{{Argv: append([]string{stepRestorePackages, name, snapshot}, args[2:]...), Builtin: true}},
		NotReversible: "installed packages and their sources are not taken back automatically",
		Live:          true,
		Capture:       func(context.Context) (json.RawMessage, error) { return nil, requireListedTarget(name) },
	}, nil
}

// runRestorePackagesStep sets up the sources and then installs the packages; each entry gets its outcome.
func runRestorePackagesStep(ctx context.Context, c Command) ([]byte, error) {
	if len(c.Argv) < 4 {
		return nil, fmt.Errorf("built-in step %s has the wrong arguments", c.Argv[0])
	}
	name, t, snapshot, err := restoreSource(ActionBackupRestorePackages, c.Argv[1:3])
	if err != nil {
		return nil, err
	}
	sources, packages, err := restoreEntries(c.Argv[3:])
	if err != nil {
		return nil, err
	}
	s := &packageRestore{env: restoreEnv(), name: name, target: t, snapshot: snapshot}
	if err := s.sources(ctx, sources); err != nil {
		return formatOutcomes(s.out), err
	}
	err = s.packages(ctx, packages)
	return formatOutcomes(s.out), err
}

type packageRestore struct {
	env            pkgmgr.Env
	name, snapshot string
	target         backuptarget.Target
	out            []RestoreOutcome
	// refreshed says that the package lists were loaded during the run.
	refreshed bool
}

func (s *packageRestore) done(id, status, reason string) {
	s.out = append(s.out, RestoreOutcome{ID: id, Status: status, Reason: reason})
}

// refresh loads the package lists; apt is told to fail for a source it cannot load.
func (s *packageRestore) refresh(ctx context.Context) error {
	backend, argv, err := pkgmgr.Commands(s.env, pkgmgr.OpRefresh, nil)
	if err != nil {
		return err
	}
	if backend == "apt" {
		argv[0] = append(argv[0], "-o", "APT::Update::Error-Mode=any")
	}
	s.refreshed = true
	return runRestoreCommands(ctx, argv)
}

func runRestoreCommands(ctx context.Context, argv [][]string) error {
	for _, a := range argv {
		if out, err := restoreRun(ctx, a); err != nil {
			return fmt.Errorf("%w: %s", err, oneLine(string(out)))
		}
	}
	return nil
}

func (s *packageRestore) sources(ctx context.Context, files []string) error {
	if len(files) == 0 {
		return nil
	}
	checks, err := checkSources(ctx, s.name, s.target, s.snapshot, files)
	if err != nil {
		return err
	}
	var broken error
	if slices.ContainsFunc(checks, func(c SourceCheck) bool { return c.Status == "" }) {
		// Lists that fail before a source is added cannot tell whether that source is the reason.
		broken = s.refresh(ctx)
	}
	for _, c := range checks {
		id := RestoreSourcePrefix + c.File
		if c.Status != "" {
			s.done(id, c.Status, c.Reason)
			continue
		}
		created, err := c.write()
		if err == nil {
			err = settleNew(ctx, created...)
		}
		if err != nil {
			removeCreated(created)
			s.done(id, RestoreSkipped, "it could not be written: "+err.Error())
			continue
		}
		switch err := s.refresh(ctx); {
		case err == nil:
			s.done(id, RestoreApplied, "")
		case broken != nil:
			s.done(id, RestoreApplied, "set up, but the package lists could not be loaded before it either")
		default:
			removeCreated(created)
			s.done(id, RestoreSkipped, "removed again, the package lists cannot be loaded with it: "+err.Error())
		}
	}
	return nil
}

func (s *packageRestore) packages(ctx context.Context, names []string) error {
	if len(names) == 0 {
		return nil
	}
	installed, err := pkgmgr.Installed(ctx, s.env, names)
	if err != nil {
		return err
	}
	var missing []string
	for _, n := range names {
		if _, ok := installed[n]; ok {
			s.done(RestorePackagePrefix+n, RestorePresent, "")
		} else {
			missing = append(missing, n)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	if !s.refreshed {
		// A fresh server can lack the lists; a source that fails here shows with the packages it would offer.
		_ = s.refresh(ctx)
	}
	available, err := pkgmgr.Available(ctx, s.env, missing)
	if err != nil {
		return err
	}
	var install []string
	for _, n := range missing {
		if available[n] {
			install = append(install, n)
		} else {
			s.done(RestorePackagePrefix+n, RestoreSkipped, "no package source of this server offers it")
		}
	}
	for chunk := range slices.Chunk(install, pkgmgr.MaxPackages) {
		s.install(ctx, chunk)
	}
	return nil
}

// install installs the packages together and, when that fails, one by one, so that one does not hold back the others.
func (s *packageRestore) install(ctx context.Context, names []string) {
	_, argv, err := pkgmgr.Commands(s.env, pkgmgr.OpRestore, names)
	if err == nil {
		err = runRestoreCommands(ctx, argv)
	}
	if err != nil && len(names) > 1 {
		for _, n := range names {
			s.install(ctx, []string{n})
		}
		return
	}
	for _, n := range names {
		if err != nil {
			s.done(RestorePackagePrefix+n, RestoreSkipped, "the installation failed: "+err.Error())
		} else {
			s.done(RestorePackagePrefix+n, RestoreApplied, "")
		}
	}
}
