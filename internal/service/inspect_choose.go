package service

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"syscall"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// dataDirsOf lists the data folders of the stacks as paths from the folder's root.
func dataDirsOf(list []stacks.Stack) []string {
	var out []string
	for _, st := range list {
		for _, d := range st.DataDirs() {
			out = append(out, st.RepoPath(d))
		}
	}
	return out
}

// neverChosen tells why the file f of the folder can never be chosen into the first commit, or "" when it can:
// data and secrets.env stay out.
func neverChosen(f string, dataDirs []string) string {
	switch {
	case slices.ContainsFunc(dataDirs, func(d string) bool { return underPath(d, f) }):
		return "it lies in a data folder of a stack, which is never versioned"
	case path.Base(f) == stacks.SecretsFile:
		return stacks.SecretsFile + " holds secrets and is never versioned"
	}
	return ""
}

// unusedFile is the entry of a file no stack refers to; Selectable says it may be chosen.
func unusedFile(f string, dataDirs []string) control.SourceExcluded {
	return control.SourceExcluded{Path: f, Reason: control.SourceExcludedNotReferenced, Selectable: neverChosen(f, dataDirs) == ""}
}

// unplannable tells why a file the first commit could take cannot be taken: the reason it is left out for, or
// gone when it vanished meanwhile.
func unplannable(root, f string) (reason string, gone bool) {
	full := filepath.Join(root, f)
	info, err := os.Lstat(full)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", true
	case err != nil:
		return control.SourceExcludedUnreadable, false
	case !info.Mode().IsRegular():
		return control.SourceExcludedNotRegular, false
	case info.Size() > stacks.MaxFileSize:
		return control.SourceExcludedTooLarge, false
	case syscall.Access(full, accessRead) != nil:
		return control.SourceExcludedUnreadable, false
	}
	return "", false
}

// checkChosen refuses a chosen path that is not a choosable file of the folder, or that is choosable but cannot be
// planned (unreadable, too large, not a plain file), so the plan never silently differs from the choice.
func checkChosen(include []string, unclear map[string]control.SourceExcluded, planned, dataDirs []string) error {
	for _, f := range include {
		if _, ok := unclear[f]; !ok {
			why := neverChosen(f, dataDirs)
			if why == "" {
				why = fmt.Sprintf("only a file of the folder left out as %s, %s or %s can be chosen; a link, a folder and a path outside the folder cannot",
					control.SourceExcludedWritableFile, control.SourceExcludedSecretsFile, control.SourceExcludedNotReferenced)
			}
			return control.NewError(control.CodeInvalid, fmt.Sprintf("%s cannot be chosen: %s; nothing was changed", printable(f), why))
		}
		if !slices.Contains(planned, f) {
			return control.NewError(control.CodeInvalid, fmt.Sprintf(
				"the chosen file %s cannot be taken: it is not a readable plain file of acceptable size; nothing was changed", printable(f)))
		}
	}
	return nil
}

// planMove is planFolder for a move: the choice may hold unused files only (see onlyUnused).
func planMove(ctx context.Context, root string, include []string) (*filePlan, []stacks.Stack, error, error) {
	plan, list, loadErr, err := planFolder(ctx, root, include)
	if err == nil {
		if err = onlyUnused(plan); err != nil {
			plan.close()
			plan = nil
		}
	}
	return plan, list, loadErr, err
}

// onlyUnused refuses a plan of a move that holds a chosen file other than an unused one: a file mounted writable is
// data and the file of a secret is a secret, which a move never takes in by choice.
func onlyUnused(plan *filePlan) error {
	for _, e := range plan.chosen {
		if e.Reason != control.SourceExcludedNotReferenced {
			return control.NewError(control.CodeInvalid, fmt.Sprintf(
				"%s cannot be chosen for a move: it is left out as %s; only a file no stack refers to can be chosen; nothing was changed", e.Path, e.Reason))
		}
	}
	return nil
}
