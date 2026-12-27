package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
)

// profilesOpen opens the Profiles page over the invented profile source src and presses keys on it. The assigned
// layers are set on the page: the profile folder of the run stays empty.
func profilesOpen(src *fakeProfileSource, assigned []profile.Layer, keys ...string) func(*testing.T, *Model) {
	return func(_ *testing.T, m *Model) {
		personHost(m)
		m.set.profilePage.host = src
		send(m, toProfiles...)
		m.set.profilePage.assigned = assigned
		send(m, keys...)
	}
}

// profileExportOpen opens the Profiles page where sudo answers an export with answer, and presses keys on it.
func profileExportOpen(answer string, keys ...string) func(*testing.T, *Model) {
	return func(t *testing.T, m *Model) {
		profilesOpen(&fakeProfileSource{}, nil)(t, m)
		f := &fakeRoot{report: answer}
		m.root = f.hook()
		send(m, keys...)
	}
}

// settingsDialogCases are the dialogs and forms of the settings of the host: backups, notification channels, the
// vault, the storage, the window of the deploy services and the profiles.
func settingsDialogCases() []screenCase {
	return []screenCase{
		{id: "title:title.hostbackups", window: true, backend: hostBackupBackend(hostBackupsOffInfo), open: dialog(seq(toHostBackups, keys("e"))...)},
		{id: "title:title.notify", window: true, backend: settingsBackend, open: dialog(seq(toNotify, keys("n"))...)},
		{id: "title:title.notifydetail", window: true, backend: settingsBackend, open: dialog(seq(toNotify, keys("n"), typed("hook"), keys("ctrl+s"))...)},
		{id: "title:title.notifyedit", window: true, backend: settingsBackend, open: dialog(seq(toNotify, keys("down", "e"))...)},
		{id: "title:title.schedule", window: true, backend: settingsBackend, open: dialog(seq(toSchedule, retype("02:30"), keys("ctrl+s"))...)},
		{id: "title:title.storageclean", window: true, backend: storageBackend, open: dialog(seq(toStorage, keys("u"))...)},
		{id: "title:title.storageentry", window: true, backend: storageBackend, open: dialog(seq(toStorage, keys("enter"))...)},
		{id: "title:title.vaultunlock", window: true, backend: vaultBackend(lockedStrict), open: dialog(seq(toHostNotify, keys("$"))...)},
		{id: "title:title.vaultchange", window: true, backend: vaultBackend(control.VaultStatusResult{State: control.VaultOpen}),
			open: dialog(seq(toHostNotify, keys("$"))...)},
		{id: "title:title.vaultsetup", window: true, backend: vaultBackend(plainVault), open: dialog(seq(toHostNotify, keys("$"))...)},
		{id: "title:title.window.own", window: true, backend: twoWindowsBackend, open: dialogAsRoot(seq(toWindowPage, keys("I", "n"))...)},
		{id: "title:title.window.ownset", window: true, backend: twoWindowsBackend,
			open: dialogAsRoot(seq(toWindowPage, keys("I", "n", "tab", "backspace", "backspace", "backspace", "backspace", "backspace"), typed("06:15"), keys("ctrl+s"))...)},
		{id: "title:title.window.reset", window: true, backend: twoWindowsBackend, open: dialogAsRoot(seq(toWindowPage, keys("I", "d"))...)},
		{id: "title:title.profileassign", window: true, open: profilesOpen(&fakeProfileSource{}, nil, "n")},
		{id: "title:title.profileremove", window: true, open: profilesOpen(&fakeProfileSource{}, []profile.Layer{profile.LayerRole}, "d")},
		{id: "title:title.profilesource", window: true, open: profilesOpen(&fakeProfileSource{}, nil, "b")},
		{id: "title:title.profilesourceremove", window: true, open: profilesOpen(demoSourceState(), nil, "z")},
		{id: "title:title.driftpassword", window: true, open: func(t *testing.T, m *Model) {
			profilesOpen(&fakeProfileSource{}, nil)(t, m)
			m.openDriftPassword(profile.Source{Block: "admin", Layer: profile.LayerBase},
				control.ProfileStep{Action: hostchange.ActionUserCreate, Args: []string{"demo-user", hostchange.OptionAdmin}, Password: true})
		}},
		{id: "title:title.profileexport", window: true, open: profileExportOpen(answerProfile(exportedProfile), "X")},
		{id: "title:title.profileexportadmin", window: true, open: profileExportOpen(`{"admins":["demo-one","demo-two"]}`, "X")},
		{id: "title:title.profilesave", window: true, open: profileExportOpen(answerProfile(exportedProfile), "X", "y")},
		{id: "title:title.profiletake", window: true, open: profilesOpen(demoSourceState(), nil, "E")},
	}
}
