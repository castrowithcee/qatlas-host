package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-kit/localipc"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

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
	station := control.StationEndpoint()
	station.Dir = filepath.Join(dir, "absent")
	stationEndpoint = func() localipc.ServiceEndpoint { return station }
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
