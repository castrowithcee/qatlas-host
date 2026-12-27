package hostservice

import (
	"net"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

// startStation is a host service as a control station with the purpose area control on or off.
func startStation(t *testing.T, areaOn bool) env {
	t.Helper()
	area := areaFile(t, areaOn)
	return startCfg(t, func(net.Conn) (uint32, error) { return 0, nil }, func(_ string, c *Config) {
		c.areaFile = area
		c.hostsTicker = func(time.Duration) (<-chan time.Time, func()) { return make(chan time.Time), func() {} }
	})
}

func deviceDo[R any](t *testing.T, e env, command string, args any) R {
	t.Helper()
	var res R
	if err := client.Do(t.Context(), e.endpoint, testwait.Scale(30*time.Second), command, args, &res); err != nil {
		t.Fatalf("%s: %v", command, err)
	}
	return res
}

func TestAServerIsANewDeviceAndProposesOne(t *testing.T) {
	host := pairclienttest.StartInvited(t, "office", "an invented backup key")
	old, device := startStation(t, true), startStation(t, true)
	deviceDo[control.RedeemResult](t, old, control.ControlRedeemCommand, control.RedeemArgs{Token: host.Token})
	req := deviceDo[control.DeviceRequestResult](t, device, control.ControlDeviceRequestCommand, control.DeviceRequestArgs{Name: "backup-desk"})
	list := deviceDo[control.DeviceProposeResult](t, old, control.ControlDeviceProposeCommand,
		control.DeviceProposeArgs{Text: req.Text, Role: control.StationRolePropose, Confirm: true})
	if list.Fingerprint != req.Fingerprint || len(list.Hosts) != 1 || list.Hosts[0].State != control.ProposalOpen {
		t.Fatalf("propose = %+v", list)
	}
	a := control.DeviceImportArgs{Text: list.Text, Confirm: true}
	if got := deviceDo[control.DeviceImportResult](t, device, control.ControlDeviceImportCommand, a); !got.AreaOn || got.Hosts[0].State != control.ProposalOpen {
		t.Fatalf("import = %+v", got)
	}
	if h := hostsOf(t, device, true); h.State != control.HostWaiting {
		t.Fatalf("host = %+v", h)
	}
	host.Decide(control.ProposalApplied, "")
	if h := hostsOf(t, device, true); h.State != control.HostReachable || h.Admission != "" {
		t.Fatalf("host after the admission = %+v", h)
	}
	if again := deviceDo[control.DeviceImportResult](t, device, control.ControlDeviceImportCommand, a); again.Hosts[0].Outcome != control.DeviceHostKept {
		t.Fatalf("second import = %+v", again)
	}
	noSecretInLog(t, old, req.Text, list.Text)
	noSecretInLog(t, device, req.Text, list.Text)
	if steps := deviceSteps(t, device); steps != 3 {
		t.Fatalf("%d entries of the device, want 3", steps)
	}
}

// deviceSteps counts the entries of the action log about a device, none of which names a station.
func deviceSteps(t *testing.T, e env) int {
	t.Helper()
	steps := 0
	for _, r := range e.entries(t) {
		if r.Entry.Action != auditlog.OperationControlDevice {
			continue
		}
		steps++
		if r.Entry.Result != auditlog.ResultSuccess || r.Entry.Station != "" {
			t.Errorf("entry = %+v", r.Entry)
		}
	}
	return steps
}

func TestWithTheAreaOffAListIsKeptAndNoHostIsAsked(t *testing.T) {
	host := pairclienttest.StartInvited(t, "office", "an invented backup key")
	old, device := startStation(t, true), startStation(t, false)
	deviceDo[control.RedeemResult](t, old, control.ControlRedeemCommand, control.RedeemArgs{Token: host.Token})
	req := deviceDo[control.DeviceRequestResult](t, device, control.ControlDeviceRequestCommand, control.DeviceRequestArgs{Name: "backup-desk"})
	list := deviceDo[control.DeviceProposeResult](t, old, control.ControlDeviceProposeCommand, control.DeviceProposeArgs{Text: req.Text, Role: control.StationRoleRead, Confirm: true})
	got := deviceDo[control.DeviceImportResult](t, device, control.ControlDeviceImportCommand, control.DeviceImportArgs{Text: list.Text, Confirm: true})
	if got.AreaOn || got.Hosts[0].Outcome != control.DeviceHostNew || got.Hosts[0].Role != control.StationRoleRead {
		t.Fatalf("import = %+v", got)
	}
	other := deviceDo[control.DeviceRequestResult](t, old, control.ControlDeviceRequestCommand, control.DeviceRequestArgs{Name: "desk"})
	wantCode(t, device.do(control.ControlDeviceProposeCommand, control.DeviceProposeArgs{Text: other.Text, Role: control.StationRoleRead}, nil), control.CodeControlAreaOff)
}

func TestOnlyRootBringsADeviceToTheHosts(t *testing.T) {
	e := start(t, 4100)
	wantCode(t, e.do(control.ControlDeviceRequestCommand, control.DeviceRequestArgs{Name: "laptop"}, nil), control.CodeNotRoot)
	wantCode(t, e.do(control.ControlDeviceProposeCommand, control.DeviceProposeArgs{Role: control.StationRoleRead}, nil), control.CodeNotRoot)
	wantCode(t, e.do(control.ControlDeviceImportCommand, control.DeviceImportArgs{}, nil), control.CodeNotRoot)
}
