package doctor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	kit "github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/doctor/syscheck"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/host/sudolink"
)

const areaBinary = "program"

// registerBinary checks the installed program: that it exists, that it is the version the running services
// report, and that no service still runs a program file that was replaced after its start.
func registerBinary(reg *kit.Registry, env Env) error {
	area := func(id, title string) kit.Check { return kit.Check{ID: id, Title: title, Area: areaBinary} }
	version := area("binary-version", "installed program against the running services")
	version.Requires = []string{"binary-installed"}
	version.Run = env.compareVersions
	replaced := func(id, title, service string) kit.Check {
		return syscheck.NewReplacedProgram(area(id, title), syscheck.ReplacedSpec{
			Program: filepath.Join(env.Root, ProgramPath), ProcRoot: env.ProcRoot, PID: env.mainPID(service),
			Service: service, Runner: env.Run,
		})
	}
	checks := []kit.Check{
		{ID: "binary-installed", Title: "installed program", Area: areaBinary, Run: env.programPresent},
		version,
		replaced("binary-replaced", "program file of the running host service", HostService),
	}
	if sudolink.Wanted(env.Root) {
		checks = append(checks, kit.Check{ID: "sudo-link", Title: "link that lets sudo find the program", Area: areaBinary, Run: env.sudoLink})
	}
	if env.deploySetUp() {
		checks = append(checks, replaced("binary-replaced-deploy", "program file of the running deploy service", deploysetup.Service))
	}
	return register(reg, checks...)
}

func (e Env) programPresent(context.Context) ([]kit.Finding, error) {
	info, err := os.Lstat(filepath.Join(e.Root, ProgramPath))
	bad := func(cause string) ([]kit.Finding, error) {
		return []kit.Finding{{Severity: kit.SeverityError, Subject: ProgramPath, Cause: cause,
			NextStep: "Install qhost again with the installer of the release."}}, nil
	}
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return bad("the program file does not exist")
	case err != nil:
		return bad("the program file cannot be examined: " + err.Error())
	case !info.Mode().IsRegular():
		return bad("the program path is not a regular file")
	case info.Mode().Perm()&0o111 == 0:
		return bad("the program file is not executable")
	}
	return nil, nil
}

// sudoLink reports a host of the RHEL family without the link. Something else in its place has no repair, since it
// is not from qhost.
func (e Env) sudoLink(context.Context) ([]kit.Finding, error) {
	state, err := sudolink.Check(e.Root)
	if err != nil {
		return nil, err
	}
	f := kit.Finding{ID: "sudo-link.state", Severity: kit.SeverityWarning, Subject: sudolink.Path}
	switch state {
	case sudolink.Missing:
		f.Cause = "the link to " + sudolink.Target + " is missing, so 'sudo qhost' may not find the program"
		f.NextStep = "Run 'sudo " + sudolink.Target + " doctor " + f.ID + "'."
		f.Repair = &kit.Repair{Summary: "Make the link " + sudolink.Path + " to " + sudolink.Target, NeedsRoot: true,
			Display: []string{"ln -s " + sudolink.Target + " " + sudolink.Path},
			Run:     func(context.Context) error { _, err := sudolink.Ensure(e.Root); return err }}
	case sudolink.Foreign:
		f.Cause = "this is not the link to " + sudolink.Target + ", so 'sudo qhost' may run another program or none"
		f.NextStep = "Find out where it comes from and move it away, then run 'sudo " + sudolink.Target + " doctor " + f.ID + "'."
	default:
		return nil, nil
	}
	return []kit.Finding{f}, nil
}

// compareVersions reports each running service whose version differs from the installed program. A service that
// does not run has no version to compare, and one that cannot be asked is unchecked.
func (e Env) compareVersions(ctx context.Context) ([]kit.Finding, error) {
	if e.InstalledVersion == nil {
		return nil, errors.New("no way to read the installed version")
	}
	installed, err := e.InstalledVersion(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the version of %s: %w", ProgramPath, err)
	}
	var out []kit.Finding
	for _, s := range e.Services {
		running, err := s.Version(ctx)
		switch {
		case err != nil:
			out = append(out, kit.Finding{ID: "binary-version." + s.Name, Severity: kit.SeverityUnchecked, Subject: s.Name + " service",
				Reason: "its version could not be read: " + err.Error()})
		case running != "" && running != installed:
			out = append(out, kit.Finding{ID: "binary-version." + s.Name, Severity: kit.SeverityWarning, Subject: s.Name + " service",
				Cause:    fmt.Sprintf("the service runs version %s, the installed program is %s", running, installed),
				NextStep: "Restart the service so it runs the installed program."})
		}
	}
	return out, nil
}

// mainPID returns the function that asks systemd for the process of a service; zero means it does not run.
func (e Env) mainPID(service string) func(context.Context) (int, error) {
	return func(ctx context.Context) (int, error) {
		query := e.Query
		if query == nil {
			query = syscheck.ExecQuerier
		}
		out, err := query(ctx, "systemctl", "show", "--no-pager", "-p", "MainPID", "--value", service+".service")
		if err != nil {
			return 0, err
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(out)))
		if err != nil {
			return 0, fmt.Errorf("systemd gave no process number: %w", err)
		}
		return pid, nil
	}
}
