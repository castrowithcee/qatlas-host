package doctor

import (
	"context"
	"io/fs"

	kit "github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/doctor/syscheck"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/packaging"
)

// What the setup of the deploy service of the system engine puts on the host.
const (
	// DeployConfigDir holds what every deploy service reads; only root writes there.
	DeployConfigDir = "/etc/qhost-deploy"
	// DeployStateDir holds the state and log of the deploy service.
	DeployStateDir = "/var/lib/qhost-deploy"

	areaDeploy = "deploy service"
)

// deployHost is the host of the setup below Root, whose detection the setup plan uses too.
func (e Env) deployHost() deploysetup.Host {
	h := e.Deploy
	h.Root = e.Root
	return h
}

// deploySetUp reports whether the setup installed the deploy service; all its checks apply only then.
func (e Env) deploySetUp() bool { return deploysetup.Installed(e.Root) }

// registerDeployService checks the deploy service of the system engine when it is set up, and says so as an info
// finding when it is not.
func registerDeployService(reg *kit.Registry, env Env) error {
	area := func(id, title string) kit.Check { return kit.Check{ID: id, Title: title, Area: areaDeploy} }
	if !env.deploySetUp() {
		c := area("deploy-setup", "deploy service of the system engine")
		c.Run = func(context.Context) ([]kit.Finding, error) {
			return []kit.Finding{{Severity: kit.SeverityInfo, Subject: "deploy service", Cause: "the deploy service of the system engine is not set up, so it is not checked",
				NextStep: "Run 'sudo qhost deploy-service setup' to set it up, if you want it."}}, nil
		}
		return register(reg, c)
	}
	channel := area("deploy-channel", "channel directory of the deploy service")
	channel.Run = env.checkChannel
	rule := area("deploy-rule", "tmpfiles rule of the channel directory")
	rule.Run = env.checkRule
	files := area("deploy-channel-files", "socket and lock in the channel directory")
	files.Run = env.checkChannelFiles
	remains := area("deploy-remains", "user and group of earlier setups")
	remains.Run = env.checkRemains
	return register(reg,
		env.deployPlan(syscheck.NewUnit(area("deploy-unit", "unit of the deploy service"), syscheck.UnitSpec{
			Service: deploysetup.Service, Path: deploysetup.UnitPath(), Want: packaging.DeployUnit, Root: env.Root,
			Validate: deploysetup.ValidateDeployUnit, Runner: env.Run,
		})),
		env.deployPlan(syscheck.NewState(area("deploy-active", "state of the deploy service in systemd"), syscheck.StateSpec{
			Service: deploysetup.Service, Query: env.Query, Runner: env.Run,
		})),
		env.deployPlan(rule), env.deployPlan(channel), env.deployPlan(files),
		env.deployPlan(syscheck.NewPaths(area("deploy-config-dir", "settings directory of the deploy services"), env.paths(syscheck.PathSpec{
			ID: "dir", Path: DeployConfigDir, Dir: true, Owner: "root", Group: "root", Mode: fs.ModeDir | 0o755,
		}))),
		syscheck.NewPaths(area("deploy-state-dir", "state directory of the deploy service"), env.paths(syscheck.PathSpec{
			ID: "dir", Path: DeployStateDir, Dir: true, Owner: "root", Mode: fs.ModeDir | 0o700,
		})),
		env.deployPlan(remains),
	)
}

func (e Env) checkRule(context.Context) ([]kit.Finding, error) {
	if e.deployHost().ChannelRuleCurrent() {
		return nil, nil
	}
	return []kit.Finding{{Severity: kit.SeverityError, Subject: "/etc/tmpfiles.d/qhost-deploy.conf",
		Cause:    "the tmpfiles rule of the channel directory is missing or differs from the one of this release",
		NextStep: "Run 'sudo qhost deploy-service setup'; it writes the rule and applies it."}}, nil
}

func (e Env) checkChannel(context.Context) ([]kit.Finding, error) {
	ep := control.DeployEndpoint()
	if e.deployHost().ChannelDirCurrent() {
		return nil, nil
	}
	return []kit.Finding{{Severity: kit.SeverityError, Subject: ep.Dir,
		Cause: "the channel directory is missing, a link, or not a directory owned by " + ep.ServiceUser + ", group " + ep.Group +
			", mode 2750 (setgid)",
		NextStep: "Run 'sudo qhost deploy-service setup'; it applies the tmpfiles rule."}}, nil
}

// checkRemains reports the user or group qhost-deploy of the setup of earlier releases, where the service ran as
// that user.
func (e Env) checkRemains(ctx context.Context) ([]kit.Finding, error) {
	old, err := e.deployHost().HasAccountSetup()
	if err != nil || !old {
		return nil, err
	}
	return []kit.Finding{{Severity: kit.SeverityWarning, Subject: "user and group " + deploysetup.Service,
		Cause:    "the user or group " + deploysetup.Service + " of the setup of earlier releases still exists",
		NextStep: "Run 'sudo qhost update migrate'; it hands the state to root and removes them."}}, nil
}

// checkChannelFiles reports the socket or lock of the channel that an earlier release left to another user: the
// service refuses a lock it does not own and does not start.
func (e Env) checkChannelFiles(context.Context) ([]kit.Finding, error) {
	names, err := e.deployHost().StaleChannelFiles()
	if err != nil || len(names) == 0 {
		return nil, err
	}
	ep := control.DeployEndpoint()
	var out []kit.Finding
	for _, n := range names {
		out = append(out, kit.Finding{Severity: kit.SeverityError, Subject: ep.Dir + "/" + n,
			Cause:    "the file was left by the service of an earlier release and belongs to another user than the service, which refuses it and does not start; no process holds its lock",
			NextStep: "Run 'sudo qhost deploy-service setup'; it removes the file."})
	}
	return out, nil
}
