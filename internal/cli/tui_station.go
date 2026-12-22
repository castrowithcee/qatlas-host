package cli

import (
	"os"

	"github.com/castrowithcee/qatlas-kit/cli"
	"github.com/castrowithcee/qatlas-kit/output"

	"github.com/castrowithcee/qatlas-host/internal/controlcli"
	"github.com/castrowithcee/qatlas-host/internal/ownstation"
	"github.com/castrowithcee/qatlas-host/internal/stationtui"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

// runStationTUI shows the interface of the own control station of a person; tests replace it.
var runStationTUI = stationtui.Run

// openStationInterface shows that interface to a person who is not root on a computer without a service of qhost. host
// says to go on with the interface of the host: it is set up here, or the person chose to administer this computer.
func openStationInterface(in, out *os.File) (host bool, err error) {
	if tuiEuid() == 0 || callerAgent() || controlcli.HostFacts(controlAreaFile).HasService() || deployPresent() {
		return true, nil
	}
	dir := controlOwnDir
	if dir == "" {
		if dir, err = ownstation.DefaultDir(); err != nil {
			return true, nil // no home folder, so there is no place for a station
		}
	}
	schema, err := tui.PrefsSchema()
	if err == nil {
		var device tui.Options // the file of preferences is the one of the interface of a host, read and kept as a whole
		loadPrefs(&device, schema)
		host, err = runStationTUI(stationtui.Options{In: in, Out: out, Dir: dir, Version: version, OffersHost: true,
			Prefs: device.Prefs, PrefsWarnings: device.PrefsWarnings, SavePrefs: device.SavePrefs})
	}
	if err != nil {
		return false, &cli.Failure{Code: output.CodeRuntime, Message: "the interface of your own control station failed: " + err.Error(),
			NextStep: "Check the folder " + dir + " and its rights, then run 'qhost' again, or use the commands of 'qhost control'.", Cause: err}
	}
	return host, nil
}
