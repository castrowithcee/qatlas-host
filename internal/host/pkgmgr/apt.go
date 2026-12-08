package pkgmgr

import (
	"context"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"time"
)

type apt struct{}

func newApt(ids []string) Backend {
	if slices.Contains(ids, "debian") || slices.Contains(ids, "ubuntu") {
		return apt{}
	}
	return nil
}

func (apt) Name() string { return "apt" }

var debPackageName = regexp.MustCompile(`^[a-z0-9][a-z0-9+.-]*$`)

func (apt) PackageName() *regexp.Regexp { return debPackageName }

// Updates combines the upgradable list, which has every package with a newer version and its archives,
// with a simulated upgrade, which names the packages apt keeps back.
func (apt) Updates(ctx context.Context, env Env) ([]Update, error) {
	list, err := env.Run(ctx, "apt", "list", "--upgradable")
	if err != nil {
		return nil, err
	}
	sim, err := env.Run(ctx, "apt-get", "-s", "upgrade")
	if err != nil {
		return nil, err
	}
	return mergeApt(parseAptList(string(list)), parseAptHeld(string(sim))), nil
}

// mergeApt marks the held packages. A held package missing from the list stays visible without versions.
func mergeApt(ups []Update, held map[string]string) []Update {
	seen := map[string]bool{}
	for i := range ups {
		seen[ups[i].Package] = true
		if reason, ok := held[ups[i].Package]; ok {
			ups[i].Held, ups[i].HeldReason = true, reason
		}
	}
	for name, reason := range held {
		if !seen[name] {
			ups = append(ups, Update{Package: name, Held: true, HeldReason: reason})
		}
	}
	return ups
}

// aptLine matches "name/suite[,suite] new-version arch [upgradable from: old-version]".
var aptLine = regexp.MustCompile(`^([^/\s]+)/(\S+) (\S+) \S+(?: \[upgradable from: (\S+)\])?`)

func parseAptList(out string) []Update {
	var ups []Update
	for _, line := range strings.Split(out, "\n") {
		m := aptLine.FindStringSubmatch(line)
		if m == nil {
			continue // "Listing..." and warnings
		}
		u := Update{Package: m[1], Available: m[3], Installed: m[4]}
		for _, suite := range strings.Split(m[2], ",") {
			if strings.HasSuffix(suite, "-security") {
				u.Security = true
			}
		}
		ups = append(ups, u)
	}
	return ups
}

var aptHeldSections = map[string]string{
	"The following packages have been kept back:":               HeldKeptBack,
	"The following upgrades have been deferred due to phasing:": HeldPhased,
}

// parseAptHeld reads the indented package lists below the held headings of "apt-get -s upgrade".
func parseAptHeld(out string) map[string]string {
	held := map[string]string{}
	reason := ""
	for _, line := range strings.Split(out, "\n") {
		if r, ok := aptHeldSections[strings.TrimSpace(line)]; ok {
			reason = r
			continue
		}
		if reason != "" && strings.HasPrefix(line, " ") {
			for _, name := range strings.Fields(line) {
				held[name] = reason
			}
			continue
		}
		reason = ""
	}
	return held
}

// ListUpdated is the time of the last successful refresh, else the change time of the list directory.
func (apt) ListUpdated(env Env) time.Time {
	for _, p := range []string{"var/lib/apt/periodic/update-success-stamp", "var/lib/apt/lists"} {
		if fi, err := fs.Stat(env.FS, p); err == nil {
			return fi.ModTime()
		}
	}
	return time.Time{}
}

// Installed reads the dpkg database, one package at a time because dpkg-query fails for an unknown name and
// the Env keeps no output of a failed call. A package counts as installed only in the state "install ok
// installed", not when it is removed with its configuration left or half installed.
func (apt) Installed(ctx context.Context, env Env, names []string) (map[string]string, error) {
	out := map[string]string{}
	for _, n := range names {
		raw, err := env.Run(ctx, "dpkg-query", "-W", "-f=${Status}\t${Version}", "--", n)
		if err != nil {
			if strings.Contains(err.Error(), "no packages found matching") {
				continue
			}
			return nil, err
		}
		if st, ver, ok := strings.Cut(string(raw), "\t"); ok && st == "install ok installed" {
			out[n] = ver
		}
	}
	return out, nil
}
