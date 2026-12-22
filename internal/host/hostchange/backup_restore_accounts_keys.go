package hostchange

import (
	"context"
	"errors"
	"os"
	"path"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/oldaccounts"
)

// The old SSH keys of an account. They let in whoever holds them, so a restore adds them only when a person asks for it.

// KeyCheck says what a restore does with the authorized_keys of an account of the snapshot: Status is empty when its
// keys can be added, else RestorePresent or RestoreSkipped with the Reason.
type KeyCheck struct {
	Name, Status, Reason string
	// Keys are the keys that are not here yet, as "<type> <fingerprint> [comment]".
	Keys  []string
	lines []string
}

// setupAdmins are the accounts whose keys a restore never touches: the administrator of the first setup, or every
// administrator here when that one cannot be told.
type setupAdmins struct {
	setup string
	all   []string
}

// readRestoreUsers reads the accounts of this server with what only root can read; tests replace it.
var readRestoreUsers = func() ([]hostadmin.User, error) {
	h := hostadmin.NewHost(true)
	for _, p := range []*string{&h.PasswdPath, &h.GroupPath, &h.ShadowPath} {
		*p = path.Join(restoreRoot, *p)
	}
	return h.Users()
}

// readSetupAdmins tells the administrator as the first setup does: the account that is a complete one. The first setup
// takes the first of several, which could be one of the old server by now, so several count as not told.
func readSetupAdmins() (setupAdmins, error) {
	users, err := readRestoreUsers()
	if err != nil {
		return setupAdmins{}, err
	}
	var complete, all []string
	for _, u := range users {
		if u.CompleteAdmin() {
			complete = append(complete, u.Name)
		}
		if u.Admin {
			all = append(all, u.Name)
		}
	}
	if len(complete) == 1 {
		return setupAdmins{setup: complete[0]}, nil
	}
	return setupAdmins{all: all}, nil
}

// untouched says why the keys of the account stay as they are, empty when they may be added to.
func (s setupAdmins) untouched(name string) string {
	switch {
	case name == s.setup:
		return "the administrator of the first setup stays as it is: add a key with user.add-key if you want one"
	case slices.Contains(s.all, name):
		return "which administrator the first setup made cannot be told, so all of them stay as they are: add a key with user.add-key if you want one"
	}
	return ""
}

// checkKeys reads the old keys of an account; nil when the snapshot has none.
func (r *accountRestore) checkKeys(ctx context.Context, a oldaccounts.AccountPlan) (*KeyCheck, error) {
	k := &KeyCheck{Name: a.Name, Status: RestoreSkipped}
	dir := path.Join(a.Home, ".ssh")
	if checkRestorePath(dir) != nil || a.Home == "/" {
		return nil, nil
	}
	if a.Here {
		if k.Reason = r.admins.untouched(a.Name); k.Reason != "" {
			return k, nil
		}
	}
	// shortcut: two runs of the tool for each account, read all folders at once when servers with many accounts show up.
	files, err := snapshotFolder(ctx, r.name, r.target, r.snapshot, dir, "authorized_keys")
	if errors.Is(err, ErrSourceTooLarge) {
		k.Reason = "the file of its keys is too large"
		return k, nil
	}
	if err != nil {
		return nil, err
	}
	old, foreign := oldKeys(files["authorized_keys"])
	if len(old)+foreign == 0 {
		return nil, nil
	}
	none := len(old) == 0
	if a.Here {
		mine, err := readKeyLines(r.account(a.Name, a.Number))
		if err != nil {
			k.Reason = "its keys here cannot be read safely: " + err.Error()
			return k, nil
		}
		old = slices.DeleteFunc(old, func(o oldKey) bool { return hasFingerprint(mine, o.fingerprint) })
	}
	for _, o := range old {
		k.Keys, k.lines = append(k.Keys, o.text), append(k.lines, o.raw)
	}
	switch {
	case len(old) > 0:
		k.Status = ""
	case none:
		k.Reason = "no line of the file is a key"
	default:
		k.Status = RestorePresent
	}
	if foreign > 0 && len(old) > 0 {
		k.Reason = "some lines of the file are no keys and are left out"
	}
	return k, nil
}

// restoreAccount is the account of a built-in step that touches the home; tests replace it.
var restoreAccount = func(a hostadmin.Account) hostadmin.Account { return a }

func (r *accountRestore) account(name string, uid int) hostadmin.Account {
	here, err := r.host.Read()
	if a := here.Account(name); err == nil && a != nil && a.UID == uid && uid > 0 {
		return restoreAccount(hostadmin.Account{UID: a.UID, GID: a.GID, Home: path.Join(restoreRoot, a.Home)})
	}
	return hostadmin.Account{}
}

type oldKey struct {
	keyLine
	text string
}

// oldKeys are the keys of a foreign authorized_keys, each once and with its options, which can limit what the key may
// do. foreign counts the lines that are neither a key nor a comment.
func oldKeys(data []byte) (keys []oldKey, foreign int) {
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		pub, comment, options, _, err := ssh.ParseAuthorizedKey([]byte(line))
		if err != nil || strings.ContainsFunc(line, func(r rune) bool { return r != '\t' && !unicode.IsPrint(r) }) {
			foreign++
			continue
		}
		k := oldKey{keyLine: keyLine{raw: line, fingerprint: ssh.FingerprintSHA256(pub)}}
		if slices.ContainsFunc(keys, func(o oldKey) bool { return o.fingerprint == k.fingerprint }) {
			continue
		}
		k.text = strings.TrimSpace(pub.Type() + " " + k.fingerprint + " " + comment)
		if len(options) > 0 {
			k.text += " (with options)"
		}
		keys = append(keys, k)
	}
	return keys, foreign
}

// keys adds the old keys of an account to those it has here, through the open folders of its home, so no link in it is
// followed.
func (r *accountRestore) keys(ctx context.Context, name string) error {
	id := RestoreKeysPrefix + name
	plan, err := r.host.Plan(r.old)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(plan.Accounts, func(a oldaccounts.AccountPlan) bool { return a.Name == name && a.Own() })
	if i < 0 || !plan.Accounts[i].Here {
		r.done(id, RestoreSkipped, "the account is not here")
		return nil
	}
	a := plan.Accounts[i]
	k, err := r.checkKeys(ctx, a)
	switch {
	case err != nil:
		return err
	case k == nil:
		r.done(id, RestoreSkipped, "the snapshot holds no keys of it")
	case k.Status != "":
		r.done(id, k.Status, k.Reason)
	default:
		account := r.account(name, a.Number)
		_, missing := os.Lstat(path.Join(account.Home, ".ssh"))
		if err := addKeyLines(account, []byte(strings.Join(k.lines, "\n")+"\n")); err != nil {
			r.done(id, RestoreSkipped, "not added: "+err.Error())
			return nil
		}
		if err := settleKeys(ctx, account.Home, missing != nil); err != nil {
			r.done(id, RestoreSkipped, "added, but sshd may not read them until their SELinux label is set with restorecon: "+err.Error())
			return nil
		}
		r.done(id, RestoreApplied, k.Reason)
	}
	return nil
}

// settleKeys gives the key file in home, or the whole folder that was made for it, the types of the policy, without
// which sshd cannot read the keys under SELinux.
func settleKeys(ctx context.Context, home string, newFolder bool) error {
	p := path.Join(home, ".ssh")
	if !newFolder {
		p = path.Join(p, "authorized_keys")
	}
	label, err := restoreLabels.PlaceLabel(p)
	if err != nil {
		return err
	}
	return restoreLabels.SettleTree(ctx, p, label)
}
