package tui

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"

	"github.com/castrowithcee/qatlas-kit/approval"
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

var (
	datadirOwnerRe = regexp.MustCompile(`^[0-9]{1,10}:[0-9]{1,10}$`)
	datadirModeRe  = regexp.MustCompile(`^[0-7]{3,4}$`)
)

// loadDatadir reads the content of a stack-datadir proposal into eff and returns it as JSON for the list of values;
// ok is false for content this version does not show: an owner or a mode the service would not accept.
func (eff *kindEffect) loadDatadir(content json.RawMessage) ([]byte, bool) {
	var c control.ProposalStackDatadir
	if json.Unmarshal(content, &c) != nil || !stackNameRe.MatchString(c.Stack) || !datadirModeRe.MatchString(c.Mode) ||
		c.Owner != "" && !datadirOwnerRe.MatchString(c.Owner) {
		return nil, false
	}
	eff.stackKind.datadir, eff.stack = c, c.Stack
	raw, _ := json.Marshal(c)
	return raw, true
}

// datadirKindEffect reads the finding of the stack: the directories it lists now and the owner they get. It only reads.
func datadirKindEffect(ctx context.Context, b Backend, eff *kindEffect) error {
	st, err := b.Status(ctx)
	if err != nil {
		return err
	}
	engine, c := EngineOf(ctx), &eff.stackKind
	found := false
	for _, s := range st.Engine.Stacks {
		if s.Name != eff.stack || engine != "" && s.Engine != "" && s.Engine != engine {
			continue
		}
		found = true
		for _, f := range s.Findings {
			if f.Kind == findingDataDirMissing {
				c.dirs = f.Dirs
			}
		}
	}
	c.owner = c.datadir.Owner
	if c.owner == "" {
		c.owner = commonOwner(c.dirs)
	}
	switch {
	case !found:
		eff.noStack = true
		return errors.New("the stack does not exist")
	case len(c.dirs) == 0:
		eff.changed = textPropDatadirNone
		return errNothingToApply
	case c.owner == "":
		eff.changed = textPropDatadirNoOwner
		return errNothingToApply
	}
	for _, d := range c.dirs {
		eff.changes = append(eff.changes, approval.Change{Path: d.Path, After: c.owner + " " + c.datadir.Mode})
	}
	return nil
}

// datadirContentLines is what the proposal holds, every value in full.
func (m *Model) datadirContentLines(eff *kindEffect, width int) []string {
	t, c := m.text, eff.stackKind.datadir
	owner := c.Owner
	if owner == "" {
		owner = t.Lookup(textPropDatadirOwnerAuto)
	}
	lines := m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropStack, eff.stack), width)
	lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textDataDirsOwner, owner), width)...)
	lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textDataDirsMode, c.Mode), width)...)
	if c.Reason != "" {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropHoldReason, c.Reason), width)...)
	}
	return lines
}

// datadirEffectLines is what approving does in plain words: the directories with their owner and mode, that
// existing ones are never changed, and the run that follows.
func (m *Model) datadirEffectLines(eff *kindEffect, width int) []string {
	t, c := m.text, eff.stackKind
	lines := m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropDatadirDirs, eff.stack, c.owner, c.datadir.Mode), width)
	for _, d := range c.dirs {
		lines = append(lines, m.wrapped(detailIndent+2, kittui.StyleText, dirText(t, d), width)...)
	}
	return append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textPropDatadirEffect), width)...)
}

// approveDatadir asks for the approval of an open stack-datadir proposal with its effect shown; y runs the command
// through sudo, which checks the finding again and creates the directories as root.
func (m *Model) approveDatadir(eff *kindEffect, shown *proposalCtx) {
	c := eff.stackKind
	question := m.askedWithReason(m.openReason(shown.id),
		m.text.Lookup(textAskProposalDatadir, kittui.Escape(proposalShort(shown.id)), kittui.Escape(c.owner), kittui.Escape(c.datadir.Mode), kittui.Escape(eff.stack)))
	m.askKindSudo(eff, shown, question, textWhatProposalDatadirSudo, nil)
}

// decodeStackKindApplied reads what `proposal approve` prints for a stack-promote or stack-datadir proposal.
func decodeStackKindApplied(r sudoRun) bool {
	var v struct {
		Stack string `json:"stack"`
		Run   string `json:"run"`
	}
	return r.decode(&v) && v.Stack != "" && v.Run != ""
}
