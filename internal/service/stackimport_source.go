package service

import (
	"context"
	"path/filepath"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// importMoveFix replaces the advice of source.move that speaks of a project folder, which an import does not have.
var importMoveFix = map[string]string{
	control.MoveRootStack:      "Choose a source whose folder holds no compose file at its root, or import the stack as a source of its own.",
	control.MoveTargetName:     "Import the stack as a source of its own.",
	control.MoveTargetExists:   "Rename or remove the folder in the source, or import the stack as a source of its own.",
	control.MoveTargetOverlaps: "Choose another source, or import the stack as a source of its own.",
	control.MoveSecretsInEnv:   "Move these keys from .env to secrets.env on the old host, which is never versioned, then export the stack again; or import it into a source without a remote.",
}

// source asks whether the source can take the stack, under the conditions of source.move.
func (c *importCheck) source(ctx context.Context, a control.StackImportCheckArgs) error {
	src := c.d.c.eng.byPath(a.Into)
	if src == nil {
		return control.NewError(control.CodeNoSuchSource, "no source is bound to this folder")
	}
	c.res.Into = &control.StackImportSourceInfo{ID: src.conf.ID, Path: src.conf.Path, Remote: src.conf.Kind != kindLocal, URL: printable(src.conf.URL)}
	m := &mover{s: c.folders, src: src, args: control.SourceMoveArgs{Path: a.Folder, Into: a.Into},
		res: &control.SourceMoveResult{Into: maskControl(a.Into), Target: maskControl(a.Folder)}}
	m.checkSource()
	m.checkTarget()
	m.checkSecretKeys(a.SecretKeys)
	for _, b := range m.res.Blocks {
		fix := b.Fix
		if own := importMoveFix[b.Code]; own != "" {
			fix = own
		}
		c.conflict(b.Code, b.Reason, fix, b.Items...)
	}
	for _, w := range m.res.Warnings {
		c.res.Warnings = append(c.res.Warnings, withoutCondition(w))
	}
	if there, err := hasSettingsFile(a.Into, a.Stack); err != nil || there {
		c.conflict(control.StackImportSettings, "the source has settings for a stack of this name already", "Remove the file from the source, or import the stack as a source of its own.", stacks.SettingsPath(a.Stack))
	}
	c.sourceReady(ctx, src)
	c.sourceIgnores(ctx, src, a)
	return nil
}

// withoutCondition is a warning of source.move as one of the import.
func withoutCondition(i control.SourceMoveIssue) control.StackMoveIssue {
	return control.StackMoveIssue{Code: i.Code, Reason: i.Reason, Fix: i.Fix, Items: i.Items}
}

// sourceReady looks for what would keep a commit out of the source, without asking its remote: the last poll did.
func (c *importCheck) sourceReady(ctx context.Context, src *source) {
	const fix = "Repair the source first; 'qhost source list' shows its state, and 'sudo qhost repo fetch' asks its remote again."
	open, err := src.eng.Conflict(ctx)
	snap, serr := src.eng.Snapshot()
	switch {
	case err != nil:
		c.conflict(control.StackImportSource, "the working copy of the source cannot be read: "+err.Error(), fix, src.conf.Path)
	case open.Open():
		c.conflict(control.StackImportSource, "a merge or another Git operation is open in the source", "Finish it, or take it back with 'sudo qhost source abort'.", src.conf.Path)
	case serr != nil:
		c.notChecked("source", "the state of the source cannot be read", true)
	case snap.State.PollError != "":
		c.conflict(control.StackImportSource, "the source could not be brought up to date: "+snap.State.PollError, fix, src.conf.Path)
	}
}

// sourceIgnores looks for an ignore rule of the source that keeps the stack or its settings out of every commit.
func (c *importCheck) sourceIgnores(ctx context.Context, src *source, a control.StackImportCheckArgs) {
	var hit []string
	wc, err := c.d.c.eng.git.Open(c.d.c.eng.gitConfig(src.conf), src.conf.Path)
	for _, p := range []string{filepath.Join(a.Stack, "compose.yaml"), stacks.SettingsPath(a.Stack)} {
		ignored := false
		if err == nil {
			ignored, err = wc.IsIgnored(ctx, p)
		}
		if ignored {
			hit = append(hit, p)
		}
	}
	if len(hit) > 0 {
		c.conflict(control.StackImportIgnored, "the ignore rules of the source leave out what the import has to commit", "Change the .gitignore of the source, or import the stack as a source of its own.", hit...)
	}
	if err != nil {
		c.notChecked("source", "the ignore rules of the source cannot be read: "+err.Error(), true)
	}
}
