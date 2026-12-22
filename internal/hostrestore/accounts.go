package hostrestore

import (
	"context"
	"fmt"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/backupcompare"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/oldaccounts"
)

// The kinds of the entries of the account step.
const (
	KindGroup   = "group"
	KindAccount = "account"
	KindKeys    = "ssh-keys"
	KindNumbers = "numbers"
)

// CheckAccounts says what a restore does with the accounts of a snapshot, as hostchange.CheckRestoreAccounts does.
type CheckAccounts func(ctx context.Context) (hostchange.AccountChecks, error)

// Accounts are the entries of the account step: the groups, the accounts, their old SSH keys, which are left out by
// default, and the numbers of both servers.
func Accounts(ctx context.Context, check CheckAccounts) ([]Entry, error) {
	found, err := check(ctx)
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, g := range found.Groups {
		if !g.WithAccount {
			e := accountEntry(hostchange.RestoreGroupPrefix, KindGroup, g.Name, g.Here, g.Reason, g.Notes)
			if g.Here || g.Creates() {
				e.Detail = fmt.Sprintf("number %d", g.Number)
			}
			out = append(out, e)
		}
	}
	for _, a := range found.Accounts {
		e := accountEntry(hostchange.RestoreUserPrefix, KindAccount, a.Name, a.Here, a.Reason, a.Notes)
		switch {
		case a.Here:
			e.Detail = fmt.Sprintf("number %d", a.Number)
			if a.Name == found.SetupAdmin {
				e.Reason = strings.Join(append([]string{"the administrator of the first setup stays as it is"}, a.Notes...), "; ")
			}
		case a.Creates():
			e.Detail = accountDetail(a)
		}
		out = append(out, e)
	}
	for _, k := range found.Keys {
		e := stepEntry(hostchange.RestoreKeysPrefix+backupcompare.Mask(k.Name), KindKeys, k.Name, k.Status, k.Reason)
		e.Detail = strings.Join(k.Keys, "; ")
		if e.State == New {
			e.Selected = false
			e.Reason = strings.TrimSuffix("left out by default, whoever holds an old key could log in: add it with --add "+e.ID+"; "+k.Reason, "; ")
		}
		out = append(out, e)
	}
	numbers := Entry{ID: hostchange.RestoreNumbers, Kind: KindNumbers, Name: "old and new numbers", State: New, Selected: true, Detail: numbersDetail(found.Numbers)}
	if found.NumbersStored {
		numbers.State, numbers.Selected = Present, false
	}
	return append(out, numbers), nil
}

func accountEntry(prefix, kind, name string, here bool, reason string, notes []string) Entry {
	e := Entry{ID: prefix + backupcompare.Mask(name), Kind: kind, Name: backupcompare.Mask(name), State: New, Selected: true, Reason: strings.Join(notes, "; ")}
	switch {
	case here:
		e.State, e.Selected = Present, false
	case reason != "":
		e.State, e.Selected, e.Reason = Unusable, false, reason
	}
	return e
}

// accountDetail is what an account gets, its rights first.
func accountDetail(a oldaccounts.AccountPlan) string {
	var parts []string
	if t := a.RightsText(); t != "" {
		parts = append(parts, t)
	}
	parts = append(parts, fmt.Sprintf("number %d", a.Number), "group "+a.Primary.Name)
	var further []string
	for _, g := range append(append([]string{}, a.Groups...), a.Waiting...) {
		if g != a.Primary.Name {
			further = append(further, g)
		}
	}
	if len(further) > 0 {
		parts = append(parts, "also in "+strings.Join(further, ", "))
	}
	password := "old password"
	if a.Password.Hash == "" {
		password = "no password"
	} else if a.Password.Locked {
		password += ", locked"
	}
	if a.Password.Expire != "" {
		password += ", the account ends on its old day"
	}
	return strings.Join(append(parts, password, "shell "+a.Login, "home "+a.Home), "; ")
}

func numbersDetail(n oldaccounts.Numbers) string {
	other := 0
	for _, list := range [][]oldaccounts.Number{n.Users, n.Groups} {
		for _, x := range list {
			if x.New >= 0 && x.New != x.Old {
				other++
			}
		}
	}
	return fmt.Sprintf("%d accounts and %d groups of the old server, %d of those here have another number; kept for the restore of the files", len(n.Users), len(n.Groups), other)
}
