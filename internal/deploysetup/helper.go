package deploysetup

import (
	"context"
	"path"

	"github.com/castrowithcee/qatlas-host/packaging"
)

// The units of the root helper. The socket is the only one that is enabled; it starts an instance of the template
// for each connection.
const (
	HelperSocket          = "qhost-helper.socket"
	helperServiceTemplate = "qhost-helper@.service"
)

// HelperSocketPath and HelperTemplatePath are the installed units of the root helper on the host.
func HelperSocketPath() string   { return path.Join(path.Dir(UnitPath()), HelperSocket) }
func HelperTemplatePath() string { return path.Join(path.Dir(UnitPath()), helperServiceTemplate) }

// PlanHelper returns the steps that bring the units of the root helper to this program: write each unit that is
// missing or differs, reload systemd, enable and start the socket, and restart it when its unit changed, because a
// running socket keeps its old settings. The helper belongs to every host, so nothing but the units decides.
func (h Host) PlanHelper(ctx context.Context) (Plan, error) {
	plan := Plan{sentence: "Set up the root helper: a socket that only root and the user qhost may connect to, which starts " +
		"one locked-down helper process as root for each connection to read the logins and SSH key fingerprints of the host."}
	add := func(command string, do func(ctx context.Context) error) {
		plan.Steps = append(plan.Steps, Step{Command: command, do: do})
	}
	changed := false
	for _, u := range []struct {
		path string
		want []byte
	}{{HelperTemplatePath(), packaging.HelperServiceUnit}, {HelperSocketPath(), packaging.HelperSocketUnit}} {
		if h.differs(u.path, u.want) {
			changed = true
			add("write "+u.path+" (mode 0644)", func(context.Context) error { return h.write(u.path, u.want) })
		}
	}
	if changed {
		add("systemctl daemon-reload", func(ctx context.Context) error { return h.run(ctx, "systemctl", "daemon-reload") })
	}
	enabled := h.run(ctx, "systemctl", "is-enabled", "--quiet", HelperSocket) == nil
	active := h.run(ctx, "systemctl", "is-active", "--quiet", HelperSocket) == nil
	if changed || !enabled || !active {
		add("systemctl enable --now "+HelperSocket, func(ctx context.Context) error {
			return h.run(ctx, "systemctl", "enable", "--now", HelperSocket)
		})
	}
	if active && changed {
		add("systemctl restart "+HelperSocket, func(ctx context.Context) error {
			return h.run(ctx, "systemctl", "restart", HelperSocket)
		})
	}
	return plan, nil
}

// RefreshHelper carries out PlanHelper. An update calls it from the newly installed program, which alone knows
// the units of its release; it changes nothing on a host that is current.
func (h Host) RefreshHelper(ctx context.Context) error {
	plan, err := h.PlanHelper(ctx)
	if err != nil {
		return err
	}
	return plan.Apply(ctx)
}
