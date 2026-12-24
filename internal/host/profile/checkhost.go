package profile

import (
	"context"
	"slices"

	"go.yaml.in/yaml/v3"
)

// CheckHost is Check followed by a comparison: each valid entry gets the status
// that the comparison with the host gives. It reads the host and changes nothing.
func CheckHost(ctx context.Context, data []byte, o Options, e Env) (Report, error) {
	report, err := Check(data, o)
	if err != nil {
		return report, err
	}
	root, err := parseRoot(data)
	if err != nil {
		return report, err
	}
	if entry := valueOf(root, (sshBlock{}).Name()); entry != nil {
		e.ssh, _ = wantedSSH(entry)
	}
	for i, entry := range report.Entries {
		if entry.Status != StatusFits {
			continue
		}
		report.Entries[i] = compareEntry(ctx, e, entry, valueOf(root, entry.Name))
	}
	return report, nil
}

func compareEntry(ctx context.Context, e Env, entry Entry, want *yaml.Node) Entry {
	p, ok := blockOf(entry.Name, blocks)
	if !ok || want == nil {
		return entry
	}
	if _, ok := p.(RootReader); ok && !e.Root {
		return Entry{entry.Name, StatusNeedsRoot, "valid, but only root can read this; run 'sudo qhost profile check'"}
	}
	have, err := p.Read(ctx, e)
	if v, ok := p.(verifier); ok && err == nil {
		err = v.readable(want, have)
	}
	if err != nil {
		return Entry{entry.Name, StatusUnread, "valid, but the state of the host could not be read: " + err.Error()}
	}
	status, message := outcome(p, p.Compare(want, have), want, have)
	return Entry{entry.Name, status, message}
}

func blockOf(name string, known []Block) (Block, bool) {
	i := slices.IndexFunc(known, func(b Block) bool { return b.Name() == name })
	if i < 0 {
		return nil, false
	}
	return known[i], true
}

func valueOf(root *yaml.Node, name string) *yaml.Node {
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == name {
			return root.Content[i+1]
		}
	}
	return nil
}
