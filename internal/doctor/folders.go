package doctor

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/service"
)

const areaFolders = "stack folders"

// Folders is what the checks of the stack folders take from the code of the commands, which the package cannot
// import. User is the user of a rootless engine and empty for the system engine. A nil function leaves out its
// check.
type Folders struct {
	// Granted tells whether the drop-in of the engine lets the deploy service write the folder.
	Granted func(user, dir string) (bool, error)
	// Grant gives every bound folder of the system engine the grant, as every command does before it runs.
	Grant func(ctx context.Context) error
	// PlanSecure plans 'source secure' for the folder: the lines that say what changes, none when .git is root-only
	// already, and the function that changes it.
	PlanSecure func(ctx context.Context, dir string) (lines []string, run func(ctx context.Context) error, err error)
	// StackCheck is the report of 'stack check' of the deploy service of the engine.
	StackCheck func(ctx context.Context, user string) (control.StacksCheckResult, error)
	// MissingData lists per stack the data directories whose absence is a finding of the deploy service.
	MissingData func(ctx context.Context, user string) ([]StackData, error)
	// CreateData makes what 'stack datadir <stack>' makes with the owner the finding proposes, and deploys.
	CreateData func(ctx context.Context, user, stack string) error
}

// StackData are the missing data directories of one stack.
type StackData struct {
	Stack string
	Dirs  []control.DirInfo
}

// folderScope is the stack folders of one engine: the system engine, or the rootless engine of a user.
type folderScope struct {
	id       string // prefix of the check IDs
	user     string // empty for the system engine
	stateDir string
}

func (s folderScope) engine() string {
	if s.user == "" {
		return control.EngineSystem
	}
	return rootlessEngine + s.user
}

// rootlessEngine starts the engine id of the rootless engine of a user.
const rootlessEngine = "rootless:"

// bound are the host paths of the stack folders bound to the deploy service of the engine.
func (e Env) bound(s folderScope) []string {
	return service.BoundDirs(filepath.Join(e.Root, s.stateDir))
}

// registerFolders checks the bound stack folders of the system engine, when its deploy service is set up, and of
// every rootless instance; with none set up one info finding says so.
func registerFolders(reg *kit.Registry, env Env) error {
	instances, err := deploysetup.Instances(env.Root)
	var scopes []folderScope
	slugs := slugger{}
	if env.deploySetUp() {
		scopes = append(scopes, folderScope{id: "folders-" + slugs.of("system"), stateDir: DeployStateDir})
	}
	for _, inst := range instances {
		scopes = append(scopes, folderScope{id: "folders-" + slugs.of(inst.User()), user: inst.User(), stateDir: inst.StateDir()})
	}
	if err != nil || len(scopes) == 0 {
		return register(reg, kit.Check{ID: "folders-setup", Title: "stack folders", Area: areaFolders,
			Run: func(context.Context) ([]kit.Finding, error) {
				if err != nil {
					return nil, err
				}
				return []kit.Finding{{Severity: kit.SeverityInfo, Subject: "stack folders",
					Cause:    "no deploy service is set up, so no stack folder is bound and none is checked",
					NextStep: "Run 'sudo qhost deploy-service setup' to set one up, if you want it."}}, nil
			}})
	}
	for _, sc := range scopes {
		if err := register(reg, env.folderChecks(sc)...); err != nil {
			return err
		}
	}
	return nil
}

// folderChecks are the checks of one engine, in the order they are shown. All need root, which reads the state
// of the deploy service and the folders.
func (e Env) folderChecks(sc folderScope) []kit.Check {
	check := func(kind, title string, run func(context.Context) ([]kit.Finding, error)) kit.Check {
		return kit.Check{ID: sc.id + "-" + kind, Title: title + " of the " + sc.engine() + " engine", Area: areaFolders, NeedsRoot: true, Run: run}
	}
	var out []kit.Check
	if e.Folders.Granted != nil {
		out = append(out, check("grant", "write grant of the bound stack folders", func(ctx context.Context) ([]kit.Finding, error) {
			return e.checkGrants(sc)
		}))
	}
	if sc.user == "" && e.Folders.PlanSecure != nil {
		out = append(out, check("git", ".git of the stack folders", func(ctx context.Context) ([]kit.Finding, error) {
			return e.checkGit(ctx, sc)
		}))
	}
	if e.Folders.MissingData != nil {
		out = append(out, check("data", "data directories of the stacks", func(ctx context.Context) ([]kit.Finding, error) {
			return e.checkData(ctx, sc)
		}))
	}
	if e.Folders.StackCheck != nil {
		out = append(out, check("check", "stack check", func(ctx context.Context) ([]kit.Finding, error) {
			return e.checkStacks(ctx, sc)
		}))
	}
	out = append(out, check("owners", "owners of the stack folders have accounts", func(ctx context.Context) ([]kit.Finding, error) {
		return e.checkFolderOwners(ctx, sc)
	}))
	return append(out, check("selinux", "SELinux labels of the stack folders", func(context.Context) ([]kit.Finding, error) {
		return e.checkFolderSELinux(sc)
	}))
}

func (e Env) checkGrants(sc folderScope) ([]kit.Finding, error) {
	dirs := e.bound(sc)
	if len(dirs) == 0 {
		return []kit.Finding{{Severity: kit.SeverityInfo, Subject: "stack folders",
			Cause:    "no stack folder is bound to the deploy service of the " + sc.engine() + " engine, so none is checked",
			NextStep: "Bind one with 'sudo qhost source add <path>', if you want it."}}, nil
	}
	var out []kit.Finding
	slugs := slugger{}
	for _, dir := range dirs {
		ok, err := e.Folders.Granted(sc.user, dir)
		if err != nil {
			return nil, err
		}
		if ok {
			continue
		}
		f := kit.Finding{ID: sc.id + "-grant." + slugs.of(dir), Severity: kit.SeverityError, Subject: dir,
			Cause:    "the deploy service has no write grant for the folder, so a sandboxed service cannot change it",
			NextStep: "Run 'sudo qhost source add " + dir + "' again to grant it."}
		if sc.user == "" && e.Folders.Grant != nil {
			f.NextStep = "Run 'sudo qhost doctor " + f.ID + "', or any command as root, which grants the bound folders."
			f.Repair = &kit.Repair{
				Summary:   "Grant the deploy service write access to the bound stack folders, as every command as root does before it runs",
				Display:   []string{"add ReadWritePaths=-" + dir + " to the stack folder drop-in of qhost-deploy", "systemctl daemon-reload", "systemctl try-restart qhost-deploy"},
				NeedsRoot: true, Run: e.Folders.Grant,
			}
		}
		out = append(out, f)
	}
	return out, nil
}

// checkGit asks for the plan of 'source secure' of each bound folder of the system engine: a .git that anybody
// but root can change is an error, and so is one that cannot be secured (the reason is the cause).
func (e Env) checkGit(ctx context.Context, sc folderScope) ([]kit.Finding, error) {
	var out []kit.Finding
	slugs := slugger{}
	for _, dir := range e.bound(sc) {
		lines, run, err := e.Folders.PlanSecure(ctx, dir)
		id := sc.id + "-git." + slugs.of(dir)
		switch {
		case err != nil:
			out = append(out, kit.Finding{ID: id, Severity: kit.SeverityError, Subject: dir + "/.git", Cause: err.Error(),
				NextStep: "Look at the entry the cause names and replace it yourself, then run 'qhost doctor' again."})
		case len(lines) > 0:
			out = append(out, kit.Finding{ID: id, Severity: kit.SeverityError, Subject: dir + "/.git",
				Cause:    ".git is not root-only, so the deploy service of the system engine, which runs as root, does not run git in the folder",
				NextStep: "Run 'sudo qhost doctor " + id + "' or 'sudo qhost source secure " + dir + "'.",
				Repair: &kit.Repair{Summary: "Make .git of " + dir + " root-only: " + lines[0], Display: []string{"qhost source secure " + dir},
					NeedsRoot: true, Run: run}})
		}
	}
	return out, nil
}

// engineFlag is the option that names a rootless engine in a command, empty for the system engine.
func (s folderScope) engineFlag() string {
	if s.user == "" {
		return ""
	}
	return " --engine " + s.engine()
}

func (e Env) checkData(ctx context.Context, sc folderScope) ([]kit.Finding, error) {
	list, err := e.Folders.MissingData(ctx, sc.user)
	if err != nil {
		return []kit.Finding{asking(err)}, nil
	}
	var out []kit.Finding
	slugs := slugger{}
	for _, st := range list {
		if len(st.Dirs) == 0 {
			continue
		}
		var paths []string
		owners := map[string]bool{}
		for _, d := range st.Dirs {
			paths = append(paths, d.Path)
			owners[d.Owner] = true
		}
		cmd := "qhost stack datadir " + st.Stack + sc.engineFlag()
		f := kit.Finding{ID: sc.id + "-data." + slugs.of(st.Stack), Severity: kit.SeverityError, Subject: st.Stack,
			Cause:    "data directories are missing: " + strings.Join(paths, ", "),
			NextStep: "Run 'sudo " + cmd + "', which creates them and deploys the stack."}
		if len(owners) == 1 && !owners[""] && e.Folders.CreateData != nil {
			f.NextStep = "Run 'sudo qhost doctor " + f.ID + "' or 'sudo " + cmd + "', which creates them and deploys the stack."
			f.Repair = &kit.Repair{Summary: "Create the missing data directories of " + st.Stack + " with the owner the finding proposes, then deploy the stack",
				Display: []string{cmd + " --yes"}, NeedsRoot: true,
				Run: func(ctx context.Context) error { return e.Folders.CreateData(ctx, sc.user, st.Stack) }}
		}
		out = append(out, f)
	}
	return out, nil
}

// asking is the unchecked finding of a deploy service that could not be asked.
func asking(err error) kit.Finding {
	return kit.Finding{Severity: kit.SeverityUnchecked, Subject: "deploy service",
		Reason: fmt.Sprintf("the deploy service could not be asked: %v", err)}
}

// checkStacks takes the findings of 'stack check' as they are, with their severity.
func (e Env) checkStacks(ctx context.Context, sc folderScope) ([]kit.Finding, error) {
	res, err := e.Folders.StackCheck(ctx, sc.user)
	if err != nil {
		return []kit.Finding{asking(err)}, nil
	}
	var out []kit.Finding
	slugs := slugger{}
	for _, st := range res.Stacks {
		for _, f := range st.Findings {
			if f.Severity == "hint" {
				continue
			}
			sev := kit.SeverityWarning
			if f.Severity == "error" {
				sev = kit.SeverityError
			}
			out = append(out, kit.Finding{ID: sc.id + "-check." + slugs.of(st.Stack+" "+f.Rule), Severity: sev, Subject: st.Stack + ": " + f.Rule,
				Cause: f.Cause, NextStep: f.Fix})
		}
	}
	return out, nil
}
