package pkgmgr

import (
	"context"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"time"
)

// dnf is the package manager of the RHEL family. The command lines below are the ones dnf4 (RHEL, Rocky Linux
// and AlmaLinux 9 and 10) and dnf5 (Fedora) both accept, so no version needs to be detected: the output formats
// that differ between them (list, check-update) are not read.
type dnf struct{}

func newDnf(ids []string) Backend {
	for _, id := range []string{"rhel", "centos", "rocky", "almalinux", "fedora"} {
		if slices.Contains(ids, id) {
			return dnf{}
		}
	}
	return nil
}

func (dnf) Name() string { return "dnf" }

// rpmPackageName allows the capitals and underscores of RPM names. A name never starts with a dash, and has no
// space, control character or glob character.
var rpmPackageName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9+._-]*$`)

func (dnf) PackageName() *regexp.Regexp { return rpmPackageName }

// dnfRead are the options of every read: only the cache of the system is used, nothing is refreshed and
// nothing needs root (a normal user reads the system cache with --cacheonly).
var dnfRead = []string{"--cacheonly", "-q"}

// noListRe reads the source from the message dnf ends a --cacheonly read with when that source was never refreshed:
// dnf4 quotes its id with ', dnf5 with ".
var noListRe = regexp.MustCompile(`Cache-only enabled but no cache for (?:repository )?['"]([A-Za-z0-9._:-]+)['"]`)

// dnfReadError turns the failure of a read without a cache into a NoListError.
func dnfReadError(err error) error {
	if m := noListRe.FindStringSubmatch(err.Error()); m != nil {
		return &NoListError{Source: m[1]}
	}
	return err
}

// Updates lists the upgrades in the cache and marks the ones that an advisory of type security names. dnf has
// no kept-back state that is readable, so no update is held.
func (dnf) Updates(ctx context.Context, env Env) ([]Update, error) {
	out, err := env.Run(ctx, "dnf", append(slices.Clone(dnfRead), "repoquery", "--upgrades", "--queryformat", `%{name} %{evr} %{arch}\n`)...)
	if err != nil {
		return nil, dnfReadError(err)
	}
	ups := parseDnfUpgrades(string(out))
	if len(ups) == 0 {
		return ups, nil
	}
	adv, err := env.Run(ctx, "dnf", append(slices.Clone(dnfRead), "updateinfo", "list", "--security")...)
	if err != nil {
		return nil, dnfReadError(err)
	}
	sec := parseDnfSecurity(string(adv))
	have, err := rpmInstalled(ctx, env)
	if err != nil {
		return nil, err
	}
	for i := range ups {
		ups[i].Security = sec[ups[i].Package]
		ups[i].Installed = have[ups[i].Package]
	}
	return ups, nil
}

// lines splits output into non-empty lines. A queryformat newline that a dnf version prints literally is dropped.
func lines(out string) []string {
	var l []string
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line), `\n`)); line != "" {
			l = append(l, line)
		}
	}
	return l
}

// parseDnfUpgrades reads "name evr arch" lines; a package with several architectures counts once.
func parseDnfUpgrades(out string) []Update {
	var ups []Update
	seen := map[string]bool{}
	for _, line := range lines(out) {
		f := strings.Fields(line)
		if len(f) != 3 || seen[f[0]] {
			continue // warnings and plugin messages
		}
		seen[f[0]] = true
		ups = append(ups, Update{Package: f[0], Available: strings.TrimPrefix(f[1], "0:")})
	}
	return ups
}

// nevra matches "name-[epoch:]version-release.arch", for example openssl-1:3.0.7-27.el9.x86_64.
var nevra = regexp.MustCompile(`^(.+)-(?:\d+:)?[^-:\s]+-[^-\s]+\.[A-Za-z0-9_]+$`)

// parseDnfSecurity returns the names of the packages in the lines of "updateinfo list --security". dnf4 prints
// "advisory severity package", dnf5 "advisory type severity package date": in both, the first word shaped
// like a package with version and architecture is the package.
func parseDnfSecurity(out string) map[string]bool {
	sec := map[string]bool{}
	for _, line := range lines(out) {
		for _, w := range strings.Fields(line) {
			if m := nevra.FindStringSubmatch(w); m != nil {
				sec[m[1]] = true
				break
			}
		}
	}
	return sec
}

// rpmQuery prints "name [epoch:]version-release" of every installed package.
const rpmQuery = `%{NAME} %|EPOCH?{%{EPOCH}:}|%{VERSION}-%{RELEASE}\n`

func rpmInstalled(ctx context.Context, env Env) (map[string]string, error) {
	out, err := env.Run(ctx, "rpm", "-qa", "--queryformat", rpmQuery)
	if err != nil {
		return nil, err
	}
	have := map[string]string{}
	for _, line := range lines(string(out)) {
		if name, ver, ok := strings.Cut(line, " "); ok {
			have[name] = strings.TrimPrefix(ver, "0:") // installonly packages such as the kernel show one of their versions
		}
	}
	return have, nil
}

// ListUpdated is the newest refresh of any repository: dnf4 and dnf5 touch repomd.xml of a repository
// whenever its metadata is downloaded or confirmed current.
func (dnf) ListUpdated(env Env) time.Time {
	var newest time.Time
	for _, pat := range []string{"var/cache/dnf/*/repodata/repomd.xml", "var/cache/libdnf5/*/repodata/repomd.xml"} {
		files, _ := fs.Glob(env.FS, pat)
		for _, f := range files {
			if fi, err := fs.Stat(env.FS, f); err == nil && fi.ModTime().After(newest) {
				newest = fi.ModTime()
			}
		}
	}
	return newest
}

// Installed reads the rpm database; a package counts when its exact name is installed.
func (dnf) Installed(ctx context.Context, env Env, names []string) (map[string]string, error) {
	have, err := rpmInstalled(ctx, env)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, n := range names {
		if v, ok := have[n]; ok {
			out[n] = v
		}
	}
	return out, nil
}

// Commands run dnf with -y, so that no question is left open, and without any question of rpm: a changed
// configuration file is kept and the new one is saved next to it.
//
// Lock: dnf4 waits for another dnf run by default (exit_on_lock is off) and prints the pid it waits for. dnf5
// has no option for it, so the command takes what dnf5 does on its own. Neither wait has the bound of LockWait.
//
// Names go without "--" because dnf5 may not read it; Commands has checked that no name starts with a dash.
// Install never lists an installed package, so it upgrades none apart from what a dependency needs. Remove
// keeps the dependencies that other packages needed before, as apt does, so that it takes only what is named.
func (dnf) Commands(op Operation, packages []string) ([][]string, error) {
	argv := []string{"dnf", "-y"}
	switch op {
	case OpRefresh:
		argv = append(argv, "--refresh", "makecache")
	case OpUpgradeAll:
		argv = append(argv, "upgrade")
	case OpUpgradeSecurity:
		argv = append(append(argv, "upgrade"), packages...)
	case OpInstall:
		argv = append(append(argv, "install"), packages...)
	case OpRestore:
		// Without obsoletes dnf never replaces an installed package by one that claims to succeed it.
		argv = append(append(argv, "--setopt=obsoletes=False", "install"), packages...)
	case OpRemove:
		argv = append(append(argv, "--setopt=clean_requirements_on_remove=0", "remove"), packages...)
	default:
		return nil, fmt.Errorf("unknown operation %q", op)
	}
	return [][]string{argv}, nil
}
