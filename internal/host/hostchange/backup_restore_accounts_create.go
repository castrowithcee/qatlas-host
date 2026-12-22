package hostchange

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/oldaccounts"
)

// restoreAccountRun runs a program of the account databases as root and returns what it printed; tests replace it.
var restoreAccountRun = func(ctx context.Context, c Command) ([]byte, error) {
	if err := validateCommand(c); err != nil {
		return nil, err
	}
	return systemCommand(ctx, c).CombinedOutput()
}

func accountCommand(ctx context.Context, argv ...string) error {
	if out, err := restoreAccountRun(ctx, Command{Argv: argv}); err != nil {
		return fmt.Errorf("%s: %w: %s", argv[0], err, oneLine(string(out)))
	}
	return nil
}

func (r *accountRestore) group(ctx context.Context, name string) error {
	id := RestoreGroupPrefix + name
	plan, err := r.host.Plan(r.old)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(plan.Groups, func(g oldaccounts.GroupPlan) bool { return g.Name == name })
	if i < 0 {
		r.done(id, RestoreSkipped, "the old server has no such group of its own")
		return nil
	}
	g := plan.Groups[i]
	notes := strings.Join(g.Notes, "; ")
	switch {
	case g.Here:
		r.done(id, RestorePresent, notes)
		return nil
	case !g.Creates():
		r.done(id, RestoreSkipped, g.Reason)
		return nil
	}
	if err := r.createGroup(ctx, g); err != nil {
		r.done(id, RestoreSkipped, "not created: "+err.Error())
		return nil
	}
	r.done(id, RestoreApplied, notes)
	return nil
}

func (r *accountRestore) createGroup(ctx context.Context, g oldaccounts.GroupPlan) error {
	err := accountCommand(ctx, "groupadd", "-g", strconv.Itoa(g.Number), g.Name)
	if err == nil {
		var here oldaccounts.Databases
		if here, err = r.host.Read(); err == nil {
			if mine := here.Group(g.Name); mine == nil || mine.GID != g.Number {
				err = errors.New("the group did not get its number")
			}
		}
	}
	if err != nil {
		return errors.Join(err, r.dropGroup(context.WithoutCancel(ctx), g.Name))
	}
	return nil
}

func (r *accountRestore) dropGroup(ctx context.Context, name string) error {
	here, err := r.host.Read()
	if err != nil || here.Group(name) == nil {
		return err
	}
	return because("the group "+name+" stayed", accountCommand(ctx, "groupdel", name))
}

func (r *accountRestore) user(ctx context.Context, name string) error {
	id := RestoreUserPrefix + name
	plan, err := r.host.Plan(r.old)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(plan.Accounts, func(a oldaccounts.AccountPlan) bool { return a.Name == name })
	if i < 0 {
		r.done(id, RestoreSkipped, "the old server has no such account of its own")
		return nil
	}
	a := plan.Accounts[i]
	switch {
	case a.Here:
		r.done(id, RestorePresent, strings.Join(a.Notes, "; "))
		return nil
	case !a.Creates():
		r.done(id, RestoreSkipped, a.Reason)
		return nil
	case a.NeedsGroup() != "":
		r.done(id, RestoreSkipped, "its primary group "+a.NeedsGroup()+" is not here: take "+RestoreGroupPrefix+a.NeedsGroup()+" too")
		return nil
	}
	notes, err := r.create(ctx, a)
	if err != nil {
		r.done(id, RestoreSkipped, "not created: "+err.Error())
		return nil
	}
	r.done(id, RestoreApplied, strings.Join(notes, "; "))
	return nil
}

// create makes the whole account or nothing of it, and returns what is to be said about it.
func (r *accountRestore) create(ctx context.Context, a oldaccounts.AccountPlan) ([]string, error) {
	mail := path.Join(restoreRoot, "/var/mail", a.Name)
	_, mailErr := os.Lstat(mail)
	if err := r.build(ctx, a); err != nil {
		if errors.Is(mailErr, fs.ErrNotExist) {
			defer func() { _ = os.Remove(mail) }()
		}
		return nil, errors.Join(err, r.drop(context.WithoutCancel(ctx), a))
	}
	notes := a.Notes
	for _, g := range a.Waiting {
		notes = append(notes, "it does not join "+g+", which is not here")
	}
	if err := r.subordinate(ctx, a); err != nil {
		notes = append(notes, "it comes without its old subordinate numbers: "+err.Error())
	}
	if t := a.RightsText(); t != "" {
		notes = append(notes, t)
	}
	return notes, nil
}

// build creates the account. It stays ended until everything is set, so that nobody can log in meanwhile, not even
// with a password that is locked in the end.
func (r *accountRestore) build(ctx context.Context, a oldaccounts.AccountPlan) error {
	if a.NewPrimary {
		if err := r.createGroup(ctx, a.Primary); err != nil {
			return err
		}
	}
	add := []string{"useradd", "-u", strconv.Itoa(a.Number), "-g", a.Primary.Name, "-d", a.Home, "-s", a.Login, "-c", a.Comment, "-e", "1970-01-02",
		// The numbers useradd would take by itself could be those of the next account.
		"-K", "SUB_UID_COUNT=0", "-K", "SUB_GID_COUNT=0"}
	if len(a.Groups) > 0 {
		add = append(add, "-G", strings.Join(a.Groups, ","))
	}
	home := "-M"
	if a.NewHome {
		home = "-m"
	}
	if err := accountCommand(ctx, append(add, home, a.Name)...); err != nil {
		return err
	}
	p := a.Password
	if p.Hash != "" {
		// What the program prints is not passed on: it could hold the line it read.
		if _, err := restoreAccountRun(ctx, Command{Argv: []string{"chpasswd", "-e"}, Secret: []byte(a.Name + ":" + string(p.Hash) + "\n"), SecretLabel: previousHashLabel}); err != nil {
			return fmt.Errorf("chpasswd: %w: the old password could not be set", err)
		}
		if p.Locked {
			if err := accountCommand(ctx, "usermod", "-L", a.Name); err != nil {
				return err
			}
		}
	}
	age := []string{"chage"}
	for _, f := range []struct{ flag, day string }{{"-d", p.Changed}, {"-m", p.Min}, {"-M", p.Max}, {"-W", p.Warn}, {"-I", p.Inactive}, {"-E", p.Expire}} {
		day := f.day
		if day == "" {
			day = "-1"
		}
		age = append(age, f.flag, day)
	}
	if err := r.verify(a); err != nil {
		return err
	}
	return accountCommand(ctx, append(age, a.Name)...)
}

// verify reads the account back.
func (r *accountRestore) verify(a oldaccounts.AccountPlan) error {
	here, err := r.host.Read()
	if err != nil {
		return err
	}
	got := here.Account(a.Name)
	group := here.Group(a.Primary.Name)
	switch {
	case got == nil || group == nil:
		return errors.New("the account is not there afterwards")
	case got.UID != a.Number || got.GID != group.GID || got.GID != a.Primary.Number:
		return errors.New("the account did not get its numbers")
	case got.Home != a.Home || got.Shell != a.Login:
		return errors.New("the account did not get its home and shell")
	case got.Password.Hash != a.Password.Hash || got.Password.Locked != a.Password.Locked:
		return errors.New("the account did not get its password")
	}
	for _, g := range a.Groups {
		if mine := here.Group(g); mine == nil || !slices.Contains(mine.Members, a.Name) {
			return errors.New("the account did not join the group " + g)
		}
	}
	return nil
}

// drop removes what build made of the account and says what stayed.
func (r *accountRestore) drop(ctx context.Context, a oldaccounts.AccountPlan) error {
	here, err := r.host.Read()
	if err != nil {
		return err
	}
	if here.Account(a.Name) != nil {
		if err := accountCommand(ctx, "userdel", a.Name); err != nil {
			return fmt.Errorf("a part of the account stayed, ended and without a login: %w", err)
		}
	}
	if a.NewHome {
		if err := os.RemoveAll(path.Join(restoreRoot, a.Home)); err != nil {
			return fmt.Errorf("its new home stayed: %w", err)
		}
	}
	if a.NewPrimary {
		return r.dropGroup(ctx, a.Primary.Name)
	}
	if here, err = r.host.Read(); err == nil && here.Group(a.Primary.Name) == nil {
		// userdel takes an empty group of the same name along, which was here before.
		return accountCommand(ctx, "groupadd", "-g", strconv.Itoa(a.Primary.Number), a.Primary.Name)
	}
	return err
}

// subordinate gives the account the ranges of the old server and no other ones.
func (r *accountRestore) subordinate(ctx context.Context, a oldaccounts.AccountPlan) error {
	here, err := r.host.Read()
	if err != nil {
		return err
	}
	argv := []string{"usermod"}
	for _, f := range []struct {
		del, add   string
		have, want []oldaccounts.Range
	}{{"--del-subuids", "--add-subuids", oldaccounts.Of(here.SubUIDs, a.Name), a.AddUIDs}, {"--del-subgids", "--add-subgids", oldaccounts.Of(here.SubGIDs, a.Name), a.AddGIDs}} {
		if slices.Equal(f.have, f.want) {
			continue
		}
		for _, x := range f.have {
			argv = append(argv, f.del, x.Text())
		}
		for _, x := range f.want {
			argv = append(argv, f.add, x.Text())
		}
	}
	if len(argv) == 1 {
		return nil
	}
	return accountCommand(ctx, append(argv, a.Name)...)
}
