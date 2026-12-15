package doctor

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"testing"
)

func TestOwnRisk(t *testing.T) {
	broken := func(context.Context, ...string) ([]byte, error) { return nil, errors.New("exit status 2") }
	sudoRS := func(context.Context, ...string) ([]byte, error) {
		return []byte("sudo: interactive authentication is required"), errors.New("exit status 1")
	}
	missing := func(context.Context, ...string) ([]byte, error) { return nil, exec.ErrNotFound }
	for _, tc := range []struct {
		name, user, rules string
		root              bool
		sudo              func(context.Context, ...string) ([]byte, error)
		want              OwnRisk
		unknown           bool
	}{
		{name: "no password", user: "alice", rules: ruleNoPass, want: OwnRisk{Sudo: true}},
		{name: "password", user: "bob", rules: ruleWithPass},
		{name: "single command", user: "carol", rules: ruleRestricted, want: OwnRisk{SudoCommands: []string{"(root) /usr/bin/apt update"}}},
		{name: "docker", user: "dave", rules: ruleWithPass, want: OwnRisk{Docker: true}},
		{name: "asks for a password", user: "erin"},
		{name: "sudo-rs asks for a password", user: "bob", sudo: sudoRS},
		{name: "no sudo on the host", user: "bob", sudo: missing},
		{name: "unknown rules", user: "dave", sudo: broken, want: OwnRisk{Docker: true}, unknown: true},
		{name: "root", user: "root", root: true, want: OwnRisk{Sudo: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, s := riskFixture(t, tc.root)
			s.answers["alice"] = tc.rules // the fake answers the own account under this name
			s.fail["alice"] = tc.user == "erin"
			f.env.CurrentUser = func() string { return tc.user }
			if tc.sudo != nil {
				f.env.Sudo = tc.sudo
			}
			got, err := f.env.OwnRisk(context.Background())
			if got.Sudo != tc.want.Sudo || got.Docker != tc.want.Docker || !slices.Equal(got.SudoCommands, tc.want.SudoCommands) || (err != nil) != tc.unknown {
				t.Errorf("got %+v, %v", got, err)
			}
		})
	}
}
