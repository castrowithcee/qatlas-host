package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/host/breakin"
)

func TestReactionUnitsAreRepairedByThePlanOfTheUpdate(t *testing.T) {
	f := newFixture(t)
	f.want("reaction-unit", kit.SeverityOK)
	r := deploysetup.BreakInReaction()
	_ = os.Remove(filepath.Join(f.root, r.TemplatePath))
	f.want("reaction-unit.content", kit.SeverityError)
	if _, rep := f.repair("reaction-unit.content"); !strings.Contains(strings.Join(rep.Display, "|"), "write "+r.TemplatePath+" (mode 0644)|systemctl daemon-reload|") {
		t.Fatalf("display %v", rep.Display)
	}
}

func TestASettingInDoubtCountsAsOffAndIsNamed(t *testing.T) {
	f := newFixture(t)
	f.want("reaction-setting", kit.SeverityOK)
	f.write(breakin.SettingFile, breakin.Setting{On: true, BlockTime: breakin.DefaultBlockTime}.Content(), 0o640)
	f.want("reaction-setting", kit.SeverityOK)
	f.write(breakin.SettingFile, []byte("{"), 0o640)
	f.want("reaction-setting.file", kit.SeverityError)
}
