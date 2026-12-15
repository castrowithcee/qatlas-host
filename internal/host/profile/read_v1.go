package profile

import (
	"go.yaml.in/yaml/v3"
)

// readV1 checks the entries of format version 1: each key is a building block, anything else does not fit.
func readV1(root *yaml.Node, o Options) []Entry {
	return readBlocks(root, o, blocks)
}

func readBlocks(root *yaml.Node, o Options, known []Block) []Entry {
	byName := map[string]Block{}
	for _, b := range known {
		byName[b.Name()] = b
	}
	seen := map[string]bool{}
	var out []Entry
	for i := 0; i+1 < len(root.Content); i += 2 {
		name := root.Content[i].Value
		if name == FormatField {
			continue
		}
		b, ok := byName[name]
		switch {
		case !ok:
			out = append(out, Entry{fieldName(name), StatusInvalid, "unknown entry; this format version has no such building block"})
		case seen[name]:
			out = append(out, Entry{name, StatusInvalid, "the entry is given twice"})
		default:
			out = append(out, entryOf(b, root.Content[i+1], o))
		}
		seen[name] = true
	}
	return out
}

func entryOf(b Block, n *yaml.Node, o Options) Entry {
	if probs := b.Validate(n, o); len(probs) > 0 {
		return Entry{b.Name(), StatusInvalid, join(probs)}
	}
	if !supported(b) {
		return Entry{b.Name(), StatusUnsupported, "valid, but qhost cannot compare or apply it yet; it is ignored"}
	}
	return Entry{b.Name(), StatusFits, "fits"}
}

func join(probs []string) string {
	s := probs[0]
	for _, p := range probs[1:] {
		s += "; " + p
	}
	return s
}
