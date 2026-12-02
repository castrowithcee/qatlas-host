package tui

import (
	"strings"
	"testing"
)

// sameSettings makes the settings in force equal to those of the proposal of the stack demo.
func sameSettings(b *fakeBackend) { b.stackSettings["demo"] = kindStackSettings() }

func TestKindSettingsViewShowsTheDifferenceFirstAndTheContentFolded(t *testing.T) {
	m := proposalOpen(t, kindsBackend(), true, kindSettingsRow)
	screen := m.render()
	effect, fold := strings.Index(screen, "Effect if applied now"), strings.Index(screen, "Proposed, full content (7 values)")
	if effect < 0 || fold < effect {
		t.Fatalf("the effect must come before the folded content:\n%s", screen)
	}
	contains(t, m, "- before: \"manual\"", "+ after:  \"automatic\"")
	if strings.Contains(screen, "stack: demo") {
		t.Fatalf("the content is shown although folded:\n%s", screen)
	}
	send(m, " ")
	contains(t, m, "stack: demo")
	send(m, " ")
	if strings.Contains(m.render(), "stack: demo") {
		t.Fatalf("the content stays after folding:\n%s", m.render())
	}
}

func TestKindSettingsViewUnfoldsByClickAndKeepsTheFoldWhileReading(t *testing.T) {
	m := proposalOpen(t, kindsBackend(), true, kindSettingsRow)
	m.mouseOn = true
	m.render()
	clickOn(t, m, "Proposed, full content")
	contains(t, m, "stack: demo")
	send(m, "R")
	contains(t, m, "stack: demo")
}

func TestKindSettingsViewSaysWhenNothingChanges(t *testing.T) {
	b := kindsBackend()
	sameSettings(b)
	m := proposalOpen(t, b, true, kindSettingsRow)
	screen := m.render()
	contains(t, m, "The settings equal those in force. Nothing would change.")
	if strings.Contains(screen, "- before:") || strings.Contains(screen, "+ after:") {
		t.Fatalf("a difference is shown where there is none:\n%s", screen)
	}
}

func TestKindFoldKeyIsOfferedOnlyWhereThereIsAFold(t *testing.T) {
	m := proposalOpen(t, kindsBackend(), true, kindSettingsRow)
	contains(t, m, "show content")
	send(m, " ")
	contains(t, m, "hide content")
}

func TestGoldenProposalsViewSettingsUnfolded(t *testing.T) {
	goldenKinds(t, "proposals.view.settings.unfolded", kindSettingsRow, " ")
}

func TestGoldenProposalsViewSettingsUnchanged(t *testing.T) {
	goldenKindsWith(t, "proposals.view.settings.same", kindSettingsRow, sameSettings)
}
