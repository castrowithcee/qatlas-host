package tui

import "testing"

// The goldens of the pages of the stack detail with the focus on the sub-tab line, outside the form. The forms
// with the focus inside are the goldens of their keys: detail.update.form, detail.backup.form, detail.compose.form
// and detail.check.form.

func TestGoldenDetailPageRules(t *testing.T) {
	goldenUpdate(t, "detail.page.rules", updateBackend, "enter", "up", "right")
}

func TestGoldenDetailPageBackup(t *testing.T) {
	goldenUpdate(t, "detail.page.backup", backupBackend, "enter", "up", "right", "right")
}

func TestGoldenDetailPageCompose(t *testing.T) {
	goldenUpdate(t, "detail.page.compose", backupBackend, "enter", "up", "right", "right", "right")
}

func TestGoldenDetailPageCheck(t *testing.T) {
	goldenUpdate(t, "detail.page.check", updateBackend, "enter", "up", "left")
}

// Leaving a page form with an unsaved change asks first.
func TestGoldenDetailPageLeaveQuestion(t *testing.T) {
	goldenUpdate(t, "detail.page.leave", updateBackend, "enter", "e", "pick:next", "up")
}
