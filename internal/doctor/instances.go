package doctor

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	kit "github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/doctor/syscheck"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/packaging"
)

const areaInstances = "rootless deploy instances"

// registerInstances checks every deploy instance of a rootless engine that is set up, and says so as an info
// finding when there is none. Each instance is told apart by its user in the check IDs.
func registerInstances(reg *kit.Registry, env Env) error {
	instances, err := deploysetup.Instances(env.Root)
	if err != nil {
		return register(reg, kit.Check{ID: "instances-setup", Title: "deploy instances of rootless engines", Area: areaInstances,
			Run: func(context.Context) ([]kit.Finding, error) { return nil, err }})
	}
	if len(instances) == 0 {
		return register(reg, kit.Check{ID: "instances-setup", Title: "deploy instances of rootless engines", Area: areaInstances,
			Run: func(context.Context) ([]kit.Finding, error) {
				return []kit.Finding{{Severity: kit.SeverityInfo, Subject: "deploy instances",
					Cause:    "no deploy instance for a rootless engine is set up, so none is checked",
					NextStep: "Run 'sudo qhost deploy-service setup --rootless <user>' to set one up, if you want it."}}, nil
			}})
	}
	slugs := slugger{}
	for _, inst := range instances {
		if err := register(reg, env.instanceChecks(inst, "instance-"+slugs.of(inst.User()))...); err != nil {
			return err
		}
	}
	return nil
}

// instanceChecks are the checks of one instance, in the order they are shown. The repairs of the unit, the state
// in systemd, the linger file and the channel directory are the steps of 'deploy-service setup --rootless'.
func (e Env) instanceChecks(inst deploysetup.Instance, id string) []kit.Check {
	user := inst.User()
	area := func(kind, title string, run func(context.Context) ([]kit.Finding, error)) kit.Check {
		return kit.Check{ID: id + "-" + kind, Title: title + " of " + inst.Unit(), Area: areaInstances, Run: run}
	}
	plan := func(c kit.Check) kit.Check {
		return withPlan(c, "Bring the deploy instance of "+user+" to the setup of this release with the steps of "+
			"'qhost deploy-service setup --rootless "+user+"'", func(ctx context.Context) (deploysetup.Plan, error) {
			return e.deployHost().PlanInstance(ctx, user)
		})
	}
	ep := inst.Endpoint()
	engine := area("engine", "engine socket", nil)
	engine.Run = e.rootOrService(engine.Title,
		func(ctx context.Context) ([]kit.Finding, error) { return e.checkEngine(ctx, inst) },
		func(ctx context.Context) ([]kit.Finding, error) { return e.askInstanceEngine(ctx, inst, engine.Title) })
	stored := area("stored", "stored state", nil)
	stored.Run = e.storedState(stored.Title, InstanceTarget(user),
		stateScope{id: id + "-stored", dir: inst.StateDir(), service: inst.Unit()}, nil)
	credentials := e.restartAfter(e.credentialsCheck(credScope{id: id + "-credentials", stateDir: inst.StateDir(), owner: user},
		"credential store of "+inst.Unit(), areaInstances), inst.Unit())
	limits := e.limitsCheck(id+"-limits", "limits of the running containers of "+inst.Unit(), areaInstances, InstanceTarget(user))
	return []kit.Check{
		e.restartAfter(plan(area("unit", "template unit", func(context.Context) ([]kit.Finding, error) { return e.checkTemplate(inst, id+"-unit") })), inst.Unit()),
		plan(syscheck.NewState(area("active", "state in systemd", nil), syscheck.StateSpec{
			Service: strings.TrimSuffix(inst.Unit(), ".service"), Query: e.Query, Runner: e.Run,
		})),
		plan(area("linger", "linger of the user", func(context.Context) ([]kit.Finding, error) { return e.checkLinger(inst) })),
		area("subids", "subordinate ids of the user", func(context.Context) ([]kit.Finding, error) { return e.checkSubIDs(user) }),
		plan(syscheck.NewPaths(area("channel", "channel directory", nil), e.paths(syscheck.PathSpec{
			ID: "dir", Path: inst.ChannelDir(), Dir: true, Owner: ep.ServiceUser, Group: ep.Group, Mode: fs.ModeDir | fs.ModeSetgid | 0o750,
		}))),
		syscheck.NewPaths(area("state", "state directory", nil), e.paths(syscheck.PathSpec{
			ID: "dir", Path: inst.StateDir(), Dir: true, Owner: user, Mode: fs.ModeDir | 0o700,
		})),
		engine,
		area("groups", "groups of the user", func(context.Context) ([]kit.Finding, error) { return e.checkGroups(user) }),
		stored,
		limits,
		credentials,
	}
}

// checkTemplate compares the template unit the instances share with the one of this release.
func (e Env) checkTemplate(inst deploysetup.Instance, id string) ([]kit.Finding, error) {
	got, err := os.ReadFile(filepath.Join(e.Root, deploysetup.TemplatePath()))
	cause := "the template unit differs from the unit embedded in this release"
	switch {
	case errors.Is(err, fs.ErrNotExist):
		cause = "the template unit is missing"
	case err != nil:
		return nil, err
	case bytes.Equal(got, packaging.DeployInstanceUnit):
		return nil, nil
	}
	return []kit.Finding{{Severity: kit.SeverityError, Subject: deploysetup.TemplatePath(), Cause: cause,
		NextStep: "Run 'sudo qhost doctor " + id + "' or 'sudo qhost deploy-service setup --rootless " + inst.User() + "'."}}, nil
}

func (e Env) checkLinger(inst deploysetup.Instance) ([]kit.Finding, error) {
	_, err := os.Lstat(filepath.Join(e.Root, inst.LingerFile()))
	if err == nil {
		return nil, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return []kit.Finding{{Severity: kit.SeverityError, Subject: inst.LingerFile(),
		Cause:    "linger is off for " + inst.User() + ", so the user manager and the rootless engine stop at logout and do not start at boot",
		NextStep: "Run 'sudo loginctl enable-linger " + inst.User() + "'."}}, nil
}

func (e Env) checkSubIDs(user string) ([]kit.Finding, error) {
	missing, err := e.deployHost().MissingSubIDs(user)
	if err != nil {
		return []kit.Finding{{Severity: kit.SeverityError, Subject: user, Cause: "the user cannot be read: " + err.Error(),
			NextStep: "Make sure the owner of the rootless engine exists, or remove the instance."}}, nil
	}
	if len(missing) == 0 {
		return nil, nil
	}
	return []kit.Finding{{Severity: kit.SeverityError, Subject: strings.Join(missing, ", "),
		Cause:    user + " has no range of subordinate ids there, which a rootless engine needs",
		NextStep: "Add a range for " + user + "; qhost does not change these files."}}, nil
}

func (e Env) checkGroups(user string) ([]kit.Finding, error) {
	in, err := e.deployHost().MemberOf(user, control.ServiceGroup, deploysetup.DockerGroup)
	if err != nil || len(in) == 0 {
		return nil, nil // a user that does not exist is the finding of the subordinate ids
	}
	return []kit.Finding{{Severity: kit.SeverityError, Subject: user + " in group " + strings.Join(in, ", "),
		Cause:    "the instance runs with the groups of its user, so it would reach the host service or the system engine",
		NextStep: "Remove " + user + " from the group in Host > Groups; qhost does not change the groups of a user."}}, nil
}

// checkEngine connects to the socket of the rootless engine and sends nothing.
func (e Env) checkEngine(ctx context.Context, inst deploysetup.Instance) ([]kit.Finding, error) {
	uid, err := e.deployHost().UserID(inst.User())
	if err != nil {
		return nil, nil // the subordinate ids report the missing user
	}
	sock := deploysetup.EngineSocket(uid)
	bad := func(cause string) ([]kit.Finding, error) {
		return []kit.Finding{{Severity: kit.SeverityError, Subject: sock, Cause: cause,
			NextStep: "Start the rootless Docker engine of " + inst.User() + " (user unit docker.service); qhost does not repair Docker."}}, nil
	}
	switch err := e.dial(ctx, filepath.Join(e.Root, sock)); {
	case err == nil:
		return nil, nil
	case errors.Is(err, fs.ErrNotExist):
		return bad("the socket does not exist")
	default:
		return bad("the socket does not accept a connection: " + err.Error())
	}
}

// askInstanceEngine asks the service of the instance whether it reaches its engine.
func (e Env) askInstanceEngine(ctx context.Context, inst deploysetup.Instance, title string) ([]kit.Finding, error) {
	uid, err := e.deployHost().UserID(inst.User())
	if err != nil {
		return nil, nil // the subordinate ids report the missing user
	}
	return e.askEngine(ctx, title, InstanceTarget(inst.User()), deploysetup.EngineSocket(uid),
		"Start the rootless Docker engine of "+inst.User()+" (user unit docker.service); qhost does not repair Docker.")
}

// dial connects to the unix socket at path and closes it again, with the dial of Env when it has one.
func (e Env) dial(ctx context.Context, path string) error {
	if e.Dial != nil {
		return e.Dial(ctx, path)
	}
	c, err := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "unix", path)
	if err == nil {
		err = c.Close()
	}
	return err
}
