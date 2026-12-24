package hostchange

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

// ActionBackupRestoreSSH takes SSH settings and the SSH keys of an old server over: <target> <snapshot> <entry>..., each
// entry RestoreSSHKeys or RestoreSSHSetting with the name of a setting. All of them are one change, which the root helper
// takes back unless a new login confirms it.
const ActionBackupRestoreSSH = "backup.restore-ssh"

const (
	// RestoreSSHKeys is the entry of the keys of the server, RestoreSSHSetting starts that of a setting.
	RestoreSSHKeys    = "host-keys"
	RestoreSSHSetting = "setting:"
	// SSHRestoredDropIn holds only settings that no other file here sets.
	SSHRestoredDropIn = "/etc/ssh/sshd_config.d/99-qhost-restored.conf"
	// RestoreSSHRevertAfter is the deadline of the change unless --revert-after sets another.
	RestoreSSHRevertAfter = 10 * time.Minute

	restoreGroupSSHKeys    = "SSH keys of the server"
	restoreGroupSSHSetting = "SSH setting"
	restoredSSHHead        = "# Written by qhost: SSH settings of the old server. Remove this file and reload ssh to go back.\n"
	// maxSSHFiles bounds the files that a snapshot may have in sshd_config.d.
	maxSSHFiles = 100
)

// oldSSH is what a snapshot holds of the SSH server: its settings and its key files by name. All of it is foreign.
type oldSSH struct {
	found    bool
	settings sshSettings
	keys     map[string][]byte
	// others are names of further key files.
	others []string
}

var (
	sshConfFile = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@+-]{0,100}$`)
	sshKeyFile  = regexp.MustCompile(`^ssh_host_[A-Za-z0-9_-]{1,60}_key$`)
	sshName     = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]{0,63}$`)
)

// oldSSHNames are the plain files of the SSH server in a snapshot: whether sshd_config is one, the files of
// sshd_config.d and the private keys.
type oldSSHNames struct {
	main       bool
	drop, keys []string
}

func listOldSSH(ctx context.Context, name string, t backuptarget.Target, snapshot string) (oldSSHNames, error) {
	var n oldSSHNames
	err := walkSnapshot(ctx, name, t, snapshot, []string{sshDir}, func(e snapshotEntry) {
		base := path.Base(e.Path)
		switch dir := path.Dir(e.Path); {
		case !e.File: // a link could lead anywhere
		case e.Path == sshConfig:
			n.main = true
		case dir == sshDropInDir && sshConfFile.MatchString(base):
			n.drop = append(n.drop, base)
		case dir == sshDir && sshKeyFile.MatchString(base):
			n.keys = append(n.keys, base)
		}
	})
	slices.Sort(n.drop)
	if len(n.drop) > maxSSHFiles || len(n.keys) > maxSSHFiles {
		return n, errTooManySSHSettings
	}
	return n, err
}

func readOldSSH(ctx context.Context, name string, t backuptarget.Target, snapshot string) (oldSSH, error) {
	var old oldSSH
	n, err := listOldSSH(ctx, name, t, snapshot)
	if err != nil || !n.main && len(n.keys) == 0 {
		return old, err
	}
	old.found = true
	var wanted []string
	if n.main {
		wanted = append(wanted, path.Base(sshConfig))
	}
	for _, t := range hostKeyTypes {
		if i := slices.Index(n.keys, hostKeyName(t.name)); i >= 0 {
			wanted, n.keys = append(wanted, n.keys[i], n.keys[i]+".pub"), slices.Delete(n.keys, i, i+1)
		}
	}
	old.others = n.keys
	if old.keys, err = snapshotFolder(ctx, name, t, snapshot, sshDir, wanted...); err != nil {
		return old, err
	}
	var files map[string][]byte
	if len(n.drop) > 0 {
		if files, err = snapshotFolder(ctx, name, t, snapshot, sshDropInDir, n.drop...); err != nil {
			return old, err
		}
	}
	old.settings, err = readSSHSettings(string(old.keys[path.Base(sshConfig)]), oldSSHFiles(n.drop, files))
	return old, err
}

// oldSSHFiles finds only the files of sshd_config.d. names is sorted.
func oldSSHFiles(names []string, files map[string][]byte) sshFiles {
	return func(pattern string) ([]string, bool) {
		if path.Dir(pattern) != sshDropInDir {
			return nil, false
		}
		var out []string
		for _, f := range names {
			if ok, _ := path.Match(path.Base(pattern), f); ok {
				out = append(out, string(files[f]))
			}
		}
		return out, true
	}
}

// settingsHere reads the configuration of this server.
func (h SSHHost) settingsHere() (sshSettings, error) {
	conf, err := os.ReadFile(h.Root + sshConfig)
	if err != nil {
		return sshSettings{}, Refusef("%s cannot be read: %v", sshConfig, err)
	}
	s, err := readSSHSettings(string(conf), func(pattern string) ([]string, bool) {
		found, _ := filepath.Glob(h.Root + pattern)
		var out []string
		for _, f := range found {
			data, err := os.ReadFile(f)
			if err != nil {
				return out, false
			}
			out = append(out, string(data))
		}
		return out, true
	})
	if err != nil || len(s.outside) > 0 {
		return s, Refusef("qhost cannot read all files of the SSH configuration of this server, so it cannot tell what they set")
	}
	return s, nil
}

// effective are the settings in force, with those of extra in front as sshd takes them from its command line. It reads
// the files, so it shows a configuration before SSH loads it.
func (h SSHHost) effective(ctx context.Context, extra ...sshSetting) (sshEffective, error) {
	args := []string{"-T"}
	for _, s := range extra {
		args = append(args, "-o", s.name+"="+s.value)
	}
	out, err := h.Env.Run(ctx, "sshd", args...)
	e := parseSSHEffective(out)
	if err == nil && len(e["port"]) == 0 {
		err = errors.New("sshd -T names no port")
	}
	return e, err
}

// sshRestoreView is what a snapshot means for the SSH server here.
type sshRestoreView struct {
	checks   []RestoreCheck
	settings map[string]sshSetting
	keys     oldHostKeys
	before   sshEffective
}

// CheckRestoreSSH says what a restore does with each SSH setting and the SSH keys of a snapshot of a backup target. It
// decrypts the key of the target, so only root may call it, and it changes nothing.
func CheckRestoreSSH(ctx context.Context, target, snapshot string) ([]RestoreCheck, error) {
	name, t, snapshot, err := restoreSource(ActionBackupRestoreSSH, []string{target, snapshot})
	if err != nil {
		return nil, err
	}
	v, err := DefaultSSHHost().restoreView(ctx, name, t, snapshot)
	return v.checks, err
}

func (h SSHHost) restoreView(ctx context.Context, name string, t backuptarget.Target, snapshot string) (sshRestoreView, error) {
	v := sshRestoreView{settings: map[string]sshSetting{}}
	old, err := readOldSSH(ctx, name, t, snapshot)
	if err != nil {
		return v, err
	}
	if !old.found {
		v.checks = []RestoreCheck{{ID: "ssh", Kind: ServiceGroupInfo, Problem: "the snapshot holds no SSH server"}}
		return v, nil
	}
	if v.before, err = h.effective(ctx); err != nil {
		return v, Refusef("the settings of the SSH server cannot be read with sshd -T")
	}
	here, err := h.settingsHere()
	if err != nil {
		return v, err
	}
	keys, err := compareHostKeys(old.keys, v.before["hostkey"])
	if v.keys = keys; err != nil { // such as a link here, which holds back the keys only
		v.keys = oldHostKeys{notes: []string{err.Error()}}
	}
	v.checks = append(v.checks, v.keys.check(old.others))
	for i, s := range old.settings.winning() {
		c, clean := h.checkSetting(ctx, s, here, v.before)
		if !sshName.MatchString(s.name) {
			c.ID, c.Problem = fmt.Sprintf("old-line-%d", i+1), "it is no setting of SSH"
		}
		v.checks, v.settings[c.ID] = append(v.checks, c), clean
	}
	for i, m := range old.settings.matches {
		v.checks = append(v.checks, RestoreCheck{ID: fmt.Sprintf("old-match-%d", i+1), Kind: ServiceGroupInfo, Name: "Match " + m,
			Problem: "its settings held for some logins only, by names and addresses of the old server"})
	}
	for i, p := range old.settings.outside {
		v.checks = append(v.checks, RestoreCheck{ID: fmt.Sprintf("old-include-%d", i+1), Kind: ServiceGroupInfo, Name: "Include " + p,
			Problem: "Qatlas Host reads only sshd_config and the files in sshd_config.d"})
	}
	return v, nil
}

// checkSetting judges one setting of the old server. Only a value that its rule wrote reaches sshd.
func (h SSHHost) checkSetting(ctx context.Context, s sshSetting, here sshSettings, before sshEffective) (RestoreCheck, sshSetting) {
	c := RestoreCheck{ID: RestoreSSHSetting + s.name, Kind: restoreGroupSSHSetting, Name: s.name + " " + s.value}
	name, rule, ok := sshRuleOf(s.name)
	if !ok {
		if c.Present = before.holds(s.name, s.value); !c.Present {
			c.Problem = neverRestored(s.name)
		}
		return c, sshSetting{}
	}
	c.ID = RestoreSSHSetting + name
	value, off, problem := rule.judge(s.value)
	if problem != "" {
		c.Problem = problem
		return c, sshSetting{}
	}
	clean := sshSetting{name, value}
	after, err := h.effective(ctx, clean)
	if err != nil {
		c.Problem = "SSH of this server does not know it or not this value"
		return c, sshSetting{}
	}
	mine, set := here.sets(name)
	switch differs := before.differs(after); {
	case len(differs) == 0:
		c.Present = true
	case set:
		c.Problem = "this server sets it itself to " + mine + ", which stays"
	case !slices.Equal(differs, []string{strings.ToLower(name)}):
		c.Problem = "it would change other settings of this server too"
	case off != "":
		c.Off, c.Notes = true, []string{off}
	default:
		c.Notes = []string{"here it is " + strings.Join(before[strings.ToLower(name)], " ")}
	}
	return c, clean
}

// check is the entry of the keys.
func (k oldHostKeys) check(others []string) RestoreCheck {
	c := RestoreCheck{ID: RestoreSSHKeys, Kind: restoreGroupSSHKeys, Name: "SSH keys of the server", Present: len(k.take) == 0 && k.same}
	notes := slices.Clone(k.notes)
	for _, o := range others {
		notes = append(notes, o+" is left out: a type that this step does not take over")
	}
	switch {
	case len(k.take) == 0:
		if c.Notes = notes; !k.same {
			c.Problem = strings.Join(append([]string{"the snapshot has no SSH key that fits here"}, notes...), "; ")
		}
	default:
		c.Notes = append([]string{"take them over only when the old server is off for good and no attacker ever had access to it, else leave them out with --skip " + RestoreSSHKeys,
			"clients that know the old server do not warn then, clients that know the present key of this server warn once",
			"an open invitation for a control station names the present key, so invite again afterwards"}, notes...)
	}
	return c
}

// sshRestoreState is the journaled state. The previous private keys are not in it but in the kept folder of the entry ID.
type sshRestoreState struct {
	Unit string     `json:"unit"`
	File *fileState `json:"file,omitempty"`
	ID   string     `json:"id,omitempty"`
	Keys []keptKey  `json:"keys,omitempty"`
}

// sshRestoreChange is one run: Capture fills in what the snapshot and the host are, Resolve turns it into commands.
type sshRestoreChange struct {
	h       SSHHost
	entries []string
	st      sshRestoreState
	keys    []hostKey
	content []byte
	want    sshEffective
}

func parseSSHEntries(args []string) error {
	if len(args) == 0 || len(args) > len(sshRules)+1 {
		return Argf("name %s or settings as %s<name>", RestoreSSHKeys, RestoreSSHSetting)
	}
	for i, a := range args {
		name, setting := strings.CutPrefix(a, RestoreSSHSetting)
		_, known := sshRules[name]
		if slices.Contains(args[:i], a) || a != RestoreSSHKeys && !(setting && known) {
			return Argf("%q is nothing of SSH that comes from a snapshot, or it is named twice", a)
		}
	}
	return nil
}

func (h SSHHost) planRestore(args []string, _ []byte) (Plan, error) {
	name, t, snapshot, err := restoreSource(ActionBackupRestoreSSH, args)
	if err != nil {
		return Plan{}, err
	}
	if err := parseSSHEntries(args[2:]); err != nil {
		return Plan{}, err
	}
	c := &sshRestoreChange{h: h, entries: args[2:]}
	return Plan{
		Sentence: c.sentence(snapshot, name, t),
		Commands: c.preview(),
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			if err := requireListedTarget(name); err != nil {
				return nil, err
			}
			view, err := h.restoreView(ctx, name, t, snapshot)
			if err != nil {
				return nil, err
			}
			return c.capture(ctx, view)
		},
		Resolve:      func(context.Context) ([]Command, error) { return c.commands(), nil },
		Seal:         func(context.Context) (json.RawMessage, error) { return c.seal() },
		Check:        c.check,
		Notice:       c.notice,
		PartialSteps: true,
		RevertAfter:  RestoreSSHRevertAfter,
	}, nil
}
