package oldaccounts

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"syscall"
)

// Host is this server.
type Host struct {
	// Root is put before every path; "/" is the real server.
	Root string
	// Owner is the number the folders above a new home must belong to; 0 on the real server.
	Owner uint32
	// AdminGroup is the group of the administrators here.
	AdminGroup string
}

// Read reads the account databases of this server. Only root can read the passwords.
func (h Host) Read() (Databases, error) {
	var f Files
	for _, x := range []struct {
		name string
		to   *[]byte
		must bool
	}{{"passwd", &f.Passwd, true}, {"group", &f.Group, true}, {"shadow", &f.Shadow, true}, {"gshadow", &f.GShadow, false},
		{"subuid", &f.SubUID, false}, {"subgid", &f.SubGID, false}} {
		data, err := os.ReadFile(h.at("/etc/" + x.name))
		if err != nil && (x.must || !errors.Is(err, fs.ErrNotExist)) {
			return Databases{}, err
		}
		*x.to = data
	}
	return Parse(f), nil
}

func (h Host) at(p string) string { return path.Join(h.Root, p) }

const (
	noHome    = "/nonexistent"
	noLogin   = "/usr/sbin/nologin"
	bash      = "/bin/bash"
	bourne    = "/bin/sh"
	minParts  = 2 // of a home, below / and not a folder of the system itself
	minInVar  = 3
	maxString = 200
)

// systemFolders never hold the home of an account that a restore creates, in themselves or below.
var systemFolders = []string{"/etc", "/usr", "/boot", "/proc", "/sys", "/dev", "/run", "/root", "/bin", "/sbin", "/lib", "/lib32", "/lib64",
	"/libx32", "/tmp", "/var/run", "/var/lock", "/var/tmp", "/var/log", "/var/cache", "/var/spool", "/var/mail", "/var/backups",
	"/var/lib/docker", "/var/lib/containerd", "/var/lib/qhost", "/var/lib/qhost-host", "/var/lib/qhost-deploy"}

func under(folder, p string) bool { return p == folder || strings.HasPrefix(p, folder+"/") }

// homeProblem says why no account is created with this home; others are the homes of all other accounts of both servers.
func homeProblem(home string, others []string) string {
	parts := strings.Count(home, "/")
	switch {
	case home == noHome:
		return ""
	case !path.IsAbs(home) || path.Clean(home) != home || !printable(home) || len(home) > maxString:
		return "its home is no clean absolute path"
	case parts < minParts || under("/var", home) && parts < minInVar ||
		slices.ContainsFunc(systemFolders, func(f string) bool { return under(f, home) }):
		return "its home " + home + " is a folder of the system"
	case slices.ContainsFunc(others, func(o string) bool { return under(home, o) }):
		return "its home " + home + " is or holds the home of another account"
	}
	return ""
}

// newHome says whether the home is created with the account, and else why not. A folder that is there keeps its owner,
// and a home is only created in folders that nobody but root can change, since root would follow a link in them.
func (h Host) newHome(home string) (create bool, note string) {
	if home == noHome {
		return false, ""
	}
	if _, err := os.Lstat(h.at(home)); !errors.Is(err, fs.ErrNotExist) {
		return false, home + " is there already and keeps its owner"
	}
	for dir := path.Dir(home); ; dir = path.Dir(dir) {
		fi, err := os.Lstat(h.at(dir))
		if err != nil || !fi.IsDir() {
			return false, "its home is not created, " + dir + " is missing or no folder"
		}
		if st, ok := fi.Sys().(*syscall.Stat_t); !ok || st.Uid != h.Owner || fi.Mode().Perm()&0o022 != 0 {
			return false, "its home is not created, others than root can change " + dir
		}
		if dir == "/" {
			return true, ""
		}
	}
}

// interactive are the shells for people. Any other shell limits what the account may do, so it never becomes one of these.
var interactive = []string{"sh", "bash", "dash", "zsh", "fish", "ksh", "mksh", "tcsh", "csh", "ash"}

// shell is the login shell the account gets here: the old one where this server has it.
func (h Host) shell(old string) (shell, note string) {
	if old == "" {
		old = bourne
	}
	base := path.Base(old)
	if base == "nologin" || base == "false" {
		if slices.Contains([]string{"/usr/sbin", "/sbin", "/usr/bin", "/bin"}, path.Dir(old)) && h.runs(old) {
			return old, ""
		}
		return noLogin, ""
	}
	if h.loginShell(old) {
		return old, ""
	}
	if !printable(old) || len(old) > maxString {
		old = "its shell"
	}
	switch {
	case !slices.Contains(interactive, base):
		return noLogin, fmt.Sprintf("%s is no login shell here, it cannot log in until you give it one", old)
	case h.runs(bash):
		return bash, old + " is no login shell here, it gets " + bash
	}
	return bourne, old + " is no login shell here, it gets " + bourne
}

// loginShell reports a shell that /etc/shells lists and that is there.
func (h Host) loginShell(p string) bool {
	data, _ := os.ReadFile(h.at("/etc/shells"))
	return path.IsAbs(p) && slices.Contains(strings.Fields(string(data)), p) && h.runs(p)
}

func (h Host) runs(p string) bool {
	fi, err := os.Stat(h.at(p))
	return err == nil && fi.Mode().IsRegular() && fi.Mode().Perm()&0o111 != 0
}

// sudoers are the words that the rules of sudo here give rights to, those of its user aliases included: names, numbers as
// #<number> and groups as %<name>. A word too many only shows a right that is none.
func (h Host) sudoers() map[string]bool {
	files := []string{"/etc/sudoers"}
	entries, _ := os.ReadDir(h.at("/etc/sudoers.d"))
	for _, e := range entries {
		files = append(files, "/etc/sudoers.d/"+e.Name())
	}
	out := map[string]bool{}
	for _, f := range files {
		data, _ := os.ReadFile(h.at(f))
		for _, line := range strings.Split(string(data), "\n") {
			words, _, _ := strings.Cut(line, "=")
			who := strings.FieldsFunc(words, func(r rune) bool { return strings.ContainsRune(" \t,", r) })
			switch {
			case len(who) == 0:
			case who[0] == "User_Alias":
				who = strings.FieldsFunc(line, func(r rune) bool { return strings.ContainsRune(" \t,=:", r) })
			default:
				who = who[:len(who)-1] // the last word names the servers of the rule
			}
			for _, w := range who {
				out[w] = true
			}
		}
	}
	return out
}
