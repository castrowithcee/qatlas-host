package gitrepo

import (
	"context"
	"errors"
	"fmt"
)

// DeployedRefPrefix starts the name of every local ref that pins the deployed commit of a stack. These refs are
// never pushed: every push of qhost names its refs, and a fetch brings in only the branch.
const DeployedRefPrefix = "refs/qhost/deployed/"

// SetDeployedRef points refs/qhost/deployed/<stack> at commit, replacing what it pointed to before, so the
// deployed commit survives garbage collection and a force-push on the remote and the changes since the deploy
// stay determinable. It is local only. A stack name that is not a valid ref component is an error.
func (r *Repo) SetDeployedRef(ctx context.Context, stack, commit string) error {
	if !hexRe.MatchString(commit) {
		return errors.New("commit must be a full lowercase commit id")
	}
	ref := DeployedRefPrefix + stack
	if _, err := r.run(ctx, true, maxErrorText, "check-ref-format", ref); err != nil {
		return errors.New("invalid stack name for a ref")
	}
	if _, err := r.revParse(ctx, commit+"^{commit}"); err != nil {
		return err
	}
	if _, err := r.run(ctx, true, maxErrorText, "update-ref", ref, commit); err != nil {
		return fmt.Errorf("set deployed ref failed: %w", err)
	}
	return nil
}
