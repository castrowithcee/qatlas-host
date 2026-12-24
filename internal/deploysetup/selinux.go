package deploysetup

import (
	"context"
	"errors"
	"os/exec"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/hookservice"
	"github.com/castrowithcee/qatlas-host/internal/selinux"
)

// planBeforeStart adds what the deploy service of the instance needs before it starts: its folders and, where
// SELinux is active, the policy module of qhost, without which SELinux denies the service, which runs with
// NoNewPrivileges, the start of the docker client. Whether the module is installed cannot always be told, for example
// without root; that is a warning of the plan, and 'qhost doctor' names it.
func (h Host) planBeforeStart(ctx context.Context, plan *Plan, instance string) error {
	if instance == hookservice.SystemInstance {
		h.planProxyRule(plan)
	}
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

// planProxyRule adds the SELinux rule of the folder of the socket for the proxy, before the folder is made, so that
// it gets the type. A host without semanage is set up all the same: only routes from labels are missing there, and
// 'qhost doctor' names the rule.
func (h Host) planProxyRule(plan *Plan) {
	s := h.SELinux
	s.Root = h.Root
	_, problems, err := s.Check(selinux.ProxyRules)
	// What cannot be read here also keeps the module below from being told, which warns.
	if err != nil {
		return
	}
	if rule := s.Plan(problems); !rule.Empty() {
		plan.Steps = append(plan.Steps, Step{Command: strings.Join(rule.Commands(), "; "), do: func(ctx context.Context) error {
			if err := rule.Apply(ctx); !errors.Is(err, exec.ErrNotFound) {
				return err
			}
			return nil
		}})
	}
}
