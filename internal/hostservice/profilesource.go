package hostservice

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/credentials"
	"github.com/castrowithcee/qatlas-host/internal/gitrepo"
	"github.com/castrowithcee/qatlas-host/internal/host/profile"
	"github.com/castrowithcee/qatlas-host/internal/hostkey"
	"github.com/castrowithcee/qatlas-host/internal/hostvault"
)

const (
	// profileFetchEvery is the time between two reads of the source, profileLookEvery the time between two looks at
	// whether one is due. The first read follows the first look, so it waits a moment for the network after a start.
	profileFetchEvery = time.Hour
	profileLookEvery  = time.Minute
)

// localSourceRe keeps a local source free of what a command line or a terminal would act on.
var localSourceRe = regexp.MustCompile(`^/[A-Za-z0-9_./@+-]+$`)

// profileSource is the one Git repository of the host that profiles are taken from. It only ever reads there, and
// nothing it reads has an effect by itself.
type profileSource struct {
	stateDir string
	// layerDir is the folder of the assigned profiles, which the service reads and never writes.
	layerDir string
	vault    *hostvault.Store
	git      profileGit
	probe    func(ctx context.Context, host, port string) (hostkey.Key, error)
	tick     func(time.Duration) (<-chan time.Time, func())
	now      func() time.Time
	log      *slog.Logger
	// life ends with the service, so that no request keeps a stopping service waiting for a Git server.
	life context.Context

	// mu lets one read or change of the source run at a time; it is held over network work. Reading the record needs
	// no lock, because the file is replaced as a whole.
	mu sync.Mutex
	// tried is set once this start of the service has read the source, checked is the commit whose files it read.
	tried   bool
	checked string
}

// startProfileSource starts the hourly read of the source, which does nothing while there is none. The returned
// function waits for its end with ctx.
func (s *server) startProfileSource(ctx context.Context, cfg Config, now func() time.Time) func() {
	p := &profileSource{stateDir: cfg.StateDir, layerDir: cfg.profileDir, vault: s.vault, git: cfg.profileGit, probe: cfg.profileProbe,
		tick: cmpTicker(cfg.profileTicker), now: now, log: s.log, life: ctx}
	if p.layerDir == "" {
		p.layerDir = profile.Dir
	}
	if p.git.open == nil {
		p.git = systemProfileGit
	}
	if p.probe == nil {
		p.probe = hostkey.Probe
	}
	s.profiles = p
	// An earlier run that ended during a fetch may have left the key in its file.
	p.removeKeyFile()
	done := make(chan struct{})
	go func() { defer close(done); p.run(ctx) }()
	return func() { <-done }
}

func (p *profileSource) run(ctx context.Context) {
	ticks, stop := p.tick(profileLookEvery)
	defer stop()
	warned := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticks:
			err := p.fetchDue(ctx)
			if err != nil && !warned {
				p.log.Warn("the profile source is not read", "error", err)
			}
			warned = err != nil
		}
	}
}

// fetchDue reads the source when the last read is an hour ago or none followed the start.
func (p *profileSource) fetchDue(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	rec, ok, err := p.load()
	if err != nil || !ok {
		return err
	}
	if since := p.now().Sub(rec.CheckedAt); p.tried && since >= 0 && since < profileFetchEvery {
		return nil
	}
	_, err = p.fetch(ctx, rec)
	return err
}

// fetch reads the source and stores the result: the new state, or the error next to the last good state. The error it
// returns is one of the record file. The caller holds mu.
func (p *profileSource) fetch(ctx context.Context, rec profileSourceRecord) (profileSourceRecord, error) {
	err := p.read(ctx, &rec)
	if ctx.Err() != nil {
		return rec, control.NewError(control.CodeStopping, "the host service is stopping")
	}
	p.tried = true
	rec.CheckedAt, rec.Error = p.now().UTC(), ""
	if err != nil {
		rec.Error = sourceFailure(err)
	} else {
		rec.FetchedAt = rec.CheckedAt
	}
	return rec, p.save(rec)
}

// set makes a.Source the source. Nothing is stored before the source, the confirmed host key and the credential store
// are checked. A source that is set again keeps its key and its last state.
func (p *profileSource) set(ctx context.Context, a control.ProfileSourceSetArgs) (profileSourceRecord, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	old, had, err := p.load()
	if err != nil {
		return old, profileSourceError(err)
	}
	rec := profileSourceRecord{Source: a.Source, Local: strings.HasPrefix(a.Source, "/")}
	again := had && old.Source == a.Source
	if again {
		rec = old
	}
	newKey := false
	if rec.Local {
		err = checkLocalSource(a)
		if err == nil && had && !old.Local {
			err = p.dropDeployKey()
		}
	} else {
		newKey, err = p.setRemote(ctx, &rec, a.Fingerprint, again)
	}
	if err != nil {
		return old, err
	}
	if err := p.save(rec); err != nil {
		return old, profileSourceError(err)
	}
	if rec.Local {
		p.dropFiles()
	}
	// A key made just now is not on the Git platform yet, so a read could only fail.
	if newKey {
		return rec, nil
	}
	rec, err = p.fetch(ctx, rec)
	return rec, profileSourceError(err)
}

func checkLocalSource(a control.ProfileSourceSetArgs) error {
	if a.Fingerprint != "" {
		return control.NewError(control.CodeInvalid, "a folder on this host has no host key to confirm")
	}
	if !localSourceRe.MatchString(a.Source) || filepath.Clean(a.Source) != a.Source {
		return control.NewError(control.CodeInvalid, "the folder must be an absolute, clean path of letters, digits and ._/@+-")
	}
	if err := localProblem(a.Source); err != nil {
		return control.NewError(control.CodeInvalid, err.Error())
	}
	return nil
}

// setRemote confirms the host key of the server, gives the source its deploy key and puts both into rec. A Git
// platform takes a deploy key for one repository only, so another address gets a new one; made says so.
func (p *profileSource) setRemote(ctx context.Context, rec *profileSourceRecord, fingerprint string, again bool) (made bool, err error) {
	host, port, err := gitrepo.SSHTarget(rec.Source)
	if err != nil {
		return false, control.NewError(control.CodeInvalid, gitrepo.ErrInvalidURL.Error()+", or the absolute path of a repository on this host")
	}
	hostKey, err := p.probeHost(ctx, host, port)
	if err != nil {
		return false, err
	}
	if hostKey.Fingerprint != fingerprint {
		return false, control.NewError(control.CodeHostKey, "the host key presented now is not the confirmed one; nothing was stored")
	}
	key, err := p.deployKey()
	if !again || errors.Is(err, credentials.ErrNotFound) {
		if err == nil || errors.Is(err, credentials.ErrNotFound) {
			key, err = p.makeDeployKey()
			made = true
		}
	}
	if err != nil {
		return false, p.keyFailure(err)
	}
	if rec.PublicKey, err = publicKeyLine(key); err != nil {
		return false, err
	}
	if err := os.MkdirAll(p.path(""), 0o700); err != nil {
		return false, err
	}
	// The file holds this one server, and a person confirmed the key just now, also where it replaces another.
	if err := os.Remove(p.knownHosts()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	rec.HostKey = hostKey.Fingerprint
	return made, hostkey.Pin(p.knownHosts(), host, port, hostKey)
}

func (p *profileSource) probeHost(ctx context.Context, host, port string) (hostkey.Key, error) {
	key, err := p.probe(ctx, host, port)
	if errors.Is(err, hostkey.ErrUnreachable) || errors.Is(err, hostkey.ErrNoHostKey) {
		return key, control.NewError(control.CodeRemote, fmt.Sprintf("%s (%s)", err, hostkey.Pattern(host, port)))
	}
	return key, err
}

// remove ends the source: its deploy key, its record and its copy. Profiles that layers have stay.
func (p *profileSource) remove() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	rec, ok, err := p.load()
	if err != nil {
		return profileSourceError(err)
	}
	if !ok {
		return errNoProfileSource
	}
	if !rec.Local {
		if err := p.dropDeployKey(); err != nil {
			return err
		}
	}
	if err := os.Remove(filepath.Join(p.stateDir, profileSourceFile)); err != nil {
		return profileSourceError(err)
	}
	p.dropFiles()
	return nil
}

// dropDeployKey removes the deploy key from the credential store; one that is not there counts as removed.
func (p *profileSource) dropDeployKey() error {
	if p.vault == nil {
		return errVaultOff
	}
	if err := p.vault.Delete(profileSourceKey); err != nil && !errors.Is(err, credentials.ErrNotFound) {
		return p.keyFailure(err)
	}
	return nil
}

func (p *profileSource) dropFiles() {
	p.checked = ""
	if err := os.RemoveAll(p.path("")); err != nil {
		p.log.Warn("the copy of the profile source cannot be removed", "error", err)
	}
}

func (p *profileSource) keyFailure(err error) error {
	var ce *control.Error
	switch {
	case errors.As(err, &ce):
		return ce
	case errors.Is(err, credentials.ErrLocked):
		return errVaultLocked
	}
	p.log.Error("the deploy key of the profile source cannot be stored or removed", "error", err)
	return control.NewError(control.CodeInternal, "the credential store of the host service failed; see the log of the host service")
}

var errNoProfileSource = control.NewError(control.CodeNoProfileSource, "this host has no profile source; set one with 'sudo qhost profile source set'")

// profileSourceError names the record file that cannot be used, so that a person can fix it; nil stays nil.
func profileSourceError(err error) error {
	var ce *control.Error
	if err == nil || errors.As(err, &ce) {
		return err
	}
	return control.NewError(control.CodeInternal, fmt.Sprintf("the file of the profile source cannot be used (%v). "+
		"Until it is fixed or moved aside, no profile source is read", err))
}
