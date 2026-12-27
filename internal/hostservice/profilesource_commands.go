package hostservice

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
	"github.com/castrowithcee/qatlas-host/internal/host/auditlog"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/hostkey"
)

// minShortCommit is the number of digits a shortened commit has at least.
const minShortCommit = 7

// profileSourceSpecs are the commands of the profile source.
func (s *server) profileSourceSpecs() []commandSpec {
	return []commandSpec{
		{control.ProfileSourceCommand, auditlog.OperationProfileSourceRead, control.ClassRead, s.profileSourceRead},
		{control.ProfileSourceFileCommand, auditlog.OperationProfileSourceRead, control.ClassRead, s.profileSourceFile},
		{control.ProfileSourceProbeCommand, auditlog.OperationProfileSourceChange, control.ClassChange, s.profileSourceProbe},
		{control.ProfileSourceSetCommand, auditlog.OperationProfileSourceChange, control.ClassChange, s.profileSourceSet},
		{control.ProfileSourceRemoveCommand, auditlog.OperationProfileSourceChange, control.ClassChange, s.profileSourceRemove},
		{control.ProfileSourceFetchCommand, auditlog.OperationProfileSourceFetch, control.ClassChange, s.profileSourceFetch},
	}
}

func (s *server) profileSourceRead(c *call) (any, error) {
	if err := decodeArgs(c.args, &struct{}{}); err != nil {
		return nil, err
	}
	rec, ok, err := s.profiles.load()
	if err != nil {
		return nil, profileSourceError(err)
	}
	return s.profiles.result(rec, ok), nil
}

func (s *server) profileSourceSet(c *call) (any, error) {
	var a control.ProfileSourceSetArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	rec, err := s.profiles.set(s.profiles.life, a)
	if err != nil {
		return nil, err
	}
	return s.profiles.result(rec, true), nil
}

func (s *server) profileSourceRemove(c *call) (any, error) {
	if err := decodeArgs(c.args, &struct{}{}); err != nil {
		return nil, err
	}
	if err := s.profiles.remove(); err != nil {
		return nil, err
	}
	return s.profiles.result(profileSourceRecord{}, false), nil
}

func (s *server) profileSourceFetch(c *call) (any, error) {
	if err := decodeArgs(c.args, &struct{}{}); err != nil {
		return nil, err
	}
	p := s.profiles
	p.mu.Lock()
	defer p.mu.Unlock()
	rec, ok, err := p.load()
	if err == nil && !ok {
		return nil, errNoProfileSource
	}
	if err == nil {
		rec, err = p.fetch(p.life, rec)
	}
	if err != nil {
		return nil, profileSourceError(err)
	}
	return p.result(rec, true), nil
}

// profileSourceProbe answers the host key of the server of an SSH address next to the one that is confirmed.
func (s *server) profileSourceProbe(c *call) (any, error) {
	var a control.RepoProbeArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	host, port, err := gitrepo.SSHTarget(a.URL)
	if err != nil {
		return nil, control.NewError(control.CodeInvalid, gitrepo.ErrInvalidURL.Error())
	}
	key, err := s.profiles.probeHost(s.profiles.life, host, port)
	if err != nil {
		return nil, err
	}
	state, err := hostkey.Check(s.profiles.knownHosts(), host, port, key)
	if err != nil {
		return nil, err
	}
	res := control.RepoProbeResult{Host: host, Port: port, KeyType: key.Type, PublicKey: key.Authorized, Fingerprint: key.Fingerprint,
		Pinned: state == hostkey.Pinned, Changed: state == hostkey.Changed}
	if res.Changed {
		if pinned, err := hostkey.PinnedFingerprints(s.profiles.knownHosts(), host, port); err == nil && len(pinned) > 0 {
			res.PinnedFingerprint = pinned[0]
		}
	}
	return res, nil
}

// profileSourceFile answers a file exactly at the commit of the last state, and nothing when that is not the commit
// the caller was shown.
func (s *server) profileSourceFile(c *call) (any, error) {
	var a control.ProfileSourceFileArgs
	if err := decodeArgs(c.args, &a); err != nil {
		return nil, err
	}
	p := s.profiles
	rec, ok, err := p.load()
	switch {
	case err != nil:
		return nil, profileSourceError(err)
	case !ok:
		return nil, errNoProfileSource
	case a.Commit != "" && (len(a.Commit) < minShortCommit || !strings.HasPrefix(rec.Commit, a.Commit)):
		return nil, control.NewError(control.CodeHeadMoved, "the last state of the profile source is not the commit you named any more; look at the file again")
	}
	item, ok := findItem(rec.Files, a.Path)
	if !ok {
		return nil, control.NewError(control.CodeNotFound, "the last state of the profile source has no such file; 'qhost profile source status' lists the files")
	}
	res := control.ProfileSourceFileResult{Path: item.Path, Commit: rec.Commit, Fits: item.Fits, Problem: item.Problem}
	if !item.Fits {
		return res, nil
	}
	repo, err := p.repo(rec)
	if err == nil {
		var data []byte
		if data, err = repo.FileAt(p.life, rec.Commit, item.Path); err == nil && sha256Hex(data) == item.SHA256 {
			res.Content = string(data)
			return res, nil
		}
	}
	if err != nil {
		return nil, control.NewError(control.CodeRemote, "the file cannot be read: "+sourceFailure(err))
	}
	return nil, control.NewError(control.CodeRemote, "the repository does not hold the commit of the last state any more; fetch again with 'sudo qhost profile source fetch'")
}

func findItem(items []profileSourceItem, path string) (profileSourceItem, bool) {
	for _, f := range items {
		if f.Path == path {
			return f, true
		}
	}
	return profileSourceItem{}, false
}

// result is the answer about the source, with the comparison of the layers as they are now.
func (p *profileSource) result(rec profileSourceRecord, set bool) control.ProfileSourceResult {
	res := control.ProfileSourceResult{Set: set, Source: rec.Source, Local: rec.Local, PublicKey: rec.PublicKey, HostKey: rec.HostKey,
		Commit: rec.Commit, FetchedAt: timeOrNil(rec.FetchedAt), CheckedAt: timeOrNil(rec.CheckedAt), Error: rec.Error,
		Files: []control.ProfileSourceFile{}, Skipped: rec.Skipped, Layers: []control.ProfileSourceLayer{}}
	for _, f := range rec.Files {
		res.Files = append(res.Files, control.ProfileSourceFile{Path: f.Path, Fits: f.Fits, Problem: f.Problem})
	}
	for _, l := range profile.Layers {
		o, ok, err := profile.ReadOrigin(p.layerDir, l)
		switch {
		case err != nil:
			res.Layers = append(res.Layers, control.ProfileSourceLayer{Layer: string(l), State: control.ProfileLayerUnknown, Problem: maskText(err.Error())})
		case ok && o.Station == "":
			row := control.ProfileSourceLayer{Layer: string(l), Path: o.Path, Commit: o.Commit}
			row.State, row.Problem = p.compare(rec, l, o)
			res.Layers = append(res.Layers, row)
		}
	}
	return res
}

func timeOrNil(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// compare tells how the profile of a layer relates to its file in the last state. It compares the content, not the
// commits: most commits change other files.
func (p *profileSource) compare(rec profileSourceRecord, l profile.Layer, o profile.Origin) (state, problem string) {
	if rec.Source == "" {
		return control.ProfileLayerUnknown, "this host has no profile source"
	}
	if rec.Commit == "" {
		return control.ProfileLayerUnknown, "the profile source has not been read yet"
	}
	item, ok := findItem(rec.Files, o.Path)
	if !ok {
		if len(rec.Files) >= maxProfileFiles {
			return control.ProfileLayerUnknown, "the profile source has more files than are read"
		}
		return control.ProfileLayerGone, ""
	}
	data, err := readAtMost(filepath.Join(p.layerDir, l.File()), profile.MaxBytes)
	if err != nil {
		return control.ProfileLayerUnknown, "the profile of the layer cannot be read"
	}
	if sha256Hex(data) == item.SHA256 {
		return control.ProfileLayerCurrent, ""
	}
	return control.ProfileLayerNewer, item.Problem
}

func readAtMost(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, limit+1))
}
