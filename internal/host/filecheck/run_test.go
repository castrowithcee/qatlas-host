package filecheck

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

func TestTheFirstRunReportsNothingAndAHandMadeChangeIsReportedOnce(t *testing.T) {
	w := newWorld(t)
	if r := w.expect(); r.Compared < 10 || r.Baseline.IsZero() || r.Explained != 0 {
		t.Errorf("first run %+v", r)
	}
	w.write("/etc/hosts", "two\n")
	w.write("/usr/bin/planted", "x")
	w.remove("/etc/group")
	r := w.expect("/etc changed 1 hosts", "/etc deleted 1 group", "/usr/bin new 1 planted")
	for _, g := range r.Groups {
		if g.New != 1 || g.LastFile != g.Files[0].ID {
			t.Errorf("group %+v", g)
		}
	}
	again := w.expect("/etc changed 1 hosts", "/etc deleted 1 group", "/usr/bin new 1 planted")
	for i, g := range again.Groups {
		if g.New != 0 || g.ID != r.Groups[i].ID || g.Files[0].ID != r.Groups[i].Files[0].ID || !g.Since.Equal(r.Groups[i].Since) {
			t.Errorf("the same change is another one: %+v, before %+v", g, r.Groups[i])
		}
	}
	w.write("/etc/hosts", "one\n")
	w.expect("/etc deleted 1 group", "/usr/bin new 1 planted")
}

func TestWithoutTheRecipeNothingHappens(t *testing.T) {
	w := newWorld(t)
	w.check(os.Remove(w.Config))
	if err := w.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(w.Dir); len(left) != 0 {
		t.Errorf("left %v", left)
	}
}

func TestAnUpdateExplainsItsFiles(t *testing.T) {
	w := newWorld(t)
	w.write("/usr/share/doc/demo/readme", "1")
	w.expect()
	w.install("demo", pack{"2", map[string]string{"/usr/bin/demo": "demo 2", "/etc/demo.conf": "conf 1", "/usr/lib/new/file": "new", "/usr/lib/new/link": "-> file", "/usr/share/doc/demo/readme": "2"}, ""})
	w.install("added", pack{"1", map[string]string{"/usr/bin/added": "added"}, ""})
	// The scripts make alternatives, turn a service on, build an index and add an account for a service.
	w.link("/usr/bin/added", "/etc/alternatives/tool")
	w.link("/etc/alternatives/tool", "/usr/bin/tool")
	w.write("/usr/share/info/dir", "index")
	w.write("/etc/demo.conf.dpkg-old", "conf 1")
	w.remove("/usr/share/doc/demo/readme")
	r := w.expect("/etc new 1 demo.conf.dpkg-old")
	if r.Explained < 7 {
		t.Errorf("%d explained", r.Explained)
	}
	w.expect("/etc new 1 demo.conf.dpkg-old")
	w.uninstall("added")
	w.remove("/etc/alternatives/tool")
	w.remove("/usr/bin/tool")
	w.expect("/etc new 1 demo.conf.dpkg-old")
}

func TestAnUpdateHidesNoOtherChange(t *testing.T) {
	w := newWorld(t)
	w.expect()
	w.install("demo", pack{"2", map[string]string{"/usr/bin/demo": "demo 2", "/etc/demo.conf": "conf 2", "/usr/bin/set": "x", "/usr/bin/gone": "x"}, ""})
	w.write("/usr/bin/demo", "evil")
	w.check(os.Chmod(w.root+"/usr/bin/set", 0o4755|fs.ModeSetuid))
	w.remove("/usr/bin/gone")
	w.write("/usr/bin/planted", "x")
	w.write("/etc/cron.daily/planted", "x")
	w.write("/etc/hosts", "two\n")
	w.link("/usr/bin/planted", "/etc/alternatives/tool")
	w.link("/usr/bin/planted", "/etc/systemd/system/multi-user.target.wants/planted.service")
	w.expect("/etc changed 1 hosts", "/etc new 3 alternatives cron.daily systemd", "/etc/alternatives new 1 tool", "/etc/cron.daily new 1 planted",
		"/etc/systemd new 1 system", "/etc/systemd/system new 1 multi-user.target.wants", "/etc/systemd/system/multi-user.target.wants new 1 planted.service",
		"/usr/bin changed 1 demo", "/usr/bin new 2 planted set")
	// The package comes again: what it brings is its own.
	w.install("demo", pack{"2", map[string]string{"/usr/bin/demo": "demo 2", "/etc/demo.conf": "conf 2"}, ""})
	if got := open(w.run()); strings.Contains(got, "demo") {
		t.Errorf("after the repair:\n%s", got)
	}
}

func TestAServiceTurnedOffBesideItsUpdateIsReported(t *testing.T) {
	const link = "/etc/systemd/system/multi-user.target.wants/svc.service"
	w := newWorld(t)
	w.install("svc", pack{"1", map[string]string{"/usr/lib/systemd/system/svc.service": "1"}, ""})
	w.link("/usr/lib/systemd/system/svc.service", link)
	w.expect()
	w.install("svc", pack{"2", map[string]string{"/usr/lib/systemd/system/svc.service": "2"}, ""})
	w.remove(link)
	w.expect("/etc/systemd/system/multi-user.target.wants deleted 1 svc.service")
	w.uninstall("svc")
	w.expect()
}

func TestAGeneratedFileNeedsTheTimeOfAnUpdate(t *testing.T) {
	w := newWorld(t)
	w.write("/usr/share/info/dir", "index")
	w.expect()
	w.write("/usr/share/info/dir", "by hand")
	w.expect("/usr/share/info changed 1 dir")
	w.install("demo", pack{"2", w.packages["demo"].files, ""})
	long := time.Now().Add(-3 * time.Hour)
	w.check(os.Chtimes(w.root+"/var/lib/dpkg/info/demo.list", long, long))
	w.expect("/usr/share/info changed 1 dir")
}

func TestAccountsOfServicesAreExplainedAndNoOthers(t *testing.T) {
	w := newWorld(t)
	w.expect()
	w.install("mta", pack{"1", map[string]string{"/usr/sbin/mta": "x"}, "adduser --system --group mta\n"})
	grow := func(p, add string) {
		data, err := os.ReadFile(w.root + p)
		w.check(err)
		w.write(p, string(data)+add)
	}
	grow("/etc/passwd", "mta:x:101:101::/nonexistent:/usr/sbin/nologin\n")
	grow("/etc/shadow", "mta:!:1::::::\n")
	w.write("/etc/group", "root:x:0:\nsudo:x:27:human\nmail:x:8:mta\nmta:x:101:\n")
	w.expect()
	w.install("mta", pack{"2", map[string]string{"/usr/sbin/mta": "x"}, "adduser --system --group mta\n# root2 evil sudo\n"})
	grow("/etc/passwd", "evil:x:0:0::/:/usr/sbin/nologin\n")
	grow("/etc/shadow", "root2:$y$x:1::::::\n")
	w.write("/etc/group", "root:x:0:\nsudo:x:27:human,mta\nmail:x:8:mta\nmta:x:101:\n")
	w.expect("/etc changed 3 group passwd shadow")
}

func TestQhostExplainsWhatItLeft(t *testing.T) {
	w := newWorld(t)
	w.expect()
	w.write("/etc/hosts", "by qhost\n")
	w.write("/etc/demo.conf", "by qhost, then by hand\n")
	w.write("/usr/local/lib/systemd/system/own.service", "unit")
	w.host.Explain = func(p string, now Now) bool { return p == "/etc/hosts" && len(now.SHA256) == 64 }
	w.host.Own = func(p string, content []byte) bool {
		return strings.HasSuffix(p, "own.service") && string(content) == "unit"
	}
	w.expect("/etc changed 1 demo.conf")
}

func TestAnUpdateOfQhostExplainsItsProgram(t *testing.T) {
	w := newWorld(t)
	w.write("/usr/local/bin/qhost", "1")
	w.host.Files = []string{"/usr/local/bin/qhost", "/usr/local/share/man/qhost.1"}
	w.expect()
	w.write("/usr/local/bin/qhost", "2")
	w.expect("/usr/local/bin changed 1 qhost")
	w.host.Program = "v2"
	w.write("/usr/local/share/man/qhost.1", "2")
	w.write("/usr/local/bin/other", "2")
	w.expect("/usr/local/bin new 1 other")
}

func TestManyChangesStayAFewGroups(t *testing.T) {
	w := newWorld(t)
	w.expect()
	for i := range 3000 {
		w.write(fmt.Sprintf("/usr/share/many/%02d/%04d", i%60, i), "x")
	}
	for i := range 500 {
		w.write(fmt.Sprintf("/etc/flat/%04d", i), "x")
	}
	r := w.run()
	if len(r.Groups) > maxGroups || r.Open != 3000+60+1+500+1 {
		t.Errorf("%d groups, %d open", len(r.Groups), r.Open)
	}
	for _, g := range r.Groups {
		if g.Folder == "/etc/flat" && (g.Count != 500 || len(g.Files) != maxNamed) {
			t.Errorf("group %+v", g)
		}
	}
	if fi, err := os.Stat(filepath.Join(w.Dir, "result.json")); err != nil || fi.Size() > 200<<10 {
		t.Errorf("the result has %d bytes, %v", fi.Size(), err)
	}
}

func TestAConfigurationThatCoversMoreReportsNothingAndHidesNothing(t *testing.T) {
	w := newWorld(t)
	w.write("/usr/cache/x", "x")
	w.write("/srv/www/index", "x")
	w.write("/usr/old/file", "x")
	w.expect()
	w.write("/etc/hosts", "two\n")
	w.expect("/etc changed 1 hosts")
	w.config("Files = p\n!/usr/old(/.*)?$\n/etc Files\n/usr Files\n/srv Files\n")
	w.write("/usr/bin/planted", "x")
	r := w.expect("/etc changed 1 hosts", "/usr/bin new 1 planted")
	if r.Groups[0].New != 0 {
		t.Error("the change from before is reported again")
	}
	w.write("/srv/www/index", "y")
	w.write("/usr/cache/x", "y")
	w.expect("/etc changed 1 hosts", "/srv/www changed 1 index", "/usr/bin new 1 planted", "/usr/cache changed 1 x")
}

func TestStackFoldersAreLeftOut(t *testing.T) {
	w := newWorld(t)
	w.write("/opt/stacks/a/data", "x")
	w.write("/opt/more/a/data", "x")
	w.config("/etc Files\n/usr Files\n/opt Files\n/opt/more Files\n")
	w.expect()
	w.LeaveOut = func() []string { return []string{"/opt/stacks", "/opt/more", "/usr", "/opt", "/opt/a b"} }
	w.write("/usr/bin/planted", "x")
	w.expect("/usr/bin new 1 planted")
	w.write("/opt/stacks/a/data", "y")
	w.write("/opt/more/a/data", "y")
	w.expect("/opt/more/a changed 1 data", "/usr/bin new 1 planted")
}

func TestARunThatIsCutOffLeavesNoGoodState(t *testing.T) {
	w := newWorld(t)
	aide := w.Check.Aide
	w.Check.Aide = func(ctx context.Context, config []byte) ([]byte, error) {
		_, err := aide(ctx, config)
		out := filepath.Join(w.Dir, "scan.db")
		data, readErr := os.ReadFile(out)
		return nil, errors.Join(err, readErr, os.WriteFile(out, data[:len(data)/2], 0o600))
	}
	w.now = w.now.Add(time.Hour)
	if err := w.Run(context.Background()); err == nil {
		t.Error("half a database is taken")
	}
	if r := w.result(); r.Outcome != Failed || r.Reason != ReasonTool {
		t.Errorf("result %+v", r)
	}
	w.Check.Aide = func(context.Context, []byte) ([]byte, error) {
		return []byte("\x1b[31mno\n"), errors.New("exit status 14")
	}
	if err := w.Run(context.Background()); err == nil || strings.Contains(err.Error(), "\x1b") {
		t.Errorf("error %q", err)
	}
	w.Check.Aide = aide
	w.write("/etc/hosts", "two\n")
	w.expect() // the first run that got through
	w.write("/etc/hosts", "three\n")
	w.Check.Aide = func(context.Context, []byte) ([]byte, error) { return nil, errors.New("killed") }
	if err := w.Run(context.Background()); err == nil {
		t.Error("no error")
	}
	w.Check.Aide = aide
	w.expect("/etc changed 1 hosts")
}

func TestPathsKeepTheirCharacters(t *testing.T) {
	w := newWorld(t)
	names := []string{"a b", "n\nl", "p%41", "\x1b[31mred", "\xff", "ä#@@end_db"}
	w.link("0", "/etc/zero")
	w.expect()
	for _, n := range names {
		w.write("/etc/odd/"+n, "x")
	}
	w.remove("/etc/zero")
	w.link("0 1", "/etc/zero")
	r := w.expect("/etc changed 1 zero", "/etc new 1 odd", `/etc/odd new 6 \x1b[31mred ä#@@end_db \xff a b n\x0al p%41`)
	if n, err := Accept(w.Dir, GroupID(r.Groups[2].ID), os.Getgid()); n != 6 || err != nil {
		t.Fatalf("%d, %v", n, err)
	}
	w.expect("/etc changed 1 zero", "/etc new 1 odd")
}

func TestAFileThatCannotBeReadIsNotDeleted(t *testing.T) {
	w := newWorld(t)
	w.expect()
	aide := w.Check.Aide
	w.Check.Aide = func(ctx context.Context, config []byte) ([]byte, error) {
		_, err := aide(ctx, append(config, "!/etc/hosts$\n"...))
		return []byte("WARNING: opendir() failed for '/etc': Permission denied\n"), err
	}
	if r := w.run(); r.Outcome != Incomplete || r.Reason != ReasonUnread || r.Open != 0 || r.Unread != 2 {
		t.Errorf("%+v", r)
	}
	w.Check.Aide = aide
	w.expect()
}

func TestARunWaitsForChangesOfTheHost(t *testing.T) {
	w := newWorld(t)
	calls := 0
	w.Changing = func() (bool, time.Time, error) { calls++; return calls < 3, time.Time{}, nil }
	w.expect()
	if calls < 3 {
		t.Errorf("asked %d times", calls)
	}
	w.Changing = func() (bool, time.Time, error) { return true, time.Time{}, nil }
	w.limit = 10 * time.Millisecond
	if err := w.Run(context.Background()); err == nil || w.result().Reason != ReasonChanging {
		t.Errorf("%v, %+v", err, w.result())
	}
}

func TestTheRightsOfRpmDecide(t *testing.T) {
	j := &judge{users: map[string]int{"root": 0, "new": 105}, groups: map[string]int{"root": 0, "mail": 12, "new": 105},
		services: func() *accountJudge {
			return &accountJudge{users: map[string]bool{"new": true}, groups: map[string]bool{"new": true}}
		}}
	c := &change{kind: New}
	r := &pkgmgr.FileRights{Mode: 0o102755, User: "root", Group: "mail"}
	if !j.safeRights(c, Now{Mode: 0o102755, GID: 12}, r) || j.safeRights(c, Now{Mode: 0o104755, GID: 12}, r) || j.safeRights(c, Now{Mode: 0o102755}, r) {
		t.Error("the rights have to be those of the package")
	}
	if !j.safeRights(c, Now{Mode: unix.S_IFDIR | 0o2770, UID: 105, GID: 105}, nil) || j.safeRights(c, Now{Mode: unix.S_IFREG | 0o2755, UID: 105, GID: 105}, nil) ||
		j.safeRights(c, Now{Mode: unix.S_IFREG | 0o666, UID: 105, GID: 105}, nil) || j.safeRights(c, Now{Mode: unix.S_IFREG | 0o664, GID: 12}, nil) {
		t.Error("only the account of a new service may own its files")
	}
	c = &change{kind: Changed, was: entry{mode: unix.S_IFREG | 0o600, uid: 5}}
	if !j.safeRights(c, Now{Mode: unix.S_IFREG | 0o600, UID: 5}, r) || j.safeRights(c, Now{Mode: unix.S_IFREG | 0o620, UID: 5}, nil) ||
		j.safeRights(c, Now{Mode: unix.S_IFREG | 0o600, UID: 6}, nil) {
		t.Error("without them the ones from before count, and nobody gets more")
	}
}
