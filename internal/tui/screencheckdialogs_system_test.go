package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-kit/exteditor"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"github.com/castrowithcee/qatlas-kit/uiprefs"
)

// systemOpen leads a person without root to the System area and runs steps on it; the sudo hook only records.
func systemOpen(steps func(*testing.T, *Model)) func(*testing.T, *Model) {
	return func(t *testing.T, m *Model) {
		personHost(m)
		m.prefs.Editor = ""
		m.savePrefs = func(uiprefs.Prefs) error { return nil }
		send(m, "go:system")
		steps(t, m)
	}
}

// userChange opens the change of the account name, picked by its ID.
func userChange(name, change string) func(*testing.T, *Model) {
	return systemOpen(func(t *testing.T, m *Model) {
		toUser(t, m, name)
		pickChangeRow(t, m, change)
	})
}

// editOpen starts the edit of the file p in the folders page, with the invented editor.
func editOpen(unknownEditor bool, p string, after func(*testing.T, *Model)) func(*testing.T, *Model) {
	return systemOpen(func(t *testing.T, m *Model) {
		toFolderPage(t, m)
		fakeEdit(t, m)
		// Sudo reads the invented file only; a path the tree does not hold is answered as nothing.
		m.root = (&fakeRoot{reports: func(args []string) string {
			if _, ok := demoTree[args[len(args)-1]]; ok {
				return demoHostFile(t, args[len(args)-1])
			}
			return "{}"
		}}).hook()
		if unknownEditor {
			m.prefs.Editor = screenEditor
		}
		drain(m, m.editFile(m.hostFiles(), p, kittui.FileRegular))
		if after != nil {
			after(t, m)
		}
	})
}

// systemDialogCases are the dialogs and forms of the System area, on the invented accounts, folders and files.
func systemDialogCases() []screenCase {
	return []screenCase{
		{id: "title:title.addgroups", window: true, open: userChange("ben", chgAddGroups)},
		{id: "title:title.addkey", window: true, open: userChange("ben", chgAddKey)},
		{id: "title:title.deleteuser", window: true, open: systemOpen(func(t *testing.T, m *Model) {
			toUser(t, m, "cleo")
			send(m, "d")
		})},
		{id: "title:title.changefolder", window: true, open: systemOpen(func(t *testing.T, m *Model) {
			toFolderPage(t, m)
			showFolder(t, m, "/srv/media")
			send(m, "e")
		})},
		{id: "title:title.changeacl", window: true, open: systemOpen(func(t *testing.T, m *Model) {
			fakeACLFolders(m)
			toFolderPage(t, m)
			showFolder(t, m, "/srv/media")
			send(m, "a")
		})},
		{id: "title:title.filecopy", window: true, open: systemOpen(func(t *testing.T, m *Model) {
			toFolderPage(t, m)
			send(m, "c")
		})},
		{id: "title:title.filenew", window: true, open: systemOpen(func(t *testing.T, m *Model) {
			toFolderPage(t, m)
			send(m, "n")
		})},
		{id: "title:title.filerename", window: true, open: systemOpen(func(t *testing.T, m *Model) {
			toFolderPage(t, m)
			send(m, "r")
		})},
		{id: "title:title.edittraces", window: true, open: editOpen(true, "/etc/hosts", nil)},
		{id: "title:title.editinvalid", window: true, open: editOpen(false, "/etc/demo-app/app.yaml", func(_ *testing.T, m *Model) {
			edited(m, exteditor.ChangedMsg{Text: []byte("services: [web\n")})
		})},
	}
}

// hostSettingDialogCases are the dialogs of the host settings: updates, display name, history and free commands.
func hostSettingDialogCases() []screenCase {
	return []screenCase{
		{id: "title:title.autoupdates", window: true, open: systemOpen(func(t *testing.T, m *Model) {
			m.autoSrc = autoSource(demoAutoMissing(), nil)
			useAutoRegistry(t, m)
			toUpdatesPage(t, m, demoUpdates(), nil)
			send(m, "e")
		})},
		{id: "title:title.rebootpackages", window: true, open: systemOpen(func(t *testing.T, m *Model) {
			toUpdatesPage(t, m, demoRebootMany(), nil)
			send(m, "p")
		})},
		{id: "title:title.displayname", window: true, open: systemOpen(func(t *testing.T, m *Model) {
			m.backend.(*fakeBackend).setDisplayName(DisplayNameInfo{})
			readSwitch(m, demoFreeProposals(t, false))
			send(m, "go:settings")
			// The field is the one the name is typed into; the keys lead to it at any size.
			for range 40 {
				if m.set.form.form.Focused() == fieldDisplayName {
					break
				}
				send(m, "down")
			}
			send(m, typed("Shop production")...)
			send(m, "ctrl+s")
		})},
		{id: "title:title.history", window: true, open: systemOpen(func(t *testing.T, m *Model) {
			toHistoryField(t, m, demoHistory(t))
			send(m, "pick:next", "ctrl+s")
		})},
		{id: "title:title.freeswitch", window: true, open: systemOpen(func(t *testing.T, m *Model) {
			readSwitch(m, demoFreeProposals(t, false))
			send(m, "go:settings")
			for range 40 {
				if m.set.form.form.Focused() == fieldFreeCmds {
					break
				}
				send(m, "down")
			}
			send(m, "pick:prev", "ctrl+s")
		})},
		{id: "title:title.freerun", window: true, open: systemOpen(func(t *testing.T, m *Model) {
			toFreeProposal(t, m, demoFreeProposals(t, true))
			send(m, "y")
		})},
		{id: "title:title.freeresult", window: true, open: systemOpen(func(t *testing.T, m *Model) {
			f := &fakeRoot{report: freeReport, runErr: exitError(t, 1)}
			m.root = f.hook()
			toFreeProposal(t, m, demoFreeProposals(t, true))
			send(m, "y", "y")
		})},
	}
}
