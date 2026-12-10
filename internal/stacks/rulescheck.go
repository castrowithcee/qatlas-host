package stacks

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/changelog"
)

// validateUpdateMaps checks the update members that name image variables or a stack and sets them in out.
func validateUpdateMaps(u *UpdateSettings, out *Update) error {
	keys := make([]string, 0, len(u.Tags))
	for k := range u.Tags {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !envKey.MatchString(k) {
			return fmt.Errorf("update.tags.%s: not a variable name", k)
		}
		re, err := regexp.Compile(u.Tags[k])
		if err != nil {
			return fmt.Errorf("update.tags.%s: invalid regular expression: %v", k, err)
		}
		if out.Tags == nil {
			out.Tags = map[string]*regexp.Regexp{}
		}
		out.Tags[k] = re
	}
	keys = keys[:0]
	for k := range u.Changelog {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !envKey.MatchString(k) {
			return fmt.Errorf("update.changelog.%s: not a variable name", k)
		}
		src := changelog.ParseSource(u.Changelog[k])
		if !src.GitHub {
			return fmt.Errorf("update.changelog.%s: must be a GitHub repository as owner/name or a github.com address", k)
		}
		if out.Changelog == nil {
			out.Changelog = map[string]string{}
		}
		out.Changelog[k] = src.Repo.String()
	}
	if err := validateVariableEntries(u, out); err != nil {
		return err
	}
	if p := u.PromoteSource; p != "" {
		if !stackName.MatchString(p) {
			return fmt.Errorf("update.promote_source: %q is not a stack name", p)
		}
		out.PromoteSource = p
	}
	return nil
}

// validateVariableEntries checks the entries of update.line and update.groups.
func validateVariableEntries(u *UpdateSettings, out *Update) error {
	if err := validateLines(u.Line, out); err != nil {
		return err
	}
	return validateGroups(u.Groups, out)
}

// validateLines checks update.line and keeps every entry in out; an explicit major is the default in effect
// but stays visible, as it silences the calendar-version hint of qhost stack check.
func validateLines(line map[string]string, out *Update) error {
	for _, k := range slices.Sorted(maps.Keys(line)) {
		if !envKey.MatchString(k) {
			return fmt.Errorf("update.line.%s: not a variable name", k)
		}
		if err := oneOf("update.line."+k, line[k], LineMajor, LineMinor); err != nil {
			return err
		}
		if out.Line == nil {
			out.Line = map[string]string{}
		}
		out.Line[k] = line[k]
	}
	return nil
}

// validateGroups checks update.groups and keeps every group in out: a group needs at least two distinct
// variables, and a variable belongs to one group only. Whether the stack has the variables is checked against
// the stack, see GroupProblems.
func validateGroups(groups map[string][]string, out *Update) error {
	owner := map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(groups)) {
		path := "update.groups." + name
		if !stackName.MatchString(name) {
			return fmt.Errorf("%s: not a group name (lower-case letters, digits, '_' and '-')", path)
		}
		vars := groups[name]
		if len(vars) < 2 {
			return fmt.Errorf("%s: a group needs at least two variables", path)
		}
		for _, v := range vars {
			if !envKey.MatchString(v) {
				return fmt.Errorf("%s: %q is not a variable name", path, v)
			}
			if other, ok := owner[v]; ok {
				if other == name {
					return fmt.Errorf("%s: %s is listed twice", path, v)
				}
				return fmt.Errorf("%s: %s is already in the group %s", path, v, other)
			}
			owner[v] = name
		}
		if out.Groups == nil {
			out.Groups = map[string][]string{}
		}
		out.Groups[name] = slices.Clone(vars)
	}
	return nil
}

// GroupOf returns the name of the group the variable belongs to and the group's variables, or "" and nil.
func (u Update) GroupOf(variable string) (name string, vars []string) {
	for _, n := range slices.Sorted(maps.Keys(u.Groups)) {
		if slices.Contains(u.Groups[n], variable) {
			return n, u.Groups[n]
		}
	}
	return "", nil
}

// GroupProblems names the groups whose variables do not carry one current version, which a group needs. A
// variable the images do not have is left out here; unusedRules reports it. Without settings it is nil.
func GroupProblems(rules *Rules, images []ImageVar) []string {
	if rules == nil {
		return nil
	}
	var out []string
	for _, name := range slices.Sorted(maps.Keys(rules.Update.Groups)) {
		values := map[string][]string{}
		for _, img := range images {
			if slices.Contains(rules.Update.Groups[name], img.Var) && img.Value != "" {
				values[img.Value] = append(values[img.Value], img.Var)
			}
		}
		if len(values) < 2 {
			continue
		}
		var parts []string
		for _, v := range slices.Sorted(maps.Keys(values)) {
			slices.Sort(values[v])
			parts = append(parts, strings.Join(slices.Compact(values[v]), ", ")+" at "+v)
		}
		out = append(out, fmt.Sprintf("update.groups.%s: the variables do not carry one version (%s); a group needs the same current version", name, strings.Join(parts, "; ")))
	}
	return out
}

// LineWarnings names the variables on the line minor of rules that update.major: direct does not apply to,
// because they always move line by line.
func LineWarnings(rules *Rules) []string {
	if rules == nil || rules.Update.Major != MajorDirect {
		return nil
	}
	var out []string
	for _, k := range slices.Sorted(maps.Keys(rules.Update.Line)) {
		if rules.Update.Line[k] != LineMinor {
			continue
		}
		out = append(out, fmt.Sprintf("update.line.%s: minor always moves line by line, so update.major: direct does not apply to this variable", k))
	}
	return out
}

func validateBackup(paths, volumes, command []string) (*Backup, error) {
	if len(paths) == 0 && len(volumes) == 0 && len(command) == 0 {
		return nil, errors.New("backup: needs at least one of paths, volumes, command")
	}
	for i, p := range paths {
		if err := checkRelative(p); err != nil {
			return nil, fmt.Errorf("backup.paths[%d]: %w", i, err)
		}
	}
	for i, v := range volumes {
		if !volumeName.MatchString(v) {
			return nil, fmt.Errorf("backup.volumes[%d]: %q is not a volume name", i, v)
		}
	}
	if len(command) > 0 && command[0] == "" {
		return nil, errors.New("backup.command[0]: the program must not be empty")
	}
	return &Backup{Paths: paths, Volumes: volumes, Command: command}, nil
}

// validateBackupRules sets the backup members of r from the backup section b, which may be nil.
func validateBackupRules(b *BackupSettings, r *Rules) (err error) {
	if b == nil {
		return nil
	}
	r.BackupOff = b.Enabled != nil && !*b.Enabled
	if r.Backup, err = validateBackupSection(b); err != nil {
		return err
	}
	r.Database, err = validateDatabase(b)
	return err
}

// validateDatabase returns backup.database as Rules.Database holds it: "" for none or a field left out.
func validateDatabase(b *BackupSettings) (string, error) {
	if b.Database == nil {
		return "", nil
	}
	if err := oneOf("backup.database", *b.Database, DatabaseNone, DatabaseCommand, DatabaseStop); err != nil {
		return "", err
	}
	if *b.Database == DatabaseCommand && len(b.Command) == 0 {
		return "", errors.New("backup.database: command needs backup.command")
	}
	if *b.Database == DatabaseNone {
		return "", nil
	}
	return *b.Database, nil
}

// validateBackupSection returns the configured backup of the section with its retention; nil when the section
// only sets enabled, which keeps the default (or, with false, switches the stack off).
func validateBackupSection(b *BackupSettings) (*Backup, error) {
	if (b.Enabled != nil || b.Database != nil) && b.Retention == nil && len(b.Paths)+len(b.Volumes)+len(b.Command) == 0 {
		return nil, nil
	}
	out, err := validateBackup(b.Paths, b.Volumes, b.Command)
	if err != nil {
		return nil, err
	}
	if rt := b.Retention; rt != nil {
		if rt.Keep != nil {
			if *rt.Keep < 1 {
				return nil, errors.New("backup.retention.keep: must be at least 1")
			}
			out.Keep = *rt.Keep
		}
		if rt.MaxAgeDays != nil {
			if *rt.MaxAgeDays < 1 {
				return nil, errors.New("backup.retention.max_age_days: must be at least 1")
			}
			out.MaxAgeDays = *rt.MaxAgeDays
		}
	}
	if out.Keep == 0 && out.MaxAgeDays == 0 {
		out.Keep = defaultKeep
	}
	return out, nil
}

// maxProbeText bounds contains and excludes; the probe judges only the first 64 KiB of a response.
const maxProbeText = 1024

func validateProbeText(field string, v *string) (string, error) {
	if v == nil {
		return "", nil
	}
	if *v == "" || len(*v) > maxProbeText {
		return "", fmt.Errorf("check.http.%s: must be a text of 1 to %d bytes", field, maxProbeText)
	}
	return *v, nil
}

func validateHTTP(h HTTPSettings) (*HTTPCheck, error) {
	status := h.Status
	hc := &HTTPCheck{Status: 200}
	if err := validateTarget(h, hc); err != nil {
		return nil, err
	}
	if status != nil {
		if *status < 100 || *status > 599 {
			return nil, fmt.Errorf("check.http.status: must be between 100 and 599 (got %d)", *status)
		}
		hc.Status = *status
	}
	if err := validateWaits(h, hc); err != nil {
		return nil, err
	}
	var err2 error
	if hc.Contains, err2 = validateProbeText("contains", h.Contains); err2 != nil {
		return nil, err2
	}
	if hc.Excludes, err2 = validateProbeText("excludes", h.Excludes); err2 != nil {
		return nil, err2
	}
	return hc, nil
}

// ownSettings returns the settings of the stack called name; a stack named as its own promote source is
// refused here, where the name is known.
func ownSettings(settingsOf func(string) (*Rules, error), name string) (*Rules, error) {
	rules, err := settingsOf(name)
	if err == nil && rules != nil && rules.Update.PromoteSource == name {
		return rules, errors.New("stack settings: update.promote_source: a stack cannot be its own source")
	}
	return rules, err
}

// UnusedRule is a settings entry that names a variable no image of the stack uses as its tag.
type UnusedRule struct{ Field, Variable string }

func (u UnusedRule) String() string {
	return fmt.Sprintf("%s.%s: no service image uses this variable as its tag, so the entry has no effect", u.Field, u.Variable)
}

// UnusedRuleFix is the way out of a variable that was renamed.
const UnusedRuleFix = "To rename a version variable: add the settings for the new variable, commit the changed compose files and .env, then remove the settings of the old variable."

// unusedRules returns the entries of rules that name a variable none of images has, sorted by field and variable.
func unusedRules(rules *Rules, images []ImageVar) []UnusedRule {
	known := map[string]bool{}
	for _, img := range images {
		known[img.Var] = true
	}
	var out []UnusedRule
	for _, f := range []struct {
		name string
		vars []string
	}{
		{"update.tags", slices.Collect(maps.Keys(rules.Update.Tags))},
		{"update.changelog", slices.Collect(maps.Keys(rules.Update.Changelog))},
		{"update.line", slices.Collect(maps.Keys(rules.Update.Line))},
		{"update.groups", groupVariables(rules.Update.Groups)},
	} {
		slices.Sort(f.vars)
		for _, v := range slices.Compact(f.vars) {
			if !known[v] {
				out = append(out, UnusedRule{f.name, v})
			}
		}
	}
	return out
}

func groupVariables(groups map[string][]string) []string {
	var out []string
	for _, vars := range groups {
		out = append(out, vars...)
	}
	return out
}
