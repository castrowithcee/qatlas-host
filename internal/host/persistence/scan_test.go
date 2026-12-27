package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

const marker = "demo-secret-content"

// host is an invented Debian host below a temporary root. demo has the UID 1000 and owns what lies below /home/demo;
// everything else belongs to root.
type host struct {
	*Scanner
	t *testing.T
	// foreign are files below /home/demo that belong to root.
	foreign map[string]bool
}

func newHost(t *testing.T) *host {
	h := &host{Scanner: &Scanner{Root: t.TempDir()}, t: t, foreign: map[string]bool{}}
	h.Env = pkgmgr.Env{FS: os.DirFS(h.Root)}
	h.uid = func(path string, _ uint32) uint32 {
		if strings.HasPrefix(path, "/home/demo/") && !h.foreign[path] {
			return 1000
		}
		return 0
	}
	h.write("/etc/os-release", "ID=debian\n")
	h.write("/etc/passwd", "root:x:0:0:root:/root:/bin/sh\ndemo:x:1000:1000::/home/demo:/bin/sh\n")
	h.write("/var/lib/dpkg/status", "")
	h.write("/var/lib/dpkg/info/demo-pkg.list", "/etc/crontab\n/etc/cron.daily/demo-link\n/usr/share/demo/run\n/usr/lib/demo.so\n"+
		"/usr/lib/systemd/system/demo.service\n/etc/cron.d/demo-table\n")
	h.write("/var/lib/dpkg/info/demo-pkg.md5sums", "9a0364b9e99bb480dd25e1f0284c8555  usr/lib/demo.so\n") // "content"
	h.link("usr/lib", "/lib")
	h.mkdir("/usr/lib")
	h.mkdir("/home/demo")
	return h
}

func (h *host) check(err error) {
	h.t.Helper()
	if err != nil {
		h.t.Fatal(err)
	}
}

func (h *host) mkdir(p string) { h.t.Helper(); h.check(os.MkdirAll(h.Root+p, 0o755)) }

func (h *host) write(p, content string) {
	h.t.Helper()
	h.mkdir(filepath.Dir(p))
	h.check(os.WriteFile(h.Root+p, []byte(content), 0o644))
}

func (h *host) link(to, p string) {
	h.t.Helper()
	h.mkdir(filepath.Dir(p))
	h.check(os.Symlink(to, h.Root+p))
}

func (h *host) scan() Report {
	h.t.Helper()
	rep, err := h.Scan(context.Background())
	h.check(err)
	data, err := json.Marshal(rep)
	h.check(err)
	if strings.Contains(string(data), marker) {
		h.t.Fatalf("the report carries content: %s", data)
	}
	return rep
}

// one returns the only trace of the path.
func one(t *testing.T, rep Report, path string) Trace {
	t.Helper()
	var got []Trace
	for _, tr := range rep.Traces {
		if tr.Path == path {
			got = append(got, tr)
		}
	}
	if len(got) != 1 {
		t.Fatalf("%d traces of %s in %+v", len(got), path, rep.Traces)
	}
	return got[0]
}

// findings are the paths without an explanation.
func findings(rep Report) string {
	var out []string
	for _, tr := range rep.Traces {
		if Explain(tr) == Unexplained {
			out = append(out, tr.Path+" "+tr.User)
		}
	}
	return strings.Join(out, "\n")
}

func TestAHostWithOnlyPackagesHasNoFinding(t *testing.T) {
	h := newHost(t)
	h.write("/usr/lib/systemd/system/demo.service", "[Service]\nExecStart=/usr/bin/demo\n")
	h.write("/etc/cron.d/demo-table", "x\n")
	h.link("/lib/systemd/system/demo.service", "/etc/systemd/system/alias.service")
	h.link("/lib/systemd/system/demo.service", "/etc/systemd/system/multi-user.target.wants/demo.service")
	h.link("/dev/null", "/etc/systemd/system/masked.service")
	h.write("/etc/cron.d/demo-table.dpkg-old", "x\n")
	h.write("/etc/systemd/system/other.mount", "x\n")
	h.link("/usr/share/demo/run", "/etc/cron.daily/demo-link")
	h.write("/usr/share/demo/run", "#!/bin/sh\n")
	h.write("/run/systemd/system/generated.service", "x")
	h.link("/usr/lib/systemd/user/x.service", "/home/demo/.config/systemd/user/default.target.wants/x.service")
	h.link("/usr/lib/systemd/user/x.service", "/home/demo/.config/systemd/user/x.service")
	rep := h.scan()
	if got := findings(rep); got != "" || len(rep.Traces) != 3 || len(rep.Unreadable) != 0 || rep.Truncated || rep.Busy {
		t.Errorf("findings %q, report %+v", got, rep)
	}
	if tr := one(t, rep, "/usr/lib/systemd/system/demo.service"); tr.Package != "demo-pkg" || tr.User != "root" || len(tr.Digest) != 64 {
		t.Errorf("trace = %+v", tr)
	}
}

func TestEveryKindOfTraceIsFound(t *testing.T) {
	h := newHost(t)
	h.write("/etc/passwd", "root:x:0:0:root:/root:/bin/sh\ndemo:x:1000:1000::/home/demo:/bin/sh\nshort:x:0:0\nplus:x: +0:0::/root:/bin/sh\n#off:x:0:0:::\n")
	unit := "[Service]\nExecStart=/tmp/x " + marker + "\n"
	for _, p := range []string{"/etc/systemd/system/a.service", "/etc/systemd/system/a.timer", "/usr/local/lib/systemd/system/b.service",
		"/usr/lib/systemd/system/planted.service", "/etc/systemd/system.control/c.service", "/etc/systemd/user/d.service",
		"/etc/systemd/system/demo.service.d/x.conf", "/etc/systemd/system/service.d/all.conf", "/root/.config/systemd/user/r.service",
		"/home/demo/.config/systemd/user/u.service", "/home/demo/.config/systemd/user/u.service.d/y.conf",
		"/home/demo/.local/share/systemd/user/v.timer", "/etc/anacrontab", "/etc/cron.d/e", "/etc/cron.hourly/f", "/var/spool/cron/crontabs/demo",
		"/var/spool/cron/root", "/opt/linked.service"} {
		h.write(p, unit)
	}
	h.write("/var/spool/cron/crontabs/tmp.abc", unit) // no account
	h.link("/opt/linked.service", "/etc/systemd/system/linked.service")
	h.write("/etc/ld.so.preload", "# "+marker+"\n/usr/local/lib/evil.so:libplain.so\n")
	want := strings.Join([]string{"/etc/passwd short", "/etc/passwd plus", "/etc/ld.so.preload root", "/etc/ld.so.preload root",
		"/etc/systemd/system/a.service root", "/etc/systemd/system/a.timer root", "/etc/systemd/system/demo.service.d/x.conf root",
		"/etc/systemd/system/linked.service root", "/etc/systemd/system/service.d/all.conf root", "/etc/systemd/system.control/c.service root",
		"/usr/local/lib/systemd/system/b.service root", "/usr/lib/systemd/system/planted.service root", "/etc/systemd/user/d.service root",
		"/etc/anacrontab root", "/etc/cron.d/e root", "/etc/cron.hourly/f root", "/var/spool/cron/crontabs/demo demo", "/var/spool/cron/root root",
		"/root/.config/systemd/user/r.service root", "/home/demo/.config/systemd/user/u.service demo",
		"/home/demo/.config/systemd/user/u.service.d/y.conf demo", "/home/demo/.local/share/systemd/user/v.timer demo"}, "\n")
	rep := h.scan()
	if got := findings(rep); got != want {
		t.Errorf("findings\n%s\nwant\n%s", got, want)
	}
	if tr := one(t, rep, "/etc/systemd/system/linked.service"); tr.Target != "/opt/linked.service" || tr.Digest != sum([]byte(unit)) {
		t.Errorf("link = %+v", tr)
	}
	for _, tr := range rep.Traces {
		if tr.Kind == KindPreload && tr.Target != "/usr/local/lib/evil.so" && tr.Target != "" {
			t.Errorf("preload = %+v", tr)
		}
	}
	before := one(t, rep, "/etc/systemd/system/a.service").Key()
	h.write("/etc/systemd/system/a.service", unit+"User=root\n")
	if after := one(t, h.scan(), "/etc/systemd/system/a.service").Key(); after == before {
		t.Error("a changed unit has the same key")
	}
}

func TestAChangedCronFileOfAPackageIsAFinding(t *testing.T) {
	h := newHost(t)
	h.write("/var/lib/dpkg/status", "Package: demo-pkg\nConffiles:\n /etc/crontab 9a0364b9e99bb480dd25e1f0284c8555\n")
	h.write("/etc/crontab", "content")
	if got := findings(h.scan()); got != "" {
		t.Errorf("the file of the package is a finding: %s", got)
	}
	h.write("/etc/crontab", "content\n* * * * * root x\n")
	if tr := one(t, h.scan(), "/etc/crontab"); Explain(tr) != Unexplained || tr.Package != "demo-pkg" || tr.Content != ContentChanged {
		t.Errorf("trace = %+v", tr)
	}
	// A link in place of the file, even to a program of the package, is a change too, and so is one of someone else.
	h.check(os.Remove(h.Root + "/etc/crontab"))
	h.link("/usr/share/demo/run", "/etc/crontab")
	h.link("/usr/share/demo/run", "/etc/cron.daily/foreign")
	h.write("/usr/share/demo/run", "x")
	if got := findings(h.scan()); got != "/etc/crontab root\n/etc/cron.daily/foreign root" {
		t.Errorf("findings = %s", got)
	}
}

func TestTheDigestOfACrontabLeavesOutComments(t *testing.T) {
	h := newHost(t)
	digest := func(content string) string {
		h.write("/var/spool/cron/crontabs/demo", content)
		return one(t, h.scan(), "/var/spool/cron/crontabs/demo").Digest
	}
	first := digest("# installed on Monday\n* * * * * x\n")
	if digest("# installed on Tuesday\n* * * * * x\n") != first || digest("# installed on Tuesday\n* * * * * y\n") == first {
		t.Error("the digest must follow the jobs and nothing else")
	}
}

func TestAPreloadedLibraryNeedsThePackageChecksum(t *testing.T) {
	h := newHost(t)
	h.write("/etc/ld.so.preload", "/lib/demo.so\n")
	h.write("/usr/lib/demo.so", "content")
	if tr := one(t, h.scan(), "/etc/ld.so.preload"); Explain(tr) != ByPackage || tr.Target != "/lib/demo.so" {
		t.Errorf("trace = %+v", tr)
	}
	h.write("/usr/lib/demo.so", "other")
	if tr := one(t, h.scan(), "/etc/ld.so.preload"); Explain(tr) != Unexplained {
		t.Errorf("a changed library is explained: %+v", tr)
	}
}

func TestAUserCannotLeadTheHelperElsewhere(t *testing.T) {
	h := newHost(t)
	h.write("/root/secret", marker)
	dir := "/home/demo/.config/systemd/user"
	h.link("/root/secret", dir+"/link.service")
	h.check(os.Link(h.Root+"/root/secret", h.Root+dir+"/second.service"))
	h.foreign[dir+"/second.service"] = true
	h.check(unix.Mkfifo(h.Root+dir+"/pipe.service", 0o644))
	h.write(dir+"/large.service", strings.Repeat("x", maxUserFile+1))
	h.mkdir("/root/units")
	h.write("/root/units/inner.service", marker)
	h.link("/root/units", "/home/demo/.local/share/systemd")
	h.link(dir+"/link.service", "/etc/systemd/system/of-user.service")
	rep := h.scan()
	secret := sum([]byte(marker))
	for _, tr := range rep.Traces {
		if tr.Digest == secret {
			t.Errorf("the checksum of a file of root left the helper: %+v", tr)
		}
	}
	for _, name := range []string{"second", "pipe", "large"} {
		if tr := one(t, rep, dir+"/"+name+".service"); tr.Digest != "" || Explain(tr) != Unexplained {
			t.Errorf("%s = %+v", name, tr)
		}
	}
	if tr := one(t, rep, dir+"/link.service"); tr.Target != "/root/secret" {
		t.Errorf("link = %+v", tr)
	}
	if tr := one(t, rep, "/home/demo/.local/share/systemd"); tr.Target != "/root/units" || tr.User != "demo" {
		t.Errorf("folder = %+v", tr)
	}
}

func TestOneUserCannotCrowdOutTheRest(t *testing.T) {
	h := newHost(t)
	h.write("/etc/passwd", "root:x:0:0:root:/root:/bin/sh\ndemo:x:1000:1000::/home/demo:/bin/sh\nlast:x:1001:1001::/home/last:/bin/sh\n")
	h.write("/etc/systemd/system/a.service", "x")
	h.write("/home/last/.config/systemd/user/l.service", "x")
	dir := "/home/demo/.config/systemd/user"
	for i := range maxUserTraces + 5 {
		h.write(fmt.Sprintf("%s/%03d.service", dir, i), "x")
	}
	rep := h.scan()
	if rep.Truncated || len(rep.Traces) != maxUserTraces+2 || len(rep.Unreadable) != 1 || rep.Unreadable[0] != dir {
		t.Fatalf("%d traces, truncated %v, unreadable %v", len(rep.Traces), rep.Truncated, rep.Unreadable)
	}
	one(t, rep, "/home/last/.config/systemd/user/l.service")
	gone := Trace{Kind: KindUnit, Path: dir + "/204.service", User: "demo"}.Key()
	if !rep.Missed(gone) || rep.Missed(one(t, rep, "/etc/systemd/system/a.service").Key()) || !(Report{Busy: true}).Missed(gone) {
		t.Error("Missed must cover the folder that was cut and no other")
	}
}

func TestNamesAreMasked(t *testing.T) {
	h := newHost(t)
	h.write("/etc/systemd/system/a\n\x1b[31mb\xff.service", "x")
	h.write("/etc/systemd/system/snap-core\\x2d24.service", "x")
	rep := h.scan()
	one(t, rep, `/etc/systemd/system/a\x0a\x1b[31mb\xff.service`)
	one(t, rep, `/etc/systemd/system/snap-core\x2d24.service`)
	long := strings.Repeat("ä", maxFieldBytes)
	if a, b := mask(long+"1"), mask(long+"2"); a == b || len(a) > maxFieldBytes || strings.ContainsRune(a, '\uFFFD') {
		t.Errorf("long names: %d bytes, equal %v", len(a), a == b)
	}
}

func TestAHomeBehindALinkOfRootIsRead(t *testing.T) {
	h := newHost(t)
	h.write("/etc/passwd", "root:x:0:0:root:/root:/bin/sh\nmoved:x:1001:1001::/users/moved:/bin/sh\n")
	h.link("data/users", "/users")
	h.write("/data/users/moved/.config/systemd/user/m.service", "x")
	if tr := one(t, h.scan(), "/data/users/moved/.config/systemd/user/m.service"); tr.User != "moved" {
		t.Errorf("trace = %+v", tr)
	}
}

func TestNothingIsSaidWhileTheHostChanges(t *testing.T) {
	h := newHost(t)
	h.write("/etc/systemd/system/a.service", "x")
	running := true
	h.Changes = func() (bool, func(time.Time, bool) string, error) {
		return running, func(time.Time, bool) string { return "" }, nil
	}
	if rep := h.scan(); !rep.Busy || rep.Traces == nil || len(rep.Traces) != 0 {
		t.Errorf("report during a change of qhost = %+v", rep)
	}
	running = false
	calls := 0
	h.Changes = func() (bool, func(time.Time, bool) string, error) {
		if calls++; calls == 1 { // packages change between the two answers
			h.check(os.Chtimes(h.Root+"/var/lib/dpkg/status", time.Unix(1, 0), time.Unix(1, 0)))
		}
		return false, func(time.Time, bool) string { return "" }, nil
	}
	if rep := h.scan(); !rep.Busy || len(rep.Traces) != 0 {
		t.Errorf("report across a change of packages = %+v", rep)
	}
	h.Changes = func() (bool, func(time.Time, bool) string, error) { return false, nil, errors.New("no journal") }
	if _, err := h.Scan(context.Background()); err == nil {
		t.Error("an unreadable journal must be an error, not a finding")
	}
}
