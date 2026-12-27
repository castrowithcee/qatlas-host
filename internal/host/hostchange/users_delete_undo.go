package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

// dayArg is a day field as chage takes it: -1 clears the field.
func dayArg(d string) string {
	if d == "" {
		return "-1"
	}
	return d
}

// inverseDelete creates the account again as recorded: the own group first where the delete removed it, the
// account without a home of its own making, then the shadow entry, the hash through chpasswd -e on standard
// input and the aging fields through chage. It never deletes anything.
func (u userActions) inverseDelete(prev json.RawMessage) (Plan, error) {
	var st deleteState
	if err := decodeState(prev, &st); err != nil {
		return Plan{}, err
	}
	if err := st.check(); err != nil {
		return Plan{}, errors.New("the recorded user cannot be restored")
	}
	var cmds []Command
	sentence := fmt.Sprintf("Create the user %s again with UID %d and the primary group %s", st.Name, st.UID, st.Group)
	if st.OwnGroup {
		cmds = append(cmds, Command{Argv: []string{"groupadd", "-g", strconv.Itoa(st.GID), st.Group}})
		sentence += fmt.Sprintf(" (created again with GID %d)", st.GID)
	}
	useradd := []string{"useradd", "-u", strconv.Itoa(st.UID), "-g", st.Group}
	if len(st.Groups) > 0 {
		useradd = append(useradd, "-G", strings.Join(st.Groups, ","))
		sentence += ", in " + groupWords(st.Groups)
	}
	useradd = append(useradd, "-d", st.Home, "-M", "-s", st.Shell, "-c", st.GECOS, st.Name)
	if !st.Created {
		cmds = append(cmds, Command{Argv: useradd})
	}
	cmds = append(cmds,
		Command{Argv: []string{"chpasswd", "-e"}, Secret: []byte(st.Name + ":" + st.Hash + "\n"), SecretLabel: previousHashLabel},
		Command{Argv: []string{"chage", "-d", dayArg(st.Lastchg), "-m", dayArg(st.Min), "-M", dayArg(st.Max),
			"-W", dayArg(st.Warn), "-I", dayArg(st.Inactive), "-E", dayArg(st.Expire), st.Name}},
	)
	sentence += ", with the previous password, its aging and the expiry; the home " + st.Home + " is used as it is."
	return Plan{
		Sentence: sentence,
		Commands: cmds,
		Redact:   [][]byte{[]byte(st.Hash)},
		Capture: func(context.Context) (json.RawMessage, error) {
			if err := u.refuseDeleteBack(st); err != nil {
				return nil, err
			}
			return json.Marshal(map[string]any{"name": st.Name, "uid": st.UID})
		},
		Check: func(context.Context) error {
			users, err := accountRows(u.h.Accounts.PasswdPath)
			if err != nil {
				return err
			}
			if !slices.Equal(rowOf(users, st.Name), st.passwd()) {
				return fmt.Errorf("the passwd entry of %s is not as it was", st.Name)
			}
			groups, err := u.groupRows()
			if err != nil {
				return err
			}
			if g, ok := findGroup(groups, st.Group); !ok || g.gid != st.GID {
				return fmt.Errorf("the primary group %s of %s is not as it was", st.Group, st.Name)
			}
			if !slices.Equal(listedIn(groups, st.Name), st.Groups) {
				return fmt.Errorf("the groups of %s are not as they were", st.Name)
			}
			shadowRows, err := accountRows(u.h.Accounts.ShadowPath)
			if err != nil {
				return err
			}
			if sh := rowOf(shadowRows, st.Name); len(sh) < 8 || !slices.Equal(sh[:8], st.shadow()) {
				return fmt.Errorf("the shadow entry of %s is not as it was", st.Name)
			}
			return nil
		},
	}, nil
}

// refuseDeleteBack refuses to create the account of st again where its name, its UID or its groups are not free or not as
// they were.
func (u userActions) refuseDeleteBack(st deleteState) error {
	if _, err := u.account(st.Name); err == nil && st.Created {
		return nil
	} else if err == nil {
		return Refusef("a user %s exists again; it is not created a second time", st.Name)
	} else if !errors.Is(err, hostadmin.ErrNotFound) {
		return err
	}
	users, err := accountRows(u.h.Accounts.PasswdPath)
	if err != nil {
		return err
	}
	for _, f := range users {
		if len(f) >= 3 && f[2] == strconv.Itoa(st.UID) {
			return Refusef("UID %d belongs to %s now; %s is not created again", st.UID, f[0], st.Name)
		}
	}
	return u.refuseGroupsBack(st)
}

func (u userActions) refuseGroupsBack(st deleteState) error {
	groups, err := u.groupRows()
	if err != nil {
		return err
	}
	g, ok := findGroup(groups, st.Group)
	switch {
	case st.OwnGroup && ok:
		return Refusef("a group %s exists again; %s is not created again", st.Group, st.Name)
	case st.OwnGroup:
		if i := slices.IndexFunc(groups, func(g groupRow) bool { return g.gid == st.GID }); i >= 0 {
			return Refusef("GID %d belongs to the group %s now; %s is not created again", st.GID, groups[i].name, st.Name)
		}
	case !ok:
		return Refusef("there is no group %s any more; %s is not created again", st.Group, st.Name)
	case g.gid != st.GID:
		return Refusef("the group %s now has GID %d instead of %d; %s is not created again", st.Group, g.gid, st.GID, st.Name)
	}
	for _, name := range st.Groups {
		if _, ok := findGroup(groups, name); !ok {
			return Refusef("there is no group %s any more; %s is not created again", name, st.Name)
		}
	}
	return nil
}
