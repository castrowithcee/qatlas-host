package hostchange

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"syscall"
)

// Placing the files of /etc: what is missing is added, what differs stays unless the rule of its group says that it may
// be replaced, and then the file here is kept first.

// staged reports whether the private folder holds p.
func staged(p string) bool {
	_, err := os.Lstat(unpackStage + p)
	return err == nil
}

// takeOver adds the staged path p; may says which files here it replaces.
func (s *serviceRestore) takeOver(ctx context.Context, p string, may func(string) bool) (placement, error) {
	out := placement{may: may, save: s.keep}
	if !staged(p) {
		return out, fmt.Errorf("the snapshot does not hold %s", p)
	}
	if foreignReason(p) != "" {
		return out, errors.New(foreignReason(p))
	}
	if err := os.MkdirAll(path.Join(restoreRoot, path.Dir(p)), 0o755); err != nil {
		return out, err
	}
	err := (&ownedCopy{Dir: unpackStage + p}).placeInto(ctx, p, &out)
	return out, err
}

// keep saves the file or link at p of this server before it is replaced; the first one saved stays.
func (s *serviceRestore) keep(p string) error {
	from := path.Join(restoreRoot, p)
	to := path.Join(restoreRoot, replacedDir, s.snapshot, p)
	if _, err := os.Lstat(to); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(path.Dir(to), 0o700); err != nil {
		return err
	}
	return copyOne(from, to)
}

// copyOne copies the file or link at from to the free place to, with its mode and owner.
func copyOne(from, to string) error {
	fi, err := os.Lstat(from)
	if err != nil {
		return err
	}
	if fi.Mode()&fs.ModeSymlink != 0 {
		target, err := os.Readlink(from)
		if err != nil {
			return err
		}
		return os.Symlink(target, to)
	}
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if owner, ok := fi.Sys().(*syscall.Stat_t); ok {
		err = errors.Join(err, restoreChown(to, int(owner.Uid), int(owner.Gid)))
	}
	return errors.Join(err, f.Chmod(fi.Mode().Perm()), f.Close())
}

// report records the outcome of a placement; extra are further notes.
func (s *serviceRestore) report(id string, placed placement, err error, extra ...string) {
	status, notes := RestorePresent, slices.Clone(extra)
	if len(placed.paths)+len(placed.replaced) > 0 {
		status = RestoreApplied
	}
	if n := len(placed.replaced); n > 0 {
		notes = append(notes, fmt.Sprintf("replaced %s, kept below %s", strings.Join(placed.replaced[:min(n, maxNamedConflicts)], ", "),
			path.Join(replacedDir, s.snapshot)))
	}
	if n := len(placed.conflicts); n > 0 {
		notes = append(notes, fmt.Sprintf("%d here differ and stay: %s", n, strings.Join(placed.conflicts[:min(n, maxNamedConflicts)], ", ")))
	}
	if err != nil {
		status, notes = RestoreSkipped, append(notes, err.Error())
	}
	s.done(id, status, strings.Join(notes, "; "))
}

// restoreSetting brings one file of scheduled jobs, kernel values or time zone and language.
func (s *serviceRestore) restoreSetting(ctx context.Context, p string) {
	may := func(q string) bool { return packagePristine(ctx, q) }
	switch servicesGroup(p) {
	case ServiceGroupLocale:
		may = func(string) bool { return true }
	case ServiceGroupCron:
		if _, err := os.Lstat(path.Join(restoreRoot, p)); err == nil && path.Dir(p) != etcDir && packageOwns(ctx, p) {
			s.done(p, RestoreSkipped, "it belongs to a package here, which brings its own")
			return
		}
	}
	placed, err := s.takeOver(ctx, p, may)
	var notes []string
	if servicesGroup(p) == ServiceGroupKernel && len(placed.paths)+len(placed.replaced) > 0 {
		notes = []string{"applies from the next start of the server and the next login"}
	}
	s.report(p, placed, err, notes...)
}

// restorePackaged brings the changed files of a service of a package and takes them back when its check fails.
func (s *serviceRestore) restorePackaged(ctx context.Context, p string) {
	if _, err := os.Stat(path.Join(restoreRoot, p)); err != nil || !packageOwns(ctx, p) {
		s.done(p, RestoreSkipped, "its package is not installed here")
		return
	}
	placed, err := s.takeOver(ctx, p, func(q string) bool { return packagePristine(ctx, q) })
	if err == nil && len(placed.paths)+len(placed.replaced) > 0 {
		if argv := serviceCheckCommand(path.Base(p)); argv != nil {
			if out, cerr := restoreRun(ctx, argv); cerr != nil {
				err = fmt.Errorf("taken back, the check %s failed: %s", argv[0], oneLine(string(out)+" "+cerr.Error()))
				err = errors.Join(err, s.takeBack(placed))
				placed = placement{}
			}
		}
	}
	var restart []string
	if len(placed.paths)+len(placed.replaced) > 0 {
		restart = []string{"restart its service to apply them"}
	}
	s.report(p, placed, err, restart...)
}

// serviceCheckCommand checks the settings of a service, nil when there is no check for it.
func serviceCheckCommand(service string) []string {
	switch service {
	case "nginx":
		return []string{"nginx", "-t"}
	case "apache2":
		return []string{"apache2ctl", "-t"}
	case "httpd":
		return []string{"apachectl", "-t"}
	case "postfix":
		return []string{"postfix", "check"}
	case "fail2ban":
		return []string{"fail2ban-client", "-t"}
	case "haproxy":
		return []string{"haproxy", "-c", "-f", "/etc/haproxy/haproxy.cfg"}
	}
	return nil
}

// takeBack removes what a placement added and puts back what it replaced.
func (s *serviceRestore) takeBack(placed placement) error {
	var errs []error
	for _, p := range placed.paths {
		errs = append(errs, os.RemoveAll(path.Join(restoreRoot, p)))
	}
	for _, p := range placed.replaced {
		dest := path.Join(restoreRoot, p)
		if err := os.Remove(dest); err != nil {
			errs = append(errs, err)
			continue
		}
		errs = append(errs, copyOne(path.Join(restoreRoot, replacedDir, s.snapshot, p), dest))
	}
	return errors.Join(errs...)
}
