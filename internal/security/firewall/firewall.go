// Package firewall reads which firewall leads the host and which ports can be reached from outside, and only reads.
// It lists the listening ports of the host and the ports Docker publishes, says where each comes from and, when the
// rules could be read, whether the firewall lets it through. Everything it reads from the system goes through Env, so
// tests run from test data. The rules of a firewall need root: without it the report says what can be seen without
// them and that the rules are missing.
//
// Each firewall has a Kind, a reader of its rules (ufw.go, firewalld.go, nft.go, iptables.go) and its place in detect
// and readRules.
package firewall

import (
	"context"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// NeedsRootNote is the sentence of a report whose rules could not be read for lack of root.
const NeedsRootNote = "the rules of the firewall can be read only as root, so whether it lets a port through is unknown; run 'sudo qhost host firewall'"

// Kind is the firewall that leads the host.
type Kind string

// The firewalls that are told apart. KindPlesk is the firewall module of Plesk, which leads whatever it sets up.
const (
	KindUFW       Kind = "ufw"
	KindFirewalld Kind = "firewalld"
	KindNftables  Kind = "nftables"
	KindIptables  Kind = "iptables"
	KindPlesk     Kind = "plesk"
	KindNone      Kind = "none"
)

// Control is what qhost does with the firewall: it can lead it, only assesses it, or another tool leads it.
type Control string

const (
	ControlCanLead    Control = "can-lead"
	ControlAssessOnly Control = "assess-only"
	ControlForeign    Control = "foreign"
)

// RulesState tells whether the rules of the firewall were read.
type RulesState string

const (
	RulesRead        RulesState = "read"
	RulesNeedRoot    RulesState = "needs-root"
	RulesUnsupported RulesState = "unsupported"
	RulesFailed      RulesState = "failed"
)

// Reach tells whether the firewall lets a port through. ReachLocal is a port only the host itself can reach and
// ReachLimited one open to some senders or addresses only.
type Reach string

const (
	ReachOpen    Reach = "open"
	ReachBlocked Reach = "blocked"
	ReachLimited Reach = "limited"
	ReachLocal   Reach = "local"
	ReachUnknown Reach = "unknown"
)

// The origins of a port.
const (
	OriginHost      = "host"
	OriginContainer = "container"
	// OriginFirewall is a port that a ufw rule opens for everyone while nothing listens on it or publishes it.
	OriginFirewall = "firewall"
)

// Env is everything the report reads from outside.
type Env = hostfirewall.Env

// SystemEnv reads the real host.
func SystemEnv() Env { return hostfirewall.SystemEnv() }

// Container is a running container with the ports its engine reports, as the deploy service of that engine
// answers them. Engine is named as in control.ContainerGroup.Engine.
type Container struct {
	Engine string
	Name   string
	Ports  []control.ContainerPort
}

// Port is one listening or published port. Origin is OriginHost, OriginContainer or OriginFirewall. For a host port Service is the
// program that listens, as far as it can be seen, and User the account it runs as; for a container port Engine and
// Container say where it comes from. Reach is the verdict of the firewall and ReachNote says why it is what it is.
type Port struct {
	Protocol  string `json:"protocol"`
	Address   string `json:"address"`
	Port      int    `json:"port"`
	Origin    string `json:"origin"`
	Service   string `json:"service,omitempty"`
	User      string `json:"user,omitempty"`
	Engine    string `json:"engine,omitempty"`
	Container string `json:"container,omitempty"`
	Reach     Reach  `json:"reach"`
	ReachNote string `json:"reach_note,omitempty"`
	// Reason is the reason the port is open: the comment of the ufw rule, or with another firewall, firewalld too, the
	// entry of hostfirewall.ReasonsFile. It is empty when there is none or it could not be read.
	Reason string `json:"reason,omitempty"`
}

// Report is the firewall of the host with its ports. Active is false for KindNone. DockerBackend is empty when
// Docker is not installed. Notes name what could not be read or must be known, in English; Items are the same
// notes with a fixed code each, for an interface that shows them in its own language.
type Report struct {
	Kind          Kind       `json:"kind"`
	Control       Control    `json:"control"`
	Active        bool       `json:"active"`
	Rules         RulesState `json:"rules"`
	DockerBackend string     `json:"docker_backend,omitempty"`
	// ContainerFirewall is one of the Containers states; empty when Docker is not installed.
	ContainerFirewall string `json:"container_firewall,omitempty"`
	Ports             []Port `json:"ports"`
	// CanEnable names the firewall qhost can turn on here, ufw or firewalld; empty while one leads the host.
	CanEnable string   `json:"can_enable,omitempty"`
	Notes     []string `json:"notes"`
	Items     []Note   `json:"note_items"`
}

// Read builds the report. containers are the running containers of the deploy services; nil when none could be
// asked, which the caller says in its own note.
func Read(ctx context.Context, env Env, containers []Container) Report {
	d := detect(ctx, env)
	r := Report{Kind: d.kind, Control: controlOf(d.kind), Active: d.kind != KindNone, Ports: []Port{}, Notes: []string{}, Items: []Note{}}
	r.AddNotes(d.notes...)
	if d.kind == KindNone {
		r.CanEnable = hostfirewall.ToEnable(env.FS)
	}
	rs := d.loaded
	r.Rules = RulesRead
	if rs == nil {
		rs, r.Rules = readRules(ctx, env, d.kind)
	}
	switch r.Rules {
	case RulesNeedRoot:
		r.AddNotes(Note{Code: NoteNeedsRoot})
	case RulesUnsupported:
		r.AddNotes(Note{Code: NoteUnsupported, Args: []string{string(d.kind)}})
	case RulesFailed:
		r.AddNotes(Note{Code: NoteRulesFailed})
	}
	docker := hostfirewall.DockerBackend(env.FS)
	r.DockerBackend, r.ContainerFirewall = docker, containerFirewall(ctx, env, d.kind, docker)
	ports := hostPorts(env.FS, containers)
	for i := range ports {
		ports[i].Reach, ports[i].ReachNote = hostReach(ports[i], rs)
	}
	reasons, kept, open := portReasons(ctx, env, d.kind, r.Rules)
	if r.ContainerFirewall == ContainersInactive {
		r.AddNotes(Note{Code: NoteContainersInactive})
	}
	var user dockerUser
	if docker != "" && len(containers) > 0 {
		user = readDockerUser(ctx, env, docker)
	}
	table := releasedPorts{state: r.ContainerFirewall}
	if d.kind == KindFirewalld && table.state == ContainersOn {
		table.read(env)
	}
	for _, p := range containerPorts(containers) {
		p.Reach, p.ReachNote = containerReach(p, d.kind, docker, user, table)
		ports = append(ports, p)
	}
	for i := range ports {
		ports[i].Reason = hostfirewall.ReasonFor(reasons, ports[i].Protocol, ports[i].Port)
		if ports[i].Reason == "" {
			ports[i].Reason = hostfirewall.ReasonOf(kept, ports[i].Protocol, ports[i].Port)
		}
	}
	ports = append(ports, openOnlyPorts(ports, open, d.kind)...)
	sortPorts(ports)
	r.Ports = ports
	return r
}

// portReasons reads the reasons of ports: the rules of ufw with their comments, or the reasons kept in a file of
// qhost for a firewall without a comment per rule, and the single ports the firewall opens for everyone. Whoever may
// not read the file sees no reasons, without an error.
func portReasons(ctx context.Context, env Env, kind Kind, rules RulesState) ([]hostfirewall.UFWRule, []hostfirewall.PortReason, []hostfirewall.OpenPort) {
	switch {
	case kind == KindUFW && env.Root():
		ufw, _ := hostfirewall.ReadUFWRules(env.FS)
		return ufw, nil, hostfirewall.OpenPorts(ufw)
	case kind == KindUFW || kind == KindNone:
		return nil, nil, nil
	}
	kept, _, _ := hostfirewall.ReadReasons(env.FS)
	if kind == KindFirewalld && rules == RulesRead {
		return nil, kept, firewalldOpenPorts(ctx, env, kept)
	}
	return nil, kept, nil
}

func controlOf(k Kind) Control {
	switch k {
	case KindUFW, KindFirewalld, KindNone:
		return ControlCanLead
	case KindPlesk:
		return ControlForeign
	}
	return ControlAssessOnly
}

func trimLines(b []byte) []string {
	return strings.Split(strings.ReplaceAll(strings.TrimSpace(string(b)), "\r", ""), "\n")
}

// openOnlyPorts are the ports the firewall opens for everyone, the same single ports as the list of open ports holds,
// that no listed port covers: a port opened for a service that does not run yet. They carry their reason.
func openOnlyPorts(ports []Port, open []hostfirewall.OpenPort, kind Kind) []Port {
	var out []Port
	for _, o := range open {
		if slices.ContainsFunc(ports, func(p Port) bool { return p.Port == o.Port && p.Protocol == o.Protocol }) {
			continue
		}
		out = append(out, Port{Protocol: o.Protocol, Address: "any", Port: o.Port, Origin: OriginFirewall, Reach: ReachOpen,
			ReachNote: string(kind) + " opens it, nothing listens on it", Reason: o.Reason})
	}
	return out
}
