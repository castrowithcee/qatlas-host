package hostchange

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"regexp"
	"runtime"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// The EPEL step sets up EPEL for a tool that RHEL, Rocky Linux and AlmaLinux ship only there. It does so only on a
// host of that family that has no EPEL yet, and then writes the repository file and key of the step, turns on the
// CRB source that EPEL packages build on if it is off, and refreshes the package lists, all as parts of the install
// that the undo reverses. A host that has EPEL, from epel-release or from an earlier run of qhost, is left alone.
const partCRB = "crb"

const crbDnfRepo = "crb"

var crbRepoID = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// recipeCRBState is the journal state of the CRB part: the tool and repository, and whether qhost turned it on.
type recipeCRBState struct {
	Tool    string `json:"tool"`
	Repo    string `json:"repo"`
	Enabled bool   `json:"enabled"`
}

// epelParts returns the parts that set EPEL up, or none when the host is no RHEL, Rocky Linux or AlmaLinux host
// (Fedora ships the tools itself) or has EPEL already.
func (a recipeActions) epelParts(rec recipe.Recipe, st recipe.EPEL, values map[string]string, files *recipeFiles) ([]recipePart, error) {
	distro, major := pkgmgr.RHELFacts(a.env.FS)
	if pkgmgr.BackendName(a.env) != "dnf" || distro == "" {
		return nil, nil
	}
	if _, ok := st.Keys[major]; !ok {
		return nil, Refusef("%s needs EPEL, and qhost sets up EPEL %s only; this host is %s %s. "+
			"Set EPEL up yourself, install the tool, then take it over with qhost software take-over %s",
			rec.Name, strings.Join(st.Majors(), " and "), distro, major, rec.Name)
	}
	if a.epelPresent() {
		return nil, nil
	}
	parts, err := files.stepParts(st, a.withHost(values))
	if err != nil {
		return nil, err
	}
	parts[0].plan.Sentence = fmt.Sprintf("Set up EPEL %s (Extra Packages for Enterprise Linux), a package source of the Fedora project, "+
		"because %s is only there: write %s, which reads the list of mirrors at %s, from which dnf chooses a mirror of the Fedora project, and checks every package against the EPEL key. "+
		"EPEL then applies to all packages of this host, not only to %s: any package it offers can be installed, "+
		"and later updates of the host can take packages from it too.",
		major, rec.Name, recipe.RepoPath(recipe.EPELName), recipe.EPELMetalink(major), rec.Name)
	parts[1].plan.Sentence = fmt.Sprintf("Write %s, the signing key of EPEL %s, which is built into qhost; nothing is downloaded for it.",
		recipe.RPMKeyPath(recipe.EPELName), major)
	crb, err := a.crbPart(distro, major)
	if err != nil {
		return nil, err
	}
	refresh, err := a.refreshPart()
	return append(parts, crb, refresh), err
}

// epelPresent says the host has EPEL: the file of epel-release or of an earlier run of qhost is there, or the
// package epel-release is installed. A source that is there but turned off is the admin's choice and counts as present.
func (a recipeActions) epelPresent() bool {
	for _, p := range []string{"/etc/yum.repos.d/epel.repo", recipe.RepoPath(recipe.EPELName)} {
		if _, err := fs.Stat(a.env.FS, p[1:]); err == nil {
			return true
		}
	}
	if a.env.Run == nil {
		return false
	}
	got, err := pkgmgr.Installed(context.Background(), a.env, []string{"epel-release"})
	return err == nil && len(got) > 0
}

// crbCommand is the command that turns the CRB repository on or off, for Rocky Linux and AlmaLinux with dnf and
// for RHEL with the subscription.
func crbCommand(tool, repo string, on bool) Command {
	if tool == "subscription-manager" {
		verb := "--disable="
		if on {
			verb = "--enable="
		}
		return Command{Argv: []string{tool, "repos", verb + repo}}
	}
	verb := "--set-disabled"
	if on {
		verb = "--set-enabled"
	}
	return Command{Argv: []string{"dnf", "config-manager", verb, repo}}
}

func (a recipeActions) crbPart(distro, major string) (recipePart, error) {
	tool, repo, what := "dnf", crbDnfRepo, "the CRB source of your distribution with 'dnf config-manager --set-enabled crb'"
	if distro == "rhel" {
		arch, ok := map[string]string{"amd64": "x86_64", "arm64": "aarch64", "ppc64le": "ppc64le", "s390x": "s390x"}[runtime.GOARCH]
		if !ok {
			return recipePart{}, Refusef("qhost cannot name the CodeReady Builder source for the architecture %s", runtime.GOARCH)
		}
		tool, repo = "subscription-manager", fmt.Sprintf("codeready-builder-for-rhel-%s-%s-rpms", major, arch)
		what = "the CodeReady Builder source of your Red Hat subscription with 'subscription-manager repos --enable=" + repo + "'"
	}
	var turnedOn bool
	return recipePart{partCRB, Plan{
		Sentence: "If it is off, turn on " + what + ", which has libraries that packages of EPEL build on. " +
			"The undo turns it off again, but only if qhost turned it on.",
		Commands:     []Command{crbCommand(tool, repo, true)},
		PartialSteps: true,
		Capture: func(context.Context) (json.RawMessage, error) {
			found, enabled := repoEnabled(a.env.FS, repo)
			// Rocky Linux and AlmaLinux with no CRB source defined have nothing to turn on; RHEL names it itself.
			turnedOn = !enabled && (found || tool == "subscription-manager")
			return json.Marshal(recipeCRBState{Tool: tool, Repo: repo, Enabled: turnedOn})
		},
		Resolve: func(context.Context) ([]Command, error) {
			if !turnedOn {
				return nil, nil
			}
			return []Command{crbCommand(tool, repo, true)}, nil
		},
		Check: func(context.Context) error {
			if _, enabled := repoEnabled(a.env.FS, repo); turnedOn && !enabled {
				return fmt.Errorf("the source %s is still off after the change", repo)
			}
			return nil
		},
	}}, nil
}

func inverseCRB(ps recipePartState) (Plan, error) {
	var st recipeCRBState
	if err := decodeState(ps.State, &st); err != nil {
		return Plan{}, err
	}
	if !st.Enabled {
		return Plan{}, nil
	}
	if (st.Tool != "dnf" && st.Tool != "subscription-manager") || !crbRepoID.MatchString(st.Repo) {
		return Plan{}, fmt.Errorf("the recorded state of the CRB source is not valid")
	}
	return Plan{Sentence: fmt.Sprintf("Turn the source %s off again; qhost turned it on.", st.Repo),
		Commands: []Command{crbCommand(st.Tool, st.Repo, false)}, PartialSteps: true}, nil
}

// repoEnabled reads the .repo files of dnf for the repository id: whether it is defined, and whether it is on.
// A repository without an enabled line is on, as dnf has it.
func repoEnabled(fsys fs.FS, id string) (found, enabled bool) {
	names, _ := fs.Glob(fsys, "etc/yum.repos.d/*.repo")
	for _, n := range names {
		f, err := fsys.Open(n)
		if err != nil {
			continue
		}
		in := false
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			switch {
			case strings.HasPrefix(line, "["):
				in = line == "["+id+"]"
				if in {
					found, enabled = true, true
				}
			case in && strings.HasPrefix(line, "enabled"):
				k, v, _ := strings.Cut(line, "=")
				if strings.TrimSpace(k) == "enabled" {
					enabled = strings.TrimSpace(v) == "1"
				}
			}
		}
		f.Close()
		if found {
			return found, enabled
		}
	}
	return false, false
}
