package stacks

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"sort"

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
	if err := validateLines(u.Line, out); err != nil {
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

// validateBackupSection returns the configured backup of the section with its retention; nil when the section
// only sets enabled, which keeps the default (or, with false, switches the stack off).
func validateBackupSection(b *BackupSettings) (*Backup, error) {
	if b.Enabled != nil && b.Retention == nil && len(b.Paths)+len(b.Volumes)+len(b.Command) == 0 {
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
	} {
		slices.Sort(f.vars)
		for _, v := range f.vars {
			if !known[v] {
				out = append(out, UnusedRule{f.name, v})
			}
		}
	}
	return out
}
