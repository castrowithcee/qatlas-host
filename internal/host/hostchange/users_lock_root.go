package hostchange

import (
	"context"
	"encoding/json"
	"fmt"
)

// root is the one account whose lock stops the password only: an account that has ended also breaks its cron jobs
// and su, which the packages and services of the host rely on. A key login of root stays possible, which sshd
// controls with PermitRootLogin.

const rootName = "root"

func (u userActions) planLockRoot(permanent bool) (Plan, error) {
	if permanent {
		return Plan{}, Argf("%s of %s cannot be made %s: the lock is always recorded exactly", ActionUserLock, rootName, OptionPermanent)
	}
	return Plan{
		Sentence: "Lock the password of root: root can no longer log in with a password. The account itself does not end, so its " +
			"scheduled jobs, sudo and su keep working, and an SSH key of root is not affected. It runs only while another " +
			"administrator with an SSH key exists, which is the way back.",
		Commands: []Command{{Argv: []string{"usermod", "-L", rootName}}},
		Capture: func(context.Context) (json.RawMessage, error) {
			usr, err := u.target(rootName, anyUID)
			if err != nil {
				return nil, err
			}
			st, err := u.lockSnapshot(usr.Name, usr.UID)
			if err != nil {
				return nil, err
			}
			if hashLocked(st.Hash) {
				return nil, Refusef("nothing to change: the password of root is locked already")
			}
			if err := u.guardRootLock(); err != nil {
				return nil, err
			}
			return json.Marshal(st)
		},
		Check: func(context.Context) error {
			now, err := u.shadow(rootName)
			if err != nil {
				return err
			}
			if !hashLocked(now.Hash) {
				return fmt.Errorf("the password of root is not locked")
			}
			return nil
		},
	}, nil
}

// guardRootLock keeps the way back: root's password is locked only while another administrator who is not ended
// has an SSH key and a password that is not locked, because that account can still log in and unlock it with sudo.
func (u userActions) guardRootLock() error {
	users, err := u.h.Accounts.Users()
	if err != nil {
		return err
	}
	for _, o := range users {
		if o.UID != 0 && o.Admin && o.Enabled && !lockedOut(o) && len(o.SSHKeys) > 0 && o.Locked != nil && !*o.Locked {
			return nil
		}
	}
	return Refusef("no other administrator with access to qhost, an SSH key and a password for sudo exists, so nobody could log in and undo this; " +
		"create one first with user.create, user.set-admin and user.add-key")
}
