package tui

import (
	"context"
	"errors"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The backup and the compose files of a stack: two forms in the detail. Each sets its own section of the
// stack settings only; the rest stays as the service holds it.

const (
	formBackup  formKind = formUpdate + 1
	formCompose formKind = formBackup + 1
)

// The limits of the two sections, as the service enforces them; the forms check them early so a refusal comes
// at the field. The interface cannot import the rules, so they are repeated here.
const (
	maxComposeFiles = 16
	defaultKeep     = 7
)

var (
	volumeNameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)
	// backupPathRe and composePathRe find the field path the service names in a refusal.
	backupPathRe  = regexp.MustCompile(`backup(?:\.(paths|volumes|command|retention\.keep|retention\.max_age_days))?(?:\[\d+\])?:`)
	composePathRe = regexp.MustCompile(`compose\.files(?:\[\d+\])?:`)
)

// relativeProblem says whether p is no clean relative path below the stack folder.
func relativeProblem(p string) bool {
	switch {
	case p == "", strings.HasPrefix(p, "/"), strings.HasPrefix(p, `\`), strings.ContainsAny(p, "\x00\\"):
		return true
	}
	if slices.Contains(strings.Split(p, "/"), "..") {
		return true
	}
	return path.Clean(p) != p || p == "."
}

func checkBackupPath(m *Model, e listEntry) []kittui.FormProblem {
	if relativeProblem(e.key) {
		return []kittui.FormProblem{m.bad("key", textProblemPath)}
	}
	return nil
}

func checkComposeFile(m *Model, e listEntry) []kittui.FormProblem {
	if relativeProblem(e.key) {
		return []kittui.FormProblem{m.bad("key", textProblemPath)}
	}
	if strings.HasPrefix(e.key, "-") {
		return []kittui.FormProblem{m.bad("key", textProblemComposeDash)}
	}
	return nil
}

func plainEntries(values []string) []listEntry {
	out := make([]listEntry, len(values))
	for i, v := range values {
		out[i] = listEntry{key: v}
	}
	return out
}

func plainValues(entries []listEntry) []string {
	if len(entries) == 0 {
		return nil
	}
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.key
	}
	return out
}

func (m *Model) stackVolumes(stack string) []string {
	info, _ := m.stackInfo(stack)
	return info.Volumes
}

// volumeChoices are the saved volumes, in their order, then the others of the stack. A saved volume the
// stack no longer has stays in and is marked.
func volumeChoices(saved, known []string) []kittui.Choice {
	var out []kittui.Choice
	for _, v := range saved {
		label := kittui.TextID(v)
		if !slices.Contains(known, v) {
			label += " (!)"
		}
		out = append(out, kittui.Choice{ID: kittui.ChoiceID(v), Label: label})
	}
	for _, v := range known {
		if !slices.Contains(saved, v) {
			out = append(out, kittui.Choice{ID: kittui.ChoiceID(v), Label: kittui.TextID(v)})
		}
	}
	return out
}

// openBackupForm reads the settings of the detail's stack; the form opens when they arrive.
func (m *Model) openBackupForm() tea.Cmd { return m.openSettingsRead(opStackSettingsBackup) }

// openComposeForm is openBackupForm for the compose files.
func (m *Model) openComposeForm() tea.Cmd { return m.openSettingsRead(opStackSettingsCompose) }

func (m *Model) openSettingsRead(op settingOp) tea.Cmd {
	stack, ok := m.detailStack()
	if !ok || m.detailBusy() {
		return nil
	}
	ctx := m.engineCtx(m.stackEngineOf(stack))
	return m.writeCall(op, stack, func(b Backend) (any, error) { return b.StackSettings(ctx, stack) })
}

// listField is the field of a list editor.
func listField(ed *listEditor, label, hint kittui.TextID) kittui.FormField {
	return kittui.FormField{ID: ed.spec.field, Kind: kittui.FieldList, Label: label, Hint: hint, Value: kittui.FormValue{Text: ed.summary()}}
}

// backupFormFor builds the form from the stored backup section, or an empty one for a stack without it.
func (m *Model) backupFormFor(res control.StackSettingsResult) tea.Cmd {
	stack, ok := m.detailStack()
	if !ok || stack != res.Stack || m.set.form != nil || m.modal != nil {
		return nil
	}
	before := settingsOf(res)
	var cur control.StackBackupSettings
	if before.Backup != nil {
		cur = *before.Backup
	}
	pathEd := m.newListEditor(listEditorSpec{field: "paths", title: textTitleBackupPaths, valueLabel: textColPath, valueHint: textHintPath,
		intro: textPathsIntro, empty: textPathsEmpty, check: checkBackupPath}, plainEntries(cur.Paths))
	cmdEd := m.newListEditor(listEditorSpec{field: "command", title: textTitleBackupCommand, valueLabel: textColArgument, valueHint: textHintArgument,
		intro: textCommandIntro, empty: textCommandEmpty, ordered: true, repeat: true}, plainEntries(cur.Command))
	if pathEd == nil || cmdEd == nil {
		return nil
	}
	keep, maxAge := "", ""
	if bv := backupValuesOf(before); bv.keep > 0 {
		keep = strconv.Itoa(bv.keep)
	}
	if bv := backupValuesOf(before); bv.maxAge > 0 {
		maxAge = strconv.Itoa(bv.maxAge)
	}
	known := m.stackVolumes(stack)
	volumes := kittui.FormField{ID: "volumes", Label: textFieldBackupVolumes, Hint: textHintBackupVolumes}
	if cs := volumeChoices(cur.Volumes, known); len(cs) > 0 {
		volumes.Kind, volumes.Choices = kittui.FieldMultiple, cs
		for _, v := range cur.Volumes {
			volumes.Value.Selected = append(volumes.Value.Selected, kittui.ChoiceID(v))
		}
		if len(cur.Volumes) > 0 && slices.ContainsFunc(cur.Volumes, func(v string) bool { return !slices.Contains(known, v) }) {
			volumes.Hint = textHintBackupVolumesMissing
		}
	} else {
		volumes.Kind, volumes.Value.Text = kittui.FieldReadOnly, m.text.Lookup(textVolumesNone)
	}
	f := m.newSettingsForm(formBackup, textTitleBackup, []kittui.FormField{
		listField(pathEd, textFieldBackupPaths, textHintBackupPaths),
		volumes,
		listField(cmdEd, textFieldBackupCommand, textHintBackupCommand),
		textField("keep", textFieldKeep, textHintKeep, keep),
		textField("maxage", textFieldMaxAge, textHintMaxAge, maxAge),
	})
	if f == nil {
		return nil
	}
	f.stack, f.before = stack, before
	f.lists = map[kittui.FieldID]*listEditor{"paths": pathEd, "command": cmdEd}
	return m.openForm(f)
}

// composeFormFor builds the form from the stored compose files.
func (m *Model) composeFormFor(res control.StackSettingsResult) tea.Cmd {
	stack, ok := m.detailStack()
	if !ok || stack != res.Stack || m.set.form != nil || m.modal != nil {
		return nil
	}
	before := settingsOf(res)
	files := composeFilesOf(before)
	ed := m.newListEditor(listEditorSpec{field: "files", title: textTitleComposeFiles, valueLabel: textColFile, valueHint: textHintFile,
		intro: textComposeFilesIntro, empty: textComposeFilesEmpty, ordered: true, check: checkComposeFile}, plainEntries(files))
	if ed == nil {
		return nil
	}
	f := m.newSettingsForm(formCompose, textTitleCompose, []kittui.FormField{listField(ed, textFieldComposeFiles, textHintComposeFiles)})
	if f == nil {
		return nil
	}
	f.stack, f.before = stack, before
	f.lists = map[kittui.FieldID]*listEditor{"files": ed}
	return m.openForm(f)
}

// backupValues are what a saved backup form came to.
type backupValues struct {
	paths, volumes, command []string
	keep, maxAge            int
}

// backupValuesOf are the values the form shows for the settings; a section without a retention shows the
// default count.
func backupValuesOf(s control.StackSettings) backupValues {
	var r backupValues
	if b := s.Backup; b != nil {
		r.paths, r.volumes, r.command = b.Paths, b.Volumes, b.Command
		if rt := b.Retention; rt != nil {
			r.keep, r.maxAge = max(rt.Keep, 0), max(rt.MaxAgeDays, 0)
		}
	}
	if r.keep == 0 && r.maxAge == 0 {
		r.keep = defaultKeep
	}
	return r
}

// backupDoc is what the form shows of the backup, as the settings file names it.
func backupDoc(r backupValues) any {
	b := map[string]any{}
	for k, v := range map[string][]string{"paths": r.paths, "volumes": r.volumes, "command": r.command} {
		if len(v) > 0 {
			b[k] = v
		}
	}
	rt := map[string]any{}
	if r.keep > 0 {
		rt["keep"] = r.keep
	}
	if r.maxAge > 0 {
		rt["max_age_days"] = r.maxAge
	}
	if len(rt) > 0 {
		b["retention"] = rt
	}
	return map[string]any{"backup": b}
}

func composeDoc(files []string) any {
	if len(files) == 0 {
		return map[string]any{}
	}
	return map[string]any{"compose": map[string]any{"files": files}}
}

func composeFilesOf(s control.StackSettings) []string {
	if s.Compose == nil {
		return nil
	}
	return s.Compose.Files
}

// positive reads an optional whole number of at least 1; 0 stands for empty.
func positive(s string) (n int, ok bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, true
	}
	n, err := strconv.Atoi(s)
	return n, err == nil && n >= 1
}

// submitBackup checks the form like the service checks the section and, when it holds up, asks for the
// confirmation. Nothing is sent before its yes.
func (m *Model) submitBackup(f *settingsForm, v map[kittui.FieldID]kittui.FormValue) tea.Cmd {
	r := backupValues{paths: plainValues(f.lists["paths"].entries), command: plainValues(f.lists["command"].entries)}
	for _, id := range v["volumes"].Selected {
		r.volumes = append(r.volumes, string(id))
	}
	var ps []kittui.FormProblem
	if len(r.paths) == 0 && len(r.volumes) == 0 && len(r.command) == 0 {
		ps = append(ps, m.bad("paths", textProblemBackupNeeded))
	}
	for _, p := range r.paths {
		if relativeProblem(p) {
			ps = append(ps, kittui.FormProblem{Field: "paths", Cause: p + ": " + m.text.Lookup(textProblemPath), NextStep: m.text.Lookup(textFormFix)})
		}
	}
	for _, name := range r.volumes {
		if !volumeNameRe.MatchString(name) {
			ps = append(ps, kittui.FormProblem{Field: "volumes", Cause: name + ": " + m.text.Lookup(textProblemVolume), NextStep: m.text.Lookup(textFormFix)})
		}
	}
	if len(r.command) > 0 && r.command[0] == "" {
		ps = append(ps, m.bad("command", textProblemCommand))
	}
	var ok bool
	if r.keep, ok = positive(v["keep"].Text); !ok {
		ps = append(ps, m.bad("keep", textProblemKeep))
	}
	if r.maxAge, ok = positive(v["maxage"].Text); !ok {
		ps = append(ps, m.bad("maxage", textProblemMaxAge))
	}
	if len(ps) > 0 {
		f.problems(ps...)
		return nil
	}
	stack := f.stack
	m.askSettingsChange(f, textTitleBackup, m.text.Lookup(textAskBackup, stack), m.whatSettings(stack, textWhatBackupAfter),
		backupDoc(backupValuesOf(f.before)), backupDoc(r), backupEdit(r))
	return nil
}

// whatSettings says where a commit of the stack's settings goes, by the kind of its stack folder, and what
// the change acts on.
func (m *Model) whatSettings(stack string, after kittui.TextID) string {
	what := textWhatSettingsUnknown
	switch m.sourceKind(stack) {
	case control.SourceKindRemote:
		what = textWhatSettingsRemote
	case control.SourceKindLocal:
		what = textWhatSettingsLocal
	}
	return m.text.Lookup(what) + " " + m.text.Lookup(after)
}

// submitCompose checks the file list and, when it holds up, asks for the confirmation. An empty list takes the
// section out, which leaves the files to the stack's own detection.
func (m *Model) submitCompose(f *settingsForm) tea.Cmd {
	files := plainValues(f.lists["files"].entries)
	var ps []kittui.FormProblem
	if len(files) > maxComposeFiles {
		ps = append(ps, m.bad("files", textProblemComposeMax, maxComposeFiles))
	}
	seen := map[string]bool{}
	for _, p := range files {
		cause := ""
		switch {
		case relativeProblem(p):
			cause = m.text.Lookup(textProblemPath)
		case strings.HasPrefix(p, "-"):
			cause = m.text.Lookup(textProblemComposeDash)
		case seen[p]:
			cause = m.text.Lookup(textProblemListTwice, p)
		}
		seen[p] = true
		if cause != "" {
			ps = append(ps, kittui.FormProblem{Field: "files", Cause: p + ": " + cause, NextStep: m.text.Lookup(textFormFix)})
		}
	}
	if len(ps) > 0 {
		f.problems(ps...)
		return nil
	}
	stack := f.stack
	m.askSettingsChange(f, textTitleCompose, m.text.Lookup(textAskCompose, stack), m.whatSettings(stack, textWhatComposeAfter),
		composeDoc(composeFilesOf(f.before)), composeDoc(files), composeEdit(files))
	return nil
}

// currentSettings are the settings the service holds now.
func currentSettings(ctx context.Context, b Backend, stack string) (control.StackSettings, error) {
	cur, err := b.StackSettings(ctx, stack)
	if err != nil {
		return control.StackSettings{}, err
	}
	return settingsOf(cur), nil
}

// backupEdit sets the backup section on the settings the service holds now, so that what the form does not
// show stays as it is.
func backupEdit(r backupValues) settingsEdit {
	return func(s *control.StackSettings) {
		bk := &control.StackBackupSettings{Paths: r.paths, Volumes: r.volumes, Command: r.command}
		if s.Backup != nil {
			bk.Enabled = s.Backup.Enabled // the form has no switch; keep an existing one
		}
		if r.keep > 0 || r.maxAge > 0 {
			bk.Retention = &control.StackRetentionSettings{Keep: r.keep, MaxAgeDays: r.maxAge}
		}
		s.Backup = bk
	}
}

// composeEdit sets the compose files on the settings the service holds now.
func composeEdit(files []string) settingsEdit {
	return func(s *control.StackSettings) {
		s.Compose = nil
		if len(files) > 0 {
			s.Compose = &control.StackComposeSettings{Files: files}
		}
	}
}

// settingsProblems places a refusal of the service at the field its path names; ok is false for any other
// refusal, which stands above the form.
func (m *Model) settingsProblems(kind formKind, err error) (kittui.FormProblem, bool) {
	var remote *control.Error
	if !errors.As(err, &remote) || remote.Code != control.CodeInvalid {
		return kittui.FormProblem{}, false
	}
	var field kittui.FieldID
	switch kind {
	case formUpdate:
		return m.updateProblems(err)
	case formBackup:
		sub := backupPathRe.FindStringSubmatch(remote.Message)
		if sub == nil {
			return kittui.FormProblem{}, false
		}
		field = map[string]kittui.FieldID{"": "paths", "paths": "paths", "volumes": "volumes", "command": "command",
			"retention.keep": "keep", "retention.max_age_days": "maxage"}[sub[1]]
	case formCheck:
		return m.checkProblems(remote.Message, err)
	case formCompose:
		if !composePathRe.MatchString(remote.Message) {
			return kittui.FormProblem{}, false
		}
		field = "files"
	default:
		return kittui.FormProblem{}, false
	}
	return kittui.FormProblem{Field: field, Cause: m.serviceText(err), NextStep: m.text.Lookup(textFormFix)}, true
}

// settingsSaved says what a confirmed save came to, by the form that asked.
func (m *Model) settingsSaved(res control.StackSettingsSetResult, done func(text string, details ...string)) tea.Cmd {
	same, saved := textDoneUpdateSame, textDoneUpdate
	if f := m.set.form; f != nil {
		switch f.kind {
		case formBackup:
			same, saved = textDoneBackupSame, textDoneBackup
		case formCompose:
			same, saved = textDoneComposeSame, textDoneCompose
		case formCheck:
			same, saved = textDoneCheckSame, textDoneCheckForm
		}
	}
	t := m.text
	if !res.Changed {
		done(t.Lookup(same, res.Stack))
		return nil
	}
	done(t.Lookup(saved, res.Stack), t.Lookup(textDetailHead, short(res.Commit)))
	return m.reloadNow()
}

// formSettingsLines is the line above the backup and the compose files form.
func (m *Model) formSettingsLines(f *settingsForm, width int) []string {
	intro := textBackupIntro
	if f.kind == formCompose {
		intro = textComposeIntro
	}
	lines := m.wrapped(detailMargin, kittui.StyleHint, m.text.Lookup(intro, f.stack), width)
	return append(lines, "")
}
