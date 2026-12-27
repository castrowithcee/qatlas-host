// Package toolrelease does the work of the recipe step recipe.Release: it finds, verifies and downloads the signed
// release of a tool, and looks for, writes and removes its files below /usr/local or in the home of one user. What it
// does in a home it does with nothing but the rights of that user: root starts qhost again as the user (Run), because
// the user can put a link or another file anywhere there at any time.
package toolrelease

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// systemPrefix is where a tool for the whole host goes; tests point it at a temporary tree.
var systemPrefix = "/usr/local"

// Target is where the tool goes: Prefix holds bin and share. User and Home are empty for the whole host.
type Target struct {
	User, Home, Prefix string
	UID, GID           int
	Groups             []uint32
}

// ErrNoUser marks a target whose user this host does not have.
var ErrNoUser = errors.New("there is no such local user")

// Accounts are the accounts of the host with the root file system fsys.
func Accounts(fsys fs.FS) *hostadmin.Host {
	h := hostadmin.NewHost(false)
	h.FS = fsys
	return h
}

// Resolve finds the target of the release. An empty user is the person with the UID acting, who confirms the change with
// sudo, or where root itself does so (0) the only administrator of the host. A system account and root are refused.
func Resolve(h *hostadmin.Host, rel recipe.Release, user string, acting int) (Target, error) {
	if rel.UserSetting == "" {
		return Target{Prefix: systemPrefix}, nil
	}
	users, err := h.Users()
	if err != nil {
		return Target{}, err
	}
	name := func(u hostadmin.User) bool { return u.Name == user }
	switch {
	case user != "":
	case acting != 0:
		name = func(u hostadmin.User) bool { return u.UID == acting }
	default:
		name = func(u hostadmin.User) bool { return u.Admin && !u.System }
	}
	found := slices.DeleteFunc(slices.Clone(users), func(u hostadmin.User) bool { return !name(u) })
	ask := fmt.Sprintf("name the user with %s=<name>", rel.UserSetting)
	switch {
	case user == "" && len(found) != 1:
		return Target{}, fmt.Errorf("it is not clear for which user %s is meant: %s", rel.Program, ask)
	case len(found) == 0:
		return Target{}, fmt.Errorf("%w: %s", ErrNoUser, user)
	case !hostadmin.Regular(found[0].UID):
		return Target{}, fmt.Errorf("%s is not installed for %s, which is root or a system account: %s", rel.Program, found[0].Name, ask)
	}
	return account(h, found[0])
}

func account(h *hostadmin.Host, u hostadmin.User) (Target, error) {
	if !filepath.IsAbs(u.Home) || filepath.Clean(u.Home) != u.Home || u.Home == "/" {
		return Target{}, fmt.Errorf("the home folder of %s (%q) is not a folder of its own", u.Name, u.Home)
	}
	acc, err := h.Account(u.Name)
	if err != nil {
		return Target{}, err
	}
	groups, err := h.Groups()
	if err != nil {
		return Target{}, err
	}
	t := Target{User: u.Name, Home: u.Home, Prefix: path.Join(u.Home, ".local"), UID: acc.UID, GID: acc.GID}
	for _, g := range groups {
		if slices.Contains(g.Members, u.Name) {
			t.Groups = append(t.Groups, uint32(g.GID))
		}
	}
	return t, nil
}

// Program is the path of the program at the target.
func (t Target) Program(rel recipe.Release) string { return path.Join(t.Prefix, binEntry(rel)) }

func binEntry(rel recipe.Release) string { return "bin/" + rel.Program }

// Entries are the files of the release, by their path in the archive and below the prefix. The program comes last, so
// that it stands only once everything else does.
func Entries(rel recipe.Release) []string {
	var out []string
	for _, m := range rel.Man {
		out = append(out, "share/man/man1/"+m)
	}
	return append(out, binEntry(rel))
}

// folders are the folders below the root of the files, each after the one it lies in.
func folders(prefix string) []string {
	return []string{prefix, path.Join(prefix, "bin"), path.Join(prefix, "share"), path.Join(prefix, "share/man"), path.Join(prefix, "share/man/man1")}
}
