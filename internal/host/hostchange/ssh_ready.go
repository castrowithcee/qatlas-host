package hostchange

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io/fs"
	"math/rand/v2"
	"os"
	"strconv"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

// What the comparison of a profile asks about SSH before it offers a step. The answers come from the rules of the
// actions themselves, which check them again when they run. Nothing here changes the host.

// Effective reads the settings sshd uses. A setting that sshd -T does not name makes it fail.
func (h SSHHost) Effective(ctx context.Context) (hostadmin.SSHEffective, error) {
	out, err := h.Env.Run(ctx, "sshd", "-T")
	e := hostadmin.ParseSSHEffective(out)
	if err != nil || len(e.Ports) == 0 || e.PasswordAuthentication == "" || e.KbdInteractiveAuthentication == "" ||
		e.PermitRootLogin == "" || e.PubkeyAuthentication == "" {
		return hostadmin.SSHEffective{}, errors.New("the SSH server configuration cannot be read with 'sshd -T'")
	}
	return e, nil
}

// HardenRefusal says why ssh.harden would refuse this host when the user with the UID actor runs it, nil when it would run.
func (h SSHHost) HardenRefusal(ctx context.Context, actor int) error {
	path := h.Root + SSHDropIn
	if data, err := os.ReadFile(path); err == nil && string(data) == sshDropInContent {
		return Refusef("%s of qhost is there, but another setting that sshd reads first wins", SSHDropIn)
	}
	var state sshState
	_, err := h.captureHarden(withActor(ctx, actor), path, &state)
	return err
}

// PortRefusal says why ssh.port, or ssh.port-finish with finish, would refuse the port, nil when it would run. PortClosed
// tells a refusal that firewall.open lifts.
func (h SSHHost) PortRefusal(ctx context.Context, port int, finish bool) error {
	plan, err := h.planPort(finish)([]string{strconv.Itoa(port)}, nil)
	if err != nil {
		return err
	}
	_, err = plan.Capture(ctx)
	return err
}

// closedPortError is the refusal of a port that the firewall qhost leads does not let in yet.
type closedPortError struct{ error }

func (e closedPortError) Unwrap() error { return e.error }

// PortClosed reports a refusal of ssh.port that opening the port in the firewall lifts.
func PortClosed(err error) bool {
	var closed closedPortError
	return errors.As(err, &closed)
}

// OpenToAll says that the firewall qhost leads, if any, lets everyone in on the TCP port.
func (h SSHHost) OpenToAll(ctx context.Context, port int) bool {
	return h.refuseClosedInFirewall(ctx, port) == nil
}

// StablePort suggests a port for SSH from the same range as SuggestSSHPort, always the same one on a host. A person sees
// it in one call and confirms it in a later one, so it depends on nothing that can change in between: a port that is in
// use is refused by the action, never replaced by another one.
func (h SSHHost) StablePort() (int, error) {
	if h.Env.FS == nil {
		return 0, errors.New("the machine ID of this host cannot be read")
	}
	id, err := fs.ReadFile(h.Env.FS, "etc/machine-id")
	if id = bytes.TrimSpace(id); err != nil || len(id) == 0 {
		return 0, errors.New("the machine ID of this host cannot be read, so no port can be suggested; name one in the profile")
	}
	seed := sha256.Sum256(append([]byte("qhost port of SSH\n"), id...))
	return pickSSHPort(nil, rand.New(rand.NewChaCha8(seed)).IntN)
}
