package recipe

import (
	"cmp"
	"path/filepath"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/castrowithcee/qatlas-host/internal/version"
)

// Images reads and compares the images in the files of one stack: those of compose.yaml by service, and those of .env by
// the variables that compose.yaml uses for an image. The zero value finds none, as for the files of a package recipe.
type Images struct {
	vars map[string]bool
	// now and next are the values of .env as it is and as the change leaves it.
	now, next map[string]string
}

const envFile = ".env"

// NewImages takes compose.yaml as the recipe renders it, .env as the recipe renders it, nil if it writes none, and .env
// as it is on the host.
func NewImages(compose, nextEnv, nowEnv []byte) Images {
	im := Images{vars: map[string]bool{}, now: envValues(nowEnv)}
	for _, i := range composeImages(compose) {
		for _, m := range variable.FindAllStringSubmatch(i.ref, -1) {
			im.vars[m[1]+m[3]] = true
		}
	}
	im.next = im.now
	if nextEnv != nil {
		im.next = envValues(im.KeepHigher(envFile, nextEnv, nowEnv))
	}
	return im
}

// Mark is the entry of the state file for content that qhost writes to path.
func (im Images) Mark(path string, content []byte) Written {
	return Written{SHA256: sum(content), Images: im.Of(path, content)}
}

// Of are the images in a file, by service or variable; nil if there are none.
func (im Images) Of(path string, content []byte) map[string]string {
	var out map[string]string
	for _, i := range im.in(path, content) {
		if out == nil {
			out = map[string]string{}
		}
		out[i.key] = i.ref
	}
	return out
}

// WithoutRaises is content with every image that is a higher version of the one in was, in the same variant, put back
// to that.
func (im Images) WithoutRaises(path string, content []byte, was map[string]string) []byte {
	for _, i := range im.in(path, content) {
		if old, ok := was[i.key]; ok && raised(old, i.ref) {
			content = i.set(content, old)
		}
	}
	return content
}

// KeepHigher is next, the content that qhost is about to write over now, with every image that is a higher version in
// now kept: applying settings never lowers the version of an image.
func (im Images) KeepHigher(path string, next, now []byte) []byte {
	have := im.Of(path, now)
	for _, i := range im.in(path, next) {
		if ref := expand(have[i.key], im.now); higher(ref, expand(i.ref, im.next)) {
			next = i.set(next, ref)
		}
	}
	return next
}

// image is an image reference in a file: a service of compose.yaml or a variable of .env, and its line from 0.
type image struct {
	key, ref string
	line     int
}

// set returns content with the reference replaced on its line.
func (i image) set(content []byte, ref string) []byte {
	lines := strings.Split(string(content), "\n")
	if at := strings.LastIndex(lines[i.line], i.ref); at >= 0 {
		lines[i.line] = lines[i.line][:at] + ref + lines[i.line][at+len(i.ref):]
	}
	return []byte(strings.Join(lines, "\n"))
}

func (im Images) in(path string, content []byte) []image {
	switch filepath.Base(path) {
	case composeFile:
		return composeImages(content)
	case envFile:
		var out []image
		for n, line := range strings.Split(string(content), "\n") {
			if k, v, ok := envLine(line); ok && im.vars[k] && v != "" {
				out = append(out, image{k, v, n})
			}
		}
		return out
	}
	return nil
}

// composeImages reads the images of the services; a file that is no YAML has none.
func composeImages(content []byte) []image {
	var doc yaml.Node
	if yaml.Unmarshal(content, &doc) != nil || len(doc.Content) == 0 {
		return nil
	}
	services := yamlChild(doc.Content[0], "services")
	if services == nil || services.Kind != yaml.MappingNode {
		return nil
	}
	var out []image
	for n := 0; n+1 < len(services.Content); n += 2 {
		if img := yamlChild(services.Content[n+1], "image"); img != nil && img.Kind == yaml.ScalarNode && img.Value != "" {
			out = append(out, image{services.Content[n].Value, img.Value, img.Line - 1})
		}
	}
	return out
}

func yamlChild(n *yaml.Node, key string) *yaml.Node {
	if n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	if n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			if v := n.Content[i+1]; v.Kind == yaml.AliasNode {
				return v.Alias
			}
			return n.Content[i+1]
		}
	}
	return nil
}

func envLine(line string) (key, value string, ok bool) {
	k, v, ok := strings.Cut(line, "=")
	k = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(k), "export "))
	return k, strings.Trim(strings.TrimSpace(v), `"'`), ok && !strings.HasPrefix(k, "#")
}

func envValues(content []byte) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(string(content), "\n") {
		if k, v, ok := envLine(line); ok {
			out[k] = v
		}
	}
	return out
}

// variable matches ${NAME}, ${NAME:-default}, ${NAME-default} and $NAME.
var variable = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?::?-([^}$]*))?\}|\$([A-Za-z_][A-Za-z0-9_]*)`)

func expand(ref string, env map[string]string) string {
	return variable.ReplaceAllStringFunc(ref, func(s string) string {
		m := variable.FindStringSubmatch(s)
		return cmp.Or(env[m[1]+m[3]], m[2])
	})
}

// raised says that now is a higher version of the same image as was, in the same variant.
func raised(was, now string) bool {
	_, a, _ := splitImage(was)
	_, b, _ := splitImage(now)
	return higher(now, was) && a.Prefix == b.Prefix && a.Variant == b.Variant && a.BuildMark == b.BuildMark
}

// higher says that a and b are versions of the same image and a is the higher one, whatever their variants.
func higher(a, b string) bool {
	nameA, va, okA := splitImage(a)
	nameB, vb, okB := splitImage(b)
	if !okA || !okB || nameA != nameB {
		return false
	}
	if c := va.Compare(vb.Core); c != 0 {
		return c > 0
	}
	if va.Prerelease || vb.Prerelease {
		if va.Prerelease && vb.Prerelease {
			return cmp.Or(len(va.Variant)-len(vb.Variant), strings.Compare(va.Variant, vb.Variant)) > 0
		}
		return vb.Prerelease
	}
	return va.BuildMark == vb.BuildMark && va.Build > vb.Build
}

// shortTag is a tag with one or two numbers, such as "16", "1.2" or "3.20-alpine".
var shortTag = regexp.MustCompile(`^([^0-9]*[0-9]+)(\.[0-9]+)?(-.*)?$`)

// splitImage splits a reference with a version as its tag, or a version alone, into the name and the version. The digest
// counts for nothing: it says no order.
func splitImage(ref string) (name string, v version.Parts, ok bool) {
	ref, _, _ = strings.Cut(ref, "@")
	tag := ref
	if i := strings.LastIndexByte(ref, ':'); i >= 0 {
		name, tag = ref[:i], ref[i+1:]
	}
	if v, ok = version.Split(tag); ok {
		return name, v, true
	}
	if m := shortTag.FindStringSubmatch(tag); m != nil {
		v, ok = version.Split(m[1] + cmp.Or(m[2], ".0") + ".0" + m[3])
	}
	return name, v, ok
}
