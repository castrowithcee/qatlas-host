package doctor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/hookservice"
	"github.com/castrowithcee/qatlas-host/internal/service"
)

// registerDeployState reports every stored file of the deploy service that this version refuses, finds damaged or
// cannot read, each as a finding of its own. Root reads the state directory, so the check needs root.
func registerDeployState(reg *kit.Registry, env Env) error {
	if !env.deploySetUp() {
		return nil
	}
	return register(reg, kit.Check{ID: "deploy-stored", Title: "stored state of the deploy service", Area: areaDeploy,
		NeedsRoot: true, Run: env.checkStoredState})
}

func (e Env) checkStoredState(context.Context) ([]kit.Finding, error) {
	errs := service.StateRefusals(filepath.Join(e.Root, DeployStateDir))
	// With the receiver set up, the check hook-config owns its file and its repair.
	if !deploysetup.HookInstalled(e.Root) {
		if err := hookservice.CheckFormat(filepath.Join(e.Root, hookservice.DefaultConfigPath)); err != nil {
			errs = append(errs, err)
		}
	}
	return e.refusalFindings(errs, stateScope{id: "deploy-stored", dir: DeployStateDir, service: deploysetup.Service}), nil
}

// stateScope is the state of one deploy service: the check ID of its findings, its directory and the unit that
// reads it.
type stateScope struct{ id, dir, service string }

func (e Env) refusalFindings(errs []error, sc stateScope) []kit.Finding {
	var out []kit.Finding
	slugs := slugger{}
	for _, err := range errs {
		out = append(out, e.refusalFinding(err, slugs, sc))
	}
	return out
}

// refusalFinding names the file and, for a format number, the number found and the number this version reads. A
// refused or damaged file can be set aside.
func (e Env) refusalFinding(err error, slugs slugger, sc stateScope) kit.Finding {
	strip := func(s string) string {
		if e.Root == "" {
			return s
		}
		return strings.ReplaceAll(s, e.Root, "")
	}
	var fe *formatnum.Error
	var de *formatnum.DamagedError
	var pe *fs.PathError
	switch {
	case errors.As(err, &fe):
		file := strip(fe.File)
		cause := fmt.Sprintf("the file has format number %d, this version reads %d", fe.Found, fe.Expected)
		if !fe.Present {
			cause = fmt.Sprintf("the file has no format number (field %q), this version reads %d", fe.Field, fe.Expected)
		}
		return kit.Finding{ID: sc.id + "." + slugs.of(file), Severity: kit.SeverityError, Subject: file, Cause: cause,
			NextStep: "Use the qhost version that wrote the file, or set it aside with 'sudo qhost doctor --fix', which keeps it.",
			Repair:   e.asideRepair(file, sc.service)}
	case errors.As(err, &de):
		file := strip(de.File)
		return kit.Finding{ID: sc.id + "." + slugs.of(file), Severity: kit.SeverityError, Subject: file,
			Cause:    "the file is damaged: it holds no JSON object, so this version cannot read it",
			NextStep: "Restore the file from a copy, or set it aside with 'sudo qhost doctor --fix', which keeps it.",
			Repair:   e.asideRepair(file, sc.service)}
	case errors.As(err, &pe):
		file := strip(pe.Path)
		return kit.Finding{ID: sc.id + "." + slugs.of(file), Severity: kit.SeverityError, Subject: file,
			Cause:    "the file cannot be read: " + strip(pe.Err.Error()),
			NextStep: "Fix the access to the file, then run 'qhost doctor' again."}
	}
	return kit.Finding{ID: sc.id + "." + slugs.of(sc.dir), Severity: kit.SeverityError, Subject: sc.dir,
		Cause: "the state cannot be read: " + strip(err.Error()), NextStep: "Fix the cause named here, then run 'qhost doctor' again."}
}
