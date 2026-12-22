package stationkeys

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/admins"
	"github.com/castrowithcee/qatlas-host/internal/control"
)

// Account is an account of the control stations with the home that holds its key file.
type Account struct {
	control.StationAccount
	home string
}

// Accounts are the accounts of the control stations as a service recognizes them on its channels.
type Accounts struct {
	List []Account
	db   admins.Database
	// owner must own the key files.
	owner uint32
}

// NewAccounts returns the accounts of control.StationAccounts, found by the passwd file of db; homes replaces their
// homes by role, and owner must own their key files.
func NewAccounts(db admins.Database, homes map[string]string, owner uint32) Accounts {
	out := Accounts{db: db, owner: owner}
	for _, a := range control.StationAccounts() {
		out.List = append(out.List, Account{a, cmp.Or(homes[a.Role], a.Home())})
	}
	return out
}

// Of returns the control station account with the user ID uid per the passwd file as it is now, which is all that
// decides about the role of a station. Any doubt means none, one ID for two accounts included, and root never is one.
func (l Accounts) Of(uid uint32) (Account, bool) {
	var found []Account
	for _, a := range l.List {
		id, ok, err := l.db.UID(a.User)
		if err != nil {
			return Account{}, false
		}
		if ok && id == uid {
			found = append(found, a)
		}
	}
	if uid == 0 || len(found) != 1 {
		return Account{}, false
	}
	return found[0], true
}

// UID returns the user ID of the account of role, that of this process when the account cannot be found.
func (l Accounts) UID(role string) uint32 {
	account, _ := control.StationAccountOf(role)
	if id, ok, err := l.db.UID(account.User); ok && err == nil {
		return id
	}
	return uint32(os.Geteuid())
}

// Listed reports whether the control station id has a line in the key file of the account right now; an invitation is
// none. The file is read at every call, so removing the line also ends a session that is open; any doubt about the
// file means no.
func (l Accounts) Listed(account Account, id string) bool {
	keys, _, err := l.Keys(account)
	return err == nil && slices.ContainsFunc(keys, func(k Key) bool { return k.ID == id })
}

// Keys returns the stations and invitations in the key file of the account.
func (l Accounts) Keys(account Account) ([]Key, []Invitation, error) {
	return Read(account.home, account.Role, l.owner)
}

// KeysOrNone is Keys for an account that may not be set up, which has none.
func (l Accounts) KeysOrNone(account Account) ([]Key, []Invitation, error) {
	keys, invs, err := l.Keys(account)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	return keys, invs, err
}
