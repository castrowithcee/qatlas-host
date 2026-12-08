package recipe

import (
	"bytes"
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
	render(r Recipe, values map[string]string) ([]RenderedFile, error)
}

// Package installs packages with the package manager of the host, and removes them again.
type Package struct{ Names []string }

// Source adds a package source in the deb822 format with its signing key. The key is part of the binary; nothing
// is downloaded.
type Source struct {
	// Name becomes part of the file names qhost-<name>.sources and qhost-<name>.asc.
	Name       string
	URIs       []string
	Suites     []string
	Components []string
	// Key is the armored public key of the source.
	Key string
}

// File writes a file from a template of the recipe. The path is fixed in the recipe, never from a setting.
type File struct {
	Path     string
	Template string
}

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
	for _, n := range p.Names {
		if err := pkgmgr.ValidPackage(n); err != nil {
			return err
		}
	}
	return nil
}
func (Package) files() []string                                          { return nil }
func (Package) render(Recipe, map[string]string) ([]RenderedFile, error) { return nil, nil }

// SourcePath and KeyPath are where a source of that name is written.
func SourcePath(name string) string { return "/etc/apt/sources.list.d/qhost-" + name + ".sources" }
func KeyPath(name string) string    { return "/etc/apt/keyrings/qhost-" + name + ".asc" }

func (s Source) validate() error {
	if !NamePattern.MatchString(s.Name) {
		return fmt.Errorf("the source name %q is not valid", s.Name)
	}
	if len(s.URIs) == 0 || len(s.Suites) == 0 || len(s.Components) == 0 {
		return fmt.Errorf("a source needs URIs, suites and components")
	}
	for _, u := range s.URIs {
		pu, err := url.Parse(u)
		if err != nil || (pu.Scheme != "https" && pu.Scheme != "http") || pu.Host == "" || pu.User != nil || strings.ContainsAny(u, " \t\r\n") {
			return fmt.Errorf("%q is not an http or https address without credentials", u)
		}
	}
	for _, w := range slices.Concat(s.Suites, s.Components) {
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
func (s Source) files() []string { return []string{SourcePath(s.Name), KeyPath(s.Name)} }
func (s Source) render(Recipe, map[string]string) ([]RenderedFile, error) {
	var b bytes.Buffer
	fmt.Fprintf(&b, "Types: deb\nURIs: %s\nSuites: %s\nComponents: %s\nSigned-By: %s\n",
		strings.Join(s.URIs, " "), strings.Join(s.Suites, " "), strings.Join(s.Components, " "), KeyPath(s.Name))
	key := strings.TrimRight(s.Key, "\n") + "\n"
	return []RenderedFile{{SourcePath(s.Name), b.Bytes()}, {KeyPath(s.Name), []byte(key)}}, nil
}

func (f File) validate() error {
	if f.Template == "" || strings.ContainsAny(f.Template, `/\`) {
		return fmt.Errorf("the template name %q is not a plain file name", f.Template)
	}
	return checkPath(f.Path)
}
func (f File) files() []string { return []string{f.Path} }
func (f File) render(r Recipe, values map[string]string) ([]RenderedFile, error) {
	raw, err := fsReadFile(r, f.Template)
	if err != nil {
		return nil, err
	}
	t, err := template.New(f.Template).Option("missingkey=error").Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("template %s: %w", f.Template, err)
	}
	// Only the non-secret settings are data: a template naming a secret fails here, on a missing key.
	data := map[string]string{}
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
func (Service) files() []string                                          { return nil }
func (Service) render(Recipe, map[string]string) ([]RenderedFile, error) { return nil, nil }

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
func (Verify) files() []string                                          { return nil }
func (Verify) render(Recipe, map[string]string) ([]RenderedFile, error) { return nil, nil }

func fsReadFile(r Recipe, name string) (string, error) {
	if r.Templates == nil {
		return "", fmt.Errorf("the recipe has no templates")
	}
	b, err := iofs.ReadFile(r.Templates, name)
	return string(b), err
}
