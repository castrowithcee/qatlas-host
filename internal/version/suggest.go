package version

import (
	"fmt"
	"regexp"
	"slices"
)

// Suggestion is a tag filter derived from a running version, and what it allows in words.
type Suggestion struct {
	Filter   string
	Sentence string
}

// SuggestFilter derives the filter that lets exactly the tags of the line of current pass: the prefix and the
// ending are fixed and the version varies. ok is false if current is not a stable complete version.
func SuggestFilter(current string) (Suggestion, bool) {
	p, ok := Split(current)
	if !ok || p.Prerelease {
		return Suggestion{}, false
	}
	filter, text := "^"+regexp.QuoteMeta(p.Prefix)+`[0-9]+\.[0-9]+\.[0-9]+`, "Allows MAJOR.MINOR.PATCH versions"
	if p.Prefix != "" {
		text += fmt.Sprintf(" after the prefix %q", p.Prefix)
	}
	if p.Variant != "" {
		filter += "-" + regexp.QuoteMeta(p.Variant)
		text += fmt.Sprintf(" with the variant %q", p.Variant)
	}
	if p.BuildMark != "" {
		filter += "-" + regexp.QuoteMeta(p.BuildMark) + "[0-9]+"
		text += fmt.Sprintf(" and a build number after %q", "-"+p.BuildMark)
	}
	return Suggestion{Filter: filter + "$", Sentence: text + "; nothing else."}, true
}

// Matching returns the tags that Select would consider for current if filter let them pass (stable tags of
// the same prefix, variant and build marker), newest first. A nil filter lets every tag pass. It is empty if
// current is not a stable complete version.
func Matching(current string, tags []string, filter *regexp.Regexp) []string {
	cur, kind := parseTag(current)
	if kind != kindOK {
		return nil
	}
	var found []parsedTag
	for _, tag := range tags {
		if p, kind := parseTag(tag); kind == kindOK && cur.sameVariant(p) && (filter == nil || filter.MatchString(tag)) {
			found = append(found, p)
		}
	}
	slices.SortFunc(found, func(a, b parsedTag) int {
		switch {
		case higher(cur, a, b):
			return -1
		case higher(cur, b, a):
			return 1
		}
		return 0
	})
	out := make([]string, len(found))
	for i, p := range found {
		out[i] = p.tag
	}
	return out
}
