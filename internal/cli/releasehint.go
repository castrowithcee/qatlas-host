package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/user"
	"strconv"

	"github.com/castrowithcee/qatlas-kit/uiprefs"

	"github.com/castrowithcee/qatlas-host/internal/releasehint"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

// hintNewerRelease names a newer release on standard error before recipes are installed. It never asks and never
// fails: without an answer of the release server it says nothing.
func hintNewerRelease(ctx context.Context, stderr io.Writer) {
	if !releasehint.Wanted(version, noReleaseCheck(), releaseCheckPreference()) {
		return
	}
	latest, _ := releasehint.Lookup(ctx, newerRelease)
	if latest != "" {
		_, _ = fmt.Fprintf(stderr, "hint: qhost %s is available, and fixes to recipes come with releases only. "+
			"Update with 'sudo qhost update --confirm'.\n", latest)
	}
}

// newerRelease asks the release server for the newest release; it needs no root.
func newerRelease(ctx context.Context) (latest string, available bool, err error) {
	res, err := selfUpdate.client().Check(ctx)
	return res.Latest, res.UpdateAvailable, err
}

// noReleaseCheck is the switch of the environment against every lookup of a newer release.
func noReleaseCheck() bool { return os.Getenv("QHOST_NO_UPDATE_CHECK") == "1" }

// releaseCheckPreference is the setting of the person who runs the command, the one behind sudo where there is one;
// without a readable preferences file it is on. Only a regular file is read, so a command as root never waits for
// a pipe a user put there.
func releaseCheckPreference() bool {
	path, err := prefsPath()
	if uid := changeEnv.sudoUID(); uid > 0 {
		var u *user.User
		if u, err = user.LookupId(strconv.Itoa(uid)); err == nil {
			path = prefsPathIn(u.HomeDir)
		}
	}
	if err != nil {
		return true
	}
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
		return true
	}
	schema, err := tui.PrefsSchema()
	if err != nil {
		return true
	}
	prefs, _ := uiprefs.Load(path, schema)
	return prefs.ReleaseCheck
}
