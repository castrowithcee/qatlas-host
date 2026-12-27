package profile

import (
	"context"
	"errors"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The differences of the block ssh, which the interface translates. Those that end in a colon and a space are followed by
// a value: ports, or the reason why an action refuses the host.
const (
	SSHNotHardened = "SSH is not hardened"
	// SSHNeedsAdmin has no step: hardening without a complete administrator could lock everyone out.
	SSHNeedsAdmin = "SSH is not hardened: an administrator with a password and an SSH key comes first, then apply the profile in a login of that administrator"
	// SSHStaysHardened is shown only: matching never makes SSH less secure.
	SSHStaysHardened = "SSH is hardened and stays so, although the profile says harden: false"
	SSHPortDiffers   = "the port of SSH differs: "
	SSHPortWaits     = "waiting for a new login that confirms the SSH port: "
	// SSHPortUnfinished is followed by when a move that nobody can confirm is taken back, in RFC 3339.
	SSHPortUnfinished = "the change of the SSH port did not finish and is taken back at: "
	// SSHHardenByHand and SSHPortByHand mark a difference without a step now, with the reason.
	SSHHardenByHand = "SSH cannot be hardened now: "
	SSHPortByHand   = "the SSH port cannot be changed now: "
)

// SSHWant is the entry ssh of a profile. Loose says it holds harden: false, Port is 0 where it names no number.
type SSHWant struct {
	Harden, Loose bool
	Port          int
	Random        bool
}

// SSHNeed is where the host differs from the entry, and the steps that bring it there: hardening, then the port.
type SSHNeed struct {
	Differences []string
	Steps       []Step
}

// SSHPlanner compares a wanted entry with the host. It fails where the host cannot be read.
type SSHPlanner func(SSHWant) (SSHNeed, error)

// ReadsAsRoot: sshd -T and the keys of the administrators are readable by root only.
func (sshBlock) ReadsAsRoot() {}

// Read returns the SSHPlanner of the host.
func (sshBlock) Read(ctx context.Context, e Env) (any, error) {
	if e.SSH == nil {
		return nil, errors.New("no access to the SSH server")
	}
	return e.SSH(ctx)
}

func sshNeed(want *yaml.Node, have any) (SSHNeed, error) {
	plan, ok := have.(SSHPlanner)
	if !ok {
		return SSHNeed{}, errors.New("no access to the SSH server")
	}
	w, err := wantedSSH(want)
	if err != nil {
		return SSHNeed{}, err
	}
	return plan(w)
}

func wantedSSH(want *yaml.Node) (SSHWant, error) {
	m, probs := fields(want, "harden", "port")
	if m == nil || len(append(probs, (sshBlock{}).Validate(want, Options{})...)) > 0 {
		return SSHWant{}, errors.New("the entry ssh of the profile does not fit the format")
	}
	var w SSHWant
	if h, ok := m["harden"]; ok {
		_ = h.Decode(&w.Harden) // validated as a boolean above
		w.Loose = !w.Harden
	}
	if p, ok := m["port"]; ok {
		w.Random = p.Value == PortRandom
		w.Port, _ = intOf(p)
	}
	return w, nil
}

// readable reports a host whose SSH cannot be compared, so that it is neither a match nor a difference.
func (sshBlock) readable(want *yaml.Node, have any) error {
	_, err := sshNeed(want, have)
	return err
}

// Compare names where SSH differs from the entry.
func (sshBlock) Compare(want *yaml.Node, have any) []string {
	n, err := sshNeed(want, have)
	if err != nil {
		return []string{err.Error()}
	}
	out := make([]string, len(n.Differences))
	for i, d := range n.Differences {
		// "; " separates the differences.
		out[i] = strings.ReplaceAll(d, "; ", ", ")
	}
	return out
}

// Plan hardens SSH and moves its port. No step loosens SSH.
func (sshBlock) Plan(_ context.Context, _ Env, want *yaml.Node, have any) ([]Step, error) {
	n, err := sshNeed(want, have)
	if err != nil {
		return nil, err
	}
	return n.Steps, nil
}
