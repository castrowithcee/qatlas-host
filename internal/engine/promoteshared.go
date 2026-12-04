package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// variableGroups groups the distinct images of each version variable, in the order the variables first appear.
// A variable of one image gives a group of one. A variable that holds a whole image has none: promoting would
// write a bare tag into it.
func variableGroups(images []stacks.ImageVar) [][]stacks.ImageVar {
	var groups [][]stacks.ImageVar
	for _, img := range images {
		if img.Var == "" || img.Whole {
			continue
		}
		i := slices.IndexFunc(groups, func(g []stacks.ImageVar) bool { return g[0].Var == img.Var })
		switch {
		case i < 0:
			groups = append(groups, []stacks.ImageVar{img})
		case !slices.ContainsFunc(groups[i], func(o stacks.ImageVar) bool { return o.Image == img.Image }):
			groups[i] = append(groups[i], img)
		}
	}
	return groups
}

// mergeUpdateGroups joins the groups of the variables of one update group into one, at the place of the first,
// so that the group is promoted together or not at all.
func mergeUpdateGroups(groups [][]stacks.ImageVar, rules *stacks.Rules) [][]stacks.ImageVar {
	if rules == nil {
		return groups
	}
	var out [][]stacks.ImageVar
	at := map[string]int{}
	for _, g := range groups {
		name, _ := rules.Update.GroupOf(g[0].Var)
		if i, ok := at[name]; ok && name != "" {
			out[i] = append(out[i], g...)
			continue
		}
		at[name] = len(out)
		out = append(out, g)
	}
	return out
}

// variablesOf returns the distinct variables of the images, in order.
func variablesOf(group []stacks.ImageVar) []string {
	var out []string
	for _, img := range group {
		if !slices.Contains(out, img.Var) {
			out = append(out, img.Var)
		}
	}
	return out
}

// promoteVariable adds the step of one variable of the group to the preview, or notes it as unchanged when it
// already has the version. Every image of the variable is judged.
func (p *PromotePreview) promoteVariable(ctx context.Context, group []stacks.ImageVar, name, to string, src PromoteSource, check VersionCheck, digest ManifestDigest) error {
	var first *stacks.ImageVar
	for _, img := range group {
		if img.Var != name {
			continue
		}
		if first == nil {
			first = &img
			if img.Value == to {
				p.Unchanged = append(p.Unchanged, name)
				return nil
			}
		}
		if err := p.judge(ctx, img, to, src, check, digest); err != nil {
			return err
		}
	}
	p.Steps = append(p.Steps, VersionStep{Variable: name, From: first.Value, To: to})
	return nil
}

// sharedVersion returns the version the source runs the images of a variable in. ok is false when the source
// runs none of them. A source that runs only some of them, or runs them in different versions, gives
// ErrSharedVariable, since one step moves all the images of the variable. The images of an update group count
// as the images of one variable.
func sharedVersion(group []stacks.ImageVar, versions map[string]string) (to string, ok bool, err error) {
	parts := make([]string, len(group))
	known, same := 0, true
	for i, img := range group {
		v, has := versions[img.Image]
		if !has {
			parts[i] = img.Image + " (not run by the source)"
			continue
		}
		parts[i] = img.Image + " " + v
		if known > 0 && v != to {
			same = false
		}
		known, to = known+1, v
	}
	switch {
	case known == 0:
		return "", false, nil
	case known < len(group) || !same:
		return "", false, fmt.Errorf("%w: %s", ErrSharedVariable, strings.Join(parts, ", "))
	}
	return to, true, nil
}

// PromoteSkip is a version variable a promotion leaves alone and why.
type PromoteSkip struct {
	Variable, Reason string
}

// Why a promotion leaves a variable that holds a whole image alone.
const (
	skipWholeImage  = "the variable holds a whole image reference, which a promotion does not set"
	skipEnvironment = "a service starts this image itself and no container runs it, so there is no fingerprint to compare and a promotion does not set it"
)

// skippedVariables names each variable that variableGroups leaves out, once, with the reason.
func skippedVariables(images []stacks.ImageVar) []PromoteSkip {
	var out []PromoteSkip
	for _, img := range images {
		if !img.Whole || slices.ContainsFunc(out, func(s PromoteSkip) bool { return s.Variable == img.Var }) {
			continue
		}
		reason := skipWholeImage
		if img.Origin == stacks.OriginEnvironment {
			reason = skipEnvironment
		}
		out = append(out, PromoteSkip{img.Var, reason})
	}
	return out
}
