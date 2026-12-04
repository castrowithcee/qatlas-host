package engine

import (
	"context"
	"fmt"
)

// prepare is what a run does before it touches the stack: the data directory check, then the pull of the
// version the run deploys and, for a promotion that compares fingerprints, the check of the loaded images. A
// failure ends the run as failed before anything is stopped, backed up or committed, so no version is locked.
func (r *run) prepare(ctx context.Context) (outcome, bool) {
	if out, stop := r.checkDataDirs(ctx); stop {
		return out, true
	}
	at, err := r.pullAndVerify(ctx)
	if err == nil {
		return outcome{}, false
	}
	hint := "nothing was stopped, the stack keeps running unchanged"
	if r.deployed == "" {
		hint = "nothing was started"
	}
	if r.change != nil {
		hint += "; a later attempt may take the version again"
	}
	return outcome{result: ResultFailed, cause: fmt.Errorf("%s: %w; %s", at, err, hint)}, true
}

// pullAndVerify pulls the images of the stack as the run's commit will set them and, for a promotion that
// compares fingerprints, checks that the loaded images are the source's. It returns the step that failed.
func (r *run) pullAndVerify(ctx context.Context) (string, error) {
	set := r.targetVersions()
	if err := r.step("pull", func() error { return r.e.cfg.Deployer.Pull(ctx, r.st, set, r.log) }); err != nil {
		return "pull", err
	}
	if len(r.expect) == 0 {
		return "", nil
	}
	if err := r.step("verify", func() error { return r.verifyLoaded(ctx) }); err != nil {
		return "verify", err
	}
	return "", nil
}

// targetVersions are the variables the run's version commit sets, with their new values: every variable of
// a return or promotion, the one of an update step, none for any other run.
func (r *run) targetVersions() map[string]string {
	var steps []VersionStep
	switch {
	case r.back != nil:
		steps = r.back.changes
	case r.change != nil:
		steps = []VersionStep{*r.change}
	}
	if len(steps) == 0 {
		return nil
	}
	set := make(map[string]string, len(steps))
	for _, s := range steps {
		set[s.Variable] = r.envValue(s.Variable, s.To)
	}
	return set
}
