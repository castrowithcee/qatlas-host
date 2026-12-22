package oldaccounts

import (
	"bytes"
	"encoding/json"
	"os"
	"path"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

// Numbers say which number the accounts and groups of an old server have here. They are stored for one snapshot, so
// that a restore of its files can give each file the owner it had.
type Numbers struct {
	Format int      `json:"format"`
	Users  []Number `json:"users"`
	Groups []Number `json:"groups"`
	// SubUIDs and SubGIDs are the ranges of subordinate numbers of the old server.
	SubUIDs []OldRange `json:"subuids,omitempty"`
	SubGIDs []OldRange `json:"subgids,omitempty"`
	// hereUsers and hereGroups are the numbers in use on this server, as At found them; they are never stored.
	hereUsers, hereGroups taken
}

// taken are the numbers this server uses: those of its accounts or groups and its ranges of subordinate numbers.
type taken struct {
	ids    map[int]bool
	ranges []Range
}

// free reports a number that nobody here holds. It is false while At has not looked at this server.
func (t taken) free(id int) bool {
	return t.ids != nil && !t.ids[id] && !slices.ContainsFunc(t.ranges, func(r Range) bool { return holds(r, id) })
}

func holds(r Range, id int) bool { return uint64(id) >= r.Start && uint64(id)-r.Start < r.Count }

// Number is an account or a group of the old server. New is -1 when this server has none of that name.
type Number struct {
	Name string `json:"name"`
	Old  int    `json:"old"`
	New  int    `json:"new"`
}

// OldRange is a range of the old server; Same says that the account has the same one here.
type OldRange struct {
	Range
	Same bool `json:"same"`
}

const numbersFormat = 1

// numbersOf are the numbers of the old server, joined with those here by name.
func numbersOf(old, here Databases) Numbers {
	n := Numbers{Format: numbersFormat}
	for _, a := range old.Accounts {
		if a.UID >= 0 {
			n.Users = append(n.Users, Number{Name: a.Name, Old: a.UID})
		}
	}
	for _, g := range old.Groups {
		if g.GID >= 0 {
			n.Groups = append(n.Groups, Number{Name: g.Name, Old: g.GID})
		}
	}
	for _, r := range old.SubUIDs {
		n.SubUIDs = append(n.SubUIDs, OldRange{Range: r})
	}
	for _, r := range old.SubGIDs {
		n.SubGIDs = append(n.SubGIDs, OldRange{Range: r})
	}
	return n.At(here)
}

// At are the same numbers of the old server joined with the accounts and groups that are here now. A name that has the
// number of root here never counts, so that no file of the old server falls to root this way.
func (n Numbers) At(here Databases) Numbers {
	users, groups := map[string]int{}, map[string]int{}
	for _, a := range here.Accounts {
		users[a.Name] = a.UID
	}
	for _, g := range here.Groups {
		groups[g.Name] = g.GID
	}
	n.Users, n.Groups = joined(n.Users, users), joined(n.Groups, groups)
	n.SubUIDs, n.SubGIDs = same(n.SubUIDs, here.SubUIDs, users), same(n.SubGIDs, here.SubGIDs, users)
	n.hereUsers, n.hereGroups = taken{map[int]bool{}, here.SubUIDs}, taken{map[int]bool{}, here.SubGIDs}
	for _, a := range here.Accounts {
		n.hereUsers.ids[a.UID] = true
	}
	for _, g := range here.Groups {
		n.hereGroups.ids[g.GID] = true
	}
	return n
}

func joined(old []Number, here map[string]int) []Number {
	out := make([]Number, len(old))
	for i, o := range old {
		out[i] = Number{Name: o.Name, Old: o.Old, New: -1}
		if id, ok := here[o.Name]; ok && (id > 0 || id == 0 && o.Old == 0) {
			out[i].New = id
		}
	}
	return out
}

func same(old []OldRange, here []Range, users map[string]int) []OldRange {
	out := make([]OldRange, len(old))
	for i, o := range old {
		_, known := users[o.Owner]
		out[i] = OldRange{Range: o.Range, Same: known && count(here, func(r Range) bool { return r == o.Range }) > 0}
	}
	return out
}

// UID is the number here for the files that had the number old on the old server: that of the account of the same name,
// or old itself where no account and no range of the old server had it and nobody here holds it. ok is false when the
// old account is not here, the old number tells no single account or another one holds it here; a file of it then has
// no owner here.
func (n Numbers) UID(old int) (id int, ok bool) { return find(n.Users, n.SubUIDs, n.hereUsers, old) }

// GID is UID for a group.
func (n Numbers) GID(old int) (id int, ok bool) { return find(n.Groups, n.SubGIDs, n.hereGroups, old) }

func find(list []Number, ranges []OldRange, here taken, old int) (int, bool) {
	if old == 0 {
		return 0, true
	}
	found := -1
	for _, x := range list {
		if x.Old != old {
			continue
		}
		if x.New <= 0 || found >= 0 && found != x.New {
			return -1, false
		}
		found = x.New
	}
	if found >= 0 || old < 0 || uint64(old) > maxID {
		return found, found >= 0
	}
	// No account had the number: it is that of a range, or of files whose owner was never one, as those of containers.
	ranged := false
	for _, r := range ranges {
		if holds(r.Range, old) {
			if r.Same {
				return old, true
			}
			ranged = true
		}
	}
	if !ranged && here.free(old) {
		return old, true
	}
	return -1, false
}

// Encode is the file of the numbers.
func (n Numbers) Encode() ([]byte, error) {
	b, err := json.MarshalIndent(n, "", "  ")
	return append(b, '\n'), err
}

// Save writes the file of the numbers, readable by its owner only, in one step.
func (n Numbers) Save(file string) error {
	data, err := n.Encode()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(path.Dir(file), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(path.Dir(file), ".numbers-*")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), file)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}

// Load reads a file of Save.
func Load(file string) (Numbers, error) {
	var n Numbers
	data, err := os.ReadFile(file)
	if err != nil {
		return n, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&n); err != nil {
		return n, err
	}
	return n, formatnum.Check(file, "format", n.Format, numbersFormat)
}
