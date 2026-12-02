package updates

import (
	"context"
	"regexp"

	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/registry"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
	"github.com/castrowithcee/qatlas-host/internal/version"
)

// Preview is what a tag filter does for one image version variable. Error, a fixed text, is set when no
// preview could be made; the other fields are then partly empty.
type Preview struct {
	Variable, Image, Current string
	// Filter is the filter that was applied: the given one, else Suggested.Filter.
	Filter    string
	Suggested version.Suggestion
	// Tags are all tags that pass Filter and that a selection would consider, newest first.
	Tags []string
	// Selected is the version a selection would pick with Filter and the ceiling of the stack; the current
	// one if nothing is higher.
	Selected string
	// Label is the value of the image label that names the source repository, from the selected tag; "" if
	// there is none or it cannot be read.
	Label string
	Error string
}

// sourceLabel is the image label that names the source repository.
const sourceLabel = "org.opencontainers.image.source"

// Preview asks the registries, with the clients and limits of a check, for the tags of the image variables
// of st (only variable if it is not empty) and applies filter to them, or the filter derived from the current
// version if filter is nil. A variable of several images considers the tags all of them have. It reads only. It returns the context's error if the context ends first.
func (d *Detector) Preview(ctx context.Context, st stacks.Stack, variable string, filter *regexp.Regexp) ([]Preview, error) {
	run := &run{d: d, clients: map[string]*registry.Client{}, creds: map[string]error{}, tags: map[string]tagResult{}}
	var out []Preview
	seen := map[string]bool{}
	for _, img := range st.Images {
		if seen[img.Var] || variable != "" && img.Var != variable || len(out) == engine.MaxUpdateItems {
			continue
		}
		seen[img.Var] = true
		out = append(out, run.preview(ctx, st, img, filter))
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (r *run) preview(ctx context.Context, st stacks.Stack, img stacks.ImageVar, given *regexp.Regexp) Preview {
	p := Preview{Variable: clip(img.Var), Image: clip(img.Image), Current: clip(img.Value)}
	fail := func(text string) Preview {
		p.Error = text
		return p
	}
	if img.Value == "" {
		return fail(textNoValue)
	}
	sug, ok := version.SuggestFilter(img.Value)
	if !ok || len(img.Value) > 128 {
		if parts, split := version.Split(img.Value); split && parts.Prerelease {
			return fail(textPrerelease)
		}
		return fail(textNotSemver)
	}
	p.Suggested = sug
	applied := given
	if applied == nil {
		applied = regexp.MustCompile(sug.Filter)
	}
	p.Filter = clip(applied.String())
	// Only versions every image of the variable has.
	tags, failed, text := r.common(ctx, variableImages(st.Images, img.Var))
	if failed >= 0 {
		return fail(text)
	}
	repo, err := registry.ParseRepo(img.Image)
	if err != nil {
		return fail(textBadImage)
	}
	p.Tags = version.Matching(img.Value, tags, applied)
	in := version.Input{Current: img.Value, Candidates: tags, Filter: applied}
	if st.Rules != nil {
		in.Ceiling = st.Rules.Update.Ceiling
	}
	sel, err := version.Select(in)
	if err != nil {
		return fail(textBadCeiling)
	}
	p.Selected = clip(sel.Selected)
	if c, _ := r.client(repo.Host); c != nil {
		if labels, err := c.Labels(ctx, repo, sel.Selected); err == nil {
			p.Label = labels[sourceLabel]
		}
	}
	return p
}
