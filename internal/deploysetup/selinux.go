package deploysetup

import (
	"context"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/selinux"
)

// planBeforeStart adds what the deploy service of the instance needs before it starts: its folders and, where
// SELinux is active, the policy module of qhost, without which SELinux denies the service, which runs with
// NoNewPrivileges, the start of the docker client. Whether the module is installed cannot always be told, for example
// without root; that is a warning of the plan, and 'qhost doctor' names it.
func (h Host) planBeforeStart(ctx context.Context, plan *Plan, instance string) error {
	if err := h.planFolders(ctx, plan, instance); err != nil {
		return err
	}
	s := h.SELinux
	s.Root = h.Root
	module, err := s.PlanModule(selinux.QhostModule)
	if err != nil {
		plan.Warnings = append(plan.Warnings, "it cannot be told whether the SELinux policy module of qhost is installed: "+err.Error())
		return nil
	}
	if !module.Empty() {
		plan.Steps = append(plan.Steps, Step{Command: strings.Join(module.Commands(), "; "), do: module.Apply})
	}
	return nil
}
