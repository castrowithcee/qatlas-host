package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"path"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// The reasons a ChangeGroup is not ready to be committed, in the order they are judged.
const (
	HeldConflict   = "conflict"    // an unresolved merge, or an operation left open in the folder
	HeldRun        = "run-active"  // a stack of the group has an active run
	HeldUnreadable = "unreadable"  // a stack of the group does not load
	HeldNotRegular = "not-regular" // a path that is no regular file
	HeldSecret     = "secret-like" // a file that looks like a secret and would be pushed
)

// ChangeGroup is the local changes that belong together: those of one stack, of several stacks that share a
// changed file, or, with no stack, those of the folder that belong to none. Held is empty when the group can
// be committed, otherwise the first reason why not; HeldBy names the stack or path it is about, empty for an
// operation open in the whole folder, and Cause is the text of a stack that does not load. State is a hash of the
// paths, kinds and contents of the changes, independent of the head, and empty when one of them cannot be hashed.
type ChangeGroup struct {
	Stacks  []string
	Changes []Change
	State   string
	Held    string
	HeldBy  string
	Cause   string
}

// GroupedChanges is every local change of the folder in groups, sorted by their first stack with the group
// without a stack last, and the commit they were read at.
type GroupedChanges struct {
	Head      string
	Operation string // one of the gitrepo.Op constants, empty when none is open
	Groups    []ChangeGroup
}

// GroupedChanges reads the same changes as Changes and judges for each group what CommitChanges would refuse
// it for. It changes nothing.
func (e *Engine) GroupedChanges(ctx context.Context) (GroupedChanges, error) {
	b, err := e.cfg.Source()
	if err != nil {
		return GroupedChanges{}, err
	}
	if err := e.lockCommand(ctx); err != nil {
		return GroupedChanges{}, err
	}
	defer e.lock.Unlock()
	var out GroupedChanges
	if out.Head, err = b.Copy.Head(ctx); err != nil {
		return GroupedChanges{}, err
	}
	conflict, err := b.Copy.Conflict(ctx)
	if err != nil {
		return GroupedChanges{}, err
	}
	out.Operation = conflict.Operation
	all, list, err := e.countedAll(ctx, b)
	if err != nil {
		return GroupedChanges{}, err
	}
	paths := make([]string, len(all))
	for i, c := range all {
		paths[i] = c.Path
	}
	unfit, err := b.Copy.UnfitPaths(paths)
	if err != nil {
		return GroupedChanges{}, err
	}
	out.Groups = groupChanges(all, list)
	for i := range out.Groups {
		e.judge(&out.Groups[i], list, conflict.Operation, unfit)
		out.Groups[i].State = groupState(b.Dir, out.Groups[i])
	}
	return out, nil
}

// maxStateChanges is the most changes whose state is read: the number one commit takes.
const maxStateChanges = 4000

// groupState hashes the changes of a group as BindChanges does for a discard, so a link is hashed by its target.
// A change that cannot be hashed (too large, gone, no regular file) leaves it empty, as does a group of more
// changes than one commit takes.
func groupState(dir string, g ChangeGroup) string {
	if len(g.Changes) > maxStateChanges {
		return ""
	}
	sum := sha256.New()
	for _, c := range g.Changes {
		h, err := hashChange(dir, c.Path, c.Kind, false)
		if err != nil {
			return ""
		}
		sum.Write([]byte(c.Path + "\x00" + c.Kind + "\x00" + h + "\n"))
	}
	return hex.EncodeToString(sum.Sum(nil))
}

// groupChanges joins the changes by the stacks they belong to; a change that belongs to several stacks joins
// their groups.
func groupChanges(all []counted, list []stacks.Stack) []ChangeGroup {
	var groups []ChangeGroup
	for _, c := range all {
		next := ChangeGroup{Stacks: stacksOf(c, list), Changes: []Change{{Path: c.Path, Kind: kindOf(c.Code), Stack: c.stack}}}
		groups = slices.DeleteFunc(groups, func(g ChangeGroup) bool {
			together := len(g.Stacks) == 0 && len(next.Stacks) == 0 ||
				slices.ContainsFunc(g.Stacks, func(s string) bool { return slices.Contains(next.Stacks, s) })
			if together {
				next.Stacks = append(next.Stacks, g.Stacks...)
				next.Changes = append(next.Changes, g.Changes...)
			}
			return together
		})
		slices.Sort(next.Stacks)
		next.Stacks = slices.Compact(next.Stacks)
		groups = append(groups, next)
	}
	for _, g := range groups {
		slices.SortFunc(g.Changes, func(a, b Change) int { return strings.Compare(a.Path, b.Path) })
	}
	slices.SortFunc(groups, func(a, b ChangeGroup) int {
		if len(a.Stacks) == 0 || len(b.Stacks) == 0 {
			return len(b.Stacks) - len(a.Stacks)
		}
		return strings.Compare(a.Stacks[0], b.Stacks[0])
	})
	return groups
}

// stacksOf names the stacks a change belongs to: the one whose folder it lies in, the one whose settings it is
// and every one whose compose files refer to it.
func stacksOf(c counted, list []stacks.Stack) []string {
	var out []string
	for _, s := range list {
		if s.Name == c.stack || c.Path == stacks.SettingsPath(s.Name) || s.Uses(c.Path) {
			out = append(out, s.Name)
		}
	}
	return out
}

// judge sets why the group cannot be committed now, if anything holds it.
func (e *Engine) judge(g *ChangeGroup, list []stacks.Stack, operation string, unfit map[string]gitrepo.Unfit) {
	if operation != gitrepo.OpNone {
		g.Held = HeldConflict
		return
	}
	if i := slices.IndexFunc(g.Changes, func(c Change) bool { return c.Kind == ChangeConflict }); i >= 0 {
		g.Held, g.HeldBy = HeldConflict, g.Changes[i].Path
		return
	}
	e.mu.Lock()
	i := slices.IndexFunc(g.Stacks, func(name string) bool { _, busy := e.active[name]; return busy })
	e.mu.Unlock()
	if i >= 0 {
		g.Held, g.HeldBy = HeldRun, g.Stacks[i]
		return
	}
	for _, name := range g.Stacks {
		if err := stackErr(list, name); err != nil {
			g.Held, g.HeldBy, g.Cause = HeldUnreadable, name, e.text(err.Error())
			return
		}
	}
	for _, reason := range []struct {
		unfit gitrepo.Unfit
		held  string
	}{{gitrepo.UnfitNotRegular, HeldNotRegular}, {gitrepo.UnfitSecret, HeldSecret}} {
		if i := slices.IndexFunc(g.Changes, func(c Change) bool { return unfit[c.Path] == reason.unfit }); i >= 0 {
			g.Held, g.HeldBy = reason.held, path.Clean(g.Changes[i].Path)
			return
		}
	}
}
