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

// PlanHelper returns the steps that bring the units of the root helper to this program, see planSocket.
func (h Host) PlanHelper(ctx context.Context) (Plan, error) {
	return h.planSocket(ctx, "Set up the root helper: a socket that only root and the user qhost may connect to, which starts "+
		"one locked-down helper process as root for each connection to read the logins and SSH key fingerprints of the host.",
		unitFile{HelperTemplatePath(), packaging.HelperServiceUnit}, unitFile{HelperSocketPath(), packaging.HelperSocketUnit}), nil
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

type unitFile struct {
	path string
	want []byte
}

// planSocket returns the steps that bring a socket and the template unit it starts for each connection to this program:
// write each unit that is missing or differs, reload systemd, enable and start the socket, and restart it when a unit
// changed, because a running socket keeps its old settings. Both belong to every host, so nothing but the units decides.
func (h Host) planSocket(ctx context.Context, sentence string, template, socket unitFile) Plan {
	plan := Plan{sentence: sentence}
	add := func(command string, do func(ctx context.Context) error) {
		plan.Steps = append(plan.Steps, Step{Command: command, do: do})
	}
	name := path.Base(socket.path)
	changed := false
	for _, u := range []unitFile{template, socket} {
		if h.differs(u.path, u.want) {
			changed = true
			add("write "+u.path+" (mode 0644)", func(context.Context) error { return h.write(u.path, u.want) })
		}
	}
	if changed {
		add("systemctl daemon-reload", func(ctx context.Context) error { return h.run(ctx, "systemctl", "daemon-reload") })
	}
	enabled := h.run(ctx, "systemctl", "is-enabled", "--quiet", name) == nil
	active := h.run(ctx, "systemctl", "is-active", "--quiet", name) == nil
	if changed || !enabled || !active {
		add("systemctl enable --now "+name, func(ctx context.Context) error { return h.run(ctx, "systemctl", "enable", "--now", name) })
	}
	if active && changed {
		add("systemctl restart "+name, func(ctx context.Context) error { return h.run(ctx, "systemctl", "restart", name) })
	}
	return plan
}
