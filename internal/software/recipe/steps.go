package recipe

import (
	"bytes"
	"errors"
	"fmt"
	iofs "io/fs"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"text/template"
	"unicode"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// Step is one building block of a recipe. The set is closed: only this package defines steps.
type Step interface {
	validate() error
	// files lists the paths the step writes.
	files() []string
	render(r Recipe, backend string, values map[string]string) ([]RenderedFile, error)
}

// Package installs packages with the package manager of the host, and removes them again.
type Package struct {
	Names []string
	// RPMNames are the names on a host of dnf where they differ from Names; Recipe.For puts them in place.
	RPMNames []string
	// RPMOrdered has dnf install the packages one after the other in the order of Names, each in a transaction of its
	// own: within one transaction rpm orders only by dependencies, which a script of a package may not declare.
	RPMOrdered bool
	// NoRecommends has apt leave out what the packages only recommend, such as a mail server.
	NoRecommends bool
}

// Source adds a package source with its signing key, for apt in the deb822 format and for dnf as a .repo file.
// A source may give one of the two forms; a host of the other family refuses the recipe. The keys are part of
// the binary; nothing is downloaded.
type Source struct {
	// Name becomes part of the file names, for example qhost-<name>.sources.
	Name string
	// The apt form: URIs, Suites and Components, signed by Key, the armored public key of the source.
	URIs       []string
	Suites     []string
	Components []string
	Key        string
	// The dnf form: the base URL of the repository, signed by RPMKey, its armored public key. The URL may
	// use the variables of dnf such as $releasever and $basearch.
	RPMBaseURL string
	RPMKey     string
}

func (s Source) hasApt() bool { return len(s.URIs)+len(s.Suites)+len(s.Components) > 0 || s.Key != "" }
func (s Source) hasRPM() bool { return s.RPMBaseURL != "" || s.RPMKey != "" }

// File writes a file from a template of the recipe. The path is fixed in the recipe, never from a setting.
type File struct {
	Path     string
	Template string
	// Backend, when set, has the step write only on a host of that package manager ("apt" or "dnf").
	Backend string
}

// hostBackend is the word by which a template tells the package manager of the host; no setting can have it.
const hostBackend = "host.backend"

// Service starts a service now and at every boot; on configure it restarts the service if it runs.
type Service struct{ Unit string }

// Verify is a check of the result beyond what the other steps check themselves.
type Verify struct {
	Units []string
	Files []string
}

// WriteRoot is the folder below which a File step may write. Tests point it at a temporary tree; nothing else
// changes it.
var WriteRoot = "/etc/"

// deniedPath lists what holds access, login or qhost's own data: a recipe never writes there, even below
// WriteRoot.
var (
	deniedPath = []string{"/etc/qhost", "/etc/sudoers", "/etc/sudoers.d", "/etc/ssh", "/etc/pam.d", "/etc/passwd", "/etc/shadow",
		"/etc/group", "/etc/gshadow", "/etc/security", "/etc/cron.d", "/etc/crontab"}
)

func checkPath(p string) error {
	if !filepath.IsAbs(p) || filepath.Clean(p) != p || !strings.HasPrefix(p, WriteRoot) || strings.IndexFunc(p, unicode.IsControl) >= 0 {
		return fmt.Errorf("%q is not a clean absolute path below %s", p, WriteRoot)
	}
	for _, d := range deniedPath {
		if p == d || strings.HasPrefix(p, d+"/") {
			return fmt.Errorf("%s may not be written by a recipe", p)
		}
	}
	return nil
}

var (
	word      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.+_-]*$`)
	unitName  = regexp.MustCompile(`^[a-z0-9][a-z0-9:_.@-]*\.service$`)
	armorLine = regexp.MustCompile(`^(-----BEGIN PGP PUBLIC KEY BLOCK-----|-----END PGP PUBLIC KEY BLOCK-----|[A-Za-z0-9+/=]+|[A-Za-z]+: .*|)$`)
)

func (p Package) validate() error {
	if len(p.Names) == 0 {
		return fmt.Errorf("a package step names no package")
	}
	for _, n := range slices.Concat(p.Names, p.RPMNames) {
		if err := pkgmgr.ValidPackage(n); err != nil {
			return err
		}
	}
	return nil
}
func (Package) files() []string                                                  { return nil }
func (Package) render(Recipe, string, map[string]string) ([]RenderedFile, error) { return nil, nil }

// SourcePath and KeyPath are where an apt source of that name is written, RepoPath and RPMKeyPath a dnf source.
func SourcePath(name string) string { return "/etc/apt/sources.list.d/qhost-" + name + ".sources" }
func KeyPath(name string) string    { return "/etc/apt/keyrings/qhost-" + name + ".asc" }
func RepoPath(name string) string   { return "/etc/yum.repos.d/qhost-" + name + ".repo" }
func RPMKeyPath(name string) string { return "/etc/pki/rpm-gpg/RPM-GPG-KEY-qhost-" + name }

// ErrNoSource says a Source has no form for the package manager of the host.
var ErrNoSource = errors.New("the recipe has no package source for this package manager")

// checkURL accepts an http or https address without credentials, spaces or control characters.
func checkURL(u string) error {
	pu, err := url.Parse(u)
	if err != nil || (pu.Scheme != "https" && pu.Scheme != "http") || pu.Host == "" || pu.User != nil || strings.ContainsAny(u, " \t\r\n") ||
		strings.IndexFunc(u, unicode.IsControl) >= 0 {
		return fmt.Errorf("%q is not an http or https address without credentials", u)
	}
	return nil
}

func (s Source) validate() error {
	if !NamePattern.MatchString(s.Name) {
		return fmt.Errorf("the source name %q is not valid", s.Name)
	}
	if !s.hasApt() && !s.hasRPM() {
		return fmt.Errorf("a source needs the apt form or the dnf form")
	}
	if s.hasRPM() {
		if err := checkURL(s.RPMBaseURL); err != nil {
			return err
		}
		if err := checkArmor(s.RPMKey); err != nil {
			return err
		}
	}
	if !s.hasApt() {
		return nil
	}
	return s.validateApt()
}

func (s Source) validateApt() error {
	if len(s.URIs) == 0 || len(s.Suites) == 0 || len(s.Components) == 0 {
		return fmt.Errorf("a source needs URIs, suites and components")
	}
	uris, suites, err := s.aptForm(standInHost)
	if err != nil {
		return err
	}
	for _, u := range uris {
		if err := checkURL(u); err != nil {
			return err
		}
	}
	for _, w := range slices.Concat(suites, s.Components) {
		if !word.MatchString(w) {
			return fmt.Errorf("%q is not a suite or component name", w)
		}
	}
	return checkArmor(s.Key)
}

func checkArmor(key string) error {
	if !strings.HasPrefix(key, "-----BEGIN PGP PUBLIC KEY BLOCK-----") {
		return fmt.Errorf("the key of the source is no armored public key")
	}
	for _, l := range strings.Split(strings.TrimRight(key, "\n"), "\n") {
		if !armorLine.MatchString(l) {
			return fmt.Errorf("the key of the source has a line that is no armored key line")
		}
	}
	return nil
}

func (s Source) files() []string {
	var out []string
	if s.hasApt() {
		out = append(out, SourcePath(s.Name), KeyPath(s.Name))
	}
	if s.hasRPM() {
		out = append(out, RepoPath(s.Name), RPMKeyPath(s.Name))
	}
	return out
}

func (s Source) render(_ Recipe, backend string, values map[string]string) ([]RenderedFile, error) {
	b := bytes.NewBufferString(Head)
	switch {
	case backend == "apt" && s.hasApt():
		uris, suites, err := s.aptForm(values)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(b, "Types: deb\nURIs: %s\nSuites: %s\nComponents: %s\nSigned-By: %s\n",
			strings.Join(uris, " "), strings.Join(suites, " "), strings.Join(s.Components, " "), KeyPath(s.Name))
		return []RenderedFile{{SourcePath(s.Name), b.Bytes()}, {KeyPath(s.Name), []byte(strings.TrimRight(s.Key, "\n") + "\n")}}, nil
	case backend == "dnf" && s.hasRPM():
		// Packages and the key are checked: gpgcheck=1 refuses a package that the key does not sign.
		fmt.Fprintf(b, "[qhost-%s]\nname=qhost %s\nbaseurl=%s\nenabled=1\ngpgcheck=1\ngpgkey=file://%s\n",
			s.Name, s.Name, s.RPMBaseURL, RPMKeyPath(s.Name))
		return []RenderedFile{{RepoPath(s.Name), b.Bytes()}, {RPMKeyPath(s.Name), []byte(strings.TrimRight(s.RPMKey, "\n") + "\n")}}, nil
	}
	return nil, ErrNoSource
}

func (f File) validate() error {
	if f.Template == "" || strings.ContainsAny(f.Template, `/\`) {
		return fmt.Errorf("the template name %q is not a plain file name", f.Template)
	}
	return checkPath(f.Path)
}
func (f File) files() []string { return []string{f.Path} }
func (f File) render(r Recipe, backend string, values map[string]string) ([]RenderedFile, error) {
	if f.Backend != "" && f.Backend != backend {
		return nil, nil
	}
	raw, err := fsReadFile(r, f.Template)
	if err != nil {
		return nil, err
	}
	t, err := template.New(f.Template).Funcs(templateFuncs).Option("missingkey=error").Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("template %s: %w", f.Template, err)
	}
	// Only the non-secret settings are data: a template naming a secret fails here, on a missing key.
	data := map[string]string{hostBackend: backend}
	for _, s := range r.Settings {
		if v, ok := values[s.Key]; ok && !s.Secret() {
			data[s.Key] = v
		}
	}
	var b bytes.Buffer
	if err := t.Execute(&b, data); err != nil {
		return nil, fmt.Errorf("template %s: %w", f.Template, err)
	}
	return []RenderedFile{{f.Path, b.Bytes()}}, nil
}

func (s Service) validate() error {
	if !unitName.MatchString(s.Unit) {
		return fmt.Errorf("%q is not a service unit name", s.Unit)
	}
	return nil
}
func (Service) files() []string                                                  { return nil }
func (Service) render(Recipe, string, map[string]string) ([]RenderedFile, error) { return nil, nil }

func (v Verify) validate() error {
	if len(v.Units)+len(v.Files) == 0 {
		return fmt.Errorf("a verify step checks nothing")
	}
	for _, u := range v.Units {
		if !unitName.MatchString(u) {
			return fmt.Errorf("%q is not a service unit name", u)
		}
	}
	for _, f := range v.Files {
		if err := checkPath(f); err != nil {
			return err
		}
	}
	return nil
}
func (Verify) files() []string                                                  { return nil }
func (Verify) render(Recipe, string, map[string]string) ([]RenderedFile, error) { return nil, nil }

func fsReadFile(r Recipe, name string) (string, error) {
	if r.Templates == nil {
		return "", fmt.Errorf("the recipe has no templates")
	}
	b, err := iofs.ReadFile(r.Templates, name)
	return string(b), err
}
