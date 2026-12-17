package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
	"github.com/castrowithcee/qatlas-host/internal/nofollow"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// handleCommit answers stack.import.commit. Everything that takes its time, the plan of the files and the lines of the
// .gitignore, is done while the folder still lies in StackImportPlace, where neither Git nor a poll sees it.
func (x *stackImport) handleCommit(ctx context.Context, raw json.RawMessage) (any, error) {
	var a control.StackImportCommitArgs
	if err := decodeArgs(raw, &a); err != nil {
		return nil, err
	}
	if err := checkExportStack(a.Stack); err != nil {
		return nil, err
	}
	src := x.d.c.eng.byPath(a.Source)
	if src == nil || rootlessEngine(x.moves.engine) {
		return nil, control.NewError(control.CodeNoSuchSource, "no source of the system engine is bound to this folder")
	}
	staged := filepath.Join(src.conf.Path, control.StackImportPlace, a.Stack)
	if info, err := os.Lstat(staged); err != nil || !info.IsDir() {
		return nil, control.NewError(control.CodeInvalid, "the import put no folder of the stack into the source")
	}
	if list, _ := stacks.Load(staged); len(list) != 1 || list[0].Folder != stacks.RootFolder || list[0].Err != nil || list[0].Name != a.Stack {
		return nil, control.NewError(control.CodeUnreadable, "the folder is not one stack of this name that loads, with its compose file at its root")
	}
	files, err := importFiles(ctx, staged, a.Versioned)
	if err != nil {
		return nil, err
	}
	p := &importPlace{source: src.conf.Path, stack: a.Stack, staged: staged}
	in := engine.StackImport{Name: a.Stack, Folder: a.Stack, Paths: files, Who: committer(a.SudoUID), Place: p.put, TakeBack: p.takeBack}
	if _, err := os.Lstat(p.stagedSettings()); err == nil {
		in.Needed = []string{stacks.SettingsPath(a.Stack)}
		in.Paths = append(in.Paths, in.Needed...)
	}
	commit, err := src.eng.ImportStack(ctx, in)
	if err != nil {
		err = importCommitAnswer(err)
		x.d.c.log.Warn("stack import not committed", "stack", a.Stack, "source", src.conf.ID, "error", err.Error())
		return nil, err
	}
	x.d.c.log.Info("stack import committed", "stack", a.Stack, "source", src.conf.ID, "commit", commit)
	return control.StackImportCommitResult{Stack: a.Stack, Commit: commit}, nil
}

// importFiles plans the files of the folder as a move does, with the files of versioned that may be chosen, and writes
// the .gitignore of the plan. A file a container gets as a secret stays out also when it was versioned. It returns the
// paths in the source.
func importFiles(ctx context.Context, staged string, versioned []string) ([]string, error) {
	plan, _, _, err := planFolder(ctx, staged, nil)
	if err != nil {
		return nil, planAnswer(err)
	}
	include, err := plan.choosable(ctx, staged, versioned)
	if len(include) > 0 {
		plan.close()
		plan, _, _, err = planFolder(ctx, staged, include)
	}
	if err != nil {
		return nil, planAnswer(err)
	}
	defer plan.close()
	access, err := accessOf(staged)
	if err != nil {
		return nil, err
	}
	if err := confirmedFiles(plan.planned, plan, access); err != nil {
		return nil, err
	}
	if err := plan.ignore.Apply(staged); err != nil {
		return nil, control.NewError(control.CodeInvalid, "the .gitignore of the folder could not be written: "+printable(err.Error()))
	}
	return plan.pathsIn(path.Base(staged)), nil
}

// choosable are those of files that the plan leaves out but that may be chosen into it, also in a folder that is left out
// as a whole.
func (p *filePlan) choosable(ctx context.Context, root string, files []string) ([]string, error) {
	listed, err := p.preview.Untracked(ctx)
	if err != nil {
		return nil, gitFailure(err)
	}
	there := make(map[string]bool, len(listed))
	for _, f := range listed {
		there[f] = true
	}
	var out []string
	for _, f := range files {
		i := slices.IndexFunc(p.rawExcluded, func(e string) bool { return underPath(e, f) })
		if i < 0 || !there[f] || path.Base(f) == stacks.SecretsFile {
			continue
		}
		reason := p.excluded[i].Reason
		bad, gone := unplannable(root, f)
		if (reason == control.SourceExcludedNotReferenced || reason == control.SourceExcludedWritableFile) && bad == "" && !gone {
			out = append(out, f)
		}
	}
	return out, nil
}

func planAnswer(err error) error {
	var bad *gitrepo.IgnoreError
	if errors.As(err, &bad) {
		return control.NewError(control.CodeInvalid, printable(bad.Error())+". "+ignoreFix)
	}
	return err
}

// importCommitAnswer maps an error of the commit to a fixed answer.
func importCommitAnswer(err error) error {
	var at *gitrepo.PathError
	switch {
	case errors.Is(err, engine.ErrImportUnclear):
		return control.NewError(control.CodeRemote, "it is not certain whether the branch of the source has the commit of the import: "+printable(err.Error()))
	case errors.Is(err, engine.ErrSourceIgnores) && errors.As(err, &at):
		return control.NewError(control.CodeInvalid, "the ignore rules of the source leave out "+printable(at.Path)+", which the import has to commit; nothing was committed")
	case errors.Is(err, gitrepo.ErrOperationOpen):
		return followAnswer(err)
	}
	if ans := stackStateAnswer(err); ans != nil {
		return ans
	}
	var ce *control.Error
	if errors.As(err, &ce) {
		return ce
	}
	return commitAnswer(err)
}

// importPlace moves the stack from StackImportPlace to its place in the source and back.
type importPlace struct {
	source, stack, staged string
	// moved, dirs and settings are what put did: the folder, the folders it made for the settings, the topmost first,
	// and the settings file.
	moved, settings bool
	dirs            []string
}

func (p *importPlace) stagedSettings() string {
	return filepath.Join(filepath.Dir(p.staged), control.StackImportSettingsFile)
}

func (p *importPlace) put() error {
	if err := renameNew(p.staged, filepath.Join(p.source, p.stack)); err != nil {
		return placeFailed(err)
	}
	p.moved = true
	if err := p.putSettings(); err != nil {
		return placeFailed(err)
	}
	return nil
}

func placeFailed(err error) error {
	return control.NewError(control.CodeInvalid, "the stack could not be put into the source: "+printable(err.Error()))
}

// renameNew renames a folder and never replaces what is there.
func renameNew(from, to string) error {
	if err := unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_NOREPLACE); err != nil {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
	}
	return nil
}

// putSettings copies the settings to their place. The folders there come from commits, so no link is followed.
func (p *importPlace) putSettings() error {
	data, err := readStagedSettings(p.stagedSettings())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, dir := range []string{stacks.SettingsTop, stacks.SettingsDir} {
		if _, err := os.Lstat(filepath.Join(p.source, dir)); errors.Is(err, fs.ErrNotExist) {
			p.dirs = append(p.dirs, dir)
		}
	}
	root, err := nofollow.Open(p.source, "")
	if err != nil {
		return err
	}
	defer root.Close()
	top, err := root.MkdirSub(stacks.SettingsTop, 0o755)
	if err != nil {
		return err
	}
	defer top.Close()
	d, err := top.MkdirSub(path.Base(stacks.SettingsDir), 0o755)
	if err != nil {
		return err
	}
	defer d.Close()
	f, err := d.OpenFile(path.Base(stacks.SettingsPath(p.stack)), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	p.settings = true
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}

func readStagedSettings(name string) ([]byte, error) {
	f, err := os.OpenFile(name, os.O_RDONLY|unix.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, stacks.MaxFileSize+1))
	if err == nil && len(data) > stacks.MaxFileSize {
		err = errors.New("the settings file is too large")
	}
	return data, err
}

// takeBack moves the folder back last: while it is in the source, the import knows that something is left there.
func (p *importPlace) takeBack() error {
	if p.settings {
		if err := deleteSettingsFile(p.source, p.stack); err != nil {
			return err
		}
	}
	for _, dir := range slices.Backward(p.dirs) {
		// One that somebody uses meanwhile is not empty and stays.
		_ = os.Remove(filepath.Join(p.source, dir))
	}
	if !p.moved {
		return nil
	}
	return renameNew(filepath.Join(p.source, p.stack), p.staged)
}
