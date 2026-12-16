package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The texts of the stack check in the stack detail. Reasons, actions and findings come from the service in
// English.
const (
	textDetailCapabilities kittui.TextID = "detail.capabilities"
	textCapNotChecked      kittui.TextID = "cap.notchecked"
	textCapWorks           kittui.TextID = "cap.works"
	textCapNotPossible     kittui.TextID = "cap.notpossible"
	textCapAction          kittui.TextID = "cap.action"
	textCapDeploy          kittui.TextID = "cap.deploy"
	textCapUpdate          kittui.TextID = "cap.update"
	textCapRollback        kittui.TextID = "cap.rollback"
	textCapBackup          kittui.TextID = "cap.backup"
	textCapRedact          kittui.TextID = "cap.redact"
	textCapError           kittui.TextID = "cap.error"
	textCapWarning         kittui.TextID = "cap.warning"
	textCapHint            kittui.TextID = "cap.hint"
	textCapNotUpdated      kittui.TextID = "cap.notupdated"
	textCapNotUpdatedItem  kittui.TextID = "cap.notupdated.item"
)

// severityHint is the severity of a finding that names something to consider; it counts as no finding.
const severityHint = "hint"

// ruleLimitNear is the rule of the finding about a container near a limit of memory, processes or CPU.
const ruleLimitNear = "resource-limit-near"

var capabilityTexts = map[string]kittui.TextID{
	"deploy": textCapDeploy, "update": textCapUpdate, "rollback": textCapRollback, "backup": textCapBackup, "redact": textCapRedact,
}

func capabilitiesEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textDetailCapabilities: "Functions",
		textCapNotChecked:      "Not checked.",
		textCapWorks:           "works",
		textCapNotPossible:     "not possible",
		textCapAction:          "To do: %s",
		textCapDeploy:          "Deploy",
		textCapUpdate:          "Update",
		textCapRollback:        "Rollback with data",
		textCapBackup:          "Backup",
		textCapRedact:          "Redact secrets",
		textCapError:           "error",
		textCapWarning:         "warning",
		textCapHint:            "hint",
		textCapNotUpdated:      "Images not updated (%d)",
		textCapNotUpdatedItem:  "Service %s, image %s: %s",
	}
}

func capabilitiesGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textDetailCapabilities: "Funktionen",
		textCapNotChecked:      "Nicht geprüft.",
		textCapWorks:           "geht",
		textCapNotPossible:     "geht nicht",
		textCapAction:          "Zu tun: %s",
		textCapDeploy:          "Deploy",
		textCapUpdate:          "Update",
		textCapRollback:        "Rollback mit Daten",
		textCapBackup:          "Backup",
		textCapRedact:          "Geheimnisse schwärzen",
		textCapError:           "Fehler",
		textCapWarning:         "Warnung",
		textCapHint:            "Hinweis",
		textCapNotUpdated:      "Nicht aktualisierte Images (%d)",
		textCapNotUpdatedItem:  "Dienst %s, Image %s: %s",
	}
}

// capabilityLines are the functions of the stack's check, each with whether it works, why, and what to do,
// and then its findings.
func (m *Model) capabilityLines(stack string, width int) []string {
	t := m.text
	var rep *control.StackReport
	engine := m.stackEngineOf(stack)
	for i := range m.snap.check.Stacks {
		if m.snap.check.Stacks[i].Stack == stack && inEngine(m.snap.check.Stacks[i].Engine, engine) {
			rep = &m.snap.check.Stacks[i]
		}
	}
	if rep == nil {
		return []string{m.line(detailIndent, kittui.StyleHint, t.Lookup(textCapNotChecked), width)}
	}
	var out []string
	action := func(text string) {
		if text != "" {
			out = append(out, m.wrapped(detailIndent+2, kittui.StyleText, t.Lookup(textCapAction, text), width)...)
		}
	}
	for _, f := range rep.Functions {
		name := f.Function
		if id, ok := capabilityTexts[name]; ok {
			name = t.Lookup(id)
		}
		word, tone := t.Lookup(textCapNotPossible), kittui.StyleWarn
		if f.Works {
			word, tone = t.Lookup(textCapWorks), kittui.StyleOK
		}
		if id, ok := modeTexts[f.Mode]; ok {
			word += ", " + t.Lookup(id)
		}
		out = append(out, m.pair(detailIndent, name, word, tone, width))
		out = append(out, m.wrapped(detailIndent+2, kittui.StyleHint, f.Reason, width)...)
		action(f.Action)
		out = append(out, m.notUpdatedLines(f.NotUpdated, width)...)
	}
	for _, f := range rep.Findings {
		word, tone := t.Lookup(textCapWarning), kittui.StyleWarn
		switch f.Severity {
		case "error":
			word, tone = t.Lookup(textCapError), kittui.StyleFail
		case severityHint:
			word, tone = t.Lookup(textCapHint), kittui.StyleHint
		}
		out = append(out, m.pair(detailIndent, f.Rule, word, tone, width))
		out = append(out, m.wrapped(detailIndent+2, kittui.StyleHint, f.Cause, width)...)
		action(f.Fix)
	}
	return out
}

// notUpdatedLines lists every image the update leaves alone, each with its reason and what to do.
func (m *Model) notUpdatedLines(list []control.NotUpdatedImage, width int) []string {
	if len(list) == 0 {
		return nil
	}
	t := m.text
	out := []string{m.line(detailIndent+2, kittui.StyleText, t.Lookup(textCapNotUpdated, len(list)), width)}
	for _, n := range list {
		out = append(out, m.wrapped(detailIndent+4, kittui.StyleHint, t.Lookup(textCapNotUpdatedItem, n.Service, n.Image, n.Reason), width)...)
		if n.Fix != "" {
			out = append(out, m.wrapped(detailIndent+4, kittui.StyleText, t.Lookup(textCapAction, n.Fix), width)...)
		}
	}
	return out
}
