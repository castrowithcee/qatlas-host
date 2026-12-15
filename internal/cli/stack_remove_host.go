package cli

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/hookservice"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// firewallPortsFile is the list of ports the firewall lets through; tests replace it.
var firewallPortsFile = hostfirewall.PortsFile

// stackRemoveOpening is a port of the stack that the firewall has open for everyone. Reason says why it cannot be
// closed when Closable is false.
type stackRemoveOpening struct {
	Port     int    `json:"port"`
	Protocol string `json:"protocol"`
	Closable bool   `json:"closable"`
	Reason   string `json:"reason,omitempty"`
}

func (o stackRemoveOpening) String() string { return strconv.Itoa(o.Port) + "/" + o.Protocol }

func (o stackRemoveOpening) same(x stackRemoveOpening) bool {
	return o.Port == x.Port && o.Protocol == x.Protocol
}

// planHost adds what only root or the host has of the stack: its routes, its webhooks and its open ports.
func (r *stackRemove) planHost(v *stackRemoveView) error {
	if err := r.blockRecipe(v); err != nil {
		return err
	}
	data, err := routes.ReadFile(routeListFile())
	if err != nil {
		return hostError("stack remove", err)
	}
	list, err := routes.Decode(data)
	if err != nil {
		return hostError("stack remove", err)
	}
	for _, e := range list.Routes {
		if e.Target.Kind == routes.KindStack && e.Target.Stack == r.stack {
			v.Routes = append(v.Routes, e.Domain)
		}
	}
	cfg, err := deploySetup.host.ReadHooks()
	if err != nil && !errors.Is(err, deploysetup.ErrHookNotSetUp) {
		return hookFailure(err)
	}
	for _, h := range cfg.Hooks {
		if ownHook(h, r.stack) {
			v.Webhooks = append(v.Webhooks, h.ID)
		}
	}
	return r.planPorts(v)
}

// blockRecipe refuses a stack that a recipe leads: the recipe would stay listed, and others such as the routes rely
// on it. Removing the recipe first leaves the data, which this command then deletes.
func (r *stackRemove) blockRecipe(v *stackRemoveView) error {
	if v.Source != recipe.StackRoot {
		return nil
	}
	st, err := softwareEnv.readState()
	if err != nil {
		return hostError("stack remove", err)
	}
	if _, led := st.Recipes[r.stack]; led {
		v.Blocked = append(v.Blocked, "the recipe "+r.stack+" leads the stack; run 'sudo qhost software remove "+r.stack+"' first, then this command deletes the data that stays")
	}
	return nil
}

func ownHook(h hookservice.Hook, stack string) bool {
	return h.Stack == stack && h.Instance == hookservice.SystemInstance
}

// planPorts finds the ports of the stack that the firewall has open, and for each whether another stack publishes it
// too, also one of a rootless engine. An engine that cannot be asked may have such a stack.
func (r *stackRemove) planPorts(v *stackRemoveView) error {
	open, err := hostfirewall.ReadPortsList(firewallPortsFile)
	if err != nil {
		v.Warnings = append(v.Warnings, "the list of open ports cannot be read, so the firewall stays as it is: "+err.Error())
		return nil
	}
	if !open.Exists && len(v.Ports) > 0 {
		v.Warnings = append(v.Warnings, "qhost has no list of the ports the firewall has open, so it closes none")
	}
	var elsewhere []engineStacks
	for _, o := range open.Ports {
		at := control.PublishedPort{From: o.Port, To: o.Port, Protocol: o.Protocol}
		i := slices.IndexFunc(v.Ports, func(p control.StackRemovePort) bool { return p.Overlaps(at) })
		if i < 0 {
			continue
		}
		if elsewhere == nil {
			if elsewhere, err = r.otherEngines(); err != nil {
				return err
			}
		}
		used := slices.Clone(v.Ports[i].UsedBy)
		for _, e := range elsewhere {
			used = append(used, e.using(at)...)
		}
		e := stackRemoveOpening{Port: o.Port, Protocol: o.Protocol, Closable: len(used) == 0}
		if !e.Closable {
			e.Reason = "also published by " + plainText(strings.Join(used, ", "))
		}
		v.FirewallPorts = append(v.FirewallPorts, e)
	}
	return nil
}

// engineStacks are the stacks of a rootless engine; err is set when it could not be asked.
type engineStacks struct {
	engine string
	stacks []control.StackInfo
	err    error
}

func (r *stackRemove) otherEngines() ([]engineStacks, error) {
	targets, err := folders.engineTargets()
	if err != nil {
		return nil, err
	}
	out := []engineStacks{}
	for _, t := range targets {
		if t.inst == nil {
			continue
		}
		var res control.StacksResult
		err := callFor(r.c.Context(), peerLimit, t.endpoint(), control.StacksListCommand, nil, &res)
		var ce *control.Error
		if errors.As(err, &ce) && ce.Code == control.CodeNoRepo {
			err = nil // no source bound, so no stack
		}
		out = append(out, engineStacks{engine: t.id(), stacks: res.Stacks, err: err})
	}
	return out, nil
}

func (e engineStacks) using(p control.PublishedPort) []string {
	if e.err != nil {
		return []string{"perhaps a stack of the engine " + e.engine + ", which cannot be asked"}
	}
	var out []string
	for _, s := range e.stacks {
		if s.PortsUnknown || slices.ContainsFunc(s.PublishedPorts, p.Overlaps) {
			out = append(out, "stack "+s.Name+" of the engine "+e.engine)
		}
	}
	return out
}

// namedPorts are the ports of --close-port. One that the plan does not let the command close is refused before
// anything happens.
func (v stackRemoveView) namedPorts(flags []string) ([]stackRemoveOpening, error) {
	var out []stackRemoveOpening
	for _, f := range flags {
		i := slices.IndexFunc(v.FirewallPorts, func(o stackRemoveOpening) bool { return o.String() == f })
		switch {
		case i < 0:
			return nil, usageFailure("--close-port "+f+" is no port of the stack that the firewall has open; nothing was changed",
				"Write it as <port>/<tcp|udp>; 'qhost stack remove "+v.Stack+" --plan' lists the ports.")
		case !v.FirewallPorts[i].Closable:
			return nil, usageFailure("port "+f+" stays open: "+v.FirewallPorts[i].Reason+"; nothing was changed", "Leave out --close-port "+f+".")
		case !slices.ContainsFunc(out, v.FirewallPorts[i].same):
			out = append(out, v.FirewallPorts[i])
		}
	}
	return out, nil
}

// hostParts are the parts outside of the service that the plan has, all in one state.
func (v stackRemoveView) hostParts(state, detail string) []control.StackRemovePart {
	var out []control.StackRemovePart
	for _, d := range v.Routes {
		out = append(out, control.StackRemovePart{Part: control.StackPartRoute, State: state, Detail: d + ": " + detail})
	}
	for _, id := range v.Webhooks {
		out = append(out, control.StackRemovePart{Part: control.StackPartWebhook, State: state, Detail: id + ": " + detail})
	}
	return out
}

// applyAction runs one action of the host as 'qhost host apply' does, journal and action log included, and says
// what failed.
func (r *stackRemove) applyAction(action string, args ...string) error {
	journal, err := changeEnv.openJournal()
	if err != nil {
		return err
	}
	res, err := changeEnv.liveRunner(journal, io.Discard).Apply(r.c.Context(), action, args, nil)
	if err != nil {
		return err
	}
	if res.Warning != "" {
		_, _ = fmt.Fprintf(r.c.ErrOrStderr(), "warning: %s\n", plainText(res.Warning))
	}
	if res.Entry.Result != hostchange.ResultApplied {
		return errors.New(res.Entry.Error)
	}
	return nil
}

// hostPart is the part of one thing on the host, done or failed.
func hostPart(part, name string, err error) control.StackRemovePart {
	if err != nil {
		return control.StackRemovePart{Part: part, State: control.StackPartFailed, Detail: name + ": " + err.Error()}
	}
	return control.StackRemovePart{Part: part, State: control.StackPartDone, Detail: name}
}

func (r *stackRemove) removeRoutes(domains []string) []control.StackRemovePart {
	var out []control.StackRemovePart
	for _, d := range domains {
		out = append(out, hostPart(control.StackPartRoute, d, r.applyAction(hostchange.ActionRouteRemove, d)))
	}
	return out
}

func (r *stackRemove) removeWebhooks(ids []string) []control.StackRemovePart {
	var out []control.StackRemovePart
	for _, id := range ids {
		err := removeHook(id)
		recordLocal(r.c, control.LocalHookRemove, err)
		out = append(out, hostPart(control.StackPartWebhook, id, err))
	}
	return out
}

// closePorts closes the chosen ports that are still closable by the plan v, read after the stack is gone, and names
// every other one that stays open.
func (r *stackRemove) closePorts(v stackRemoveView, chosen []stackRemoveOpening) []control.StackRemovePart {
	var out []control.StackRemovePart
	for _, o := range v.FirewallPorts {
		kept := control.StackRemovePart{Part: control.StackPartPort, State: control.StackPartKept, Detail: o.String() + " stays open in the firewall"}
		switch {
		case !o.Closable:
			kept.Detail += ": " + o.Reason
			out = append(out, kept)
		case !slices.ContainsFunc(chosen, o.same):
			out = append(out, kept)
		default:
			out = append(out, hostPart(control.StackPartPort, o.String(), r.applyAction(hostchange.ActionFirewallClose, strconv.Itoa(o.Port), o.Protocol)))
		}
	}
	return out
}
