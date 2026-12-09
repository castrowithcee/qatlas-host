// Package hostsecurity is the file of accepted findings of the security assessment, shared by the assessment that
// reads it and the host change actions that write it. It only reads and formats; the actions of hostchange change
// the file.
package hostsecurity

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

// File holds the findings a person accepted on purpose, each with the reason. It belongs to root and the group
// qhost, mode 0640, and qhost writes it as root only. A missing file means that nothing is accepted.
const File = "/etc/qhost/security.json"

// Format is the format number of the file.
const Format = 1

// Accepted is one accepted finding, by the stable ID the assessment gives it.
type Accepted struct {
	ID     string    `json:"id"`
	Reason string    `json:"reason"`
	Time   time.Time `json:"time"`
}

type doc struct {
	Format   int        `json:"format"`
	Accepted []Accepted `json:"accepted"`
}

// idPattern is what an ID of a finding looks like: words with dots, colons, slashes, dashes and the signs of a user or group name.
var idPattern = regexp.MustCompile(`^[a-z0-9][A-Za-z0-9._:/%@+_-]{0,79}$`)

// CheckID refuses an ID that no finding has the form of.
func CheckID(id string) error {
	if !idPattern.MatchString(id) {
		return fmt.Errorf("%q is not the ID of a finding: use the ID that 'qhost security assess' shows", id)
	}
	return nil
}

// Content is the content of the file for these entries, sorted by ID.
func Content(list []Accepted) []byte {
	out := append([]Accepted{}, list...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	b, _ := json.MarshalIndent(doc{Format: Format, Accepted: out}, "", "  ")
	return append(b, '\n')
}

// Read reads the file from fsys; ok is false when it does not exist. A format number this version does not read
// is an error that matches formatnum.ErrFormat. A caller that may not read the file gets the error too.
func Read(fsys fs.FS) (list []Accepted, ok bool, err error) {
	data, err := fs.ReadFile(fsys, File[1:])
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if err := formatnum.CheckJSON(File, "format", data, Format); err != nil {
		return nil, false, err
	}
	var d doc
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return nil, false, fmt.Errorf("%s is malformed: %w", File, err)
	}
	return d.Accepted, true, nil
}
