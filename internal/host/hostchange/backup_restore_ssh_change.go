package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

func (c *sshRestoreChange) sentence(snapshot, name string, t backuptarget.Target) string {
	var settings []string
	keys := ""
	for _, e := range c.entries {
		if s, ok := strings.CutPrefix(e, RestoreSSHSetting); ok {
			settings = append(settings, s)
			continue
		}
		keys = "The SSH keys of the old server take the place of those of the same type here, so its fingerprints hold and clients that know " +
			"the present key of this server warn once. This is safe only when the old server is off and no attacker had access to it. The " +
			"previous keys are kept for root only until the change is confirmed or taken back. "
	}
	what := ""
	if len(settings) > 0 {
		what = fmt.Sprintf("The settings %s come into %s. What this server sets itself stays, above all its hardening and its port. ",
			strings.Join(settings, ", "), SSHRestoredDropIn)
	}
	return fmt.Sprintf("Take SSH of the server of the snapshot %s of the backup target %s at %s over. %s%sqhost checks the result with sshd -t and "+
		"sshd -T and reloads SSH. Sessions that are open stay open. All of it is one change: unless a new login confirms it with qhost host "+
		"confirm, it is taken back at its deadline.", snapshot, name, t.Repository(), what, keys)
}

func loadSSH(unit string) Command {
	// It leaves a service that is not running alone, as before the first login where ssh.socket starts it or at the start
	// of the host: it reads the files when it starts.
	return Command{Argv: []string{"systemctl", "try-reload-or-restart", unit}}
}

func keysCommand(verb, id string, input any, label string) Command {
	c := Command{Argv: []string{stepRestoreSSHKeys, verb, id}, Builtin: true, SecretLabel: label}
	if input != nil {
		c.Secret, _ = json.Marshal(input)
	}
	return c
}

func (c *sshRestoreChange) commands() []Command {
	var cmds []Command
	if len(c.keys) > 0 {
		cmds = append(cmds, keysCommand(keysNew, c.st.ID, c.keys, keysLabel))
	}
	if c.st.File != nil {
		cmds = append(cmds, writeStep(c.st.File.Path, c.content))
	}
	return append(cmds, Command{Argv: []string{"sshd", "-t"}}, loadSSH(c.st.Unit))
}

// preview shows the commands before the host is known. None of them could run.
func (c *sshRestoreChange) preview() []Command {
	p := sshRestoreChange{st: sshRestoreState{Unit: "ssh", ID: "<journal-id>"}}
	if slices.Contains(c.entries, RestoreSSHKeys) {
		p.keys = []hostKey{{}}
	}
	if len(c.entries) > len(p.keys) {
		p.st.File = &fileState{Path: c.h.Root + SSHRestoredDropIn}
	}
	return p.commands()
}

// capture refuses what does not come over as asked, proves with sshd that the new configuration changes nothing else and
// records the state before.
func (c *sshRestoreChange) capture(ctx context.Context, v sshRestoreView) (json.RawMessage, error) {
	e, waits, err := waitingChange(ctx, ActionBackupRestoreSSH)
	if err != nil {
		return nil, err
	}
	if waits {
		return nil, Refusef("the change %s of this step still waits for its confirmation. Confirm it first with 'sudo qhost host confirm %s' "+
			"from a new login", e.ID, e.ID)
	}
	if c.st.Unit, err = c.h.sshUnit(ctx); err != nil {
		return nil, err
	}
	var settings []sshSetting
	for _, id := range c.entries {
		i := slices.IndexFunc(v.checks, func(r RestoreCheck) bool { return r.ID == id })
		switch {
		case i < 0:
			return nil, Refusef("the snapshot does not hold %s. Nothing was changed", id)
		case v.checks[i].Problem != "":
			return nil, Refusef("%s is not taken over: %s. Nothing was changed", id, v.checks[i].Problem)
		case v.checks[i].Present:
			return nil, Refusef("%s is here already. Nothing was changed", id)
		case id == RestoreSSHKeys:
			if err := c.captureKeys(ctx, v.keys.take); err != nil {
				return nil, err
			}
		default:
			settings = append(settings, v.settings[id])
		}
	}
	if err := c.captureSettings(ctx, settings, v.before); err != nil {
		return nil, err
	}
	return json.Marshal(c.st)
}

func (c *sshRestoreChange) captureKeys(ctx context.Context, keys []hostKey) error {
	if c.st.ID = EntryID(ctx); !ValidID(c.st.ID) {
		return errors.New("the change has no journal entry")
	}
	c.keys = keys
	for _, k := range keys {
		here, err := readHereKey(k.Type)
		if err != nil {
			return err
		}
		c.st.Keys = append(c.st.Keys, keptKey{Type: k.Type, Private: here.private, Public: here.public, Old: here.fingerprint, New: k.fingerprint})
	}
	return nil
}

func (c *sshRestoreChange) captureSettings(ctx context.Context, settings []sshSetting, before sshEffective) error {
	if c.want = before; len(settings) == 0 {
		return nil
	}
	if err := c.h.refuseNoDropIn(SSHRestoredDropIn); err != nil {
		return err
	}
	st, err := captureFile(c.h.Root + SSHRestoredDropIn)
	if err != nil {
		return err
	}
	if c.want, err = c.h.effective(ctx, settings...); err != nil {
		return Refusef("sshd does not accept the settings of the old server together. Nothing was changed")
	}
	var names []string
	lines := restoredSSHHead
	for _, s := range settings {
		names, lines = append(names, strings.ToLower(s.name)), lines+s.name+" "+s.value+"\n"
	}
	slices.Sort(names)
	if got := before.differs(c.want); !slices.Equal(got, names) {
		return Refusef("together the settings of the old server would change more than themselves (%s). Nothing was changed", strings.Join(got, ", "))
	}
	// In front of what is there: a Match in it would hold back what follows.
	c.content = []byte(lines + strings.TrimPrefix(string(st.Content), restoredSSHHead))
	st.writes(ctx, c.content)
	c.st.File = &st
	return nil
}

func (c *sshRestoreChange) seal() (json.RawMessage, error) {
	if c.st.File != nil {
		after, err := resultOf(c.st.File.Path)
		if err != nil {
			return nil, err
		}
		c.st.File.After = &after
	}
	return json.Marshal(c.st)
}

// check reads the result again: the files as written, the keys as chosen, and sshd -T exactly as proved before, so the
// hardening and the port are as they were.
func (c *sshRestoreChange) check(ctx context.Context) error {
	if c.st.File != nil {
		if err := checkWritten(*c.st.File, c.content); err != nil {
			return err
		}
	}
	for _, k := range c.keys {
		here, err := readHereKey(k.Type)
		if err != nil {
			return err
		}
		if here.fingerprint != k.fingerprint || !sameRights(here.private, &k.PrivateMeta) || !sameRights(here.public, &k.PublicMeta) {
			return fmt.Errorf("the %s key of this server is not the one of the old server after the change", k.Type)
		}
	}
	got, err := c.h.effective(ctx)
	if err != nil {
		return errors.New("the settings of the SSH server cannot be read with sshd -T after the change")
	}
	if d := c.want.differs(got); len(d) > 0 {
		return fmt.Errorf("sshd -T does not report what it must after the change: %s", strings.Join(d, ", "))
	}
	return nil
}

func sameRights(a, b *fileMeta) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.UID == b.UID && a.GID == b.GID && a.Mode == b.Mode
}

func (c *sshRestoreChange) notice() string {
	if len(c.keys) == 0 {
		return ""
	}
	var names []string
	for _, k := range c.keys {
		names = append(names, k.String())
	}
	return "this server shows the SSH keys of the old server now: " + strings.Join(names, ", ") +
		". A client that refuses because it knows the previous key forgets that with 'ssh-keygen -R <address>'"
}

// cutOffRestoreSSH completes the state of a change that did not finish. What became of the keys the undo sees itself.
func cutOffRestoreSSH(_ context.Context, st *sshRestoreState) error {
	if st.File == nil {
		return nil
	}
	return st.File.settle(nil)
}

// inverseRestoreSSH puts the previous keys and settings back. Its Commands are also the way back from a change that
// failed. Undo first looks what is still as the change left it, and leaves the rest.
func (h SSHHost) inverseRestoreSSH(prev json.RawMessage) (Plan, error) {
	var st sshRestoreState
	if err := decodeState(prev, &st); err != nil {
		return Plan{}, err
	}
	if !h.recordedSSHUsable(st) {
		return Plan{}, errors.New("the recorded state of SSH is not usable")
	}
	u := &sshRestoreUndo{st: st}
	return Plan{
		Sentence: fmt.Sprintf("Take the change of SSH back: put the previous SSH keys of this server and %s back as they were and reload %s. "+
			"Sessions that are open stay open.", SSHRestoredDropIn, st.Unit),
		Commands: u.commands(),
		Capture:  u.capture,
		Resolve:  func(context.Context) ([]Command, error) { return u.commands(), nil },
		Check:    u.check,
		Notice: func() string {
			if len(u.left) == 0 {
				return ""
			}
			return "left as it is, because it changed since: " + strings.Join(u.left, ", ")
		},
	}, nil
}

func (h SSHHost) recordedSSHUsable(st sshRestoreState) bool {
	if st.Unit != "ssh" && st.Unit != "sshd" || (len(st.Keys) > 0) != ValidID(st.ID) {
		return false
	}
	if st.File != nil && (checkFileState(*st.File) != nil || st.File.Path != h.Root+SSHRestoredDropIn) {
		return false
	}
	for _, k := range st.Keys {
		if !validHostKeyType(k.Type) || k.New == "" {
			return false
		}
	}
	return true
}

type sshRestoreUndo struct {
	st   sshRestoreState
	left []string
}

func (u *sshRestoreUndo) commands() []Command {
	var cmds []Command
	if len(u.st.Keys) > 0 {
		cmds = append(cmds, keysCommand(keysBack, u.st.ID, u.st.Keys, recordedStateLabel))
	}
	if u.st.File != nil {
		if back, err := restoreCommand(*u.st.File); err == nil {
			cmds = append(cmds, back)
		}
	}
	cmds = append(cmds, loadSSH(u.st.Unit))
	if u.st.ID != "" {
		cmds = append(cmds, keysCommand(keysForget, u.st.ID, nil, ""))
	}
	return cmds
}

// capture drops what somebody changed since, so that it does not hold back the rest, and what the change did not reach.
func (u *sshRestoreUndo) capture(context.Context) (json.RawMessage, error) {
	prev, err := json.Marshal(u.st)
	if err != nil {
		return nil, err
	}
	if f := u.st.File; f != nil && !f.unchanged() {
		if f.Left || f.Existed || f.After == nil || f.After.Exists {
			u.left = append(u.left, SSHRestoredDropIn)
		}
		u.st.File = nil
	}
	var back []keptKey
	for _, k := range u.st.Keys {
		switch ours, done := u.keyOf(k); {
		case done:
		case !ours:
			u.left = append(u.left, "the "+k.Type+" key of this server")
		default:
			back = append(back, k)
		}
	}
	u.st.Keys = back
	return prev, nil
}

// keyOf says whether the key here is still that of the change or of before it, and whether it is that of before for good:
// never replaced, or back already.
func (u *sshRestoreUndo) keyOf(k keptKey) (ours, done bool) {
	here, err := readHereKey(k.Type)
	if err != nil {
		return false, false
	}
	_, kept := os.Lstat(previousKeysPath(u.st.ID) + "/" + hostKeyName(k.Type))
	lost := k.Private != nil && kept != nil
	return !lost && (here.fingerprint == k.New || here.fingerprint == k.Old), lost && here.fingerprint == k.Old
}

func (u *sshRestoreUndo) check(context.Context) error {
	for _, k := range u.st.Keys {
		here, err := readHereKey(k.Type)
		if err != nil {
			return err
		}
		if here.fingerprint != k.Old || !sameRights(here.private, k.Private) || !sameRights(here.public, k.Public) {
			return fmt.Errorf("the %s key of this server is not the previous one", k.Type)
		}
	}
	return nil
}
