package routefound

import (
	"errors"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// entry is one value of a configuration with the path that leads to it. Labels, arguments and files of Traefik hold the
// same tree, so all are read in this form.
type entry struct {
	path  []string
	value string
}

// key is the path as a label writes it, with every name of Traefik in lower case.
func (e entry) key(from int) string { return strings.ToLower(strings.Join(e.path[from:], ".")) }

const (
	maxDepth   = 16
	maxEntries = 20000
)

// flattenYAML reads a YAML file. A list of plain values is one entry, joined with commas as in a label.
func flattenYAML(data []byte) ([]entry, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, errors.New("no readable YAML")
	}
	var out []entry
	if len(doc.Content) == 0 {
		return nil, nil
	}
	if doc.Content[0].Kind != yaml.MappingNode || !flattenNode(doc.Content[0], nil, &out) {
		return nil, errors.New("not the YAML of a configuration")
	}
	return out, nil
}

func flattenNode(n *yaml.Node, path []string, out *[]entry) bool {
	if len(path) > maxDepth || len(*out) > maxEntries {
		return false
	}
	add := func(value string) { *out = append(*out, entry{append([]string(nil), path...), value}) }
	switch n.Kind {
	case yaml.ScalarNode:
		if n.Tag == "!!null" {
			add("")
			return true
		}
		add(n.Value)
		return true
	case yaml.MappingNode:
		if len(n.Content) == 0 {
			add("")
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			if !flattenNode(n.Content[i+1], append(path, n.Content[i].Value), out) {
				return false
			}
		}
		return true
	case yaml.SequenceNode:
		return flattenList(n, path, out)
	}
	// An alias could name a part of the file that holds it.
	return false
}

func flattenList(n *yaml.Node, path []string, out *[]entry) bool {
	var plain []string
	for i, c := range n.Content {
		if c.Kind == yaml.ScalarNode {
			plain = append(plain, c.Value)
			continue
		}
		if !flattenNode(c, append(path, "["+strconv.Itoa(i)+"]"), out) {
			return false
		}
	}
	if len(plain) > 0 || len(n.Content) == 0 {
		*out = append(*out, entry{append([]string(nil), path...), strings.Join(plain, ",")})
	}
	return true
}

// labelEntries are the labels below traefik.http without that prefix, split as Traefik does.
func labelEntries(labels map[string]string) []entry {
	var out []entry
	for _, k := range sortedKeys(labels) {
		path := splitKey(k)
		if len(path) > 2 && path[0] == "traefik" && strings.EqualFold(path[1], "http") {
			out = append(out, entry{path[2:], labels[k]})
		}
	}
	return out
}

// splitKey splits at the dots, and the index off a name as in domains[0].
func splitKey(key string) []string {
	var path []string
	for _, part := range strings.Split(key, ".") {
		if i := strings.IndexByte(part, '['); i > 0 && strings.HasSuffix(part, "]") {
			path = append(path, part[:i], part[i:])
			continue
		}
		path = append(path, part)
	}
	return path
}
