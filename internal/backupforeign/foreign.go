// Package backupforeign finds backups of restic and borg that were set up without qhost: systemd timers, cron and the
// configuration of borgmatic and resticprofile. Detection only reads, with the rights of the caller, and never opens a
// key, a password file or an environment file. Everything it reads is foreign data: it is never run, links are not
// followed, a file is read up to a limit, and what it returns is printable and cut.
package backupforeign

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/castrowithcee/qatlas-host/internal/nofollow"
)

const (
	maxFile     = 256 << 10
	maxFindings = 200
	maxText     = 160
)

// Triggers say what starts a backup.
const (
	TriggerTimer      = "systemd-timer"
	TriggerCron       = "cron"
	TriggerConfigFile = "config-file"
)

// Finding is one backup that exists and qhost does not run. ID is stable for the same tool, trigger, source and
// command (or repository for a configuration file), so a later step can take a finding as its starting point; it
// changes when that line is edited. Source is the unit name or the file path, Repository has no credentials, LastRun
// is empty when it cannot be read and Credentials names what the backup uses to log in, never a value.
type Finding struct {
	ID          string   `json:"id"`
	Tool        string   `json:"tool"`
	Trigger     string   `json:"trigger"`
	Source      string   `json:"source"`
	Repository  string   `json:"repository,omitempty"`
	Schedule    string   `json:"schedule,omitempty"`
	LastRun     string   `json:"last_run,omitempty"`
	Credentials []string `json:"credentials,omitempty"`
}

// Result is what Detect found. Unreadable are the folders and files the caller may not read, which a run with sudo
// reads; a place that does not exist is not listed.
type Result struct {
	Findings   []Finding `json:"findings"`
	Unreadable []string  `json:"unreadable,omitempty"`
}

// Detect looks for foreign backups below root, "/" on a host.
func Detect(root string) Result {
	d := &detector{root: root, unreadable: map[string]bool{}}
	d.systemd()
	d.cron()
	d.configs()
	slices.SortFunc(d.found, func(a, b Finding) int { return strings.Compare(a.Source+a.ID, b.Source+b.ID) })
	res := Result{Findings: d.found[:min(len(d.found), maxFindings)]}
	if res.Findings == nil {
		res.Findings = []Finding{}
	}
	for p := range d.unreadable {
		res.Unreadable = append(res.Unreadable, p)
	}
	slices.Sort(res.Unreadable)
	return res
}

type detector struct {
	root       string
	found      []Finding
	unreadable map[string]bool
}

var toolNames = map[string]bool{"restic": true, "borg": true, "borgmatic": true, "resticprofile": true}

// toolIn returns the backup tool a command line starts, "" for none.
func toolIn(fields []string) (string, int) {
	for i, f := range fields {
		if b := path.Base(strings.Trim(f, `"'`)); toolNames[b] {
			return b, i
		}
	}
	return "", 0
}

func splitCommand(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune(";|&()`", r) })
}

var (
	envAssign  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
	secretName = regexp.MustCompile(`(?i)PASS|SECRET|TOKEN|KEY`)
	urlSecret  = regexp.MustCompile(`(://[^/@:\s]*):[^/@\s]*@`)
)

// parseCommand reads the repository and the credential names a command line shows. env holds the variables set before
// it; a variable counts as a credential by its name, its value is never kept.
func parseCommand(tool string, fields []string, env map[string]string, cred map[string]bool) (repo string) {
	get := func(k string) string { return env[k] }
	for i, f := range fields {
		f = strings.Trim(f, `"'`)
		if envAssign.MatchString(f) {
			k, v, _ := strings.Cut(f, "=")
			env[k] = strings.Trim(v, `"'`)
			continue
		}
		next := ""
		if i+1 < len(fields) {
			next = strings.Trim(fields[i+1], `"'`)
		}
		switch {
		case f == "-r" || f == "--repo":
			repo = next
		case strings.HasPrefix(f, "--repo="):
			repo = strings.TrimPrefix(f, "--repo=")
		case strings.HasPrefix(f, "--password-") || strings.HasPrefix(f, "--key-file"):
			cred[strings.SplitN(f, "=", 2)[0]] = true
		case strings.Contains(f, "::") && strings.HasPrefix(tool, "borg") && repo == "":
			repo, _, _ = strings.Cut(f, "::")
		}
	}
	if repo == "" {
		repo = cmpOr(get("RESTIC_REPOSITORY"), get("BORG_REPO"))
	}
	for k := range env {
		if secretName.MatchString(k) {
			cred[k] = true
		}
	}
	return repo
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// cleanRepo removes the password of a URL and what follows a query mark, then makes the text printable.
func cleanRepo(s string) string {
	s = urlSecret.ReplaceAllString(s, "$1@")
	if i := strings.IndexByte(s, '?'); i >= 0 {
		s = s[:i]
	}
	return clean(s)
}

// clean replaces what a terminal would act on and cuts the text.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return '?'
	}, strings.ToValidUTF8(strings.TrimSpace(s), "?"))
	if r := []rune(s); len(r) > maxText {
		s = string(r[:maxText]) + "..."
	}
	return s
}

func (d *detector) add(f Finding, key string, cred map[string]bool) {
	sum := sha256.Sum256([]byte(f.Tool + "\x00" + f.Trigger + "\x00" + f.Source + "\x00" + key))
	f.ID = hex.EncodeToString(sum[:6])
	f.Source, f.Schedule, f.Repository = clean(f.Source), clean(f.Schedule), cleanRepo(f.Repository)
	for k := range cred {
		f.Credentials = append(f.Credentials, clean(k))
	}
	slices.Sort(f.Credentials)
	d.found = append(d.found, f)
}

// split turns a path below the root into its folder and its name.
func split(rel string) (string, string) {
	i := strings.LastIndexByte(rel, '/')
	if i < 0 {
		return "", rel
	}
	return rel[:i], rel[i+1:]
}

func (d *detector) note(err error) {
	var ne *nofollow.Error
	if errors.Is(err, fs.ErrPermission) && errors.As(err, &ne) {
		d.unreadable[ne.Path] = true
	}
}

// names lists a folder below the root; a missing or unreadable one lists nothing.
func (d *detector) names(rel string) []string {
	dir, err := nofollow.Open(d.root, rel)
	if err != nil {
		d.note(err)
		return nil
	}
	defer dir.Close()
	names, err := dir.Names()
	if err != nil {
		d.note(err)
	}
	slices.Sort(names)
	return names
}

// open opens a regular file below the root without following a link.
func (d *detector) open(rel string) (*os.File, bool) {
	folder, name := split(rel)
	dir, err := nofollow.Open(d.root, folder)
	if err != nil {
		d.note(err)
		return nil, false
	}
	defer dir.Close()
	f, err := dir.OpenFile(name, os.O_RDONLY, 0)
	if err != nil {
		d.note(err)
		return nil, false
	}
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, false
	}
	return f, true
}

// read returns the text of a file below the root, at most maxFile bytes of it, with continued lines joined.
func (d *detector) read(rel string) ([]string, bool) {
	f, ok := d.open(rel)
	if !ok {
		return nil, false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxFile))
	if err != nil {
		return nil, false
	}
	text := strings.ReplaceAll(strings.ToValidUTF8(string(data), "?"), "\\\n", " ")
	return strings.Split(text, "\n"), true
}

// modTime is when the file was last changed, "" when it cannot be read.
func (d *detector) modTime(rel string) string {
	f, ok := d.open(rel)
	if !ok {
		return ""
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return ""
	}
	return info.ModTime().UTC().Format(time.RFC3339)
}
