package doctor

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/selinux"
)

const areaSELinux = "SELinux"

// registerSELinux shows the mode of SELinux where it is active and reports every rule for a qhost path that the host
// lacks or whose labels differ, with the repair through semanage and restorecon. Without SELinux it has no finding.
func registerSELinux(reg *kit.Registry, env Env) error {
	return register(reg, kit.Check{ID: "selinux", Title: "SELinux labels of the qhost paths", Area: areaSELinux,
		Run: func(context.Context) ([]kit.Finding, error) { return env.checkSELinux(selinux.PathRules) }})
}

func (e Env) selinuxHost() selinux.Host {
	h := e.SELinux
	h.Root = e.Root
	return h
}

func (e Env) checkSELinux(rules []selinux.Rule) ([]kit.Finding, error) {
	h := e.selinuxHost()
	mode, problems, err := h.Check(rules)
	switch {
	case errors.Is(err, fs.ErrPermission) && !e.isRoot():
		return []kit.Finding{{Severity: kit.SeverityUnchecked, Subject: "SELinux labels", Reason: NoRootReason}}, nil
	case err != nil:
		return nil, err
	case !mode.Active():
		return nil, nil
	}
	out := []kit.Finding{{ID: "selinux.mode", Severity: kit.SeverityInfo, Subject: "SELinux", Cause: modeText(mode)}}
	slugs := slugger{"mode": true}
	for _, p := range problems {
		out = append(out, selinuxFinding(h, mode, p, slugs.of(p.Rule.Path)))
	}
	return out, nil
}

func modeText(mode selinux.Mode) string {
	if mode == selinux.Enforcing {
		return "SELinux enforces its policy (enforcing); qhost keeps the labels of its paths so that it works with it"
	}
	return "SELinux runs in permissive mode: it logs what its policy would deny but denies nothing; qhost keeps the " +
		"labels of its paths so that it works once SELinux enforces"
}

func selinuxFinding(h selinux.Host, mode selinux.Mode, p selinux.Problem, slug string) kit.Finding {
	r := p.Rule
	f := kit.Finding{ID: "selinux." + slug, Severity: kit.SeverityWarning, Subject: r.Path}
	var causes []string
	if len(p.Wrong) > 0 {
		if mode == selinux.Enforcing {
			f.Severity = kit.SeverityError
		}
		wrong := make([]string, len(p.Wrong))
		for i, l := range p.Wrong {
			wrong[i] = fmt.Sprintf("%s (%s)", l.Path, cmp.Or(l.Type, "no label"))
		}
		causes = append(causes, fmt.Sprintf("these entries do not carry the SELinux type %s, so SELinux denies what needs it (%s): %s",
			r.Type, r.Need, strings.Join(wrong, ", ")))
	}
	if p.RuleMissing() {
		causes = append(causes, fmt.Sprintf("the permanent rule that gives %s the type %s is missing, so a relabel of the file "+
			"system, such as after a restore, would take the type away again", r.Path, r.Type))
	}
	f.Cause = strings.Join(causes, "; ")
	f.NextStep = "Run 'sudo qhost doctor --fix', which sets the rule and the labels. It changes labels only and leaves SELinux enforcing."
	if p.RuleMissing() {
		f.NextStep += " It needs semanage, which comes with the package policycoreutils-python-utils."
	}
	plan := h.Plan([]selinux.Problem{p})
	f.Repair = &kit.Repair{
		Summary:   "Set the permanent SELinux rule for " + r.Path + " and bring its labels to it",
		Display:   plan.Commands(),
		NeedsRoot: true,
		Run: func(ctx context.Context) error {
			_, now, err := h.Check([]selinux.Rule{r})
			if err != nil {
				return err
			}
			return h.Plan(now).Apply(ctx)
		},
	}
	return f
}
