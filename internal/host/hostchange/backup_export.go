package hostchange

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

const (
	// ActionBackupExport writes a snapshot, or a folder of it, as a tar or zip archive into a file: <target> <snapshot>
	// <file> [<path>]. The suffix of the file, .tar or .zip, chooses the format; the file is new, 0600 and owned by the
	// admin behind sudo. It decrypts the key of the target and puts every secret of the host into one file, so it cannot
	// be proposed.
	ActionBackupExport = "backup.export"

	stepBackupExport = "backup-export"
	exportUIDMark    = "uid="
	// exportUIDPreview stands for the user behind sudo where the plan is only shown.
	exportUIDPreview = exportUIDMark + "SUDO_UID"
	// The ways the archive comes out of the tool: as it is, or made from its tar stream.
	exportNative    = "native"
	exportTarToTar  = "tar-to-tar"
	exportTarToZip  = "tar-to-zip"
	exportTimeout   = stackDataTimeout
	exportErrorTail = 2048
)

// exportFormat is the format the suffix of the file asks for.
func exportFormat(file string) (string, error) {
	switch path.Ext(file) {
	case ".tar":
		return backuptarget.FormatTar, nil
	case ".zip":
		return backuptarget.FormatZip, nil
	}
	return "", Argf("name the file with the suffix .tar or .zip, which chooses the format of the archive")
}

// checkArchiveFile is the lexical check of the path of an archive file that is read or written: absolute and clean,
// never in the private folder of a restore, which a restore deletes, nor in a locked place.
func checkArchiveFile(file string) error {
	if err := checkCleanPath(file); err != nil {
		return err
	}
	if lexicallyUnder(RestoreStage, file) {
		return Argf("the file %s lies in the private folder of the restore", file)
	}
	if reason := lockedReason(file); reason != "" {
		return Refusef("%s is locked: %s", file, reason)
	}
	return nil
}

func planBackupExport(args []string, _ []byte) (Plan, error) {
	name, t, snapshot, err := restoreSource(ActionBackupExport, args)
	if err != nil {
		return Plan{}, err
	}
	if len(args) < 3 || len(args) > 4 {
		return Plan{}, Argf("%s takes the target, the snapshot, the file to write and at most one path of the snapshot", ActionBackupExport)
	}
	file, where := args[2], "/"
	format, err := exportFormat(file)
	if err == nil {
		err = checkArchiveFile(file)
	}
	if err == nil && len(args) == 4 {
		if where = args[3]; where != "/" {
			err = checkRestorePath(where)
		}
	}
	if err != nil {
		return Plan{}, err
	}
	way := exportNative
	switch {
	case t.NativeArchive():
	case format == backuptarget.FormatZip:
		way = exportTarToZip
	default:
		way = exportTarToTar
	}
	produce := backuptarget.UnitArgv(name, t, "export", func(r backuptarget.Repo) []string { return r.Export(snapshot, where, format) })
	commands := func(uid string) []Command {
		return []Command{{Argv: append([]string{stepBackupExport, uid, way, file}, produce...), Builtin: true}}
	}
	return Plan{
		Sentence: exportSentence(name, t, snapshot, where, file, format, way),
		Commands: commands(exportUIDPreview),
		Resolve: func(ctx context.Context) ([]Command, error) {
			return commands(exportUIDMark + strconv.Itoa(ActingUID(ctx))), nil
		},
		NotReversible: "the archive file stays where it is; delete it by hand when it is no longer needed",
		Capture: func(context.Context) (json.RawMessage, error) {
			if err := requireListedTarget(name); err != nil {
				return nil, err
			}
			return nil, checkExportFile(file)
		},
	}, nil
}

func exportSentence(name string, t backuptarget.Target, snapshot, where, file, format, way string) string {
	what := "all of the snapshot " + snapshot
	if where != "/" {
		what = where + " of the snapshot " + snapshot
	}
	how := fmt.Sprintf("The %s opens the repository with the key and writes the %s archive", t.Program(), format)
	switch way {
	case exportTarToTar:
		how += ", from which qhost leaves out devices and pipes"
	case exportTarToZip:
		how = fmt.Sprintf("The %s has no zip format, so it writes a tar stream, which qhost turns into a zip archive as it comes (a hard link becomes a symbolic link, "+
			"zip keeps no owners, and devices and pipes are left out)", t.Program())
	}
	return fmt.Sprintf("Export %s of the backup target %s at %s into the new file %s. %s: qhost writes it into a hidden temporary file next to it, "+
		"with the mode 0600 and the user that ran sudo as its owner, and only when it is complete is it put under its name, so an interrupted run leaves no half file there. "+
		"An existing file is never overwritten and no link is followed. The archive holds the files of the snapshot in plain, with the secrets of the host in them (keys, "+
		"passwords, tokens): keep it private, and delete it when it is no longer needed.", what, name, t.Repository(), file, how)
}

// checkExportFile refuses a file that exists already (a dangling link counts) and a place that is no folder or leads
// through a link.
func checkExportFile(file string) error {
	if _, err := os.Lstat(file); err == nil {
		return Refusef("%s exists already; qhost never overwrites a file, so name another", file)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if info, err := os.Stat(path.Dir(file)); err != nil || !info.IsDir() {
		return Refusef("%s is no folder on this host; create it first", path.Dir(file))
	}
	return checkRestoreParents([]restoreItem{{Dest: file}})
}

// runBackupExportStep runs the command of the tool and writes what it prints as the archive file (WriteExport). The
// arguments are the owner (uid=<n>), the way the archive comes out of the tool, the file and the command.
func runBackupExportStep(c Command) error {
	bad := fmt.Errorf("built-in step %s has the wrong arguments", c.Argv[0])
	if len(c.Argv) < 5 || !strings.HasPrefix(c.Argv[1], exportUIDMark) || !slices.Contains([]string{exportNative, exportTarToTar, exportTarToZip}, c.Argv[2]) {
		return bad
	}
	uid, err := strconv.Atoi(strings.TrimPrefix(c.Argv[1], exportUIDMark))
	if err != nil || uid < 0 {
		return bad
	}
	file, produce := c.Argv[3], Command{Argv: c.Argv[4:]}
	format, err := exportFormat(file)
	if err != nil || checkArchiveFile(file) != nil {
		return bad
	}
	ctx, cancel := context.WithTimeout(context.Background(), exportTimeout)
	defer cancel()
	return backuptarget.WriteExport(file, uid, func(w io.Writer) error { return runExportTool(ctx, produce, exportConvert[c.Argv[2]], w) },
		func(name string) error { return backuptarget.CheckFormat(name, format) })
}

// exportConvert are the ways that make the archive from the tar stream of the tool.
var exportConvert = map[string]func(io.Writer, io.Reader) error{exportTarToTar: backuptarget.CopyTar, exportTarToZip: backuptarget.TarToZip}

func runExportTool(ctx context.Context, produce Command, convert func(io.Writer, io.Reader) error, w io.Writer) error {
	cmd := systemCommand(ctx, produce)
	var stderr tailBuffer
	cmd.Stderr = &stderr
	var err error
	if convert != nil {
		err = pipeThrough(cmd, convert, w)
	} else {
		cmd.Stdout = w
		err = cmd.Run()
	}
	if err != nil {
		return fmt.Errorf("%s did not write the archive: %v: %s", produce.Argv[0], err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// pipeThrough makes the archive in w from the tar stream the command prints. The rest of the stream, the padding after
// the last entry, is read too, so that the command ends well.
func pipeThrough(cmd *exec.Cmd, convert func(io.Writer, io.Reader) error, w io.Writer) error {
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	convErr := convert(w, out)
	_, _ = io.Copy(io.Discard, out)
	return errors.Join(convErr, cmd.Wait())
}

// tailBuffer keeps the last exportErrorTail bytes written to it, which is what an error text needs of a long output.
type tailBuffer struct{ b bytes.Buffer }

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.b.Write(p)
	if over := t.b.Len() - exportErrorTail; over > 0 {
		t.b.Next(over)
	}
	return len(p), nil
}

func (t *tailBuffer) String() string { return t.b.String() }
