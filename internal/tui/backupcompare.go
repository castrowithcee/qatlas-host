package tui

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// formBackupCompare asks which parts of the plan of a restore show as chosen.
const formBackupCompare formKind = 941

// actBackupCompare compares the snapshot under the cursor with this server. P (plan) is free on the regular backup page.
const actBackupCompare kittui.ActionID = "bkcompare"

// compareRow is one row of the answer of `qhost backup compare --output json`: a summary, a finding, a line of what
// fits or a part of the plan, told apart by Kind.
type compareRow struct {
	Kind     string `json:"kind"`
	Topic    string `json:"topic"`
	Status   string `json:"status"`
	Selected string `json:"selected"`
	Text     string `json:"text"`
	Advice   string `json:"advice"`
	ID       string `json:"id"`
	Values   string `json:"values"`
}

// compareView is a snapshot compared with this server. chosen holds the preset of each part the admin can turn; it is
// only shown and starts a restore of nothing.
type compareView struct {
	target, snapshot string
	rows             []compareRow
	chosen           map[string]bool
}

func compareArgs(target, snapshot string) []string {
	return []string{"backup", "compare", "--output", "json", "--", target, snapshot}
}

// askBackupCompare asks to compare the snapshot under the cursor. Only root decrypts the key of its target, so it runs
// through sudo; nothing is changed.
func (m *Model) askBackupCompare() {
	target, snapshot, ok := m.selectedSnapshot()
	if !ok {
		return
	}
	t := m.text
	m.askSudo(sudoAsk{title: textTitleBkCompare, question: t.Lookup(textAskBkCompare, snapshot, target), consequence: t.Lookup(textWhatBkCompare),
		args: compareArgs(target, snapshot), done: m.showBackupCompare(target, snapshot)})
}

// showBackupCompare shows the answer of the command as a sheet, or says why there is none.
func (m *Model) showBackupCompare(target, snapshot string) func(sudoRun) tea.Cmd {
	return func(r sudoRun) tea.Cmd {
		var rows []compareRow
		if !r.decode(&rows) || r.code != "" || len(rows) == 0 {
			m.hostNotice(m.text.Lookup(textBkCompareFailed, snapshot), []kittui.DialogLine{{Text: r.problem, Style: kittui.StyleWarn}})
			return nil
		}
		v := &compareView{target: target, snapshot: snapshot, rows: rows, chosen: map[string]bool{}}
		for _, p := range v.rowsOf("plan") {
			v.chosen[p.ID] = p.Selected == "yes"
		}
		m.bk.compare = v
		m.showCompareSheet()
		return nil
	}
}

func (v *compareView) rowsOf(kind string) []compareRow {
	var out []compareRow
	for _, r := range v.rows {
		if r.Kind == kind {
			out = append(out, r)
		}
	}
	return out
}

// selectable are the parts of the plan the admin can turn the other way: the status of the others ends in (fixed).
func (v *compareView) selectable() []compareRow {
	var out []compareRow
	for _, p := range v.rowsOf("plan") {
		if !strings.HasSuffix(p.Status, "(fixed)") {
			out = append(out, p)
		}
	}
	return out
}

// showCompareSheet opens the comparison; with parts to turn it offers the choice of them.
func (m *Model) showCompareSheet() {
	v, t := m.bk.compare, m.text
	conflicts := 0
	for _, f := range v.rowsOf("finding") {
		if f.Status == "possible-conflict" {
			conflicts++
		}
	}
	question := t.Lookup(textBkCompareHead, v.snapshot, v.target)
	consequence := t.Lookup(textBkCompareSummary, conflicts, len(v.rowsOf("finding"))-conflicts)
	answers := []kittui.Answer{{Action: actNo, Label: textAnswerClose}}
	if len(v.selectable()) > 0 {
		answers = append([]kittui.Answer{{Action: actChoose, Label: textAnswerBkCompareChoose}}, answers...)
	}
	yes := func() tea.Cmd { return nil }
	if m.comparesForGuide(v) {
		answers = append([]kittui.Answer{{Action: actYes, Label: textAnswerGdPlan}}, answers...)
		yes = func() tea.Cmd { return m.takeGuidePlan(v) }
	}
	m.askSheet(textTitleBkCompare, question, consequence, func(width int) []string { return m.compareLines(v, width) }, answers, yes)
	if m.modal != nil && m.modal.kind == modalSheet && m.modal.question == question {
		m.modal.choose = func() tea.Cmd { return m.openForm(m.compareForm(v)) }
	}
}

// compareLines are the lines of the sheet: what is missing, the findings, what fits and the plan.
func (m *Model) compareLines(v *compareView, width int) []string {
	t := m.text
	var lines []string
	head := func(id kittui.TextID) {
		lines = append(lines, "", m.line(detailMargin, kittui.StyleActive, t.Lookup(id), width))
	}
	for _, r := range v.rowsOf("summary") {
		if r.ID == "missing" {
			lines = append(lines, m.wrapped(detailMargin, kittui.StyleWarn, m.missingText(r.Text), width)...)
		}
	}
	head(textBkCompareFindings)
	findings := v.rowsOf("finding")
	if len(findings) == 0 {
		lines = append(lines, m.wrapped(detailIndent, kittui.StyleHint, t.Lookup(textBkCompareNoFindings), width)...)
	}
	for _, f := range findings {
		lines = append(lines, m.findingLines(f, width)...)
	}
	if fits := v.rowsOf("fit"); len(fits) > 0 {
		head(textBkCompareFits)
		for _, f := range fits {
			lines = append(lines, m.wrapped(detailIndent, kittui.StyleOK, "- "+f.Text, width)...)
		}
	}
	head(textBkComparePlan)
	for _, p := range v.rowsOf("plan") {
		lines = append(lines, m.planLines(v, p, width)...)
	}
	return lines
}

// findingLines is a finding with its level, its sentence and its advice, in the language of the interface.
func (m *Model) findingLines(f compareRow, width int) []string {
	t := m.text
	style, level := kittui.StyleHint, t.Lookup(textBkCompareInfo)
	if f.Status == "possible-conflict" {
		style, level = kittui.StyleWarn, t.Lookup(textBkCompareConflict)
	}
	text, advice := m.findingWords(f)
	lines := m.wrapped(detailIndent, style, level+": "+text, width)
	if advice != "" {
		lines = append(lines, m.wrapped(detailIndent+2, kittui.StyleHint, t.Lookup(textBkCompareAdvice, advice), width)...)
	}
	return lines
}

// findingWords is the sentence and the advice of a finding. German fills the wording of its rule with the values the
// rule reported; a rule or a number of values it does not know keeps the English text.
func (m *Model) findingWords(f compareRow) (text, advice string) {
	text, advice = f.Text, f.Advice
	if m.lang != i18n.German {
		return
	}
	var vals []string
	if f.Values != "" && json.Unmarshal([]byte(f.Values), &vals) != nil {
		return
	}
	r, ok := compareRules[f.ID]
	if f.ID == "docker-rootless" {
		r, ok = compareRule{1, rootlessEngineDE, rootlessAdviceDE}, true
		if strings.HasPrefix(f.Text, "The snapshot names") {
			r.text = rootlessAccountsDE
		}
	}
	if !ok || len(vals) != r.n {
		return
	}
	args := make([]any, len(vals))
	for i, s := range tidyValues(f.ID, vals) {
		args[i] = s
	}
	return fillWording(r.text, args), fillWording(r.advice, args)
}

// fillWording puts the values into the wording; one without a place for values stands as it is.
func fillWording(wording string, args []any) string {
	if !strings.Contains(wording, "%") {
		return wording
	}
	return fmt.Sprintf(wording, args...)
}

// tidyValues rounds the load values, which the comparison reports unrounded, as its English text does.
func tidyValues(rule string, vals []string) []string {
	out := append([]string{}, vals...)
	if rule == "cpu" || rule == "cpu-tight" {
		for i, digits := range map[int]int{0: 1, 2: 0} {
			if f, err := strconv.ParseFloat(out[i], 64); err == nil {
				out[i] = strconv.FormatFloat(f, 'f', digits, 64)
			}
		}
	}
	return out
}

// missingText says what the snapshot lacks; German names the cause the English text names.
func (m *Model) missingText(english string) string {
	if m.lang != i18n.German {
		return english
	}
	switch {
	case strings.Contains(english, "larger than the limit"):
		return m.text.Lookup(textBkCompareMissingLarge)
	case strings.Contains(english, "newer release"):
		return m.text.Lookup(textBkCompareMissingNewer)
	case strings.Contains(english, "is damaged"):
		return m.text.Lookup(textBkCompareMissingDamaged)
	}
	return m.text.Lookup(textBkCompareMissing)
}

var (
	otherFirewallTool   = regexp.MustCompile(`^the old server used (.+) and this one uses (.+), so its open ports come over with the firewall that is on here, the SSH port of this server stays open, and it comes last with a time limit$`)
	fixedFirewallTool   = regexp.MustCompile(`^the old server used (.+) and this one uses (.+), which Qatlas Host does not change, so no port is opened$`)
	packageOtherDistro  = regexp.MustCompile(`^the old server ran (.+) and this one runs (.+), so names, sources and files do not fit$`)
	packageOtherVersion = regexp.MustCompile(`^the old server ran version (.+) and this one runs (.+), so packages may not fit: choose by hand$`)
)

const noDescriptionSuffix = ". The snapshot has no description, so it is not known whether this fits"

// planReason is the reason of a part in the language of the interface. German knows the reasons of the plan; one it
// does not know, as after a newer comparison, stays English.
func (m *Model) planReason(english string) string {
	if m.lang != i18n.German {
		return english
	}
	base, hadSuffix := strings.CutSuffix(english, noDescriptionSuffix)
	reason := m.reasonWords(base)
	if hadSuffix {
		reason += ". Der Stand hat keine Beschreibung, daher ist nicht bekannt, ob das passt"
	}
	return reason
}

func (m *Model) reasonWords(english string) string {
	if de, ok := compareReasons[english]; ok {
		return de
	}
	if de, ok := compareFixedReasons[english]; ok {
		return de
	}
	for re, tpl := range map[*regexp.Regexp]string{otherFirewallTool: compareRulesDE, fixedFirewallTool: compareRulesFixedDE, packageOtherDistro: compareDistroDE, packageOtherVersion: compareVersionDE} {
		if g := re.FindStringSubmatch(english); g != nil {
			return fmt.Sprintf(tpl, g[1], g[2])
		}
	}
	return english
}

// planLines is a part of the plan: its mark, name, action and reason. A part the admin cannot turn says so.
func (m *Model) planLines(v *compareView, p compareRow, width int) []string {
	t := m.text
	mark, style := "[ ]", kittui.StyleHint
	if v.chosen[p.ID] {
		mark, style = "[x]", kittui.StyleText
	}
	name, action, fixed := p.Topic, strings.TrimSuffix(p.Status, " (fixed)"), p.Status != strings.TrimSuffix(p.Status, " (fixed)")
	if m.lang == i18n.German {
		if de, ok := comparePartNames[p.ID]; ok {
			name = de
		}
	}
	line := t.Lookup(textBkComparePart, mark, name, t.Lookup(compareActionTexts[action]), m.planReason(p.Text))
	if fixed {
		line += " " + t.Lookup(textBkCompareFixed)
	}
	return m.wrapped(detailIndent, style, line, width)
}

// compareForm lets the admin turn the preset of each part the plan allows. It changes the view only.
func (m *Model) compareForm(v *compareView) *settingsForm {
	field := kittui.FormField{ID: "parts", Kind: kittui.FieldMultiple, Label: textFieldBkComparePlan, Hint: textHintBkComparePlan}
	for _, p := range v.selectable() {
		name := p.Topic
		if de, ok := comparePartNames[p.ID]; ok && m.lang == i18n.German {
			name = de
		}
		field.Choices = append(field.Choices, kittui.Choice{ID: kittui.ChoiceID(p.ID),
			Label: kittui.TextID(kittui.Escape(name + " (" + m.text.Lookup(compareActionTexts[strings.TrimSuffix(p.Status, " (fixed)")]) + ")"))})
		if v.chosen[p.ID] {
			field.Value.Selected = append(field.Value.Selected, kittui.ChoiceID(p.ID))
		}
	}
	f := m.newSettingsForm(formBackupCompare, textTitleBkCompare, []kittui.FormField{field})
	if f != nil {
		f.form.SetLead(textLeadBkCompare)
		if m.comparesForGuide(v) {
			f.form.SetLead(textLeadGdPlan)
		}
	}
	return f
}

// submitBackupCompare takes the choice into the view and shows the comparison again; nothing is restored.
func (m *Model) submitBackupCompare(v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	view := m.bk.compare
	m.dropForm()
	if view == nil {
		return nil
	}
	for _, p := range view.selectable() {
		view.chosen[p.ID] = false
	}
	for _, id := range v["parts"].Selected {
		view.chosen[string(id)] = true
	}
	m.showCompareSheet()
	return nil
}
