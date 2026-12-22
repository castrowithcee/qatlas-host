package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// ActionSSHHarden lets the SSH server accept keys only and no login as root, with one drop-in file that qhost
// owns. It takes no arguments.
const ActionSSHHarden = "ssh.harden"

const (
	sshConfig = "/etc/ssh/sshd_config"
	// SSHDropIn starts with 00 because sshd takes the first value it reads of a setting.
	SSHDropIn    = "/etc/ssh/sshd_config.d/00-qhost-hardening.conf"
	sshDropInDir = "/etc/ssh/sshd_config.d"
)

// sshDropInContent is the whole drop-in.
const sshDropInContent = `# Written by qhost. Remove this file and reload ssh to go back.
PasswordAuthentication no
KbdInteractiveAuthentication no
PermitRootLogin no
PubkeyAuthentication yes
`

// SSHHost names what the SSH action reads as root. Tests point it at an invented host.
type SSHHost struct {
	// Root is put in front of the paths the action reads and writes; empty is the real root.
	Root string
	// Env runs sshd -T.
	Env pkgmgr.Env
	// Accounts must be privileged: it reads the authorized_keys files.
	Accounts *hostadmin.Host
	// LoginPort tells the port the SSH login of the caller came in on.
	LoginPort func() (int, error)
	// Changes lists the journal, where a change of the port may still wait for its confirmation.
	Changes func() ([]Entry, error)
}

// DefaultSSHHost is the real host.
func DefaultSSHHost() SSHHost {
	return SSHHost{Env: pkgmgr.SystemEnv(), Accounts: hostadmin.NewHost(true),
		LoginPort: func() (int, error) { return LoginPort("/proc", os.Getpid()) },
		Changes: func() ([]Entry, error) {
			j, err := OpenJournal(DefaultJournalDir, 0)
			if err != nil {
				return nil, err
			}
			return j.List()
		}}
}

// RegisterSSHActions adds the SSH actions, reading the host through h.
func RegisterSSHActions(r *Registry, h SSHHost) error {
	for _, d := range []Definition{
		{ID: ActionSSHHarden, Plan: h.planHarden, Inverse: h.inverseHarden, CutOff: cutOff(cutOffHarden)},
		{ID: ActionSSHPort, Plan: h.planPort(false), Inverse: h.inversePort, CutOff: cutOff(h.cutOffPort)},
		{ID: ActionSSHPortFinish, Plan: h.planPort(true), Inverse: h.inversePort, CutOff: cutOff(h.cutOffPort)},
		{ID: ActionBackupRestoreSSH, Plan: h.planRestore, Inverse: h.inverseRestoreSSH, CutOff: cutOff(cutOffRestoreSSH)},
	} {
		if err := r.Register(d); err != nil {
			return err
		}
	}
	return nil
}

// sshState is the journaled state: the drop-in before the change and the unit that ran SSH. A state without a unit
// comes from before qhost knew the RHEL family and means ssh.
type sshState struct {
	File fileState `json:"file"`
	Unit string    `json:"unit,omitempty"`
}

func (s sshState) unit() string {
	if s.Unit == "" {
		return "ssh"
	}
	return s.Unit
}

func (h SSHHost) planHarden(args []string, _ []byte) (Plan, error) {
	if len(args) != 0 {
		return Plan{}, Argf("%s takes no arguments", ActionSSHHarden)
	}
	path := h.Root + SSHDropIn
	input, err := json.Marshal(writeInput{Content: []byte(sshDropInContent)})
	if err != nil {
		return Plan{}, err
	}
	var state sshState
	cmds := []Command{
		{Argv: []string{stepFileWrite, path}, Builtin: true, Secret: input, SecretLabel: contentLabel},
		{Argv: []string{"sshd", "-t"}},
		{Argv: []string{"systemctl", "reload", "ssh"}}, // the preview; Resolve names the unit of the host
	}
	return Plan{
		Sentence: "Make the SSH server accept logins with a key only: no password, no keyboard-interactive login and no login as root. " +
			"qhost writes " + SSHDropIn + ", checks the configuration with sshd -t and sshd -T, and reloads ssh " +
			"(the unit sshd on RHEL, Rocky Linux and AlmaLinux). Sessions that are open stay open.",
		Commands: cmds,
		Resolve: func(context.Context) ([]Command, error) {
			return append(slices.Clone(cmds[:2]), Command{Argv: []string{"systemctl", "reload", state.unit()}}), nil
		},
		PartialSteps: true,
		Redact:       [][]byte{[]byte(sshDropInContent)},
		Capture:      func(ctx context.Context) (json.RawMessage, error) { return h.captureHarden(ctx, path, &state) },
		Seal: func(context.Context) (json.RawMessage, error) {
			after, err := resultOf(path)
			if err != nil {
				return nil, err
			}
			state.File.After = &after
			return json.Marshal(state)
		},
		Check: func(ctx context.Context) error { return h.checkHarden(ctx, state.File) },
	}, nil
}

// captureHarden refuses an unsafe or already hardened host and records the drop-in and the unit that runs SSH in state.
func (h SSHHost) captureHarden(ctx context.Context, path string, state *sshState) (json.RawMessage, error) {
	if err := h.refuseUnsafe(ctx); err != nil {
		return nil, err
	}
	fst, err := captureFile(path)
	if err != nil {
		return nil, err
	}
	fst.writes(ctx, []byte(sshDropInContent))
	if fst.Existed && string(fst.Content) == sshDropInContent {
		return nil, Refusef("SSH is already hardened by qhost: %s has this content", SSHDropIn)
	}
	unit, err := h.sshUnit(ctx)
	if err != nil {
		return nil, err
	}
	*state = sshState{File: fst, Unit: unit}
	return json.Marshal(state)
}

// checkHarden checks the drop-in as written and that sshd reads it as the winning setting.
func (h SSHHost) checkHarden(ctx context.Context, written fileState) error {
	if err := checkWritten(written, []byte(sshDropInContent)); err != nil {
		return err
	}
	out, err := h.Env.Run(ctx, "sshd", "-T")
	if err != nil {
		return err
	}
	if !hostadmin.ParseSSHEffective(out).Hardened() {
		return errors.New("sshd -T does not report key-only login without root login after the change; " +
			"another setting read before the drop-in wins")
	}
	return nil
}

// refuseUnsafe refuses when the drop-in would not count or the admin who runs this could lock themselves out.
func (h SSHHost) refuseUnsafe(ctx context.Context) error {
	if err := h.refuseNoDropIn(SSHDropIn); err != nil {
		return err
	}
	actor := ActingUID(ctx)
	if actor == 0 {
		return Refusef("qhost cannot tell which administrator runs this; run it with sudo from your own account, " +
			"so that qhost can check that you have an SSH key")
	}
	users, err := h.Accounts.Users()
	if err != nil {
		return err
	}
	for _, u := range users {
		if u.UID != actor {
			continue
		}
		if len(u.SSHKeys) == 0 {
			return Refusef("%s has no SSH key stored in authorized_keys (or it cannot be read); with passwords off, "+
				"nobody could log in as this account. Add a key first", u.Name)
		}
		return nil
	}
	return Refusef("the account that runs this (UID %d) is not a local user", actor)
}

// refuseNoDropIn refuses when the drop-in file at path would not count: its folder is missing or sshd_config does not
// include it.
func (h SSHHost) refuseNoDropIn(path string) error {
	if _, err := os.Stat(h.Root + sshDropInDir); err != nil {
		return Refusef("%s does not exist; qhost does not create it", sshDropInDir)
	}
	conf, err := os.ReadFile(h.Root + sshConfig)
	if err != nil {
		return Refusef("%s cannot be read: %v", sshConfig, err)
	}
	if !includesDropIn(string(conf), path) {
		return Refusef("%s does not include %s, so a drop-in there would have no effect", sshConfig, sshDropInDir)
	}
	return nil
}

// includesDropIn reports whether an Include line of the configuration covers the drop-in file at path.
func includesDropIn(conf, path string) bool {
	for _, line := range strings.Split(conf, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || !strings.EqualFold(f[0], "Include") {
			continue
		}
		for _, pattern := range f[1:] {
			if !filepath.IsAbs(pattern) {
				pattern = "/etc/ssh/" + pattern
			}
			if ok, _ := filepath.Match(pattern, path); ok {
				return true
			}
		}
	}
	return false
}

func cutOffHarden(_ context.Context, st *sshState) error { return st.File.settle(nil) }

func (h SSHHost) inverseHarden(prev json.RawMessage) (Plan, error) {
	var st sshState
	if err := decodeState(prev, &st); err != nil {
		return Plan{}, err
	}
	if err := checkFileState(st.File); err != nil || st.File.Path != h.Root+SSHDropIn {
		return Plan{}, errors.New("the recorded state of the SSH drop-in is not usable")
	}
	if st.unit() != "ssh" && st.unit() != "sshd" {
		return Plan{}, errors.New("the recorded SSH unit is not usable")
	}
	cmds := []Command{{Argv: []string{"systemctl", "reload", st.unit()}}}
	sentence := fmt.Sprintf("Put %s back as it was and reload %s.", SSHDropIn, st.unit())
	if !st.File.Existed {
		sentence = fmt.Sprintf("Remove %s, which the change created, and reload %s.", SSHDropIn, st.unit())
	}
	if st.File.Existed || st.File.After == nil || st.File.After.Exists {
		input, err := json.Marshal(st.File)
		if err != nil {
			return Plan{}, err
		}
		label := previousContentLabel
		if !st.File.Existed {
			label = recordedStateLabel
		}
		cmds = append([]Command{{Argv: []string{stepFileRestore, st.File.Path}, Builtin: true, Secret: input, SecretLabel: label}}, cmds...)
	}
	return Plan{Sentence: sentence, Commands: cmds, Redact: [][]byte{st.File.Content}}, nil
}
