package recipe

import (
	"context"
	"fmt"
	"regexp"

	"golang.org/x/crypto/ssh"
)

// Release installs one tool from the newest signed release of its own GitHub repository: the newest stable one, or the
// newest prerelease while there is no stable one. A release has the archives <Program>_<version>_linux_<arch>.tar.gz
// with bin/<Program> and share/man/man1/<Man>, and checksums.txt with its signature checksums.txt.sig. Everything here
// is part of the binary, so nobody can point a host at another repository or key. The tool updates itself; qhost only
// installs, shows and removes it. Package toolrelease does the work. It is the only step of its recipe.
type Release struct {
	// Repository is <owner>/<name> on GitHub.
	Repository string
	Program    string
	// Namespace is the SSHSIG namespace of the signature, Keys are the public keys that may sign, in authorized_keys
	// format.
	Namespace string
	Keys      []string
	// Man are the file names of the manpages.
	Man []string
	// UserSetting is the key of the setting that names the user whose ~/.local gets the tool. Without it the tool goes to
	// /usr/local for the whole host.
	UserSetting string
	// Unit is the systemd service of the user that the tool sets up itself and that runs the program; while it is there
	// the tool is not removed. UnitRemove is the command that removes it.
	Unit, UnitRemove string
}

var (
	repositoryName = regexp.MustCompile(`^[A-Za-z0-9-]{1,39}/[A-Za-z0-9._-]{1,100}$`)
	manPage        = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*\.1$`)
)

func (r Release) validate() error {
	if !repositoryName.MatchString(r.Repository) || !NamePattern.MatchString(r.Program) || r.Namespace == "" || len(r.Keys) == 0 {
		return fmt.Errorf("a release needs a repository, a program, a namespace and a key")
	}
	for _, k := range r.Keys {
		if key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(k)); err != nil || key.Type() != ssh.KeyAlgoED25519 {
			return fmt.Errorf("a key of the release is no Ed25519 public key")
		}
	}
	for _, m := range r.Man {
		if !manPage.MatchString(m) {
			return fmt.Errorf("%q is not the file name of a manpage", m)
		}
	}
	if (r.Unit == "") != (r.UnitRemove == "") || r.Unit != "" && !unitName.MatchString(r.Unit) {
		return fmt.Errorf("the service of the release needs a unit name and the command that removes it")
	}
	return nil
}

// check refuses a release beside other steps, which the actions of a release do not run, and an unknown setting.
func (r Release) check(rec Recipe) error {
	if len(rec.Steps) != 1 {
		return fmt.Errorf("a release is the only step of its recipe")
	}
	if r.UserSetting == "" {
		return nil
	}
	for _, s := range rec.Settings {
		if s.Key == r.UserSetting && !s.Secret() {
			return nil
		}
	}
	return fmt.Errorf("the recipe has no setting %q for the user", r.UserSetting)
}

func (Release) files() []string                                                  { return nil }
func (Release) render(Recipe, string, map[string]string) ([]RenderedFile, error) { return nil, nil }

// Release returns the release step of the recipe; ok is false for a recipe of packages or a container.
func (r Recipe) Release() (Release, bool) {
	for _, s := range r.Steps {
		if rel, ok := s.(Release); ok {
			return rel, true
		}
	}
	return Release{}, false
}

// ReleaseFound is what a host has of the tool of a release at the place it is installed to.
type ReleaseFound struct {
	// There says that something is at the path of the program. Without a Version it did not answer as the tool.
	There   bool
	Version string
	// Unknown says that this process may not look there.
	Unknown bool
}

// ReleaseReader is a Reader that also looks for the tool of a release. An empty user means the one an install without
// that setting takes. With any other Reader only the state file tells of such a tool.
type ReleaseReader interface {
	Release(ctx context.Context, rel Release, user string) (ReleaseFound, error)
}

// DetectFor is Detect for an install that names the user of a release in user.
func DetectFor(ctx context.Context, rd Reader, r Recipe, st State, user string) (Detection, error) {
	rel, ok := r.Release()
	if !ok {
		return Detect(ctx, rd, r, st)
	}
	d := Detection{Status: Missing}
	if e, led := st.Recipes[r.Name]; led {
		d.Entry = &e
		found, err := lookRelease(ctx, rd, rel, e.Settings[rel.UserSetting])
		if err != nil {
			return Detection{}, err
		}
		if found.There || found.Unknown {
			d.Status, d.Versions = Status(e.Origin), found.versions(rel)
			return d, nil
		}
		d.Stale = true
	}
	found, err := lookRelease(ctx, rd, rel, user)
	if err != nil {
		return Detection{}, err
	}
	if found.There {
		d.Status, d.Versions = Foreign, found.versions(rel)
	}
	return d, nil
}

func lookRelease(ctx context.Context, rd Reader, rel Release, user string) (ReleaseFound, error) {
	if rr, ok := rd.(ReleaseReader); ok {
		return rr.Release(ctx, rel, user)
	}
	return ReleaseFound{Unknown: true}, nil
}

func (f ReleaseFound) versions(rel Release) map[string]string {
	if f.Version == "" {
		return nil
	}
	return map[string]string{rel.Program: f.Version}
}
