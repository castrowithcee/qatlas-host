package tui

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-kit/exteditor"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// detailDialogCases are the dialogs, forms and pickers of the stack detail: webhooks, the proxy join, versions,
// secrets, restore and rollback, the update rules and the move of a stack. The first stack of the list is opened.
func detailDialogCases() []screenCase {
	webhook := hookStackFor(hookRunning, nil, "webhook")
	twoWebhooks := hookStackFor(hookRunning, twoHooks, "webhook")
	network := func(state string) func() *fakeBackend { return networkBackend(networkStates[state]) }
	return []screenCase{
		{id: "title:title.hookadd", window: true, backend: webhook, open: dialog(seq(toDetail, keys("h"))...)},
		{id: "title:title.hookremove", window: true, backend: twoWebhooks, open: dialog(seq(toDetail, keys("j", "enter"))...)},
		{id: "title:title.hooksecret", window: true, backend: webhook, open: dialogAsRoot(seq(toDetail, keys("h", "y"))...)},
		{id: "title:title.netjoin", window: true, backend: network("none"), open: dialog("enter", "+", "enter")},
		{id: "title:title.netjoined", window: true, backend: network("none"), open: dialogAsRoot("enter", "+", "enter", "y")},
		{id: "title:title.netleave", window: true, backend: network("file"), open: dialog("enter", "E")},
		{id: "title:title.netadopt", window: true, backend: network("compose"), open: dialog("enter", "a")},
		{id: "title:title.promote", window: true, backend: settingsBackend, open: dialog(seq(promoteFromDetail, keys("enter"))...)},
		{id: "title:title.movecheck", window: true, backend: moveCheckBackend(moveCheckFull, nil), open: dialog("enter", "X")},
		{id: "title:title.secret", window: true, backend: settingsBackend, open: dialog(secretFormKeys()...)},
		{id: "title:title.secretdelete", window: true, backend: settingsBackend, open: dialog(seq(toSecretPick, keys("down", "enter"))...)},
		{id: "title:title.settingsremove", window: true, backend: updateBackend, open: dialog("enter", "s")},
		{id: "title:title.restore", window: true, backend: settingsBackend, open: dialog(seq(toRestore, keys("enter"))...)},
		{id: "title:title.rollback", window: true, backend: returnBackend, open: dialog(rollbackFromRuns...)},
		{id: "title:title.tags", window: true, backend: updateBackend, open: dialog(seq(toTags, keys("enter"))...)},
		{id: "title:title.line", window: true, backend: updateBackend, open: dialog(seq(toLine, keys("enter"))...)},
		{id: "title:title.updaterules", window: true, backend: updateBackend, open: dialog(toUpdateForm...)},
	}
}

// folderDialogCases are the dialogs of a stack folder and its files: choosing unclear files, the deploy key, the
// refusal of uncommitted changes, the merge and the conflict, the history and a stack port.
func folderDialogCases() []screenCase {
	return []screenCase{
		{id: "title:title.include", window: true, backend: unclearBackend, open: dialogAsRoot(seq(addKeys(filesDir), keys("c", "space"))...)},
		{id: "title:title.key", window: true, backend: oneFolderBackend, open: dialog(seq(toKey, keys("e", "down"), typed(hiddenA), keys("ctrl+s"))...)},
		{id: "title:title.localchanges", window: true, backend: uncommittedBackend, open: func(t *testing.T, m *Model) {
			rootHost(m)
			selectStack(t, m, "demo-stack")
			m.set.busy = true
			m.settingFailed(settingMsg{gen: m.set.gen, name: "demo-stack", err: control.NewError(control.CodeLocalChanges, "commit or discard them first")})
		}},
		{id: "title:title.merge", window: true, backend: divergedBackend, open: func(t *testing.T, m *Model) {
			rootHost(m)
			send(m, "go:stacks")
			onFolder(t, m, stackDir)
			send(m, "M")
		}},
		{id: "title:title.show", window: true, backend: historyBackend, open: dialog("up", "h", "D")},
		{id: "title:title.stackport", window: true, backend: func() *fakeBackend { return blockedPortBackend(8080, 9000) }, open: dialog("enter", "P")},
		{id: "title:title.replace", window: true, open: editOpen(false, "/etc/demo-app/logo.bin", nil)},
		{id: "title:title.secretssaved", window: true, backend: stackFilesBackend, open: func(t *testing.T, m *Model) {
			personHost(m)
			m.root = (&fakeRoot{reports: func(argv []string) string {
				if slices.Contains(argv, "apply") {
					return appliedReport("file.write")
				}
				return stackReports(argv)
			}}).hook()
			send(m, "up", "I")
			fakeEditIn(t, m, &m.sf.view)
			openStackEntries(t, m, "demo-stack/secrets.env")
			send(m, "e")
			edited(m, exteditor.ChangedMsg{Text: []byte("DB_PASSWORD=demo\n")})
			send(m, "y", "enter")
		}},
	}
}
