package profile

import (
	"fmt"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The helpers below read yaml nodes without ever quoting a value: a problem names the field, never its content.

func intOf(n *yaml.Node) (int, bool) {
	if n.Kind != yaml.ScalarNode || n.Tag != "!!int" {
		return 0, false
	}
	v, err := strconv.Atoi(n.Value)
	return v, err == nil
}

// fieldName shortens a key of the file for a message; keys are not secret but can be long.
func fieldName(s string) string {
	if len(s) > 40 {
		s = s[:40] + "..."
	}
	return strings.ToValidUTF8(s, "?")
}

// fields splits a mapping into its values, and reports duplicate and unknown keys and a node that is no mapping.
func fields(n *yaml.Node, allowed ...string) (map[string]*yaml.Node, []string) {
	if n.Kind != yaml.MappingNode {
		return nil, []string{"must be a mapping of fields"}
	}
	out := map[string]*yaml.Node{}
	var probs []string
	for i := 0; i+1 < len(n.Content); i += 2 {
		k := n.Content[i].Value
		known := false
		for _, a := range allowed {
			known = known || a == k
		}
		switch _, dup := out[k]; {
		case !known:
			probs = append(probs, fmt.Sprintf("unknown field %q", fieldName(k)))
		case dup:
			probs = append(probs, fmt.Sprintf("field %q is given twice", k))
		default:
			out[k] = n.Content[i+1]
		}
	}
	return out, probs
}

func boolField(m map[string]*yaml.Node, key string) []string {
	if n, ok := m[key]; ok && (n.Kind != yaml.ScalarNode || n.Tag != "!!bool") {
		return []string{fmt.Sprintf("%s must be true or false", key)}
	}
	return nil
}

// stringField checks a non-empty string of at most max bytes; allow, when set, also has to accept it.
func stringField(n *yaml.Node, key string, max int, allow func(string) bool) []string {
	switch {
	case n.Kind != yaml.ScalarNode || n.Tag != "!!str":
		return []string{key + " must be text"}
	case n.Value == "":
		return []string{key + " must not be empty"}
	case len(n.Value) > max:
		return []string{fmt.Sprintf("%s is longer than %d bytes", key, max)}
	case allow != nil && !allow(n.Value):
		return []string{key + " has a form that is not allowed"}
	}
	return nil
}

// list checks a sequence of 1 to max items and returns them.
func list(n *yaml.Node, key string, max int) ([]*yaml.Node, []string) {
	switch {
	case n.Kind != yaml.SequenceNode:
		return nil, []string{key + " must be a list"}
	case len(n.Content) == 0:
		return nil, []string{key + " must not be empty"}
	case len(n.Content) > max:
		return nil, []string{fmt.Sprintf("%s has more than %d items", key, max)}
	}
	return n.Content, nil
}
