// Package profilehost connects the building blocks of a profile with the host: what they read it through and the
// actions of the host changes they plan. It lies beside package profile because the host changes import that package.
package profilehost

import (
	"context"
	"errors"

	"github.com/castrowithcee/qatlas-host/internal/host/firstsetup"
	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// Place is the place of the updates of the host in the schedule: the weekdays (mon..sun), the minute of the day and
// the clock of the schedule.
type Place struct {
	Days  []string
	Start int
	Zone  string
}

// Env returns the access of the building blocks to the host that pkg reads. place returns the place of the updates; nil
// is for a caller that compares only and plans nothing. deploy says the deploy service of the system engine is set up,
// which the plan of a container recipe depends on; area is how the purpose areas are read, accounts how the users, sshd how
// the SSH server and fw how the firewall.
func Env(pkg func() pkgmgr.Env, place func() (Place, error), deploy func() bool, area Areas, accounts func() *hostadmin.Host, sshd SSH, fw Firewall) profile.Env {
	return profile.Env{
		Firewall: func(ctx context.Context, ssh profile.SSHWant) (profile.FirewallPlanner, error) {
			return readFirewall(ctx, fw, sshd, ssh)
		},
		SSH:     func(ctx context.Context) (profile.SSHPlanner, error) { return readSSH(ctx, sshd) },
		Admin:   func(context.Context) (profile.AdminPlanner, error) { return readAdmin(accounts()) },
		Areas:   func(context.Context) (profile.AreaPlanner, error) { return readAreas(area) },
		Recipes: func(ctx context.Context) (profile.RecipePlanner, error) { return readRecipes(ctx, pkg(), deploy()) },
		Updates: func(ctx context.Context) (pkgmgr.AutoUpdates, error) { return pkgmgr.ReadAuto(ctx, pkg()) },
		SetUpUpdates: func(_ context.Context, have pkgmgr.AutoUpdates) (profile.Step, error) {
			if place == nil {
				return profile.Step{}, errors.New("no access to the schedule of the host")
			}
			p, err := place()
			if err != nil {
				return profile.Step{}, err
			}
			a := firstsetup.State{Facts: firstsetup.Facts{Auto: have}}.AutoAction(p.Days, p.Start, p.Zone)
			return profile.Step{Action: a.ID, Args: a.Args}, nil
		},
	}
}
