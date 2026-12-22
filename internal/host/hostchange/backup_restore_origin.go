package hostchange

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/backuprun"
	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

// originFiles are the files of a source that tell which host and which engines it comes from. engines is nil when the
// source has no record of them, as one that an earlier release made.
type originFiles struct {
	engines []byte
	// machineID reads the machine-id of the old host, empty when the source has none.
	machineID func(ctx context.Context) (string, error)
}

// sourceOutput runs a command that reads a snapshot and returns what it prints; tests replace it.
var sourceOutput = func(ctx context.Context, argv []string) ([]byte, error) {
	cmd := systemCommand(ctx, Command{Argv: argv})
	var out cappedBuffer
	var stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(out.err, ErrSourceTooLarge) {
			return nil, ErrSourceTooLarge
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return nil, fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
		}
		return nil, err
	}
	return out.buf.Bytes(), nil
}

// maxSourceOutput bounds what a read of a snapshot may print: a snapshot is foreign, so a file in it may be any size.
const maxSourceOutput = 8 << 20

// ErrSourceTooLarge is the error of a read of a snapshot that prints more than maxSourceOutput.
var ErrSourceTooLarge = errors.New("the answer is too large")

// cappedBuffer keeps what is written up to maxSourceOutput and fails the writer beyond it, which ends the command.
type cappedBuffer struct {
	buf bytes.Buffer
	err error
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	if c.buf.Len()+len(p) > maxSourceOutput {
		c.err = ErrSourceTooLarge
		return 0, ErrSourceTooLarge
	}
	return c.buf.Write(p)
}

// snapshotFiles reads the record out of a snapshot. The listing tells a snapshot without one from one that cannot be
// read. The job is jobBrowse for a caller that holds the lock of the journal, else jobRead.
func snapshotFiles(ctx context.Context, name string, t backuptarget.Target, snapshot, job string) (originFiles, error) {
	read := func(ctx context.Context, op func(backuptarget.Repo) []string) ([]byte, error) {
		out, err := sourceOutput(ctx, backuptarget.UnitArgv(name, t, job, op))
		if err == nil && len(out) > backuprun.MaxEngines {
			err = ErrSourceTooLarge
		}
		return out, because("read the snapshot "+snapshot+" of the backup target "+name, err)
	}
	files := originFiles{machineID: func(ctx context.Context) (string, error) {
		list, err := read(ctx, func(r backuptarget.Repo) []string { return r.List(snapshot, machineIDPath) })
		if err != nil || !lists(list, machineIDPath) {
			return "", err
		}
		id, err := read(ctx, func(r backuptarget.Repo) []string { return r.Cat(snapshot, machineIDPath) })
		return machineIDIn(id), err
	}}
	list, err := read(ctx, func(r backuptarget.Repo) []string { return r.List(snapshot, backuprun.StagingDir) })
	if err != nil || !lists(list, backuprun.EnginesPath) {
		return files, err
	}
	files.engines, err = read(ctx, func(r backuptarget.Repo) []string { return r.Cat(snapshot, backuprun.EnginesPath) })
	return files, err
}

// lists reports whether a listing of a snapshot names the file at the absolute path; borg leaves the first slash out.
func lists(list []byte, file string) bool {
	for line := range bytes.Lines(list) {
		f := strings.Fields(string(line))
		if len(f) > 0 && strings.TrimPrefix(f[len(f)-1], "/") == strings.TrimPrefix(file, "/") {
			return true
		}
	}
	return false
}

func machineIDIn(data []byte) string {
	if data = bytes.TrimSpace(data); machineIDForm.Match(data) {
		return string(data)
	}
	return ""
}

// archiveFiles reads the record out of an archive file.
func archiveFiles(file string) (originFiles, error) {
	lim, err := unpackLimits()
	if err != nil {
		return originFiles{}, fmt.Errorf("read the free space: %w", err)
	}
	got, err := backuptarget.ReadArchiveFiles(file, lim, backuprun.MaxEngines, backuprun.EnginesPath, machineIDPath)
	if err != nil {
		return originFiles{}, Refusef("the archive %s is not safe to restore: %v", file, err)
	}
	id := machineIDIn(got[machineIDPath])
	return originFiles{engines: got[backuprun.EnginesPath], machineID: func(context.Context) (string, error) { return id, nil }}, nil
}

// findOrigin finds the engine the data of the stack comes from: the one the record names for the stack or, when the
// source comes from this host, the engine of the stack itself. Any other source is refused with the reason, since the
// owners of its files mean nothing without their range.
func findOrigin(ctx context.Context, from, stack string, p stackParts, f originFiles) (stackOrigin, error) {
	var rec backuprun.Engines
	if f.engines != nil {
		var err error
		if rec, err = backuprun.ParseEngines(f.engines); err != nil {
			return stackOrigin{}, Refusef("the record of the engines in %s cannot be used: %v; nothing was changed", from, err)
		}
	}
	var found []stackOrigin
	for _, e := range rec.Engines {
		for _, s := range e.Stacks {
			if s.Name == stack {
				found = append(found, stackOrigin{RootlessEngine{User: e.User, StackDir: s.Dir, Volumes: e.Volumes, IDs: e.Namespace}, "as the source records it"})
			}
		}
	}
	if len(found) > 1 {
		// The same user is the likelier one; without it nothing tells them apart.
		found = slices.DeleteFunc(found, func(o stackOrigin) bool { return o.User != p.owner.User })
	}
	if len(found) == 1 {
		return found[0], nil
	}
	id, err := f.machineID(ctx)
	if err != nil {
		return stackOrigin{}, err
	}
	if here := machineIDOf(hostMachineID); here != "" && here == id {
		o := stackOrigin{p.owner, "the source comes from this host, so it is the same engine"}
		if i := slices.IndexFunc(rec.Engines, func(e backuprun.Engine) bool { return e.User == p.owner.User }); i >= 0 {
			o.IDs, o.Volumes = rec.Engines[i].Namespace, rec.Engines[i].Volumes
		}
		return o, nil
	}
	if f.engines == nil {
		return stackOrigin{}, Refusef("%s does not say which IDs the rootless engine of the stack had: a release of qhost before that record made it, or it is an "+
			"archive of a part of a snapshot. It comes from another host (its %s is not the one of this host, or it has none), so the owners of its files "+
			"cannot be told. Restore it into the engine it comes from, or make a new backup there with this release; export a whole snapshot for an "+
			"archive file. Nothing was changed", from, machineIDPath)
	}
	return stackOrigin{}, Refusef("%s names no rootless engine that had the stack %s; it names %s. A stack never changes between the system engine and a "+
		"rootless engine in a restore. Nothing was changed", from, stack, recordedStacks(rec))
}

func recordedStacks(r backuprun.Engines) string {
	var out []string
	for _, e := range r.Engines {
		for _, s := range e.Stacks {
			out = append(out, fmt.Sprintf("%q (%s%s)", s.Name, RootlessPrefix, e.User))
		}
	}
	if len(out) == 0 {
		return "no stack of a rootless engine"
	}
	return strings.Join(out, ", ")
}
