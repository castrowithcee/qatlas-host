package uninstall

import (
	"context"

	"github.com/castrowithcee/qatlas-host/internal/selinux"
)

// planSELinux removes what qhost added to SELinux that serves only itself: the rule of the folder of the socket for
// the proxy and the policy module. A state that cannot be read leaves both, so that it never stops the removal.
func (h Host) planSELinux(plan *Plan) {
	s := selinux.Host{Root: h.Root, Run: h.run}
	for _, part := range []func() (selinux.Plan, error){
		func() (selinux.Plan, error) { return s.PlanDrop(selinux.ProxyRules) },
		func() (selinux.Plan, error) { return s.PlanRemoveModule(selinux.QhostModule) },
	} {
		change, err := part()
		if err != nil || change.Empty() {
			continue
		}
		plan.SELinux = true
		for _, command := range change.Commands() {
			plan.Steps = append(plan.Steps, Step{Command: command, do: func(ctx context.Context) error { return change.Apply(ctx) }})
		}
	}
}

func (p Plan) seLinuxSentence() string {
	if !p.SELinux {
		return ""
	}
	return " The SELinux policy module qhost and the SELinux rule of /run/qhost-traefik are removed; the rules of the stack folders stay."
}
