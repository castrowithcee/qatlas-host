package tui

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/approval"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/removal"
)

// The kinds notify-remove, host-notify-remove, grant-remove, credential-delete and hook-remove each propose to remove something a
// person can set up again. They are shown with a warning of their own that says what is missing afterwards.

// removeText names the texts of one of these kinds.
type removeText struct{ word, ask, done kittui.TextID }

var removeTexts = map[string]removeText{
	control.ProposalKindNotifyRemove:     {textPropKindRmChannel, textAskPropRmChannel, textDonePropRmChannel},
	control.ProposalKindHostNotifyRemove: {textPropKindRmHostChannel, textAskPropRmChannel, textDonePropRmChannel},
	control.ProposalKindGrantRemove:      {textPropKindRmGrant, textAskPropRmGrant, textDonePropRmGrant},
	control.ProposalKindCredentialDelete: {textPropKindRmCredential, textAskPropRmCredential, textDonePropRmCredential},
	control.ProposalKindHookRemove:       {textPropKindRmHook, textAskPropRmHook, textDonePropRmHook},
}

// isRemoveKind says the kind is one of those that remove something.
func isRemoveKind(kind string) bool { _, ok := removeTexts[kind]; return ok }

// removeEffect is what a removal proposal finds now: the events that reach no channel afterwards, whether no channel
// is left, the grant, the stacks that pull from the registry of a credential and the webhook with the number of
// other webhooks its stack keeps.
type removeEffect struct {
	lost   []string
	none   bool
	grant  control.ProposalGrantRemove
	stacks []string
	hook   control.ProposalHookRemove
	others int
}

// removeKindContent reads the content of a removal proposal into eff and returns it as JSON; ok is false for
// content this version does not show.
func removeKindContent(eff *kindEffect, content json.RawMessage) ([]byte, bool) {
	v, ok := removeContentOf(eff, content)
	if !ok {
		return nil, false
	}
	raw, _ := json.Marshal(v)
	return raw, true
}

// removeContentOf decodes and checks the content of the kind of eff and sets the name and stack it acts on.
func removeContentOf(eff *kindEffect, content json.RawMessage) (any, bool) {
	switch eff.kind {
	case control.ProposalKindGrantRemove:
		return grantRemoveContent(eff, content)
	case control.ProposalKindHookRemove:
		return hookRemoveContent(eff, content)
	case control.ProposalKindCredentialDelete:
		return credentialDeleteContent(eff, content)
	}
	return channelRemoveContent(eff, content)
}

func grantRemoveContent(eff *kindEffect, content json.RawMessage) (any, bool) {
	g := &eff.act.rm.grant
	if json.Unmarshal(content, g) != nil || !control.ValidGrantID(g.ID) || !stackNameRe.MatchString(g.Stack) ||
		!slices.Contains(control.GrantActions, g.Action) || g.User == "" {
		return nil, false
	}
	eff.act.name, eff.stack = g.ID, g.Stack
	return g, true
}

func hookRemoveContent(eff *kindEffect, content json.RawMessage) (any, bool) {
	h := &eff.act.rm.hook
	if json.Unmarshal(content, h) != nil || !control.ValidHookID(h.ID) || !stackNameRe.MatchString(h.Stack) || h.Instance == "" {
		return nil, false
	}
	eff.act.name, eff.stack = h.ID, h.Stack
	return h, true
}

func credentialDeleteContent(eff *kindEffect, content json.RawMessage) (any, bool) {
	var c control.ProposalCredentialDelete
	if json.Unmarshal(content, &c) != nil || !credentialNameRe.MatchString(c.Name) {
		return nil, false
	}
	eff.act.name = c.Name
	return c, true
}

func channelRemoveContent(eff *kindEffect, content json.RawMessage) (any, bool) {
	var c control.ProposalNotifyRemove
	if json.Unmarshal(content, &c) != nil || !channelNameRe.MatchString(c.Name) {
		return nil, false
	}
	eff.act.name = c.Name
	return c, true
}

// removeKindEffect reads what the removal would take away now. What the proposal names being gone, or a grant that is
// another one now, stops the approval. The values read go into changes, so the signature of the effect follows
// them. It only reads.
func removeKindEffect(ctx context.Context, b Backend, eff *kindEffect) error {
	a := &eff.act
	switch eff.kind {
	case control.ProposalKindGrantRemove:
		list, err := b.GrantList(ctx, eff.stack)
		if err != nil {
			return err
		}
		for _, g := range list.Grants {
			if g.ID == a.rm.grant.ID && g.User == a.rm.grant.User && g.Action == a.rm.grant.Action && g.Stack == a.rm.grant.Stack {
				raw, _ := json.Marshal(g.Grant)
				eff.changes = []approval.Change{{Path: "grant", After: string(raw)}}
				return nil
			}
		}
		eff.changed = textPropActNoGrant
		return errServiceCmdGone
	case control.ProposalKindHookRemove:
		list, err := b.HookList(ctx, eff.stack)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(list.Hooks, func(h HookInfo) bool { return h.ID == a.rm.hook.ID }) {
			eff.changed = textPropActNoHook
			return errServiceCmdGone
		}
		a.rm.others = len(list.Hooks) - 1
		eff.changes = []approval.Change{{Path: "hook", After: a.rm.hook.ID + ":" + a.rm.hook.Stack + ":" + a.rm.hook.Instance + ":" + strconv.Itoa(a.rm.others)}}
		return nil
	case control.ProposalKindCredentialDelete:
		return credentialKindEffect(ctx, b, eff)
	}
	list, err := b.Notifications(ctx)
	if err != nil {
		return err
	}
	for _, ch := range list.Channels {
		if ch.Name == a.name {
			a.channel = ch
			a.rm.lost, a.rm.none = removal.ChannelLoss(list.Channels, ch.Name)
			raw, _ := json.Marshal(ch)
			eff.changes = []approval.Change{{Path: "channel", After: string(raw)},
				{Path: "lost", After: strings.Join(a.rm.lost, ",")}}
			return nil
		}
	}
	eff.changed = textPropActNoChannel
	return errServiceCmdGone
}

// credentialKindEffect looks for the credential by name, never by value, and for the stacks that pull from the
// registry it logs in at. It only reads.
func credentialKindEffect(ctx context.Context, b Backend, eff *kindEffect) error {
	list, err := b.Credentials(ctx)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(list.Credentials, func(e control.CredentialInfo) bool { return e.Name == eff.act.name }) {
		eff.changed = textPropActNoCredential
		return errServiceCmdGone
	}
	if removal.IsRegistryCredential(eff.act.name) {
		st, err := b.Status(ctx)
		if err != nil {
			return err
		}
		eff.act.rm.stacks = removal.RegistryStacks(eff.act.name, st.Engine.Stacks)
	}
	eff.changes = []approval.Change{{Path: "credential", After: eff.act.name + ":" + strings.Join(eff.act.rm.stacks, ",")}}
	return nil
}

// removeContentLines is what the proposal holds, in full: names and IDs, never a value.
func (m *Model) removeContentLines(eff *kindEffect, width int) []string {
	t, a := m.text, eff.act
	text := t.Lookup(textPropActChannel, a.name)
	switch eff.kind {
	case control.ProposalKindGrantRemove:
		text = t.Lookup(textPropActGrant, a.rm.grant.ID, a.rm.grant.User, a.rm.grant.Action, a.rm.grant.Stack)
	case control.ProposalKindCredentialDelete:
		text = t.Lookup(textPropActCredential, a.name)
	case control.ProposalKindHookRemove:
		text = t.Lookup(textPropActRmHookRef, a.name, a.rm.hook.Stack, a.rm.hook.Instance)
	}
	return m.wrapped(detailIndent, kittui.StyleText, text, width)
}

// removeEffectLines says in plain words what approving removes and, as a warning of its own in the warning colour,
// what is missing afterwards.
func (m *Model) removeEffectLines(eff *kindEffect, width int) []string {
	t, a := m.text, eff.act
	var lines []string
	text := func(style kittui.TextStyle, s string) {
		lines = append(lines, m.wrapped(detailIndent, style, s, width)...)
	}
	switch eff.kind {
	case control.ProposalKindGrantRemove:
		g := a.rm.grant
		text(kittui.StyleText, t.Lookup(textPropActRmGrant, g.ID, g.User, g.Action, g.Stack))
		text(kittui.StyleWarn, t.Lookup(textPropWarnGrant, g.User, g.Action, g.Stack))
	case control.ProposalKindHookRemove:
		h := a.rm.hook
		text(kittui.StyleText, t.Lookup(textPropActRmHook, h.ID, h.Stack))
		if a.rm.others == 0 {
			text(kittui.StyleWarn, t.Lookup(textPropWarnHookLast, h.Stack))
		} else {
			text(kittui.StyleWarn, t.Lookup(textPropWarnHook, h.Stack, a.rm.others))
		}
	case control.ProposalKindCredentialDelete:
		text(kittui.StyleText, t.Lookup(textPropActRmCredential, a.name))
		text(kittui.StyleWarn, m.credentialWarning(eff))
	default:
		text(kittui.StyleText, t.Lookup(textPropActRmChannel, a.channel.Name, a.channel.Type, m.channelTarget(a.channel)))
		if a.rm.none {
			text(kittui.StyleWarn, t.Lookup(textPropWarnNoChannel))
		} else if len(a.rm.lost) > 0 {
			text(kittui.StyleWarn, t.Lookup(textPropWarnLostEvents, strings.Join(a.rm.lost, ", ")))
		}
		if eff.kind == control.ProposalKindHostNotifyRemove {
			text(kittui.StyleWarn, t.Lookup(textPropWarnFollowers))
		}
	}
	return lines
}

// credentialWarning says what loses the login of the credential.
func (m *Model) credentialWarning(eff *kindEffect) string {
	t, name, stacks := m.text, eff.act.name, eff.act.rm.stacks
	if channel, ok := removal.ChannelOfCredential(name); ok {
		return t.Lookup(textPropWarnChannelCred, channel)
	}
	switch {
	case name == removal.GitHubCredential:
		return t.Lookup(textPropWarnGitHub)
	case !removal.IsRegistryCredential(name):
		return t.Lookup(textPropWarnCredential)
	case len(stacks) == 0:
		return t.Lookup(textPropWarnRegistryNone)
	}
	return t.Lookup(textPropWarnRegistry, strings.Join(stacks, ", "))
}
