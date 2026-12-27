// Package firstsetup holds the logic of the first setup of a host: it reads which steps are done and turns the
// rest into actions of the hostchange register. It changes nothing itself; each action is shown, confirmed and run
// by the caller like any other root action.
//
// The setup can be resumed. Detect reads the host again each time, so a second run, for example from the new login of
// the administrator, shows the finished steps as done and continues with the first open one.
package firstsetup

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// Step is one step of the setup.
type Step string

const (
	StepAdmin  Step = "admin"
	StepHarden Step = "harden"
	StepRoot   Step = "root"
	// StepPort is optional: the port of SSH moves only when the person wants it.
	StepPort Step = "port"
)

// Required are the steps every host needs, in order.
var Required = []Step{StepAdmin, StepHarden, StepRoot}

// DefaultSSHPort is the port SSH listens on unless somebody moved it.
const DefaultSSHPort = 22

// PortPhase says how far a move of the SSH port is.
type PortPhase int

const (
	// PortDefault: SSH listens on the default port alone.
	PortDefault PortPhase = iota
	// PortTrial: ssh.port ran and waits for a login on the new port to confirm it.
	PortTrial
	// PortBoth: the new port is confirmed and SSH still listens on both; ssh.port-finish drops the old one.
	PortBoth
	// PortMoved: SSH listens on one port that is not the default.
	PortMoved
)

// Host names what Detect reads. Tests point it at an invented host.
type Host struct {
	// Accounts must be privileged: it reads shadow and the authorized_keys files.
	Accounts *hostadmin.Host
	// SSH reads the effective configuration of the SSH server, as sshd -T reports it.
	SSH func(ctx context.Context) (hostadmin.SSHEffective, error)
	// Changes lists the journal, where a move of the port may wait for its confirmation; nil means none.
	Changes func() ([]hostchange.Entry, error)
	// UFWEnabled tells whether ufw leads the firewall; nil means it does not.
	UFWEnabled func(ctx context.Context) bool
	// Facts reads what the optional steps need; nil leaves every optional step done.
	Facts func(ctx context.Context) Facts
	// Root is put in front of /root/.ssh/authorized_keys; empty is the real root.
	Root string
	// Proc is the process file system.
	Proc string
}

// DefaultHost is the real host.
func DefaultHost() Host {
	env := pkgmgr.SystemEnv()
	return Host{
		Accounts: hostadmin.NewHost(true), SSH: hostadmin.ReadSSHEffective, Proc: "/proc",
		Changes: func() ([]hostchange.Entry, error) {
			j, err := hostchange.OpenJournal(hostchange.DefaultJournalDir, 0)
			if err != nil {
				return nil, err
			}
			return j.List()
		},
		UFWEnabled: func(ctx context.Context) bool {
			return hostfirewall.UFWEnabled(ctx, hostfirewall.Env{FS: env.FS, Run: env.Run})
		},
		Facts: ReadFacts,
	}
}

// State is what Detect found.
type State struct {
	// Users are the local accounts, with the fields only root can read.
	Users []hostadmin.User
	// Admin is the name of an account that is a complete administrator: in sudo, with a password, not ended and with
	// at least one SSH key. Empty when there is none.
	Admin string
	// Hardened says that SSH takes keys only and no login as root, as ssh.harden sets.
	Hardened bool
	// RootLocked says that the password of root cannot log in.
	RootLocked bool
	// Ports are the ports SSH listens on, sorted. Port, NewPort and OldPort describe a move: NewPort and OldPort
	// are set only while SSH listens on two ports.
	Ports            []int
	Port             PortPhase
	NewPort, OldPort int
	// TrialID is the journal ID of the move that waits for its confirmation while Port is PortTrial.
	TrialID string
	UFW     bool
	// FirewallTrial is the journal ID of a firewall.enable that waits for its confirmation.
	FirewallTrial string
	// PortUnfinished and FirewallUnfinished are when the host takes back such a change that does not stand, so that it
	// cannot be confirmed; zero for every other.
	PortUnfinished, FirewallUnfinished time.Time
	Facts
}

// Done tells whether a step is finished. The port is done once SSH listens on one port that is not the default.
func (s State) Done(step Step) bool {
	switch step {
	case StepAdmin:
		return s.Admin != ""
	case StepHarden:
		return s.Hardened
	case StepRoot:
		return s.RootLocked
	case StepPort:
		return s.Port == PortMoved
	}
	return s.doneOptional(step)
}

// Complete says that every required step is done.
func (s State) Complete() bool {
	return !slices.ContainsFunc(Required, func(st Step) bool { return !s.Done(st) })
}

// Next is the first required step that is open; ok is false when the required steps are done.
func (s State) Next() (step Step, ok bool) {
	for _, st := range Required {
		if !s.Done(st) {
			return st, true
		}
	}
	return "", false
}

// Detect reads the host. It changes nothing and needs root.
func (h Host) Detect(ctx context.Context) (State, error) {
	var s State
	users, err := h.Accounts.Users()
	if err != nil {
		return s, err
	}
	s.Users = users
	for _, u := range users {
		if u.Locked == nil || u.Expired == nil {
			return s, errors.New("the shadow file of the accounts cannot be read; run this as root")
		}
		if u.Name == "root" {
			s.RootLocked = *u.Locked
		}
		if s.Admin == "" && u.CompleteAdmin() {
			s.Admin = u.Name
		}
	}
	eff, err := h.SSH(ctx)
	if err != nil {
		return s, err
	}
	s.Hardened = eff.Hardened()
	var entries []hostchange.Entry
	var entriesErr error
	if h.Changes != nil {
		entries, entriesErr = h.Changes()
	}
	if err := h.readPorts(&s, eff.Ports, entries, entriesErr); err != nil {
		return s, err
	}
	s.UFW = h.UFWEnabled != nil && h.UFWEnabled(ctx)
	if h.Facts != nil {
		s.Facts = h.Facts(ctx)
	}
	s.FirewallTrial = firewallTrial(entries)
	s.PortUnfinished = takenBackAt(entries, hostchange.ActionSSHPort)
	s.FirewallUnfinished = takenBackAt(entries, hostchange.ActionFirewallEnable)
	return s, nil
}

func (h Host) readPorts(s *State, ports []int, entries []hostchange.Entry, entriesErr error) error {
	if len(ports) == 0 {
		return errors.New("the ports of the SSH server cannot be read")
	}
	s.Ports = slices.Compact(slices.Sorted(slices.Values(ports)))
	if len(s.Ports) == 1 {
		s.Port = PortMoved
		if s.Ports[0] == DefaultSSHPort {
			s.Port = PortDefault
		}
		return nil
	}
	if entriesErr != nil {
		return entriesErr
	}
	s.Port = PortBoth
	if e, ok := hostchange.PortTrial(entries); ok {
		s.Port, s.TrialID = PortTrial, e.ID
	}
	s.NewPort = movedPort(entries, s.Ports)
	for _, p := range s.Ports {
		if p != s.NewPort {
			s.OldPort = p
		}
	}
	return nil
}

// movedPort is the port the last applied ssh.port moved to when SSH listens on it, else the one that is not the default.
func movedPort(entries []hostchange.Entry, ports []int) int {
	for _, e := range slices.Backward(entries) {
		if e.Action != hostchange.ActionSSHPort || e.Result != hostchange.ResultApplied || e.UndoneBy != "" || len(e.Args) != 1 {
			continue
		}
		if p, err := strconv.Atoi(e.Args[0]); err == nil && slices.Contains(ports, p) {
			return p
		}
	}
	for _, p := range ports {
		if p != DefaultSSHPort {
			return p
		}
	}
	return ports[len(ports)-1]
}

// Input is what the person chose.
type Input struct {
	// Admin, Password and Keys describe the administrator to create or complete. Keys are authorized_keys lines.
	Admin    string
	Password []byte
	Keys     []string
	// Port is the new SSH port; 0 leaves the port alone.
	Port int
}

// Action is one action of the register with its arguments.
type Action struct {
	Step Step
	ID   string
	Args []string
	// Secret is the standard input of the action: the password input of user.create or an SSH key.
	Secret []byte
	// FromAdmin says that the action must run with the sudo of an administrator who is logged in with a key, not
	// from the session of root: ssh.harden refuses to run when it cannot tell who would be locked out.
	FromAdmin bool
	// FromPort, when not 0, says that the action must run from a login that came in on that port.
	FromPort int
}

// Plan lists the actions that are still open, in the order they run. It reads nothing from the host. A caller in
// the session of root runs the actions up to the first one with FromAdmin, waits for a new login of the administrator
// (NewSession) and continues there.
func (s State) Plan(in Input) ([]Action, error) {
	var out []Action
	if !s.Done(StepAdmin) {
		acts, err := s.adminActions(in)
		if err != nil {
			return nil, err
		}
		out = acts
	}
	if !s.Done(StepHarden) {
		out = append(out, hardenAction())
	}
	if !s.Done(StepRoot) {
		out = append(out, lockRootAction())
	}
	port, err := s.portActions(in.Port)
	return append(out, port...), err
}

func hardenAction() Action {
	return Action{Step: StepHarden, ID: hostchange.ActionSSHHarden, FromAdmin: true}
}

func lockRootAction() Action {
	return Action{Step: StepRoot, ID: hostchange.ActionUserLock, Args: []string{"root"}}
}

func (s State) adminActions(in Input) ([]Action, error) {
	if in.Admin == "" {
		return nil, errors.New("an administrator name is needed")
	}
	keys, err := parseKeys(in.Keys)
	if err != nil {
		return nil, err
	}
	var u hostadmin.User
	exists := false
	if i := slices.IndexFunc(s.Users, func(u hostadmin.User) bool { return u.Name == in.Admin }); i >= 0 {
		u, exists = s.Users[i], true
		if u.UID == 0 || u.System {
			return nil, fmt.Errorf("%s cannot be the administrator of the setup", in.Admin)
		}
		if *u.Locked {
			return nil, fmt.Errorf("%s has no usable password; choose another name or set a password first", in.Admin)
		}
	}
	if len(u.SSHKeys) == 0 && len(keys) == 0 {
		return nil, errors.New("at least one SSH key is needed")
	}
	var out []Action
	if !exists {
		create, err := createAction(in)
		if err != nil {
			return nil, err
		}
		out = append(out, create)
	}
	if !u.Admin {
		out = append(out, Action{Step: StepAdmin, ID: hostchange.ActionUserSetAdmin, Args: []string{in.Admin, "on"}})
	}
	if len(u.SSHKeys) == 0 {
		for _, k := range keys {
			out = append(out, Action{Step: StepAdmin, ID: hostchange.ActionUserAddKey, Args: []string{in.Admin}, Secret: []byte(k)})
		}
	}
	return out, nil
}

func parseKeys(lines []string) ([]string, error) {
	var keys []string
	for _, l := range lines {
		key, err := hostchange.ParseKey(l)
		if err != nil {
			return nil, err
		}
		keys = append(keys, key.Line)
	}
	return keys, nil
}

func createAction(in Input) (Action, error) {
	if len(in.Password) == 0 {
		return Action{}, errors.New("a password is needed")
	}
	input, err := json.Marshal(hostchange.CreateInput{Password: string(in.Password)})
	return Action{Step: StepAdmin, ID: hostchange.ActionUserCreate, Args: []string{in.Admin}, Secret: input}, err
}

// portActions continues a move that started and, only when a port is chosen, starts one. The firewall steps appear
// only where ufw or firewalld leads: ssh.port refuses a port that it keeps shut, and the old port is closed after the move.
func (s State) portActions(want int) ([]Action, error) {
	switch s.Port {
	case PortBoth:
		out := []Action{{Step: StepPort, ID: hostchange.ActionSSHPortFinish, Args: []string{strconv.Itoa(s.NewPort)}, FromPort: s.NewPort}}
		if s.Leads() {
			out = append(out, Action{Step: StepPort, ID: hostchange.ActionFirewallClose, Args: []string{strconv.Itoa(s.OldPort), "tcp"}})
		}
		return out, nil
	case PortDefault:
		if want == 0 {
			return nil, nil
		}
		if want < MinPort || want > MaxPort {
			return nil, fmt.Errorf("the port must be between %d and %d", MinPort, MaxPort)
		}
		p := strconv.Itoa(want)
		var out []Action
		if s.Leads() {
			out = append(out, Action{Step: StepPort, ID: hostchange.ActionFirewallOpen, Args: []string{p, "tcp", hostchange.SSHPortReason}})
		}
		return append(out, Action{Step: StepPort, ID: hostchange.ActionSSHPort, Args: []string{p}}), nil
	}
	return nil, nil
}

// MinPort and MaxPort bound a new SSH port to the ports above the well-known ones.
const (
	MinPort = 1024
	MaxPort = 65535
)

// passwordAlphabet is letters and digits without the look-alikes l, I, O, 0 and 1.
var passwordAlphabet = func() string {
	var b strings.Builder
	for _, r := range [][2]rune{{'a', 'z'}, {'A', 'Z'}, {'2', '9'}} {
		for c := r[0]; c <= r[1]; c++ {
			if !strings.ContainsRune("lIO", c) {
				b.WriteRune(c)
			}
		}
	}
	return b.String()
}()

// RandomPassword returns a password of 20 characters without look-alikes, for a person who does not choose one.
func RandomPassword() (string, error) {
	b := make([]byte, 20)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(passwordAlphabet))))
		if err != nil {
			return "", err
		}
		b[i] = passwordAlphabet[n.Int64()]
	}
	return string(b), nil
}
