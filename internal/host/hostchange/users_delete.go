package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

// Deleting a user keeps its home unless with-home asks otherwise. Without the home the delete is undone by
// creating the account again exactly as it was: the same UID, primary group, supplementary groups, passwd
// fields and shadow entry. With the home it is final.

// hasProcesses reports whether a process runs with the user's UID as its real or effective UID. A process that
// ends while the table is read is skipped.
func (u userActions) hasProcesses(uid int) (bool, error) {
	if u.h.Proc == "" {
		return false, errors.New("the processes of the host cannot be read")
	}
	entries, err := os.ReadDir(u.h.Proc)
	if err != nil {
		return false, err
	}
	want := strconv.Itoa(uid)
	for _, e := range entries {
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		data, err := os.ReadFile(filepath.Join(u.h.Proc, e.Name(), "status"))
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
			continue
		}
		if err != nil {
			return false, err
		}
		for _, line := range strings.Split(string(data), "\n") {
			if rest, ok := strings.CutPrefix(line, "Uid:"); ok {
				if ids := strings.Fields(rest); len(ids) >= 2 && (ids[0] == want || ids[1] == want) {
					return true, nil
				}
				break
			}
		}
	}
	return false, nil
}

// planDelete reads "<name>" or "<name> with-home".
func (u userActions) planDelete(args []string, _ []byte) (Plan, error) {
	if len(args) < 1 || len(args) > 2 || len(args) == 2 && args[1] != optionWithHome {
		return Plan{}, Argf("user.delete needs a user name and optionally %s", optionWithHome)
	}
	name := args[0]
	if err := checkName("user", name); err != nil {
		return Plan{}, err
	}
	gone := func(context.Context) error {
		if _, err := u.account(name); !errors.Is(err, hostadmin.ErrNotFound) {
			return fmt.Errorf("%s still exists", name)
		}
		return nil
	}
	if len(args) == 2 {
		var home string
		return Plan{
			Sentence:      "Delete the user " + name + " together with its home and mail spool.",
			Commands:      []Command{{Argv: []string{"userdel", "-r", name}}},
			NotReversible: "the home and mail spool are deleted",
			Capture: func(ctx context.Context) (json.RawMessage, error) {
				usr, err := u.deletable(ctx, name)
				if err != nil {
					return nil, err
				}
				// What else the home holds is the admin's choice, named in the confirmation; only a path that
				// cannot be named safely is refused.
				if !cleanPath(usr.Home) {
					return nil, Refusef("the home %q of %s is unusual and is not deleted; delete the user and keep the home", usr.Home, name)
				}
				home = usr.Home
				return json.Marshal(map[string]any{"name": name, "uid": usr.UID, "home": home})
			},
			Check: func(ctx context.Context) error {
				if err := gone(ctx); err != nil {
					return err
				}
				if _, err := os.Lstat(home); !errors.Is(err, fs.ErrNotExist) {
					return fmt.Errorf("the home %s still exists", home)
				}
				return nil
			},
		}, nil
	}
	var st deleteState
	return Plan{
		Sentence: "Delete the user " + name + "; its home and files stay.",
		Commands: []Command{{Argv: []string{"userdel", name}}},
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			usr, err := u.deletable(ctx, name)
			if err != nil {
				return nil, err
			}
			if st, err = u.deleteSnapshot(usr); err != nil {
				return nil, err
			}
			return json.Marshal(st)
		},
		// Whether userdel removed the own group depends on its settings; the restore follows what it did.
		Seal: func(context.Context) (json.RawMessage, error) {
			groups, err := u.groupRows()
			if err != nil {
				return nil, err
			}
			g, ok := findGroup(groups, st.Group)
			st.OwnGroup = st.Group == st.Name && !(ok && g.gid == st.GID)
			return json.Marshal(st)
		},
		Check: gone,
	}, nil
}

// deletable reads the user a delete takes and enforces the rules every delete shares.
func (u userActions) deletable(ctx context.Context, name string) (hostadmin.User, error) {
	usr, err := u.target(name, anyUID)
	if err != nil {
		return hostadmin.User{}, err
	}
	if actor := ActingUID(ctx); actor != 0 && actor == usr.UID {
		return hostadmin.User{}, Refusef("you cannot delete your own account")
	}
	if err := u.guardRevoke(ctx, usr); err != nil {
		return hostadmin.User{}, err
	}
	users, err := accountRows(u.h.Accounts.PasswdPath)
	if err != nil {
		return hostadmin.User{}, err
	}
	groups, err := u.groupRows()
	if err != nil {
		return hostadmin.User{}, err
	}
	own, hasOwn := findGroup(groups, name)
	for _, f := range users {
		if len(f) < 7 || f[0] == name {
			continue
		}
		if f[2] == strconv.Itoa(usr.UID) {
			return hostadmin.User{}, Refusef("%s shares UID %d with %s; the delete is refused because it could not be undone exactly", name, usr.UID, f[0])
		}
		if hasOwn && f[3] == strconv.Itoa(own.gid) {
			return hostadmin.User{}, Refusef("the group %s is the primary group of %s; the delete is refused because it could not be undone exactly", name, f[0])
		}
	}
	running, err := u.hasProcesses(usr.UID)
	if err != nil {
		return hostadmin.User{}, fmt.Errorf("read the running processes: %w", err)
	}
	if running {
		return hostadmin.User{}, Refusef("%s still has running processes; end them first", name)
	}
	return usr, nil
}
