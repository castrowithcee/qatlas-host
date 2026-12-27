package hostchange

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// cutOffParts completes the states of the parts of a recipe action that did not finish. A part that does not stand gets a
// state whose undo does nothing or is right in every state, as that of a service that is turned off again.
func (a recipeActions) cutOffParts(ctx context.Context, js *recipeJournalState) error {
	c := stackCut{parts: js.Parts}
	bound, err := stackService.Bound(ctx, recipe.StackRoot)
	c.bound = err == nil && bound
	for i := range js.Parts {
		p := &js.Parts[i]
		if len(p.State) == 0 || string(p.State) == noFileState {
			continue
		}
		complete := a.cutOffPart(p.Kind)
		if complete == nil {
			complete = c.part(p.Kind)
		}
		if complete == nil {
			continue
		}
		if p.State, err = complete(ctx, p.State); err != nil {
			return err
		}
	}
	return nil
}

type completeState = func(context.Context, json.RawMessage) (json.RawMessage, error)

func (a recipeActions) cutOffPart(kind string) completeState {
	switch kind {
	case partFile:
		return cutOff(func(_ context.Context, st *fileState) error { return st.settle(nil) })
	case partState:
		return cutOff(cutOffRecipeState)
	case partPkgInstall:
		return cutOff(func(ctx context.Context, st *recipePkgState) (err error) {
			st.Names, _, err = a.installedAmong(ctx, st.Names)
			return err
		})
	case partPkgRemove:
		return cutOff(func(ctx context.Context, st *recipePkgState) (err error) {
			_, st.Names, err = a.installedAmong(ctx, st.Names)
			return err
		})
	case partStackFiles, partModuleRemove, partOwnRemove:
		return cutOff(func(_ context.Context, st *[]removeState) (err error) {
			*st, err = sealRemoved(*st)
			return err
		})
	case partLogin:
		return cutOff(cutOffLogin)
	case partCrowdSecCollections:
		return cutOff(cutOffCollections)
	case partReleaseRemove:
		return cutOff(cutOffReleaseRemoval)
	}
	return nil
}

// cutOffRecipeState: an entry of the state file that differs from before is of this change when it names the change. The
// content of any other change of the file is recorded before.
func cutOffRecipeState(ctx context.Context, st *fileState) error {
	return st.settle(func(now []byte) bool {
		if st.halfBack(now) {
			return true
		}
		was, wasErr := recipe.ParseState(st.Content)
		is, isErr := recipe.ParseState(now)
		if wasErr != nil || isErr != nil {
			return false
		}
		for name, e := range is.Recipes {
			if old, ok := was.Recipes[name]; (!ok || !reflect.DeepEqual(old, e)) && !slices.Contains(e.Journal, EntryID(ctx)) {
				return false
			}
		}
		for name := range was.Recipes {
			if _, ok := is.Recipes[name]; !ok {
				return false
			}
		}
		return true
	})
}

// cutOffCollections leaves the collections that are installed. Without cscli there is none.
func cutOffCollections(ctx context.Context, st *recipeCollectionsState) error {
	if len(st.Names) == 0 {
		return nil
	}
	have, err := installedCollections(ctx)
	st.Names = slices.DeleteFunc(st.Names, func(n string) bool { return !slices.Contains(have, n) })
	return err
}

// cutOffLogin: a host that is signed in as before was not signed in by the change, or it is the same host in the same
// network after it.
func cutOffLogin(ctx context.Context, st *recipeLoginState) error {
	if st.Ran && st.Before != "" && st.Before == loginIdentity(ctx) {
		st.Ran = false
	}
	return nil
}

// loginIdentity names the network the host is signed in to and the host in it; empty when it is not signed in or that
// cannot be read.
func loginIdentity(ctx context.Context) string {
	s, err := tailscaleState(ctx)
	if err != nil || s.State != recipe.TailscaleConnected || s.Network == "" {
		return ""
	}
	return fmt.Sprintln(s.State, s.Network, s.Name, s.Addresses)
}

// stackCut is what the parts of a stack need of each other.
type stackCut struct {
	parts []recipePartState
	bound bool
}

func (c stackCut) part(kind string) completeState {
	switch kind {
	case partStackHead:
		return cutOff(func(_ context.Context, st *stackHeadState) error {
			if !c.bound { // there is no repository to commit to and no stack to start
				st.Files, st.Uncommitted, st.Start = nil, nil, false
			}
			return nil
		})
	case partStackHalt:
		return cutOff(c.halt)
	case partProxyRoutes:
		if !c.bound {
			return func(context.Context, json.RawMessage) (json.RawMessage, error) {
				return json.RawMessage(noFileState), nil
			}
		}
	}
	return nil
}

// halt tells, as the seal of stackHaltPlan, whether the deploy service knows the stack.
func (c stackCut) halt(ctx context.Context, st *stackHeadState) error {
	st.Committed = false
	for _, p := range c.parts {
		var head stackHeadState
		if p.Kind != partStackHead || json.Unmarshal(p.State, &head) != nil || head.Recipe != st.Recipe ||
			!c.bound || len(existingOf(stackFiles(head.Recipe, head.Files))) == 0 {
			continue
		}
		left, err := stackService.Changed(ctx, recipe.StackRoot, stackPaths(head.Recipe, head.Files))
		st.Committed = err == nil && len(left) == 0
	}
	return nil
}

func stackFiles(name string, files []string) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = recipe.StackDir(name) + "/" + f
	}
	return out
}

// writesState records in st the content of the state file after the commands. The version of a package is known only once
// it is installed; such a change is told by the entry (cutOffRecipeState).
func (st *fileState) writesState(ctx context.Context, cmds []Command) error {
	next, err := recipe.ParseState(st.Content)
	for _, c := range cmds {
		if err != nil || c.Argv[1] == stateSet && c.Argv[len(c.Argv)-1] != "" {
			return err
		}
		next, err = applyRecipeState(next, c)
	}
	if err != nil {
		return err
	}
	data, err := next.Marshal()
	if err == nil {
		st.writes(ctx, data)
	}
	return err
}
