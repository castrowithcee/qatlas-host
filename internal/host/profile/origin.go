package profile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
)

const (
	// Format 2 names the control station; a record of the profile source is still written as 1.
	originSchema = 2
	// maxOriginBytes bounds the record; a path and a commit stay far below it.
	maxOriginBytes = 4 << 10
	// maxRepoPath bounds the path of a file in the profile source.
	maxRepoPath = 200
)

// Origin says which file of the profile source the profile of a layer was taken from, and at which commit. It lies
// next to the profile of the layer. A profile assigned from a file or standard input has none. A profile received from
// a control station has Station alone.
type Origin struct {
	Path    string
	Commit  string
	Station string
}

type originDoc struct {
	Schema  int    `json:"schema"`
	Path    string `json:"path,omitempty"`
	Commit  string `json:"commit,omitempty"`
	Station string `json:"station,omitempty"`
}

var (
	// repoPathRe admits no space, quote or control character, and no part that starts with a dot or a dash, so a
	// path is safe in a command line, a sentence and a terminal.
	repoPathRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._+@-]*(?:/[A-Za-z0-9_][A-Za-z0-9._+@-]*)*\.ya?ml$`)
	commitRe   = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)
)

// ValidRepoPath reports whether path can name a profile in the profile source.
func ValidRepoPath(path string) bool { return len(path) <= maxRepoPath && repoPathRe.MatchString(path) }

// Validate checks the path and the commit, which come from a foreign repository.
func (o Origin) Validate() error {
	if o.Station != "" {
		if o.Path != "" || o.Commit != "" || !auditlog.ValidStation(o.Station) {
			return errors.New("the control station must be an id of a station, without a file or commit")
		}
		return nil
	}
	if !ValidRepoPath(o.Path) {
		return fmt.Errorf("the file must be a .yaml or .yml file of the profile source, with a path of letters, digits and ._+@- that has at most %d characters", maxRepoPath)
	}
	if !commitRe.MatchString(o.Commit) {
		return errors.New("the commit must be a full lowercase commit id")
	}
	return nil
}

// Encode is the content of the record.
func (o Origin) Encode() []byte {
	schema := originSchema
	if o.Station == "" {
		schema = 1
	}
	data, _ := json.Marshal(originDoc{Schema: schema, Path: o.Path, Commit: o.Commit, Station: o.Station})
	return append(data, '\n')
}

// OriginFile is the name of the file that records where the profile of the layer was taken from.
func (l Layer) OriginFile() string { return string(l) + ".origin.json" }

// ReadOrigin reads the record of the layer in dir; ok is false when the layer has none.
func ReadOrigin(dir string, l Layer) (o Origin, ok bool, err error) {
	path := filepath.Join(dir, l.OriginFile())
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Origin{}, false, nil
	}
	if err != nil {
		return Origin{}, false, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxOriginBytes))
	if err != nil {
		return Origin{}, false, err
	}
	if err := formatnum.CheckJSON(path, "schema", data, originSchema, 1); err != nil {
		return Origin{}, false, err
	}
	var d originDoc
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&d) != nil || (d.Schema == originSchema) != (d.Station != "") {
		return Origin{}, false, &formatnum.DamagedError{File: path}
	}
	o = Origin{Path: d.Path, Commit: d.Commit, Station: d.Station}
	if o.Validate() != nil {
		return Origin{}, false, &formatnum.DamagedError{File: path}
	}
	return o, true, nil
}

// CheckStored checks a profile like Validate, for a file that no layer has yet.
func CheckStored(data []byte) error {
	report, err := Check(data, Options{})
	if err != nil {
		return err
	}
	var bad []string
	for _, e := range report.Entries {
		if e.Status == StatusInvalid {
			bad = append(bad, e.Name+": "+e.Message)
		}
	}
	if len(bad) > 0 {
		return errors.New("the file does not fit the format: " + strings.Join(bad, "; "))
	}
	return nil
}
