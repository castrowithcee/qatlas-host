package doctor

import (
	"context"
	"errors"
	"fmt"
	"strings"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// maxNamed bounds the containers a finding names; the others are counted.
const maxNamed = 5

// registerDeployLimits checks the limits of the running containers of the deploy service of the system engine.
func registerDeployLimits(reg *kit.Registry, env Env) error {
	if !env.deploySetUp() {
		return nil
	}
	return register(reg, env.limitsCheck("deploy-limits", "limits of the running containers of the deploy service", areaDeploy, TargetDeploy))
}

// limitsCheck asks the deploy service for the assessment of its containers (container.limits), as root or not, since
// the service alone reads its runtime database. A container near a limit is a warning of its own with the
// suggested limit, the containers without a limit for memory or processes are one info finding, the lowest
// level, because most compose files set none. An older service without the command, a service that does not run
// and one without a usable runtime database leave the check unchecked, with the reason.
func (e Env) limitsCheck(id, title, area, target string) kit.Check {
	return kit.Check{ID: id, Title: title, Area: area, Run: func(ctx context.Context) ([]kit.Finding, error) {
		if e.Ask == nil {
			return unchecked(title, NoServiceReason), nil
		}
		var res control.ContainerLimitsResult
		reason, err := e.ask(ctx, target, control.ContainerLimitsCommand, &res)
		var ce *control.Error
		switch {
		case errors.As(err, &ce) && ce.Code == control.CodeNoMetrics:
			return unchecked(title, ce.Message), nil
		case err != nil:
			return nil, err
		case reason != "":
			return unchecked(title, reason), nil
		}
		return limitFindings(id, res), nil
	}}
}

func limitFindings(id string, res control.ContainerLimitsResult) []kit.Finding {
	var out []kit.Finding
	var unlimited []string
	slugs := slugger{}
	for _, c := range res.Containers {
		name := c.Stack + "/" + c.Name
		for _, n := range c.Near {
			out = append(out, kit.Finding{ID: id + "." + slugs.of(name+" "+n.Resource), Severity: kit.SeverityWarning,
				Subject: name + " " + n.Resource, Cause: n.Detail, NextStep: "Raise the limit: " + n.Suggestion.Text + "."})
		}
		if len(c.Missing) > 0 {
			names := make([]string, len(c.Missing))
			for i, m := range c.Missing {
				names[i] = m.Resource
			}
			unlimited = append(unlimited, fmt.Sprintf("%s (%s)", name, strings.Join(names, " and ")))
		}
	}
	if len(unlimited) > 0 {
		out = append(out, kit.Finding{ID: id + ".missing", Severity: kit.SeverityInfo, Subject: "containers without a limit",
			Cause:    fmt.Sprintf("%d running containers have no limit for memory or processes: %s", len(unlimited), named(unlimited)),
			NextStep: "Set limits in their compose files; 'qhost stack check' names a limit from the history of each container."})
	}
	return out
}

// named lists the first maxNamed names and counts the rest.
func named(list []string) string {
	if len(list) <= maxNamed {
		return strings.Join(list, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(list[:maxNamed], ", "), len(list)-maxNamed)
}
