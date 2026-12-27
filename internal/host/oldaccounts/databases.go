// Package oldaccounts reads the account databases of another server out of a backup and says which of its accounts and
// groups a restore creates on this one, with which numbers and with which rights. Names decide, never numbers. Every line
// of the old server is foreign input: what is not plain is refused with its reason. The package changes nothing on the
// host; it only stores the numbers of both servers (Numbers) for the restore of the files.
package oldaccounts

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

// Files are the account databases of one server.
type Files struct{ Passwd, Group, Shadow, GShadow, SubUID, SubGID []byte }

// Databases are the accounts and groups of one server.
type Databases struct {
	Accounts         []Account
	Groups           []Group
	SubUIDs, SubGIDs []Range
}

// Account is one line of passwd with its line of shadow. A number that cannot be read is -1.
type Account struct {
	Name                 string
	UID, GID             int
	Comment, Home, Shell string
	Password             Password
	// Problem says why the line cannot be used, empty when it can.
	Problem string
}

// Own reports an account of a person or a service of the admin, not one of the system or of a package.
func (a Account) Own() bool { return hostadmin.Regular(a.UID) }

// Group is one line of group.
type Group struct {
	Name    string
	GID     int
	Members []string
	// Guarded says that gshadow holds a password or administrators of the group.
	Guarded bool
	Problem string
}

// Range is a range of subordinate numbers of the account Owner.
type Range struct {
	Owner string `json:"owner"`
	Start uint64 `json:"start"`
	Count uint64 `json:"count"`
}

// name is a user or group name the actions of the host changes accept.
var name = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)

var number = regexp.MustCompile(`^(0|[1-9][0-9]{0,9})$`)

// maxID is the highest number an account can have; the one above means none to the kernel.
const maxID = 1<<32 - 2

func id(s string) int {
	n, err := strconv.ParseUint(s, 10, 32)
	if !number.MatchString(s) || err != nil || n > maxID {
		return -1
	}
	return int(n)
}

func rows(data []byte) [][]string {
	var out [][]string
	for _, line := range strings.Split(string(data), "\n") {
		if line != "" && line[0] != '#' {
			out = append(out, strings.Split(line, ":"))
		}
	}
	return out
}

func printable(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsPrint(r) })
}

// Parse reads the databases. It drops nothing it can name: a line it cannot use keeps its Problem.
func Parse(f Files) Databases {
	var d Databases
	shadow := passwords(f.Shadow)
	for _, r := range rows(f.Passwd) {
		a := Account{Name: r[0], UID: -1, GID: -1, Password: shadow[r[0]]}
		if len(r) != 7 {
			a.Problem = "its line in passwd is damaged"
		} else {
			a.UID, a.GID, a.Comment, a.Home, a.Shell = id(r[2]), id(r[3]), r[4], r[5], r[6]
		}
		d.Accounts = append(d.Accounts, a)
	}
	for i := range d.Accounts {
		a := &d.Accounts[i]
		if a.Problem == "" {
			a.Problem = problem(a.Name, a.UID, count(d.Accounts, func(o Account) bool { return o.Name == a.Name }),
				count(d.Accounts, func(o Account) bool { return o.UID == a.UID }))
		}
	}
	d.Groups = parseGroups(f)
	d.SubUIDs, d.SubGIDs = d.ranges(f.SubUID), d.ranges(f.SubGID)
	return d
}

func parseGroups(f Files) []Group {
	guarded := map[string]bool{}
	for _, r := range rows(f.GShadow) {
		if len(r) == 4 && (r[2] != "" || strings.Trim(r[1], "!*x") != "") {
			guarded[r[0]] = true
		}
	}
	var out []Group
	for _, r := range rows(f.Group) {
		g := Group{Name: r[0], GID: -1, Guarded: guarded[r[0]]}
		if len(r) != 4 {
			g.Problem = "its line in group is damaged"
		} else {
			g.GID = id(r[2])
			g.Members = slices.DeleteFunc(strings.Split(r[3], ","), func(m string) bool { return m == "" })
		}
		out = append(out, g)
	}
	for i := range out {
		g := &out[i]
		if g.Problem == "" {
			g.Problem = problem(g.Name, g.GID, count(out, func(o Group) bool { return o.Name == g.Name }),
				count(out, func(o Group) bool { return o.GID == g.GID }))
		}
	}
	return out
}

func count[T any](list []T, is func(T) bool) int {
	n := 0
	for _, x := range list {
		if is(x) {
			n++
		}
	}
	return n
}

// problem says why an account or a group cannot be used; names and ids say how many lines have its name and its number.
func problem(called string, n, names, ids int) string {
	switch {
	case !name.MatchString(called):
		return "its name is not one Qatlas Host takes (lower-case letters, digits, _ and -, at most 32)"
	case n < 0:
		return "its number cannot be read"
	case n == 0 && called != "root" || n != 0 && called == "root":
		return "it has the number of root or the name of root without that number"
	case names > 1:
		return "its name is there more than once"
	case ids > 1:
		return "another one has the same number"
	}
	return ""
}

// ranges reads subuid or subgid; an owner given as a number becomes the name of the account. A line that is no range
// has the count 0.
func (d Databases) ranges(data []byte) []Range {
	var out []Range
	for _, r := range rows(data) {
		g := Range{Owner: r[0]}
		if n := id(r[0]); n >= 0 {
			if i := slices.IndexFunc(d.Accounts, func(a Account) bool { return a.UID == n }); i >= 0 {
				g.Owner = d.Accounts[i].Name
			}
		}
		if len(r) == 3 && id(r[1]) >= 0 && id(r[2]) >= 0 {
			g.Start, g.Count = uint64(id(r[1])), uint64(id(r[2]))
		}
		out = append(out, g)
	}
	return out
}

// Of are the ranges of one account, in their order in the file.
func Of(list []Range, owner string) []Range {
	var out []Range
	for _, r := range list {
		if r.Owner == owner {
			out = append(out, r)
		}
	}
	return out
}

// Account is the account of that name, nil without one.
func (d Databases) Account(called string) *Account {
	if i := slices.IndexFunc(d.Accounts, func(a Account) bool { return a.Name == called }); i >= 0 {
		return &d.Accounts[i]
	}
	return nil
}

// Group is the group of that name, nil without one.
func (d Databases) Group(called string) *Group {
	if i := slices.IndexFunc(d.Groups, func(g Group) bool { return g.Name == called }); i >= 0 {
		return &d.Groups[i]
	}
	return nil
}
