package filecheck

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// accountFiles are the lists of accounts and groups. A package adds a line for an account of its service.
var accountFiles = []string{"/etc/passwd", "/etc/group", "/etc/shadow", "/etc/gshadow"}

// readAccounts keeps the lines of the account files by name, to tell later what was added. The lines of the files with
// passwords are kept as checksums. The content has to be the one that went into the stored state; for a file that is open,
// the lines from before stay.
func readAccounts(h Host, before *known, contentOf func(path string) string, open map[string]*change) map[string]map[string]string {
	out := map[string]map[string]string{}
	for _, file := range accountFiles {
		if open[file] != nil {
			out[file] = before.Accounts[file]
		} else if data, ok := h.small(file, contentOf(file)); ok {
			out[file] = accountLines(file, data)
		}
	}
	return out
}

func accountLines(file string, data []byte) map[string]string {
	out := map[string]string{}
	for line := range strings.Lines(string(data)) {
		line = strings.TrimSuffix(line, "\n")
		name, _, _ := strings.Cut(line, ":")
		if strings.HasSuffix(file, "shadow") {
			sum := sha256.Sum256([]byte(line))
			line = hex.EncodeToString(sum[:])
		}
		out[name] += line
	}
	return out
}

// accountJudge holds the new accounts and groups that packages which came or changed since made for their services.
type accountJudge struct {
	users, groups map[string]bool
	// scripts is what the packages do when they are installed.
	scripts string
}

// powerfulGroups give their members rights that a service does not need.
var powerfulGroups = []string{"root", "sudo", "wheel", "admin", "docker", "podman", "lxd", "incus", "disk", "shadow", "kmem", "libvirt", "adm", "staff", "qhost"}

// account explains an account file to which packages only added accounts that nobody can log in with. Each has to be named by
// the installation script or the sysusers file of a package that came or changed since. A line that is gone or that says
// something else is never explained.
func (j *judge) account(_ context.Context, c *change, now Now) bool {
	before := j.known.Accounts[c.path]
	if c.kind != Changed || before == nil || !slices.Contains(accountFiles, c.path) || !c.asSeen(now) || !j.safeRights(c, now, nil) {
		return false
	}
	data, ok := j.host.small(c.path, c.is.sha256)
	if !ok {
		return false
	}
	lines := accountLines(c.path, data)
	for name := range before {
		if _, ok := lines[name]; !ok {
			return false
		}
	}
	for line := range strings.Lines(string(data)) {
		f := strings.Split(strings.TrimSuffix(line, "\n"), ":")
		old, had := before[f[0]]
		if had && old == lines[f[0]] {
			continue
		}
		if !j.services().brought(c.path, f, had, old) {
			return false
		}
	}
	return true
}

// serviceAccounts reads the new accounts and groups from the host.
func (j *judge) serviceAccounts(ctx context.Context) *accountJudge {
	a := &accountJudge{users: map[string]bool{}, groups: map[string]bool{}}
	moved := j.movedPackages()
	if j.host.Scripts != nil {
		scripts, _ := j.host.Scripts(ctx, moved)
		a.scripts = string(scripts)
	}
	for _, p := range slices.Sorted(maps.Keys(j.in.Files)) {
		if strings.HasPrefix(p, "/usr/lib/sysusers.d/") && j.moved(p) {
			data, _ := j.host.small(p, "")
			a.scripts += "\n" + string(data)
		}
	}
	// The accounts first, because the groups ask who their new members are.
	for _, file := range accountFiles[:2] {
		data, _ := j.host.small(file, "")
		for line := range strings.Lines(string(data)) {
			line = strings.TrimSuffix(line, "\n")
			f := strings.Split(line, ":")
			old, had := j.known.Accounts[file][f[0]]
			if had && old == line || !a.brought(file, f, had, old) {
				continue
			}
			if file == "/etc/passwd" {
				a.users[f[0]] = true
			} else {
				a.groups[f[0]] = true
			}
		}
	}
	return a
}

// locked reports whether nobody can log in or join with the password.
func locked(password string) bool {
	return strings.HasPrefix(password, "!") || strings.HasPrefix(password, "*")
}

// brought judges one line that is new or, with had, not as old.
func (a *accountJudge) brought(file string, f []string, had bool, old string) bool {
	switch {
	case file == "/etc/passwd" && len(f) == 7 && !had:
		return a.isService(f)
	case file == "/etc/shadow" && len(f) == 9 && !had:
		return a.users[f[0]] && locked(f[1])
	case file == "/etc/gshadow" && len(f) == 4:
		return a.groups[f[0]] && (had || locked(f[1]))
	case file == "/etc/group" && len(f) == 4:
		return a.broughtGroup(f, had, old)
	}
	return false
}

func (a *accountJudge) isService(f []string) bool {
	return f[1] == "x" && serviceID(f[2]) && serviceID(f[3]) && noLogin(f[6]) && a.named(f[0])
}

func (a *accountJudge) broughtGroup(f []string, had bool, old string) bool {
	if !had {
		return serviceID(f[2]) && (f[1] == "x" || locked(f[1])) && a.named(f[0]) && a.onlyNew(f[3], "")
	}
	o := strings.Split(old, ":")
	return len(o) == 4 && slices.Equal(o[:3], f[:3]) && !slices.Contains(powerfulGroups, f[0]) && a.onlyNew(f[3], o[3])
}

// onlyNew reports whether the members are those from before with nobody but new accounts of services added.
func (a *accountJudge) onlyNew(members, before string) bool {
	had := strings.Split(before, ",")
	for _, m := range strings.Split(members, ",") {
		if m != "" && !slices.Contains(had, m) && !a.users[m] {
			return false
		}
	}
	for _, m := range had {
		if m != "" && !slices.Contains(strings.Split(members, ","), m) {
			return false
		}
	}
	return true
}

func (a *accountJudge) named(name string) bool {
	word, err := regexp.Compile(`(?:^|[^A-Za-z0-9_-])` + regexp.QuoteMeta(name) + `(?:$|[^A-Za-z0-9_-])`)
	return err == nil && name != "" && word.MatchString(a.scripts)
}

// noLogin reports whether the shell of an account lets nobody in.
func noLogin(shell string) bool {
	return strings.HasSuffix(shell, "/nologin") || strings.HasSuffix(shell, "/false")
}

// serviceID accepts the numbers of accounts and groups of services, and never 0.
func serviceID(s string) bool { n := number(s); return n > 0 && n < 1000 || n == 65534 }

func number(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return -1
	}
	return n
}
