package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/selinux"
)

// labelStackFolder gives a stack folder, where SELinux is active, the permanent rule of the type that containers
// confined by SELinux need for what they bind from it, relabels the folder where its labels differ, and names the
// commands on notice. Stack folders are real host paths, so selinuxSetup is used as it is. The caller shows a failure
// as a warning: the folder is bound all the same, and 'qhost doctor' names and repairs what is missing.
func labelStackFolder(ctx context.Context, dir string, notice io.Writer) error {
	h := selinuxSetup
	_, problems, err := h.Check([]selinux.Rule{selinux.StackFolderRule(dir)})
	if err != nil {
		return err
	}
	plan := h.Plan(problems)
	if err := plan.Apply(ctx); err != nil {
		return err
	}
	if !plan.Empty() {
		_, _ = fmt.Fprintf(notice, "Set the SELinux label of the stack folder: %s.\n", strings.Join(plan.Commands(), "; "))
	}
	return nil
}

// activeSELinuxMode is the mode of SELinux where it is active, in which grant labels a stack folder; empty where it
// is not, or where its mode cannot be read.
func activeSELinuxMode() string {
	if mode, err := selinuxSetup.Mode(); err == nil && mode.Active() {
		return string(mode)
	}
	return ""
}

// stackFolderSELinuxLines is the line of the preview that says what labelStackFolder does; none where SELinux is
// not active.
func stackFolderSELinuxLines(dir string) []string {
	mode := activeSELinuxMode()
	if mode == "" {
		return nil
	}
	return []string{fmt.Sprintf("SELinux is %s: %s gets the permanent label rule of the type container_file_t "+
		"(semanage fcontext) and restorecon relabels it where its labels differ, so that containers confined by SELinux "+
		"may use the folders they bind; the mode of SELinux stays as it is.", mode, dir)}
}
