package stacks

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Finding kinds.
const (
	// FindingFixedTag is an image with a literal tag or digest instead of a variable.
	FindingFixedTag = "fixed-tag"
	// FindingFloatingTag is an image without a tag, with a floating tag such as latest, or whose tag variable
	// holds such a value.
	FindingFloatingTag = "floating-tag"
	// FindingUnsetVariable is a tag variable that has neither a value in .env nor a default.
	FindingUnsetVariable = "unset-variable"
	// FindingDefaultImage is an image reference that is a variable as a whole, such as ${DB_IMAGE:-name:1.2.3}:
	// Image is the resolved reference, and there is no tag variable qhost could change.
	FindingDefaultImage = "default-image"
)

// ImageVar is a service image whose tag is a variable.
type ImageVar struct {
	Service string
	// Image is the repository part of the reference, without the tag.
	Image string
	// Var is the name of the tag variable.
	Var string
	// Value is the current version: from .env, else the default in the reference, else empty.
	Value string
	// Source is SourceEnv, SourceDefault or SourceUnset.
	Source string
	// Whole is set when the variable holds the whole image reference, such as ${DB_IMAGE:-name:1.2.3}, not
	// only its tag. Image is then the repository part of the default, and Value is the tag of the reference.
	Whole bool
	// Default is the tag the compose file gives the variable when .env does not set it, empty when it has no
	// default. Removing a line qhost added to .env brings the stack back to it.
	Default string
	// Origin is OriginEnvironment for a variable that stands in the environment of a service, empty for one in
	// its image.
	Origin string
}

// Sources of an ImageVar value.
const (
	SourceEnv     = "env"
	SourceDefault = "default"
	SourceUnset   = "unset"
)

// Finding reports an image whose tag qhost cannot update.
type Finding struct {
	Service string
	Kind    string
	Image   string
	Detail  string
	// Tag is the literal tag of a FindingFixedTag image and of a FindingFloatingTag image that has one; empty
	// for a digest and for every other case.
	Tag string
}

type rawImage struct {
	service string
	ref     string
}

var floatingTags = map[string]bool{"latest": true, "stable": true, "edge": true, "main": true, "master": true, "nightly": true}

// readImages returns the image of every service; a later compose file overrides an earlier one as Compose does.
func readImages(dir string, files []string) ([]rawImage, error) {
	byService := map[string]string{}
	for _, f := range files {
		data, err := readBounded(dir, f)
		if err != nil {
			return nil, err
		}
		var doc struct {
			Services map[string]struct {
				Image string `yaml:"image"`
			} `yaml:"services"`
		}
		if err := yaml.NewDecoder(bytes.NewReader(data)).Decode(&doc); err != nil && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		for name, svc := range doc.Services {
			if svc.Image != "" {
				byService[name] = svc.Image
			}
		}
	}
	names := make([]string, 0, len(byService))
	for n := range byService {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]rawImage, 0, len(names))
	for _, n := range names {
		out = append(out, rawImage{n, byService[n]})
	}
	return out, nil
}

// readBindMounts returns the bind-mount sources of every service of the compose files that lie below dir, as
// clean paths relative to dir, variables resolved from env; see Stack.BindMounts. A file that cannot be read or parsed adds nothing, which
// leaves the paths to the stricter treatment; the stack reports such a file elsewhere.
func readBindMounts(dir string, files []string, env map[string]string) []string {
	set := map[string]bool{}
	for _, f := range files {
		data, err := readBounded(dir, f)
		if err != nil {
			continue
		}
		var doc struct {
			Services map[string]struct {
				Volumes []any `yaml:"volumes"`
			} `yaml:"services"`
		}
		if err := yaml.NewDecoder(bytes.NewReader(data)).Decode(&doc); err != nil {
			continue
		}
		for _, svc := range doc.Services {
			for _, v := range svc.Volumes {
				if b, ok := volumeBind(v, env); ok && b.unresolved == "" {
					if p, ok := bindPath(dir, b.src); ok {
						set[p] = true
					}
				}
			}
		}
	}
	out := make([]string, 0, len(set))
	for p := range set {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// readVolumes returns the sorted names of the named volumes of the compose files: the keys of the top-level
// volumes and the sources of the services' volumes that are no bind mounts. A source with a variable is left
// out, as its name is not known here. A file that cannot be read or parsed adds nothing. owned are the
// top-level volumes that are not external: the ones the stack itself creates.
func readVolumes(dir string, files []string) (all, owned []string) {
	set := map[string]bool{}
	own := map[string]bool{}
	for _, f := range files {
		data, err := readBounded(dir, f)
		if err != nil {
			continue
		}
		var doc struct {
			Volumes  map[string]map[string]any `yaml:"volumes"`
			Services map[string]struct {
				Volumes []any `yaml:"volumes"`
			} `yaml:"services"`
		}
		if err := yaml.NewDecoder(bytes.NewReader(data)).Decode(&doc); err != nil {
			continue
		}
		for name, def := range doc.Volumes {
			set[name] = true
			if ext, ok := def["external"]; !ok || ext == false || ext == nil {
				own[name] = true
			} else {
				delete(own, name)
			}
		}
		for _, svc := range doc.Services {
			for _, v := range svc.Volumes {
				if name, ok := volumeSource(v); ok {
					set[name] = true
				}
			}
		}
	}
	return sortedNames(set), sortedNames(own)
}

func sortedNames(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for n := range set {
		if volumeName.MatchString(n) {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// volumeSource returns the source of a named volume mount in the short syntax "name:/container[:mode]" and the
// long syntax with type volume. A short source is a path when it starts with "." or "/".
func volumeSource(v any) (string, bool) {
	switch m := v.(type) {
	case string:
		src, _, ok := strings.Cut(m, ":")
		if !ok || src == "" || strings.HasPrefix(src, ".") || strings.HasPrefix(src, "/") {
			return "", false
		}
		return src, true
	case map[string]any:
		typ, _ := m["type"].(string)
		src, _ := m["source"].(string)
		return src, typ == "volume" && src != ""
	}
	return "", false
}

// bindPath turns the source of a bind mount into a clean path relative to dir. A source with a variable that
// is left, a "~", one outside dir and dir itself have none.
func bindPath(dir, src string) (string, bool) {
	if src == "" || strings.ContainsAny(src, "$~\x00") {
		return "", false
	}
	if filepath.IsAbs(src) {
		rel, err := filepath.Rel(dir, filepath.Clean(src))
		if err != nil {
			return "", false
		}
		src = rel
	}
	src = filepath.ToSlash(filepath.Clean(src))
	if checkRelative(src) != nil {
		return "", false
	}
	return src, true
}

var tagVar = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?:(:?)([-?+])([^}]*))?\}|\$([A-Za-z_][A-Za-z0-9_]*)`)

func resolveImages(images []rawImage, env map[string]string) ([]ImageVar, []Finding) {
	var vars []ImageVar
	var findings []Finding
	for _, img := range images {
		repo, tag, hasTag, digest := splitImage(img.ref)
		add := func(kind, detail string) {
			findings = append(findings, Finding{Service: img.service, Kind: kind, Image: repo, Detail: detail})
		}
		switch {
		case digest != "" && !hasTag:
			add(FindingFixedTag, "image is pinned by digest, not by a version variable")
		case !hasTag:
			v, f := noTagImages(img, repo, env)
			vars, findings = append(vars, v...), append(findings, f...)
		default:
			m := tagVar.FindStringSubmatch(strings.ReplaceAll(tag, "$$", ""))
			if m == nil {
				if floatingTags[tag] {
					add(FindingFloatingTag, fmt.Sprintf("tag %q is floating", tag))
					findings[len(findings)-1].Tag = tag
				} else {
					add(FindingFixedTag, fmt.Sprintf("tag %q is fixed in the compose file", tag))
					findings[len(findings)-1].Tag = tag
				}
				continue
			}
			name, op, dflt, hasDefault := m[1], m[2], m[4], m[3] == "-"
			if name == "" {
				name = m[5]
			}
			iv := ImageVar{Service: img.service, Image: repo, Var: name, Source: SourceUnset, Default: defaultTag(dflt, hasDefault)}
			v, set := env[name]
			switch {
			case set && (v != "" || op == ""):
				iv.Value, iv.Source = v, SourceEnv
			case hasDefault:
				iv.Value, iv.Source = dflt, SourceDefault
			}
			if iv.Source == SourceUnset {
				add(FindingUnsetVariable, fmt.Sprintf("variable %s has no value in .env and no default", name))
			} else if floatingTags[iv.Value] || iv.Value == "" {
				add(FindingFloatingTag, fmt.Sprintf("variable %s holds the floating value %q", name, iv.Value))
			}
			vars = append(vars, iv)
		}
	}
	return vars, findings
}

// resolveWholeImage resolves an image reference whose variable stands for more than the tag. It returns the
// resolved reference, which is empty unless it has a tag, and whether the compose defaults alone give it.
func resolveWholeImage(ref string, env map[string]string) (resolved string, defaultsOnly bool) {
	if !strings.Contains(ref, "$") {
		return "", false
	}
	resolved, missing := interpolate(ref, env)
	if _, _, hasTag, _ := splitImage(resolved); missing != "" || !hasTag {
		return "", false
	}
	bare, _ := interpolate(ref, nil)
	return resolved, bare == resolved
}

// noTagFinding explains an image reference without a tag: a variable that stands for the whole image and
// resolves to one with a tag is not floating, but has no tag variable qhost could change.
func noTagFinding(img rawImage, repo string, env map[string]string) Finding {
	resolved, defaultsOnly := resolveWholeImage(img.ref, env)
	switch {
	case resolved == "":
		return Finding{Service: img.service, Kind: FindingFloatingTag, Image: repo, Detail: "image has no tag"}
	case defaultsOnly:
		return Finding{Service: img.service, Kind: FindingDefaultImage, Image: resolved,
			Detail: "its version comes only from a default in the compose file, so it is not updated"}
	}
	return Finding{Service: img.service, Kind: FindingDefaultImage, Image: resolved,
		Detail: "its version is part of a variable that holds the whole image, not a tag variable, so it is not updated"}
}

// splitImage splits repo[:tag][@digest]; colons and slashes inside ${...} do not count.
func splitImage(ref string) (repo, tag string, hasTag bool, digest string) {
	depth := 0
	lastSlash, colon, at := -1, -1, -1
	for i := 0; i < len(ref); i++ {
		switch c := ref[i]; {
		case c == '$' && i+1 < len(ref) && ref[i+1] == '{':
			depth++
			i++
		case c == '}' && depth > 0:
			depth--
		case depth > 0:
		case c == '/':
			lastSlash, colon = i, -1
		case c == ':' && colon < 0 && at < 0:
			colon = i
		case c == '@' && at < 0:
			at = i
		}
	}
	rest := ref
	if at >= 0 {
		digest, rest = ref[at+1:], ref[:at]
	}
	if colon >= 0 && colon < len(rest) && colon > lastSlash {
		return rest[:colon], rest[colon+1:], true, digest
	}
	return rest, "", false, digest
}

// defaultTag is the default the compose file gives a variable, empty when it gives none.
func defaultTag(dflt string, hasDefault bool) string {
	if !hasDefault {
		return ""
	}
	return dflt
}
