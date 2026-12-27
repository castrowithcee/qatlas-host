package pkgmgr

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestTheInventoryOfDpkgNamesTheVersion(t *testing.T) {
	files := dpkgHost(true)
	files["var/lib/dpkg/status"] = text("Package: demo-cron", "Status: install ok installed", "Architecture: amd64", "Version: 1:2.0-1", "Conffiles:",
		" /etc/crontab "+sumB, "", "Package: demo-lib", "Architecture: amd64", "Version: 3", "", "Package: demo-other", "Version: 4")
	env := Env{FS: files}
	got, err := ReadInventory(context.Background(), env)
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]FileOwner{
		"/etc/crontab":                         {Package: "demo-cron 1:2.0-1", MD5: sumB},
		"/usr/lib/systemd/system/cron.service": {Package: "demo-cron 1:2.0-1", MD5: sumA},
		"/usr/bin/tool.distrib":                {Package: "demo-lib:amd64 3"},
		"/usr/bin/tool":                        {Package: "demo-other 4"},
	} {
		if f := got.Files[path]; f.FileOwner != want || f.Rights != nil {
			t.Errorf("%s = %+v", path, f)
		}
	}
	if !got.Times["demo-lib:amd64 3"].Equal(now) || got.Canon("/lib/x") != "/usr/lib/x" {
		t.Errorf("times = %v", got.Times)
	}
	scripts, err := InstallScripts(context.Background(), env, []string{"demo-cron 1:2.0-1", "demo-other 4"})
	if err != nil || !strings.Contains(string(scripts), "JOB=/etc/cron.d/variable") {
		t.Errorf("scripts = %q, %v", scripts, err)
	}
}

func TestTheInventoryOfRpmHasTheRights(t *testing.T) {
	sha := sumA + sumB
	var asked []string
	env := Env{FS: fstest.MapFS{"etc/os-release": text(`ID="rocky"`, `ID_LIKE="rhel centos fedora"`), "lib": link("usr/lib")},
		Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			asked = append(asked, name+" "+strings.Join(args, " "))
			return []byte("demo-1:2-3.el9.x86_64\t100\t" + sha + "\t104755\troot\tdemo\t\t/lib/demo\n" +
				"demo-1:2-3.el9.x86_64\t100\t\t120777\troot\troot\tto\t/usr/lib/link\nbroken\n"), nil
		}}
	got, err := ReadInventory(context.Background(), env)
	if err != nil {
		t.Fatal(err)
	}
	f, l := got.Files["/usr/lib/demo"], got.Files["/usr/lib/link"]
	if f.Package != "demo-1:2-3.el9.x86_64" || f.SHA256 != sha || *f.Rights != (FileRights{Mode: 0o104755, User: "root", Group: "demo"}) ||
		l.Rights.Link != "to" || !got.Times[f.Package].Equal(time.Unix(100, 0)) || len(got.Files) != 2 {
		t.Errorf("inventory = %+v", got)
	}
	if _, err := InstallScripts(context.Background(), env, []string{f.Package, "-x"}); err != nil || asked[1] != "rpm -q --scripts -- "+f.Package {
		t.Errorf("asked %q, %v", asked, err)
	}
	env.Run = func(context.Context, string, ...string) ([]byte, error) { return nil, nil }
	if _, err := ReadInventory(context.Background(), env); err == nil {
		t.Error("an empty database must be an error, not a host without packages")
	}
}
