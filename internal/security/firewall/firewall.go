// Package firewall reads which firewall leads the host and which ports can be reached from outside, and only reads.
// It lists the listening ports of the host and the ports Docker publishes, says where each comes from and, when the
// rules could be read, whether the firewall lets it through. Everything it reads from the system goes through Env, so
// tests run from test data. The rules of a firewall need root: without it the report says what can be seen without
// them and that the rules are missing.
//
// A further firewall (firewalld, later) adds a Kind, a reader of its rules in the style of ufw.go and its place in
// detect and readRules.
package firewall

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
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
)

// Env is everything the report reads from outside.
type Env struct {
	// FS is the root file system; paths carry no leading slash.
	FS fs.FS
	// Run runs a program and returns its standard output. A program that fails may still return its output
	// together with the error.
	Run func(ctx context.Context, name string, args ...string) ([]byte, error)
	// IsRoot reports whether the process has root. Nil means no.
	IsRoot func() bool
}

// SystemEnv reads the real host.
func SystemEnv() Env {
	return Env{FS: os.DirFS("/"), Run: runSystem, IsRoot: func() bool { return os.Geteuid() == 0 }}
}

func runSystem(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	return cmd.Output()
}

func (e Env) root() bool { return e.IsRoot != nil && e.IsRoot() }

// Container is a running container with the ports its engine reports, as the deploy service of that engine
// answers them. Engine is named as in control.ContainerGroup.Engine.
type Container struct {
	Engine string
	Name   string
	Ports  []control.ContainerPort
}

// Port is one listening or published port. Origin is OriginHost or OriginContainer. For a host port Service is the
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
	Ports         []Port     `json:"ports"`
	Notes         []string   `json:"notes"`
	Items         []Note     `json:"note_items"`
}

// Read builds the report. containers are the running containers of the deploy services; nil when none could be
// asked, which the caller says in its own note.
func Read(ctx context.Context, env Env, containers []Container) Report {
	d := detect(ctx, env)
	r := Report{Kind: d.kind, Control: controlOf(d.kind), Active: d.kind != KindNone, Ports: []Port{}, Notes: []string{}, Items: []Note{}}
	r.AddNotes(d.notes...)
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
	docker := dockerBackend(env.FS)
	r.DockerBackend = docker
	ports := hostPorts(env.FS, containers)
	for i := range ports {
		ports[i].Reach, ports[i].ReachNote = hostReach(ports[i], rs)
	}
	var user userChain
	if docker != "" && len(containers) > 0 {
		user = readDockerUser(ctx, env, docker)
	}
	for _, p := range containerPorts(containers) {
		p.Reach, p.ReachNote = containerReach(p, docker, user)
		ports = append(ports, p)
	}
	sortPorts(ports)
	r.Ports = ports
	return r
}

func controlOf(k Kind) Control {
	switch k {
	case KindUFW, KindNone:
		return ControlCanLead
	case KindPlesk:
		return ControlForeign
	}
	return ControlAssessOnly
}

func trimLines(b []byte) []string {
	return strings.Split(strings.ReplaceAll(strings.TrimSpace(string(b)), "\r", ""), "\n")
}
