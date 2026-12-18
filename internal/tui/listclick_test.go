package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"
	"reflect"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// A click on a list field opens its editor like Enter does, in every form that has one.

func listClickModel(t *testing.T, b *fakeBackend, to ...string) *Model {
	t.Helper()
	m := newSettingsModel(t, b)
	m.mouseOn = true
	send(m, to...)
	m.render()
	return m
}

// addTagFilterByClick adds one entry to the open editor: the add hint opens the entry form, save takes it.
func addTagFilterByClick(t *testing.T, m *Model, pattern string) {
	t.Helper()
	clickOn(t, m, "[ n add ]")
	if m.set.form.editor.entry == nil {
		t.Fatal("a click on add did not open the entry")
	}
	send(m, "down")
	send(m, typed(pattern)...)
	n := len(m.set.form.editor.entries)
	clickOn(t, m, "F2 save")
	if m.set.form.editor.entry != nil || len(m.set.form.editor.entries) != n+1 {
		t.Fatal("a click on save did not add the entry")
	}
}

func TestAClickOnTheTagFiltersOpensTheEditorAndSavesAfterConfirmation(t *testing.T) {
	b := settingsBackend()
	m := listClickModel(t, b, toUpdateForm...)
	clickOn(t, m, "Tag filters")
	if m.set.form.editor == nil {
		t.Fatal("a click on the tag filters did not open the editor")
	}
	contains(t, m, "No tag filters")
	// Add by the hint, save by a click.
	addTagFilterByClick(t, m, "^2")
	contains(t, m, "APP_VERSION  ^2")
	// Change by a click on the row: a click on a marked entry opens it, one on an unmarked entry marks it first.
	clickOn(t, m, "APP_VERSION")
	if m.set.form.editor.entry == nil {
		clickOn(t, m, "APP_VERSION")
	}
	if m.set.form.editor.entry == nil {
		t.Fatal("clicks on the entry did not open it")
	}
	send(m, "down", "backspace", "3")
	clickOn(t, m, "F2 save")
	contains(t, m, "APP_VERSION  ^3", "e edit")
	// Change by the edit hint.
	clickOn(t, m, "e edit")
	if m.set.form.editor.entry == nil {
		t.Fatal("a click on edit did not open the entry")
	}
	send(m, "down", "backspace", "4")
	clickOn(t, m, "F2 save")
	contains(t, m, "APP_VERSION  ^4", "e edit")
	// Discarding an entry form by click keeps the entry as it was.
	clickOn(t, m, "e edit")
	send(m, "down", "backspace")
	clickOn(t, m, "esc discard")
	contains(t, m, "APP_VERSION  ^4", "e edit")
	// Remove.
	clickOn(t, m, "d remove")
	contains(t, m, "No tag filters")
	addTagFilterByClick(t, m, "^5")
	clickOn(t, m, "esc done")
	contains(t, m, "APP_VERSION → ^5")
	clickOn(t, m, saveButton)
	if m.modal == nil {
		t.Fatal("a click on save did not ask for the confirmation")
	}
	send(m, "y")
	if len(b.settingsSets) != 1 {
		t.Fatalf("sets %+v", b.settingsSets)
	}
}

func TestAClickOnTheChangelogRepositoriesOpensTheEditor(t *testing.T) {
	m := listClickModel(t, settingsBackend(), toUpdateForm...)
	clickOn(t, m, "Changelog repositories")
	if m.set.form.editor == nil || m.set.form.editor.spec.field != "changelog" {
		t.Fatal("a click on the changelog repositories did not open their editor")
	}
}

func TestAClickOnTheBackupListsOpensTheEditor(t *testing.T) {
	for label, field := range map[string]string{"Command": "command", "Data directories": "paths"} {
		m := listClickModel(t, backupBackend(), toBackupForm...)
		clickOn(t, m, label)
		if m.set.form.editor == nil || m.set.form.editor.spec.field != kittui.FieldID(field) {
			t.Fatalf("a click on %q did not open the editor", label)
		}
	}
}

func TestAClickOnTheComposeFilesOpensTheEditorAndSavesAfterConfirmation(t *testing.T) {
	b := backupBackend()
	m := listClickModel(t, b, toComposeForm...)
	clickOn(t, m, "Files")
	if m.set.form.editor == nil {
		t.Fatal("a click on the compose files did not open the editor")
	}
	send(m, "J", "esc")
	clickOn(t, m, saveButton)
	if m.modal == nil || len(b.settingsSets) != 0 {
		t.Fatal("no confirmation before the save")
	}
	send(m, "y")
	want := backupBackend().stackSettings["demo-stack"]
	want.Compose = &control.StackComposeSettings{Files: []string{"compose.prod.yaml", "compose.yaml"}}
	if len(b.settingsSets) != 1 || !reflect.DeepEqual(b.settingsSets[0].Settings, want) {
		t.Fatalf("sets %+v", b.settingsSets)
	}
}
