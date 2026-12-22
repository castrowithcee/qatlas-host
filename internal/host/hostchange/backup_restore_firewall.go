package hostchange

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// ActionBackupRestoreFirewall opens ports that the old server let everyone in on: <target> <snapshot> <port>..., each as
// 443/tcp or 6000:6010/udp. Whatever tool the old server had, they are opened in the firewall that leads this one. All of
// them are one change, which the root helper takes back unless a new login confirms it.
const ActionBackupRestoreFirewall = "backup.restore-firewall"

const (
	// RestoreFirewallRevertAfter is the deadline of the change unless --revert-after sets another.
	RestoreFirewallRevertAfter = 10 * time.Minute
	// RestoreGroupOpening is the kind of its entries.
	RestoreGroupOpening = "open port"
	// maxRestoredOpenings bounds one run, which starts a program for each.
	maxRestoredOpenings = 200
	// restoredReason stands for a reason that the snapshot lacks or that no rule may carry.
	restoredReason = "open on the old server"
	// reasonPlaceholder stands for a reason in a preview, which does not read the snapshot.
	reasonPlaceholder = "<reason of the old server>"
)

// OldFirewall is what the files of a snapshot say about the firewall of its server. All of it is foreign input.
type OldFirewall struct {
	// UFW says that ufw was on; UFW4 and UFW6 are then its rules for IPv4 and IPv6.
	UFW        bool
	UFW4, UFW6 []hostfirewall.UFWTuple
	reasons    []hostfirewall.PortReason
}

// ReadOldFirewall reads the rules of ufw and the reasons that qhost kept out of a snapshot of a backup target. It
// decrypts the key of the target, so only root may call it, and it changes nothing.
func ReadOldFirewall(ctx context.Context, target, snapshot string) (OldFirewall, error) {
	name, t, snapshot, err := restoreSource(ActionBackupRestoreFirewall, []string{target, snapshot})
	if err != nil {
		return OldFirewall{}, err
	}
	return readOldFirewall(ctx, name, t, snapshot)
}

func readOldFirewall(ctx context.Context, name string, t backuptarget.Target, snapshot string) (OldFirewall, error) {
	var old OldFirewall
	ufw, err := snapshotFolder(ctx, name, t, snapshot, "/etc/ufw", "ufw.conf", "user.rules", "user6.rules")
	if err != nil {
		return old, err
	}
	for _, line := range strings.Split(string(ufw["ufw.conf"]), "\n") {
		if k, v, _ := strings.Cut(strings.TrimSpace(line), "="); k == "ENABLED" {
			old.UFW = strings.EqualFold(strings.Trim(v, `"' `), "yes")
		}
	}
	if old.UFW {
		old.UFW4, old.UFW6 = hostfirewall.ParseUFWTuples(ufw["user.rules"]), hostfirewall.ParseUFWTuples(ufw["user6.rules"])
	}
	kept, err := snapshotFolder(ctx, name, t, snapshot, reasonsDir, "port-reasons.json")
	if err != nil {
		return old, err
	}
	// A damaged file costs only the reasons.
	old.reasons, _ = hostfirewall.ParseReasons(kept["port-reasons.json"])
	return old, nil
}

// reason is why the old server had the port open, as a rule of the firewall kind here may carry it.
func (f OldFirewall) reason(kind string, a hostfirewall.Allow) string {
	text := ""
	for _, t := range slices.Concat(f.UFW4, f.UFW6) {
		if text == "" && t.Opens() && t.Everyone && (t.Protocol == "" || t.Protocol == a.Protocol) &&
			slices.Contains(t.Ports, hostfirewall.Allow{Low: a.Low, High: a.High}) {
			text = t.Comment
		}
	}
	if text == "" && a.Low == a.High {
		text = hostfirewall.ReasonOf(f.reasons, a.Protocol, a.Low)
	}
	text, err := checkFirewallReason(text)
	if err != nil {
		return restoredReason
	}
	if kind == fwUFW {
		text = strings.ReplaceAll(text, "'", "\u2019") // ufw refuses a comment with a single quote
	}
	return text
}

// OldOpening is a port that the old server let everyone in on. Problem says why it is no plain opening, Off why it is
// left out unless chosen.
type OldOpening struct {
	hostfirewall.Allow
	Problem, Off string
}

// CheckRestoreFirewall says what a restore does with each opening of the old server on this one. sshThere are the ports
// of the SSH server there. It reads the firewall as root and changes nothing.
func CheckRestoreFirewall(ctx context.Context, old OldFirewall, sshThere []int, openings []OldOpening) ([]RestoreCheck, error) {
	return DefaultFirewallHost().checkRestore(ctx, old, sshThere, openings)
}

func (h FirewallHost) checkRestore(ctx context.Context, old OldFirewall, sshThere []int, openings []OldOpening) ([]RestoreCheck, error) {
	kind, err := h.backend(ctx)
	if err != nil {
		return nil, turnOnFirst(err)
	}
	view, err := h.openingView(ctx, kind, "")
	if err != nil {
		return nil, err
	}
	ssh, err := h.sshPortsHere(ctx)
	if err != nil {
		return nil, err
	}
	order := slices.Clone(openings)
	slices.SortStableFunc(order, func(a, b OldOpening) int { return widestFirst(a.Allow, b.Allow) })
	found := map[hostfirewall.Allow]RestoreCheck{}
	for _, o := range order {
		v := view.judge(o.Allow, ssh)
		c := RestoreCheck{ID: o.String(), Kind: RestoreGroupOpening, Name: old.reason(kind, o.Allow), Present: v.present}
		switch {
		case v.present:
		case o.Problem != "":
			c.Problem = o.Problem
		case v.problem != "":
			c.Problem = v.problem
		case o.Off != "":
			c.Off, c.Notes = true, []string{o.Off}
		case oldSSHOnly(o.Allow, c.Name, sshThere, ssh):
			c.Off, c.Notes = true, []string{"SSH of the old server listened there, SSH of this server does not"}
		case v.clash != "":
			c.Off, c.Notes = true, []string{"overlaps with " + v.clash + " of this list, and firewalld holds only one of them: choose it when you leave that one out"}
		default:
			if kind == fwFirewalld {
				view.plan(o.Allow)
			}
			if o.Low != o.High && kind == fwFirewalld {
				c.Notes = []string{"firewalld keeps no reason for a range"}
			}
		}
		found[o.Allow] = c
	}
	out := make([]RestoreCheck, len(openings))
	for i, o := range openings {
		out[i] = found[o.Allow]
	}
	return out, nil
}

// oldSSHOnly says that the opening was there for SSH of the old server, which listens elsewhere here.
func oldSSHOnly(a hostfirewall.Allow, reason string, there, here []int) bool {
	if a.Protocol != "tcp" {
		return false
	}
	return slices.ContainsFunc(there, func(p int) bool { return a.Covers("tcp", p) && !slices.Contains(here, p) }) ||
		reason == SSHPortReason && !slices.ContainsFunc(here, func(p int) bool { return a.Covers("tcp", p) })
}

// RegisterFirewallRestoreAction adds the action, changing the firewall through h.
func RegisterFirewallRestoreAction(r *Registry, h FirewallHost) error {
	return r.Register(Definition{ID: ActionBackupRestoreFirewall, Plan: h.planRestore, Inverse: h.inverseOpenings,
		CutOff: cutOff(h.cutOffOpenings)})
}

func parseOpenings(args []string) ([]opening, error) {
	if len(args) == 0 || len(args) > maxRestoredOpenings {
		return nil, Argf("name 1 to %d ports", maxRestoredOpenings)
	}
	var out []opening
	for i, p := range args {
		if _, ok := hostfirewall.ParseAllow(p); !ok || slices.Contains(args[:i], p) {
			return nil, Argf("%q is no port to open once: use <port>/<tcp|udp> or <first>:<last>/<tcp|udp>, each once", p)
		}
		out = append(out, opening{Port: p, Reason: reasonPlaceholder})
	}
	slices.SortStableFunc(out, func(a, b opening) int { return widestFirst(a.allow(), b.allow()) })
	return out, nil
}

func (h FirewallHost) planRestore(args []string, _ []byte) (Plan, error) {
	name, t, snapshot, err := restoreSource(ActionBackupRestoreFirewall, args)
	if err != nil {
		return Plan{}, err
	}
	openings, err := parseOpenings(args[2:])
	if err != nil {
		return Plan{}, err
	}
	c := &openingsChange{h: h, open: true, todo: openings, st: &openingsState{Firewall: h.leading()}}
	p := Plan{
		Sentence: fmt.Sprintf("Open the ports %s in the firewall of this server (%s) for everyone, as they were open on the server of the snapshot %s of the "+
			"backup target %s at %s, each with the reason that server kept. Whatever listens on them can be reached from the internet afterwards. No port "+
			"is closed and every rule that is here stays. All of them are one change: unless a new login confirms it with qhost host confirm, it is taken "+
			"back at its deadline. Undo closes exactly these ports again.",
			strings.Join(args[2:], ", "), c.st.Firewall, snapshot, name, t.Repository()),
		Commands: c.preview(),
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			if err := requireListedTarget(name); err != nil {
				return nil, err
			}
			switch e, waits, err := waitingChange(ctx, ActionFirewallEnable); {
			case err != nil:
				return nil, err
			case waits && e.unfinished():
				return nil, refuseUnfinished(e)
			case waits:
				return nil, Refusef("the change %s that turned the firewall on still waits for its confirmation. Confirm it first with "+
					"'sudo qhost host confirm %s' from a new login", e.ID, e.ID)
			}
			old, err := readOldFirewall(ctx, name, t, snapshot)
			if err != nil {
				return nil, err
			}
			return c.captureOpen(ctx, func(a hostfirewall.Allow) string { return old.reason(c.st.Firewall, a) })
		},
		Resolve:      func(context.Context) ([]Command, error) { return c.commands(), nil },
		Seal:         c.seal,
		Check:        c.check,
		PartialSteps: true,
		RevertAfter:  RestoreFirewallRevertAfter,
	}
	if c.st.Firewall == fwFirewalld {
		return h.withTable(p), nil
	}
	return h.withBlock(p), nil
}
