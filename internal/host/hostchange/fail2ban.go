package hostchange

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// The fail2ban action lifts the ban of one address in one jail, as root, because the socket of fail2ban is open
// to root only. Both arguments are checked and normalised before anything runs, and neither can start with a dash.
const ActionFail2banUnban = "fail2ban.unban"

// jailName is narrow on purpose: the name becomes an argument of fail2ban-client.
var jailName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

// ValidFail2banJail reports whether name is a jail name that may become an argument of fail2ban-client.
func ValidFail2banJail(name string) bool { return jailName.MatchString(name) }

var fail2banPaths = []string{"/usr/bin/fail2ban-client", "/bin/fail2ban-client"}

// fail2banRead runs fail2ban-client with fixed arguments and returns its standard output; found is false when
// the program is not installed. Tests replace it.
var fail2banRead = func(ctx context.Context, args ...string) (out string, found bool, err error) {
	for _, p := range fail2banPaths {
		if info, statErr := os.Stat(p); statErr == nil && info.Mode().IsRegular() {
			cmd := exec.CommandContext(ctx, p, args...)
			cmd.Env = []string{"LC_ALL=C"}
			var buf bytes.Buffer
			cmd.Stdout = &buf
			err = cmd.Run()
			return buf.String(), true, err
		}
	}
	return "", false, nil
}

type fail2banState struct {
	Jail    string `json:"jail"`
	Address string `json:"address"`
	// Seconds is the time a ban in the jail of qhost had left, whose ban time is the longest block; 0 for every other jail.
	Seconds int64 `json:"seconds,omitempty"`
}

func registerFail2banActions(r *Registry) error {
	return r.Register(Definition{ID: ActionFail2banUnban,
		Plan:    func(args []string, _ []byte) (Plan, error) { return planUnban(args) },
		Inverse: unbanInverse,
		CutOff: cutOff(func(ctx context.Context, st *fail2banState) error {
			if still, err := banned(ctx, st.Jail, st.Address); err == nil && still {
				return errNothingStands
			}
			return nil
		})})
}

func unbanArgs(args []string) (fail2banState, error) {
	if len(args) != 2 {
		return fail2banState{}, Argf("%s needs a jail and an address", ActionFail2banUnban)
	}
	if !jailName.MatchString(args[0]) {
		return fail2banState{}, Argf("%q is not a jail name: use letters, digits, dot, dash or underscore, not starting with a dash", args[0])
	}
	addr, err := netip.ParseAddr(args[1])
	if err != nil || addr.Zone() != "" {
		return fail2banState{}, Argf("%q is not an IP address", args[1])
	}
	return fail2banState{Jail: args[0], Address: addr.String()}, nil
}

// banned reads the addresses the jail blocks, each the first field of a line.
func banned(ctx context.Context, jail, address string) (bool, error) {
	out, found, err := fail2banRead(ctx, "get", jail, "banip", "--with-time")
	switch {
	case !found:
		return false, Refusef("fail2ban is not installed on this host")
	case err != nil:
		return false, Refusef("fail2ban does not answer for the jail %s: the jail does not exist or fail2ban is not running", jail)
	}
	for _, line := range strings.Split(out, "\n") {
		if f := strings.Fields(line); len(f) > 0 {
			if a, err := netip.ParseAddr(f[0]); err == nil && a.String() == address {
				return true, nil
			}
		}
	}
	return false, nil
}

func planUnban(args []string) (Plan, error) {
	st, err := unbanArgs(args)
	if err != nil {
		return Plan{}, err
	}
	return Plan{
		Sentence: fmt.Sprintf("Lift the ban of %s in the jail %s of fail2ban. The address may log in again; if it fails again, fail2ban blocks it again.", st.Address, st.Jail),
		Commands: []Command{{Argv: []string{"fail2ban-client", "set", st.Jail, "unbanip", st.Address}}},
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			ok, err := banned(ctx, st.Jail, st.Address)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, Refusef("nothing to change: %s is not banned in the jail %s", st.Address, st.Jail)
			}
			st.Seconds = int64(jailBanLeft(ctx, st.Jail, st.Address) / time.Second)
			return json.Marshal(st)
		},
		Check: func(ctx context.Context) error {
			ok, err := banned(ctx, st.Jail, st.Address)
			if err != nil {
				return err
			}
			if ok {
				return fmt.Errorf("%s is still banned in the jail %s after the change", st.Address, st.Jail)
			}
			return nil
		},
	}, nil
}

// unbanInverse bans the address again. The ban starts anew with the full ban time of the jail, except in the jail of qhost,
// where every ban has its own time and gets back what was left of it.
func unbanInverse(prev json.RawMessage) (Plan, error) {
	var st fail2banState
	if err := decodeState(prev, &st); err != nil {
		return Plan{}, err
	}
	if _, err := unbanArgs([]string{st.Jail, st.Address}); err != nil {
		return Plan{}, fmt.Errorf("the recorded ban cannot be restored: %w", err)
	}
	if st.Jail == BlockJail && st.Seconds > 0 && st.Seconds <= int64(MaxBlockTime/time.Second) {
		left := time.Duration(st.Seconds) * time.Second
		return Plan{
			Sentence: fmt.Sprintf("Take the change back: block %s again in the jail %s of fail2ban, for the %s its block had left when it was lifted.", st.Address, st.Jail, left),
			Commands: banFor(st.Address, left),
		}, nil
	}
	return Plan{
		Sentence: fmt.Sprintf("Take the change back: ban %s again in the jail %s of fail2ban, for the full ban time of the jail.", st.Address, st.Jail),
		Commands: []Command{{Argv: []string{"fail2ban-client", "set", st.Jail, "banip", st.Address}}},
	}, nil
}
