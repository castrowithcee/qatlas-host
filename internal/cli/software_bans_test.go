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
			Bans:    []control.SoftwareBan{{Tool: "fail2ban", Jail: "sshd", Address: "192.0.2.7", Since: &since, Until: &until}, {Tool: "fail2ban", Jail: "sshd", Address: "2001:db8::1", Since: &since}},
			Skipped: 2}
	}})
	code, out, errOut := run(t, "software", "bans", "--output", "json")
	if code != 0 || !strings.Contains(out, `"tool":"fail2ban"`) || !strings.Contains(out, "2026-03-01T12:00:00Z") || !strings.Contains(out, `"until":""`) ||
		!strings.Contains(errOut, "2 jails, lines or decisions") {
		t.Fatalf("code %d, out %q, stderr %q", code, out, errOut)
	}
	startFakeHostService(t, fakeHandlers{control.HostSoftwareBansCommand: func(json.RawMessage) any {
		return control.SoftwareBansResult{Tools: []control.SoftwareBanTool{{Tool: "fail2ban", State: control.BanStateNotInstalled}}}
	}})
	if code, _, errOut := run(t, "software", "bans"); code != 0 || !strings.Contains(errOut, "fail2ban is not installed") {
		t.Errorf("not installed: code %d, stderr %q", code, errOut)
	}
}

func TestSoftwareBansNameEveryToolThatIsNotReadAndTwoToolsThatBothBlock(t *testing.T) {
	useHostFixture(t, 1000)
	startFakeService(t, fakeHandlers{})
	until := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	tools := []control.SoftwareBanTool{{Tool: "fail2ban", State: control.BanStateOK}, {Tool: "crowdsec", State: control.BanStateOK}}
	startFakeHostService(t, fakeHandlers{control.HostSoftwareBansCommand: func(json.RawMessage) any {
		return control.SoftwareBansResult{Tools: tools, Bans: []control.SoftwareBan{{Tool: "crowdsec", Jail: "cscli", Address: "198.51.100.0/24", Until: &until}}}
	}})
	code, out, errOut := run(t, "software", "bans", "--output", "json")
	if code != 0 || !strings.Contains(out, `"since":""`) || !strings.Contains(out, `"address":"198.51.100.0/24"`) ||
		!strings.Contains(errOut, "fail2ban and CrowdSec both run") || strings.Contains(errOut, "warning") {
		t.Fatalf("code %d, out %q, stderr %q", code, out, errOut)
	}
	for state, want := range map[string]string{
		control.BanStateNoReadKey:    "qhost has no read key that crowdsec accepts",
		control.BanStateVaultLocked:  "the vault of the host service, which is locked",
		control.BanStateNotRunning:   "crowdsec is not running",
		control.BanStateNotInstalled: "crowdsec is not installed",
	} {
		tools[1].State = state
		_, _, errOut := run(t, "software", "bans")
		both := state == control.BanStateNoReadKey || state == control.BanStateVaultLocked
		if !strings.Contains(errOut, want) || strings.Contains(errOut, "both run") != both {
			t.Errorf("%s: stderr %q", state, errOut)
		}
	}
}

func TestSoftwareUnbanTakesTheToolFirst(t *testing.T) {
	useHostFixture(t, 0)
	for _, args := range [][]string{{"sshd", "192.0.2.7"}, {"fail2ban", "192.0.2.7"}, {"crowdsec", "sshd", "192.0.2.7"}, {"other", "192.0.2.7"}} {
		if code, _, errOut := run(t, append([]string{"software", "unban"}, args...)...); code != 2 || !strings.Contains(errOut, "fail2ban with a jail") {
			t.Errorf("%q: code %d, stderr %q", args, code, errOut)
		}
	}
}

func TestSoftwareBansNeedAnAdministrator(t *testing.T) {
	useHostFixture(t, 1001)
	if code, _, errOut := run(t, "software", "bans"); code != 1 || !strings.Contains(errOut, "reserved for administrators") {
		t.Errorf("code %d, stderr %q", code, errOut)
	}
}
