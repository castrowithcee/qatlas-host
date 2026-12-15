package doctor

import (
	"context"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/host/sudolink"
)

func TestSudoLinkIsCheckedAndRepairedOnTheRHELFamily(t *testing.T) {
	f := newFixture(t)
	f.write("/etc/os-release", []byte("ID=rocky\nID_LIKE=\"rhel centos fedora\"\n"), 0o644)
	f.dir("/usr/bin", 0o755)
	f.want("sudo-link.state", kit.SeverityWarning)
	_, rep := f.repair("sudo-link.state")
	if err := rep.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.want("sudo-link", kit.SeverityOK)
}

func TestSomethingElseInThePlaceOfTheSudoLinkHasNoRepair(t *testing.T) {
	f := newFixture(t)
	f.write("/etc/os-release", []byte("ID=rocky\nID_LIKE=\"rhel centos fedora\"\n"), 0o644)
	f.write(sudolink.Path, []byte("other"), 0o755)
	if got := f.want("sudo-link.state", kit.SeverityWarning); got.Repair != nil {
		t.Errorf("repair %v", got.Repair.Display)
	}
}
