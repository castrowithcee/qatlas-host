package hostchange

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

// The actions for users and groups run the tools of the system, each of which does its work or nothing. What stands of a
// change that did not finish follows from the accounts as they are.

// withCutOff adds to the actions for users and groups how what stands of each is told. user.set-password has none: its
// undo is right in every state, since it sets the previous password again whether or not a new one was set.
func (u userActions) withCutOff(d Definition) Definition {
	switch d.ID {
	case ActionUserCreate:
		d.CutOff = cutOff(u.cutOffCreate)
	case ActionUserCreateService:
		d.CutOff = cutOff(u.cutOffCreateService)
	case ActionUserSetAdmin, ActionUserSetDocker, ActionUserEnable, ActionUserAddGroups, ActionUserRemoveGroups:
		d.CutOff = cutOff(u.cutOffMembership)
	case ActionUserLock, ActionUserUnlock:
		d.CutOff = cutOff(u.cutOffLock)
	case ActionUserDelete:
		d.CutOff = cutOff(u.cutOffDelete)
	case ActionUserAddKey:
		d.CutOff = cutOff(u.cutOffKey(true))
	case ActionUserRemoveKey:
		d.CutOff = cutOff(u.cutOffKey(false))
	case ActionGroupCreate:
		d.CutOff = cutOff(u.cutOffGroupCreate)
	case ActionGroupDelete:
		d.CutOff = cutOff(u.cutOffGroupDelete)
	case ActionGroupRename:
		d.CutOff = cutOff(u.cutOffGroupRename)
	case ActionGroupSetMembers:
		d.CutOff = cutOff(u.cutOffGroupMembers)
	}
	return d
}

// cutOffCreate: the account may lack its password or the mark that it must be changed, which tells an unused account
// otherwise. It still has to be as useradd made it for the change, and the undo keeps one that has a login.
func (u userActions) cutOffCreate(_ context.Context, st *createState) error {
	usr, err := u.h.Accounts.User(st.Name)
	if errors.Is(err, hostadmin.ErrNotFound) {
		return errNothingStands
	}
	if err != nil {
		return err
	}
	rows, err := accountRows(u.h.Accounts.PasswdPath)
	if err != nil {
		return err
	}
	if f := rowOf(rows, st.Name); len(f) < 7 || f[4] != "" || f[6] != loginShell || usr.Home != st.Home {
		return Refusef("%s is not as the change that did not finish makes it; the account is kept", st.Name)
	}
	st.Unfinished = true
	return nil
}

func (u userActions) cutOffCreateService(_ context.Context, st *createServiceState) error {
	usr, err := u.h.Accounts.User(st.Name)
	if errors.Is(err, hostadmin.ErrNotFound) {
		return errNothingStands
	}
	if err == nil && st.UID == anyUID {
		st.UID = usr.UID
	}
	return err
}

// cutOffMembership leaves the groups that the change still alters.
func (u userActions) cutOffMembership(_ context.Context, st *membershipState) error {
	usr, err := u.h.Accounts.User(st.Name)
	if err != nil || usr.UID != st.UID {
		return nil // the undo refuses it
	}
	stands := false
	for _, g := range st.Groups {
		if memberOf(usr, g) == st.Before[g] {
			st.Before[g] = st.Add
		}
		stands = stands || st.Before[g] != st.Add
	}
	if !stands {
		return errNothingStands
	}
	return nil
}

func (u userActions) cutOffLock(_ context.Context, st *lockState) error {
	if now, err := u.shadow(st.Name); err == nil && now.Hash == st.Hash && now.Expire == st.Expire {
		return errNothingStands
	}
	return nil
}

// cutOffDelete: with the account gone, whether userdel took the own group with it is read as after the delete. An account
// that is there with its UID was never deleted, or an undo made it again and did not get to its password and its aging: it
// has then no password or the recorded one with the aging of a new account.
func (u userActions) cutOffDelete(_ context.Context, st *deleteState) error {
	users, err := accountRows(u.h.Accounts.PasswdPath)
	if err != nil {
		return err
	}
	groups, err := u.groupRows()
	if err != nil {
		return err
	}
	if row := rowOf(users, st.Name); row != nil {
		shadows, err := accountRows(u.h.Accounts.ShadowPath)
		if err != nil {
			return err
		}
		sh := rowOf(shadows, st.Name)
		if !slices.Equal(row, st.passwd()) || len(sh) < 8 || slices.Equal(sh[:8], st.shadow()) || sh[1] != st.Hash && strings.Trim(sh[1], "!") != "" {
			return errNothingStands
		}
		st.OwnGroup, st.Created = false, true
		return nil
	}
	g, ok := findGroup(groups, st.Group)
	st.OwnGroup = st.Group == st.Name && !(ok && g.gid == st.GID)
	return nil
}

func (u userActions) cutOffKey(added bool) func(context.Context, *keyState) error {
	return func(_ context.Context, st *keyState) error {
		if lines, err := u.keyLines(st.Name); err == nil && hasFingerprint(lines, st.Fingerprint) != added {
			return errNothingStands
		}
		return nil
	}
}

func (u userActions) cutOffGroupCreate(_ context.Context, st *groupState) error {
	groups, err := u.groupRows()
	if err != nil {
		return err
	}
	g, ok := findGroup(groups, st.Name)
	if !ok {
		return errNothingStands
	}
	if st.GID == anyUID {
		st.GID = g.gid
	}
	return nil
}

// cutOffGroupDelete: a group that is there with its GID but without any of its members is one that an undo made again.
func (u userActions) cutOffGroupDelete(_ context.Context, st *groupState) error {
	groups, err := u.groupRows()
	if err != nil {
		return err
	}
	g, ok := findGroup(groups, st.Name)
	switch {
	case !ok || g.gid != st.GID:
		return nil
	case len(g.members) > 0 || len(st.Members) == 0:
		return errNothingStands
	}
	st.Created = true
	return nil
}

func (u userActions) cutOffGroupRename(_ context.Context, st *renameState) error {
	groups, err := u.groupRows()
	if err != nil {
		return err
	}
	if g, ok := findGroup(groups, st.Old); ok && g.gid == st.GID {
		return errNothingStands
	}
	return nil
}

// cutOffGroupMembers leaves the users whose membership in the group or in qhost the change still alters.
func (u userActions) cutOffGroupMembers(_ context.Context, st *membersState) error {
	groups, err := u.groupRows()
	if err != nil {
		return err
	}
	g, ok := findGroup(groups, st.Group)
	if !ok || g.gid != st.GID {
		return nil // the undo refuses it
	}
	qhost, _ := findGroup(groups, hostadmin.GroupQhost)
	st.Changes = slices.DeleteFunc(st.Changes, func(c memberChange) bool {
		return slices.Contains(g.members, c.Name) != c.Add && !(c.Qhost && slices.Contains(qhost.members, c.Name) == c.Add)
	})
	for i := range st.Changes {
		c := &st.Changes[i]
		c.Qhost = c.Qhost && slices.Contains(qhost.members, c.Name) == c.Add
		c.QhostOnly = slices.Contains(g.members, c.Name) != c.Add
	}
	if len(st.Changes) == 0 {
		return errNothingStands
	}
	return nil
}

// unusedAccount refuses to delete a created account that somebody used or changed since.
func (u userActions) unusedAccount(st createState, usr hostadmin.User) error {
	// A first login forces the change of the initial password before any session starts, both through PAM and in sshd; a
	// password that is no longer marked for a change means the account was used or changed since, and it is kept. Only a
	// change that did not finish may have left it without the mark.
	sh, err := u.shadow(st.Name)
	if err != nil {
		return err
	}
	if sh.Lastchg != "0" && !st.Unfinished {
		return Refusef("the initial password of %s is no longer pending a change; the account is kept", st.Name)
	}
	logged, err := u.loginRecorded(usr.UID)
	if err != nil {
		return Refusef("whether %s has logged in cannot be determined (%v); the account is kept", st.Name, err)
	}
	if logged {
		return Refusef("%s has logged in; the account is kept", st.Name)
	}
	return nil
}
