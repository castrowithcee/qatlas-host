package oldaccounts

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
)

const (
	passwdFile = "/etc/passwd"
	rootLine   = "root:x:0:0::/root:/bin/bash\n"
	setupLine  = "setup:x:1000:1000::/home/setup:/bin/bash\n"
)

// server is an invented server below a temporary folder.
func server(t *testing.T, files map[string]string) Host {
	t.Helper()
	h := Host{Root: t.TempDir(), Owner: uint32(os.Getuid()), AdminGroup: "sudo"}
	for p, s := range map[string]string{passwdFile: rootLine, "/etc/group": "root:x:0:\nsudo:x:27:\n", "/etc/shadow": "",
		"/etc/shells": "/bin/sh\n/bin/bash\n", "/bin/bash": "", "/bin/sh": "", "/usr/bin/git-shell": "", "/home/.keep": ""} {
		if _, set := files[p]; !set {
			files[p] = s
		}
	}
	for p, s := range files {
		full := path.Join(h.Root, p)
		if err := os.MkdirAll(path.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(s), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{"/", "/home"} {
		if err := os.Chmod(path.Join(h.Root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

func plan(t *testing.T, h Host, f Files) map[string]AccountPlan {
	t.Helper()
	p, err := h.Plan(Parse(f))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]AccountPlan{}
	for _, a := range p.Accounts {
		out[a.Name] = a
	}
	return out
}

func TestPlanRefusesForeignLines(t *testing.T) {
	h := server(t, map[string]string{passwdFile: rootLine + setupLine})
	group := "g:x:2000:\nzero:x:0:\n"
	for line, want := range map[string]string{
		"a:x:0:2000::/home/a:/bin/sh":                                       "number of root",
		"a:x:00:2000::/home/a:/bin/sh":                                      "number cannot be read",
		"a:x:-1:2000::/home/a:/bin/sh":                                      "number cannot be read",
		"a:x:4294967297:2000::/home/a:/bin/sh":                              "number cannot be read",
		"a:x:2001:0::/home/a:/bin/sh":                                       "primary group",
		"a:x:2001:2999::/home/a:/bin/sh":                                    "primary group",
		"a:x:2001:2000:/home/a:/bin/sh":                                     "damaged",
		"a:x:500:2000::/home/a:/bin/sh":                                     "an account of the system",
		"A.B:x:2001:2000::/home/a:/bin/sh":                                  "its name",
		"-u:x:2001:2000::/home/a:/bin/sh":                                   "its name",
		"a:x:2001:2000::/:/bin/sh":                                          "folder of the system",
		"a:x:2001:2000::/etc:/bin/sh":                                       "folder of the system",
		"a:x:2001:2000::/etc/a:/bin/sh":                                     "folder of the system",
		"a:x:2001:2000::/home:/bin/sh":                                      "folder of the system",
		"a:x:2001:2000::/var/lib:/bin/sh":                                   "folder of the system",
		"a:x:2001:2000::/root/a:/bin/sh":                                    "folder of the system",
		"a:x:2001:2000::home/a:/bin/sh":                                     "no clean absolute path",
		"a:x:2001:2000::/home/../etc:/bin/sh":                               "no clean absolute path",
		"a:x:2001:2000::/home/a\x1b[2J:/bin/sh":                             "no clean absolute path",
		"a:x:2001:2000::/home/setup:/bin/sh":                                "home of another account",
		"a:x:2001:2000::/srv/b:/bin/sh\nb:x:2002:2000::/srv/b/x:/bin/sh":    "home of another account",
		"a:x:2001:2000::/home/a:/bin/sh\nb:x:2001:2000::/home/b:/bin/sh":    "same number",
		"a:x:2001:2000::/home/a:/bin/sh\na:x:2002:2000::/home/b:/bin/sh":    "more than once",
		"a:x:2001:2000::/home/a:/bin/sh\nroot:x:2001:2000::/root:/bin/bash": "same number",
	} {
		for _, a := range plan(t, h, Files{Passwd: []byte(line + "\n"), Group: []byte(group)}) {
			if a.Name != "b" && a.Name != "root" && !strings.Contains(a.Reason, want) {
				t.Errorf("%q: %q, want %q", line, a.Reason, want)
			}
		}
	}
}

func TestPlanGroups(t *testing.T) {
	h := server(t, map[string]string{"/etc/group": "root:x:0:\nsudo:x:27:\nhere:x:2000:\n"})
	h.AdminGroup = "wheel"
	p, err := h.Plan(Parse(Files{
		Passwd: []byte("a:x:2001:2000::/home/a:/bin/sh\nb:x:2002:2002::/home/b:/bin/sh\n"),
		Group:  []byte("root:x:0:a\ntaken:x:2000:a\nb:x:2002:\ndocker:x:2003:a\nplugdev:x:46:a\nwheel:x:10:b\nsudo:x:27:a\nsecret:x:2004:\n"),
		// A password of a group lets others join it.
		GShadow: []byte("secret:somehash::\n"),
	}))
	if err != nil {
		t.Fatal(err)
	}
	groups := map[string]GroupPlan{}
	for _, g := range p.Groups {
		groups[g.Name] = g
	}
	if g := groups["taken"]; !g.Creates() || g.Number == 2000 || !strings.Contains(strings.Join(g.Notes, ";"), "which here has here") {
		t.Errorf("taken: %+v", g)
	}
	if !groups["b"].WithAccount || groups["docker"].Creates() || groups["plugdev"].Creates() || len(groups["secret"].Notes) != 1 {
		t.Errorf("%+v", groups)
	}
	a, b := p.Accounts[0], p.Accounts[1]
	if got := fmt.Sprintf("%s %q %q, %q %v %q", a.NeedsGroup(), a.Groups, a.Rights, b.NeedsGroup(), b.NewPrimary, b.Groups); got != `taken ["sudo"] ["the group sudo"], "" true []` {
		t.Errorf("a and b: %q", got)
	}
	if !strings.Contains(strings.Join(a.Notes, ";"), "the group of root") {
		t.Errorf("a: %q", a.Notes)
	}
}

func TestAnAdministratorOfTheOtherFamilyIsNamed(t *testing.T) {
	h := server(t, map[string]string{"/etc/sudoers.d/90-cloud": "# made up\nubuntu ALL=(ALL) NOPASSWD:ALL\n%builders\tALL=(ALL:ALL) ALL\n"})
	got := plan(t, h, Files{Passwd: []byte("anna:x:2001:2001::/home/anna:/bin/sh\nubuntu:x:2002:2002::/home/ubuntu:/bin/sh\nbert:x:2003:2003::/home/bert:/bin/sh\n"),
		Group: []byte("wheel:x:10:anna\nanna:x:2001:\nubuntu:x:2002:\nbert:x:2003:\nbuilders:x:2004:bert\n")})
	if a := got["anna"]; len(a.Rights) != 0 || !strings.Contains(strings.Join(a.Notes, ";"), "it was in wheel, the group of the administrators there; here that is sudo") {
		t.Errorf("anna: %q %q", a.Rights, a.Notes)
	}
	if strings.Join(got["ubuntu"].Rights, ",") != "a rule of sudo" || strings.Join(got["bert"].Rights, ",") != "the group builders" {
		t.Errorf("ubuntu %q, bert %q", got["ubuntu"].Rights, got["bert"].Rights)
	}
}

func TestShellAndHome(t *testing.T) {
	h := server(t, map[string]string{"/home/there/file": "x", "/srv/open/.keep": ""})
	if err := os.Chmod(path.Join(h.Root, "/srv/open"), 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/home", path.Join(h.Root, "/srv/link")); err != nil {
		t.Fatal(err)
	}
	for old, want := range map[string]string{"/bin/bash": "/bin/bash", "": "/bin/sh", "/usr/bin/fish": "/bin/bash", "/usr/bin/git-shell": noLogin,
		"/opt/jail": noLogin, "/sbin/nologin": noLogin, "/bin/false": noLogin, "../bin/bash": "/bin/bash", "/tmp/nologin": noLogin} {
		if got, note := h.shell(old); got != want || (note != "") != (old != want && path.Base(old) != "nologin" && path.Base(old) != "false" && old != "") {
			t.Errorf("shell %q: %q %q, want %q", old, got, note, want)
		}
	}
	for home, want := range map[string]bool{"/home/new": true, "/home/there": false, "/srv/open/a": false, "/srv/link/a": false, "/srv/none/a": false, noHome: false} {
		if got, _ := h.newHome(home); got != want {
			t.Errorf("home %q is created: %v", home, got)
		}
	}
}

func TestPasswordForms(t *testing.T) {
	x := func(n int) string { return strings.Repeat("aB3./", n)[:n] }
	for _, good := range []string{"$6$" + x(16) + "$" + x(86), "$6$rounds=5000$" + x(8) + "$" + x(86), "$5$" + x(8) + "$" + x(43), "$y$j9T$" + x(22) + "$" + x(43),
		"$2b$12$" + x(53), "$1$" + x(8) + "$" + x(22)} {
		for prefix, locked := range map[string]bool{"": false, "!": true, "!!": true} {
			if p := passwords([]byte("a:" + prefix + good + ":1:0:99999:7:::"))["a"]; p.Hash != Hash(good) || p.Locked != locked || p.Problem != "" {
				t.Errorf("a good form was refused or lost its lock: %v %v", p.Locked, p.Problem)
			}
		}
	}
	for _, bad := range []string{"", "x", "aB3./aB3./aB3", "$6$" + x(16) + "$" + x(85), "$6$ab\nc$" + x(86), "$9$" + x(8) + "$" + x(86)} {
		if p := passwords([]byte("a:" + bad + ":1:0:99999:7:::"))["a"]; p.Hash != "" || p.Problem == "" {
			t.Errorf("%q was taken: %+v", bad, p)
		}
	}
	for _, none := range []string{"!", "*", "!*", "!!"} {
		if p := passwords([]byte("a:" + none + ":1:0:99999:7::20000:"))["a"]; p.Hash != "" || p.Problem != "" || p.Expire != "20000" {
			t.Errorf("%q: %+v", none, p)
		}
	}
	p := Password{Hash: Hash(x(20))}
	data, _ := json.Marshal(p)
	if all := fmt.Sprintf("%v %+v %#v %s %s", p, p, p, p.Hash, data); strings.Contains(all, x(20)) {
		t.Error("a hash can be printed")
	}
}

func TestRangesNeverOverlap(t *testing.T) {
	h := server(t, map[string]string{passwdFile: rootLine + setupLine, "/etc/subuid": "setup:100000:65536\n", "/etc/subgid": "1000:100000:65536\n"})
	for file, taken := range map[string]bool{"a:165536:65536": true, "a:165535:10": false, "a:99999:2": false, "a:0:65536": false, "a:60000:10": false,
		"a:4294967290:100": false, "a:200000:0": false, "a:200000:x": false, "a:200000:10\na:200005:10": false, "a:200000:10\nb:200005:10": false, "a:200000:10\na:300000:10": true} {
		a := plan(t, h, Files{Passwd: []byte("a:x:2001:2001::/home/a:/bin/sh\nb:x:2002:2001::/home/b:/bin/sh\n"), Group: []byte("a:x:2001:\n"), SubUID: []byte(file), SubGID: []byte(file)})["a"]
		if got := len(a.AddUIDs) > 0; got != taken || got != (len(a.AddGIDs) > 0) || !taken && len(a.Notes) == 0 {
			t.Errorf("%q: %+v %q", file, a.AddUIDs, a.Notes)
		}
	}
}

func TestNumbersWithoutAnOldNameStayWhereNobodyHoldsThem(t *testing.T) {
	old := Databases{Accounts: []Account{{Name: "gone", UID: 1500}}, Groups: []Group{{Name: "gone", GID: 1500}},
		SubUIDs: []Range{{Owner: "gone", Start: 100000, Count: 10}}}
	here := Databases{Accounts: []Account{{Name: "other", UID: 12345}}, Groups: []Group{{Name: "other", GID: 777}},
		SubUIDs: []Range{{Owner: "other", Start: 200000, Count: 10}}}
	n := numbersOf(old, here)
	for _, tt := range []struct {
		uid  int
		want bool
	}{{999, true}, {777, true}, {0, true}, {12345, false}, {200005, false}, {100005, false}, {1500, false}} {
		if id, ok := n.UID(tt.uid); ok != tt.want || ok && id != tt.uid {
			t.Errorf("UID %d: %d %v", tt.uid, id, ok)
		}
	}
	for gid, want := range map[int]bool{999: true, 12345: true, 100005: true, 777: false, 1500: false} {
		if id, ok := n.GID(gid); ok != want || ok && id != gid {
			t.Errorf("GID %d: %d %v", gid, id, ok)
		}
	}
	// A stored file says nothing about this server until At has looked at it.
	if _, ok := (Numbers{}).UID(999); ok {
		t.Error("kept without knowing this server")
	}
}

func TestLoadRefusesAnotherFormat(t *testing.T) {
	for name, doc := range formatnumtest.Cases("format", numbersFormat, `"users":[],"groups":[]`) {
		file := path.Join(t.TempDir(), name, "numbers.json")
		formatnumtest.Seed(t, file, doc)
		_, err := Load(file)
		formatnumtest.Refused(t, err, file)
		formatnumtest.Unchanged(t, file, doc)
	}
}
