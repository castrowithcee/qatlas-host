package engine

import (
	"context"
	"fmt"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// FailureDiagnoser is implemented by a Deployer that can tell why a stack did not come up. A rollback calls it
// first, before it stops the stack, because the rollback's Up creates the containers anew and their logs are
// gone; a Deployer without it makes the rollback skip the step.
type FailureDiagnoser interface {
	// Diagnose writes what it finds out about the containers that are not ready to log and returns the values
	// it read from Docker for the notification. It only reads, and a failure to read is a line of the log, not
	// an error; a container it could not read is missing from the result.
	Diagnose(ctx context.Context, stack stacks.Stack, log *Log) Findings
}

// rollback brings the stack back to its deployed state: diagnose the containers while they still exist, stop,
// restore the run's backup unless skip says why not, revert the stack folder on the branch and follow it, start
// and check. An update step whose commit was not pushed has nothing to revert: the working copy and the stack
// folder never left the deployed state. It returns the commit the stack runs at; reason goes into the revert
// commit.
func (r *run) rollback(ctx context.Context, reason, backup, skip string) (string, error) {
	d, log := r.e.cfg.Deployer, r.log
	log.Step("rollback")
	if g, ok := d.(FailureDiagnoser); ok {
		r.findings = cleanLines(g.Diagnose(ctx, r.st, log), log)
	}
	if err := r.step("stop", func() error { return d.Stop(ctx, r.st, log) }); err != nil {
		return "", fmt.Errorf("stop: %w", err)
	}
	err := r.step("restore", func() error {
		if skip != "" {
			log.Printf("skipped: %s", skip)
			return nil
		}
		log.Printf("backup %s", backup)
		return d.Restore(ctx, r.st, backup, log)
	})
	if err != nil {
		return "", fmt.Errorf("restore backup %s: %w", backup, err)
	}
	at := r.deployed
	if r.change == nil || r.pushed {
		if at, err = r.revert(ctx, reason); err != nil {
			return "", err
		}
	} else {
		log.Step("revert")
		log.Printf("not needed: nothing was pushed and the working copy stayed at %s", at)
	}
	if err := r.step("up", func() error { return d.Up(ctx, r.st, log) }); err != nil {
		return "", fmt.Errorf("up of the previous state: %w", err)
	}
	if err := r.step("check", func() error { return d.Check(ctx, r.st, log) }); err != nil {
		return "", fmt.Errorf("check of the previous state: %w", err)
	}
	return at, nil
}

// follow fast-forwards the working copy to at, the pushed commit, and gives the run the stack as it is there.
// The caller has the working copy to itself.
func (r *run) follow(ctx context.Context, at, what string) error {
	e, log, wc := r.e, r.log, r.b.Copy
	if err := r.step("fast-forward", func() error { return wc.FastForward(ctx, at) }); err != nil {
		return err
	}
	head, err := wc.Head(ctx)
	if err != nil {
		return err
	}
	if head != at {
		return fmt.Errorf("the working copy is at %s after the fast-forward, not at %s", e.text(head), at)
	}
	list, err := r.e.LoadStacks(r.b.Dir)
	if err != nil {
		return fmt.Errorf("read stacks: %w", err)
	}
	i := slices.IndexFunc(list, func(s stacks.Stack) bool { return s.Name == r.st.Name })
	switch {
	case i < 0:
		return fmt.Errorf("the stack is missing at the %s commit", what)
	case list[i].Err != nil:
		return fmt.Errorf("the stack cannot be read at the %s commit: %s", what, e.text(list[i].Err.Error()))
	}
	r.st = list[i]
	log.Printf("the working copy is at %s", at)
	return nil
}

// stopAfterFailure leaves the stack stopped once it can be neither deployed nor rolled back.
func (r *run) stopAfterFailure() {
	ctx, cancel := context.WithTimeout(r.e.base, stopTimeout)
	defer cancel()
	d := r.e.cfg.Deployer
	if err := r.step("stop", func() error { return d.Stop(ctx, r.st, r.log) }); err != nil {
		r.log.Printf("the stack could not be stopped: %v", err)
	}
}

// cleanLines puts the log lines of the findings through the redaction of the run log, so a notification gets
// the same text the log holds, and keeps at most MaxFindingLines of the last ones.
func cleanLines(f Findings, log *Log) Findings {
	for i := range f.Containers {
		lines := f.Containers[i].Lines
		if len(lines) == 0 {
			continue
		}
		if len(lines) > MaxFindingLines {
			lines = lines[len(lines)-MaxFindingLines:]
		}
		clean := make([]string, len(lines))
		for j, l := range lines {
			clean[j] = log.Clean(l)
		}
		f.Containers[i].Lines = clean
	}
	return f
}
