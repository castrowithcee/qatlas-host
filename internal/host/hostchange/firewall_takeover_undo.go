package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"

	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

var errTakeoverState = errors.New("the recorded state of the takeover is not usable")

func validKind(kind string) bool {
	return kind == hostfirewall.TakeoverNftables || kind == hostfirewall.TakeoverIptables || kind == hostfirewall.TakeoverPlesk
}

// inverseSetup turns ufw off and puts back its files, the start of its service and the defaults of the kernel
// firewall, which turning ufw off sets to ACCEPT. It refuses while the other firewall is off, because the host would
// then be left with no firewall or, with a default that blocks, with no way in.
func (h TakeoverHost) inverseSetup(prev json.RawMessage) (Plan, error) {
	var st takeoverSetupState
	if err := decodeState(prev, &st); err != nil {
		return Plan{}, err
	}
	if !validKind(st.Kind) {
		return Plan{}, errTakeoverState
	}
	cmds, err := h.ufwBack(st)
	if err != nil {
		return Plan{}, err
	}
	label := kindLabel(st.Kind)
	return Plan{
		Sentence: fmt.Sprintf("Take back step 1 of the takeover from %s: turn ufw off, put its files back as they were and set the defaults "+
			"of the kernel firewall back, which turning ufw off sets to let everything through. %s then checks connections alone, as before.", label, label),
		Commands: cmds,
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			t, err := h.read(ctx, st.Kind)
			if err != nil {
				return nil, err
			}
			if len(t.Remove) == 0 {
				return nil, Refusef("%s is off, so turning ufw off would leave the host without its firewall; take back step 2 (%s) first",
					label, ActionFirewallTakeoverOff)
			}
			return prev, nil
		},
		Check: func(ctx context.Context) error {
			if hostfirewall.UFWEnabled(ctx, h.Env) {
				return errors.New("ufw is still on after the undo")
			}
			return nil
		},
	}, nil
}

// ufwBack are the commands that turn ufw off and put back what turning it on changed.
func (h TakeoverHost) ufwBack(st takeoverSetupState) ([]Command, error) {
	cmds := []Command{{Argv: []string{"ufw", "--force", "disable"}}}
	for _, f := range st.Files {
		if checkFileState(f) != nil || !slices.ContainsFunc(ufwFiles, func(p string) bool { return h.Root+p == f.Path }) {
			return nil, errTakeoverState
		}
		restore, err := json.Marshal(f)
		if err != nil {
			return nil, err
		}
		cmds = append(cmds, Command{Argv: []string{stepFileRestore, f.Path}, Builtin: true, Secret: restore, SecretLabel: previousContentLabel})
	}
	if u := st.Units["ufw.service"]; u.Enabled != "enabled" {
		cmds = append(cmds, Command{Argv: []string{"systemctl", "disable", "ufw.service"}})
	}
	if u := st.Units["ufw.service"]; u.Active != "active" {
		cmds = append(cmds, Command{Argv: []string{"systemctl", "stop", "ufw.service"}})
	}
	for _, p := range st.Policies {
		if (p.Program != "iptables" && p.Program != "ip6tables") || !slices.Contains([]string{"INPUT", "FORWARD", "OUTPUT"}, p.Chain) || p.Target != "DROP" {
			return nil, errTakeoverState
		}
		cmds = append(cmds, Command{Argv: []string{p.Program, "-P", p.Chain, p.Target}})
	}
	return cmds, nil
}

var takeoverName = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// inverseOff loads the recorded chains of nftables again, inserts the recorded rules of iptables at their places and
// lets the services start at boot again. ufw stays on.
func (h TakeoverHost) inverseOff(prev json.RawMessage) (Plan, error) {
	var st takeoverOffState
	if err := decodeState(prev, &st); err != nil {
		return Plan{}, err
	}
	if !validKind(st.Kind) || (st.Removed != nil && len(st.Removed) != len(st.Remove)) {
		return Plan{}, errTakeoverState
	}
	var back []hostfirewall.Removal
	var cmds []Command
	for i, r := range st.Remove {
		if st.Removed != nil && !st.Removed[i] {
			continue
		}
		cmd, err := putBack(r)
		if err != nil {
			return Plan{}, err
		}
		back, cmds = append(back, r), append(cmds, cmd)
	}
	for _, u := range st.Units {
		if !slices.Contains(bootUnits(st.Kind), u) {
			return Plan{}, errTakeoverState
		}
		cmds = append(cmds, Command{Argv: []string{"systemctl", "enable", u}})
	}
	label := kindLabel(st.Kind)
	return Plan{
		Sentence: fmt.Sprintf("Put %s back as it was before step 2 of the takeover: qhost loads its recorded rules for incoming connections "+
			"again and lets its services start at boot again where they did. ufw stays on, so a connection must pass both firewalls again.", label),
		Commands: cmds,
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			if err := h.hostNetwork(ctx); err != nil {
				return nil, err
			}
			return prev, nil
		},
		Check: func(ctx context.Context) error {
			now, err := h.read(ctx, st.Kind)
			if err != nil {
				return err
			}
			for _, r := range back {
				if !slices.ContainsFunc(now.Remove, r.Same) {
					return fmt.Errorf("%s is not back after the undo", removalName(r))
				}
			}
			return nil
		},
	}, nil
}

// putBack is the command that puts one recorded part of the other firewall back.
func putBack(r hostfirewall.Removal) (Command, error) {
	switch r.Program {
	case "nft":
		if !slices.Contains([]string{"ip", "ip6", "inet"}, r.Family) || !takeoverName.MatchString(r.Table) || !takeoverName.MatchString(r.Chain) || r.Restore == "" {
			return Command{}, errTakeoverState
		}
		return Command{Argv: []string{"nft", "-f", "-"}, Secret: []byte(r.Restore),
			SecretLabel: "<the recorded chain " + r.Family + " " + r.Table + " " + r.Chain + ">"}, nil
	case "iptables", "ip6tables":
		if r.Position < 1 || len(r.Rule) == 0 {
			return Command{}, errTakeoverState
		}
		return Command{Argv: append([]string{r.Program, "-I", "INPUT", strconv.Itoa(r.Position)}, r.Rule...)}, nil
	}
	return Command{}, errTakeoverState
}
