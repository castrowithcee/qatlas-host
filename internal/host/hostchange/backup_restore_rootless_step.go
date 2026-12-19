package hostchange

import (
	"context"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/ownermap"
	"github.com/castrowithcee/qatlas-host/internal/idmap"
)

// The steps that bring data of a rootless engine from the private folder to its place. Each takes the stack, the engine,
// the user and the group IDs of the old and of the new engine (idmap.Map.Arg) and then pairs of a path in the private
// folder and the folder it goes to.
const (
	// stepOwnersCheck checks, before the stack stops, that every owner can move and that the engine can write each folder.
	stepOwnersCheck = "stack-owners-check"
	// stepOwnersStage fills the folder the deploy service reads the dumps from, before the stack stops.
	stepOwnersStage = "stack-owners-stage"
	// stepOwnersData empties and fills a folder or a volume of the stopped stack.
	stepOwnersData = "stack-owners-data"
	// stepOwnersClear removes the folders again.
	stepOwnersClear = "stack-owners-clear"
)

// inEngine runs a job inside the user namespace of an engine; tests replace it.
var inEngine = ownermap.Run

// ownerMove is a folder: its path in the source, which is also its path below the private folder, and its place here.
type ownerMove struct{ from, to string }

// ownersStep is a step with its arguments.
type ownersStep struct {
	step, stack, engine string
	shift               ownermap.Shift
	moves               []ownerMove
}

func (s ownersStep) command() Command {
	argv := []string{s.step, s.stack, s.engine, s.shift.From.UID.Arg(), s.shift.From.GID.Arg(), s.shift.To.UID.Arg(), s.shift.To.GID.Arg()}
	for _, m := range s.moves {
		argv = append(argv, m.from, m.to)
	}
	return Command{Argv: argv, Builtin: true}
}

func parseOwnersStep(c Command) (ownersStep, error) {
	bad := wrongStepArgs(c)
	if len(c.Argv) < 9 || len(c.Argv)%2 == 0 || !restoreStack.MatchString(c.Argv[1]) || !strings.HasPrefix(c.Argv[2], RootlessPrefix) {
		return ownersStep{}, bad
	}
	s := ownersStep{step: c.Argv[0], stack: c.Argv[1], engine: c.Argv[2]}
	for i, ns := range []*ownermap.Namespace{&s.shift.From, &s.shift.To} {
		uid, err1 := idmap.ParseArg(c.Argv[3+2*i])
		gid, err2 := idmap.ParseArg(c.Argv[4+2*i])
		if err1 != nil || err2 != nil {
			return ownersStep{}, bad
		}
		var err error
		if *ns, err = ownermap.Check(ownermap.Namespace{UID: uid, GID: gid}); err != nil {
			return ownersStep{}, err
		}
	}
	for pair := range slices.Chunk(c.Argv[7:], 2) {
		if checkRestorePath(pair[0]) != nil || checkCleanPath(pair[1]) != nil {
			return ownersStep{}, bad
		}
		s.moves = append(s.moves, ownerMove{pair[0], pair[1]})
	}
	return s, nil
}

func (s ownersStep) places() []string {
	out := make([]string, len(s.moves))
	for i, m := range s.moves {
		out[i] = m.to
	}
	return out
}

func runOwnersStep(c Command) error {
	s, err := parseOwnersStep(c)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), stackDataTimeout)
	defer cancel()
	switch s.step {
	case stepOwnersCheck:
		return s.check(ctx)
	case stepOwnersClear:
		return inEngine(ctx, s.shift.To, ownermap.JobClear, s.places(), nil)
	case stepOwnersStage:
		return s.fill(ctx)
	}
	return restoredStack{engine: s.engine, name: s.stack}.haltAfter(s.fill(ctx))
}

// staged refuses a path that leads out of the private folder through a link of the source.
func (m ownerMove) staged() error {
	stage, err := filepath.EvalSymlinks(unpackStage)
	if err != nil {
		return err
	}
	if real, err := filepath.EvalSymlinks(unpackStage + m.from); err != nil || real != stage+m.from {
		return Refusef("%s is or leads through a link in the source, or is not there; nothing of the stack was changed", m.from)
	}
	return nil
}

func (s ownersStep) check(ctx context.Context) error {
	trees := make([]ownermap.Tree, len(s.moves))
	for i, m := range s.moves {
		if err := m.staged(); err != nil {
			return err
		}
		trees[i] = ownermap.Tree{Dir: unpackStage + m.from, Name: m.from}
	}
	if err := s.shift.CheckTrees(ctx, trees); err != nil {
		return Refusef("the data cannot move into the engine %s: %v. The user IDs go from %s to %s, the group IDs from %s to %s (inside:outside:count). Nothing of the stack was changed",
			s.engine, err, s.shift.From.UID.Arg(), s.shift.To.UID.Arg(), s.shift.From.GID.Arg(), s.shift.To.GID.Arg())
	}
	return because("nothing of the stack was changed", inEngine(ctx, s.shift.To, ownermap.JobCheck, s.places(), nil))
}

func (s ownersStep) fill(ctx context.Context) error {
	for _, m := range s.moves {
		err := inEngine(ctx, s.shift.To, ownermap.JobPlace, []string{m.to}, func(w io.Writer) error {
			return s.shift.Write(ctx, w, unpackStage+m.from)
		})
		if err != nil {
			return err
		}
	}
	return nil
}
