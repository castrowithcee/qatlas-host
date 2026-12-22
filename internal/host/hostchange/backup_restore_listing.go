package hostchange

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

// snapshotEntry is one entry of a snapshot: Path is absolute, File says that it is a regular file of Size bytes, Dir
// that it is a folder.
type snapshotEntry struct {
	Path      string
	File, Dir bool
	Size      int64
}

const (
	// maxListedEntries bounds the listing of a snapshot, which is foreign.
	maxListedEntries = 5_000_000
	maxListedLine    = 64 << 10
)

// sourceStream runs a command that reads a snapshot and hands each line it prints to line; tests replace it.
var sourceStream = func(ctx context.Context, argv []string, line func([]byte) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := systemCommand(ctx, Command{Argv: argv})
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr cappedBuffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	err = eachLine(out, line)
	if err != nil {
		cancel()
	}
	if werr := cmd.Wait(); err == nil && werr != nil {
		err = errors.Join(werr, errors.New(strings.TrimSpace(stderr.buf.String())))
	}
	return err
}

func eachLine(r io.Reader, line func([]byte) error) error {
	s := bufio.NewScanner(r)
	s.Buffer(nil, maxListedLine)
	for s.Scan() {
		if err := line(s.Bytes()); err != nil {
			return err
		}
	}
	return s.Err()
}

// walkSnapshot hands each entry below the paths of the snapshot to visit.
func walkSnapshot(ctx context.Context, name string, t backuptarget.Target, snapshot string, paths []string, visit func(snapshotEntry)) error {
	n := 0
	argv := backuptarget.UnitArgv(name, t, "browse", func(r backuptarget.Repo) []string { return r.ListTree(snapshot, paths...) })
	err := sourceStream(ctx, argv, func(line []byte) error {
		if n++; n > maxListedEntries {
			return ErrSourceTooLarge
		}
		var e struct {
			Path, Type string
			Size       int64
		}
		// The first line of restic describes the snapshot and has no path of its own.
		if json.Unmarshal(line, &e) != nil || e.Path == "" || e.Type == "" {
			return nil
		}
		visit(snapshotEntry{Path: "/" + strings.TrimPrefix(e.Path, "/"), File: e.Type == "file" || e.Type == "-",
			Dir: e.Type == "dir" || e.Type == "d", Size: max(e.Size, 0)})
		return nil
	})
	return because("list the files of the snapshot "+snapshot+" of the backup target "+name, err)
}
