package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-kit/localipc"

	"github.com/castrowithcee/qatlas-host/internal/clitext"
	"github.com/castrowithcee/qatlas-host/internal/clitext/asktest"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
)

// realTerminal is the terminal as the program uses it.
var realTerminal clitext.AskTerminal

// TestMain points the host channel to an empty folder and the channel of the control stations to a missing one, so
// that a local change reported by a test never reaches a host service that runs on the machine.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "qhost-cli-test-")
	if err != nil {
		panic(err)
	}
	ep := control.HostEndpoint()
	ep.Dir = dir
	hostEndpoint = func() localipc.ServiceEndpoint { return ep }
	stationEndpoint = func(a control.StationAccount) localipc.ServiceEndpoint {
		station := a.Endpoint()
		station.Dir = filepath.Join(dir, "absent-"+a.Role)
		return station
	}
	// The control station of the host service answers every test of its commands; the own one never lies in a real home.
	controlAreaFile = filepath.Join(dir, "areas.json")
	if err := os.WriteFile(controlAreaFile, []byte(`{"schema":1,"areas":{"control":true}}`), 0o600); err != nil {
		panic(err)
	}
	controlOwnDir = filepath.Join(dir, "own-control")
	// No test reads or writes the progress of a guided restore of the machine.
	guidedDir = filepath.Join(dir, "guided", "restore-host")
	guidedMarker = filepath.Join(dir, "guided", "restore-pending")
	// No test makes a real account; one that needs the setup sets its own host.
	controlSetup.Run = func(context.Context, string, ...string) error { return errors.New("no account tools in tests") }
	// No test reaches the real systemd; a test that checks the commands sets its own runner.
	deploySetup.host.Run = func(context.Context, string, ...string) error { return nil }
	// Changes as root are planned on a host without firewall, never on the firewall of the machine.
	changeEnv.registry = func() *hostchange.Registry {
		return hostchange.DefaultWithFirewall(hostchange.FirewallHost{Env: hostfirewall.Env{FS: fstest.MapFS{}}})
	}
	// Nobody is asked, also where the tests run in a terminal; a test of the question sets its own answers.
	realTerminal = clitext.Terminal
	asktest.Nobody()
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
