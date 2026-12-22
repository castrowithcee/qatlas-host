package hostchange

import (
	"context"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

// What the steps of the restore of a host from a snapshot share: the reading of single files of the snapshot and the
// outcome of each entry.

// The outcomes of an entry of a step of a restore.
const (
	RestoreApplied = "applied"
	RestorePresent = "present"
	RestoreSkipped = "skipped"
)

// RestoreOutcome says what became of one entry of a step. ID is the entry as the step takes it as an argument.
type RestoreOutcome struct{ ID, Status, Reason string }

// maxRestoreFile bounds a single file of a snapshot that a step reads; a configuration file is far below it.
const maxRestoreFile = 1 << 20

// maxRestoreReason bounds the reason of an outcome, which can hold what a program printed.
const maxRestoreReason = 800

// formatOutcomes writes the outcomes as the output of a step, one line "status<TAB>id<TAB>reason" each.
func formatOutcomes(list []RestoreOutcome) []byte {
	var b strings.Builder
	for _, o := range list {
		fmt.Fprintf(&b, "%s\t%s\t%s\n", o.Status, o.ID, oneLine(o.Reason))
	}
	return []byte(b.String())
}

// ParseRestoreOutcomes reads the output of a step of a restore.
func ParseRestoreOutcomes(out []byte) []RestoreOutcome {
	var list []RestoreOutcome
	for _, line := range strings.Split(string(out), "\n") {
		if f := strings.SplitN(line, "\t", 3); len(f) == 3 {
			list = append(list, RestoreOutcome{Status: f[0], ID: f[1], Reason: f[2]})
		}
	}
	return list
}

// oneLine makes one line of a text that a program or a snapshot gave: what is not printable becomes a space, and
// only its end stays when it is long, where programs name the cause.
func oneLine(s string) string {
	s = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return ' '
	}, strings.ToValidUTF8(s, " "))), " ")
	if r := []rune(s); len(r) > maxRestoreReason {
		s = "..." + string(r[len(r)-maxRestoreReason:])
	}
	return s
}

// snapshotFile reads one file of a snapshot; ok is false when the snapshot lacks it. p is checked by the caller.
func snapshotFile(ctx context.Context, name string, t backuptarget.Target, snapshot, p string) (data []byte, ok bool, err error) {
	files, err := snapshotFolder(ctx, name, t, snapshot, path.Dir(p), path.Base(p))
	data, ok = files[path.Base(p)]
	return data, ok, err
}

// snapshotFolder reads files of one folder of a snapshot by their names; one the snapshot lacks is not in the result.
func snapshotFolder(ctx context.Context, name string, t backuptarget.Target, snapshot, dir string, files ...string) (map[string][]byte, error) {
	read := func(op func(backuptarget.Repo) []string) ([]byte, error) {
		out, err := sourceOutput(ctx, backuptarget.UnitArgv(name, t, "browse", op))
		return out, because("read the snapshot "+snapshot+" of the backup target "+name, err)
	}
	list, err := read(func(r backuptarget.Repo) []string { return r.List(snapshot, dir) })
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	for _, f := range files {
		p := path.Join(dir, f)
		if !lists(list, p) {
			continue
		}
		data, err := read(func(r backuptarget.Repo) []string { return r.Cat(snapshot, p) })
		if err != nil {
			return nil, err
		}
		if len(data) > maxRestoreFile {
			return nil, ErrSourceTooLarge
		}
		out[f] = data
	}
	return out, nil
}

// restoreRoot is put before the paths of this host that a step of a restore reads and writes; tests replace it.
var restoreRoot = "/"

// hostFile reads a file of this host; ok is false when there is none.
func hostFile(p string) (data []byte, ok bool) {
	data, err := os.ReadFile(path.Join(restoreRoot, p))
	return data, err == nil
}

// createFile writes a new file of this host, readable by all, and never replaces one or follows a link at its place.
func createFile(p string, data []byte) error {
	full := path.Join(restoreRoot, p)
	if err := os.MkdirAll(path.Dir(full), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(full, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Chmod(0o644)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(full)
	}
	return err
}

// unique drops repeated entries and keeps the order.
func unique(list []string) []string {
	var out []string
	for _, s := range list {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}
