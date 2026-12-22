package hostchange

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
)

// accountWorld is an invented server and snapshot whose account databases are files below a temporary folder. The fake
// programs change these files as the real ones do.
type accountWorld struct {
	*restoreWorld
	t *testing.T
	// keys are the accounts that have an SSH key here.
	keys map[string]bool
	// fail makes the program that starts this way end with an error, after it did its work when after is set.
	fail  string
	after bool
	// autoRange is what useradd gives a new account by itself in subuid and subgid.
	autoRange string
	secrets   []string
}

func newAccountWorld(t *testing.T) *accountWorld {
	t.Helper()
	w := &accountWorld{restoreWorld: newRestoreWorld(t), t: t, keys: map[string]bool{"setup": true}}
	oldRun, oldOwner, oldUsers, oldAccount := restoreAccountRun, restoreOwner, readRestoreUsers, restoreAccount
	t.Cleanup(func() {
		restoreAccountRun, restoreOwner, readRestoreUsers, restoreAccount = oldRun, oldOwner, oldUsers, oldAccount
	})
	restoreAccountRun, restoreOwner = w.account, uint32(os.Getuid())
	readRestoreUsers = func() ([]hostadmin.User, error) {
		users, err := oldUsers()
		for i := range users {
			if w.keys[users[i].Name] {
				users[i].SSHKeys = []hostadmin.SSHKey{{Type: "ssh-ed25519"}}
			}
		}
		return users, err
	}
	restoreAccount = func(a hostadmin.Account) hostadmin.Account {
		a.UID, a.GID = os.Getuid(), os.Getgid()
		return a
	}
	w.write(t, "/etc/passwd", "root:x:0:0:root:/root:/bin/bash\nwww-data:x:33:33::/var/www:/usr/sbin/nologin\npostgres:x:105:112::/var/lib/postgresql:/bin/bash\n"+
		"setup:x:1001:1001:Setup:/home/setup:/bin/bash\nshared:x:1500:1500::/home/shared:/bin/bash\n")
	w.write(t, "/etc/group", "root:x:0:\nwww-data:x:33:\npostgres:x:112:\nsudo:x:27:setup\ndocker:x:999:\nsetup:x:1001:\nshared:x:1500:\n")
	w.write(t, "/etc/shadow", "root:*:1:0:99999:7:::\nsetup:"+demoHash(t)+":1:0:99999:7:::\nshared:"+demoHash(t)+":1:0:99999:7:::\n")
	w.write(t, "/etc/subuid", "setup:100000:65536\n")
	w.write(t, "/etc/subgid", "setup:100000:65536\n")
	w.write(t, "/etc/shells", "/bin/sh\n/bin/bash\n")
	for _, p := range []string{"/bin/bash", "/bin/sh", "/usr/sbin/nologin"} {
		w.write(t, p, "")
		if err := os.Chmod(path.Join(w.root, p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Whatever the umask of the test: a home is only created below folders of root alone.
	for _, d := range []string{"/", "/home"} {
		if err := errors.Join(os.MkdirAll(path.Join(w.root, d), 0o755), os.Chmod(path.Join(w.root, d), 0o755)); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{"/home/setup", "/home/shared"} {
		if err := os.MkdirAll(path.Join(w.root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return w
}

// demoHash is a hash of the right form that belongs to no password, made anew for each test.
func demoHash(t *testing.T) string {
	t.Helper()
	k := newDemoKey(t, "")
	body := strings.NewReplacer("+", ".", "=", "", " ", "").Replace(k.blob + k.blob)
	return "$6$" + body[30:46] + "$" + body[len(body)-86:]
}

func (w *accountWorld) read(p string) string {
	data, _ := hostFile(p)
	return string(data)
}

// old puts the account databases of the old server into the snapshot.
func (w *accountWorld) old(passwd, group, shadow, subuid string) {
	for p, s := range map[string]string{"passwd": passwd, "group": group, "shadow": shadow, "subuid": subuid, "subgid": subuid, "gshadow": ""} {
		w.snapshot["/etc/"+p] = s
	}
}

// edit rewrites the line of name in a file; a nil change drops it.
func (w *accountWorld) edit(file, name string, change func(f []string)) {
	var out []string
	for _, line := range strings.Split(strings.TrimSuffix(w.read(file), "\n"), "\n") {
		f := strings.Split(line, ":")
		if f[0] == name {
			if change == nil {
				continue
			}
			change(f)
		}
		out = append(out, strings.Join(f, ":"))
	}
	w.write(w.t, file, strings.Join(out, "\n")+"\n")
}

func (w *accountWorld) has(file, name string) bool {
	return strings.Contains("\n"+w.read(file), "\n"+name+":")
}

func (w *accountWorld) account(_ context.Context, c Command) ([]byte, error) {
	if err := validateCommand(c); err != nil {
		return nil, err
	}
	line := strings.Join(c.Argv, " ")
	w.ran = append(w.ran, line)
	failing := w.fail != "" && strings.HasPrefix(line, w.fail)
	if failing && !w.after {
		return []byte("simulated failure " + string(c.Secret)), errors.New("exit status 1")
	}
	if err := w.change(c); err != nil {
		return nil, err
	}
	if failing {
		return []byte("simulated failure"), errors.New("exit status 1")
	}
	return nil, nil
}

func (w *accountWorld) change(c Command) error {
	a := c.Argv
	name := a[len(a)-1]
	opt := map[string]string{}
	for i := 1; i+1 < len(a)-1; i++ {
		if strings.HasPrefix(a[i], "-") {
			opt[a[i]] = a[i+1]
		}
	}
	switch a[0] {
	case "groupadd":
		if w.has("/etc/group", name) || strings.Contains(w.read("/etc/group"), ":x:"+opt["-g"]+":") {
			return errors.New("the group or its number exists")
		}
		w.add("/etc/group", name+":x:"+opt["-g"]+":")
	case "groupdel":
		w.edit("/etc/group", name, nil)
	case "useradd":
		return w.useradd(name, opt, slices.Contains(a, "-m"))
	case "chpasswd":
		w.secrets = append(w.secrets, string(c.Secret))
		n, hash, _ := strings.Cut(strings.TrimSpace(string(c.Secret)), ":")
		w.edit("/etc/shadow", n, func(f []string) { f[1] = hash })
	case "chage":
		w.edit("/etc/shadow", name, func(f []string) {
			for i, o := range []string{"-d", "-m", "-M", "-W", "-I", "-E"} {
				f[i+2] = strings.TrimPrefix(opt[o], "-1")
			}
		})
	case "usermod":
		if a[1] != "-L" {
			return w.ranges(a[1:len(a)-1], name)
		}
		w.edit("/etc/shadow", name, func(f []string) { f[1] = "!" + f[1] })
	case "userdel":
		w.userdel(name)
	default:
		return errors.New("the fake server does not know " + a[0])
	}
	return nil
}

func (w *accountWorld) add(file, line string) { w.write(w.t, file, w.read(file)+line+"\n") }

func (w *accountWorld) useradd(name string, opt map[string]string, home bool) error {
	if w.has("/etc/passwd", name) || strings.Contains(w.read("/etc/passwd"), ":x:"+opt["-u"]+":") {
		return errors.New("the account or its number exists")
	}
	gid := ""
	w.edit("/etc/group", opt["-g"], func(f []string) { gid = f[2] })
	w.add("/etc/passwd", strings.Join([]string{name, "x", opt["-u"], gid, opt["-c"], opt["-d"], opt["-s"]}, ":"))
	w.add("/etc/shadow", name+":!:20000:0:99999:7::1:")
	for _, g := range strings.Split(opt["-G"], ",") {
		w.edit("/etc/group", g, func(f []string) { f[3] = strings.Trim(f[3]+","+name, ",") })
	}
	if w.autoRange != "" {
		w.add("/etc/subuid", name+":"+w.autoRange)
		w.add("/etc/subgid", name+":"+w.autoRange)
	}
	if home {
		return os.Mkdir(path.Join(w.root, opt["-d"]), 0o755)
	}
	return nil
}

// userdel takes the group of the same name along, as with USERGROUPS_ENAB.
func (w *accountWorld) userdel(name string) {
	for _, f := range []string{"/etc/passwd", "/etc/shadow", "/etc/subuid", "/etc/subgid", "/etc/group"} {
		w.edit(f, name, nil)
	}
	for _, line := range strings.Split(strings.TrimSpace(w.read("/etc/group")), "\n") {
		w.edit("/etc/group", strings.Split(line, ":")[0], func(f []string) {
			f[3] = strings.Join(slices.DeleteFunc(strings.Split(f[3], ","), func(m string) bool { return m == name }), ",")
		})
	}
}

// ranges changes subuid and subgid as usermod does.
func (w *accountWorld) ranges(args []string, name string) error {
	for i := 0; i+1 < len(args); i += 2 {
		file := "/etc/subuid"
		if strings.HasSuffix(args[i], "gids") {
			file = "/etc/subgid"
		}
		from, to, _ := strings.Cut(args[i+1], "-")
		a, err1 := strconv.Atoi(from)
		b, err2 := strconv.Atoi(to)
		if err := errors.Join(err1, err2); err != nil {
			return err
		}
		line := fmt.Sprintf("%s:%d:%d\n", name, a, b-a+1)
		if strings.HasPrefix(args[i], "--del") {
			w.write(w.t, file, strings.Replace(w.read(file), line, "", 1))
		} else {
			w.write(w.t, file, w.read(file)+line)
		}
	}
	return nil
}

func (w *accountWorld) step(entries ...string) map[string]RestoreOutcome {
	w.t.Helper()
	plan, err := planBackupRestoreAccounts(append([]string{"disk", "0123abcd"}, entries...), nil)
	if err != nil {
		w.t.Fatal(err)
	}
	out, err := runRestoreAccountsStep(context.Background(), plan.Commands[0])
	if err != nil {
		w.t.Fatal(err)
	}
	for _, s := range w.secrets {
		_, hash, _ := strings.Cut(strings.TrimSpace(s), ":")
		if strings.Contains(string(out)+strings.Join(w.ran, "\n")+plan.Sentence, hash) {
			w.t.Errorf("a password hash is in the output or an argument: %s", out)
		}
	}
	got := map[string]RestoreOutcome{}
	for _, o := range ParseRestoreOutcomes(out) {
		got[o.ID] = o
	}
	return got
}

func (w *accountWorld) want(got map[string]RestoreOutcome, id, status, reason string) {
	w.t.Helper()
	if o := got[id]; o.Status != status || !strings.Contains(o.Reason, reason) {
		w.t.Errorf("%s: %+v, want %s with %q", id, o, status, reason)
	}
}
