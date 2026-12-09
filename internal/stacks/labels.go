package stacks

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	"go.yaml.in/yaml/v3"
)

// labelDoc is the part of a compose file ReadLabels reads.
type labelDoc struct {
	Services map[string]struct {
		Labels yaml.Node `yaml:"labels"`
	} `yaml:"services"`
}

// ReadLabels reads the labels of every service in the compose files, relative to dir, as Compose merges them: a
// later file overrides a label of an earlier one. Values are as written, with variables not resolved. A file that
// cannot be read or parsed is an error, so a result is never judged from part of the files.
func ReadLabels(dir string, files []string) (map[string]map[string]string, error) {
	out := map[string]map[string]string{}
	for _, f := range files {
		data, err := readBounded(dir, f)
		if err != nil {
			return nil, err
		}
		var doc labelDoc
		if err := yaml.NewDecoder(bytes.NewReader(data)).Decode(&doc); err != nil && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		for name, svc := range doc.Services {
			if out[name] == nil {
				out[name] = map[string]string{}
			}
			for k, v := range labelPairs(svc.Labels) {
				out[name][k] = v
			}
		}
	}
	return out, nil
}

// labelPairs reads labels written as a map or as a list of key=value items; an item without = has an empty value.
func labelPairs(n yaml.Node) map[string]string {
	pairs := map[string]string{}
	switch n.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			if v := n.Content[i+1]; v.Kind == yaml.ScalarNode {
				pairs[n.Content[i].Value] = v.Value
			}
		}
	case yaml.SequenceNode:
		for _, item := range n.Content {
			if item.Kind == yaml.ScalarNode {
				k, v, _ := strings.Cut(item.Value, "=")
				pairs[k] = v
			}
		}
	}
	return pairs
}
