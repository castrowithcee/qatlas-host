package movepreview

import (
	"fmt"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// maxPortsShown bounds the ports one finding names.
const maxPortsShown = 10

func overlap(a, b control.StationMovePort) bool {
	return a.Protocol == b.Protocol && a.From <= b.To && b.From <= a.To
}

func portName(p control.StationMovePort) string {
	if p.From == p.To {
		return fmt.Sprintf("%s/%d", p.Protocol, p.From)
	}
	return fmt.Sprintf("%s/%d-%d", p.Protocol, p.From, p.To)
}

// clashes are the ports of have that one of used takes, each once.
func clashes(have, used []control.StationMovePort) (out []string) {
	for _, p := range have {
		name := portName(p)
		for _, u := range used {
			if overlap(p, u) && len(out) < maxPortsShown && (len(out) == 0 || out[len(out)-1] != name) {
				out = append(out, name)
			}
		}
	}
	return out
}

// ports compares the published ports of each stack with those in use on the target and with the other stacks of the
// selection. Addresses are not compared, so a shared port is a possible conflict.
func (r *Report) ports(stacks []control.ControlMoveStackView, t Target) {
	var unknown []string
	clear := true
	for i, s := range stacks {
		if s.Data == nil || !s.Data.PortsComplete {
			unknown = append(unknown, s.Stack)
		}
		if s.Data == nil {
			continue
		}
		if host := t.Engines[s.TargetEngine]; host != nil {
			if busy := clashes(s.Data.Ports, host.Ports); len(busy) > 0 {
				clear = false
				r.add(control.MoveConflict, "ports", "network", "the published ports of the compose files and the sockets that listen on the target",
					"The stack %s publishes %s, which something on the target already uses.", s.Stack, strings.Join(busy, ", "))
			}
		}
		clear = r.within(s, stacks[i+1:]) && clear
	}
	if len(unknown) > 0 {
		r.add(control.MoveInfo, "ports-unknown", "network", "a compose file could not be read in full or the source did not answer",
			"The published ports are not all known for %s.", strings.Join(unknown, ", "))
	}
	for _, engine := range targetEngines(stacks) {
		host := t.Engines[engine]
		if host == nil || !host.PortsComplete {
			r.add(control.MoveInfo, "ports-target-unknown", "network", "the target did not give its ports in full",
				"The ports in use on the target are not all known for the engine %s.", engine)
			clear = false
		}
	}
	if clear && len(unknown) == 0 {
		r.fit("ports: no published port is in use on the target or twice in the selection")
	}
}

// within reports the ports s shares with a later stack of the selection, and whether there is none.
func (r *Report) within(s control.ControlMoveStackView, later []control.ControlMoveStackView) (clear bool) {
	clear = true
	for _, o := range later {
		if o.Data == nil {
			continue
		}
		if both := clashes(s.Data.Ports, o.Data.Ports); len(both) > 0 {
			clear = false
			r.add(control.MoveConflict, "ports-selection", "network", "the published ports of the compose files",
				"The stacks %s and %s both publish %s.", s.Stack, o.Stack, strings.Join(both, ", "))
		}
	}
	return clear
}
