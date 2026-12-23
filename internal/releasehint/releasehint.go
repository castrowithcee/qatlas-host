// Package releasehint decides whether a newer release of qhost is named before an installation, the same way for the
// command line and the terminal interface: fixes to recipes reach a host only with a release.
package releasehint

import (
	"context"
	"regexp"
	"time"
)

// Timeout bounds the one lookup made before an installation where nothing is known yet.
const Timeout = 3 * time.Second

// stable is the tag of a stable release. The answer of the release server is untrusted: anything else, a prerelease
// too, is never named.
var stable = regexp.MustCompile(`^v\d{1,6}\.\d{1,6}\.\d{1,6}$`)

// Check asks the release server for the newest release; available says it is newer than the running program.
type Check func(ctx context.Context) (latest string, available bool, err error)

// Wanted reports whether releases may be looked up at all: a release build, the preference on and no switch of the
// environment.
func Wanted(version string, off, preference bool) bool {
	return version != "" && version != "dev" && !off && preference
}

// Newer is the release to name, empty when there is none.
func Newer(latest string, available bool) string {
	if !available || !stable.MatchString(latest) {
		return ""
	}
	return latest
}

// Lookup asks once, within Timeout. Without an answer it names nothing and returns the error.
func Lookup(ctx context.Context, check Check) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	latest, available, err := check(ctx)
	if err != nil {
		return "", err
	}
	return Newer(latest, available), nil
}
