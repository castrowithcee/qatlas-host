package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// ActionAddressBlock blocks one address for a time through the blocking tool that runs on the host. qhost never blocks by
// itself: the tool holds the block, lists it, lifts it when its time is up and knows it again after a restart.
//
// CrowdSec leads where it runs with a firewall bouncer: it takes the time of each block and needs nothing set up. Otherwise
// fail2ban blocks it in a jail of qhost.
const ActionAddressBlock = "address.block"

const (
	// DefaultBlockTime is the time of a block without one.
	DefaultBlockTime = 24 * time.Hour
	// MaxBlockTime is the longest block, as in the recipes of the blocking tools.
	MaxBlockTime = recipe.MaxBanTime
	minBlockTime = time.Minute

	toolCrowdSec = "crowdsec"
	toolFail2ban = "fail2ban"
	// blockSlack is how far two reads of the end of one block may lie apart.
	blockSlack = 5 * time.Second
)

// AddressHost is what the block reads from the host. Tests replace it.
type AddressHost struct {
	Login LoginHost
	// Env runs nft to read and tells the time.
	Env pkgmgr.Env
	// Root is put in front of every path of a file; empty is the real root.
	Root string
	// Own lists the addresses of this host.
	Own func() ([]netip.Addr, error)
	// Settle bounds the wait for the block to stand.
	Settle time.Duration
}

// DefaultAddressHost is the real host.
func DefaultAddressHost() AddressHost {
	return AddressHost{Login: DefaultLoginHost(), Env: pkgmgr.SystemEnv(), Own: hostAddresses, Settle: 15 * time.Second}
}

func hostAddresses() ([]netip.Addr, error) {
	nets, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	var out []netip.Addr
	for _, n := range nets {
		if p, err := netip.ParsePrefix(n.String()); err == nil {
			out = append(out, p.Addr().WithZone("").Unmap())
		}
	}
	return out, nil
}

// RegisterAddressActions adds the block of an address, reading the host through h.
func RegisterAddressActions(r *Registry, h AddressHost) error {
	return r.Register(Definition{ID: ActionAddressBlock, Plan: func(args []string, _ []byte) (Plan, error) { return h.planBlock(args) },
		Inverse: h.inverseBlock, CutOff: cutOff(h.cutOffBlock)})
}

// blockState is the journaled state of a block.
type blockState struct {
	Tool    string `json:"tool"`
	Address string `json:"address"`
	Seconds int64  `json:"seconds"`
	// Decision is the ID of the decision that CrowdSec made, 0 until it is known, and Decisions are those that were there.
	Decision  int64   `json:"decision,omitempty"`
	Decisions []int64 `json:"decisions,omitempty"`
	// Files are the files of the jail that the change writes.
	Files []fileState `json:"files,omitempty"`
	// Until is the end of the block in the jail in Unix seconds, 0 until it is known, and Before the end of an earlier,
	// shorter one that it takes the place of.
	Until  int64 `json:"until,omitempty"`
	Before int64 `json:"before,omitempty"`
}

func blockArgs(args []string) (netip.Addr, time.Duration, error) {
	if len(args) < 1 || len(args) > 2 {
		return netip.Addr{}, 0, Argf("%s needs one IP address and optionally how long it is blocked, such as 24h", ActionAddressBlock)
	}
	addr, err := blockAddress(args[0])
	if err != nil || len(args) == 1 {
		return addr, DefaultBlockTime, err
	}
	long, err := recipe.ParseDuration(args[1])
	if err != nil || long < minBlockTime || long > MaxBlockTime {
		return netip.Addr{}, 0, Argf("%q is not how long an address can be blocked: a number with the unit s, m, h, d or w, from 1m to %dd", args[1], int(MaxBlockTime/(24*time.Hour)))
	}
	return addr, long, nil
}

// blockAddress takes the address of a single other host. An IPv4 address in the form of IPv6 is blocked as IPv4.
func blockAddress(arg string) (netip.Addr, error) {
	addr, err := netip.ParseAddr(arg)
	if err != nil || addr.Zone() != "" {
		if _, perr := netip.ParsePrefix(arg); perr == nil {
			return netip.Addr{}, Argf("%q is a range: qhost blocks a single address only, because a range also hits people who did nothing", arg)
		}
		return netip.Addr{}, Argf("%q is not an IP address", arg)
	}
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.Is4() && (addr.As4()[0] == 0 || addr.As4()[0] >= 240) {
		return netip.Addr{}, Argf("%s is no address of a single other host, so it is not blocked", addr)
	}
	return addr, nil
}

// blockWords is the time of a block in words.
func blockWords(d time.Duration) string {
	for _, u := range []struct {
		one  time.Duration
		name string
	}{{24 * time.Hour, "day"}, {time.Hour, "hour"}, {time.Minute, "minute"}, {time.Second, "second"}} {
		if d%u.one == 0 && (u.one != 24*time.Hour || d > u.one) {
			n := int64(d / u.one)
			if n == 1 {
				return "1 " + u.name
			}
			return fmt.Sprintf("%d %ss", n, u.name)
		}
	}
	return d.String()
}

func (h AddressHost) planBlock(args []string) (Plan, error) {
	addr, long, err := blockArgs(args)
	if err != nil {
		return Plan{}, err
	}
	files, redact, err := h.jailFiles()
	if err != nil {
		return Plan{}, err
	}
	var state blockState
	preview := append([]Command{crowdsecBlock(addr, long)}, jailCommands(addr, long, files, true)...)
	var chosen []Command
	return Plan{
		Sentence: fmt.Sprintf("Block the address %s for %s: this host drops everything that comes from it, also for containers. CrowdSec holds the "+
			"block where it runs with a firewall bouncer (the first command), because it takes the time of a single block. Otherwise fail2ban holds it "+
			"(the other commands) in a jail of its own, %s, which qhost adds in two files when it is missing; other jails and files stay as they are. "+
			"The block ends by itself and can be lifted before in the list of blocked addresses.", addr, blockWords(long), BlockJail),
		Commands:     preview,
		Resolve:      func(context.Context) ([]Command, error) { return chosen, nil },
		PartialSteps: true,
		Redact:       redact,
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			if err := h.refuseBlock(ctx, addr); err != nil {
				return nil, err
			}
			state = blockState{Address: addr.String(), Seconds: int64(long / time.Second)}
			if chosen, err = h.captureTool(ctx, addr, long, &state); err != nil {
				return nil, err
			}
			return json.Marshal(state)
		},
		Seal: func(ctx context.Context) (json.RawMessage, error) {
			if err := h.sealBlock(ctx, &state); err != nil {
				return nil, err
			}
			return json.Marshal(state)
		},
		Check: func(ctx context.Context) error {
			if state.Tool == toolCrowdSec {
				return checkCrowdSecBlock(ctx, state)
			}
			return h.checkJailBlock(ctx, state)
		},
	}, nil
}

// refuseBlock refuses an address of this host and the one the caller came from.
func (h AddressHost) refuseBlock(ctx context.Context, addr netip.Addr) error {
	own, err := h.Own()
	if err != nil {
		return Refusef("the addresses of this host cannot be read, so nothing is blocked: %v", err)
	}
	if slices.Contains(own, addr) {
		return Refusef("%s is an address of this host itself, so it is not blocked", addr)
	}
	return h.Login.refuseOwnAddress(ctx, addr)
}

// captureTool chooses the tool, records what it holds for the address and returns the commands.
func (h AddressHost) captureTool(ctx context.Context, addr netip.Addr, long time.Duration, state *blockState) ([]Command, error) {
	noCrowdSec := h.crowdSecBlocks(ctx)
	if noCrowdSec == nil {
		state.Tool = toolCrowdSec
		return h.captureCrowdSec(ctx, addr, long, state)
	}
	noFail2ban := h.fail2banBlocks(ctx)
	if noFail2ban == nil {
		state.Tool = toolFail2ban
		return h.captureJail(ctx, addr, long, state)
	}
	return nil, Refusef("no blocking tool runs on this host that can block the address: %v, and %v. qhost blocks only through one of them. "+
		"Install the recipe fail2ban with 'sudo qhost software install fail2ban' (Software in the terminal interface), then block the address again", noCrowdSec, noFail2ban)
}

// alreadyBlocked refuses a block that ends no later than the one that stands, or hardly later.
func alreadyBlocked(tool string, addr netip.Addr, left time.Duration) error {
	return Refusef("nothing to change: %s already blocks %s for another %s, and qhost does not shorten a block", tool, addr, left.Round(time.Second))
}

func (h AddressHost) sealBlock(ctx context.Context, state *blockState) error {
	if state.Tool == toolCrowdSec {
		list, err := crowdsecBans(ctx, state.Address)
		if err == nil {
			state.Decision = madeDecision(*state, list)
		}
		return err
	}
	for i := range state.Files {
		after, err := resultOf(state.Files[i].Path)
		if err != nil {
			return err
		}
		state.Files[i].After = &after
	}
	return h.sealJail(ctx, state)
}

func (h AddressHost) cutOffBlock(ctx context.Context, st *blockState) error {
	for i := range st.Files {
		if err := st.Files[i].settle(nil); err != nil {
			return err
		}
	}
	if st.Tool != toolFail2ban || st.Until == 0 {
		return nil
	}
	// A take-back that stopped may have lifted the block and not yet set the earlier one again.
	jail, err := readBlockJail(ctx)
	if err != nil {
		return err
	}
	if b, ok := jail.bans[st.Address]; !ok || !sameEnd(b.until, st.Until) {
		st.Until = 0
	}
	return nil
}

// inverseBlock lifts the block that the change made and no other one.
func (h AddressHost) inverseBlock(prev json.RawMessage) (Plan, error) {
	var st blockState
	if err := decodeState(prev, &st); err != nil {
		return Plan{}, err
	}
	addr, err := netip.ParseAddr(st.Address)
	if err != nil || addr.String() != st.Address || addr.Zone() != "" || st.Seconds <= 0 || st.Seconds > int64(MaxBlockTime/time.Second) {
		return Plan{}, errors.New("the recorded block is not usable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), cscliTimeout)
	defer cancel()
	switch st.Tool {
	case toolCrowdSec:
		return inverseCrowdSecBlock(ctx, st)
	case toolFail2ban:
		return h.inverseJailBlock(ctx, st)
	}
	return Plan{}, errors.New("the recorded block names no tool that qhost knows")
}

func sameEnd(a, b int64) bool {
	d := time.Duration(a-b) * time.Second
	return d.Abs() <= blockSlack
}
