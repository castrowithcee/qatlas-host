package version

import (
	"regexp"
	"strconv"
	"strings"
)

// buildMarks are the markers of a build ending: a trailing "-<mark><number>" such as "-ls45" is a build of the
// version, not a variant. This is the only list of build markers.
var buildMarks = []string{"ls", "r"}

// maxTagLen is the longest tag the registry format allows; longer text is not parsed.
const maxTagLen = 128

type parsedTag struct {
	tag                 string
	prefix              string
	major, minor, patch uint64
	// digits are the lengths of the three number strings, which tell the zero padding.
	digits  [3]int
	variant string
	// buildMark and build are the build ending, for example "ls" and 45; buildMark is empty without a build.
	buildMark string
	build     uint64
}

type parseKind int

const (
	kindInvalid parseKind = iota
	kindPrerelease
	kindOK
)

var (
	// verRe reads the version and its suffix at the start of a string; the prefix is cut off before.
	verRe   = regexp.MustCompile(`^([0-9]+)\.([0-9]+)\.([0-9]+)(?:-([0-9A-Za-z][0-9A-Za-z.-]*))?$`)
	buildRe = regexp.MustCompile(`^(?:(.*)-)?(` + marksPattern() + `)([0-9]+)$`)
	preRe   = regexp.MustCompile(`(?i)^(alpha|beta|rc|pre|preview|dev|snapshot|nightly|canary|next|test|milestone)[0-9]*$`)
	numRe   = regexp.MustCompile(`^[0-9]+$`)
)

func marksPattern() string {
	quoted := make([]string, len(buildMarks))
	for i, m := range buildMarks {
		quoted[i] = regexp.QuoteMeta(m)
	}
	return strings.Join(quoted, "|")
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isTagChar(c byte) bool {
	return isDigit(c) || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c == '.' || c == '-'
}

// splitPrefix finds the version in tag: the first position that starts a number, follows a character that is
// neither digit nor dot (so "1.2.3.4" does not read as prefix "1." and "2.3.4"), and matches verRe.
func splitPrefix(tag string) (prefix string, m []string) {
	if len(tag) > maxTagLen || tag == "" || tag[0] == '.' || tag[0] == '-' {
		return "", nil
	}
	for i := 0; i < len(tag); i++ {
		if !isTagChar(tag[i]) {
			return "", nil
		}
	}
	for i := 0; i < len(tag); i++ {
		if !isDigit(tag[i]) || (i > 0 && (tag[i-1] == '.' || isDigit(tag[i-1]))) {
			continue
		}
		if m = verRe.FindStringSubmatch(tag[i:]); m != nil {
			return tag[:i], m
		}
	}
	return "", nil
}

func parseTag(tag string) (parsedTag, parseKind) {
	prefix, m := splitPrefix(tag)
	if m == nil {
		return parsedTag{}, kindInvalid
	}
	p := parsedTag{tag: tag, prefix: prefix, variant: m[4]}
	var err error
	for i, dst := range []*uint64{&p.major, &p.minor, &p.patch} {
		if *dst, err = strconv.ParseUint(m[1+i], 10, 63); err != nil {
			return parsedTag{}, kindInvalid
		}
		p.digits[i] = len(m[1+i])
	}
	if b := buildRe.FindStringSubmatch(p.variant); b != nil {
		// A number too large for a build stays part of the variant.
		if n, err := strconv.ParseUint(b[3], 10, 63); err == nil {
			p.variant, p.buildMark, p.build = b[1], b[2], n
		}
	}
	if p.variant != "" {
		first, _, _ := strings.Cut(p.variant, ".")
		first, _, _ = strings.Cut(first, "-")
		if numRe.MatchString(first) || preRe.MatchString(first) {
			return p, kindPrerelease
		}
	}
	return p, kindOK
}

// sameVariant reports whether b has the prefix, variant and build marker of a: the tags that are compared.
func (a parsedTag) sameVariant(b parsedTag) bool {
	return a.prefix == b.prefix && a.variant == b.variant && a.buildMark == b.buildMark
}

// Parts is a tag split into its fixed and its ordered parts. A filter for the tags of one line fixes Prefix and
// the ending ("-" + Variant, then "-" + BuildMark + a number if BuildMark is set) and lets the version vary.
type Parts struct {
	// Prefix is the text before the version, "" if none.
	Prefix string
	Core
	// Variant is the text after the version without the build, for example "alpine"; "" if none.
	Variant string
	// BuildMark is the marker of the build ending, for example "ls"; "" if the tag has no build.
	BuildMark string
	// Build is the build number; it is 0 without a build.
	Build uint64
}

// Split reads a stable or pre-release tag with any prefix, a complete MAJOR.MINOR.PATCH version and an optional
// variant and build. ok is false for everything else.
func Split(tag string) (Parts, bool) {
	p, kind := parseTag(tag)
	if kind == kindInvalid {
		return Parts{}, false
	}
	return Parts{p.prefix, Core{p.major, p.minor, p.patch, kind == kindPrerelease}, p.variant, p.buildMark, p.build}, true
}
