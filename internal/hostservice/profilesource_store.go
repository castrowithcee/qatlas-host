package hostservice

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/castrowithcee/qatlas-kit/configfile"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

const (
	// profileSourceFile holds the profile source and its last state in the state directory of the service.
	profileSourceFile   = "profile-source.json"
	profileSourceSchema = 1
)

// profileSourceRecord is the content of profileSourceFile. Commit, FetchedAt, Files and Skipped are the last state that
// was read; CheckedAt is the last attempt and Error why it failed.
type profileSourceRecord struct {
	Schema    int                 `json:"schema"`
	Source    string              `json:"source"`
	Local     bool                `json:"local,omitempty"`
	PublicKey string              `json:"public_key,omitempty"`
	HostKey   string              `json:"host_key,omitempty"`
	Commit    string              `json:"commit,omitempty"`
	FetchedAt time.Time           `json:"fetched_at,omitzero"`
	Files     []profileSourceItem `json:"files,omitempty"`
	Skipped   int                 `json:"skipped,omitempty"`
	CheckedAt time.Time           `json:"checked_at,omitzero"`
	Error     string              `json:"error,omitempty"`
}

// profileSourceItem is a YAML file of the last state; SHA256 compares it with the profile of a layer without Git.
type profileSourceItem struct {
	Path    string `json:"path"`
	Fits    bool   `json:"fits"`
	Problem string `json:"problem,omitempty"`
	SHA256  string `json:"sha256,omitempty"`
}

// load reads the record; ok is false without a source. A file with another format number or damage is an error and
// is never overwritten.
func (p *profileSource) load() (rec profileSourceRecord, ok bool, err error) {
	path := filepath.Join(p.stateDir, profileSourceFile)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return rec, false, nil
	}
	if err != nil {
		return rec, false, err
	}
	if err := formatnum.CheckJSON(path, "schema", data, profileSourceSchema); err != nil {
		return rec, false, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&rec) != nil || rec.Source == "" {
		return profileSourceRecord{}, false, &formatnum.DamagedError{File: path}
	}
	return rec, true, nil
}

// save replaces the record. The caller loaded it before, so a file this version does not read never gets here.
func (p *profileSource) save(rec profileSourceRecord) error {
	rec.Schema = profileSourceSchema
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	path := filepath.Join(p.stateDir, profileSourceFile)
	tmp := path + ".tmp"
	_ = os.Remove(tmp)
	if err := configfile.WriteNewPrivateFile(tmp, data); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
