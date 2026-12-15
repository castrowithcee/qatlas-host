package doctor

import (
	"context"
	"errors"
	"os/exec"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
)

// OwnRisk is what lets a program that runs under the current account act as root without a person.
type OwnRisk struct {
	// Sudo: every command as root with sudo without a password.
	Sudo bool
	// SudoCommands are single commands that sudo runs without a password.
	SudoCommands []string
	// Docker: the account is in the group docker.
	Docker bool
}

// OwnRisk looks at the current account, whether or not it is an administrator. It never asks for a password. An
// error says that the rules of sudo are not known; Docker is right even then.
func (e Env) OwnRisk(ctx context.Context) (OwnRisk, error) {
	self := e.currentUser()
	var r OwnRisk
	groups, groupErr := e.accountsOf(deploysetup.DockerGroup)
	r.Docker = slices.Contains(groups[deploysetup.DockerGroup], self)
	if e.IsRoot != nil && e.IsRoot() {
		r.Sudo = true
		return r, groupErr
	}
	rules, err := e.sudoRules(ctx, self, self)
	if errors.Is(err, errSudoPassword) || errors.Is(err, exec.ErrNotFound) {
		err = nil
	}
	r.Sudo, r.SudoCommands = rules.full, rules.restricted
	return r, errors.Join(groupErr, err)
}
