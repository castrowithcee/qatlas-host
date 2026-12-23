package service

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// stackRef is a stack of the working copy of a source.
type stackRef struct {
	src *source
	st  stacks.Stack
}

// resolution is who owns which stack name across the sources.
type resolution struct {
	// all are the stacks of every readable working copy in source order, owned or not; owned are those that
	// own their name, by name. held are the new stacks held back, which neither of the two has.
	all, owned, held []stackRef
	// owner maps a name to its source, also a name only a source's state still deploys.
	owner map[string]*source
	// blocked maps a source to its stacks whose name another source owns, with the reason.
	blocked map[*source]map[string]string
	// readable counts the sources whose working copy could be read.
	readable int
}

// candidate is a source that competes for a stack name; st is nil when its working copy does not list it.
type candidate struct {
	src  *source
	rank int
	st   *stacks.Stack
}

// The ranks of a candidate, the higher one wins.
const (
	rankHeld = iota
	rankListed
	rankRan
	rankDeployed
)

func rankOf(snap engine.Snapshot, name string) int {
	st := snap.State.Stacks[name]
	switch {
	case st.Deployed != "":
		return rankDeployed
	case st.LastRun != nil || snap.Active[name] != "":
		return rankRan
	case snap.State.HoldsBack(name):
		return rankHeld
	}
	return rankListed
}

// load reads the stacks of the working copy; those the engine knows are read whatever the bounds of a reading say.
func (src *source) load() ([]stacks.Stack, error) { return src.eng.LoadStacks(src.conf.Path) }

// resolve decides the owner of every stack name. Compose separates containers, networks and volumes by project
// name only, so a name is deployed from one source alone. A source competes for a name it lists, and for one
// its state still has deployed and not removed, so a working copy that cannot be read for a while loses
// nothing. The deployed stack wins, then one that has run, and among equals the source bound first; a stack
// held back never wins over another. The decision rests on the persisted state and the source order alone, so it
// is the same after a restart.
func (s *sourceSet) resolve() resolution {
	r := resolution{owner: map[string]*source{}, blocked: map[*source]map[string]string{}}
	cands := map[string][]candidate{}
	for _, src := range s.sources() {
		snap, _ := src.eng.Snapshot()
		list, err := src.load()
		if err == nil {
			r.readable++
		}
		listed := map[string]bool{}
		for i := range list {
			st := &list[i]
			listed[st.Name] = true
			c := candidate{src, rankOf(snap, st.Name), st}
			if c.rank == rankHeld {
				r.held = append(r.held, stackRef{src, *st})
			} else {
				r.all = append(r.all, stackRef{src, *st})
			}
			cands[st.Name] = append(cands[st.Name], c)
		}
		for name, st := range snap.State.Stacks {
			if !listed[name] && st.Deployed != "" && !st.Removed {
				cands[name] = append(cands[name], candidate{src, rankDeployed, nil})
			}
		}
	}
	for name, cs := range cands {
		r.decide(name, cs)
	}
	slices.SortStableFunc(r.owned, func(a, b stackRef) int { return cmp.Compare(a.st.Name, b.st.Name) })
	return r
}

// decide gives the name to the best of its candidates, which are in source order, and blocks the others.
func (r *resolution) decide(name string, cs []candidate) {
	best := cs[0]
	for _, c := range cs[1:] {
		if c.rank > best.rank {
			best = c
		}
	}
	r.owner[name] = best.src
	if best.st != nil && best.rank != rankHeld {
		r.owned = append(r.owned, stackRef{best.src, *best.st})
	}
	for _, c := range cs {
		if c.src == best.src || c.st == nil {
			continue
		}
		if r.blocked[c.src] == nil {
			r.blocked[c.src] = map[string]string{}
		}
		r.blocked[c.src][name] = fmt.Sprintf("the stack folder %s already uses the name %s; this stack is not "+
			"deployed while that name is taken: give one of them another Compose project name", best.src.conf.Path, name)
	}
}
