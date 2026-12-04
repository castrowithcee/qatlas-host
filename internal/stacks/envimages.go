package stacks

import (
	"bytes"
	"errors"
	"io"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/castrowithcee/qatlas-host/internal/version"
)

// OriginEnvironment is the Origin of an ImageVar that stands in the environment of a service, such as
// RUNNER_IMAGE=${RUNNER_IMAGE:-name:1.2.3}, not in its image. The service starts containers of that image
// itself, so no container of the stack runs it.
const OriginEnvironment = "environment"

// readEnvImages returns the environment values of every service that are one variable as a whole, as
// readImages does for the images: a later compose file overrides an earlier one per service and key. Both forms
// of environment, a list of KEY=VALUE and a map, are read. A file that cannot be parsed adds nothing, since
// readImages reports it.
func readEnvImages(dir string, files []string) []rawImage {
	byKey := map[[2]string]string{}
	for _, f := range files {
		data, err := readBounded(dir, f)
		if err != nil {
			continue
		}
		var doc struct {
			Services map[string]struct {
				Environment any `yaml:"environment"`
			} `yaml:"services"`
		}
		if err := yaml.NewDecoder(bytes.NewReader(data)).Decode(&doc); err != nil && !errors.Is(err, io.EOF) {
			continue
		}
		for name, svc := range doc.Services {
			for k, v := range environmentPairs(svc.Environment) {
				byKey[[2]string{name, k}] = v
			}
		}
	}
	keys := make([][2]string, 0, len(byKey))
	for k, v := range byKey {
		if wholeVar.MatchString(v) {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i][0] != keys[j][0] {
			return keys[i][0] < keys[j][0]
		}
		return keys[i][1] < keys[j][1]
	})
	out := make([]rawImage, len(keys))
	for i, k := range keys {
		out[i] = rawImage{k[0], byKey[k]}
	}
	return out
}

// environmentPairs returns the KEY and string VALUE pairs of an environment given as a list or a map.
func environmentPairs(env any) map[string]string {
	out := map[string]string{}
	switch e := env.(type) {
	case []any:
		for _, item := range e {
			if s, ok := item.(string); ok {
				if k, v, found := strings.Cut(s, "="); found {
					out[k] = v
				}
			}
		}
	case map[string]any:
		for k, v := range e {
			if s, ok := v.(string); ok {
				out[k] = s
			}
		}
	}
	return out
}

// resolveEnvImages turns the environment values readEnvImages found into version variables with Origin
// OriginEnvironment. A value whose default has no complete version, such as ${FOO:-bar:baz}, is not known to be
// an image and gives nothing.
func resolveEnvImages(images []rawImage, env map[string]string) ([]ImageVar, []Finding) {
	var vars []ImageVar
	var findings []Finding
	for _, img := range images {
		if !completeDefault(img.ref) {
			continue
		}
		v, f, ok := wholeImageVar(img, env)
		if !ok {
			continue
		}
		for i := range v {
			v[i].Origin = OriginEnvironment
		}
		vars, findings = append(vars, v...), append(findings, f...)
	}
	return vars, findings
}

// completeDefault tells whether ref is ${VAR:-name:tag} with a stable MAJOR.MINOR.PATCH tag.
func completeDefault(ref string) bool {
	m := wholeVar.FindStringSubmatch(ref)
	if m == nil {
		return false
	}
	_, tag, hasTag, digest := splitImage(m[3])
	p, ok := version.Split(tag)
	return hasTag && digest == "" && ok && !p.Prerelease
}
