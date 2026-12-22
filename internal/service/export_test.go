package service

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/registrylogin"
	"github.com/castrowithcee/qatlas-host/internal/stationgate"
)

// Test hooks for the pure parts of the registry login lookup.
var (
	RegistryCredentialName = registrylogin.Name
	ParseRegistryLogin     = registrylogin.Parse
)

// RegistryCredentialFrom exposes the lookup the update check uses, to show it resolves through registrylogin.
var RegistryCredentialFrom = registryCredentialFrom

// SeeRegistry makes Run hand its registry to f once every command is registered.
func SeeRegistry(cfg *Config, f func(*control.Registry)) { cfg.registryHook = f }

// StationsIn makes the service read the key files of the control stations below homes, by role, as files of owner.
func StationsIn(cfg *Config, homes map[string]string, owner uint32) {
	cfg.stationHomes, cfg.stationOwner = homes, owner
}

// StationGate changes the check of the orders of the control stations.
func StationGate(cfg *Config, f func(*stationgate.Gate)) { cfg.stationGate = f }

// SeeStackChecks makes Run tell passed the clock time each pass of the regular registry check began at, once
// the check waits for its next pass, and returns its CheckStack for use once Run has started.
func SeeStackChecks(cfg *Config, passed func(time.Time)) func(ctx context.Context, name string) {
	var p atomic.Pointer[pollService]
	cfg.pollHook = func(s *pollService) {
		s.passed = passed
		p.Store(s)
	}
	return func(ctx context.Context, name string) { p.Load().CheckStack(ctx, name) }
}

// FirstChecksIdle returns the option that makes Run hand over its check after the first run of a stack, and the
// function that tells whether every such check has ended or waits for a repeat.
func FirstChecksIdle() (opt func(*Config), idle func() bool) {
	var f atomic.Pointer[firstCheck]
	opt = func(c *Config) { c.firstHook = func(fc *firstCheck) { f.Store(fc) } }
	return opt, func() bool { fc := f.Load(); return fc == nil || fc.idle() }
}

// RunAsRoot makes the service judge write access as the root service of the system engine for one test.
func RunAsRoot(t interface{ Cleanup(func()) }) {
	old := runsAsRoot
	runsAsRoot = func() bool { return true }
	t.Cleanup(func() { runsAsRoot = old })
}

// GitUnsafeAnswer exposes the answer to an error of an unsafe .git.
func GitUnsafeAnswer(err error) error { return gitUnsafeAnswer(err) }

// ChangesAnswer exposes the answer of the change commands.
func ChangesAnswer(err error) error { return changesAnswer(err) }

// SetWindowCheckTimeout bounds the registry check of the window to d until the returned function restores it.
func SetWindowCheckTimeout(d time.Duration) (restore func()) {
	old := windowCheckTimeout.Swap(int64(d))
	return func() { windowCheckTimeout.Store(old) }
}
