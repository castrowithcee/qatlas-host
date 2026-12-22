package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// inverseOpenings closes exactly the ports that the change opened. Its Commands are also the way back from a change that
// failed: then nothing reads the host, and the recorded files come back.
func (h FirewallHost) inverseOpenings(prev json.RawMessage) (Plan, error) {
	var st openingsState
	if err := decodeState(prev, &st); err != nil {
		return Plan{}, err
	}
	if !h.recordedOpeningsUsable(st) {
		return Plan{}, errors.New("the recorded state of the firewall is not usable")
	}
	c := &openingsChange{h: h, st: &st, todo: slices.Clone(st.Openings)}
	cmds := c.portCommands()
	for _, f := range []*fileState{st.List, st.Reasons} {
		if f == nil {
			continue
		}
		back, err := restoreCommand(*f)
		if err != nil {
			return Plan{}, err
		}
		cmds = append(cmds, back)
	}
	if len(st.Rules) > 0 {
		rules, err := restoreRules(st.Rules)
		if err != nil {
			return Plan{}, err
		}
		cmds = append(cmds, rules...)
	}
	table, err := h.restoreTable(st.Table)
	if err != nil {
		return Plan{}, err
	}
	ports := make([]string, len(st.Openings))
	for i, o := range st.Openings {
		ports[i] = o.Port
	}
	return Plan{
		Sentence: fmt.Sprintf("Take the change back: close the ports it opened again (%s) and write the list of open ports and the reasons as they "+
			"were. Every other rule stays, and so does a port that SSH needs by now.", orNoPort(ports)),
		Commands: append(cmds, table...),
		Capture:  c.captureClose,
		Resolve:  func(context.Context) ([]Command, error) { return c.commands(), nil },
		Check:    c.check,
		Notice: func() string {
			if len(c.stay) == 0 {
				return ""
			}
			return "still open, because SSH listens there by now and nothing else lets it in: " + strings.Join(c.stay, ", ")
		},
	}, nil
}

// cutOffOpenings completes the state of a change that did not finish. The undo closes only what is open, so just a rule of
// ufw that somebody else made for one of the ports, which its comment tells, has to drop out.
func (h FirewallHost) cutOffOpenings(_ context.Context, st *openingsState) error {
	if tuples, err := hostfirewall.ReadUFWTuples(h.Env.FS); err == nil && st.Firewall == fwUFW {
		st.Openings = slices.DeleteFunc(st.Openings, func(o opening) bool {
			return !slices.ContainsFunc(tuples, func(t hostfirewall.UFWTuple) bool {
				return t.Everyone && t.Comment == o.Reason && t.Protocol == o.allow().Protocol &&
					len(t.Ports) == 1 && t.Ports[0].Low == o.allow().Low && t.Ports[0].High == o.allow().High
			})
		})
	}
	for _, f := range []*fileState{st.List, st.Reasons} {
		if f == nil {
			continue
		}
		if err := f.settle(nil); err != nil {
			return err
		}
	}
	return nil
}

// recordedOpeningsUsable says an undo can use the recorded state: nothing in it reaches a command unchecked.
func (h FirewallHost) recordedOpeningsUsable(st openingsState) bool {
	if !st.fitsFirewall() || h.checkRecordedRules(st.Rules) != nil {
		return false
	}
	for _, o := range st.Openings {
		if !o.usable() || (st.Firewall == fwFirewalld) != validLayers(o.Layers) {
			return false
		}
	}
	for f, path := range map[*fileState]string{st.List: h.listPath(), st.Reasons: h.reasonsPath(), st.Table: h.tablePath()} {
		if f != nil && (checkFileState(*f) != nil || f.Path != path) {
			return false
		}
	}
	return true
}

// fitsFirewall says that the state names a firewall and holds only what a change in it records.
func (st openingsState) fitsFirewall() bool {
	if st.Firewall == fwUFW {
		return st.Zone == "" && st.Reasons == nil && st.Table == nil
	}
	return st.Firewall == fwFirewalld && hostfirewall.ValidZone(st.Zone) && len(st.Rules) == 0
}

// usable says that a recorded opening names a port and keeps a reason that a file may hold.
func (o opening) usable() bool {
	if _, ok := hostfirewall.ParseAllow(o.Port); !ok {
		return false
	}
	_, err := checkFirewallReason(o.Kept)
	return o.Kept == "" || err == nil
}

// captureClose chooses what the undo closes on the host as it is now: what is still open as the change opened it, but
// never a port that only this change opens for SSH.
func (c *openingsChange) captureClose(ctx context.Context) (json.RawMessage, error) {
	h, st := c.h, c.st
	kind, err := h.backend(ctx)
	if err != nil {
		return nil, err
	}
	if kind != st.Firewall {
		return nil, Refusef("this change was made in %s, but %s leads the firewall of this host now, so qhost changes nothing", st.Firewall, kind)
	}
	view, err := h.openingView(ctx, kind, st.Zone)
	if err != nil {
		return nil, err
	}
	ssh, err := h.sshPortsForUndo(ctx)
	if err != nil {
		return nil, err
	}
	c.chooseClosed(view, ssh)
	if err := c.filesAfter(view); err != nil {
		return nil, err
	}
	// A file of reasons that nobody changed since comes back as it was, also as a missing one.
	if f := st.Reasons; c.reasons != nil && len(c.stay) == 0 && f.unchanged() {
		back, err := restoreCommand(*f)
		if err != nil {
			return nil, err
		}
		c.reasons, c.wantReasons = &back, nil
	}
	return json.Marshal(st)
}

// sshPortsForUndo are the ports an undo must not close, that of the login of the caller included.
func (h FirewallHost) sshPortsForUndo(ctx context.Context) ([]int, error) {
	ssh, err := h.sshPortsHere(ctx)
	if err != nil {
		// While the deadline is open the state before is known to let the admin in, and sshd may not answer yet when the
		// root helper takes the change back at the start of the host.
		if _, waits, werr := waitingChange(ctx, ActionBackupRestoreFirewall); werr != nil || !waits {
			return nil, err
		}
	}
	return append(slices.Clone(ssh), loginPort(ctx)...), nil
}

// chooseClosed sorts the openings that are still there into those to close and those that stay for SSH.
func (c *openingsChange) chooseClosed(view openingView, ssh []int) {
	rest := view.without(c.st.Openings)
	c.todo, c.gone = nil, nil
	for _, o := range c.st.Openings {
		layers := view.holds(o)
		switch {
		case len(layers) == 0:
			c.gone = append(c.gone, o)
			continue
		case slices.ContainsFunc(ssh, func(p int) bool { return o.allow().Covers("tcp", p) && !rest.lets(p) }):
			c.stay = append(c.stay, o.Port)
			continue
		case c.st.Firewall == fwFirewalld:
			o.Layers = layers
		}
		c.todo = append(c.todo, o)
	}
}

// unchanged says that the file is still as the change left it.
func (f *fileState) unchanged() bool {
	if f == nil || f.After == nil {
		return false
	}
	now, err := resultOf(f.Path)
	return err == nil && now.Exists && f.After.Exists && now.SHA256 == f.After.SHA256
}

// loginPort is the port the SSH login of the caller came in on, none for a run without one.
func loginPort(ctx context.Context) []int {
	r, _ := ctx.Value(runnerKey{}).(*Runner)
	if r == nil || r.LoginPort == nil {
		return nil
	}
	p, err := r.LoginPort()
	if err != nil {
		return nil
	}
	return []int{p}
}

// waitingChange is the change of the action whose deadline is still open.
func waitingChange(ctx context.Context, action string) (Entry, bool, error) {
	r, _ := ctx.Value(runnerKey{}).(*Runner)
	if r == nil || r.Journal == nil {
		return Entry{}, false, nil
	}
	entries, err := r.Journal.List()
	if err != nil {
		return Entry{}, false, err
	}
	i := slices.IndexFunc(entries, func(e Entry) bool { return e.Action == action && e.RevertOpen() })
	if i < 0 {
		return Entry{}, false, nil
	}
	return entries[i], true, nil
}
