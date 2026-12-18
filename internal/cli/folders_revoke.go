package cli

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/selinux"
)

// writeDropIn replaces the drop-in at path as a whole.
func writeDropIn(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return folderFailure("cannot create "+filepath.Dir(path), err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".10-stack-folders-*")
	if err != nil {
		return folderFailure("cannot write "+path, err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, err = tmp.WriteString(content)
	if err == nil {
		err = tmp.Chmod(0o644)
	}
	if err = errors.Join(err, tmp.Close()); err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		return folderFailure("cannot write "+path, err)
	}
	return nil
}

// folderAccess is what of the access of the deploy service to a stack folder is on the host.
type folderAccess struct{ dropIn, label bool }

func (h folderHost) accessOf(ctx context.Context, dir string) (folderAccess, error) {
	data, err := os.ReadFile(h.dropIn(targetOf(ctx)))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return folderAccess{}, err
	}
	a := folderAccess{dropIn: hasEntry(string(data), dir)}
	mode, problems, err := selinuxSetup.Check([]selinux.Rule{selinux.StackFolderRule(dir)})
	if err != nil {
		return a, err
	}
	a.label = mode.Active() && (len(problems) == 0 || !problems[0].RuleMissing())
	return a, nil
}

// revoke takes back what grant gave the folder: the entry of the drop-in, which restarts the service, and the SELinux
// rule. A drop-in that held nothing else goes as well.
func (h folderHost) revoke(ctx context.Context, dir string, a folderAccess) error {
	var errs []error
	if a.dropIn {
		errs = append(errs, h.dropEntry(ctx, dir))
	}
	if a.label {
		errs = append(errs, selinuxSetup.Drop(selinux.StackFolderRule(dir)).Apply(ctx))
	}
	return errors.Join(errs...)
}

func (h folderHost) dropEntry(ctx context.Context, dir string) error {
	path := h.dropIn(targetOf(ctx))
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return folderFailure("cannot read "+path, err)
	}
	if !hasEntry(string(data), dir) {
		return nil
	}
	if err := h.waitNoRun(ctx, io.Discard); err != nil {
		return err
	}
	var kept strings.Builder
	for line := range strings.Lines(string(data)) {
		if strings.TrimSpace(line) != folderEntry(dir) {
			kept.WriteString(line)
		}
	}
	if strings.TrimSpace(kept.String()) == "[Service]" {
		err = os.Remove(path)
	} else {
		err = writeDropIn(path, kept.String())
	}
	if err != nil {
		return err
	}
	return h.restart(ctx, io.Discard)
}
