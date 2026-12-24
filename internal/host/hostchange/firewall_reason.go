package hostchange

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// The reason actions keep why a port is open when the firewall has no comment per rule, as firewalld or one that qhost
// does not lead: the reason goes into hostfirewall.ReasonsFile, and the firewall is not touched. When qhost leads ufw the
// reason is the comment of the rule: firewall.open sets it, firewall.reason-set changes it for a port that is open
// (firewall_reason_ufw.go), and firewall.reason-remove refuses.
const (
	// ActionFirewallReasonSet is "firewall.reason-set <port> <tcp|udp> <reason>", which also changes a reason.
	ActionFirewallReasonSet = "firewall.reason-set"
	// ActionFirewallReasonRemove is "firewall.reason-remove <port> <tcp|udp>".
	ActionFirewallReasonRemove = "firewall.reason-remove"
)

// reasonsDir is the folder of the file: the configuration folder of the host service, which qhost does not create.
const reasonsDir = "/etc/qhost"

// RegisterFirewallReasonActions adds the reason actions, reading the host through h.
func RegisterFirewallReasonActions(r *Registry, h FirewallHost) error {
	if err := r.Register(Definition{ID: ActionFirewallReasonSet, Plan: h.planReason(true), Inverse: h.inverseReason, CutOff: cutOff(cutOffReason)}); err != nil {
		return err
	}
	return r.Register(Definition{ID: ActionFirewallReasonRemove, Plan: h.planReason(false), Inverse: h.inverseReason, CutOff: cutOff(cutOffReason)})
}

// reasonState is the journaled state: the port and the file before the change.
type reasonState struct {
	Port     int       `json:"port"`
	Protocol string    `json:"protocol"`
	Reason   string    `json:"reason,omitempty"`
	File     fileState `json:"file"`
}

func (h FirewallHost) reasonsPath() string { return h.Root + hostfirewall.ReasonsFile }

func (h FirewallHost) planReason(set bool) func([]string, []byte) (Plan, error) {
	return func(args []string, _ []byte) (Plan, error) {
		want := 2
		if set {
			want = 3
		}
		if len(args) != want {
			if set {
				return Plan{}, Argf("%s needs a port, a protocol (tcp or udp) and a reason", ActionFirewallReasonSet)
			}
			return Plan{}, Argf("%s needs a port and a protocol (tcp or udp)", ActionFirewallReasonRemove)
		}
		port, proto, err := parseFirewallPort(args[0], args[1])
		if err != nil {
			return Plan{}, err
		}
		st := &reasonState{Port: port, Protocol: proto}
		sentence := fmt.Sprintf("Remove the reason for port %d (%s) from %s. The firewall is not changed. Undo writes the file back as it was.",
			port, proto, hostfirewall.ReasonsFile)
		if set {
			if st.Reason, err = checkFirewallReason(args[2]); err != nil {
				return Plan{}, err
			}
			if h.ufwReasons() {
				return h.planReasonUFW(port, proto, st.Reason), nil
			}
			sentence = fmt.Sprintf("Save the reason %q for port %d (%s) in %s, because the firewall of this host has no comment per rule. "+
				"The firewall itself is not changed. Undo writes the file back as it was.", st.Reason, port, proto, hostfirewall.ReasonsFile)
		}
		c := &reasonChange{h: h, set: set, st: st}
		return Plan{
			Sentence:     sentence,
			Commands:     c.commands(hostfirewall.ReasonsFileContent(nil)),
			PartialSteps: true,
			Capture:      c.capture,
			Resolve:      func(context.Context) ([]Command, error) { return c.commands(c.want), nil },
			Seal: func(context.Context) (json.RawMessage, error) {
				after, err := resultOf(h.reasonsPath())
				if err != nil {
					return nil, err
				}
				st.File.After = &after
				return json.Marshal(st)
			},
			Check: c.check,
		}, nil
	}
}

type reasonChange struct {
	h    FirewallHost
	set  bool
	st   *reasonState
	want []byte
}

func (c *reasonChange) commands(content []byte) []Command {
	in, _ := json.Marshal(writeInput{Content: content})
	return []Command{{Argv: []string{stepFileWrite, c.h.reasonsPath()}, Builtin: true, Secret: in, SecretLabel: contentLabel}}
}

func (c *reasonChange) capture(ctx context.Context) (json.RawMessage, error) {
	if hostfirewall.UFWEnabled(ctx, c.h.Env) && !hostfirewall.PleskLeads(c.h.Env.FS) {
		return nil, Refusef("qhost leads ufw on this host, and there the reason of a port is the comment of its ufw rule: "+
			"%s and %s set it, and every open port keeps one", ActionFirewallOpen, ActionFirewallReasonSet)
	}
	if _, err := os.Stat(c.h.Root + reasonsDir); err != nil {
		return nil, Refusef("%s does not exist; qhost does not create it", reasonsDir)
	}
	// A file of another format or a damaged one is never overwritten.
	list, _, err := hostfirewall.ReadReasons(c.h.Env.FS)
	if err != nil {
		return nil, Refusef("%v; qhost leaves it as it is", err)
	}
	at := slices.IndexFunc(list, func(r hostfirewall.PortReason) bool { return r.Port == c.st.Port && r.Protocol == c.st.Protocol })
	switch {
	case !c.set && at < 0:
		return nil, Refusef("nothing to remove: there is no reason for port %d (%s)", c.st.Port, c.st.Protocol)
	case at >= 0:
		list = slices.Delete(list, at, at+1)
	}
	if c.set {
		list = append(list, hostfirewall.PortReason{Port: c.st.Port, Protocol: c.st.Protocol, Reason: c.st.Reason})
	}
	c.want = hostfirewall.ReasonsFileContent(list)
	if c.st.File, err = captureFile(c.h.reasonsPath()); err != nil {
		return nil, err
	}
	c.st.File.writes(ctx, c.want)
	return json.Marshal(c.st)
}

func (c *reasonChange) check(context.Context) error {
	if c.want == nil {
		return nil
	}
	if got, err := os.ReadFile(c.h.reasonsPath()); err != nil || string(got) != string(c.want) {
		return fmt.Errorf("%s does not hold the reasons after the change", hostfirewall.ReasonsFile)
	}
	return nil
}

func cutOffReason(_ context.Context, st *reasonState) error { return st.File.settleOnly(nil) }

// inverseReason writes the recorded file back, or removes it when the change created it, only while it is unchanged since.
func (h FirewallHost) inverseReason(prev json.RawMessage) (Plan, error) {
	if plan, ok, err := h.inverseReasonUFW(prev); ok {
		return plan, err
	}
	var st reasonState
	if err := decodeState(prev, &st); err != nil {
		return Plan{}, err
	}
	if _, _, err := parseFirewallPort(strconv.Itoa(st.Port), st.Protocol); err != nil {
		return Plan{}, fmt.Errorf("the recorded port cannot be restored: %w", err)
	}
	if err := checkFileState(st.File); err != nil || st.File.Path != h.reasonsPath() {
		return Plan{}, fmt.Errorf("the recorded state of %s is not usable", hostfirewall.ReasonsFile)
	}
	restore, err := json.Marshal(st.File)
	if err != nil {
		return Plan{}, err
	}
	return Plan{
		Sentence: fmt.Sprintf("Take the change back: write %s as it was before, for port %d (%s), if nobody changed it since.", hostfirewall.ReasonsFile, st.Port, st.Protocol),
		Commands: []Command{{Argv: []string{stepFileRestore, st.File.Path}, Builtin: true, Secret: restore, SecretLabel: previousContentLabel}},
	}, nil
}
