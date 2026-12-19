package doctor

import (
	"io/fs"
	"strings"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
)

func TestTheChannelsForControlStationsAreCheckedWhereTheAccountsExist(t *testing.T) {
	f := newFixture(t)
	f.setUpDeployPlan()
	found := func() map[string]kit.Severity {
		out := map[string]kit.Severity{}
		for _, x := range f.run().Findings {
			if x.Area == areaStationChannels {
				out[x.ID] = x.Severity
			}
		}
		return out
	}
	if got := found(); len(got) != 0 {
		t.Fatalf("findings without an account: %v", got)
	}
	passwd, group := "root:x:0:0:root:/root:/bin/sh\n", "root:x:0:\nqhost:x:990:\ndocker:x:991:\n"
	for _, a := range control.StationAccounts() {
		passwd += a.User + ":x:99:99::" + a.Home() + ":/bin/sh\n"
		group += a.User + ":x:99:\n"
	}
	f.write("/etc/passwd", []byte(passwd), 0o644)
	f.write("/etc/group", []byte(group), 0o644)
	_, rep := f.repair("stations-rule")
	if shown := strings.Join(rep.Display, "\n"); !strings.Contains(shown, "systemd-tmpfiles --create "+deploysetup.StationsTmpfilesConf) {
		t.Fatalf("display %v", rep.Display)
	}
	rule, dirs, err := f.env.deployHost().StationFolders()
	if err != nil {
		t.Fatal(err)
	}
	f.write(deploysetup.StationsTmpfilesConf, rule, 0o644)
	for _, d := range dirs {
		mode := fs.FileMode(0o755)
		if d.Channel {
			mode = fs.ModeSetgid | 0o750
		}
		f.dir(d.Path, mode)
	}
	if got := found(); got["stations-rule"] != kit.SeverityOK {
		t.Fatalf("findings %v", got)
	}
	f.dir(deploysetup.StationsDir+"/read", 0o777)
	if got := found(); got["stations-folders.run-qhost-stations-read"] != kit.SeverityError {
		t.Fatalf("an open folder: %v", got)
	}
}
