package hostchange

import (
	"context"
	"encoding/json"
	"slices"
)

// With the option permanent a root command skips the checks that an undo would restore the state exactly. The
// change is then final: the journal keeps only who and what, and an undo is refused.

// OptionPermanent is the option that lifts a refusal because a change could not be undone; the change is then
// final. Only a root command takes it, never a proposal.
const OptionPermanent = "permanent"

const permanentSuffix = " With permanent this cannot be undone."

// splitPermanent takes the option permanent off the arguments.
func splitPermanent(args []string) (rest []string, permanent bool) {
	rest = slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == OptionPermanent })
	return rest, len(rest) != len(args)
}

// parseDeleteArgs reads "<name> [with-home] [permanent]".
func parseDeleteArgs(args []string) (name string, withHome, permanent bool, err error) {
	rest, permanent := splitPermanent(args)
	if len(rest) < 1 || len(rest) > 2 || len(rest) == 2 && rest[1] != optionWithHome {
		return "", false, false, Argf("user.delete needs a user name and optionally %s and %s", optionWithHome, OptionPermanent)
	}
	if err := checkName("user", rest[0]); err != nil {
		return "", false, false, err
	}
	return rest[0], len(rest) == 2, permanent, nil
}

// permanentState is the journal state of a change made with permanent: nothing a restore could use.
func permanentState(name string, uid int) (json.RawMessage, error) {
	return json.Marshal(map[string]any{"name": name, "uid": uid})
}

// planDeletePermanent deletes a user and keeps its home without recording the account.
func (u userActions) planDeletePermanent(name string) Plan {
	return Plan{
		Sentence:      "Delete the user " + name + "; its home and files stay.",
		Commands:      []Command{{Argv: []string{"userdel", name}}},
		NotReversible: "deleted with permanent: the account is not recorded for a restore",
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			usr, err := u.deletable(ctx, name, true)
			if err != nil {
				return nil, err
			}
			return permanentState(name, usr.UID)
		},
		Check: u.goneCheck(name),
	}
}

// captureLock reads the account and the shadow entry of a lock and refuses what the protections refuse. Without
// permanent it refuses an entry that an undo could not restore exactly.
func (u userActions) captureLock(ctx context.Context, name string, permanent bool) (json.RawMessage, error) {
	usr, err := u.target(name, anyUID)
	if err != nil {
		return nil, err
	}
	if u.isPerson(ctx, usr) {
		return nil, Refusef("you cannot lock yourself" + wayOtherAdminActs)
	}
	var st lockState
	if permanent {
		sh, err := u.shadow(name)
		if err != nil {
			return nil, err
		}
		st = lockState{Name: usr.Name, UID: usr.UID, Hash: sh.Hash, Expire: sh.Expire}
	} else if st, err = u.lockSnapshot(usr.Name, usr.UID); err != nil {
		return nil, err
	}
	if hashLocked(st.Hash) && usr.Expired != nil && *usr.Expired {
		return nil, nothingToChangef("%s is locked already", name)
	}
	if err := u.guardRevoke(ctx, usr); err != nil {
		return nil, err
	}
	if err := u.guardWayIn(ctx, usr); err != nil {
		return nil, err
	}
	if permanent {
		return permanentState(name, usr.UID)
	}
	return json.Marshal(st)
}
