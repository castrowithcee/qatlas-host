package updates

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/registry"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
	"github.com/castrowithcee/qatlas-host/internal/version"
)

// Kinds of a PlanError.
const (
	// PlanRefused: the stack cannot be updated as it is, whatever the version.
	PlanRefused = "refused"
	// PlanVersion: the requested version cannot be taken.
	PlanVersion = "version"
	// PlanRegistry: the registry could not be asked.
	PlanRegistry = "registry"
)

// PlanError is why no update could be planned. Text is fixed, apart from the variable name, and fit to show.
type PlanError struct {
	Kind     string
	Variable string
	Text     string
}

func (e *PlanError) Error() string {
	if e.Variable == "" {
		return e.Text
	}
	return clip(e.Variable) + ": " + e.Text
}

// updatable refuses a stack that has no readable files or no settings, whatever the version.
func updatable(st stacks.Stack) error {
	refuse := func(text string) error { return &PlanError{Kind: PlanRefused, Text: text} }
	switch {
	case st.Err != nil:
		return refuse("the stack cannot be read")
	case st.EnvErr != nil:
		return refuse("the stack is deploy-only: " + st.EnvErr.Error())
	case st.Rules == nil:
		return refuse("the stack has no settings and is never updated; set them in the qhost TUI or with 'qhost stack settings set'")
	}
	return nil
}

// PromoteCheck returns the judge for moving one image variable of the stack to a version taken from another
// stack: it asks the registry as Plan does for a chosen version, in one jump, under the stack's variant filter.
// A version that is not higher gives version.ErrNotHigher. The stack is refused as Plan refuses it. The judge
// keeps the tag lists it fetched and is not for concurrent use.
func (d *Detector) PromoteCheck(st stacks.Stack) (engine.VersionCheck, error) {
	if err := updatable(st); err != nil {
		return nil, err
	}
	run := &run{d: d, clients: map[string]*registry.Client{}, creds: map[string]error{}, tags: map[string]tagResult{}}
	return func(ctx context.Context, img stacks.ImageVar, to string) error {
		repo, err := registry.ParseRepo(img.Image)
		if err != nil {
			return &PlanError{Kind: PlanRefused, Variable: img.Var, Text: textBadImage}
		}
		res := run.list(ctx, repo)
		if err := ctx.Err(); err != nil {
			return err
		}
		if res.text != "" {
			return &PlanError{Kind: PlanRegistry, Variable: img.Var, Text: res.text}
		}
		in := version.Input{Current: img.Value, Candidates: res.tags, Ceiling: st.Rules.Update.Ceiling, Filter: st.Rules.Update.Tags[img.Var]}
		if _, err := version.Path(in, to, false); err != nil {
			if errors.Is(err, version.ErrNotHigher) {
				return err
			}
			return &PlanError{Kind: PlanVersion, Variable: img.Var, Text: err.Error()}
		}
		return nil
	}, nil
}

// PromoteDigest returns the engine's way to ask the registry for the manifest digest of a tag, with the same
// credentials and clients a PromoteCheck judge uses. A failure is a PlanError of kind PlanRegistry.
func (d *Detector) PromoteDigest() engine.ManifestDigest {
	run := &run{d: d, clients: map[string]*registry.Client{}, creds: map[string]error{}, tags: map[string]tagResult{}}
	return func(ctx context.Context, img stacks.ImageVar, tag string) (string, error) {
		repo, err := registry.ParseRepo(img.Image)
		if err != nil {
			return "", &PlanError{Kind: PlanRefused, Variable: img.Var, Text: textBadImage}
		}
		c, text := run.client(repo.Host)
		if c == nil {
			return "", &PlanError{Kind: PlanRegistry, Variable: img.Var, Text: text}
		}
		got, err := c.Digest(ctx, repo, tag)
		if err != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			return "", &PlanError{Kind: PlanRegistry, Variable: img.Var, Text: classify(ctx, err, repo.Host)}
		}
		return got, nil
	}
}

// Plan returns the steps that update the stack, from the tags the registries list now. Without target, every
// image version variable whose rules allow a newer version moves to the version detection would select; with
// target, one image version variable moves to target, which may lie above the ceiling: the one named by
// variable, or the stack's only one when variable is empty; no other variable is considered. A move across
// major versions under update.major stepwise visits the highest version of every major version on the way.
// A variable that is the tag of several images only moves to a version every one of them has, and a failed
// listing of any of them fails the variable. The variables of an update group move together in one step
// (VersionStep.Also), to a version all of them have; a group whose variables are not on one version is refused,
// and so is the group when one of its variables cannot be written. A version locked for any of them cuts the
// path for all. The steps keep the order of the stack's images, a group at its first variable; a stack with
// nothing to update has no steps. It only reads.
//
// Without target, a variable is left out when its path would visit the version failed[variable], a version
// whose update failed and was rolled back; failed is not consulted with target.
func (d *Detector) Plan(ctx context.Context, st stacks.Stack, target, variable string, failed map[string]string) ([]engine.VersionStep, error) {
	return d.Planner()(ctx, st, target, variable, failed)
}

// Planner returns a Plan for the stacks of one request. It asks a registry for a repository once, however many of the
// stacks use it, and is not for concurrent use.
func (d *Detector) Planner() func(ctx context.Context, st stacks.Stack, target, variable string, failed map[string]string) ([]engine.VersionStep, error) {
	return (&run{d: d, clients: map[string]*registry.Client{}, creds: map[string]error{}, tags: map[string]tagResult{}}).plan
}

func (r *run) plan(ctx context.Context, st stacks.Stack, target, variable string, failed map[string]string) ([]engine.VersionStep, error) {
	if err := updatable(st); err != nil {
		return nil, err
	}
	var vars []stacks.ImageVar
	for _, img := range st.Images {
		if !slices.ContainsFunc(vars, func(v stacks.ImageVar) bool { return v.Var == img.Var }) {
			vars = append(vars, img)
		}
	}
	if target != "" {
		var err error
		if vars, err = narrow(vars, variable); err != nil {
			return nil, err
		}
	}

	var steps []engine.VersionStep
	var done []string
	for _, img := range vars {
		if slices.Contains(done, img.Var) {
			continue
		}
		members := groupMembers(st, img)
		for _, m := range members {
			done = append(done, m.Var)
		}
		got, err := r.planGroup(ctx, st, members, target, failed)
		if err != nil {
			return nil, err
		}
		steps = append(steps, got...)
	}
	return steps, nil
}

// planGroup returns the steps of one variable and the variables that move with it, the first of members
// leading, or none when there is nothing to update.
func (r *run) planGroup(ctx context.Context, st stacks.Stack, members []stacks.ImageVar, target string, failed map[string]string) ([]engine.VersionStep, error) {
	img := members[0]
	refuse := func(variable, text string) error {
		return &PlanError{Kind: PlanRefused, Variable: variable, Text: text}
	}
	for _, m := range members[1:] {
		if m.Value != img.Value {
			return nil, refuse(m.Var, "it is in the update group with "+clip(img.Var)+", which has another version")
		}
	}
	tags, err := r.variableTags(ctx, st, img.Var)
	if err != nil {
		return nil, err
	}
	in := version.Input{Current: img.Value, Candidates: tags, Ceiling: st.Rules.Update.Ceiling, Filter: st.Rules.Update.Tags[img.Var],
		LineMinor: st.Rules.Update.Line[img.Var] == stacks.LineMinor}
	to := target
	if to == "" {
		sel, err := version.Select(in)
		if err != nil {
			return nil, refuse(img.Var, textBadCeiling)
		}
		if sel.Status != version.StatusUpdate {
			return nil, nil
		}
		to = sel.Selected
	}
	path, err := version.Path(in, to, st.Rules.Update.Major == stacks.MajorStepwise)
	if err != nil {
		// Path's errors are fixed texts.
		return nil, &PlanError{Kind: PlanVersion, Variable: img.Var, Text: err.Error()}
	}
	var also []string
	for _, m := range members {
		path = beforeLocked(path, target, failed[m.Var])
		if m.Var != img.Var {
			also = append(also, m.Var)
		}
	}
	if len(path) == 0 {
		return nil, nil
	}
	if m, text := firstNotWritable(st, members); text != "" {
		return nil, refuse(m, text)
	}
	var steps []engine.VersionStep
	from := img.Value
	for _, v := range path {
		steps = append(steps, engine.VersionStep{Variable: img.Var, Also: also, From: from, To: v})
		from = v
	}
	return steps, nil
}

// firstNotWritable returns the first variable of members that an update cannot write, and why.
func firstNotWritable(st stacks.Stack, members []stacks.ImageVar) (variable, text string) {
	for _, m := range members {
		if text := notWritable(st, m); text != "" {
			return m.Var, text
		}
	}
	return "", ""
}

// beforeLocked cuts the path before the locked version, which is never planned automatically; a target given by
// hand ignores the lock.
func beforeLocked(path []string, target, locked string) []string {
	if i := slices.Index(path, locked); target == "" && locked != "" && i >= 0 {
		return path[:i]
	}
	return path
}

// narrow returns the one variable a target applies to: the one named by variable, or the only one.
func narrow(vars []stacks.ImageVar, variable string) ([]stacks.ImageVar, error) {
	names := make([]string, len(vars))
	for i, v := range vars {
		names[i] = clip(v.Var)
	}
	switch {
	case variable != "":
		i := slices.IndexFunc(vars, func(v stacks.ImageVar) bool { return v.Var == variable })
		if i < 0 {
			return nil, &PlanError{Kind: PlanVersion, Text: "the stack has no image version variable " + clip(variable) +
				"; its variables are " + strings.Join(names, ", ")}
		}
		return []stacks.ImageVar{vars[i]}, nil
	case len(vars) != 1:
		return nil, &PlanError{Kind: PlanVersion, Text: "the stack has several image version variables; name one with --var: " +
			strings.Join(names, ", ")}
	}
	return vars, nil
}
