package hostchange

import (
	"context"
	"encoding/json"
	"os"
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

// Locking an account and removing a key never take the last way in: somebody with administrator rights can still log in
// afterwards, and so can the person behind the change.

// isPerson reports whether usr is the person behind the change, also one who became root with su instead of sudo.
func (u userActions) isPerson(ctx context.Context, usr hostadmin.User) bool {
	return slices.Contains(LoginHost{Proc: u.h.Proc, PID: os.Getpid()}.personUIDs(ctx), usr.UID)
}

// canLogin reports whether the account can still log in without the key with the fingerprint without: with another key,
// or with its password unless SSH takes none.
func (u userActions) canLogin(ctx context.Context, usr hostadmin.User, without string) bool {
	if lockedOut(usr) {
		return false
	}
	if slices.ContainsFunc(usr.SSHKeys, func(k hostadmin.SSHKey) bool { return k.Fingerprint != without }) {
		return true
	}
	if usr.Locked == nil || *usr.Locked {
		return false
	}
	if u.h.SSH == nil {
		return true
	}
	e, err := u.h.SSH(ctx)
	return err != nil || e.PasswordAuthentication != "no" || e.KbdInteractiveAuthentication != "no"
}

// guardWayIn refuses a change after which the administrator usr cannot log in and no other administrator can either.
func (u userActions) guardWayIn(ctx context.Context, usr hostadmin.User) error {
	if !usr.Admin || !usr.Enabled {
		return nil
	}
	users, err := u.h.Accounts.Users()
	if err != nil {
		return err
	}
	for _, o := range users {
		if o.UID != usr.UID && o.Admin && o.Enabled && u.canLogin(ctx, o, "") {
			return nil
		}
	}
	return Refusef("%s is the last administrator who can still log in: every other one has no SSH key and no password that SSH takes; "+
		"first give another administrator a key with 'qhost host apply user.add-key <name>' (Host > Users in the terminal interface)", usr.Name)
}

// guardedRemoveKey is the removal of a key by a person, who may not take the last way in with it.
func (u userActions) guardedRemoveKey(name, fp string) Plan {
	plan := u.removeKeyPlan(name, anyUID, fp, "Remove the SSH key "+fp+" from "+name+".")
	capture := plan.Capture
	plan.Capture = func(ctx context.Context) (json.RawMessage, error) {
		state, err := capture(ctx)
		if err != nil {
			return nil, err
		}
		usr, err := u.target(name, anyUID)
		if err != nil || u.canLogin(ctx, usr, fp) {
			return state, err
		}
		if u.isPerson(ctx, usr) {
			return nil, Refusef("this is the only way you can log in as %s, so removing it would lock you out; first add another SSH key", name)
		}
		return state, u.guardWayIn(ctx, usr)
	}
	return plan
}
