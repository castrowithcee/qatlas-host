package profile

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ListMeaning is how a list in the wanted state is read when it is compared with the host.
type ListMeaning string

const (
	// ListExact means the host has exactly these entries: everything else is closed. The ports of the firewall
	// read this way, as the template says ("Everything else is closed").
	ListExact ListMeaning = "exact"
	// ListAtLeast means the host has at least these entries: qhost never removes an entry because the profile
	// does not name it. A list of recipes reads this way.
	ListAtLeast ListMeaning = "at-least"
)

// ListMeanings names, per building block, how its list is read. A block that is not listed has no list.
var ListMeanings = map[string]ListMeaning{"admin": ListAtLeast, "firewall": ListExact, "recipes": ListAtLeast}

// Source is the wanted state of one building block with the one layer it comes from.
type Source struct {
	Block string
	Layer Layer
	// Value is the entry as plain data: maps, lists, text, numbers and booleans.
	Value any
}

// Effective is the wanted state of the host: per building block exactly one source, in the order of the template.
// A host without an assigned profile has none, and nothing follows from it.
type Effective struct {
	Blocks []Source
}

// Merge reads the profiles of the layers, each given as its text, and merges them per building block: a higher
// layer that holds a block replaces it as a whole, nothing of the lower layer's block stays, not even a list
// entry. Every profile is checked as a stored profile, which never holds a password. A profile that does not
// fit is refused as a whole, with the layer in the message and no value of the file.
func Merge(layers map[Layer][]byte) (Effective, error) {
	pick := map[string]Source{}
	for _, l := range Layers {
		data, ok := layers[l]
		if !ok {
			continue
		}
		entries, err := entriesOf(l, data)
		if err != nil {
			return Effective{}, err
		}
		for name, v := range entries {
			pick[name] = Source{Block: name, Layer: l, Value: v}
		}
	}
	var eff Effective
	for _, name := range BlockNames() {
		if s, ok := pick[name]; ok {
			eff.Blocks = append(eff.Blocks, s)
		}
	}
	return eff, nil
}

// Validate checks a profile that is to be assigned to the layer.
func Validate(l Layer, data []byte) error {
	_, err := entriesOf(l, data)
	return err
}

// entriesOf checks one profile and returns its entries by block name.
func entriesOf(l Layer, data []byte) (map[string]any, error) {
	report, err := Check(data, Options{})
	if err != nil {
		return nil, fmt.Errorf("the %s profile cannot be read: %w", l, err)
	}
	if !report.Fits() {
		var bad []string
		for _, e := range report.Entries {
			if e.Status == StatusInvalid {
				bad = append(bad, e.Name+": "+e.Message)
			}
		}
		return nil, fmt.Errorf("the %s profile does not fit the format: %s", l, strings.Join(bad, "; "))
	}
	root, err := parseRoot(data)
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == FormatField {
			continue
		}
		var v any
		if err := root.Content[i+1].Decode(&v); err != nil {
			return nil, fmt.Errorf("the %s profile cannot be read", l)
		}
		out[root.Content[i].Value] = v
	}
	return out, nil
}

// Load reads the profiles assigned in dir and merges them. A missing folder or file is the normal state of a host
// without assignment and gives no wanted state.
func Load(dir string) (Effective, error) {
	layers, err := ReadLayers(dir)
	if err != nil {
		return Effective{}, err
	}
	return Merge(layers)
}

// ReadLayers reads the text of the profiles assigned in dir, without the layers that have none. It checks none of them.
func ReadLayers(dir string) (map[Layer][]byte, error) {
	layers := map[Layer][]byte{}
	for _, l := range Layers {
		data, err := readLayer(filepath.Join(dir, l.File()))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("the %s profile cannot be read: %w", l, err)
		}
		layers[l] = data
	}
	return layers, nil
}

// readLayer reads a regular file of at most MaxBytes; a larger one is refused by the check that follows.
func readLayer(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	return io.ReadAll(io.LimitReader(f, MaxBytes+1))
}
