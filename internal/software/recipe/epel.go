package recipe

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// EPELName names the package source that the EPEL step writes: qhost-epel.repo and its key.
const EPELName = "epel"

// HostRHELMajor is the major version of a RHEL, Rocky Linux or AlmaLinux host, set by the host change from
// /etc/os-release. No setting can have it.
const HostRHELMajor = "host.rhel-major"

// ErrNoEPELKey says the host has no major version that the EPEL step holds a key for.
var ErrNoEPELKey = errors.New("the recipe holds no EPEL key for this release of the host")

var majorKey = regexp.MustCompile(`^[0-9]{1,3}$`)

// EPEL sets up EPEL (Extra Packages for Enterprise Linux) as a package source with dnf, from the mirrors of the
// Fedora project, which dnf picks through the metalink, and with the key of its major version, which the binary holds: nothing is downloaded. A host
// of apt gets no file. Whether a host has EPEL already, and CRB, which EPEL builds on, is the business of the host
// change, not of this block.
type EPEL struct {
	// Keys maps a major version, such as "9", to the armored public key of EPEL of that version.
	Keys map[string]string
}

// EPELMetalink is the metalink of EPEL of a major version, as the official epel.repo names it: it lists the mirrors
// of the Fedora project that dnf then chooses from.
func EPELMetalink(major string) string {
	return "https://mirrors.fedoraproject.org/metalink?repo=epel-" + major + "&arch=$basearch"
}

func (e EPEL) validate() error {
	if len(e.Keys) == 0 {
		return fmt.Errorf("an EPEL step holds no key")
	}
	for major, key := range e.Keys {
		if !majorKey.MatchString(major) {
			return fmt.Errorf("%q is not a major version", major)
		}
		if err := checkArmor(key); err != nil {
			return err
		}
	}
	return nil
}

func (EPEL) files() []string { return []string{RepoPath(EPELName), RPMKeyPath(EPELName)} }

func (e EPEL) render(r Recipe, backend string, values map[string]string) ([]RenderedFile, error) {
	if backend != "dnf" {
		return nil, nil
	}
	major := values[HostRHELMajor]
	key, ok := e.Keys[major]
	if !ok {
		return nil, ErrNoEPELKey
	}
	// Packages and the key are checked: gpgcheck=1 refuses a package that the key does not sign.
	repo := Head + fmt.Sprintf("[qhost-%s]\nname=qhost %s\nmetalink=%s\nenabled=1\ngpgcheck=1\ngpgkey=file://%s\n",
		EPELName, EPELName, EPELMetalink(major), RPMKeyPath(EPELName))
	return []RenderedFile{{RepoPath(EPELName), []byte(repo)}, {RPMKeyPath(EPELName), []byte(strings.TrimRight(key, "\n") + "\n")}}, nil
}

// Majors lists the major versions the step holds a key for, in order.
func (e EPEL) Majors() []string {
	return slices.SortedFunc(maps.Keys(e.Keys), func(a, b string) int { return cmp.Or(len(a)-len(b), strings.Compare(a, b)) })
}
