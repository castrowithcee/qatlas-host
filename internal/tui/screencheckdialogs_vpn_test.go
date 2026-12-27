package tui

import (
	"context"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/vpndetect"
	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// vpnOpen opens the VPN tab of the Network area on the invented read r as a person without root and runs steps. The
// actions are planned by stand-ins, so nothing reads or writes the state of the machine, and the sudo hook only records.
func vpnOpen(r vpnRead, steps func(*testing.T, *Model)) func(*testing.T, *Model) {
	return func(t *testing.T, m *Model) {
		personHost(m)
		m.ts.vpn.src = func(context.Context) (vpnRead, error) { return r, nil }
		standIn(t, m, hostchange.ActionVPNHubSetup, hostchange.ActionVPNJoin, hostchange.ActionVPNMemberInvite, hostchange.ActionVPNMemberAdd,
			hostchange.ActionVPNMemberRemove, hostchange.ActionVPNDeviceAdd, hostchange.ActionVPNHubExport, hostchange.ActionVPNHubImport,
			hostchange.ActionVPNHubRemove, hostchange.ActionVPNTakeOver, hostchange.ActionRecipeInstall)
		drain(m, m.enter(areaNetwork))
		m.ts.vpn.dnsSrc = nil
		steps(t, m)
	}
}

// vpnOpenUntil is the end of the invented invitations. The tab judges them by the clock of the machine, not by the fixed
// one of the screens, so it lies far ahead and the tab always shows the invitations as open.
var vpnOpenUntil = time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)

// hubOf is the read of a hub with a member and two open invitations.
func hubOf() vpnRead {
	r := hubRead(vpnOpenUntil)
	r.invites = append(r.invites, vpnhub.Invite{ID: "fedcba9876543210", Name: "web-2", Address: "10.99.0.5", Expires: vpnOpenUntil})
	return r
}

// vpnDialogCases are the forms and questions of the VPN tab: setting up and joining, the members and their devices,
// moving the hub and taking over WireGuard that was found.
func vpnDialogCases() []screenCase {
	keysOn := func(r vpnRead, ks ...string) func(*testing.T, *Model) {
		return vpnOpen(r, func(_ *testing.T, m *Model) { send(m, ks...) })
	}
	device := func(ks ...string) func(*testing.T, *Model) {
		return vpnOpen(hubOf(), func(t *testing.T, m *Model) {
			m.root = (&fakeRoot{report: appliedReport(hostchange.ActionVPNDeviceAdd),
				stderr: "reload ok\n" + deviceConf(t, deviceDemoPrivate, "") + "done\n"}).hook()
			send(m, seq(keys("D"), typed("phone"), keys("ctrl+s", "y"), ks)...)
		})
	}
	found := vpnRead{detected: vpndetect.Report{Root: true, WireGuard: []vpndetect.WireGuard{demoFoundHub()}}}
	return []screenCase{
		{id: "title:title.vpnsetup", window: true, open: keysOn(vpnRead{}, "n")},
		{id: "title:title.vpnjoin", window: true, open: keysOn(vpnRead{}, "J")},
		{id: "title:title.vpninvite", window: true, open: keysOn(hubOf(), "n")},
		{id: "title:title.vpnaccept", window: true, open: keysOn(hubOf(), "A")},
		{id: "title:title.vpnmemberremove", window: true, open: keysOn(hubOf(), "x")},
		{id: "title:title.vpncopy", window: true, open: keysOn(hubOf(), "c")},
		{id: "title:title.vpndevice", window: true, open: keysOn(hubOf(), "D")},
		{id: "title:title.vpndeviceshown", window: true, open: device()},
		{id: "title:title.vpndevicefile", window: true, open: device("y")},
		{id: "title:title.vpnmoveexport", window: true, open: keysOn(hubOf(), "M")},
		{id: "title:title.vpnmoveimport", window: true, open: keysOn(vpnRead{wireGuardOn: true}, "I")},
		{id: "title:title.vpntakeover", window: true, open: keysOn(found, "W")},
	}
}
