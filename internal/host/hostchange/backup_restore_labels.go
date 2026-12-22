package hostchange

import (
	"context"
	"fmt"
	"os/exec"
	"path"
	"strings"
)

// Files in the private folder of a restore carry the SELinux label of that folder when their source has none, as an
// archive file or a snapshot of a host without SELinux, and cp -a takes it along. So a restore brings the labels of the
// place back after the copy.

// stepRestoreCopy copies the path Argv[1] of the private folder over the place Argv[2] like restoreCopy and then gives it
// the labels of that place. Plans hold it only where SELinux is active.
const stepRestoreCopy = "restore-copy"

// RestoreLabels reads and sets the SELinux labels of the places a restore fills. A label is empty where SELinux is not
// active, and an empty label changes nothing.
type RestoreLabels interface {
	// Active tells whether SELinux runs.
	Active() (bool, error)
	// PlaceLabel is the label that data copied to p takes over from there.
	PlaceLabel(p string) (string, error)
	// SetTree gives p and everything below it the label.
	SetTree(ctx context.Context, p, label string) error
	// SettleTree brings p and everything below it to the types of their place, which had the label place.
	SettleTree(ctx context.Context, p, place string) error
}

var restoreLabels RestoreLabels = noLabels{}

// SetRestoreLabels connects the restore to the labels of the host; the command line does it at start.
func SetRestoreLabels(l RestoreLabels) { restoreLabels = l }

type noLabels struct{}

func (noLabels) Active() (bool, error)                            { return false, nil }
func (noLabels) PlaceLabel(string) (string, error)                { return "", nil }
func (noLabels) SetTree(context.Context, string, string) error    { return nil }
func (noLabels) SettleTree(context.Context, string, string) error { return nil }

// settleNew gives files or folders that a step created the types of their place, since a new one can inherit another
// type from its folder than the policy sets.
func settleNew(ctx context.Context, paths ...string) error {
	for _, p := range paths {
		full := path.Join(restoreRoot, p)
		label, err := restoreLabels.PlaceLabel(full)
		if err != nil {
			return err
		}
		if err := restoreLabels.SettleTree(ctx, full, label); err != nil {
			return err
		}
	}
	return nil
}

// restoreCopy copies the item from the private folder over its place.
func restoreCopy(it restoreItem) Command {
	from := path.Join(RestoreStage, it.Path)
	// A mode that cannot be read ends the step, not the plan.
	if active, err := restoreLabels.Active(); err != nil || active {
		return Command{Argv: []string{stepRestoreCopy, from, it.Dest}, Builtin: true}
	}
	return Command{Argv: restoreCopyArgv(from, it.Dest)}
}

func restoreCopyArgv(from, dest string) []string {
	return []string{"cp", "-a", "--remove-destination", "-T", "--", from, dest}
}

func runRestoreCopyStep(c Command) error {
	if len(c.Argv) != 3 || checkCleanPath(c.Argv[2]) != nil || !lexicallyUnder(RestoreStage, c.Argv[1]) {
		return wrongStepArgs(c)
	}
	ctx, cancel := context.WithTimeout(context.Background(), stackDataTimeout)
	defer cancel()
	return copyLabelled(ctx, c.Argv[1], c.Argv[2])
}

// copyLabelled copies from over dest and gives it the labels of its place.
func copyLabelled(ctx context.Context, from, dest string) error {
	label, err := restoreLabels.PlaceLabel(dest)
	if err != nil {
		return err
	}
	if err := runCopy(ctx, restoreCopyArgv(from, dest)); err != nil {
		return err
	}
	return restoreLabels.SettleTree(ctx, dest, label)
}

func runCopy(ctx context.Context, argv []string) error {
	if out, err := exec.CommandContext(ctx, argv[0], argv[1:]...).CombinedOutput(); err != nil {
		return fmt.Errorf("copy into %s: %v: %s", argv[len(argv)-1], err, strings.TrimSpace(string(out)))
	}
	return nil
}
