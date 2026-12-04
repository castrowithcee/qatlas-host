package changelog

import (
	"strings"
)

// ExcerptNotice is the first line of every non-empty excerpt. The excerpt is untrusted text taken from
// release notes and is never executed or followed.
const ExcerptNotice = "excerpt only, read the full notes"

// maxExcerptLines bounds the lines of one excerpt, the notice not counted.
const maxExcerptLines = 20

var excerptKeywords = []string{"breaking", "migrat", "upgrade", "deprecat"}

func hasKeyword(s string) bool {
	s = strings.ToLower(s)
	for _, k := range excerptKeywords {
		if strings.Contains(s, k) {
			return true
		}
	}
	return false
}

// headingLevel returns the Markdown heading level of line, or 0 when it is no heading.
func headingLevel(line string) int {
	n := 0
	for n < len(line) && line[n] == '#' {
		n++
	}
	if n == 0 || n > 6 || n == len(line) || line[n] != ' ' {
		return 0
	}
	return n
}

// Excerpt returns the headings and lines of body that mention breaking changes, migration, upgrades or
// deprecations, with the section below such a heading, at most 20 lines. It is empty when nothing matches,
// otherwise it starts with ExcerptNotice. It is computed on read and never stored. The body is sanitized
// again so the result is safe for a terminal whatever its origin.
func Excerpt(body string) string {
	var lines []string
	section := 0 // level of the matching heading whose section is open, 0 when none
	for _, line := range strings.Split(Sanitize(body), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if lvl := headingLevel(line); lvl > 0 {
			if section > 0 && lvl <= section {
				section = 0
			}
			if section == 0 && hasKeyword(line) {
				section = lvl
			}
			if section == 0 {
				continue
			}
		} else if section == 0 && !hasKeyword(line) {
			continue
		}
		if len(lines) == maxExcerptLines {
			break
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return ""
	}
	return ExcerptNotice + "\n" + strings.Join(lines, "\n")
}
