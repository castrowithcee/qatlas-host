package hostchange

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/ownermap"
)

// StackImportPlace is the hidden folder of a source from which the deploy service takes the stack: the stack folder under
// its name, and the settings as StackImportSettings. StackImportCommitCommand of the deploy service knows both names.
const (
	StackImportPlace    = ".qhost-import"
	StackImportSettings = "settings.yaml"
)

func (x *importRun) place() string { return path.Join(x.r.Into, StackImportPlace) }

// withdrawn is where the hidden folder goes when the import is taken back, out of the reach of the deploy service.
func (x *importRun) withdrawn() string { return x.place() + "-withdrawn" }

// filesInto copies the stack folder and its settings into the hidden folder of the source, on the disk of the source, so
// that the deploy service only has to move them.
func (x *importRun) filesInto(ctx context.Context) error {
	from, err := x.stackFolder()
	if err != nil {
		return err
	}
	if err := checkNewFolder(x.r.Folder); err != nil {
		return err
	}
	place := x.place()
	to := path.Join(place, path.Base(x.r.Folder))
	if x.eng != nil {
		if err := x.stageInto(ctx, from); err != nil {
			return err
		}
		if x.folder, err = os.Lstat(to); err != nil {
			return err
		}
		return stackImport.Label(ctx, x.r.Into, to)
	}
	// An import that was killed may have left one.
	if err := os.RemoveAll(place); err != nil {
		return err
	}
	if err := os.Mkdir(place, 0o700); err != nil {
		return err
	}
	// Nothing in it is a change of the source, the file itself included.
	if err := os.WriteFile(path.Join(place, ".gitignore"), []byte("*\n"), 0o600); err != nil {
		return err
	}
	if err := x.copy(ctx, from, to); err != nil {
		return err
	}
	if x.folder, err = os.Lstat(to); err != nil {
		return err
	}
	settings := path.Join(x.h.stage, StackImportSettings)
	if _, err := os.Lstat(settings); err == nil {
		err = errors.Join(x.own(settings, 0o644), x.copy(ctx, settings, path.Join(place, StackImportSettings)))
		if err != nil {
			return err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return stackImport.Label(ctx, x.r.Into, to)
}

func (x *importRun) commitInto(ctx context.Context) (err error) {
	x.asked = true
	if x.commit, err = stackImport.Commit(ctx, x.r, x.parts); err != nil {
		return err
	}
	return x.remove(ctx, x.place())
}

// taken withdraws the hidden folder and tells whether the deploy service took the stack out of it. Once it is withdrawn
// the service cannot take it any more, also when a call to it is still under way.
func (x *importRun) taken(ctx context.Context) bool {
	gone := x.withdrawn()
	withdraw := func() error { return errors.Join(os.RemoveAll(gone), os.Rename(x.place(), gone)) }
	if x.eng != nil {
		withdraw = func() error { return x.inside(ctx, ownermap.JobWithdraw, x.place()) }
	}
	if withdraw() != nil {
		return true
	}
	_, err := os.Lstat(path.Join(gone, path.Base(x.r.Folder)))
	return err != nil
}

// reverted names the commits of an import that was taken back.
func (x *importRun) reverted() string {
	switch {
	case x.revert != "" && x.commit != "":
		return fmt.Sprintf(". The history of the source %s keeps the commit %s of the import and the commit %s, which reverts it", x.r.Into, x.commit, x.revert)
	case x.revert != "":
		return fmt.Sprintf(". The commit %s of the source %s reverts the commit of the import", x.revert, x.r.Into)
	}
	return ""
}

// stuckInto is stuck for a source that exists.
func (x *importRun) stuckInto(cause, err error) error {
	todo := []string{"'sudo qhost stack remove " + x.parts.Stack + "'"}
	for _, v := range x.volumes {
		todo = append(todo, "'sudo docker volume rm "+v+"' if it is still there")
	}
	done := ""
	if x.commit != "" {
		done = " with the commit " + x.commit
	}
	return fmt.Errorf("%w; the import could not be taken back, since the deploy service did not remove the stack (%v)%s. Still in the source %s is the stack %s%s, with the folder %s, its settings, "+
		"its containers and its volumes; nothing else was deleted. Remove them in this order: %s. The archive is unchanged", cause, err, x.reverted(), x.r.Into, x.parts.Stack, done, x.r.Folder, strings.Join(todo, ", "))
}
