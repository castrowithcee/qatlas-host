package backupforeign

import (
	"regexp"
	"slices"
	"strings"
)

var (
	borgmaticFiles = []string{"etc/borgmatic/config.yaml", "etc/borgmatic/config.yml", "root/.config/borgmatic/config.yaml"}
	borgmaticDirs  = []string{"etc/borgmatic.d", "root/.config/borgmatic.d"}
	profileFiles   = []string{"etc/resticprofile/profiles.toml", "etc/resticprofile/profiles.yaml", "etc/resticprofile/profiles.yml",
		"etc/resticprofile/profiles.conf", "etc/resticprofile/profiles.json", "root/.config/resticprofile/profiles.toml",
		"root/.config/resticprofile/profiles.yaml", "root/.config/resticprofile/profiles.conf"}

	yamlRepo     = regexp.MustCompile(`^(\s*)(?:-\s*)?(?:path|repository)\s*:\s*(\S.*)$`)
	yamlKey      = regexp.MustCompile(`^-\s*[A-Za-z_]+\s*:(\s|$)`)
	yamlRepoList = regexp.MustCompile(`^(\s*)repositories\s*:\s*$`)
	profileRepo  = regexp.MustCompile(`^\s*"?repository"?\s*[:=]\s*(.+?),?\s*$`)
	profileSched = regexp.MustCompile(`^\s*"?schedule"?\s*[:=]\s*(.+?),?\s*$`)
	profileCred  = regexp.MustCompile(`^\s*"?(password-file|password-command|key-hint)"?\s*[:=]`)
	borgCred     = regexp.MustCompile(`^\s*(encryption_passphrase|encryption_passcommand)\s*:`)
)

// configs reads the files of borgmatic and resticprofile. A tool whose timer or cron entry was found gives its
// repository to that finding when the command line names none; without one the file is a finding of its own, since
// borgmatic and resticprofile need something to start them.
func (d *detector) configs() {
	files := slices.Clone(borgmaticFiles)
	for _, dir := range borgmaticDirs {
		for _, n := range d.names(dir) {
			if strings.HasSuffix(n, ".yaml") || strings.HasSuffix(n, ".yml") {
				files = append(files, dir+"/"+n)
			}
		}
	}
	var fresh []Finding
	for _, rel := range files {
		fresh = append(fresh, d.configFile("borgmatic", rel, parseBorgmatic)...)
	}
	for _, rel := range profileFiles {
		fresh = append(fresh, d.configFile("resticprofile", rel, parseProfile)...)
	}
	for _, c := range fresh {
		linked := false
		for i, f := range d.found {
			if f.Tool == c.Tool && f.Trigger != TriggerConfigFile {
				linked = true
				if f.Repository == "" {
					d.found[i].Repository = c.Repository
				}
			}
		}
		if !linked {
			d.found = append(d.found, c)
		}
	}
}

type fileInfo struct {
	repos    []string
	schedule string
	cred     map[string]bool
}

func (d *detector) configFile(tool, rel string, parse func([]string) fileInfo) []Finding {
	lines, ok := d.read(rel)
	if !ok {
		return nil
	}
	info := parse(lines)
	if len(info.repos) == 0 {
		info.repos = []string{""}
	}
	keep := d.found
	d.found = nil
	for _, r := range info.repos {
		d.add(Finding{Tool: tool, Trigger: TriggerConfigFile, Source: "/" + rel, Repository: r, Schedule: info.schedule}, r, info.cred)
	}
	out := d.found
	d.found = keep
	return out
}

func unquote(s string) string {
	s, _, _ = strings.Cut(s, " #")
	return strings.Trim(strings.TrimSpace(s), `"'`)
}

func parseBorgmatic(lines []string) fileInfo {
	info := fileInfo{cred: map[string]bool{}}
	listIndent := -1
	for _, l := range lines {
		if t := strings.TrimSpace(l); t == "" || t[0] == '#' {
			continue
		}
		if borgCred.MatchString(l) {
			info.cred[strings.TrimSpace(strings.SplitN(l, ":", 2)[0])] = true
		}
		if m := yamlRepoList.FindStringSubmatch(l); m != nil {
			listIndent = len(m[1])
			continue
		}
		indent := len(l) - len(strings.TrimLeft(l, " "))
		if listIndent >= 0 && indent <= listIndent && !strings.HasPrefix(strings.TrimSpace(l), "-") {
			listIndent = -1
		}
		if m := yamlRepo.FindStringSubmatch(l); m != nil && (listIndent >= 0 || strings.Contains(l, "repository:")) {
			info.repos = append(info.repos, unquote(m[2]))
		} else if t := strings.TrimSpace(l); listIndent >= 0 && strings.HasPrefix(t, "- ") && !yamlKey.MatchString(t) {
			info.repos = append(info.repos, unquote(t[2:]))
		}
	}
	return info
}

func parseProfile(lines []string) fileInfo {
	info := fileInfo{cred: map[string]bool{}}
	for _, l := range lines {
		if t := strings.TrimSpace(l); t == "" || t[0] == '#' {
			continue
		}
		if m := profileRepo.FindStringSubmatch(l); m != nil {
			info.repos = append(info.repos, unquote(m[1]))
		} else if m := profileSched.FindStringSubmatch(l); m != nil && info.schedule == "" {
			info.schedule = unquote(m[1])
		} else if m := profileCred.FindStringSubmatch(l); m != nil {
			info.cred[m[1]] = true
		}
	}
	return info
}
