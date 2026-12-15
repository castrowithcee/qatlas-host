package uninstall

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// How long the removal waits for the processes of the control stations to end, and how often it looks.
var (
	stationEndWait = 15 * time.Second
	stationEndPoll = 100 * time.Millisecond
)

// planAccounts adds the removal of the accounts: with purge the users and groups of both services and of the
// receiver, otherwise only qhost-deploy, because the deploy service runs as root, so a user and group of an
// earlier setup have no use left. The accounts of the control stations go always: without the program their login
// shell has nothing to run, and nothing else uses them.
func (h Host) planAccounts(plan *Plan, purge bool) error {
	var stations []string
	for _, a := range control.StationAccounts() {
		stations = append(stations, a.User)
	}
	accounts := append(slices.Clone(stations), deployService)
	if purge {
		accounts = append(slices.Clone(stations), hookService, deployService, hostService)
	}
	users, groups, err := h.accountNames(purge)
	if err != nil {
		return err
	}
	if purge && (users[hookService] || groups[hookService]) {
		plan.Hook = true
	}
	for _, name := range accounts {
		if users[name] && slices.Contains(stations, name) {
			plan.Steps = append(plan.Steps, Step{Command: "loginctl terminate-user " + name + ", then wait up to " +
				stationEndWait.String() + " until no process of " + name + " runs",
				do: func(ctx context.Context) error { return h.endSessions(ctx, name) }})
		}
		if users[name] {
			plan.Steps = append(plan.Steps, Step{Command: "userdel " + name,
				do: func(ctx context.Context) error { return h.run(ctx, "userdel", name) }})
		}
	}
	for _, name := range accounts {
		if groups[name] {
			plan.Steps = append(plan.Steps, Step{Command: "groupdel " + name + " if userdel did not remove it",
				do: func(ctx context.Context) error { return h.dropGroup(ctx, name) }})
		}
	}
	return nil
}

// endSessions ends the sessions of the account and waits until none of its processes runs, the user manager that
// logind keeps for some seconds after the last session included: userdel refuses a user with a running process.
func (h Host) endSessions(ctx context.Context, name string) error {
	uid, err := h.uid(name)
	if err != nil {
		return err
	}
	_ = h.run(ctx, "loginctl", "terminate-user", name) // a user without a session makes loginctl fail, which is no reason to stop
	deadline := time.Now().Add(stationEndWait)
	for {
		left, err := hostchange.ProcessesOf(h.path("/proc"), uid)
		if err != nil {
			return fmt.Errorf("read the processes of %s: %w", name, err)
		}
		if len(left) == 0 {
			return nil
		}
		if !time.Now().Before(deadline) {
			return fmt.Errorf("%d processes of %s still run, for example %s (PID %d)", len(left), name, left[0].Name, left[0].PID)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(stationEndPoll):
		}
	}
}

// uid reads the user id of an account from the user file below the root.
func (h Host) uid(name string) (int, error) {
	data, err := os.ReadFile(h.path("/etc/passwd"))
	if err != nil {
		return 0, err
	}
	for _, line := range strings.Split(string(data), "\n") {
		if f := strings.Split(line, ":"); len(f) > 2 && f[0] == name {
			return strconv.Atoi(f[2])
		}
	}
	return 0, fmt.Errorf("%s is not in /etc/passwd", name)
}

// accountNames reads the user and group names. Without purge a missing file means no account to remove.
func (h Host) accountNames(purge bool) (users, groups map[string]bool, err error) {
	for _, file := range []struct {
		path string
		out  *map[string]bool
	}{{"/etc/passwd", &users}, {"/etc/group", &groups}} {
		names, err := h.names(file.path)
		if err != nil && (purge || !errors.Is(err, fs.ErrNotExist)) {
			return nil, nil, err
		}
		*file.out = names
	}
	return users, groups, nil
}

func (h Host) dropGroup(ctx context.Context, name string) error {
	if now, err := h.names("/etc/group"); err != nil || !now[name] {
		return err
	}
	return h.run(ctx, "groupdel", name)
}

// removesDeployAccount reports whether the plan deletes the user or group qhost-deploy.
func (p Plan) removesDeployAccount() bool {
	for _, s := range p.Steps {
		if strings.HasPrefix(s.Command, "userdel "+deployService) || strings.HasPrefix(s.Command, "groupdel "+deployService+" ") {
			return true
		}
	}
	return false
}

// purgedAccounts names the accounts a purge deletes.
func purgedAccounts(deploy bool) string {
	if deploy {
		return "the system users qhost and qhost-deploy and the group qhost"
	}
	return "the system user qhost and the group qhost"
}
