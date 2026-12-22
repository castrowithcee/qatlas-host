package hostchange

import (
	"context"
	"path/filepath"
	"regexp"
	"strings"
)

// hiddenValue stands for a value in a shown difference that may be secret.
const hiddenValue = "[hidden]"

var (
	secretWord = regexp.MustCompile(`(?i)pass|pwd|secret|token|key|cred|auth|login|cookie|private|salt`)
	// userInfo is the login in a URL.
	userInfo = regexp.MustCompile(`(://)[^/@\s"']+@`)
	// longToken is a run of characters as keys, hashes and tokens have it; a digest of an image is none.
	longToken = regexp.MustCompile(`(sha256:)?[A-Za-z0-9+_=$/-]{20,}`)
	hasDigit  = regexp.MustCompile(`[0-9]`)
)

// knownSecrets are the values that must not show in a difference: those of secrets.env of the stack and those that this
// process was given.
func (f *recipeFiles) knownSecrets(ctx context.Context) []string {
	var out []string
	add := func(v string) {
		if v = strings.Trim(strings.TrimSpace(v), `"'`); len(v) >= 4 {
			out = append(out, v)
		}
	}
	for _, v := range givenSecrets(ctx, f.rec) {
		add(v)
	}
	if _, ok := f.rec.Stack(); ok {
		for _, line := range strings.Split(string(f.stackFile(secretsFile)), "\n") {
			if k, v, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(strings.TrimSpace(k), "#") {
				add(v)
			}
		}
	}
	return out
}

// lineMasker hides what may be secret in the lines of a file that qhost did not write.
type lineMasker struct {
	// ours are the lines of qhost, which hold no secret.
	ours map[string]bool
	// envKeys are the variables that qhost writes to an .env; nil for any other file.
	envKeys map[string]bool
	secrets []string
	// below hides every line that is indented deeper than the line of a secret name, variables the values of every line
	// indented deeper than "environment:"; -1 for none. pem hides everything up to the end of a key.
	below, variables int
	pem              bool
}

// maskLines returns the lines of now with the values hidden that may be secret. A line that ours has too is shown.
func maskLines(path string, now, ours []byte, secrets []string) []string {
	m := &lineMasker{ours: map[string]bool{}, secrets: secrets, below: -1, variables: -1}
	if strings.HasSuffix(filepath.Base(path), stackEnv) {
		m.envKeys = map[string]bool{}
	}
	for _, l := range strings.Split(string(ours), "\n") {
		m.ours[l] = true
		if k, _, ok := strings.Cut(l, "="); ok && m.envKeys != nil {
			m.envKeys[strings.TrimSpace(k)] = true
		}
	}
	lines := strings.Split(string(now), "\n")
	for i, l := range lines {
		lines[i] = m.line(l)
	}
	return lines
}

func (m *lineMasker) line(l string) string {
	text := strings.TrimLeft(l, " \t")
	if text == "" {
		return l
	}
	depth := len(l) - len(text)
	inKey := m.pem || strings.Contains(l, "-----BEGIN ")
	m.pem = inKey && !strings.Contains(l, "-----END ")
	if depth <= m.below {
		m.below = -1
	}
	if depth <= m.variables {
		m.variables = -1
	}
	hidden := inKey || m.below >= 0
	variable := m.variables >= 0
	if strings.HasPrefix(text, "environment:") {
		m.variables = depth
	}
	if m.ours[l] {
		return l
	}
	if hidden {
		return l[:depth] + hiddenValue
	}
	return l[:depth] + m.text(text, depth, variable)
}

// text hides what may be secret in a line without its indent.
func (m *lineMasker) text(text string, depth int, variable bool) string {
	for _, s := range m.secrets {
		text = strings.ReplaceAll(text, s, hiddenValue)
	}
	k, _, assigned := strings.Cut(text, "=")
	if variable || (m.envKeys != nil && (!assigned || !m.envKeys[strings.TrimSpace(k)])) {
		return hideValue(text)
	}
	if secretWord.MatchString(text) {
		// The value may also follow on deeper lines, as a block or a list has it.
		m.below = depth
		return hideValue(text)
	}
	text = userInfo.ReplaceAllString(text, "${1}"+hiddenValue+"@")
	return longToken.ReplaceAllStringFunc(text, func(t string) string {
		if strings.HasPrefix(t, "sha256:") || !hasDigit.MatchString(t) || strings.HasPrefix(t, "/") {
			return t
		}
		return hiddenValue
	})
}

// hideValue keeps the name in front of the first ":" or "=", or the first word of several with a secret name, and hides
// the rest.
func hideValue(text string) string {
	from := strings.IndexAny(text, ":=") + 1
	if from == 0 {
		if from = strings.IndexAny(text, " \t") + 1; from == 0 || !secretWord.MatchString(text[:from]) {
			return hiddenValue
		}
	}
	if strings.TrimSpace(text[from:]) == "" {
		return text
	}
	return text[:from] + hiddenValue
}
