package hostchange

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

// deleteState is the journal state of user.delete without the home: everything the restore needs. It holds the
// password hash, like the state of user.set-password.
type deleteState struct {
	Name  string `json:"name"`
	UID   int    `json:"uid"`
	Group string `json:"group"`
	GID   int    `json:"gid"`
	// OwnGroup says the delete removed the primary group, the user's own group, so the restore creates it again.
	OwnGroup bool     `json:"own_group"`
	Groups   []string `json:"groups"`
	GECOS    string   `json:"gecos"`
	Home     string   `json:"home"`
	Shell    string   `json:"shell"`
	Hash     string   `json:"hash"`
	Lastchg  string   `json:"lastchg"`
	Min      string   `json:"min"`
	Max      string   `json:"max"`
	Warn     string   `json:"warn"`
	Inactive string   `json:"inactive"`
	Expire   string   `json:"expire"`
	// Created says that an undo of the delete made the account already, so that only its shadow entry is missing.
	Created bool `json:"created,omitempty"`
}

// passwd is the passwd line the state restores.
func (st deleteState) passwd() []string {
	return []string{st.Name, "x", strconv.Itoa(st.UID), strconv.Itoa(st.GID), st.GECOS, st.Home, st.Shell}
}

// shadow is the shadow line the state restores, without the reserved last field.
func (st deleteState) shadow() []string {
	return []string{st.Name, st.Hash, st.Lastchg, st.Min, st.Max, st.Warn, st.Inactive, st.Expire}
}

// check validates the state strictly, because it is the only input of the restore. The error names the field,
// never its value.
func (st deleteState) check() error {
	switch {
	case checkName("user", st.Name) != nil:
		return errors.New("the name")
	case !validUID(st.UID) || !validUID(st.GID):
		return errors.New("the UID or GID")
	case checkName("group", st.Group) != nil:
		return errors.New("the name of the primary group")
	case st.OwnGroup && st.Group != st.Name:
		return errors.New("the own group")
	case !cleanPath(st.Home):
		return errors.New("the home")
	case !cleanPath(st.Shell):
		return errors.New("the shell")
	case !validGECOS(st.GECOS):
		return errors.New("the comment field")
	case !validHash(st.Hash):
		return errors.New("the password")
	}
	for _, d := range []string{st.Lastchg, st.Min, st.Max, st.Warn, st.Inactive, st.Expire} {
		if !validDay(d) {
			return errors.New("a field of the password aging")
		}
	}
	if !slices.IsSorted(st.Groups) || len(slices.Compact(slices.Clone(st.Groups))) != len(st.Groups) {
		return errors.New("the list of groups")
	}
	for _, g := range st.Groups {
		if checkName("group", g) != nil || g == st.Group {
			return errors.New("the list of groups")
		}
	}
	return nil
}

// cleanPath is an absolute path without a redundant part or a character the account files cannot hold.
func cleanPath(p string) bool {
	return filepath.IsAbs(p) && filepath.Clean(p) == p && !strings.ContainsRune(p, ':') && printable(p)
}

func validGECOS(s string) bool { return !strings.ContainsRune(s, ':') && printable(s) }

func printable(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// accountRows reads an account database as fields, without blank and comment lines.
func accountRows(path string) ([][]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var rows [][]string
	for _, line := range strings.Split(string(data), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			rows = append(rows, strings.Split(line, ":"))
		}
	}
	return rows, nil
}

// rowOf is the first row of the name; nil when there is none.
func rowOf(rows [][]string, name string) []string {
	for _, f := range rows {
		if f[0] == name {
			return f
		}
	}
	return nil
}

// groupRow is one line of the group file as it is written, members as listed.
type groupRow struct {
	name    string
	gid     int
	members []string
}

func (u userActions) groupRows() ([]groupRow, error) {
	rows, err := accountRows(u.h.Accounts.GroupPath)
	if err != nil {
		return nil, err
	}
	var out []groupRow
	for _, f := range rows {
		if len(f) < 4 {
			continue
		}
		gid, err := strconv.Atoi(f[2])
		if err != nil {
			continue
		}
		g := groupRow{name: f[0], gid: gid}
		for _, m := range strings.Split(f[3], ",") {
			if m = strings.TrimSpace(m); m != "" {
				g.members = append(g.members, m)
			}
		}
		out = append(out, g)
	}
	return out, nil
}

// listedIn are the names of the groups that list the user as a member, sorted.
func listedIn(groups []groupRow, name string) []string {
	var names []string
	for _, g := range groups {
		if slices.Contains(g.members, name) {
			names = append(names, g.name)
		}
	}
	slices.Sort(names)
	return names
}

func findGroup(groups []groupRow, name string) (groupRow, bool) {
	i := slices.IndexFunc(groups, func(g groupRow) bool { return g.name == name })
	if i < 0 {
		return groupRow{}, false
	}
	return groups[i], true
}

// deleteSnapshot records what the restore needs and refuses an account it could not restore exactly.
func (u userActions) deleteSnapshot(usr hostadmin.User) (deleteState, error) {
	name := usr.Name
	unusual := func(what string) error {
		return RefusePermanentf("%s of %s is unusual and could not be restored; the delete is refused", what, name)
	}
	users, err := accountRows(u.h.Accounts.PasswdPath)
	if err != nil {
		return deleteState{}, err
	}
	pw := rowOf(users, name)
	if len(pw) != 7 {
		return deleteState{}, unusual("the passwd entry")
	}
	if pw[1] != "x" {
		return deleteState{}, unusual("the password field in the passwd file")
	}
	uid, err1 := strconv.Atoi(pw[2])
	gid, err2 := strconv.Atoi(pw[3])
	if err1 != nil || err2 != nil {
		return deleteState{}, unusual("the passwd entry")
	}
	groups, err := u.groupRows()
	if err != nil {
		return deleteState{}, err
	}
	var primary []groupRow
	for _, g := range groups {
		if g.gid == gid {
			primary = append(primary, g)
		}
	}
	if len(primary) != 1 {
		return deleteState{}, unusual(fmt.Sprintf("the primary group (GID %d)", gid))
	}
	if slices.Contains(primary[0].members, name) {
		return deleteState{}, unusual("the membership in the own primary group")
	}
	shadowRows, err := accountRows(u.h.Accounts.ShadowPath)
	if err != nil {
		return deleteState{}, err
	}
	sh := rowOf(shadowRows, name)
	if len(sh) != 9 || sh[8] != "" {
		return deleteState{}, unusual("the shadow entry")
	}
	st := deleteState{
		Name: name, UID: uid, Group: primary[0].name, GID: gid,
		OwnGroup: primary[0].name == name && len(primary[0].members) == 0,
		Groups:   listedIn(groups, name), GECOS: pw[4], Home: pw[5], Shell: pw[6],
		Hash: sh[1], Lastchg: sh[2], Min: sh[3], Max: sh[4], Warn: sh[5], Inactive: sh[6], Expire: sh[7],
	}
	if st.Groups == nil {
		st.Groups = []string{}
	}
	if err := st.check(); err != nil {
		return deleteState{}, unusual(err.Error())
	}
	return st, nil
}

// checkSharedIDs refuses a delete that could not be undone exactly because another user shares the UID or has
// the own group of the user as its primary group.
func (u userActions) checkSharedIDs(usr hostadmin.User) error {
	name := usr.Name
	users, err := accountRows(u.h.Accounts.PasswdPath)
	if err != nil {
		return err
	}
	groups, err := u.groupRows()
	if err != nil {
		return err
	}
	own, hasOwn := findGroup(groups, name)
	for _, f := range users {
		if len(f) < 7 || f[0] == name {
			continue
		}
		if f[2] == strconv.Itoa(usr.UID) {
			return RefusePermanentf("%s shares UID %d with %s; the delete is refused because it could not be undone exactly", name, usr.UID, f[0])
		}
		if hasOwn && f[3] == strconv.Itoa(own.gid) {
			return RefusePermanentf("the group %s is the primary group of %s; the delete is refused because it could not be undone exactly", name, f[0])
		}
	}
	return nil
}
