package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/host/toolrelease"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// The parts of a recipe that is the signed release of a tool (recipe.Release). Package toolrelease works in the home of a
// user with the rights of that user; the parts here only read what it reports and say what it may write and remove.
const (
	partReleaseInstall = "release-install"
	partReleaseRemove  = "release-remove"
)

// releaseState is the journal state of both parts. The undo needs nothing but this and the release of the recipe.
type releaseState struct {
	Recipe string `json:"recipe"`
	// User is the user whose home has the tool, empty for the whole host.
	User string `json:"user,omitempty"`
	// Version is the version that is installed, or that a removal takes away.
	Version string `json:"version,omitempty"`
	// Files are the SHA-256 of the files, by entry: what an install writes, or what a removal takes away.
	Files map[string]string `json:"files,omitempty"`
	// Folders are the folders that were not there before an install.
	Folders []string `json:"folders,omitempty"`
	// Unit says that the service of the tool was set up before an install, without its program.
	Unit bool `json:"unit,omitempty"`
	// Done says that an install stood. The tool updates itself, so its files may then have another content since.
	Done bool `json:"done,omitempty"`
}

// releaseRun is one action on the release of a recipe on its way from the guard to the check.
type releaseRun struct {
	a       recipeActions
	rec     recipe.Recipe
	rel     recipe.Release
	values  map[string]string
	target  toolrelease.Target
	fetched toolrelease.Fetched
	state   releaseState
	entry   *recipe.Entry
}

// Release has the detection of a recipe look for the tool of a release.
func (p pkgReader) Release(ctx context.Context, rel recipe.Release, user string) (recipe.ReleaseFound, error) {
	return toolrelease.Find(ctx, p.env.FS, rel, user), nil
}

// guard finds the user the change is for, puts that user into the settings the state file keeps, and lets want refuse.
func (r *releaseRun) guard(want func(recipe.Detection) error) func(context.Context) error {
	return func(ctx context.Context) error {
		t, err := toolrelease.Resolve(toolrelease.Accounts(r.a.env.FS), r.rel, r.values[r.rel.UserSetting], ActingUID(ctx))
		if err != nil {
			return Refusef("%v. qhost changed nothing", err)
		}
		if r.target = t; t.User != "" {
			r.values[r.rel.UserSetting] = t.User
		}
		return r.detect(ctx, t.User, want)
	}
}

func (r *releaseRun) detect(ctx context.Context, user string, want func(recipe.Detection) error) error {
	st, err := readRecipeState()
	if err != nil {
		return err
	}
	d, err := recipe.DetectFor(ctx, pkgReader{r.a.env}, r.rec, st, user)
	if err != nil {
		return err
	}
	r.entry = d.Entry
	return want(d)
}

// look reports what is there at the target; what stops it is a refusal, since nothing changed yet.
func (r *releaseRun) look(ctx context.Context) (toolrelease.Report, error) {
	rep, err := toolrelease.Look(ctx, r.target, r.rel)
	if err != nil {
		return rep, Refusef("the files of %s cannot be read: %v. qhost changed nothing", r.rel.Program, err)
	}
	return rep, nil
}

// place says where the tool goes, before the user is known.
func (r *releaseRun) place() string {
	switch user := r.values[r.rel.UserSetting]; {
	case r.rel.UserSetting == "":
		return "/usr/local for the whole host"
	case user != "":
		return "~/.local of the user " + user + ", with the rights of this user"
	}
	return fmt.Sprintf("~/.local of the administrator who confirms this change, with the rights of this user "+
		"(root itself takes the only administrator of the host, and %s=<name> names another user)", r.rel.UserSetting)
}

func (r *releaseRun) statePart(verb string, input func(context.Context) recipeStateInput) (recipePart, error) {
	p, err := statePlan(verb, r.rec.Name, "", input)
	return recipePart{partState, p}, err
}

func (r *releaseRun) planInstall() (Plan, error) {
	state, err := r.statePart(stateSet, func(ctx context.Context) recipeStateInput {
		return recipeStateInput{Origin: recipe.OriginInstalled, Version: r.fetched.Version, Journal: EntryID(ctx), Settings: r.values, Revision: r.rec.Revision}
	})
	if err != nil {
		return Plan{}, err
	}
	parts := []recipePart{r.installPart(), state}
	tail := ""
	if r.rel.Unit != "" {
		tail = fmt.Sprintf("qhost starts nothing: %s sets up its service itself, and it updates itself.", r.rel.Program)
	}
	return composePlan(describe(r.rec, "Install", r.values, tail, parts), r.guard(wantInstallable(r.rec)), parts), nil
}

// installPart downloads and verifies the release while the state is captured, so that one without a valid signature is
// refused before anything changes, and then writes it to the target.
func (r *releaseRun) installPart() recipePart {
	return recipePart{partReleaseInstall, Plan{
		Sentence: fmt.Sprintf("Download the newest stable release of %s from github.com/%s, or the newest prerelease while there is no stable one, "+
			"check the signature of its checksums with the key built into qhost and the checksum of the archive, and write the program and its manpage to %s. "+
			"Without a valid signature nothing is installed, and a file that is there is never overwritten.", r.rel.Program, r.rel.Repository, r.place()),
		Commands:     []Command{{Argv: []string{stepReleaseInstall, r.rec.Name}, Builtin: true}},
		PartialSteps: true,
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			rep, err := r.look(ctx)
			if err != nil {
				return nil, err
			}
			if r.fetched, err = toolrelease.Fetch(ctx, r.rel, ""); err != nil {
				return nil, Refusef("%s is not installed: %v. qhost changed nothing", r.rel.Program, err)
			}
			for _, e := range slices.Sorted(maps.Keys(rep.Files)) {
				if rep.Files[e] != r.fetched.Sums[e] { // the same file is what an interrupted install left
					return nil, Refusef("%s is there already and qhost does not overwrite it. Look at it and move it away. qhost changed nothing", path.Join(r.target.Prefix, e))
				}
			}
			r.state = releaseState{Recipe: r.rec.Name, User: r.target.User, Version: r.fetched.Version, Files: r.fetched.Sums, Folders: rep.Missing, Unit: rep.Unit}
			return json.Marshal(r.state)
		},
		Resolve: func(context.Context) ([]Command, error) {
			return []Command{{Argv: releaseArgv(stepReleaseInstall, r.state), Builtin: true, Secret: r.fetched.Archive, SecretLabel: "the verified archive " + r.fetched.Name}}, nil
		},
		Seal: func(ctx context.Context) (json.RawMessage, error) {
			rep, err := toolrelease.Look(ctx, r.target, r.rel)
			r.state.Done = err == nil && maps.Equal(rep.Files, r.state.Files)
			return json.Marshal(r.state)
		},
		Check: func(ctx context.Context) error {
			rep, err := toolrelease.Look(ctx, r.target, r.rel)
			switch {
			case err != nil:
				return err
			case !maps.Equal(rep.Files, r.state.Files):
				return fmt.Errorf("the files of %s are not the ones of the release after the change", r.rel.Program)
			case rep.Version != r.state.Version:
				return fmt.Errorf("%s does not answer with its version %s after the change", r.target.Program(r.rel), r.state.Version)
			}
			return nil
		},
	}}
}

// releaseArgv is the command of a step as it is shown: the recipe, the user or the whole host, and the version.
func releaseArgv(step string, st releaseState) []string {
	return []string{step, st.Recipe, st.User, st.Version}
}

func (r *releaseRun) planTakeOver() (Plan, error) {
	version := ""
	state, err := r.statePart(stateSet, func(ctx context.Context) recipeStateInput {
		return recipeStateInput{Origin: recipe.OriginTakenOver, Version: version, Journal: EntryID(ctx), Settings: r.values, Revision: r.rec.Revision}
	})
	if err != nil {
		return Plan{}, err
	}
	guard := r.guard(func(d recipe.Detection) error {
		if d.Entry != nil && !d.Stale {
			return Refusef("%s is led by qhost already", r.rec.Name)
		}
		if d.Status != recipe.Foreign {
			return Refusef("%s is not there to take over (install it instead)", r.target.Program(r.rel))
		}
		return nil
	})
	own := func(ctx context.Context) error {
		if err := guard(ctx); err != nil {
			return err
		}
		rep, err := r.look(ctx)
		if err != nil {
			return err
		}
		if version = rep.Version; version == "" {
			return Refusef("%s does not answer as %s, so qhost does not take it over. qhost changed nothing", r.target.Program(r.rel), r.rel.Program)
		}
		return nil
	}
	tail := fmt.Sprintf("Nothing of the tool itself changes: qhost only records that it leads the %s in %s from now on.", r.rel.Program, r.place())
	parts := []recipePart{state}
	return composePlan(describe(r.rec, "Take over", r.values, tail, parts), own, parts), nil
}

func (r *releaseRun) planRemove() (Plan, error) {
	state, err := r.statePart(stateDelete, nil)
	if err != nil {
		return Plan{}, err
	}
	// The undo runs backwards: it downloads the release before it changes anything.
	parts := []recipePart{state, r.removePart()}
	guard := func(ctx context.Context) error {
		return r.detect(ctx, "", func(d recipe.Detection) error {
			if d.Entry == nil {
				return Refusef("%s is not led by qhost: install it or take it over first", r.rec.Name)
			}
			return nil
		})
	}
	tail := "Its data, its settings and the folders stay. For a tool that qhost took over nothing is removed, and qhost only ends its lead."
	return composePlan(describe(r.rec, "Remove", nil, tail, parts), guard, parts), nil
}

// removePart removes the program and its manpage if qhost installed them.
func (r *releaseRun) removePart() recipePart {
	return recipePart{partReleaseRemove, Plan{
		Sentence: fmt.Sprintf("Remove the program %s and its manpage from where qhost installed them, with the rights of their owner. "+
			"If it is installed again by an undo, the same version is downloaded and checked again.", r.rel.Program),
		Commands:     []Command{{Argv: []string{stepReleaseRemove, r.rec.Name}, Builtin: true}},
		PartialSteps: true,
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			r.state = releaseState{Recipe: r.rec.Name, User: r.entry.Settings[r.rel.UserSetting]}
			t, err := toolrelease.Resolve(toolrelease.Accounts(r.a.env.FS), r.rel, r.state.User, 0)
			if r.entry.Origin != recipe.OriginInstalled || errors.Is(err, toolrelease.ErrNoUser) {
				return json.Marshal(r.state)
			}
			if err != nil {
				return nil, Refusef("%v. qhost changed nothing", err)
			}
			r.target = t
			rep, err := r.look(ctx)
			if err != nil {
				return nil, err
			}
			if r.state.Files, err = r.removable(rep, nil); err != nil {
				return nil, err
			}
			if toolrelease.IsRelease(rep.Version) {
				r.state.Version = rep.Version
			}
			return json.Marshal(r.state)
		},
		Resolve: func(context.Context) ([]Command, error) {
			if len(r.state.Files) == 0 {
				return nil, nil
			}
			c, err := releaseCommand(stepReleaseRemove, r.state)
			return []Command{c}, err
		},
		Seal: func(ctx context.Context) (json.RawMessage, error) {
			if err := r.state.keepGone(ctx, r.a.env.FS, r.rel); err != nil {
				return nil, err
			}
			return json.Marshal(r.state)
		},
	}}
}

// removable are the files that may be removed: the ones with the content written says, and otherwise those of a program
// that answers as the tool, since it updates itself. Everything else is refused, also while its service is set up. Without
// the program nothing tells whose a manpage with another content is, so it stays.
func (r *releaseRun) removable(rep toolrelease.Report, written map[string]string) (map[string]string, error) {
	if _, there := rep.Files[path.Join("bin", r.rel.Program)]; !there {
		return onlyWritten(rep, written), nil
	}
	if rep.Unit {
		return nil, Refusef("the service %s of %s is still set up and would be left without its program. Run '%s' as %s first. qhost changed nothing",
			r.rel.Unit, r.rel.Program, r.rel.UnitRemove, r.target.User)
	}
	for _, e := range slices.Sorted(maps.Keys(rep.Files)) {
		if s := rep.Files[e]; s == "" || rep.Version == "" && s != written[e] {
			return nil, Refusef("%s is no longer what qhost installed and does not answer as %s, so it is not removed. Look at it and move it away yourself. qhost changed nothing",
				path.Join(r.target.Prefix, e), r.rel.Program)
		}
	}
	return rep.Files, nil
}

// onlyWritten are the files that are there with the content written says.
func onlyWritten(rep toolrelease.Report, written map[string]string) map[string]string {
	out := maps.Clone(rep.Files)
	maps.DeleteFunc(out, func(e, s string) bool { return s == "" || s != written[e] })
	return out
}

// keepGone leaves in the state of a removal the files that are gone, which its undo brings back.
func (st *releaseState) keepGone(ctx context.Context, fsys fs.FS, rel recipe.Release) error {
	if len(st.Files) == 0 {
		return nil
	}
	t, err := toolrelease.Resolve(toolrelease.Accounts(fsys), rel, st.User, 0)
	if err != nil {
		return err
	}
	rep, err := toolrelease.Look(ctx, t, rel)
	if err != nil {
		return err
	}
	maps.DeleteFunc(st.Files, func(e, _ string) bool { _, there := rep.Files[e]; return there })
	return nil
}
