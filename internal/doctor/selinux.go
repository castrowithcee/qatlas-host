package doctor

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/selinux"
)

const areaSELinux = "SELinux"

// shownLabels is how many entries with another type a finding names.
const shownLabels = 5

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
	if f, err := e.moduleFinding(h, mode); err != nil {
		return nil, err
	} else if f != nil {
		out = append(out, *f)
	}
	slugs := slugger{"mode": true, "module": true}
	for _, p := range problems {
		out = append(out, selinuxFinding(h, mode, p, "selinux."+slugs.of(p.Rule.Path)))
	}
	return out, nil
}

// moduleFinding reports the policy module of qhost where a deploy service is set up and the module is missing or
// differs from the one of this release; a host without a deploy service starts no docker client and needs none.
func (e Env) moduleFinding(h selinux.Host, mode selinux.Mode) (*kit.Finding, error) {
	if instances, _ := deploysetup.Instances(e.Root); !e.deploySetUp() && len(instances) == 0 {
		return nil, nil
	}
	m := selinux.QhostModule
	subject := "SELinux policy module " + m.Name
	_, current, err := h.CheckModule(m)
	switch {
	case errors.Is(err, fs.ErrPermission) && !e.isRoot():
		return &kit.Finding{ID: "selinux.module", Severity: kit.SeverityUnchecked, Subject: subject, Reason: NoRootReason}, nil
	case err != nil:
		return nil, err
	case current:
		return nil, nil
	}
	severity := kit.SeverityWarning
	if mode == selinux.Enforcing {
		severity = kit.SeverityError
	}
	plan := h.ModulePlan(m)
	return &kit.Finding{ID: "selinux.module", Severity: severity, Subject: subject,
		Cause: "the module is missing or differs from the one of this release; without it SELinux denies the deploy services, " +
			"which run with NoNewPrivileges, the move of the docker client into container_runtime_t, and the reverse proxy the " +
			"connection to the socket through which it reads the labels of the stacks; the audit log shows both",
		NextStep: "Run 'sudo qhost doctor selinux.module', which installs the module with semodule. It grants these two things alone and leaves SELinux enforcing.",
		Repair: &kit.Repair{Summary: "Install the SELinux policy module " + m.Name + " of this release", Display: plan.Commands(),
			NeedsRoot: true, Run: plan.Apply}}, nil
}

func modeText(mode selinux.Mode) string {
	if mode == selinux.Enforcing {
		return "SELinux enforces its policy (enforcing); qhost keeps the labels of its paths so that it works with it"
	}
	return "SELinux runs in permissive mode: it logs what its policy would deny but denies nothing; qhost keeps the " +
		"labels of its paths so that it works once SELinux enforces"
}

// checkFolderSELinux reports the bound stack folders of the engine whose rule or labels differ from the type that
// containers confined by SELinux need. Without SELinux it has no finding; its mode is shown by the check selinux.
func (e Env) checkFolderSELinux(sc folderScope) ([]kit.Finding, error) {
	var rules []selinux.Rule
	for _, dir := range e.bound(sc) {
		rules = append(rules, selinux.StackFolderRule(dir))
	}
	h := e.selinuxHost()
	mode, problems, err := h.Check(rules)
	if err != nil {
		return nil, err
	}
	var out []kit.Finding
	slugs := slugger{}
	for _, p := range problems {
		out = append(out, selinuxFinding(h, mode, p, sc.id+"-selinux."+slugs.of(p.Rule.Path)))
	}
	return out, nil
}

func selinuxFinding(h selinux.Host, mode selinux.Mode, p selinux.Problem, id string) kit.Finding {
	r := p.Rule
	f := kit.Finding{ID: id, Severity: kit.SeverityWarning, Subject: r.Path}
	var causes []string
	if len(p.Wrong) > 0 {
		if mode == selinux.Enforcing {
			f.Severity = kit.SeverityError
		}
		var wrong []string
		for _, l := range p.Wrong[:min(len(p.Wrong), shownLabels)] {
			wrong = append(wrong, fmt.Sprintf("%s (%s)", l.Path, cmp.Or(l.Type, "no label")))
		}
		if more := len(p.Wrong) - shownLabels; more > 0 {
			wrong = append(wrong, fmt.Sprintf("and %d more", more))
		}
		causes = append(causes, fmt.Sprintf("these entries do not carry the SELinux type %s, so SELinux denies the access "+
			"where its policy confines the program that needs it (%s): %s", r.Type, r.Need, strings.Join(wrong, ", ")))
	}
	if p.RuleMissing() {
		causes = append(causes, fmt.Sprintf("the permanent rule that gives %s the type %s is missing, so a relabel of the file "+
			"system, such as after a restore, would take the type away again", r.Path, r.Type))
	}
	f.Cause = strings.Join(causes, "; ")
	f.NextStep = "Run 'sudo qhost doctor " + id + "', which sets the rule and the labels. It changes labels only and leaves SELinux enforcing."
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
