// Package recipe is the framework of the software recipes: a recipe is fixed data in the binary that installs
// and sets up one tool from a closed set of building blocks (Package, Source, Release, File, Service, Verify). It has no
// block that runs a script or a free command, so everything a recipe can do to the host is visible in the
// blocks. The package holds only definitions, the check of settings, the rendering of templates, the stored
// state and the live detection. Turning blocks into root actions is the job of the host changes.
package recipe

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// Text is a screen text in both languages of the interface.
type Text struct{ EN, DE string }

// In returns the text for lang, "de" for German and English for everything else.
func (t Text) In(lang string) string {
	if lang == "de" && t.DE != "" {
		return t.DE
	}
	return t.EN
}

// NamePattern is the form of a recipe name; it is also part of file and credential names.
var NamePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)

// Clash is a set of packages of another tool and the notice shown when any of them is installed.
type Clash struct {
	Packages []string
	Notice   Text
}

// Recipe describes one tool.
type Recipe struct {
	Name    string
	Title   Text
	Summary Text
	// Settings are the fields of the form of the recipe, in the kinds of the kit.
	Settings []Setting
	// Together, when set, checks the values against each other, after each passed its own check and the defaults are
	// filled in. Its error text must not hold a value.
	Together func(map[string]string) error
	// Others are package sets of other builds of the same tool, for example the distribution's own package, or the
	// core of Packages without its plugins (a set may share packages with Packages). A host that has all packages
	// of one set, and not all of Packages, has the tool: it is Foreign, and qhost takes it over without replacing
	// a package.
	Others [][]string
	// Clashes name packages of another tool that does not go with this one, for example Podman next to Docker.
	// Detection reports one that is installed, and nothing ever removes it.
	Clashes []Clash
	// Steps run in this order to install and again, minus the package and source steps, to configure.
	Steps []Step
	// Backends lists the package managers ("apt", "dnf") whose package sources of the distribution have the
	// packages of the recipe; none means all. Installing on another one is refused, taking over stays possible.
	Backends []string
	// MinVersions maps a package to the oldest upstream version (digits and dots) that has what the tool is
	// needed for; an installed version below it is reported, never changed.
	MinVersions map[string]string
	// Templates holds the files the File steps name, as text/template files.
	Templates fs.FS
	// Revision counts the changes of Steps and Templates since the state file records it. It is 0 at first and goes up by
	// one with every change, which a test of the recipes holds; the version of an image is no such change.
	Revision int
	// Corrections are those of the changes that a host needs too where the tool is installed already.
	Corrections []Correction
}

// InstallableOn says whether the recipe can install its packages with the package manager backend.
func (r Recipe) InstallableOn(backend string) bool {
	return len(r.Backends) == 0 || slices.Contains(r.Backends, backend)
}

// For returns the recipe with the package names of the package manager backend. Whoever reads or changes the
// packages of a host works with this form.
func (r Recipe) For(backend string) Recipe {
	if backend != "dnf" {
		return r
	}
	r.Steps = slices.Clone(r.Steps)
	for i, s := range r.Steps {
		if p, ok := s.(Package); ok && len(p.RPMNames) > 0 {
			p.Names, p.RPMNames = p.RPMNames, nil
			r.Steps[i] = p
		}
	}
	return r
}

// Packages returns the packages of all Package steps, in order, each once.
func (r Recipe) Packages() []string {
	var out []string
	for _, s := range r.Steps {
		if p, ok := s.(Package); ok {
			for _, n := range p.Names {
				if !slices.Contains(out, n) {
					out = append(out, n)
				}
			}
		}
	}
	return out
}

// Validate checks the definition: every step, every setting and that every template renders with the
// defaults. A recipe that fails is a programming error and never registered.
func (r Recipe) Validate() error {
	if !NamePattern.MatchString(r.Name) {
		return fmt.Errorf("recipe name %q is not valid", r.Name)
	}
	if r.Title.EN == "" || r.Title.DE == "" || r.Summary.EN == "" || r.Summary.DE == "" {
		return fmt.Errorf("recipe %s needs a title and a summary in English and German", r.Name)
	}
	keys := map[string]bool{}
	for _, s := range r.Settings {
		if err := s.validate(); err != nil {
			return fmt.Errorf("recipe %s: setting %s: %w", r.Name, s.Key, err)
		}
		if keys[s.Key] {
			return fmt.Errorf("recipe %s: setting %s is defined twice", r.Name, s.Key)
		}
		keys[s.Key] = true
	}
	if err := r.checkDetectable(); err != nil {
		return err
	}
	paths := map[string]bool{}
	for i, s := range r.Steps {
		if err := validateStep(r, s); err != nil {
			return fmt.Errorf("recipe %s: step %d: %w", r.Name, i+1, err)
		}
		for _, f := range s.files() {
			if paths[f] {
				return fmt.Errorf("recipe %s: %s is written twice", r.Name, f)
			}
			paths[f] = true
		}
	}
	return errors.Join(r.checkCorrections(), r.checkTemplates())
}

// checkDetectable refuses a recipe that installs no package and no release and is no container recipe: nothing would
// show that it is there.
func (r Recipe) checkDetectable() error {
	_, container := r.Stack()
	_, release := r.Release()
	if len(r.Packages()) == 0 && !container && !release {
		return fmt.Errorf("recipe %s installs no package, so it cannot be detected", r.Name)
	}
	return r.validateOthers()
}

// validateOthers checks the clashes, the other builds and the minimum versions, which both name packages of the recipe.
func (r Recipe) validateOthers() error {
	if err := r.checkMinVersions(); err != nil {
		return err
	}
	for _, c := range r.Clashes {
		for _, n := range c.Packages {
			if err := pkgmgr.ValidPackage(n); err != nil {
				return fmt.Errorf("recipe %s: %w", r.Name, err)
			}
		}
		if len(c.Packages) == 0 || c.Notice.EN == "" || c.Notice.DE == "" {
			return fmt.Errorf("recipe %s: a clash needs packages and a notice in both languages", r.Name)
		}
	}
	for _, set := range r.Others {
		for _, n := range set {
			if err := pkgmgr.ValidPackage(n); err != nil {
				return fmt.Errorf("recipe %s: %w", r.Name, err)
			}
		}
		// A set that holds every package of the recipe would never be told from the recipe itself.
		if len(set) == 0 || !slices.ContainsFunc(r.Packages(), func(n string) bool { return !slices.Contains(set, n) }) {
			return fmt.Errorf("recipe %s: a set of another build is empty or holds every package of the recipe", r.Name)
		}
	}
	return nil
}

// validateStep checks the step alone and, for a step that names settings of the recipe, against them.
func validateStep(r Recipe, s Step) error {
	if err := s.validate(); err != nil {
		return err
	}
	if c, ok := s.(interface{ check(Recipe) error }); ok {
		return c.check(r)
	}
	return nil
}

func (r Recipe) checkMinVersions() error {
	for pkg, v := range r.MinVersions {
		if !slices.Contains(r.Packages(), pkg) || !versionPattern.MatchString(v) {
			return fmt.Errorf("recipe %s: minimum version %q for %q is not valid", r.Name, v, pkg)
		}
	}
	return nil
}

// checkTemplates renders with the defaults, which proves that every template parses and names known
// non-secret settings only. A source that has one form only is no failure here: a host of the other family
// refuses it when it installs.
func (r Recipe) checkTemplates() error {
	for _, backend := range []string{"apt", "dnf"} {
		if _, err := r.Files(backend, r.defaults()); err != nil && !errors.Is(err, ErrNoSource) && !errors.Is(err, ErrNoEPELKey) {
			return fmt.Errorf("recipe %s: %w", r.Name, err)
		}
	}
	return nil
}

// defaults is a value for every setting, for the check of the templates: the default, else a stand-in.
func (r Recipe) defaults() map[string]string {
	v := map[string]string{}
	for _, s := range r.Settings {
		v[s.Key] = s.Default
		if v[s.Key] == "" && !s.Secret() {
			v[s.Key] = "example"
			if s.Kind == tui.FieldPath {
				v[s.Key] = "/example"
			}
			if s.Kind == tui.FieldChoice && len(s.Choices) > 0 {
				v[s.Key] = s.Choices[0]
			}
		}
	}
	maps.Copy(v, standInHost)
	return v
}

// RenderedFile is a file the recipe writes, with its final content.
type RenderedFile struct {
	Path    string
	Content []byte
}

// Files renders the files of every Source and File step for the package manager backend ("apt" or "dnf") with the
// checked settings, in step order. Only non-secret settings reach a template. A Source without a form for the
// backend is ErrNoSource.
func (r Recipe) Files(backend string, values map[string]string) ([]RenderedFile, error) {
	var out []RenderedFile
	for _, s := range r.Steps {
		files, err := s.render(r, backend, values)
		if err != nil {
			return nil, err
		}
		out = append(out, files...)
	}
	return out, nil
}

// Units returns the units of the Service steps, in order.
func (r Recipe) Units() []string {
	var out []string
	for _, s := range r.Steps {
		if sv, ok := s.(Service); ok {
			out = append(out, sv.Unit)
		}
	}
	return out
}

// Registry is the set of the recipes of a build.
type Registry struct {
	byName map[string]Recipe
	names  []string
}

// NewRegistry validates the recipes and returns their registry; a duplicate name is an error.
func NewRegistry(recipes ...Recipe) (*Registry, error) {
	r := &Registry{byName: map[string]Recipe{}}
	for _, rec := range recipes {
		if err := rec.Validate(); err != nil {
			return nil, err
		}
		if _, dup := r.byName[rec.Name]; dup {
			return nil, fmt.Errorf("recipe %s is registered twice", rec.Name)
		}
		r.byName[rec.Name] = rec
		r.names = append(r.names, rec.Name)
	}
	slices.Sort(r.names)
	return r, nil
}

func (r *Registry) Get(name string) (Recipe, bool) {
	rec, ok := r.byName[name]
	return rec, ok
}

// For returns the registry with every recipe as Recipe.For gives it for the package manager backend.
func (r *Registry) For(backend string) *Registry {
	out := &Registry{byName: make(map[string]Recipe, len(r.byName)), names: r.names}
	for name, rec := range r.byName {
		out.byName[name] = rec.For(backend)
	}
	return out
}

// Names lists the recipe names in order.
func (r *Registry) Names() []string { return slices.Clone(r.names) }

// Unknown is the refusal text for a name that is no recipe, with the known names.
func (r *Registry) Unknown(name string) error {
	return fmt.Errorf("%q is not a recipe; the recipes are: %s", name, strings.Join(r.names, ", "))
}
