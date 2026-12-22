package hostchange

import (
	"errors"
	"path"
	"slices"
	"strings"
)

// The settings of an SSH server as sshd reads its files: an Include stands for the files it names, the first value of a
// setting wins, and what follows a Match holds for some logins only.

const (
	// maxSSHSettings bounds the settings of an old server, which are foreign.
	maxSSHSettings = 300
	maxSSHIncludes = 8
)

var errTooManySSHSettings = errors.New("the SSH configuration of the old server is longer than this step reads")

// sshSetting is one line of the configuration that holds for every login.
type sshSetting struct{ name, value string }

// sshSettings is the configuration of one server. matches are its Match lines and outside the Include lines whose files
// are not at hand.
type sshSettings struct {
	global           []sshSetting
	matches, outside []string
	lines            int
}

// sshFiles gives the files of a server that an absolute Include pattern names, in the order of sshd. ok is false for a
// pattern that leads outside of what is known.
type sshFiles func(pattern string) (contents []string, ok bool)

func readSSHSettings(main string, files sshFiles) (sshSettings, error) {
	var s sshSettings
	err := s.read(main, files, false, 0)
	return s, err
}

// read adds one file. A Match ends with its file, and one around the Include makes the whole file conditional.
func (s *sshSettings) read(content string, files sshFiles, matched bool, depth int) error {
	if depth > maxSSHIncludes {
		return errTooManySSHSettings
	}
	for _, line := range strings.Split(content, "\n") {
		name, value := cutSSHSetting(line)
		if name == "" {
			continue
		}
		if s.lines++; s.lines > maxSSHSettings {
			return errTooManySSHSettings
		}
		switch strings.ToLower(name) {
		case "match":
			matched = true
			s.matches = append(s.matches, value)
		case "include":
			for _, pattern := range strings.Fields(value) {
				if err := s.include(strings.Trim(pattern, `"`), files, matched, depth); err != nil {
					return err
				}
			}
		default:
			if !matched {
				s.global = append(s.global, sshSetting{name, value})
			}
		}
	}
	return nil
}

func (s *sshSettings) include(pattern string, files sshFiles, matched bool, depth int) error {
	if !path.IsAbs(pattern) {
		pattern = path.Join("/etc/ssh", pattern)
	}
	contents, ok := files(pattern)
	if !ok {
		s.outside = append(s.outside, pattern)
	}
	for _, c := range contents {
		if err := s.read(c, files, matched, depth+1); err != nil {
			return err
		}
	}
	return nil
}

// cutSSHSetting splits a line into the name and the value of a setting; both are empty for a comment.
func cutSSHSetting(line string) (name, value string) {
	line = strings.TrimSpace(line)
	if line == "" || line[0] == '#' {
		return "", ""
	}
	end := strings.IndexAny(line, " \t=")
	if end < 0 {
		return line, ""
	}
	name, value = line[:end], strings.TrimSpace(line[end:])
	value = strings.TrimSpace(strings.TrimPrefix(value, "="))
	for _, comment := range []string{" #", "\t#"} {
		value, _, _ = strings.Cut(value, comment)
	}
	value = strings.TrimSpace(value)
	if n := len(value); n > 1 && value[0] == '"' && value[n-1] == '"' && strings.Count(value, `"`) == 2 {
		value = value[1 : n-1]
	}
	return name, value
}

// manySSHValues are settings whose lines add up instead of the first one winning.
var manySSHValues = []string{"acceptenv", "allowusers", "allowgroups", "denyusers", "denygroups", "hostkey", "hostcertificate",
	"listenaddress", "port", "setenv", "subsystem"}

// winning is the value that holds for each setting, once each in the order of the files.
func (s sshSettings) winning() []sshSetting {
	var out []sshSetting
	for _, set := range s.global {
		i := slices.IndexFunc(out, func(o sshSetting) bool { return strings.EqualFold(o.name, set.name) })
		switch {
		case i < 0:
			out = append(out, set)
		case slices.Contains(manySSHValues, strings.ToLower(set.name)):
			out[i].value += " " + set.value
		}
	}
	return out
}

// sets returns the value a file gives the setting for every login.
func (s sshSettings) sets(name string) (string, bool) {
	i := slices.IndexFunc(s.global, func(o sshSetting) bool { return strings.EqualFold(o.name, name) })
	if i < 0 {
		return "", false
	}
	return s.global[i].value, true
}

// sshEffective is what 'sshd -T' prints: the values in force by the name of the setting in lower case.
type sshEffective map[string][]string

func parseSSHEffective(out []byte) sshEffective {
	e := sshEffective{}
	for _, line := range strings.Split(string(out), "\n") {
		if name, value, _ := strings.Cut(strings.TrimSpace(line), " "); name != "" {
			e[name] = append(e[name], strings.TrimSpace(value))
		}
	}
	return e
}

// differs names the settings whose values are not the same in both, sorted.
func (e sshEffective) differs(other sshEffective) []string {
	var out []string
	for name, values := range e {
		if !slices.Equal(values, other[name]) {
			out = append(out, name)
		}
	}
	for name := range other {
		if _, ok := e[name]; !ok {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// holds says that each word of the value is in force for the setting.
func (e sshEffective) holds(name, value string) bool {
	have := strings.Fields(strings.ToLower(strings.Join(e[strings.ToLower(name)], " ")))
	words := strings.Fields(strings.ToLower(value))
	return len(words) > 0 && !slices.ContainsFunc(words, func(w string) bool { return !slices.Contains(have, w) })
}
