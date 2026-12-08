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

// reportSELinux sets the permanent SELinux rules of the qhost paths and brings their labels to them, where SELinux
// is active, and names the commands it ran. It runs after every update, after the transitions, so that a path a
// transition made, such as the home of the control station account, gets its label, and an earlier release needs
// no step of its own. A failure is a warning: the doctor names what is missing and repairs it.
func reportSELinux(ctx context.Context, root string, w io.Writer) {
	h := selinuxAt(root)
	_, problems, err := h.Check(selinux.PathRules)
	if err == nil {
		plan := h.Plan(problems)
		if err = plan.Apply(ctx); err == nil && !plan.Empty() {
			_, _ = fmt.Fprintf(w, "selinux: %s\n", strings.Join(plan.Commands(), "; "))
		}
	}
	if err != nil {
		_, _ = fmt.Fprintf(w, "warning: set the SELinux labels of the qhost paths: %v; 'sudo qhost doctor' names what is missing\n", err)
	}
}
