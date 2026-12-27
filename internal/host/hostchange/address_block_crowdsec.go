package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	// blockReason is the reason of the decision, which cscli shows as the scenario.
	blockReason = "qhost block"
	// bouncerAlive is how recently a bouncer must have asked CrowdSec for its decisions; it asks every few seconds.
	bouncerAlive = 5 * time.Minute
)

func crowdsecBlock(addr netip.Addr, long time.Duration) Command {
	return Command{Argv: []string{"cscli", "decisions", "add", "--ip", addr.String(), "--duration", fmt.Sprintf("%ds", int64(long/time.Second)),
		"--type", "ban", "--reason", blockReason}}
}

// crowdSecBlocks says why CrowdSec blocks nothing on this host, nil when it does: CrowdSec only decides, a firewall bouncer
// on this host does the blocking.
func (h AddressHost) crowdSecBlocks(ctx context.Context) error {
	out, _, err := cscli(ctx, "bouncers", "list", "-o", "json")
	if errors.Is(err, exec.ErrNotFound) {
		return errors.New("CrowdSec is not installed")
	}
	if err != nil {
		return errors.New("CrowdSec does not say which bouncers it has")
	}
	var bouncers []struct {
		Name     string    `json:"name"`
		Type     string    `json:"type"`
		Revoked  bool      `json:"revoked"`
		Address  string    `json:"ip_address"`
		LastPull time.Time `json:"last_pull"`
	}
	if json.Unmarshal(out, &bouncers) != nil {
		return errors.New("CrowdSec lists its bouncers in an unknown form")
	}
	own, err := h.Own()
	if err != nil {
		return err
	}
	for _, b := range bouncers {
		addr, err := netip.ParseAddr(b.Address)
		here := b.Address == "" || err == nil && (addr.IsLoopback() || slices.Contains(own, addr.Unmap()))
		if here && !b.Revoked && strings.Contains(b.Type, "firewall-bouncer") && h.Env.Now().Sub(b.LastPull) < bouncerAlive {
			return nil
		}
	}
	return errors.New("CrowdSec has no running firewall bouncer on this host, so its decisions block nothing here")
}

func (h AddressHost) captureCrowdSec(ctx context.Context, addr netip.Addr, long time.Duration, state *blockState) ([]Command, error) {
	if has, _ := ctx.Value(deadlineKey{}).(bool); has {
		return nil, Refusef("a block in CrowdSec cannot be taken back after a deadline, because the service that takes changes back opens no " +
			"connection to CrowdSec; leave --revert-after out and give the block a shorter time instead")
	}
	list, err := crowdsecBans(ctx, addr.String())
	if err != nil {
		return nil, err
	}
	for _, b := range list {
		if b.left > long-minBlockTime {
			return nil, alreadyBlocked("CrowdSec", addr, b.left)
		}
		state.Decisions = append(state.Decisions, b.ID)
	}
	return []Command{crowdsecBlock(addr, long)}, nil
}

// madeDecision is the decision that the change made, 0 when it is not there.
func madeDecision(st blockState, list []crowdsecBan) int64 {
	for _, b := range list {
		if b.Scenario == blockReason && !slices.Contains(st.Decisions, b.ID) {
			return b.ID
		}
	}
	return 0
}

func checkCrowdSecBlock(ctx context.Context, st blockState) error {
	list, err := crowdsecBans(ctx, st.Address)
	if err != nil {
		return err
	}
	for _, b := range list {
		if b.ID == st.Decision && b.left > time.Duration(st.Seconds)*time.Second-cscliTimeout {
			return nil
		}
	}
	return fmt.Errorf("CrowdSec does not block %s for the time after the change", st.Address)
}

func inverseCrowdSecBlock(ctx context.Context, st blockState) (Plan, error) {
	list, err := crowdsecBans(ctx, st.Address)
	if err != nil {
		return Plan{}, err
	}
	made := func(list []crowdsecBan) bool {
		return slices.ContainsFunc(list, func(b crowdsecBan) bool { return b.ID == st.Decision })
	}
	if st.Decision == 0 {
		st.Decision = madeDecision(st, list)
	}
	// cscli lists only the longest ban of an address. A longer one that came later stays in force and outlives the one of
	// the change, so nothing is left to lift.
	if st.Decision == 0 || !made(list) {
		return Plan{Sentence: fmt.Sprintf("The block of %s that the change made is over or was lifted, so there is nothing to take back.", st.Address)}, nil
	}
	return Plan{
		Sentence: fmt.Sprintf("Take the change back: lift the block of %s in CrowdSec that the change made. Another ban of the address stays.", st.Address),
		Commands: []Command{{Argv: []string{"cscli", "decisions", "delete", "--id", strconv.FormatInt(st.Decision, 10)}}},
		Check: func(ctx context.Context) error {
			if now, err := crowdsecBans(ctx, st.Address); err != nil || made(now) {
				return errors.Join(err, fmt.Errorf("the block of %s is not lifted", st.Address))
			}
			return nil
		},
	}, nil
}
