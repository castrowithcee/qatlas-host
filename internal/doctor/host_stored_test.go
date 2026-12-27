package doctor

import (
	"strings"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const channelsFile = "/var/lib/qhost/notify-channels.json"

func TestHostChannelsFileOfANewerFormatIsAFindingWithoutARepair(t *testing.T) {
	f := newFixture(t)
	f.want("host-stored", kit.SeverityOK)

	f.write(channelsFile, []byte(`{"schema":99,"channels":[]}`), 0o600)
	got := f.want("host-stored.var-lib-qhost-notify-channels-json", kit.SeverityError)
	if got.Subject != channelsFile || !strings.Contains(got.Cause, "format number 99") || !strings.Contains(got.Cause, "reads 19") {
		t.Errorf("finding %+v", got)
	}
	// The action that sets a state file aside does not reach the state directory of the host service.
	if got.Repair != nil || strings.Contains(got.NextStep, "qhost doctor host-stored") {
		t.Errorf("finding offers a repair: %+v", got)
	}
}

func TestHostChannelsFileIsReadThroughTheServiceWithoutRoot(t *testing.T) {
	f := newFixture(t)
	a := f.asAdmin()
	a.answers["host state.check"] = func(result any) error {
		*result.(*control.StateCheckResult) = control.StateCheckResult{Refusals: []control.StateRefusal{
			{File: channelsFile, Kind: control.StateRefusalFormat, Field: "schema", Found: 99, Present: true, Expected: 5}}}
		return nil
	}
	got := f.want("host-stored.var-lib-qhost-notify-channels-json", kit.SeverityError)
	if !strings.Contains(got.Cause, "format number 99") {
		t.Errorf("cause %q", got.Cause)
	}
}
