package recipe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os/exec"
	"strings"
)

// TailscaleState is how far the client is: the host has no client, the client does not run, it waits for a sign-in or
// an approval, or it is connected.
type TailscaleState string

const (
	TailscaleNotInstalled TailscaleState = "not-installed"
	// TailscaleNotRunning: the client is installed but its service does not answer.
	TailscaleNotRunning TailscaleState = "not-running"
	// TailscaleNeedsLogin: the client runs and is not signed in.
	TailscaleNeedsLogin TailscaleState = "needs-login"
	// TailscaleNeedsApproval: signed in, and the network's admin has to approve the host.
	TailscaleNeedsApproval TailscaleState = "needs-approval"
	// TailscaleStopped: signed in, but switched off with 'tailscale down'.
	TailscaleStopped  TailscaleState = "stopped"
	TailscaleStarting TailscaleState = "starting"
	// TailscaleConnected: signed in and connected; Addresses and Name are set.
	TailscaleConnected TailscaleState = "connected"
	// TailscaleUnknown: the client reports a state this version does not know.
	TailscaleUnknown TailscaleState = "unknown"
)

// TailscaleStatus is what the client says about this host.
type TailscaleStatus struct {
	State TailscaleState
	// Addresses are the addresses of this host in the Tailscale network, IPv4 first as the client lists them.
	Addresses []netip.Addr
	// Name is the name of this host in the network without the trailing dot; empty when not known.
	Name string
	// Network is the name of the network (the tailnet) the host belongs to; empty when not known.
	Network string
	Version string
}

// TailscaleRunner runs a program without root and returns its standard output, as pkgmgr.Env.Run does.
type TailscaleRunner func(ctx context.Context, name string, args ...string) ([]byte, error)

// Read asks the client. A host without the client is TailscaleNotInstalled and a client whose service does not answer
// is TailscaleNotRunning, both without an error; any other failure is an error.
func ReadTailscale(ctx context.Context, run TailscaleRunner) (TailscaleStatus, error) {
	out, err := run(ctx, "tailscale", "status", "--json")
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return TailscaleStatus{State: TailscaleNotInstalled}, nil
	case err != nil && tailscaleNotRunning(err):
		return TailscaleStatus{State: TailscaleNotRunning}, nil
	case err != nil:
		return TailscaleStatus{}, fmt.Errorf("read the state of Tailscale: %w", err)
	}
	return ParseTailscale(out)
}

func tailscaleNotRunning(err error) bool {
	t := strings.ToLower(err.Error())
	return strings.Contains(t, "tailscaled") || strings.Contains(t, "is tailscale running") || strings.Contains(t, "tailscale service")
}

type tailscaleJSON struct {
	Version        string
	BackendState   string
	TailscaleIPs   []string
	MagicDNSSuffix string
	CurrentTailnet *struct{ Name string }
	Self           *struct {
		DNSName      string
		TailscaleIPs []string
	}
}

// Parse reads the output of `tailscale status --json`. Addresses that are no IP address are left out.
func ParseTailscale(data []byte) (TailscaleStatus, error) {
	var j tailscaleJSON
	if err := json.Unmarshal(data, &j); err != nil {
		return TailscaleStatus{}, fmt.Errorf("the state of Tailscale is not readable: %w", err)
	}
	st := TailscaleStatus{State: tailscaleStates[j.BackendState], Version: j.Version}
	if st.State == "" {
		st.State = TailscaleUnknown
	}
	ips := j.TailscaleIPs
	if j.Self != nil {
		st.Name = strings.TrimSuffix(j.Self.DNSName, ".")
		if len(ips) == 0 {
			ips = j.Self.TailscaleIPs
		}
	}
	if j.CurrentTailnet != nil {
		st.Network = j.CurrentTailnet.Name
	}
	if st.State != TailscaleConnected {
		return st, nil
	}
	for _, s := range ips {
		if a, err := netip.ParseAddr(s); err == nil {
			st.Addresses = append(st.Addresses, a)
		}
	}
	return st, nil
}

var tailscaleStates = map[string]TailscaleState{
	"Running": TailscaleConnected, "NeedsLogin": TailscaleNeedsLogin, "NeedsMachineAuth": TailscaleNeedsApproval,
	"TailscaleStopped": TailscaleStopped, "TailscaleStarting": TailscaleStarting, "NoState": TailscaleStarting,
}
