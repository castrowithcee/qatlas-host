package tui

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The update rules of a stack: a form in the detail with the mode, the ceiling, the major jump, the
// observation time and, per version variable, a tag filter, a changelog repository and a release line. It sets the update
// section only; the rest of the settings stays as the service holds it.

const formUpdate formKind = formFolderURL + 1

// The limits of the rules, as the service enforces them; the form checks them early so a refusal comes at the
// field. The interface cannot import the rules, so they are repeated here.
const (
	maxObserveMinutes   = 1440
	minRunLimit         = 5 * time.Minute
	maxRunLimit         = 6 * time.Hour
	defaultRunLimit     = "30m"
	minIntervalSecs     = 30
	maxIntervalSecs     = 86400
	defaultIntervalSecs = 60
	defaultTrigger      = "window"
)

var (
	varNameRe   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]*$`)
	repoOwnerRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}$`)
	repoNameRe  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
	// fieldPathRe finds the field path the service names in a refusal, such as "update.tags.APP_VERSION:".
	fieldPathRe = regexp.MustCompile(`update\.(mode|ceiling|major|observe|run_limit|trigger|interval|tags|changelog|line|promote_source)(?:\.([A-Za-z0-9_.-]+?))?:`)
)

// Defaults of a stack's rules when it has none, as the service applies them.
const (
	defaultMode    = "manual"
	defaultCeiling = "minor"
	defaultMajor   = "stepwise"
	defaultObserve = 60
)

// validRepo reports whether s is a GitHub repository as owner/name.
func validRepo(s string) bool {
	owner, name, ok := strings.Cut(s, "/")
	return ok && repoOwnerRe.MatchString(owner) && repoNameRe.MatchString(name) && name != "." && name != ".."
}

func checkTag(m *Model, e listEntry) []kittui.FormProblem {
	var ps []kittui.FormProblem
	if !varNameRe.MatchString(e.key) {
		ps = append(ps, m.bad("key", textProblemVarName))
	}
	if _, err := regexp.Compile(e.value); err != nil {
		ps = append(ps, m.bad("value", textProblemRegex, err.Error()))
	}
	return ps
}

func checkChangelog(m *Model, e listEntry) []kittui.FormProblem {
	var ps []kittui.FormProblem
	if !varNameRe.MatchString(e.key) {
		ps = append(ps, m.bad("key", textProblemVarName))
	}
	if !validRepo(e.value) {
		ps = append(ps, m.bad("value", textProblemRepo))
	}
	return ps
}

func checkLine(m *Model, e listEntry) []kittui.FormProblem {
	var ps []kittui.FormProblem
	if !varNameRe.MatchString(e.key) {
		ps = append(ps, m.bad("key", textProblemVarName))
	}
	if e.value != "major" && e.value != "minor" {
		ps = append(ps, m.bad("value", textProblemLine))
	}
	return ps
}

// stackInfo is the listed stack of that name.
func (m *Model) stackInfo(stack string) (control.StackInfo, bool) {
	engine := m.stackEngineOf(stack)
	for _, s := range m.snap.stacks.Stacks {
		if s.Name == stack && inEngine(s.Engine, engine) {
			return s, true
		}
	}
	return control.StackInfo{}, false
}

// stackVars are the version variables of the images of a stack, each once, in the order of the images.
func (m *Model) stackVars(stack string) []string {
	info, _ := m.stackInfo(stack)
	var vars []string
	for _, img := range info.Images {
		if img.Var != "" && !slices.Contains(vars, img.Var) {
			vars = append(vars, img.Var)
		}
	}
	return vars
}

// sourceKind is the kind of the stack folder a stack comes from, empty when it is not known.
func (m *Model) sourceKind(stack string) string {
	s, _ := m.sourceOf(stack)
	return s.Kind
}

// sourceOf is the stack folder a stack comes from; false when it is not known.
func (m *Model) sourceOf(stack string) (control.SourceStatus, bool) {
	info, ok := m.stackInfo(stack)
	if !ok {
		return control.SourceStatus{}, false
	}
	sources := m.snap.status.Engine.Sources
	for _, s := range sources {
		if s.ID == info.Source && inEngine(s.Engine, info.Engine) {
			return s, true
		}
	}
	if len(sources) == 1 {
		return sources[0], true
	}
	return control.SourceStatus{}, false
}

func entriesOf(m map[string]string) []listEntry {
	out := make([]listEntry, 0, len(m))
	for k, v := range m {
		out = append(out, listEntry{key: k, value: v})
	}
	return out
}

func mapOf(entries []listEntry) map[string]string {
	if len(entries) == 0 {
		return nil
	}
	out := make(map[string]string, len(entries))
	for _, e := range entries {
		out[e.key] = e.value
	}
	return out
}

// choicesWith are the variables of the stack and the keys the rules name that the stack no longer has, so
// that such an entry can still be changed or seen.
func choicesWith(vars []string, entries []listEntry) []string {
	out := slices.Clone(vars)
	for _, e := range entries {
		if !slices.Contains(out, e.key) {
			out = append(out, e.key)
		}
	}
	slices.Sort(out)
	return out
}

// updateFormFor builds the form from the stored rules, or from the defaults for a stack without any.
func (m *Model) updateFormFor(res control.StackSettingsResult) tea.Cmd {
	stack, ok := m.detailStack()
	if !ok || stack != res.Stack || m.set.form != nil || m.modal != nil {
		return nil
	}
	before := settingsOf(res)
	u := updateRulesOf(before)
	tags, logs, lines := u.tags, u.changelog, u.line
	vars := m.stackVars(stack)
	tagEd := m.newListEditor(listEditorSpec{field: "tags", title: textTitleTags, pair: true, keyLabel: textColVariable, keyHint: textHintVariable,
		valueLabel: textColPattern, valueHint: textHintPattern, intro: textTagsIntro, empty: textTagsEmpty,
		choices: choicesWith(vars, tags), check: checkTag, preview: true, templates: true}, tags)
	logEd := m.newListEditor(listEditorSpec{field: "changelog", title: textTitleChangelog, pair: true, keyLabel: textColVariable, keyHint: textHintVariable,
		valueLabel: textColRepository, valueHint: textHintRepository, intro: textChangelogIntro, empty: textChangelogEmpty,
		choices: choicesWith(vars, logs), check: checkChangelog}, logs)
	lineEd := m.newListEditor(listEditorSpec{field: "line", title: textTitleLine, pair: true, keyLabel: textColVariable, keyHint: textHintVariable,
		valueLabel: textColLine, valueHint: textHintLineValue, intro: textLineIntro, empty: textLineEmpty,
		choices: choicesWith(vars, lines), check: checkLine}, lines)
	if tagEd == nil || logEd == nil || lineEd == nil {
		return nil
	}
	pick := func(id string, label, hint kittui.TextID, cur string, cs ...kittui.Choice) kittui.FormField {
		return kittui.FormField{ID: kittui.FieldID(id), Kind: kittui.FieldChoice, Label: label, Hint: hint, Choices: cs,
			Value: kittui.FormValue{Choice: kittui.ChoiceID(cur)}}
	}
	list := func(ed *listEditor, label, hint kittui.TextID) kittui.FormField {
		return kittui.FormField{ID: ed.spec.field, Kind: kittui.FieldList, Label: label, Hint: hint, Value: kittui.FormValue{Text: ed.summary()}}
	}
	f := m.newSettingsForm(formUpdate, textTitleUpdate, []kittui.FormField{
		pick("mode", textFieldUpdateMode, textHintUpdateMode, u.mode, choice("automatic", textModeAutomatic), choice("manual", textModeManual)),
		pick("ceiling", textFieldCeiling, textHintCeiling, u.ceiling, choice("patch", textCeilingPatch), choice("minor", textCeilingMinor),
			choice("major", textCeilingMajor)),
		pick("major", textFieldMajor, textHintMajor, u.major, choice("stepwise", textMajorStepwise), choice("direct", textMajorDirect)),
		textField("observe", textFieldObserve, textHintObserve, strconv.Itoa(u.observe)),
		textField("run_limit", textFieldRunLimit, textHintRunLimit, u.runLimit),
		pick("trigger", textFieldTrigger, textHintTrigger, u.trigger, choice("window", textTriggerWindow), choice("interval", textTriggerInterval),
			choice("webhook", textTriggerWebhook)),
		textField("interval", textFieldInterval, textHintInterval, strconv.Itoa(u.interval)),
		list(tagEd, textFieldTags, textHintTags),
		list(logEd, textFieldChangelog, textHintChangelog),
		list(lineEd, textFieldLine, textHintLine),
		textField("promote_source", textFieldPromoteSource, textHintPromoteSource, u.promoteSource),
	})
	if f == nil {
		return nil
	}
	f.stack, f.before = stack, before
	f.lists = map[kittui.FieldID]*listEditor{"tags": tagEd, "changelog": logEd, "line": lineEd}
	m.openForm(f)
	return m.askSuggest(f)
}

func cmpOr(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// updateRules are the values a saved form came to.
type updateRules struct {
	mode, ceiling, major  string
	promoteSource         string
	observe               int
	runLimit              string
	trigger               string
	interval              int
	tags, changelog, line []listEntry
}

// updateRulesOf are the rules the form shows for the settings: the stored ones, the defaults for what they leave out.
func updateRulesOf(s control.StackSettings) updateRules {
	r := updateRules{mode: defaultMode, ceiling: defaultCeiling, major: defaultMajor, observe: defaultObserve,
		runLimit: defaultRunLimit, trigger: defaultTrigger, interval: defaultIntervalSecs}
	if cur := s.Update; cur != nil {
		r.mode, r.ceiling, r.major = cmpOr(cur.Mode, defaultMode), cmpOr(cur.Ceiling, defaultCeiling), cmpOr(cur.Major, defaultMajor)
		if cur.Observe != nil {
			r.observe = *cur.Observe
		}
		r.runLimit = cmpOr(cur.RunLimit, defaultRunLimit)
		r.trigger = cmpOr(cur.Trigger, defaultTrigger)
		if cur.Interval != nil {
			r.interval = *cur.Interval
		}
		r.tags, r.changelog, r.line, r.promoteSource = entriesOf(cur.Tags), entriesOf(cur.Changelog), entriesOf(cur.Line), cur.PromoteSource
	}
	return r
}

// submitUpdate checks the form like the service checks the rules and, when they hold up, asks for the
// confirmation. Nothing is sent before its yes.
func (m *Model) submitUpdate(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	r := updateRules{mode: string(v["mode"].Choice), ceiling: string(v["ceiling"].Choice), major: string(v["major"].Choice),
		trigger: string(v["trigger"].Choice), promoteSource: strings.TrimSpace(v["promote_source"].Text), tags: f.lists["tags"].entries, changelog: f.lists["changelog"].entries, line: f.lists["line"].entries}
	var ps []kittui.FormProblem
	n, err := strconv.Atoi(strings.TrimSpace(v["observe"].Text))
	if err != nil || n < 0 || n > maxObserveMinutes {
		ps = append(ps, m.bad("observe", textProblemObserve, maxObserveMinutes))
	}
	r.observe = n
	r.runLimit = strings.TrimSpace(v["run_limit"].Text)
	ps = append(ps, m.checkRunLimit(r.runLimit)...)
	ps = append(ps, m.checkPromoteSource(r.promoteSource, f.stack)...)
	if r.trigger == "interval" {
		iv, err := strconv.Atoi(strings.TrimSpace(v["interval"].Text))
		if err != nil || iv < minIntervalSecs || iv > maxIntervalSecs {
			ps = append(ps, m.bad("interval", textProblemInterval, minIntervalSecs, maxIntervalSecs))
		}
		r.interval = iv
	}
	for _, group := range []struct {
		field   kittui.FieldID
		entries []listEntry
		check   func(*Model, listEntry) []kittui.FormProblem
	}{{"tags", r.tags, checkTag}, {"changelog", r.changelog, checkChangelog}, {"line", r.line, checkLine}} {
		for _, e := range group.entries {
			for _, p := range group.check(m, e) {
				ps = append(ps, kittui.FormProblem{Field: group.field, Cause: e.key + ": " + p.Cause, NextStep: p.NextStep})
			}
		}
	}
	if len(ps) > 0 {
		f.problems(ps...)
		return nil
	}
	t := m.text
	stack := f.stack
	what := textWhatUpdateUnknown
	switch m.sourceKind(stack) {
	case control.SourceKindRemote:
		what = textWhatUpdateRemote
	case control.SourceKindLocal:
		what = textWhatUpdateLocal
	}
	m.askSettingsChange(f, textTitleUpdate, t.Lookup(textAskUpdateRules, stack), t.Lookup(what), updateDoc(updateRulesOf(f.before)), updateDoc(r), updateEdit(r))
	return nil
}

// updateEdit sets the update rules on the settings the service holds now, so that what the form does not
// show stays as it is.
func updateEdit(r updateRules) settingsEdit {
	return func(s *control.StackSettings) {
		u := &control.StackUpdateSettings{Mode: r.mode, Ceiling: r.ceiling, Major: r.major, Observe: &r.observe,
			RunLimit: r.runLimit, Tags: mapOf(r.tags), Changelog: mapOf(r.changelog), Line: mapOf(r.line), PromoteSource: r.promoteSource}
		if r.trigger == "interval" {
			u.Trigger, u.Interval = r.trigger, &r.interval
		} else if r.trigger != defaultTrigger {
			u.Trigger = r.trigger
		}
		if s.Update != nil {
			u.Groups = s.Update.Groups // not shown in the form, kept as it is
		}
		s.Update = u
	}
}

// updateDoc is what the form shows of the rules, as the settings file names it.
func updateDoc(r updateRules) any {
	u := map[string]any{"mode": r.mode, "ceiling": r.ceiling, "major": r.major, "observe": r.observe, "run_limit": r.runLimit, "trigger": r.trigger}
	if r.trigger == "interval" {
		u["interval"] = r.interval
	}
	if len(r.tags) > 0 {
		u["tags"] = mapOf(r.tags)
	}
	if len(r.changelog) > 0 {
		u["changelog"] = mapOf(r.changelog)
	}
	if len(r.line) > 0 {
		u["line"] = mapOf(r.line)
	}
	if r.promoteSource != "" {
		u["promote_source"] = r.promoteSource
	}
	return map[string]any{"update": u}
}

// updateProblems places a refusal of the service at the field its path names; ok is false for any other
// refusal, which stands above the form.
func (m *Model) updateProblems(err error) (kittui.FormProblem, bool) {
	var remote *control.Error
	if !errors.As(err, &remote) || remote.Code != control.CodeInvalid {
		return kittui.FormProblem{}, false
	}
	sub := fieldPathRe.FindStringSubmatch(remote.Message)
	if sub == nil {
		return kittui.FormProblem{}, false
	}
	return kittui.FormProblem{Field: kittui.FieldID(sub[1]), Cause: m.serviceText(err), NextStep: m.text.Lookup(textFormFix)}, true
}

// formUpdateLines is the line above the form.
func (m *Model) formUpdateLines(f *settingsForm, width int) []string {
	lines := m.wrapped(detailMargin, kittui.StyleHint, m.text.Lookup(textUpdateIntro, f.stack), width)
	return append(lines, "")
}

// checkPromoteSource refuses a source that is not the name of a stack or is the stack itself, as the service does.
func (m *Model) checkPromoteSource(source, stack string) []kittui.FormProblem {
	if source != "" && (!stackNameRe.MatchString(source) || source == stack) {
		return []kittui.FormProblem{m.bad("promote_source", textProblemPromoteSource)}
	}
	return nil
}

// checkRunLimit refuses a run time limit outside the bounds of the rules.
func (m *Model) checkRunLimit(text string) []kittui.FormProblem {
	if d, err := time.ParseDuration(text); err != nil || d < minRunLimit || d > maxRunLimit {
		return []kittui.FormProblem{m.bad("run_limit", textProblemRunLimit)}
	}
	return nil
}
