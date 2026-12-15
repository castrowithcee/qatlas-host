package stacks

import (
	"bytes"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// ExternalVolumes returns the names of the volumes that a stack which is no longer on disk declared external. read
// returns a file of its folder as Git has it, nil when there is none; settings is the content of its settings file.
// known is false when that cannot be told for every volume: then none may be taken for the stack's own.
func ExternalVolumes(read func(name string) ([]byte, error), settings []byte) (names []string, known bool) {
	raw, err := read(envFile)
	if err != nil {
		return nil, false
	}
	env, err := ParseEnv(raw)
	if err != nil {
		return nil, false
	}
	var listed []string
	if settings != nil {
		rules, err := ParseSettings(settings)
		if err != nil {
			return nil, false
		}
		listed = rules.ComposeFiles
	}
	files, ok := composeFilesOf(read, env, listed)
	if !ok {
		return nil, false
	}
	for _, data := range files {
		more, ok := externalVolumesOf(data, env)
		if !ok {
			return nil, false
		}
		names = append(names, more...)
	}
	return names, true
}

// composeFilesOf reads the compose files that composeFiles would choose.
func composeFilesOf(read func(name string) ([]byte, error), env map[string]string, listed []string) (files [][]byte, ok bool) {
	if listed == nil && env["COMPOSE_FILE"] != "" {
		if env["COMPOSE_PATH_SEPARATOR"] != "" {
			return nil, false
		}
		listed = strings.Split(env["COMPOSE_FILE"], ":")
	}
	for _, f := range listed {
		data, err := read(f)
		if err != nil || data == nil {
			return nil, false
		}
		files = append(files, data)
	}
	if listed != nil {
		return files, len(files) > 0
	}
	for _, base := range defaultComposeNames {
		data, err := read(base)
		if err != nil {
			return nil, false
		}
		if data == nil {
			continue
		}
		ext := filepath.Ext(base)
		over, err := read(strings.TrimSuffix(base, ext) + ".override" + ext)
		if err != nil {
			return nil, false
		}
		if files = [][]byte{data}; over != nil {
			files = append(files, over)
		}
		return files, true
	}
	return nil, false
}

func externalVolumesOf(data []byte, env map[string]string) (names []string, ok bool) {
	var doc struct {
		Include any `yaml:"include"`
		Volumes map[string]struct {
			Name     string    `yaml:"name"`
			External yaml.Node `yaml:"external"`
		} `yaml:"volumes"`
	}
	if yaml.NewDecoder(bytes.NewReader(data)).Decode(&doc) != nil || doc.Include != nil {
		return nil, false
	}
	for key, v := range doc.Volumes {
		// A value Compose interpolates may become true.
		if v.External.Kind == yaml.ScalarNode && !slices.Contains([]string{"true", "false", "null", "~", ""}, v.External.Value) {
			return nil, false
		}
		name, external := externalName(key, v.External, v.Name)
		if !external {
			continue
		}
		name, missing := interpolate(name, env)
		if missing != "" {
			return nil, false
		}
		names = append(names, name)
	}
	return names, true
}
