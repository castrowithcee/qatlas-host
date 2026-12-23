package engine

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// StackFiles returns the commit the working copy is at and the files Git tracks of the stack, relative to its folder. The
// settings of a source whose root is the stack are not among them.
func (e *Engine) StackFiles(ctx context.Context, st stacks.Stack) (commit string, tracked []string, err error) {
	err = e.withCopy(ctx, func(c WorkingCopy) error {
		l, ok := c.(interface {
			TrackedFiles(ctx context.Context, dir string) ([]string, error)
		})
		if !ok {
			return errors.New("the working copy does not list its files")
		}
		if commit, err = c.Head(ctx); err != nil {
			return err
		}
		files, err := l.TrackedFiles(ctx, st.Folder)
		for _, f := range files {
			if rel := strings.TrimPrefix(f, st.Folder+"/"); !strings.HasPrefix(rel, stacks.SettingsDir+"/") {
				tracked = append(tracked, rel)
			}
		}
		return err
	})
	return commit, tracked, err
}

// StackMoved tells whether the folder or the settings of the stack differ between the commit and the one the working
// copy is at now.
func (e *Engine) StackMoved(ctx context.Context, st stacks.Stack, commit string) (moved bool, err error) {
	err = e.withCopy(ctx, func(c WorkingCopy) error {
		moved, err = stackMoved(ctx, c, st, commit)
		return err
	})
	return moved, err
}

// stackMoved is StackMoved on a working copy that the caller keeps from moving.
func stackMoved(ctx context.Context, c WorkingCopy, st stacks.Stack, commit string) (bool, error) {
	head, err := c.Head(ctx)
	if err != nil || head == commit {
		return false, err
	}
	folders, err := c.ChangedFolders(ctx, commit, head)
	if err != nil || slices.Contains(folders, st.Folder) {
		return err == nil, err
	}
	settings := stacks.SettingsPath(st.Name)
	before, err := c.FileAt(ctx, commit, settings)
	if err != nil {
		return false, err
	}
	now, err := c.FileAt(ctx, head, settings)
	return !bytes.Equal(before, now), err
}

// withCopy calls fn with the working copy while nothing moves it.
func (e *Engine) withCopy(ctx context.Context, fn func(WorkingCopy) error) error {
	b, err := e.cfg.Source()
	if err != nil {
		return err
	}
	if err := e.lockCommand(ctx); err != nil {
		return err
	}
	defer e.lock.Unlock()
	return fn(b.Copy)
}
