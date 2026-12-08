package selinux

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// Rule is a permanent file-context rule and the tree it labels.
type Rule struct {
	// Pattern is the regular expression of the rule as semanage takes it; it matches the whole path.
	Pattern string
	// Path is the tree the rule labels; it need not exist yet.
	Path string
	// Type is the SELinux type of every entry of the tree.
	Type string
	// Need says in plain words who needs the label, for the findings of the doctor.
	Need string
}

// TreeRule is the rule that gives the folder p and everything below it the type typ.
func TreeRule(p, typ, need string) Rule {
	return Rule{Pattern: regexp.QuoteMeta(p) + "(/.*)?", Path: p, Type: typ, Need: need}
}

// PathRules are the rules for the paths of qhost itself. The services run unconfined (unconfined_service_t),
// because systemd starts the program with its default type bin_t, and the administrator runs it unconfined too, so
// the default types of every other path serve them. Only sshd is confined: it reads the key file of the account of
// the control stations, whose home lies in /var/lib, and the policy lets it read keys only under the type of an SSH
// folder in a home, as the policy itself sets for other accounts with a home in /var/lib.
var PathRules = []Rule{
	TreeRule(path.Dir(control.StationKeysFile), "ssh_home_t", "sshd reads the keys of the control stations there"),
}

// Label is an entry of a tree with the type it carries; empty means it has no label.
type Label struct{ Path, Type string }

// Problem is a rule the host does not have, or whose tree carries other types.
type Problem struct {
	Rule Rule
	// RuleType is the type of the local rule with the pattern of Rule; empty means there is none.
	RuleType string
	// Wrong are the entries of the tree whose type is not the one of Rule, in the order of the tree.
	Wrong []Label
}

// RuleMissing reports whether semanage has to add or change the rule.
func (p Problem) RuleMissing() bool { return p.RuleType != p.Rule.Type }

// Check returns the mode of SELinux and, where it is active, the rules the host lacks or whose trees carry other
// labels, in the order of rules. Where SELinux is not active it reads nothing more.
func (h Host) Check(rules []Rule) (Mode, []Problem, error) {
	mode, err := h.Mode()
	if err != nil || !mode.Active() {
		return mode, nil, err
	}
	local, err := h.localTypes()
	if err != nil {
		return mode, nil, err
	}
	var out []Problem
	for _, r := range rules {
		wrong, err := h.wrongLabels(r)
		if err != nil {
			return mode, nil, err
		}
		if p := (Problem{Rule: r, RuleType: local[r.Pattern], Wrong: wrong}); p.RuleMissing() || len(wrong) > 0 {
			out = append(out, p)
		}
	}
	return mode, out, nil
}

// wrongLabels walks the tree of the rule without following links; a tree that does not exist has none.
func (h Host) wrongLabels(r Rule) ([]Label, error) {
	var out []Label
	err := filepath.WalkDir(h.path(r.Path), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d == nil && errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		got, err := h.label(p)
		if err != nil {
			return err
		}
		if t := contextType(got); t != r.Type {
			out = append(out, Label{Path: h.hostPath(p), Type: t})
		}
		return nil
	})
	return out, err
}

// Plan is the commands that bring the host to the rules.
type Plan struct {
	host     Host
	commands [][]string
}

// Plan returns the commands for the problems: semanage adds or changes each rule that is missing, then restorecon
// relabels each tree with an entry of another type. restorecon changes the type only, as the rule asks.
func (h Host) Plan(problems []Problem) Plan {
	plan := Plan{host: h}
	for _, p := range problems {
		switch {
		case p.RuleType == "":
			plan.commands = append(plan.commands, []string{"semanage", "fcontext", "--add", "--type", p.Rule.Type, p.Rule.Pattern})
		case p.RuleMissing():
			plan.commands = append(plan.commands, []string{"semanage", "fcontext", "--modify", "--type", p.Rule.Type, p.Rule.Pattern})
		}
	}
	for _, p := range problems {
		if len(p.Wrong) > 0 {
			plan.commands = append(plan.commands, []string{"restorecon", "-R", p.Rule.Path})
		}
	}
	return plan
}

// Empty reports whether nothing is to do.
func (p Plan) Empty() bool { return len(p.commands) == 0 }

// Commands returns the exact commands, in order, as shown to the person.
func (p Plan) Commands() []string {
	out := make([]string, len(p.commands))
	for i, c := range p.commands {
		out[i] = display(c)
	}
	return out
}

// Apply runs the commands in order and stops at the first failure.
func (p Plan) Apply(ctx context.Context) error {
	for _, c := range p.commands {
		err := p.host.run(ctx, c[0], c[1:]...)
		if errors.Is(err, exec.ErrNotFound) {
			return fmt.Errorf("%s: %s is not installed: %w", display(c), c[0], err)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", display(c), err)
		}
	}
	return nil
}

var plainWord = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

func display(argv []string) string {
	parts := make([]string, len(argv))
	for i, a := range argv {
		if plainWord.MatchString(a) {
			parts[i] = a
		} else {
			parts[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		}
	}
	return strings.Join(parts, " ")
}
