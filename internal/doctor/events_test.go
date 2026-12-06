package doctor

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
)

// setUpEvents makes the rule and the drop folders the setup makes for the services the fixture has.
func (f *fixture) setUpEvents() {
	f.t.Helper()
	rule, dirs, err := deploysetup.Host{Root: f.root}.EventsFolders()
	if err != nil {
		f.t.Fatal(err)
	}
	f.write(deploysetup.EventsTmpfilesConf, rule, 0o644)
	for i, d := range dirs {
		mode := fs.ModeSetgid | 0o770
		if i == 0 {
			mode = 0o751
		}
		f.dir(d, mode)
	}
}

func eventFindings(r kit.Report) []kit.Finding {
	var out []kit.Finding
	for _, x := range r.Findings {
		if x.Area == areaEvents {
			out = append(out, x)
		}
	}
	return out
}

func TestHealthyDropFoldersOfTheSystemServiceAndAnInstance(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	f.setUpInstance()
	got := eventFindings(f.run())
	// One finding for the rule and one for all folders: the root, the system instance and alice.
	if len(got) != 2 {
		t.Fatalf("%d findings: %v", len(got), got)
	}
	for _, x := range got {
		if x.Severity != kit.SeverityOK {
			t.Errorf("%s is %s: %s", x.ID, x.Severity, x.Cause)
		}
	}
}

func TestNoServiceHasNoDropFolderFindings(t *testing.T) {
	f := newFixture(t)
	if got := eventFindings(f.run()); len(got) != 0 {
		t.Fatalf("findings %v", got)
	}
}

func TestMissingDropFolderIsAnErrorWithTheRepairOfTheSetup(t *testing.T) {
	f := newFixture(t)
	f.setUpDeployPlan()
	f.setUpEvents()
	if err := os.RemoveAll(filepath.Join(f.root, deploysetup.SystemEventsDir())); err != nil {
		t.Fatal(err)
	}
	_, rep := f.repair("events-folders.var-spool-qhost-events-system")
	shown := strings.Join(rep.Display, "\n")
	if !strings.Contains(shown, "systemd-tmpfiles --create "+deploysetup.EventsTmpfilesConf) {
		t.Fatalf("display %v", rep.Display)
	}
	if err := rep.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestDropFolderWithTheWrongModeIsAnError(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	f.dir(deploysetup.SystemEventsDir(), 0o777)
	f.want("events-folders.var-spool-qhost-events-system", kit.SeverityError)
}

func TestStaleDropRuleIsAnError(t *testing.T) {
	f := newFixture(t)
	f.setUpDeploy()
	f.write(deploysetup.EventsTmpfilesConf, []byte("d /var/spool/qhost-events 0755 root root -\n"), 0o644)
	f.want("events-rule", kit.SeverityError)
}
