package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os/exec"
	"strings"
	"time"
)

// The CrowdSec action lifts the bans of one address, as root, through cscli, which reads the credentials of the
// machine of CrowdSec that only root may read. The address is checked and normalised before anything runs, so it
// never starts with a dash. A range is refused: cscli matches a range by containment, never exactly, so lifting
// one would lift more or less than the row of the list shows.
const ActionCrowdSecUnban = "crowdsec.unban"

const (
	// crowdsecUndoReason is the reason of the decision the undo makes again; cscli shows it as the scenario.
	crowdsecUndoReason = "qhost undo of an unban"
	// crowdsecUndoFallback is the ban of the undo when cscli printed no time left that can be read: the default
	// duration of 'cscli decisions add'.
	crowdsecUndoFallback = 4 * time.Hour
	// crowdsecUndoMax bounds the ban of the undo, which comes from a journal state.
	crowdsecUndoMax = 365 * 24 * time.Hour
)

type crowdsecUnbanState struct {
	Address string `json:"address"`
	// Seconds is the time the longest lifted ban had left; the undo bans the address for as long again.
	Seconds int64 `json:"seconds"`
}

func registerCrowdSecActions(r *Registry) error {
	return r.Register(Definition{ID: ActionCrowdSecUnban,
		Plan:    func(args []string, _ []byte) (Plan, error) { return planCrowdSecUnban(args) },
		Inverse: crowdsecUnbanInverse,
		CutOff: cutOff(func(ctx context.Context, st *crowdsecUnbanState) error {
			if _, still, err := crowdsecBanLeft(ctx, st.Address); err == nil && still {
				return errNothingStands
			}
			return nil
		})})
}

func crowdsecUnbanAddress(args []string) (string, error) {
	if len(args) != 1 {
		return "", Argf("%s needs one IP address", ActionCrowdSecUnban)
	}
	addr, err := netip.ParseAddr(args[0])
	if err != nil || addr.Zone() != "" {
		if _, perr := netip.ParsePrefix(args[0]); perr == nil {
			return "", Argf("%q is a range: qhost lifts the ban of a single address only; lift a range with 'sudo cscli decisions delete --range'", args[0])
		}
		return "", Argf("%q is not an IP address", args[0])
	}
	return addr.String(), nil
}

// crowdsecDecision is the part of a decision in the output of 'cscli decisions list -o json' that is read.
type crowdsecDecision struct {
	ID       int64  `json:"id"`
	Duration string `json:"duration"`
	Scenario string `json:"scenario"`
	Scope    string `json:"scope"`
	Type     string `json:"type"`
	Value    string `json:"value"`
}

// crowdsecBan is a ban decision in force with the time it has left.
type crowdsecBan struct {
	crowdsecDecision
	left time.Duration
}

// crowdsecBanLeft returns the time the longest ban of exactly address has left; found is false when there is none.
func crowdsecBanLeft(ctx context.Context, address string) (left time.Duration, found bool, err error) {
	list, err := crowdsecBans(ctx, address)
	for _, b := range list {
		found, left = true, max(left, b.left)
	}
	return left, found, err
}

// crowdsecBans reads the ban decisions for exactly address. A decision whose time left cannot be read counts with
// crowdsecUndoFallback.
func crowdsecBans(ctx context.Context, address string) ([]crowdsecBan, error) {
	argv := []string{"cscli", "decisions", "list", "--ip", address, "-o", "json"}
	out, errOut, err := cscli(ctx, argv[1:]...)
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return nil, Refusef("CrowdSec is not installed on this host")
	case err != nil:
		return nil, Refusef("CrowdSec does not answer, so it is not running or not set up: %v", cscliFailure(argv, errOut, err, nil))
	}
	var alerts []struct {
		Decisions []crowdsecDecision `json:"decisions"`
	}
	if json.Unmarshal(out, &alerts) != nil {
		return nil, fmt.Errorf("the output of '%s' is not the expected JSON", strings.Join(argv, " "))
	}
	var bans []crowdsecBan
	for _, a := range alerts {
		for _, d := range a.Decisions {
			if !strings.EqualFold(d.Scope, "ip") || d.Type != "ban" {
				continue
			}
			if v, err := netip.ParseAddr(d.Value); err != nil || v.String() != address {
				continue
			}
			rest, err := time.ParseDuration(d.Duration)
			switch {
			case err != nil:
				rest = crowdsecUndoFallback
			case rest <= 0:
				continue // expired
			}
			bans = append(bans, crowdsecBan{d, rest})
		}
	}
	return bans, nil
}

func planCrowdSecUnban(args []string) (Plan, error) {
	address, err := crowdsecUnbanAddress(args)
	if err != nil {
		return Plan{}, err
	}
	return Plan{
		Sentence: fmt.Sprintf("Lift the ban of %s in CrowdSec: cscli deletes every ban decision for exactly this address, also one from the "+
			"shared block list of CrowdSec. A ban of a range that holds the address stays. The address may log in again; if it attacks "+
			"again, CrowdSec blocks it again.", address),
		Commands:      []Command{{Argv: []string{"cscli", "decisions", "delete", "--ip", address, "--contained", "--type", "ban"}}},
		NoRevertAfter: "the service that takes changes back opens no connection to CrowdSec; leave --revert-after out",
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			left, found, err := crowdsecBanLeft(ctx, address)
			if err != nil {
				return nil, err
			}
			if !found {
				return nil, Refusef("nothing to change: CrowdSec does not ban %s", address)
			}
			return json.Marshal(crowdsecUnbanState{Address: address, Seconds: int64(left.Round(time.Second) / time.Second)})
		},
		Check: func(ctx context.Context) error {
			_, found, err := crowdsecBanLeft(ctx, address)
			if err != nil {
				return err
			}
			if found {
				return fmt.Errorf("CrowdSec still bans %s after the change", address)
			}
			return nil
		},
	}, nil
}

// crowdsecUnbanInverse bans the address again for the time its ban had left when it was lifted; the time between
// the unban and the undo is not taken off. The new decision comes from cscli, not from the scenario that made
// the first one, so the list shows it under cscli.
func crowdsecUnbanInverse(prev json.RawMessage) (Plan, error) {
	var st crowdsecUnbanState
	if err := decodeState(prev, &st); err != nil {
		return Plan{}, err
	}
	address, err := crowdsecUnbanAddress([]string{st.Address})
	if err != nil || address != st.Address {
		return Plan{}, fmt.Errorf("the recorded ban cannot be restored: %q is not an IP address", st.Address)
	}
	left := time.Duration(min(max(st.Seconds, 1), int64(crowdsecUndoMax/time.Second))) * time.Second
	return Plan{
		Sentence: fmt.Sprintf("Take the change back: ban %s in CrowdSec again with cscli, for the %s its ban had left when it was lifted.", address, left),
		Commands: []Command{{Argv: []string{"cscli", "decisions", "add", "--ip", address, "--duration", fmt.Sprintf("%ds", int64(left/time.Second)),
			"--type", "ban", "--reason", crowdsecUndoReason}}},
	}, nil
}
