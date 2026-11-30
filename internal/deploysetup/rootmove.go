package deploysetup

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// stateDir is the state directory of the deploy service.
const stateDir = "/var/lib/qhost-deploy"

// HasAccountSetup reports whether the host runs the deploy service in the setup of earlier releases: the service
// is set up and the system user or group qhost-deploy still exists. The group counts too, so that a run that
// stopped between userdel and groupdel is repeated. A host without the deploy service has none.
func (h Host) HasAccountSetup() (bool, error) {
	if !Installed(h.Root) {
		return false, nil
	}
	accounts, err := h.readAccounts()
	if err != nil {
		return false, err
	}
	groups, err := h.readGroupDB()
	if err != nil {
		return false, err
	}
	_, hasUser := accounts[Service]
	_, hasGroup := groups[Service]
	return hasUser || hasGroup, nil
}

// MoveToRootPaths are the host paths MoveToRoot changes: the two channel rules with their contents, and the state
// below which it changes only owners.
func MoveToRootPaths() (paths, metadata []string) {
	return []string{tmpfilesConf, HookTmpfilesConf}, []string{stateDir}
}

// MoveToRoot brings the setup of earlier releases to the one where the deploy service runs as root: it rewrites
// the channel rule, hands the state to root and gives the marker folder of the system instance to the group of the
// receiver where the receiver is set up. The user and group qhost-deploy stay for RemoveOldAccount. It neither
// reloads systemd nor restarts the service, so it also runs in the start step of the unit. Each step is written to
// report before it runs. Every step is safe to repeat, so after a failure a repeated call continues; the first
// failure stops the rest, which stays as it is. Files in the stack folders are not touched.
func (h Host) MoveToRoot(ctx context.Context, report io.Writer) error {
	if err := h.checkRootUnit(); err != nil {
		return err
	}
	plan, err := h.movePlan()
	if err != nil {
		return err
	}
	return plan.runReported(ctx, report)
}

// UndoMoveToRoot applies the channel rules again after a rollback has put their files back, so that the folders
// they describe get their earlier owners again. A rule file that is not there is left out.
func (h Host) UndoMoveToRoot(ctx context.Context, report io.Writer) error {
	for _, conf := range []string{tmpfilesConf, HookTmpfilesConf} {
		if !h.exists(conf) {
			continue
		}
		_, _ = fmt.Fprintf(report, "deploy service to root, taken back: systemd-tmpfiles --create %s\n", conf)
		if err := h.run(ctx, "systemd-tmpfiles", "--create", conf); err != nil {
			return fmt.Errorf("systemd-tmpfiles --create %s: %w", conf, err)
		}
	}
	return nil
}

// RemoveOldAccount removes the user and group qhost-deploy that the setup of earlier releases left, once the deploy
// service runs as root: it reloads systemd, restarts the service if it runs and removes them only if the service is
// active afterwards, so that a service that does not start as root keeps the way back to the earlier setup. A host
// without that account, or one whose channel rule is not the one of the move yet, has nothing to do. Each step is
// written to report before it runs.
func (h Host) RemoveOldAccount(ctx context.Context, report io.Writer) error {
	if left, err := h.oldAccountLeft(); err != nil || !left {
		return err
	}
	if err := (Plan{Steps: h.restartSteps()}).runReported(ctx, report); err != nil {
		return err
	}
	if err := h.run(ctx, "systemctl", "is-active", "--quiet", Service); err != nil {
		_, _ = fmt.Fprintf(report, "deploy service to root: %s is not active, so the user and group %s stay until it has started as root\n",
			Service, Service)
		return nil
	}
	return (Plan{Steps: h.accountSteps()}).runReported(ctx, report)
}

// RemoveOldAccountAfterStart is RemoveOldAccount for the step after the start of the deploy service, whose main
// process is mainPID: it neither reloads systemd nor restarts the service, which has just started, and removes the
// user and group only if that process runs as root. A repeat, or a host without them, has nothing to do.
func (h Host) RemoveOldAccountAfterStart(ctx context.Context, report io.Writer, mainPID string) error {
	if left, err := h.oldAccountLeft(); err != nil || !left {
		return err
	}
	if !h.runsAsRoot(mainPID) {
		_, _ = fmt.Fprintf(report, "deploy service to root: the main process %q of %s does not run as root, so the user and group %s stay\n",
			mainPID, Service, Service)
		return nil
	}
	return (Plan{Steps: h.accountSteps()}).runReported(ctx, report)
}

// oldAccountLeft reports whether the user or group qhost-deploy is left after the move to root, whose channel rule
// is in place, with a deploy unit that runs as root.
func (h Host) oldAccountLeft() (bool, error) {
	old, err := h.HasAccountSetup()
	if err != nil || !old || !h.ChannelRuleCurrent() {
		return false, err
	}
	return true, h.checkRootUnit()
}

// runsAsRoot reports whether the process pid exists and runs with the real and effective user root.
func (h Host) runsAsRoot(pid string) bool {
	if n, err := strconv.Atoi(pid); err != nil || n <= 0 {
		return false
	}
	data, err := os.ReadFile(h.path("/proc/" + pid + "/status"))
	if err != nil {
		return false
	}
	for _, l := range strings.Split(string(data), "\n") {
		if f := strings.Fields(l); len(f) >= 3 && f[0] == "Uid:" {
			return f[1] == "0" && f[2] == "0"
		}
	}
	return false
}

// checkRootUnit refuses an installed deploy unit that still runs as the account: a restart would fail as a user
// that is about to go.
func (h Host) checkRootUnit() error {
	unit, err := os.ReadFile(h.path(UnitPath()))
	if err != nil {
		return fmt.Errorf("read %s: %w", UnitPath(), err)
	}
	if err := ValidateDeployUnit(unit); err != nil {
		return fmt.Errorf("the installed deploy unit %s is not the one that runs as root: %w", UnitPath(), err)
	}
	return nil
}

func (p Plan) runReported(ctx context.Context, report io.Writer) error {
	for _, s := range p.Steps {
		_, _ = fmt.Fprintf(report, "deploy service to root: %s\n", s.Command)
		if err := s.do(ctx); err != nil {
			return fmt.Errorf("%s: %w", s.Command, err)
		}
	}
	return nil
}

// rootMovePlan is the whole move for a setup that repairs the host: the move, the restart and the removal of the
// account.
func (h Host) rootMovePlan() (Plan, error) {
	plan, err := h.movePlan()
	if err != nil {
		return Plan{}, err
	}
	plan.Steps = append(append(plan.Steps, h.restartSteps()...), h.accountSteps()...)
	return plan, nil
}

func (h Host) movePlan() (Plan, error) {
	var plan Plan
	add := func(command string, do func(ctx context.Context) error) {
		plan.Steps = append(plan.Steps, Step{Command: command, do: do})
	}
	writeRule := func(conf string, rule []byte) {
		if h.differs(conf, rule) {
			add("write "+conf+" (mode 0644): "+strings.ReplaceAll(strings.TrimSpace(string(rule)), "\n", "; "),
				func(context.Context) error { return h.write(conf, rule) })
		}
		// Always: a repeat after a failed tmpfiles run must still apply the rule that is written already.
		plan.Steps = append(plan.Steps, h.command("systemd-tmpfiles", "--create", conf))
	}

	ep := control.DeployEndpoint()
	writeRule(tmpfilesConf, tmpfilesRule(ep.Dir, ep.ServiceUser, ep.Group))

	if info, err := os.Lstat(h.path(stateDir)); err == nil && info.IsDir() {
		add("chown "+stateDir+" and its content to root, links not followed", func(context.Context) error {
			return h.chownTree(h.path(stateDir))
		})
	}

	if HookInstalled(h.Root) {
		groups, err := h.readGroupDB()
		if err != nil {
			return Plan{}, err
		}
		accounts, err := h.readAccounts()
		if err != nil {
			return Plan{}, err
		}
		rule, _, err := h.hookRule(groups, accounts)
		if err != nil {
			return Plan{}, err
		}
		writeRule(HookTmpfilesConf, rule)
	}
	return plan, nil
}

func (h Host) command(name string, args ...string) Step {
	return Step{Command: name + " " + strings.Join(args, " "), do: func(ctx context.Context) error { return h.run(ctx, name, args...) }}
}

func (h Host) restartSteps() []Step {
	return []Step{h.command("systemctl", "daemon-reload"), h.command("systemctl", "try-restart", Service)}
}

func (h Host) accountSteps() []Step {
	return []Step{
		{Command: "userdel " + Service, do: func(ctx context.Context) error {
			if accounts, err := h.readAccounts(); err != nil || !hasKey(accounts, Service) {
				return err
			}
			return h.run(ctx, "userdel", Service)
		}},
		{Command: "groupdel " + Service + " if userdel did not remove it", do: func(ctx context.Context) error {
			if groups, err := h.readGroupDB(); err != nil || !hasKey(groups, Service) {
				return err
			}
			return h.run(ctx, "groupdel", Service)
		}},
	}
}

func hasKey[V any](m map[string]V, k string) bool {
	_, ok := m[k]
	return ok
}

// chownTree gives root and everything below it to root and group 0. It changes links themselves and descends
// into no linked folder; modes stay.
func (h Host) chownTree(root string) error {
	return filepath.WalkDir(root, func(p string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return h.chown(p, 0, 0)
	})
}
