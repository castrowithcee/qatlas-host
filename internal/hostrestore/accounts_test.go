package hostrestore

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/oldaccounts"
)

func TestAccountsShowRightsAndLeaveKeysOut(t *testing.T) {
	account := func(name string) oldaccounts.AccountPlan {
		return oldaccounts.AccountPlan{Account: oldaccounts.Account{Name: name, UID: 1002, Home: "/home/" + name}, Number: 1002, Login: "/bin/bash"}
	}
	anna, setup, odd := account("anna"), account("setup"), account("odd\x1b")
	anna.Groups, anna.Rights = []string{"sudo"}, []string{"the group sudo"}
	setup.Here, odd.Reason = true, "its name"
	found := hostchange.AccountChecks{SetupAdmin: "setup", Plan: oldaccounts.Plan{
		Accounts: []oldaccounts.AccountPlan{anna, setup, odd},
		Groups:   []oldaccounts.GroupPlan{{Group: oldaccounts.Group{Name: "anna"}, WithAccount: true}, {Group: oldaccounts.Group{Name: "devs"}, Number: 1005}},
		Numbers:  oldaccounts.Numbers{Users: []oldaccounts.Number{{Name: "anna", Old: 1001, New: 1002}}},
	}, Keys: []hostchange.KeyCheck{{Name: "anna", Keys: []string{"ssh-ed25519 made-up"}}}}
	check := func(context.Context) (hostchange.AccountChecks, error) { return found, nil }
	entries, err := Accounts(context.Background(), check)
	if err != nil {
		t.Fatal(err)
	}
	if got := Chosen(entries); !slices.Equal(got, []string{"group:devs", "user:anna", hostchange.RestoreNumbers}) {
		t.Errorf("chosen by default: %q", got)
	}
	if !strings.HasPrefix(entries[1].Detail, "ADMINISTRATOR RIGHTS here through the group sudo") || !strings.Contains(entries[2].Reason, "first setup stays") ||
		strings.Contains(entries[3].ID+entries[3].Name, "\x1b") {
		t.Errorf("%+v", entries)
	}
	with, err := Selection{Add: []string{"keys:anna"}}.Apply(entries)
	if err != nil || !slices.Contains(Chosen(with), "keys:anna") {
		t.Errorf("%v %q", err, Chosen(with))
	}
	found.NumbersStored = true
	if entries, _ = Accounts(context.Background(), check); entries[len(entries)-1].State != Present {
		t.Errorf("numbers that are stored: %+v", entries[len(entries)-1])
	}
}
