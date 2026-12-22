package hostchange

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// ActionBackupRestoreStacks brings the data of several stacks back, one after the other: <target> <snapshot>
// stack:<engine>/<name>... Each is a backup.restore-stack with its own entry in the journal.
const ActionBackupRestoreStacks = "backup.restore-stacks"

const stepRestoreStacks = "backup-restore-stacks"

const restoreStackPrefix = "stack:"

// RestoreStackID is the entry of a stack; engine is "system" or rootless:<user>.
func RestoreStackID(engine, stack string) string { return restoreStackPrefix + engine + "/" + stack }

type stackEntry struct{ id, engine, stack string }

func restoreStacksEntries(args []string) ([]stackEntry, error) {
	if len(args) == 0 || len(args) > maxRestoreEntries {
		return nil, Argf("name 1 to %d entries", maxRestoreEntries)
	}
	var out []stackEntry
	for _, a := range unique(args) {
		rest, ok := strings.CutPrefix(a, restoreStackPrefix)
		engine, stack, _ := strings.Cut(rest, "/")
		if !ok || !validEngine(engine) || !restoreStack.MatchString(stack) {
			return nil, Argf("%q is no entry of this step; name %s<engine>/<name>", a, restoreStackPrefix)
		}
		out = append(out, stackEntry{a, engine, stack})
	}
	return out, nil
}

func planBackupRestoreStacks(args []string, _ []byte) (Plan, error) {
	name, t, snapshot, err := restoreSource(ActionBackupRestoreStacks, args)
	if err != nil {
		return Plan{}, err
	}
	entries, err := restoreStacksEntries(args[2:])
	if err != nil {
		return Plan{}, err
	}
	var what []string
	for _, e := range entries {
		what = append(what, e.stack+" ("+e.engine+")")
	}
	return Plan{
		Sentence: fmt.Sprintf("Restore the stacks %s from the snapshot %s of the backup target %s at %s, one after the other, each as 'qhost backup restore-stack' does: "+
			"its data folders and volumes are REPLACED with those of the snapshot, its database dumps are loaded and it is started. What is in them now is not kept. "+
			"One that fails stays stopped, is named and does not hold back the others.", strings.Join(what, ", "), snapshot, name, t.Repository()),
		Commands:      []Command{{Argv: append([]string{stepRestoreStacks, name, snapshot}, args[2:]...), Builtin: true}},
		NotReversible: "the data of the stacks that is replaced is not kept",
		Live:          true,
		Seal:          sealRestoreStage,
		Capture:       func(context.Context) (json.RawMessage, error) { return nil, requireListedTarget(name) },
		Notice:        func() string { return movedAccountsNote(name, snapshot) },
	}, nil
}

// runRestoreStacksStep restores one stack after the other; each gets its outcome.
func runRestoreStacksStep(ctx context.Context, c Command) ([]byte, error) {
	if len(c.Argv) < 4 {
		return nil, wrongStepArgs(c)
	}
	entries, err := restoreStacksEntries(c.Argv[3:])
	if err != nil {
		return nil, err
	}
	if err := endCutOff(ctx); err != nil {
		return nil, err
	}
	var out []RestoreOutcome
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return formatOutcomes(out), err
		}
		o := RestoreOutcome{ID: e.id, Status: RestoreApplied, Reason: "its data is back and it runs"}
		if err := restoreOneStack(ctx, c.Argv[1], c.Argv[2], e); err != nil {
			o.Status, o.Reason = RestoreSkipped, err.Error()
		}
		out = append(out, o)
		// A failed restore leaves its copy, which is the data of another stack for the next one.
		if err := os.RemoveAll(unpackStage); err != nil {
			return formatOutcomes(out), err
		}
	}
	return formatOutcomes(out), nil
}

func restoreOneStack(ctx context.Context, target, snapshot string, e stackEntry) error {
	engine := e.engine
	if engine == systemEngine {
		engine = ""
	}
	now, err := stackRestore.Parts(ctx, engine, e.stack)
	if err != nil {
		return err
	}
	parts, err := RestoreStackParts(now)
	if err != nil {
		return err
	}
	return applyWithin(ctx, ActionBackupRestoreStack, append([]string{target, snapshot, e.stack}, parts...)...)
}
