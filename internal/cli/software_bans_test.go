package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestSoftwareBansListsTheBansAndNamesAToolThatIsNotThere(t *testing.T) {
	useHostFixture(t, 1000)
	startFakeService(t, fakeHandlers{})
	since := time.Date(2026, 3, 1, 11, 50, 0, 0, time.UTC)
	until := since.Add(10 * time.Minute)
	startFakeHostService(t, fakeHandlers{control.HostSoftwareBansCommand: func(json.RawMessage) any {
		return control.SoftwareBansResult{
			Tools:   []control.SoftwareBanTool{{Tool: "fail2ban", State: control.BanStateOK}},
			Bans:    []control.SoftwareBan{{Tool: "fail2ban", Jail: "sshd", Address: "192.0.2.7", Since: since, Until: &until}, {Tool: "fail2ban", Jail: "sshd", Address: "2001:db8::1", Since: since}},
			Skipped: 2}
	}})
	code, out, errOut := run(t, "software", "bans", "--output", "json")
	if code != 0 || !strings.Contains(out, `"tool":"fail2ban"`) || !strings.Contains(out, "2026-03-01T12:00:00Z") || !strings.Contains(out, `"until":""`) ||
		!strings.Contains(errOut, "2 jails or lines") {
		t.Fatalf("code %d, out %q, stderr %q", code, out, errOut)
	}
	startFakeHostService(t, fakeHandlers{control.HostSoftwareBansCommand: func(json.RawMessage) any {
		return control.SoftwareBansResult{Tools: []control.SoftwareBanTool{{Tool: "fail2ban", State: control.BanStateNotInstalled}}}
	}})
	if code, _, errOut := run(t, "software", "bans"); code != 0 || !strings.Contains(errOut, "fail2ban is not installed") {
		t.Errorf("not installed: code %d, stderr %q", code, errOut)
	}
}

func TestSoftwareBansNeedAnAdministrator(t *testing.T) {
	useHostFixture(t, 1001)
	if code, _, errOut := run(t, "software", "bans"); code != 1 || !strings.Contains(errOut, "reserved for administrators") {
		t.Errorf("code %d, stderr %q", code, errOut)
	}
}
