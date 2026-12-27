package doctor

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

const (
	// ownerListLimit bounds the entries a finding names, and displayCommandLimit the commands a repair shows.
	ownerListLimit      = 5
	displayCommandLimit = 20
)

// checkFolderOwners reports, for each bound folder of the engine, the entries outside the data folders and the
// sources of bind mounts whose owner or group has no account. A folder whose data folders cannot be told is
// unchecked, since its bind mounts are not known.
func (e Env) checkFolderOwners(_ context.Context, sc folderScope) ([]kit.Finding, error) {
	var out []kit.Finding
	slugs := slugger{}
	for _, dir := range e.bound(sc) {
		id := sc.id + "-owners." + slugs.of(dir)
		keep, err := stacks.DataPaths(filepath.Join(e.Root, dir))
		if err != nil {
			out = append(out, kit.Finding{ID: id, Severity: kit.SeverityUnchecked, Subject: dir,
				Reason: "the data folders cannot be told, so the entries are not judged: " + err.Error()})
			continue
		}
		found, err := e.deployHost().FindUnowned(dir, keep, e.userExists, e.groupExists)
		if err != nil {
			return nil, err
		}
		if len(found) > 0 {
			out = append(out, e.unownedFinding(sc, id, dir, keep, found))
		}
	}
	return out, nil
}

func (e Env) unownedFinding(sc folderScope, id, dir string, keep []string, found []deploysetup.Unowned) kit.Finding {
	// The entries the services read first come first.
	slices.SortStableFunc(found, func(a, b deploysetup.Unowned) int { return btoi(sensitive(b.Path)) - btoi(sensitive(a.Path)) })
	var names []string
	for i, u := range found {
		if i == ownerListLimit {
			names = append(names, fmt.Sprintf("and %d more", len(found)-i))
			break
		}
		names = append(names, fmt.Sprintf("%s (%s)", u.Path, unownedNumbers(u)))
	}
	f := kit.Finding{ID: id, Severity: kit.SeverityError, Subject: dir,
		Cause: strings.Join(names, ", ") + " carry an owner or group without an account; an account created later would inherit the number, " +
			"with write access in the folder and read access to secrets.env",
		NextStep: "Run 'sudo qhost doctor " + id + "', which gives the number to " + sc.ownerName() + ", or give the entries away with chown -h."}
	uid, gid, err := e.folderOwner(sc)
	if err != nil {
		f.NextStep = "Give the entries to an existing account with chown -h; the owner of the folders cannot be read: " + err.Error()
		return f
	}
	f.Repair = &kit.Repair{
		Summary: fmt.Sprintf("Give the owner or group without an account of %d entries of %s to %s, outside the data folders; "+
			"links are not followed and modes stay", len(found), dir, sc.ownerName()),
		Display: chownCommands(dir, found, uid, gid), NeedsRoot: true,
		Run: func(context.Context) error {
			_, err := e.deployHost().HandOverUnowned(dir, keep, e.userExists, e.groupExists, int(uid), int(gid))
			return err
		}}
	return f
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// sensitive reports whether the services read the entry first: the state of qhost in the folder and its secrets.
func sensitive(p string) bool {
	base := path.Base(p)
	return p == "." || p == ".qatlas" || strings.HasPrefix(p, ".qatlas/") || base == ".env" || base == "secrets.env"
}

func unownedNumbers(u deploysetup.Unowned) string {
	var parts []string
	if u.NoUser {
		parts = append(parts, "owner "+strconv.FormatUint(uint64(u.UID), 10))
	}
	if u.NoGroup {
		parts = append(parts, "group "+strconv.FormatUint(uint64(u.GID), 10))
	}
	return strings.Join(parts, ", ")
}

// ownerName is the account the numbers go to: root for the system engine, the user of the instance for a rootless one.
func (s folderScope) ownerName() string {
	if s.user == "" {
		return "root"
	}
	return s.user + " and its group"
}

// folderOwner is the owner and group the numbers go to: root and its group, or the user of the instance and the
// primary group of that user.
func (e Env) folderOwner(sc folderScope) (uid, gid uint32, err error) {
	if sc.user == "" {
		return 0, 0, nil
	}
	return e.deployHost().UserIDs(sc.user)
}

// chownCommands show the change of each entry as the command that makes it, a part that stays left empty.
func chownCommands(dir string, found []deploysetup.Unowned, uid, gid uint32) []string {
	var out []string
	for i, u := range found {
		if i == displayCommandLimit {
			out = append(out, fmt.Sprintf("... and %d more entries in the same way", len(found)-i))
			break
		}
		var owner, group string
		if u.NoUser {
			owner = strconv.FormatUint(uint64(uid), 10)
		}
		if u.NoGroup {
			group = strconv.FormatUint(uint64(gid), 10)
		}
		out = append(out, fmt.Sprintf("chown -h %s:%s %s", owner, group, path.Join(dir, u.Path)))
	}
	return out
}
