package doctor

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"

	kit "github.com/castrowithcee/qatlas-kit/doctor"
	"github.com/castrowithcee/qatlas-kit/doctor/syscheck"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/service"
)

const areaEngines = "docker engines"

// dockerService is the unit of the system engine.
const dockerService = "docker"

// registerEngines checks the system engine (the group docker, the unit, the socket) and, as root, the rootless
// engines that have no deploy instance. It reports only: nothing is repaired at Docker. A host without the group
// docker has no system engine, which one info finding says; the checks that follow are then unchecked.
func registerEngines(reg *kit.Registry, env Env) error {
	area := func(id, title string) kit.Check { return kit.Check{ID: id, Title: title, Area: areaEngines} }
	group := area("engines-group", "group docker of the system engine")
	group.Run = env.checkDockerGroup
	active := area("engines-active", "state of the system engine in systemd")
	active.Requires = []string{"engines-group"}
	socket := area("engines-socket", "socket of the system engine")
	socket.Requires = []string{"engines-group"}
	socket.Run = env.rootOrService(socket.Title, env.checkDockerSocket, func(ctx context.Context) ([]kit.Finding, error) {
		return env.askEngine(ctx, socket.Title, TargetDeploy, service.DefaultDockerSocket,
			"Start the system Docker engine (systemctl start docker); qhost does not repair Docker.")
	})
	checks := []kit.Check{group,
		syscheck.NewState(active, syscheck.StateSpec{Service: dockerService, Query: env.Query, Runner: env.Run}), socket}
	if env.RootlessScan != nil {
		others := area("engines-rootless", "rootless engines without a deploy service")
		others.NeedsRoot = true // the sockets of other users' engines are for root
		others.Run = env.checkOtherEngines
		checks = append(checks, others)
	}
	return register(reg, checks...)
}

func (e Env) checkDockerGroup(context.Context) ([]kit.Finding, error) {
	groups, err := e.deployHost().GroupIDs()
	if _, ok := groups[deploysetup.DockerGroup]; ok {
		return nil, nil
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return []kit.Finding{{Severity: kit.SeverityInfo, Subject: "group " + deploysetup.DockerGroup,
		Cause:    "the group docker does not exist, so no system Docker engine is installed and none is checked",
		NextStep: "Install Docker with the recipe docker, if you want a system engine: sudo qhost software install docker. An existing Docker is taken over with sudo qhost software take-over docker."}}, nil
}

// checkDockerSocket connects to the socket of the system engine and sends nothing.
func (e Env) checkDockerSocket(ctx context.Context) ([]kit.Finding, error) {
	err := e.dial(ctx, filepath.Join(e.Root, service.DefaultDockerSocket))
	if err == nil {
		return nil, nil
	}
	cause := "the socket does not accept a connection: " + err.Error()
	if errors.Is(err, fs.ErrNotExist) {
		cause = "the socket does not exist"
	}
	return []kit.Finding{{Severity: kit.SeverityError, Subject: service.DefaultDockerSocket, Cause: cause,
		NextStep: "Start the system Docker engine (systemctl start docker); qhost does not repair Docker."}}, nil
}

// askEngine has the deploy service named by target list the containers, which it can only do when it reaches its
// engine. It sends no change; the answer is the engine reachable or not.
func (e Env) askEngine(ctx context.Context, title, target, socket, nextStep string) ([]kit.Finding, error) {
	reason, err := e.ask(ctx, target, control.ContainerListCommand, nil)
	var ce *control.Error
	switch {
	case errors.As(err, &ce) && slices.Contains([]string{control.CodeDockerUnreachable, control.CodeDockerPermission, control.CodeDockerTimeout}, ce.Code):
		return []kit.Finding{{Severity: kit.SeverityError, Subject: socket,
			Cause: "the deploy service cannot reach the engine: " + ce.Message, NextStep: nextStep}}, nil
	case err != nil:
		return nil, err
	case reason != "":
		return unchecked(title, reason), nil
	}
	return nil, nil
}

// checkOtherEngines reports each rootless engine without a deploy instance that is set up but cannot be asked. An
// engine with an instance is the check of that instance.
func (e Env) checkOtherEngines(ctx context.Context) ([]kit.Finding, error) {
	instances, err := deploysetup.Instances(e.Root)
	if err != nil {
		return nil, err
	}
	covered := map[string]bool{}
	for _, inst := range instances {
		covered["rootless:"+inst.User()] = true
	}
	var out []kit.Finding
	slugs := slugger{}
	for _, nc := range e.RootlessScan(ctx).NotChecked {
		if covered[nc.Engine] {
			continue
		}
		out = append(out, kit.Finding{ID: "engines-rootless." + slugs.of(nc.Engine), Severity: kit.SeverityWarning, Subject: nc.Engine,
			Cause:    nc.Reason,
			NextStep: "Start the rootless Docker engine of the user (user unit docker.service); qhost does not repair Docker."})
	}
	return out, nil
}
