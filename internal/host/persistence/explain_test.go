package persistence

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestExplain(t *testing.T) {
	cases := map[string]struct {
		trace Trace
		want  Cause
	}{
		"unit without a package":          {Trace{Kind: KindUnit}, Unexplained},
		"unit of a package":               {Trace{Kind: KindUnit, Package: "p"}, ByPackage},
		"changed unit of a package":       {Trace{Kind: KindUnit, Package: "p", Content: ContentChanged}, ByPackage},
		"unit from a script":              {Trace{Kind: KindUnit, Generated: "p"}, ByPackage},
		"unit of a snap":                  {Trace{Kind: KindUnit, Snap: "s"}, BySnap},
		"unit of qhost":                   {Trace{Kind: KindUnit, Own: true}, ByQhost},
		"unit from a change of qhost":     {Trace{Kind: KindUnit, Change: "id"}, ByQhost},
		"cron without a package":          {Trace{Kind: KindCron}, Unexplained},
		"cron of a package":               {Trace{Kind: KindCron, Package: "p", Content: ContentSame}, ByPackage},
		"cron of a package, no checksum":  {Trace{Kind: KindCron, Package: "p"}, ByPackage},
		"changed cron of a package":       {Trace{Kind: KindCron, Package: "p", Content: ContentChanged}, Unexplained},
		"cron changed by qhost":           {Trace{Kind: KindCron, Package: "p", Content: ContentChanged, Change: "id"}, ByQhost},
		"preload of a package":            {Trace{Kind: KindPreload, Package: "p", Content: ContentSame}, ByPackage},
		"preload without a checksum":      {Trace{Kind: KindPreload, Package: "p"}, Unexplained},
		"preload during a change":         {Trace{Kind: KindPreload, Change: "id"}, Unexplained},
		"account whatever else is set":    {Trace{Kind: KindRootAccount, Package: "p", Own: true, Change: "id"}, Unexplained},
		"a kind this version cannot know": {Trace{Kind: "other", Package: "p"}, Unexplained},
	}
	for name, c := range cases {
		if got := Explain(c.trace); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestAScriptOfAPackageExplainsOnlyWhatItWrote(t *testing.T) {
	h := newHost(t)
	h.write("/var/lib/dpkg/info/demo-pkg.postinst", "echo x > /etc/cron.d/random\n")
	h.write("/etc/cron.d/random", "1 2 * * * root x\n")
	later, earlier := time.Now().Add(time.Hour), time.Now().Add(-time.Hour)
	h.check(os.Chtimes(h.Root+"/var/lib/dpkg/status", later, later))
	if tr := one(t, h.scan(), "/etc/cron.d/random"); Explain(tr) != ByPackage || tr.Generated != "demo-pkg" || tr.Package != "" {
		t.Errorf("trace = %+v", tr)
	}
	h.check(os.Chtimes(h.Root+"/var/lib/dpkg/status", earlier, earlier))
	// The time of the content does not help, only the last change of the file counts.
	h.check(os.Chtimes(h.Root+"/etc/cron.d/random", time.Unix(1, 0), time.Unix(1, 0)))
	if tr := one(t, h.scan(), "/etc/cron.d/random"); Explain(tr) != Unexplained {
		t.Errorf("written after the last package and explained: %+v", tr)
	}
}

func TestAChangeOfQhostExplainsWhatWasWrittenDuringIt(t *testing.T) {
	h := newHost(t)
	h.write("/etc/passwd", "root:x:0:0:root:/root:/bin/sh\nmore:x:0:0:::\ndemo:x:1000:1000::/home/demo:/bin/sh\n")
	h.write("/etc/systemd/system/restored.service", "x")
	h.write("/etc/ld.so.preload", "/tmp/x.so")
	h.write("/var/spool/cron/crontabs/demo", "x")
	h.write("/home/demo/.config/systemd/user/u.service", "x")
	start := time.Now().Add(-time.Hour)
	h.Changes = func() (bool, func(time.Time, bool) string, error) {
		return false, func(at time.Time, user bool) string {
			if at.After(start) && !user {
				return "demo-id"
			}
			return ""
		}, nil
	}
	rep := h.scan()
	if tr := one(t, rep, "/etc/systemd/system/restored.service"); Explain(tr) != ByQhost || tr.Change != "demo-id" {
		t.Errorf("trace = %+v", tr)
	}
	if got := findings(rep); got != "/etc/passwd more\n/etc/ld.so.preload root\n/var/spool/cron/crontabs/demo demo\n/home/demo/.config/systemd/user/u.service demo" {
		t.Errorf("findings = %s", got)
	}
}

func TestOwnUnitsAreAskedByContent(t *testing.T) {
	h := newHost(t)
	h.Own = func(path string, content []byte) bool {
		return path == "/etc/systemd/system/demo-own.service" && string(content) == "right"
	}
	h.write("/etc/systemd/system/demo-own.service", "right")
	if tr := one(t, h.scan(), "/etc/systemd/system/demo-own.service"); Explain(tr) != ByQhost {
		t.Errorf("trace = %+v", tr)
	}
	h.write("/etc/systemd/system/demo-own.service", "wrong")
	if tr := one(t, h.scan(), "/etc/systemd/system/demo-own.service"); Explain(tr) != Unexplained {
		t.Errorf("trace = %+v", tr)
	}
}

const snapService = `[Unit]
# Auto-generated, DO NOT EDIT
Description=Service for snap application demo.app
Requires=snap-demo-7.mount
X-Snappy=yes

[Service]
EnvironmentFile=-/etc/environment
ExecStart=/usr/bin/snap run demo.app
ExecStop=/usr/bin/snap run --command=stop demo.app
Restart=always
WorkingDirectory=/var/snap/demo/7
Type=simple

[Install]
WantedBy=multi-user.target
`

func TestSnapUnits(t *testing.T) {
	const name = "snap.demo.app.service"
	timer := "[Unit]\nX-Snappy=yes\n[Timer]\nUnit=snap.demo.app.service\nOnCalendar=*-*-* 00:00\n[Install]\nWantedBy=timers.target\n"
	timed := strings.Replace(snapService, "run demo.app", `run --timer="00:00-24:00/8" demo.app`, 1)
	for label, c := range map[string]struct{ name, content, want string }{
		"service":               {name, snapService, "demo"},
		"timer":                 {"snap.demo.app.timer", timer, "demo"},
		"timed service":         {name, timed, "demo"},
		"app named as the snap": {"snap.demo.demo.service", "[Service]\nExecStart=/usr/bin/snap run demo\n", "demo"},
		"parallel instance":     {"snap.demo_two.app.service", "ExecStart=/usr/bin/snap run demo_two.app\n", "demo_two"},
		"other name":            {"demo.service", snapService, ""},
		"other app":             {"snap.demo.other.service", snapService, ""},
		"other program":         {name, snapService + "ExecStartPre=/tmp/x\n", ""},
		"second start":          {name, snapService + "ExecStart=/tmp/x\n", ""},
		"shell of the snap":     {name, "ExecStart=/usr/bin/snap run --shell demo.app\n", ""},
		"environment":           {name, snapService + "Environment=LD_PRELOAD=/tmp/x.so\n", ""},
		"environment file":      {name, snapService + "EnvironmentFile=/tmp/x\n", ""},
		"mount over snap":       {name, snapService + "BindPaths=/tmp/x:/usr/bin/snap\n", ""},
		"continued line":        {name, snapService + "Description=x \\\nExecStart=/tmp/x\n", ""},
		"continued comment":     {name, snapService + "# x \\\nDescription=y\n", ""},
		"timer of another unit": {"snap.demo.app.timer", strings.Replace(timer, "demo.app", "evil.app", 1), ""},
	} {
		if got := snapOf(c.name, []byte(c.content)); got != c.want {
			t.Errorf("%s: %q, want %q", label, got, c.want)
		}
	}
}

func TestASnapUnitNeedsItsSnap(t *testing.T) {
	h := newHost(t)
	h.write("/etc/systemd/system/snap.demo.app.service", snapService)
	if got := findings(h.scan()); got == "" {
		t.Error("a unit of a snap that is not installed is explained")
	}
	h.write("/var/lib/snapd/snaps/demo_x7.snap", "")
	if tr := one(t, h.scan(), "/etc/systemd/system/snap.demo.app.service"); Explain(tr) != BySnap || tr.Snap != "demo" {
		t.Errorf("trace = %+v", tr)
	}
}
