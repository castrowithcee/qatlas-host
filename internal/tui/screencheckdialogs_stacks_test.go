package tui

import (
	"testing"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// moveOpen opens the question of moving the foreign project into a source, with a preview of the move from the
// recording sudo hook.
func moveOpen(multi bool) func(*testing.T, *Model) {
	return func(t *testing.T, m *Model) {
		personHost(m)
		f := &fakeRoot{}
		if multi {
			f.report = jsonOf(t, map[string]any{"into": moveSource, "projects": defaultPreviews()})
		} else {
			f.report = jsonOf(t, movePreview(nil))
		}
		m.root = f.hook()
		if multi {
			send(m, "go:containers", "M", "x", "Z")
			return
		}
		send(m, "go:containers")
		m.ctList.Select(kittui.ItemID("legacy-blog-db-1"))
		send(m, "n", "pick:next", "ctrl+s")
	}
}

// stackDialogCases are the dialogs and forms of the stack folders, the stack detail and the stack settings.
func stackDialogCases() []screenCase {
	return []screenCase{
		{id: "title:move.title", window: true, backend: moveBackend, open: moveOpen(false)},
		{id: "title:multi.title", window: true, backend: multiBackend, open: moveOpen(true)},
		{id: "title:title.adopt", window: true, backend: func() *fakeBackend { return adoptBackend(localResult(foreignStack())) },
			open: func(_ *testing.T, m *Model) {
				personHost(m)
				send(m, "go:containers")
				// The groups come in the order of their localized state: the project is marked by name.
				m.ctList.Select(kittui.ItemID("legacy-blog-db-1"))
				send(m, "n")
			}},
		{id: "title:title.cancelrun", window: true, open: dialogAsRoot("end", "up", "x")},
		{id: "title:title.cred", window: true, backend: settingsBackend, open: dialog(seq(toCreds, keys("n"))...)},
		{id: "title:title.follow", window: true, backend: divergedBackend, open: func(t *testing.T, m *Model) {
			rootHost(m)
			send(m, "go:stacks")
			onFolder(t, m, stackDir)
			send(m, "o")
		}},
		{id: "title:title.folders", window: true, backend: foldersBackend, open: func(t *testing.T, m *Model) {
			personHost(m)
			send(m, "go:stacks")
			onFolder(t, m, stackDir)
			send(m, "F")
		}},
		{id: "title:title.folderadd", window: true, backend: foldersBackend, open: dialog("go:stacks", "n")},
		{id: "title:title.discard", window: true, backend: foldersBackend, open: dialog("go:stacks", "n", "a", "esc")},
		{id: "title:title.folderurl", window: true, backend: emptyBackend, open: dialogAsRoot(seq(addKeys(emptyDir), keys("w"))...)},
		{id: "title:title.compose", window: true, backend: backupBackend, open: dialog(toComposeForm...)},
		{id: "title:title.composefiles", window: true, backend: backupBackend, open: dialog(seq(toComposeForm, keys("enter"))...)},
		{id: "title:title.backup", window: true, backend: backupBackend, open: dialog(toVolumes...)},
		{id: "title:title.backuppaths", window: true, backend: backupBackend, open: dialog(seq(toBackupForm, keys("down", "enter"))...)},
		{id: "title:title.backupcommand", window: true, backend: backupBackend, open: dialog(seq(toCommand, keys("enter"))...)},
		{id: "title:title.checkform", window: true, backend: updateBackend, open: dialog(toCheckForm...)},
		{id: "title:title.changelog", window: true, backend: updateBackend, open: dialog(seq(toChangelog, keys("enter"))...)},
		{id: "title:title.datadirs", window: true, backend: dataDirBackend, open: dialogAsRoot(toDataDirs...)},
		{id: "title:title.grant", window: true, backend: detailGrantBackend, open: dialog(toGrantForm...)},
		{id: "title:title.grantremove", window: true, backend: detailGrantBackend, open: dialog("enter", "g", "enter")},
		{id: "title:title.grantexpiry", window: true, backend: func() *fakeBackend {
			return grantBackend(grantContent(control.GrantActionStackRestart, "2030-01-31", grantReason))
		}, open: dialog("go:proposals", "enter", "e")},
		{id: "title:setting.done.title", window: true, backend: storageBackend, open: func(_ *testing.T, m *Model) {
			personHost(m)
			m.root = (&fakeRoot{report: `[{"service":"host","store":"metrics.db","freed":"0B","note":"not compacted","freed_bytes":0,"code":"no-space","message":"the folder has 1.0M free"},` +
				`{"service":"system","store":"audit/","freed":"1.0K","note":"","freed_bytes":1024,"code":"","message":""}]`}).hook()
			send(m, seq(toStorage, keys("u", "y"))...)
		}},
		{id: "title:title.hook", window: true, backend: hookBackend(HookServiceInfo{}), open: dialogAsRoot(seq(toHooks, keys("n"))...)},
	}
}
