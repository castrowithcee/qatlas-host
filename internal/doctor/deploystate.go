package doctor

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/hookservice"
	"github.com/castrowithcee/qatlas-host/internal/service"
)

// registerDeployState reports every stored file of the deploy service that this version refuses, finds damaged or
// cannot read, each as a finding of its own. Root reads the state directory; an administrator asks the service.
func registerDeployState(reg *kit.Registry, env Env) error {
	if !env.deploySetUp() {
		return nil
	}
	sc := stateScope{id: "deploy-stored", dir: DeployStateDir, service: deploysetup.Service}
	// The hook configuration is readable by everyone and is not the state of the service, so it is read directly.
	// With the receiver set up, the check hook-config owns its file and its repair.
	hook := func() []error {
		if deploysetup.HookInstalled(env.Root) {
			return nil
		}
		if err := hookservice.CheckFormat(filepath.Join(env.Root, hookservice.DefaultConfigPath)); err != nil {
			return []error{err}
		}
		return nil
	}
	return register(reg, kit.Check{ID: "deploy-stored", Title: "stored state of the deploy service", Area: areaDeploy,
		Run: env.storedState("stored state of the deploy service", TargetDeploy, sc, hook)})
}

// stateScope is the state of one deploy service: the check ID of its findings, its directory and the unit that
// reads it.
type stateScope struct {
	id, dir, service string
	// read lists the refusals of the files in a directory; nil means those of a deploy service.
	read func(dir string) []error
	// byHand is set when the host action that sets a file aside does not reach the directory.
	byHand bool
}

// storedState reads the refusals of the state of sc from the files with root, and from the service named by target
// without. extra adds refusals of files that are read directly either way.
func (e Env) storedState(title, target string, sc stateScope, extra func() []error) func(context.Context) ([]kit.Finding, error) {
	more := func() []control.StateRefusal {
		if extra == nil {
			return nil
		}
		return refusalsOf(extra())
	}
	return e.rootOrService(title,
		func(context.Context) ([]kit.Finding, error) {
			read := service.StateRefusals
			if sc.read != nil {
				read = sc.read
			}
			refusals := refusalsOf(read(filepath.Join(e.Root, sc.dir)))
			return e.refusalFindings(append(refusals, more()...), sc), nil
		},
		func(ctx context.Context) ([]kit.Finding, error) {
			var res control.StateCheckResult
			reason, err := e.ask(ctx, target, control.StateCheckCommand, &res)
			if err != nil {
				return nil, err
			}
			if reason != "" {
				return unchecked(title, reason), nil
			}
			return e.refusalFindings(append(res.Refusals, more()...), sc), nil
		})
}

func refusalsOf(errs []error) []control.StateRefusal {
	out := make([]control.StateRefusal, len(errs))
	for i, err := range errs {
		out[i] = control.RefusalOf(err)
	}
	return out
}

func (e Env) refusalFindings(refusals []control.StateRefusal, sc stateScope) []kit.Finding {
	var out []kit.Finding
	slugs := slugger{}
	for _, r := range refusals {
		out = append(out, e.refusalFinding(r, slugs, sc))
	}
	return out
}

// refusalFinding names the file and, for a format number, the number found and the number this version reads. A
// refused or damaged file can be set aside.
func (e Env) refusalFinding(r control.StateRefusal, slugs slugger, sc stateScope) kit.Finding {
	strip := func(s string) string {
		if e.Root == "" {
			return s
		}
		return strings.ReplaceAll(s, e.Root, "")
	}
	file := strip(r.File)
	aside := func() *kit.Repair {
		if sc.byHand {
			return nil
		}
		return e.asideRepair(file, sc.service)
	}
	fix := "or set it aside with 'sudo qhost doctor --fix', which keeps it."
	if sc.byHand {
		fix = "or, with the service stopped, move it away by hand: the service then starts without its channels."
	}
	switch r.Kind {
	case control.StateRefusalFormat:
		cause := fmt.Sprintf("the file has format number %d, this version reads %d", r.Found, r.Expected)
		if !r.Present {
			cause = fmt.Sprintf("the file has no format number (field %q), this version reads %d", r.Field, r.Expected)
		}
		return kit.Finding{ID: sc.id + "." + slugs.of(file), Severity: kit.SeverityError, Subject: file, Cause: cause,
			NextStep: "Use the qhost version that wrote the file, " + fix,
			Repair:   aside()}
	case control.StateRefusalDamaged:
		return kit.Finding{ID: sc.id + "." + slugs.of(file), Severity: kit.SeverityError, Subject: file,
			Cause:    "the file is damaged: it holds no JSON object, so this version cannot read it",
			NextStep: "Restore the file from a copy, " + fix,
			Repair:   aside()}
	case control.StateRefusalUnreadable:
		return kit.Finding{ID: sc.id + "." + slugs.of(file), Severity: kit.SeverityError, Subject: file,
			Cause:    "the file cannot be read: " + strip(r.Reason),
			NextStep: "Fix the access to the file, then run 'qhost doctor' again."}
	}
	return kit.Finding{ID: sc.id + "." + slugs.of(sc.dir), Severity: kit.SeverityError, Subject: sc.dir,
		Cause: "the state cannot be read: " + strip(r.Reason), NextStep: "Fix the cause named here, then run 'qhost doctor' again."}
}
