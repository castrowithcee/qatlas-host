package tui

import (
	"context"
	"encoding/json"

	"github.com/castrowithcee/qatlas-kit/approval"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The kinds storage-clean, host-storage-clean and hook-service-refresh have no content. Each has its own texts.

// cleanText names the texts of one of these kinds.
type cleanText struct{ word, content, effect, ask, done kittui.TextID }

var cleanTexts = map[string]cleanText{
	control.ProposalKindStorageClean: {textPropKindClean, textPropActNoContentClean, textPropActClean, textAskPropClean, textDonePropClean},
	control.ProposalKindHostStorageClean: {textPropKindHostClean, textPropActNoContentHostClean, textPropActHostClean,
		textAskPropHostClean, textDonePropHostClean},
	control.ProposalKindHookRefresh: {textPropKindHook, textPropActNoContentHook, textPropActHook, textAskPropHook, textDonePropHook},
}

// isCleanKind says the kind is one of the three without content.
func isCleanKind(kind string) bool { _, ok := cleanTexts[kind]; return ok }

// hookRefreshKindEffect reads the webhook receiver. A receiver that is not set up stops the approval, because the
// refresh would change nothing. It only reads.
func hookRefreshKindEffect(ctx context.Context, b Backend, eff *kindEffect) error {
	info, err := b.HookService(ctx)
	if err != nil {
		return err
	}
	if !info.SetUp {
		eff.changed = textPropActNoReceiver
		return errServiceCmdGone
	}
	eff.act.hook = info
	raw, _ := json.Marshal(struct {
		Listen string
		Hooks  int
	}{info.Listen, info.Hooks})
	eff.changes = []approval.Change{{Path: "receiver", After: string(raw)}}
	return nil
}

// cleanEffectLines says in plain words what approving does. The deletion is shown in the warning colour.
func (m *Model) cleanEffectLines(eff *kindEffect, width int) []string {
	t, style := m.text, kittui.StyleWarn
	text := t.Lookup(cleanTexts[eff.kind].effect)
	if eff.kind == control.ProposalKindHookRefresh {
		style, text = kittui.StyleText, t.Lookup(textPropActHook, eff.act.hook.Listen, eff.act.hook.Hooks)
	}
	return m.wrapped(detailIndent, style, text, width)
}
