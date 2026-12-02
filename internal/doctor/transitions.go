package doctor

import (
	"context"
	"fmt"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
)

const areaTransitions = "transitions"

// registerTransitions reports every transition of the register that the host does not have yet, one finding each.
// Whether a step is done reads state that only root may read, so the check needs root.
func registerTransitions(reg *kit.Registry, env Env) error {
	return register(reg, kit.Check{
		ID: "transitions", Title: "transitions of this release", Area: areaTransitions, NeedsRoot: true,
		Run: func(ctx context.Context) ([]kit.Finding, error) {
			var out []kit.Finding
			for _, t := range env.Transitions {
				done, err := t.Done(ctx, env.Root)
				switch {
				case err != nil:
					out = append(out, kit.Finding{ID: "transitions." + t.Name, Severity: kit.SeverityError, Subject: "transition " + t.Name,
						Cause:    fmt.Sprintf("it cannot be told whether the host has this transition: %v", err),
						NextStep: "Fix the cause named here, then run 'qhost doctor' again."})
				case !done:
					next := "Run 'sudo qhost update migrate'."
					if t.StartOnly {
						next = "Restart the deploy service, which runs this transition in its start step: 'sudo systemctl restart " + deploysetup.Service + "'."
					}
					out = append(out, kit.Finding{ID: "transitions." + t.Name, Severity: kit.SeverityError, Subject: "transition " + t.Name,
						Cause:    "the host has not had this transition of the installed release yet",
						NextStep: next, Repair: env.transitionRepair(t)})
				}
			}
			return out, nil
		},
	})
}
