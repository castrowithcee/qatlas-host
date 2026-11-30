package tui

import (
	"slices"
	"strconv"
	"strings"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// backupCurrent is the section the backup form starts from: the stored one, else the effective default the
// service reports (isDefault), else nothing, as for a service that does not report it.
func backupCurrent(res control.StackSettingsResult) (cur control.StackBackupSettings, isDefault bool) {
	if res.Settings != nil && res.Settings.Backup != nil {
		return *res.Settings.Backup, false
	}
	if o := res.Backup; o != nil && o.Source == control.BackupSourceDefault {
		cur = control.StackBackupSettings{Paths: o.Paths, Volumes: o.Volumes}
		if o.Keep > 0 {
			cur.Retention = &control.StackRetentionSettings{Keep: o.Keep}
		}
		return cur, true
	}
	return cur, false
}

// backupSetUp says whether the stack has a backup of its own or by default; a service that does not report the
// effective backup leaves it to the stored section.
func backupSetUp(res control.StackSettingsResult) bool {
	if o := res.Backup; o != nil {
		return o.Source == control.BackupSourceConfigured || o.Source == control.BackupSourceDefault
	}
	return res.Settings != nil && res.Settings.Backup != nil
}

// backupRetention are the texts of the keep and age fields; with neither set the keep field shows the default.
func backupRetention(cur control.StackBackupSettings) (keep, maxAge string) {
	if rt := cur.Retention; rt != nil {
		if rt.Keep > 0 {
			keep = strconv.Itoa(rt.Keep)
		}
		if rt.MaxAgeDays > 0 {
			maxAge = strconv.Itoa(rt.MaxAgeDays)
		}
	}
	if keep == "" && maxAge == "" {
		keep = strconv.Itoa(defaultKeep)
	}
	return keep, maxAge
}

// backupVolumesField lists the saved and the other volumes of the stack, or says the stack has none.
func (m *Model) backupVolumesField(cur control.StackBackupSettings, known []string) kittui.FormField {
	volumes := kittui.FormField{ID: "volumes", Label: textFieldBackupVolumes, Hint: textHintBackupVolumes}
	cs := volumeChoices(cur.Volumes, known)
	if len(cs) == 0 {
		volumes.Kind, volumes.Value.Text = kittui.FieldReadOnly, m.text.Lookup(textVolumesNone)
		return volumes
	}
	volumes.Kind, volumes.Choices = kittui.FieldMultiple, cs
	for _, v := range cur.Volumes {
		volumes.Value.Selected = append(volumes.Value.Selected, kittui.ChoiceID(v))
	}
	if slices.ContainsFunc(cur.Volumes, func(v string) bool { return !slices.Contains(known, v) }) {
		volumes.Hint = textHintBackupVolumesMissing
	}
	return volumes
}

// backupSwitchField is the switch of the backups of the stack.
func backupSwitchField(on bool) kittui.FormField {
	return kittui.FormField{ID: "enabled", Kind: kittui.FieldChoice, Label: textFieldBackupEnabled, Hint: textHintBackupEnabled,
		Choices: []kittui.Choice{choice(choiceOn, textCheckOn), choice(choiceOff, textCheckOff)},
		Value:   kittui.FormValue{Choice: kittui.ChoiceID(onOff(on))}}
}

// empty says the form names nothing to save.
func (r backupValues) empty() bool {
	return len(r.paths) == 0 && len(r.volumes) == 0 && len(r.command) == 0
}

// backupListProblems are the refusals of the three lists; a backup switched off may name nothing.
func (m *Model) backupListProblems(r backupValues) []kittui.FormProblem {
	var ps []kittui.FormProblem
	if !r.off && r.empty() {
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
	return ps
}

// originText says what a backup of the origin saves and keeps.
func (m *Model) backupOriginText(o *control.BackupOrigin) string {
	t := m.text
	parts := []string{t.Lookup(textDetailBackupPaths, listText(t, o.Paths, ", ")), t.Lookup(textDetailBackupVolumes, listText(t, o.Volumes, ", "))}
	if o.Keep > 0 {
		parts = append(parts, t.Lookup(textDetailKeep, o.Keep))
	}
	return strings.Join(parts, "; ")
}

// listText joins values with sep, or says there are none.
func listText(t kittui.Translator, values []string, sep string) string {
	if len(values) == 0 {
		return t.Lookup(textModeNone)
	}
	return strings.Join(values, sep)
}
