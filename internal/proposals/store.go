package proposals

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/castrowithcee/qatlas-kit/configfile"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

// The files of the store: finding, reading, pruning and replacing one proposal file, and naming users.

func (s *Store) path(id string) string { return filepath.Join(s.dir, id+".json") }

func (s *Store) find(id string) (record, error) {
	if !s.idRe.MatchString(id) {
		return record{}, errNoProposal()
	}
	rec, err := readRecord(s.path(id))
	if errors.Is(err, fs.ErrNotExist) {
		return record{}, errNoProposal()
	}
	if err != nil || rec.ID != id {
		return record{}, s.internal("read the proposal", fmt.Errorf("%s is not readable: %v", id, err))
	}
	return rec, nil
}

func readRecord(path string) (record, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return record{}, err
	}
	if err := formatnum.CheckJSONMissing(path, "schema", data, 1, recordSchema, 1, 2, 3, 4, 5); err != nil {
		return record{}, err
	}
	var r record
	if err := DecodeStrict(data, &r); err != nil {
		return record{}, err
	}
	switch r.State {
	case control.ProposalOpen, control.ProposalWithdrawn, control.ProposalRejected, control.ProposalApproving,
		control.ProposalApplied, control.ProposalFailed:
		return r, nil
	}
	return record{}, errors.New("unknown state")
}

// load reads every proposal; a file that cannot be read is logged, skipped and named in the second result.
func (s *Store) load() ([]record, []control.UnreadableInfo, error) {
	entries, err := os.ReadDir(s.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var all []record
	var bad []control.UnreadableInfo
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || !s.idRe.MatchString(id) {
			continue
		}
		r, err := readRecord(filepath.Join(s.dir, e.Name()))
		if err != nil || r.ID != id {
			s.log.Warn("proposals: skipped an unreadable file", "file", e.Name(), "error", err)
			path := filepath.Join(s.dir, e.Name())
			msg := path + ": the file cannot be read"
			if formatnum.Is(err) {
				msg = err.Error()
			}
			bad = append(bad, control.UnreadableInfo{File: path, Error: msg})
			continue
		}
		all = append(all, r)
	}
	return all, bad, nil
}

// prune removes the proposals that are no longer open and are old, and leftovers of interrupted writes, from the
// store, and returns the proposals that remain.
func (s *Store) prune(all []record) []record {
	if entries, err := os.ReadDir(s.dir); err == nil {
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".tmp-") {
				_ = os.Remove(filepath.Join(s.dir, e.Name()))
			}
		}
	}
	return slices.DeleteFunc(all, func(r record) bool {
		if s.stateOf(r) == control.ProposalOpen || !s.now().After(r.Submitted.Add(keep)) {
			return false
		}
		return os.Remove(s.path(r.ID)) == nil
	})
}

func (s *Store) save(r record) error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(s.dir, 0o700); err != nil {
		return err
	}
	if old, err := os.ReadFile(s.path(r.ID)); err == nil {
		if err := formatnum.CheckJSONMissing(s.path(r.ID), "schema", old, 1, recordSchema, 1, 2, 3, 4, 5); err != nil {
			return err
		}
	}
	r.Schema = schemaOf(r)
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.dir, ".tmp-"+r.ID)
	_ = os.Remove(tmp)
	if err := configfile.WriteNewPrivateFile(tmp, data); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path(r.ID)); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// schemaOf is the oldest format that holds r.
func schemaOf(r record) int {
	var c control.ProposalStationProfile
	switch {
	case r.Origin != "":
		return recordSchema
	case r.Kind == control.ProposalKindStationProfile && json.Unmarshal(r.Content, &c) == nil && c.Order != "":
		return 5
	case r.Outcome != nil:
		return 4
	}
	return 3
}

func (s *Store) newID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return s.prefix + hex.EncodeToString(b[:]), nil
}

// userName resolves uid in the passwd file of the access check, never through NSS; an unknown user is named by
// its number.
func (s *Store) userName(uid uint32) string {
	if data, err := os.ReadFile(s.passwd); err == nil {
		want := strconv.FormatUint(uint64(uid), 10)
		for _, line := range strings.Split(string(data), "\n") {
			if f := strings.Split(line, ":"); len(f) >= 4 && f[2] == want && f[0] != "" {
				return Printable(f[0])
			}
		}
	}
	return "uid-" + strconv.FormatUint(uint64(uid), 10)
}
