package tui

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// opHeldAdmit lets stacks in, opLimitsRead is a read of the limits before a question, and opLimitsSet sets them.
const (
	opHeldAdmit settingOp = opMultiMove + 1 + iota
	opLimitsRead
	opLimitsSet
)

// admitNames is the most names the dialog of the question lists; with more it is a sheet that scrolls.
const admitNames = 5

// tickedHeld are the ticked stacks of the view.
func (v *heldView) tickedHeld() []control.HeldStack {
	ticked := v.list.Ticked()
	return slices.DeleteFunc(slices.Clone(v.res.Stacks), func(s control.HeldStack) bool {
		return !slices.Contains(ticked, kittui.ItemID(s.Name+"/"+s.Folder))
	})
}

// askAdmit asks to let the ticked stacks of the view start once, or with all every one the source holds back. All of
// them are bound to the list the view shows: when other stacks wait by then, nothing is let in.
func (m *Model) askAdmit(all bool) tea.Cmd {
	v, t := &m.sf.held, m.text
	b, ok := m.backend.(StackLimitsBackend)
	if !ok || v.res.Source == "" {
		return nil
	}
	stacks, args := v.tickedHeld(), control.AdmitStacksArgs{Source: v.res.Source}
	if !all && len(stacks) == 0 {
		m.warn(t.Lookup(textHeldTickOne))
		return nil
	}
	argv := []string{"stack", "admit", "--source", v.res.Source, "--yes", "--output", "json"}
	count, starts := v.res.Count, v.res.Starts
	if all || len(stacks) == v.res.Count {
		stacks, args.Digest = v.res.Stacks, v.res.Digest
		argv = append(argv, "--all", "--expect-digest", v.res.Digest)
	} else {
		count, starts = len(stacks), 0
		for _, s := range stacks {
			args.Stacks = append(args.Stacks, s.Name)
			if s.Blocked == "" {
				starts++
			}
		}
		argv = append(append(argv, "--"), args.Stacks...)
	}
	names := make([]string, len(stacks))
	for i, s := range stacks {
		names[i] = s.Name
	}
	c := settingChange{title: textTitleAdmit, question: plural(t, count, textAskAdmitOne, textAskAdmitMany),
		consequence: m.admitConsequence(count, starts, v.res.Count-count), op: opHeldAdmit, name: v.src.Path}
	if len(names) > admitNames {
		c.body = func(width int) []string { return append([]string{""}, m.entryLines(names, width)...) }
	} else {
		c.details = names
	}
	ctx := m.engineCtx(v.src.Engine)
	c.direct = func(Backend) (any, error) {
		res, err := b.AdmitStacks(ctx, args)
		if refusedWith(err, control.CodeHeldChanged) || refusedWith(err, control.CodeNotHeld) {
			return heldChanged{}, nil
		}
		return admitted{res}, err
	}
	c.args, c.decode = m.engineArgs(v.src.Engine, argv), decodeAdmitted
	m.askSetting(c)
	return nil
}

// admitConsequence says how many of count stacks start, and how many keep waiting.
func (m *Model) admitConsequence(count, starts, left int) string {
	t := m.text
	parts := []string{m.startsText(starts)}
	if n := count - starts; n > 0 {
		parts = append(parts, plural(t, n, textAdmitBlockedOne, textAdmitBlockedMany))
	}
	if left > 0 {
		parts = append(parts, plural(t, left, textHeldLeftOne, textHeldLeftMany))
	}
	return strings.Join(append(parts, t.Lookup(textAdmitOnce)), " ")
}

// startsText says for how many held back stacks a run starts after a decision.
func (m *Model) startsText(n int) string {
	if n == 0 {
		return m.text.Lookup(textStartsNone)
	}
	return plural(m.text, n, textStartsOne, textStartsMany)
}

// decodeAdmitted reads what `stack admit` prints: one row per source.
func decodeAdmitted(r sudoRun) (any, bool) {
	if r.code == control.CodeHeldChanged {
		return heldChanged{}, true
	}
	var rows []control.AdmitStacksResult
	if !r.decode(&rows) || len(rows) == 0 {
		return nil, false
	}
	return admitted{rows[0]}, true
}

// admitted is the answer of letting stacks in.
type admitted struct{ control.AdmitStacksResult }

func (a admitted) finish(m *Model, done func(string, ...string)) tea.Cmd {
	done(plural(m.text, a.Admitted, textDoneAdmitOne, textDoneAdmitMany) + " " + m.startsText(a.Starts))
	_ = m.sf.held.list.SetTicked(nil)
	return tea.Batch(m.readHeld(), m.reloadNow())
}

// heldChanged is the refusal because other stacks wait by now; the person decides again on the new list.
type heldChanged struct{}

func (heldChanged) finish(m *Model, _ func(string, ...string)) tea.Cmd {
	m.warn(m.text.Lookup(textHeldOther))
	_ = m.sf.held.list.SetTicked(nil)
	return tea.Batch(m.readHeld(), m.reloadNow())
}

// readLimits reads the limits of the service of engine and then runs then, before a question that names what they
// lead to. A failure goes the way of a failed write.
func (m *Model) readLimits(engine string, args control.StackLimitsShowArgs, then func(control.StackLimitsResult) tea.Cmd) tea.Cmd {
	b, ok := m.backend.(StackLimitsBackend)
	if !ok {
		return nil
	}
	if m.settingsBusy() {
		m.warn(m.text.Lookup(textActionBusy))
		return nil
	}
	ctx := m.engineCtx(engine)
	return m.writeCall(opLimitsRead, "", func(Backend) (any, error) {
		res, err := b.StackLimits(ctx, args)
		return limitsAnswer{res, then}, err
	})
}

type limitsAnswer struct {
	res  control.StackLimitsResult
	then func(control.StackLimitsResult) tea.Cmd
}

func (a limitsAnswer) finish(m *Model, _ func(string, ...string)) tea.Cmd { return a.then(a.res) }

// withOver asks a question of an action that adds stacks a person confirms. ask gets the sentence that names the
// limits they go over, empty when they stay below or the service cannot tell, as an older one: the action is allowed
// either way.
func (m *Model) withOver(engine string, adding int, ask func(note string) tea.Cmd) tea.Cmd {
	b, ok := m.backend.(StackLimitsBackend)
	if !ok || adding < 1 || m.settingsBusy() {
		return ask("")
	}
	ctx := m.engineCtx(engine)
	return m.writeCall(opLimitsRead, "", func(Backend) (any, error) {
		// An answer without limits gives no sentence, so a failure needs no other way.
		res, _ := b.StackLimits(ctx, control.StackLimitsShowArgs{Adding: adding})
		return limitsAnswer{res, func(res control.StackLimitsResult) tea.Cmd { return ask(m.overText(res.Over)) }}, nil
	})
}

func (m *Model) overText(over []control.StackLimitOver) string {
	t := m.text
	parts := make([]string, len(over))
	for i, o := range over {
		id := textOverTotal
		if o.Limit == control.StackLimitNew {
			id = textOverNew
		}
		parts[i] = t.Lookup(id, o.Count, o.Max)
	}
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return t.Lookup(textOver, parts[0])
	}
	return t.Lookup(textOver, t.Lookup(textOverBoth, parts[0], parts[1]))
}

// overLines are the lines of a sheet with the sentence of overText.
func (m *Model) overLines(note string, width int) []string {
	if note == "" {
		return nil
	}
	return append([]string{""}, m.wrapped(detailIndent, kittui.StyleWarn, note, width)...)
}

func limitArg(n *int) string { return strconv.Itoa(*n) }
