// Package ownstation is the control station of a person on the own computer, without root and without a service. Its
// keys, pairings and kept backup keys lie in one vault below the home folder, which the person opens with a passphrase.
// What the coupled hosts answer stays in memory. Several processes may have the same station open at once.
package ownstation

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/castrowithcee/qatlas-kit/vault"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/hostwatch"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/station"
)

const (
	recoveryKeyFile = "key.recovery"
	// closeWait is how long Close waits for work on the network that was cancelled to keep what it learned. A round that
	// waits for another process has nothing to keep.
	closeWait = 5 * time.Second
)

// ErrRemains is a Create in a folder where a vault lost the key file of its passphrase. Creating would overwrite it.
var ErrRemains = errors.New("the folder holds a vault without its file key.passphrase; put that file back, or move the folder away to start afresh")

// Options configure a station.
type Options struct {
	// Dir is the folder of the station, as DefaultDir returns it.
	Dir string
	// Log receives what goes wrong while the hosts are asked, never a secret. Nil discards it.
	Log *slog.Logger

	// now, newTick and workFactor are set by tests.
	now        func() time.Time
	newTick    func(time.Duration) (<-chan time.Time, func())
	workFactor int
}

// Station is the own control station. It starts locked. The errors of its vault are those of the package vault of the
// kit, such as vault.ErrWrongPassphrase.
type Station struct {
	v      *vault.Vault
	core   *station.Station
	cancel context.CancelFunc
	wait   func()
}

// DefaultDir is where the station lies on every system: control, next to the preferences of the terminal interface.
func DefaultDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".qatlas", "qhost", "control"), nil
}

func vaultOptions(dir string, workFactor int) vault.Options {
	return vault.Options{
		Dir: dir,
		Files: vault.Files{Key: "key.passphrase", RecoveryKey: recoveryKeyFile, Bridge: "key.bridge", PreviousKey: "key.previous",
			Recipient: "recipient", Document: "document", Pending: "pending", Lock: "document.lock"},
		Schemas:    []int{documentSchema},
		WorkFactor: workFactor,
	}
}

// New returns the station in o.Dir, which need not exist, and writes nothing. Its work on the network ends with ctx or
// with Close, which the caller calls in the end.
func New(ctx context.Context, o Options) (*Station, error) {
	v, err := vault.New(vaultOptions(o.Dir, o.workFactor))
	if err != nil {
		return nil, err
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.now == nil {
		o.now = time.Now
	}
	if o.newTick == nil {
		o.newTick = func(d time.Duration) (<-chan time.Time, func()) { t := time.NewTicker(d); return t.C, t.Stop }
	}
	lock := &folderLock{path: filepath.Join(o.Dir, lockFile)}
	s := &Station{v: v}
	s.core = &station.Station{Now: o.now, Internal: internalError, Hosts: &hostwatch.Watch{Files: &documents{v: v, lock: lock}, AreaOn: s.open,
		Log: o.Log, NewTick: o.newTick, KeyMu: lock, Swapped: func(pairings.Pairing, time.Time) {}}}
	ctx, s.cancel = context.WithCancel(ctx)
	s.wait = s.core.Hosts.Attach(ctx)
	return s, nil
}

// internalError names the cause, since the person who reads it has no log of a service. No error of this package holds a
// secret.
func internalError(what string, err error) error {
	return control.NewError(control.CodeInternal, what+": "+err.Error())
}

// State is vault.StateAbsent before Create, else vault.StateLocked or vault.StateUnlocked.
func (s *Station) State() (vault.State, error) { return s.v.State() }

func (s *Station) open() bool {
	state, err := s.v.State()
	return err == nil && state == vault.StateUnlocked
}

// Create makes the station with passphrase, opens it and returns its recovery key, which nothing shows again.
func (s *Station) Create(passphrase string) (recoveryKey string, err error) {
	state, err := s.v.State()
	if err != nil {
		return "", err
	}
	if state != vault.StateAbsent {
		return "", vault.ErrExists
	}
	// The recovery key comes after the key of the passphrase, so an interrupted Create never leaves it alone.
	if _, err := os.Lstat(filepath.Join(s.v.Dir(), recoveryKeyFile)); !errors.Is(err, fs.ErrNotExist) {
		return "", errors.Join(ErrRemains, err)
	}
	empty, err := encode(document{Schema: documentSchema})
	if err != nil {
		return "", err
	}
	if err := s.v.Create(passphrase, empty); err != nil {
		return "", err
	}
	if recoveryKey, err = s.v.NewRecoveryKey(); err == nil {
		err = syncDir(s.v.Dir())
	}
	if err != nil {
		return "", fmt.Errorf("the control station was made, but without a recovery key: %w", err)
	}
	return recoveryKey, nil
}

// Unlock opens the station and always checks passphrase.
func (s *Station) Unlock(passphrase string) error {
	_, err := s.v.UnlockVerified(passphrase)
	return err
}

// ChangePassphrase replaces the passphrase; the recovery key stays valid.
func (s *Station) ChangePassphrase(current, next string) error {
	return s.changed(s.v.ChangePassphrase(current, next))
}

// ResetPassphrase replaces a forgotten passphrase with the recovery key, which stays valid.
func (s *Station) ResetPassphrase(recoveryKey, next string) error {
	return s.changed(s.v.ResetPassphrase(recoveryKey, next))
}

func (s *Station) changed(err error) error {
	if err != nil {
		return err
	}
	return syncDir(s.v.Dir())
}

// Lock forgets the key and the content of the vault.
func (s *Station) Lock() { s.v.Forget() }

// Core returns what the station does with its hosts, vault.ErrLocked while it is locked and vault.ErrAbsent before Create.
func (s *Station) Core() (*station.Station, error) {
	switch state, err := s.v.State(); {
	case err != nil:
		return nil, err
	case state == vault.StateAbsent:
		return nil, vault.ErrAbsent
	case state != vault.StateUnlocked:
		return nil, vault.ErrLocked
	}
	return s.core, nil
}

// Poll asks the coupled hosts in rounds from now on, while the station is open. Without it they are asked on demand only.
func (s *Station) Poll() { s.core.Hosts.Poll() }

// Close ends the work on the network and locks the station.
func (s *Station) Close() {
	s.cancel()
	done := make(chan struct{})
	go func() { s.wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(closeWait):
	}
	s.Lock()
}

// EnsureRecoveryKey makes the recovery key of an open station that has none, since Create ended before it did, and
// returns it once. It returns nothing for a station that has one.
func (s *Station) EnsureRecoveryKey() (recoveryKey string, err error) {
	if !s.open() {
		return "", vault.ErrLocked
	}
	if _, err := os.Lstat(filepath.Join(s.v.Dir(), recoveryKeyFile)); !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if recoveryKey, err = s.v.NewRecoveryKey(); err == nil {
		err = syncDir(s.v.Dir())
	}
	return recoveryKey, err
}

// Exists says dir holds a station, of which a part may be missing, and writes nothing.
func Exists(dir string) (bool, error) {
	v, err := vault.New(vaultOptions(dir, 0))
	if err != nil {
		return false, err
	}
	state, err := v.State()
	return state != vault.StateAbsent, err
}
