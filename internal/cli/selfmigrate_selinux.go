package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/selinux"
)

// selinuxSetup is the SELinux of the host; tests replace it. Root is set per run.
var selinuxSetup selinux.Host

func selinuxAt(root string) selinux.Host {
	h := selinuxSetup
	h.Root = root
	return h
}

// reportSELinux installs the policy module of qhost, sets the permanent SELinux rules of the qhost paths and brings
// their labels to them, where SELinux is active, and names the commands it ran. It runs after every update, after the
// transitions, so that a path a transition made, such as the home of the control station account, gets its label, and
// an earlier release needs no step of its own. A failure is a warning: the doctor names what is missing and repairs it.
func reportSELinux(ctx context.Context, root string, w io.Writer) {
	h := selinuxAt(root)
	reportPlan(ctx, w, "install the SELinux policy module of qhost", func() (selinux.Plan, error) { return h.PlanModule(selinux.QhostModule) })
	reportPlan(ctx, w, "set the SELinux labels of the qhost paths", func() (selinux.Plan, error) {
		_, problems, err := h.Check(selinux.PathRules)
		return h.Plan(problems), err
	})
}

// reportPlan applies the plan that plan returns and names its commands on w; a failure is a warning that names what.
func reportPlan(ctx context.Context, w io.Writer, what string, plan func() (selinux.Plan, error)) {
	p, err := plan()
	if err == nil {
		if err = p.Apply(ctx); err == nil && !p.Empty() {
			_, _ = fmt.Fprintf(w, "selinux: %s\n", strings.Join(p.Commands(), "; "))
		}
	}
	if err != nil {
		_, _ = fmt.Fprintf(w, "warning: %s: %v; 'sudo qhost doctor' names what is missing\n", what, err)
	}
}
