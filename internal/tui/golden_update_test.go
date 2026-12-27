package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The goldens of the update rules form: 80x24 and 120x40, in English and German.

// goldenFormSizes are the columns and rows of the settings form goldens by size name.
var goldenFormSizes = map[string][2]int{"narrow": {80, 24}, "wide": {wideWidth, 40}}

func goldenUpdate(t *testing.T, prefix string, setup func() *fakeBackend, keys ...string) {
	t.Helper()
	for name, lang := range goldenLangs {
		for size, dim := range goldenFormSizes {
			t.Run(name+"."+size, func(t *testing.T) {
				width, rows := dim[0], dim[1]
				m := newTestModel(t, lang, setup(), width, rows)
				send(m, keys...)
				screen := m.render()
				checkScreen(t, screen, width, rows)
				checkGolden(t, prefix+"."+name+"."+size+".golden", screen+"\n")
			})
		}
	}
}

func TestGoldenUpdateForm(t *testing.T) {
	goldenUpdate(t, "detail.update.form", updateBackend, toUpdateForm...)
}

func TestGoldenUpdateFormDefaults(t *testing.T) {
	goldenUpdate(t, "detail.update.defaults", settingsBackend, toUpdateForm...)
}

func TestGoldenUpdateEditor(t *testing.T) {
	goldenUpdate(t, "detail.update.editor", updateBackend, seq(toTags, keys("enter"))...)
}

func TestGoldenUpdateEditorEntry(t *testing.T) {
	goldenUpdate(t, "detail.update.entry", updateBackend, seq(toTags, keys("enter", "e"))...)
}

func TestGoldenUpdateEditorEntryProblem(t *testing.T) {
	goldenUpdate(t, "detail.update.entryproblem", settingsBackend, seq(toChangelog, keys("enter", "n", "down"), typed("nowhere"), keys("ctrl+s"))...)
}

func TestGoldenUpdateFieldProblem(t *testing.T) {
	goldenUpdate(t, "detail.update.problem", updateBackend, seq(toObserve, keys("backspace", "backspace", "9", "9", "9", "9", "ctrl+s"))...)
}

func TestGoldenUpdateServiceProblem(t *testing.T) {
	goldenUpdate(t, "detail.update.serviceproblem", func() *fakeBackend {
		b := updateBackend()
		b.errs["settingsset:demo-stack"] = control.NewError(control.CodeInvalid, "stack settings: update.tags.APP_VERSION: not an image variable of the stack")
		return b
	}, seq(toUpdateForm, keys("pick:next", "ctrl+s", "y"))...)
}

func TestGoldenUpdateConfirm(t *testing.T) {
	// The ceiling goes to major, which is marked.
	goldenUpdate(t, "detail.update.confirm", updateBackend, seq(toUpdateForm, keys("down", "pick:next", "pick:next", "ctrl+s"))...)
}

func TestGoldenUpdateSame(t *testing.T) {
	goldenUpdate(t, "detail.update.same", updateBackend, seq(toUpdateForm, keys("ctrl+s"))...)
}

func TestGoldenUpdateConfirmLocal(t *testing.T) {
	goldenUpdate(t, "detail.update.confirmlocal", func() *fakeBackend {
		b := updateBackend()
		b.status.Engine.Sources[0].Kind = control.SourceKindLocal
		return b
	}, seq(toUpdateForm, keys("pick:next", "ctrl+s"))...)
}

func TestGoldenUpdateDone(t *testing.T) {
	goldenUpdate(t, "detail.update.done", updateBackend, seq(toObserve, keys("backspace", "backspace", "3", "0", "ctrl+s", "y"))...)
}

func triggerBackend(trigger string, interval *int) func() *fakeBackend {
	return func() *fakeBackend {
		b := updateBackend()
		u := b.stackSettings["demo-stack"].Update
		u.Trigger, u.Interval = trigger, interval
		return b
	}
}

func TestGoldenUpdateTriggerWindow(t *testing.T) {
	goldenUpdate(t, "detail.update.triggerwindow", triggerBackend("window", nil), toTrigger...)
}

func TestGoldenUpdateTriggerInterval(t *testing.T) {
	goldenUpdate(t, "detail.update.triggerinterval", triggerBackend("interval", intp(45)), toTrigger...)
}

func TestGoldenUpdateTriggerWebhook(t *testing.T) {
	goldenUpdate(t, "detail.update.triggerwebhook", triggerBackend("webhook", nil), toTrigger...)
}

func TestGoldenUpdateIntervalProblem(t *testing.T) {
	goldenUpdate(t, "detail.update.intervalproblem", triggerBackend("interval", intp(45)), seq(toTrigger, keys("down", "backspace", "backspace", "2", "9", "ctrl+s"))...)
}

func TestGoldenStacksTrigger(t *testing.T) {
	goldenUpdate(t, "stacks.trigger", updateBackend)
}
