package selinux

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

// step is one change of a plan: the exact command as shown to the person, and what runs it.
type step struct {
	display string
	run     func(ctx context.Context) error
}

// Plan is the commands that bring the host to the rules and the policy module.
type Plan struct{ steps []step }

// command is the step that runs argv as it is shown.
func (h Host) command(argv ...string) step {
	return step{display: display(argv), run: func(ctx context.Context) error {
		err := h.run(ctx, argv[0], argv[1:]...)
		if errors.Is(err, exec.ErrNotFound) {
			return fmt.Errorf("%s is not installed: %w", argv[0], err)
		}
		return err
	}}
}

// Plan returns the commands for the problems: semanage adds or changes each rule that is missing, then restorecon
// relabels each tree with an entry of another type. restorecon changes the type only, as the rule asks.
func (h Host) Plan(problems []Problem) Plan {
	var plan Plan
	for _, p := range problems {
		switch {
		case p.RuleType == "":
			plan.steps = append(plan.steps, h.command("semanage", "fcontext", "--add", "--type", p.Rule.Type, p.Rule.Pattern))
		case p.RuleMissing():
			plan.steps = append(plan.steps, h.command("semanage", "fcontext", "--modify", "--type", p.Rule.Type, p.Rule.Pattern))
		}
	}
	for _, p := range problems {
		if len(p.Wrong) > 0 {
			plan.steps = append(plan.steps, h.command("restorecon", "-R", p.Rule.Path))
		}
	}
	return plan
}

// Drop returns the command that takes the permanent rule away; the labels of the tree stay.
func (h Host) Drop(r Rule) Plan {
	return Plan{steps: []step{h.command("semanage", "fcontext", "--delete", h.canonical(r).Pattern)}}
}

// Then returns the plan with the steps of next after its own.
func (p Plan) Then(next Plan) Plan {
	return Plan{steps: append(append([]step(nil), p.steps...), next.steps...)}
}

// Empty reports whether nothing is to do.
func (p Plan) Empty() bool { return len(p.steps) == 0 }

// Commands returns the exact commands, in order, as shown to the person.
func (p Plan) Commands() []string {
	out := make([]string, len(p.steps))
	for i, s := range p.steps {
		out[i] = s.display
	}
	return out
}

// Apply runs the commands in order and stops at the first failure.
func (p Plan) Apply(ctx context.Context) error {
	for _, s := range p.steps {
		if err := s.run(ctx); err != nil {
			return fmt.Errorf("%s: %w", s.display, err)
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
