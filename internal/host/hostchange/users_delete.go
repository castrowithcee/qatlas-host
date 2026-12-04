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
	name, withHome, permanent, err := parseDeleteArgs(args)
	if err != nil {
		return Plan{}, err
	}
	var plan Plan
	switch {
	case withHome:
		plan = u.planDeleteHome(name, permanent)
	case permanent:
		plan = u.planDeletePermanent(name)
	default:
		plan = u.planDeleteKeep(name)
	}
	if permanent {
		plan.Sentence += permanentSuffix
	}
	return plan, nil
}

// goneCheck is the check that the user no longer exists.
func (u userActions) goneCheck(name string) func(context.Context) error {
	return func(context.Context) error {
		if _, err := u.account(name); !errors.Is(err, hostadmin.ErrNotFound) {
			return fmt.Errorf("%s still exists", name)
		}
		return nil
	}
}

func (u userActions) planDeleteHome(name string, permanent bool) Plan {
	var home string
	return Plan{
		Sentence:      "Delete the user " + name + " together with its home and mail spool.",
		Commands:      []Command{{Argv: []string{"userdel", "-r", name}}},
		NotReversible: "the home and mail spool are deleted",
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			usr, err := u.deletable(ctx, name, permanent)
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
			if err := u.goneCheck(name)(ctx); err != nil {
				return err
			}
			if _, err := os.Lstat(home); !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("the home %s still exists", home)
			}
			return nil
		},
	}
}

func (u userActions) planDeleteKeep(name string) Plan {
	var st deleteState
	return Plan{
		Sentence: "Delete the user " + name + "; its home and files stay.",
		Commands: []Command{{Argv: []string{"userdel", name}}},
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			usr, err := u.deletable(ctx, name, false)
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
		Check: u.goneCheck(name),
	}
}

// deletable reads the user a delete takes and enforces the rules every delete shares.
// With permanent the checks of an exact undo are skipped; the protections and the running processes stay.
func (u userActions) deletable(ctx context.Context, name string, permanent bool) (hostadmin.User, error) {
	usr, err := u.target(name, anyUID)
	if err != nil {
		return hostadmin.User{}, err
	}
	if actor := ActingUID(ctx); actor != 0 && actor == usr.UID {
		return hostadmin.User{}, Refusef("you cannot delete your own account" + wayOtherAdminActs)
	}
	if err := u.guardRevoke(ctx, usr); err != nil {
		return hostadmin.User{}, err
	}
	if !permanent {
		if err := u.checkSharedIDs(usr); err != nil {
			return hostadmin.User{}, err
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
