package hostchange

import (
	"context"
	"errors"
	"os"
	"path"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// The crontabs of the accounts, /var/spool/cron, account by account.

// crontabKept says why the administrator of the first setup or root keeps what is here, empty for other accounts.
func crontabKept(admins setupAdmins, name string) string {
	if name == "root" || admins.untouched(name) != "" {
		return "the crontab of root and of the administrator of the first setup stays as it is"
	}
	return ""
}

// checkCrontab fills in what a restore does with the crontab of one account.
func (c *ServiceCheck) checkCrontab(admins setupAdmins) {
	name := path.Base(c.Path)
	if _, ok := passwdEntry(name); !ok {
		c.Problem = "no account of this name is here"
		return
	}
	if reason := crontabKept(admins, name); reason != "" {
		c.Off = true
		c.Notes = append(c.Notes, reason+" when they have one; theirs is taken only on your choice and when there is none")
	}
}

// passwdEntry is the line of an account of this server, split at its colons.
func passwdEntry(name string) ([]string, bool) {
	data, _ := hostFile("/etc/passwd")
	for _, line := range strings.Split(string(data), "\n") {
		if f := strings.Split(line, ":"); len(f) > 3 && f[0] == name {
			return f, true
		}
	}
	return nil, false
}

// crontabFolder is where cron of this system keeps the crontabs.
func crontabFolder(backend string) string {
	if backend == "dnf" {
		return cronSpool
	}
	return cronSpool + "/crontabs"
}

// crontabOwner is the owner of a crontab of the account: on Debian with the group crontab.
func crontabOwner(backend, name string) (uid, gid int, err error) {
	f, ok := passwdEntry(name)
	if !ok {
		return 0, 0, errors.New("no account of this name is here")
	}
	uid, uerr := strconv.Atoi(f[2])
	gid, gerr := strconv.Atoi(f[3])
	if backend != "dnf" {
		data, _ := hostFile("/etc/group")
		for _, line := range strings.Split(string(data), "\n") {
			if g := strings.Split(line, ":"); len(g) > 2 && g[0] == "crontab" {
				gid, gerr = strconv.Atoi(g[2])
			}
		}
	}
	return uid, gid, errors.Join(uerr, gerr)
}

func (s *serviceRestore) restoreCrontabs(ctx context.Context, entries []string) error {
	if len(entries) == 0 {
		return nil
	}
	admins, err := readSetupAdmins()
	if err != nil {
		return err
	}
	rules := copyRules{leaveOut: func(string, os.FileMode) string { return "" }, noRights: func(string) bool { return true }}
	if _, err := s.fetch(ctx, cronSpool, rules); err != nil {
		return err
	}
	for _, p := range entries {
		s.restoreCrontab(ctx, p, admins)
	}
	return nil
}

func (s *serviceRestore) restoreCrontab(ctx context.Context, p string, admins setupAdmins) {
	name := path.Base(p)
	dest := path.Join(crontabFolder(s.backend), name)
	from := unpackStage + p
	uid, gid, err := crontabOwner(s.backend, name)
	if err != nil {
		s.done(p, RestoreSkipped, err.Error())
		return
	}
	if fi, err := os.Lstat(from); err != nil || !fi.Mode().IsRegular() {
		s.done(p, RestoreSkipped, "the snapshot does not hold it as a file")
		return
	}
	if have, ok := hostFile(dest); ok {
		old, _ := os.ReadFile(from)
		switch reason := crontabKept(admins, name); {
		case string(have) == string(old):
			s.done(p, RestorePresent, "")
		case reason != "":
			s.done(p, RestorePresent, reason)
		default:
			s.done(p, RestorePresent, "the crontab here differs and stays: "+dest)
		}
		return
	}
	if _, err := os.Stat(path.Join(restoreRoot, path.Dir(dest))); err != nil {
		s.done(p, RestoreSkipped, "cron is not installed here: "+path.Dir(dest)+" is missing")
		return
	}
	if err := errors.Join(restoreChown(from, uid, gid), os.Chmod(from, 0o600)); err != nil {
		s.done(p, RestoreSkipped, err.Error())
		return
	}
	out := placement{}
	dir, base, err := openParentDir(path.Join(restoreRoot, dest))
	if err == nil {
		err = out.add(ctx, from, dir, base, path.Join(restoreRoot, dest))
		_ = unix.Close(dir)
	}
	s.report(p, out, err)
}
