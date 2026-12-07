package doctor

import (
	"context"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	kit "github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/doctor/syscheck"
	"github.com/castrowithcee/qatlas-kit/sysservice"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/ownunits"
	"github.com/castrowithcee/qatlas-host/internal/hostservice"
	"github.com/castrowithcee/qatlas-host/internal/logview"
	"github.com/castrowithcee/qatlas-host/packaging"
)

// What the installer puts on the host for the host service.
const (
	// HostService is the unit, user and group of the host service.
	HostService = ownunits.Host
	// ProgramPath is the program every service starts from.
	ProgramPath = "/usr/local/bin/qhost"
	// HostUnitPath is the installed unit of the host service.
	HostUnitPath = "/usr/local/lib/systemd/system/qhost.service"
	// HostRunDir is the channel directory the unit creates.
	HostRunDir = "/run/qhost"

	areaHost = "host service"
)

func registerHostService(reg *kit.Registry, env Env) error {
	area := func(id, title string) kit.Check { return kit.Check{ID: id, Title: title, Area: areaHost} }
	runDir := area("host-run-dir", "channel directory of the host service")
	runDir.Requires = []string{"host-state"}
	stateDir := area("host-state-dir", "state directory of the host service")
	audit := area("host-audit", "hash chain of the action log of the host service")
	audit.Requires = []string{"host-state-dir"}
	audit.Run = env.rootOrService(audit.Title, env.verifyAuditLog, env.askAuditLog)
	// The state files of the host service are owned by its user: root reads them, an administrator asks the service.
	stored := area("host-stored", "stored state of the host service")
	stored.Requires = []string{"host-state-dir"}
	stored.Run = env.storedState(stored.Title, TargetHost,
		stateScope{id: "host-stored", dir: hostservice.DefaultStateDir, service: HostService, read: hostservice.StateRefusals, byHand: true}, nil)
	return register(reg,
		syscheck.NewUnit(area("host-unit", "unit of the host service"), syscheck.UnitSpec{
			Service: HostService, Path: HostUnitPath, Want: packaging.HostUnit, Root: env.Root,
			Validate: func(unit []byte) error {
				return sysservice.ValidateUnit(unit, sysservice.UnitRules{Program: "qhost"})
			},
		}),
		syscheck.NewState(area("host-state", "state of the host service in systemd"), syscheck.StateSpec{
			Service: HostService, Query: env.Query,
		}),
		env.restartAfter(syscheck.NewPaths(runDir, env.paths(syscheck.PathSpec{
			ID: "dir", Path: HostRunDir, Dir: true, Owner: HostService, Group: HostService, Mode: fs.ModeDir | 0o750,
		})), HostService),
		// The service runs as its owner and needs the directory for its state and log, so owner and mode decide.
		env.restartAfter(syscheck.NewPaths(stateDir, env.paths(syscheck.PathSpec{
			ID: "dir", Path: hostservice.DefaultStateDir, Dir: true, Owner: HostService, Mode: fs.ModeDir | 0o700,
		})), HostService),
		audit,
		stored,
	)
}

func (e Env) paths(p ...syscheck.PathSpec) syscheck.PathsSpec {
	return syscheck.PathsSpec{Paths: p, Root: e.Root, LookupUser: e.LookupUser, LookupGroup: e.LookupGroup, Runner: e.Run}
}

// verifyAuditLog walks the chain the way 'qhost audit verify' does, without the service: a missing log is intact.
func (e Env) verifyAuditLog(context.Context) ([]kit.Finding, error) {
	report, err := auditlog.Verify(hostservice.LogDir(filepath.Join(e.Root, hostservice.DefaultStateDir)))
	if err != nil {
		return nil, fmt.Errorf("verify the action log: %w", err)
	}
	return auditFindings(logview.VerifyResult(report)), nil
}

// askAuditLog has the host service walk the chain with its command log.verify.
func (e Env) askAuditLog(ctx context.Context) ([]kit.Finding, error) {
	var res control.HostLogVerifyResult
	reason, err := e.ask(ctx, TargetHost, control.HostLogVerifyCommand, &res)
	switch {
	case err != nil:
		return nil, fmt.Errorf("verify the action log: %w", err)
	case reason != "":
		return unchecked("hash chain of the action log of the host service", reason), nil
	}
	return auditFindings(res), nil
}

func auditFindings(res control.HostLogVerifyResult) []kit.Finding {
	if res.Intact {
		return nil
	}
	var causes []string
	for _, p := range res.Problems {
		causes = append(causes, p.Date+": "+logview.ProblemDetail(p))
	}
	if res.MoreProblems {
		causes = append(causes, "more days are broken")
	}
	return []kit.Finding{{
		ID: "host-audit.broken", Severity: kit.SeverityError, Subject: hostservice.DefaultStateDir + "/logs",
		Cause:    "the hash chain of the action log is broken: " + strings.Join(causes, "; "),
		NextStep: "Keep the log files as they are and restore them from a backup if needed; 'qhost audit verify' shows the report.",
	}}
}
