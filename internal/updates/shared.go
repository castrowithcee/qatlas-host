package updates

import (
	"context"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/registry"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

// TextPeerFailed is stored for an image whose variable is shared with an image that could not be judged: the
// variable gets no version then, whatever this image's own registry answered.
const TextPeerFailed = "another image of the version variable could not be checked"

// variableImages returns the distinct images that use the variable as their tag, in the stack's order.
func variableImages(images []stacks.ImageVar, name string) []stacks.ImageVar {
	var out []stacks.ImageVar
	for _, img := range images {
		if img.Var == name && !slices.ContainsFunc(out, func(o stacks.ImageVar) bool { return o.Image == img.Image }) {
			out = append(out, img)
		}
	}
	return out
}

// detectionImages returns the images whose tag lists bound the versions of the variable: those of the variable
// itself, and, when the stack's settings put it in a group, those of every variable of the group. A version
// is only offered when every one of them has it.
func detectionImages(st stacks.Stack, name string) []stacks.ImageVar {
	if st.Rules == nil {
		return variableImages(st.Images, name)
	}
	group, vars := st.Rules.Update.GroupOf(name)
	if group == "" {
		return variableImages(st.Images, name)
	}
	var out []stacks.ImageVar
	for _, img := range st.Images {
		if slices.Contains(vars, img.Var) && !slices.ContainsFunc(out, func(o stacks.ImageVar) bool { return o.Image == img.Image }) {
			out = append(out, img)
		}
	}
	return out
}

// common returns the tags that every one of the images lists, in the order of the first listing. A listing
// that failed, or an invalid image reference (textBadImage), stops it: failed is then the index of that image
// and text says why, and there are no tags. Otherwise failed is -1. One image gives its listing as it is.
func (r *run) common(ctx context.Context, imgs []stacks.ImageVar) (tags []string, failed int, text string) {
	for i, img := range imgs {
		repo, err := registry.ParseRepo(img.Image)
		if err != nil {
			return nil, i, textBadImage
		}
		res := r.list(ctx, repo)
		if res.text != "" {
			return nil, i, res.text
		}
		if i == 0 {
			tags = res.tags
			continue
		}
		has := make(map[string]bool, len(res.tags))
		for _, t := range res.tags {
			has[t] = true
		}
		tags = slices.DeleteFunc(slices.Clone(tags), func(t string) bool { return !has[t] })
	}
	return tags, -1, ""
}

// variableTags is common for Plan: the tags of the variable's images as candidates, or the PlanError, or the
// context's error.
func (r *run) variableTags(ctx context.Context, st stacks.Stack, name string) ([]string, error) {
	tags, failed, text := r.common(ctx, detectionImages(st, name))
	if failed >= 0 && text == textBadImage {
		return nil, &PlanError{Kind: PlanRefused, Variable: name, Text: text}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if failed >= 0 {
		return nil, &PlanError{Kind: PlanRegistry, Variable: name, Text: text}
	}
	return tags, nil
}

// groupMembers returns the image of every variable that moves with img: img first, then the other variables
// of its update group that the stack uses, in the stack's order. A variable outside a group moves alone.
func groupMembers(st stacks.Stack, img stacks.ImageVar) []stacks.ImageVar {
	out := []stacks.ImageVar{img}
	group, vars := st.Rules.Update.GroupOf(img.Var)
	if group == "" {
		return out
	}
	for _, o := range st.Images {
		if o.Var != img.Var && slices.Contains(vars, o.Var) && !slices.ContainsFunc(out, func(m stacks.ImageVar) bool { return m.Var == o.Var }) {
			out = append(out, o)
		}
	}
	return out
}

// notWritable says why the version of the image cannot be changed by an update, or "" when it can. A version
// that only the compose file's default gives is written to .env, unless secrets.env sets the variable: that
// file wins at deploy, so a line in .env would have no effect.
func notWritable(st stacks.Stack, img stacks.ImageVar) string {
	switch img.Source {
	case stacks.SourceEnv:
		return ""
	case stacks.SourceDefault:
		keys, _, err := stacks.SecretKeys(st.Dir)
		switch {
		case err != nil:
			return "secrets.env cannot be read"
		case slices.Contains(keys, img.Var):
			return "the version is set in secrets.env, which qhost does not update"
		}
		return ""
	}
	return "the version is not set in the stack's .env"
}
