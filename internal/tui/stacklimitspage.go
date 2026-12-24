package tui

import (
	"context"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The page Limits of Deployment lists every deploy service with its two limits for the stacks that Git brings in. The
// form changes those of the chosen instance; the view of held back stacks opens the same form.

const formStackLimits formKind = 975

// limitsRead is what one deploy service answered to the read of its limits.
type limitsRead struct {
	engine string
	res    control.StackLimitsResult
	err    error
}

type limitsList []limitsRead

// limitsReader asks each deploy service for its limits.
func (m *Model) limitsReader() func() (any, error) {
	ctx, engines := m.ctx, m.windowEngines()
	b, ok := m.backend.(StackLimitsBackend)
	return func() (any, error) {
		out := make(limitsList, len(engines))
		for i, e := range engines {
			out[i] = limitsRead{engine: e, err: control.NewError(control.CodeUnknownCommand, "")}
			if !ok {
				continue
			}
			c := ctx
			if e != "" {
				c = WithEngine(ctx, e)
			}
			out[i].res, out[i].err = b.StackLimits(c, control.StackLimitsShowArgs{})
		}
		return out, nil
	}
}

// limitLines are the lines of the page: a panel per deploy service.
func (m *Model) limitLines(width int) []string {
	if p := m.set.limits; !p.loaded || p.err != nil {
		return m.partLines(p, width)
	}
	t := m.text
	lines := m.instanceLines(width)
	for _, l := range m.set.limitList {
		title := t.Lookup(textPageLimits)
		if l.engine != "" {
			title = l.engine
		}
		lines = append(lines, m.framed(title, "", width, 0, func(width int) []string {
			switch {
			case refusedWith(l.err, control.CodeUnknownCommand):
				return m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textLimitsOld), width)
			case l.err != nil:
				return m.wrapped(detailIndent, kittui.StyleFail, m.errorText(l.err), width)
			}
			return m.limitValues(l.res, width)
		})...)
	}
	return append(lines, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textLimitsHint), width)...)
}

func (m *Model) limitValues(r control.StackLimitsResult, width int) []string {
	t := m.text
	var lines []string
	for _, l := range []struct {
		label    kittui.TextID
		now, def int
	}{{textFieldMaxStacks, r.MaxStacks, r.Defaults.MaxStacks}, {textFieldMaxNew, r.MaxNew, r.Defaults.MaxNew}} {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleText, t.Lookup(textLimitValue, t.Lookup(l.label), l.now, l.def, r.Highest), width)...)
	}
	lines = append(lines, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textLimitsKnown, r.Known), width)...)
	if r.Held > 0 {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleWarn, m.styles.Glyph(kittui.GlyphWarning)+" "+
			plural(t, r.Held, textLimitsHeldOne, textLimitsHeldMany), width)...)
	}
	return lines
}

// limitsOf is what the page read of the instance its actions concern; false where that service has no limits to set.
func (m *Model) limitsOf(engine string) (limitsRead, bool) {
	for _, l := range m.set.limitList {
		if (l.engine == engine || l.engine == "") && l.err == nil {
			return l, true
		}
	}
	return limitsRead{}, false
}

func (m *Model) limitsAction(id kittui.ActionID) (tea.Cmd, bool) {
	if id != actEdit {
		return nil, false
	}
	if m.needInstance() {
		return nil, true
	}
	l, ok := m.limitsOf(m.windowTarget())
	if !ok {
		m.warn(m.text.Lookup(textLimitsNotRead))
		return nil, true
	}
	return m.openLimitsForm(l.engine, l.res), true
}

func (m *Model) limitsButtons() []kittui.Hint {
	if _, ok := m.limitsOf(m.windowTarget()); !ok || !m.instanceChosen() {
		return nil
	}
	return []kittui.Hint{pageButton(actEdit, textKeyLimits)}
}

func (m *Model) limitsFooter() []kittui.Hint { return append(m.limitsButtons(), m.instanceHints()...) }

// openLimitsForm opens the form of the limits of engine with the ones set now.
func (m *Model) openLimitsForm(engine string, r control.StackLimitsResult) tea.Cmd {
	t := m.text
	hint := func(id kittui.TextID, def int) kittui.TextID {
		return kittui.TextID(kittui.Escape(t.Lookup(textHintLimit, t.Lookup(id), r.Highest, def)))
	}
	f := m.newSettingsForm(formStackLimits, textTitleLimits, []kittui.FormField{
		textField("stacks", textFieldMaxStacks, hint(textHintMaxStacks, r.Defaults.MaxStacks), strconv.Itoa(r.MaxStacks)),
		textField("new", textFieldMaxNew, hint(textHintMaxNew, r.Defaults.MaxNew), strconv.Itoa(r.MaxNew)),
	})
	if f != nil {
		f.engine, f.limits = engine, r
		if r.Held > 0 {
			f.form.SetLead(kittui.TextID(kittui.Escape(plural(t, r.Held, textLeadLimitsOne, textLeadLimitsMany))))
		}
	}
	return m.openForm(f)
}

// raiseLimit opens the form from the view of held back stacks, with the limits of its service read just now.
func (m *Model) raiseLimit() tea.Cmd {
	engine, over := m.sf.held.src.Engine, m.sf.held.res.Limits
	return m.readLimits(engine, control.StackLimitsShowArgs{}, func(r control.StackLimitsResult) tea.Cmd {
		cmd := m.openLimitsForm(engine, r)
		if f := m.set.form; f != nil && !slices.Contains(over, control.StackLimitStacks) {
			f.form.Focus("new")
		}
		return cmd
	})
}

// submitLimits checks the form and asks the service what the new limits lead to; the question comes after its answer.
func (m *Model) submitLimits(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	var bad []kittui.FormProblem
	args := control.StackLimitsSetArgs{}
	var details []string
	for _, part := range []struct {
		id    string
		label kittui.TextID
		now   int
		set   **int
	}{{"stacks", textFieldMaxStacks, f.limits.MaxStacks, &args.MaxStacks}, {"new", textFieldMaxNew, f.limits.MaxNew, &args.MaxNew}} {
		n, err := strconv.Atoi(strings.TrimSpace(v[kittui.FieldID(part.id)].Text))
		switch {
		case err != nil || n < 1 || n > f.limits.Highest:
			bad = append(bad, m.bad(part.id, textProblemLimit, f.limits.Highest))
		case n != part.now:
			*part.set = &n
			details = append(details, m.changeLine(part.label, strconv.Itoa(part.now), strconv.Itoa(n)))
		}
	}
	switch {
	case len(bad) > 0:
		f.problems(bad...)
		return nil
	case len(details) == 0:
		f.problem(m.text.Lookup(textProblemLimitsSame), m.text.Lookup(textFormFix))
		return nil
	}
	return m.readLimits(f.engine, control.StackLimitsShowArgs{MaxStacks: args.MaxStacks, MaxNew: args.MaxNew},
		func(r control.StackLimitsResult) tea.Cmd { m.askLimits(f.engine, args, r, details); return nil })
}

// askLimits asks for the change. r is what the service says the new limits lead to.
func (m *Model) askLimits(engine string, args control.StackLimitsSetArgs, r control.StackLimitsResult, details []string) {
	t := m.text
	question := t.Lookup(textAskLimits)
	if m.multiEngine() && engine != "" {
		question = t.Lookup(textAskLimitsOf, engine)
	}
	consequence := t.Lookup(textWhatLimits)
	if r.Held > 0 {
		consequence = m.startsText(r.Starts)
		if r.Left > 0 {
			consequence += " " + plural(t, r.Left, textHeldLeftOne, textHeldLeftMany)
		}
	}
	argv := []string{"stack", "limits", "set"}
	if args.MaxStacks != nil {
		argv = append(argv, "--max-stacks", limitArg(args.MaxStacks))
	}
	if args.MaxNew != nil {
		argv = append(argv, "--max-new", limitArg(args.MaxNew))
	}
	ctx := m.engineCtx(engine)
	m.askSetting(settingChange{title: textTitleLimitsSet, question: question, consequence: consequence, details: details, op: opLimitsSet,
		name: engine, args: m.engineArgs(engine, append(argv, "--yes", "--output", "json")),
		direct: func(b Backend) (any, error) { return setLimits(ctx, b, args) },
		decode: func(run sudoRun) (any, bool) {
			var res limitsSet
			ok := run.decode(&res) && res.MaxStacks > 0
			return res, ok
		}})
}

func setLimits(ctx context.Context, b Backend, args control.StackLimitsSetArgs) (any, error) {
	lb, ok := b.(StackLimitsBackend)
	if !ok {
		return nil, control.NewError(control.CodeUnknownCommand, "the service has no limits for stacks")
	}
	res, err := lb.StackLimitsSet(ctx, args)
	return limitsSet{res}, err
}

// limitsSet is the answer of the change.
type limitsSet struct{ control.StackLimitsResult }

func (l limitsSet) finish(m *Model, done func(string, ...string)) tea.Cmd {
	text := m.text.Lookup(textDoneLimits)
	if l.Held > 0 {
		text += " " + m.startsText(l.Starts)
	}
	done(text)
	m.set.limits = part{}
	cmds := []tea.Cmd{m.reloadNow(), m.readHeld()}
	if m.area == areaSettings {
		cmds = append(cmds, m.loadPage(true))
	}
	return tea.Batch(cmds...)
}
