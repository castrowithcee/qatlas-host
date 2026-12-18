// Package profile reads and checks profiles: YAML files that describe the wanted state of a host as a set of
// fixed building blocks. A profile is untrusted input. Reading it only parses text: it runs nothing, uses no
// network, needs no root and changes nothing on the host. No message of this package carries a value from the
// file, so a password in it can never reach an output. Only CheckHost reads the host, through an Env, and changes nothing.
package profile

import (
	"bytes"
	"errors"
	"fmt"
	"sort"

	"go.yaml.in/yaml/v3"
)

// FormatVersion is the newest format version this version reads. Every version published before stays
// readable: add its reader to readers and keep it.
const FormatVersion = 1

// MaxBytes bounds a profile; a larger input is refused unread.
const MaxBytes = 64 << 10

// FormatField is the key that holds the format version.
const FormatField = "format"

// Status is the result for one entry.
type Status string

const (
	// StatusFits means the entry is valid and this host supports its building block. From CheckHost it also means that
	// the host is as the entry wants it.
	StatusFits Status = "fits"
	// StatusDiffers means the entry is valid, but the host is not as it wants.
	StatusDiffers Status = "differs"
	// StatusUnread means the entry is valid, but the state of the host could not be read.
	StatusUnread Status = "not-read"
	// StatusInvalid means the entry does not fit the format.
	StatusInvalid Status = "does-not-fit"
	// StatusUnsupported means the entry is valid but this host cannot apply its building block yet.
	StatusUnsupported Status = "not-supported-yet"
)

// Entry is the result for one top-level entry of the profile.
type Entry struct {
	Name    string
	Status  Status
	Message string
}

// Report is the result of a check.
type Report struct {
	Format  int
	Entries []Entry
}

// Fits reports whether no entry is invalid.
func (r Report) Fits() bool {
	for _, e := range r.Entries {
		if e.Status == StatusInvalid {
			return false
		}
	}
	return true
}

// Options say how the file is read.
type Options struct {
	// Setup reads the file as a one-time setup file, the only kind that may carry a plain password. The
	// password is never stored or printed.
	Setup bool
	// KnownRecipes refuses a recipe that this version does not have. A stored profile is read without it, so that an
	// assigned profile written for another version stays readable.
	KnownRecipes bool
}

// ErrFormat marks a file whose format version cannot be read; the text names the cause without any value.
var ErrFormat = errors.New("profile format")

func formatErr(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrFormat, fmt.Sprintf(format, a...))
}

// reader checks the entries of one format version.
type reader func(root *yaml.Node, o Options) []Entry

var readers = map[int]reader{1: readV1}

// Check reads data and reports per entry. An error means the file as a whole cannot be read: too large, not a
// YAML mapping, or a missing, unknown or newer format version.
func Check(data []byte, o Options) (Report, error) {
	if len(data) > MaxBytes {
		return Report{}, formatErr("the file is larger than %d KiB", MaxBytes>>10)
	}
	root, err := parseRoot(data)
	if err != nil {
		return Report{}, err
	}
	n, err := version(root)
	if err != nil {
		return Report{}, err
	}
	read, ok := readers[n]
	if !ok {
		return Report{Format: n}, unknownVersion(n)
	}
	entries := read(root, o)
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
	return Report{Format: n, Entries: entries}, nil
}

func unknownVersion(n int) error {
	if n > FormatVersion {
		return formatErr("format version %d is newer than the %d this version reads; use a newer qhost or an older file", n, FormatVersion)
	}
	return formatErr("format version %d is not a version this program reads; it reads 1 to %d", n, FormatVersion)
}

// parseRoot parses one document and refuses what a profile never needs: several documents, aliases and
// anything that is not a mapping.
func parseRoot(data []byte) (*yaml.Node, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		// The parser text can quote the input, so it is not passed on.
		return nil, formatErr("the file is not valid YAML")
	}
	var extra yaml.Node
	if dec.Decode(&extra) == nil {
		return nil, formatErr("the file holds more than one YAML document")
	}
	root := doc.Content[0]
	if hasAlias(root) {
		return nil, formatErr("anchors and aliases are not allowed")
	}
	if root.Kind != yaml.MappingNode {
		return nil, formatErr("the file must be a mapping of entries")
	}
	return root, nil
}

func hasAlias(n *yaml.Node) bool {
	if n.Kind == yaml.AliasNode || n.Anchor != "" {
		return true
	}
	for _, c := range n.Content {
		if hasAlias(c) {
			return true
		}
	}
	return false
}

// version reads the format version before anything else is looked at, so a newer file with entries this
// version does not know is still named by its number.
func version(root *yaml.Node) (int, error) {
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value != FormatField {
			continue
		}
		v := root.Content[i+1]
		n, ok := intOf(v)
		if !ok || n < 1 {
			return 0, formatErr("%q must be a whole number from 1", FormatField)
		}
		return n, nil
	}
	return 0, formatErr("no format version; add %q as the first line, this version reads 1 to %d", FormatField+": 1", FormatVersion)
}
