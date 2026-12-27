package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// userDialogCases are the dialogs and forms of the accounts in the System area, over the invented accounts.
func userDialogCases() []screenCase {
	return []screenCase{
		{id: "title:title.newuser", window: true, open: systemOpen(func(_ *testing.T, m *Model) { send(m, "n") })},
		{id: "title:title.lockuser", window: true, open: systemOpen(func(t *testing.T, m *Model) {
			runningProcess(t, m, 4711, 1002, "sleep", "sleep 600")
			toUser(t, m, "cleo")
			pickChangeRow(t, m, chgLock)
		})},
		{id: "title:title.removegroups", window: true, open: systemOpen(func(t *testing.T, m *Model) {
			for i := range m.sys.users {
				if m.sys.users[i].Name == "ben" {
					m.sys.users[i].Groups = append(m.sys.users[i].Groups, "backup-ops", "media")
				}
			}
			m.fillSystem()
			toUser(t, m, "ben")
			pickChangeRow(t, m, chgRemoveGroups)
		})},
		{id: "title:title.removekey", window: true, open: systemOpen(func(t *testing.T, m *Model) {
			m.root = (&fakeRoot{report: `{"name":"cleo","ssh_keys":[{"type":"ssh-ed25519","comment":"demo@example.test","fingerprint":"SHA256:` +
				strings.Repeat("A", 43) + `"}]}`}).hook()
			toUser(t, m, "cleo")
			pickChangeRow(t, m, chgRemoveKey)
		})},
		{id: "title:title.usersecret", window: true, open: userChange("cleo", chgSecret)},
	}
}

// groupDialogCases are the dialogs of the groups, the control stations and the proposals of the host.
func groupDialogCases() []screenCase {
	group := func(name string, keys ...string) func(*testing.T, *Model) {
		return systemOpen(func(t *testing.T, m *Model) {
			toGroup(t, m, name)
			send(m, keys...)
		})
	}
	station := func(steps func(*testing.T, *Model)) func(*testing.T, *Model) {
		return systemOpen(func(t *testing.T, m *Model) {
			toStationsPage(t, m, demoStations())
			steps(t, m)
		})
	}
	proposal := func(id string, keys ...string) func(*testing.T, *Model) {
		return systemOpen(func(t *testing.T, m *Model) {
			toProposalsPage(t, m, demoHostProposals(t))
			markProposal(t, m, id)
			send(m, keys...)
		})
	}
	return []screenCase{
		{id: "title:title.newgroup", window: true, open: group("media", "n")},
		{id: "title:title.members", window: true, open: group("media", "e")},
		{id: "title:title.renamegroup", window: true, open: group("media", "r")},
		{id: "title:title.hostchange", window: true, open: userChange("cleo", chgAdminOn)},
		{id: "title:title.hostresult", window: true, open: systemOpen(func(t *testing.T, m *Model) {
			toUser(t, m, "cleo")
			pickChangeRow(t, m, chgLock)
			send(m, "y")
		})},
		{id: "title:title.readroot", window: true, open: systemOpen(func(t *testing.T, m *Model) {
			toFolderPage(t, m)
			browseTo(t, m, "/etc/secret-demo")
		})},
		{id: "title:title.stationaccess", window: true, open: station(func(_ *testing.T, m *Model) {
			m.snap.engines = []string{control.EngineSystem, "rootless:alice", "rootless:bob"}
			m.backend = accessBackend{m.backend.(*fakeBackend), map[string]control.StationAccessInfo{"rootless:alice": {}, "rootless:bob": {On: true}}}
			send(m, "R", "s")
		})},
		{id: "title:title.stationperm", window: true, open: station(func(t *testing.T, m *Model) {
			m.stationGrants = fakeGrants{}
			send(m, "down", "enter", "enter")
		})},
		{id: "title:title.stationall", window: true, open: station(func(t *testing.T, m *Model) {
			m.stationGrants = fakeGrants{}
			withStationStacks(m.backend.(*fakeBackend))
			send(m, "down", "enter")
			toStationRow(m, offerRowPrefix+"rootless:demo")
			send(m, "enter")
		})},
		{id: "title:title.stationinvite", window: true, open: station(func(_ *testing.T, m *Model) { send(m, "n") })},
		{id: "title:title.stationtoken", window: true, open: station(func(t *testing.T, m *Model) {
			m.root = (&fakeRoot{report: inviteReport(demoPairToken(t, testNow.Add(time.Hour)))}).hook()
			send(m, seq(keys("n"), typed("camp"), keys("ctrl+s", "y"))...)
		})},
		{id: "title:title.stationpair", window: true, open: station(func(_ *testing.T, m *Model) { send(m, "p") })},
		{id: "title:title.hostproppassword", window: true, open: proposal(propCreate, "y")},
		{id: "title:title.hostproposal", window: true, open: proposal(propDocker, "enter")},
	}
}

// offerDialogCases are the view of a profile that a control station proposes, its approval and its result.
func offerDialogCases() []screenCase {
	offer := func(run string, keys ...string) func(*testing.T, *Model) {
		return systemOpen(func(t *testing.T, m *Model) {
			f, h := &fakeRoot{root: true}, offerProposals(t, offerText)
			m.root = f.hook()
			useOffer(t, m, f, h, demoOffer(t, h), run)
			send(m, keys...)
		})
	}
	return []screenCase{
		{id: "title:title.profileoffer", window: true, open: offer("", "enter")},
		{id: "title:title.profileofferapprove", window: true, open: offer("", "y")},
		{id: "title:title.profileofferdone", window: true, open: offer(offerRows("applied", "left-out", "applied", "applied", "waits"), "y", "tab", "tab", "space", "y")},
	}
}
