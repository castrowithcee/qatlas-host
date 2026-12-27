package profilehost

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/firstsetup"
	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// SSH is how the building block ssh reads the host: as the actions of SSH do, for the user with the UID that Actor names,
// 0 when it is not known who runs qhost.
type SSH struct {
	Host  func() hostchange.SSHHost
	Actor func() int
}

// sshReading is what was read of SSH before a wanted entry is compared with it.
type sshReading struct {
	h     hostchange.SSHHost
	actor int
	// admin says that an administrator could log in with a key and use sudo once passwords are off.
	admin    bool
	hardened bool
	ports    []int
	// trial is the port that waits for its confirmation, 0 when none does.
	trial int
	// takenBackAt is when the move is taken back that does not stand, so that no login can confirm it; zero for any other.
	takenBackAt time.Time
}

// readSSH reads the SSH server, which needs root.
func readSSH(ctx context.Context, s SSH) (profile.SSHPlanner, error) {
	if s.Host == nil || s.Actor == nil {
		return nil, errors.New("no access to the SSH server")
	}
	r := sshReading{h: s.Host(), actor: s.Actor()}
	eff, err := r.h.Effective(ctx)
	if err != nil {
		return nil, err
	}
	r.hardened, r.ports = eff.Hardened(), slices.Compact(slices.Sorted(slices.Values(eff.Ports)))
	users, err := usersAsRoot(r.h.Accounts)
	if err != nil {
		return nil, err
	}
	r.admin = slices.ContainsFunc(users, hostadmin.User.CompleteAdmin)
	if len(r.ports) > 1 {
		entries, err := r.h.Changes()
		if err != nil {
			return nil, fmt.Errorf("the journal of the changes cannot be read: %w", err)
		}
		if e, ok := hostchange.PortTrial(entries); ok && len(e.Args) == 1 {
			r.trial, _ = strconv.Atoi(e.Args[0])
			if e.OpenHalfMade() {
				r.takenBackAt = e.RevertAt
			}
		}
	}
	// A comparison asks more than once for the same entry, and each answer runs programs of the host.
	var last profile.SSHWant
	var need *profile.SSHNeed
	return func(want profile.SSHWant) (profile.SSHNeed, error) {
		if need == nil || want != last {
			n := r.need(ctx, want)
			last, need = want, &n
		}
		return *need, nil
	}, nil
}

func (r sshReading) need(ctx context.Context, want profile.SSHWant) profile.SSHNeed {
	var n profile.SSHNeed
	ready := r.harden(ctx, want, &n)
	target, reason, differs := r.target(want)
	if differs {
		n.Differences = append(n.Differences, r.portDiffers(target))
	}
	switch {
	case !r.takenBackAt.IsZero() && len(n.Differences) > 0:
		n.Differences = append(n.Differences, profile.SSHPortUnfinished+r.takenBackAt.UTC().Format(time.RFC3339))
	case r.trial != 0 && len(n.Differences) > 0:
		n.Differences = append(n.Differences, profile.SSHPortWaits+strconv.Itoa(r.trial))
	case reason != "":
		n.Differences = append(n.Differences, profile.SSHPortByHand+reason)
	case differs && ready:
		r.port(ctx, target, &n)
	}
	return n
}

// harden plans the hardening. ready says that the port may follow: SSH is hardened, will be, or need not be.
func (r sshReading) harden(ctx context.Context, want profile.SSHWant, n *profile.SSHNeed) (ready bool) {
	differ := func(text string) { n.Differences = append(n.Differences, text) }
	switch {
	case want.Loose && r.hardened:
		differ(profile.SSHStaysHardened)
		return true
	case !want.Harden || r.hardened:
		return true
	case r.trial != 0:
		// The port that waits comes back by itself; nothing else changes SSH until then.
		differ(profile.SSHNotHardened)
		return false
	case !r.admin:
		differ(profile.SSHNeedsAdmin)
		return false
	}
	if err := r.h.HardenRefusal(ctx, r.actor); err != nil {
		differ(profile.SSHHardenByHand + err.Error())
		return false
	}
	differ(profile.SSHNotHardened)
	n.Steps = append(n.Steps, profile.Step{Action: hostchange.ActionSSHHarden})
	return true
}

// target is the port the entry wants and whether SSH listens elsewhere; reason says why a random port has no number.
func (r sshReading) target(want profile.SSHWant) (port int, reason string, differs bool) {
	switch {
	case want.Port != 0:
		return want.Port, "", !slices.Equal(r.ports, []int{want.Port})
	case !want.Random || !slices.Contains(r.ports, firstsetup.DefaultSSHPort):
		return 0, "", false
	case len(r.ports) == 2:
		// A move that is confirmed: the other port is the new one.
		return r.ports[0] + r.ports[1] - firstsetup.DefaultSSHPort, "", true
	}
	port, err := r.h.StablePort()
	if err != nil {
		reason = err.Error()
	}
	return port, reason, true
}

func (r sshReading) portDiffers(target int) string {
	text := make([]string, len(r.ports))
	for i, p := range r.ports {
		text[i] = strconv.Itoa(p)
	}
	to := profile.PortRandom
	if target != 0 {
		to = strconv.Itoa(target)
	}
	return profile.SSHPortDiffers + strings.Join(text, ", ") + " -> " + to
}

// port plans the move of SSH: opening the port in the firewall where qhost leads one that keeps it shut, and ssh.port, or
// ssh.port-finish once the move is confirmed.
func (r sshReading) port(ctx context.Context, target int, n *profile.SSHNeed) {
	byHand := func(text string) { n.Differences = append(n.Differences, profile.SSHPortByHand+text) }
	step := profile.Step{Action: hostchange.ActionSSHPort, Args: []string{strconv.Itoa(target)}}
	finish := slices.Contains(r.ports, target)
	if finish {
		step.Action = hostchange.ActionSSHPortFinish
	}
	switch err := r.h.PortRefusal(ctx, target, finish); {
	case err == nil:
		n.Steps = append(n.Steps, step)
	case !hostchange.PortClosed(err):
		byHand(err.Error())
	case !r.h.OpenToAll(ctx, r.ports[0]):
		byHand("the firewall does not let everyone in on the port of SSH, and qhost does not open the new port wider; open it in the firewall yourself")
	default:
		n.Steps = append(n.Steps, profile.Step{Action: hostchange.ActionFirewallOpen,
			Args: []string{strconv.Itoa(target), "tcp", hostchange.SSHPortReason}}, step)
	}
}
