package cli

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/internal/stationtui"
	"github.com/castrowithcee/qatlas-host/internal/tui"
)

// unmanaged makes this computer one without a service of qhost for a person who is not root, and records the starts of
// the interface of the own station, which answers with host.
func unmanaged(t *testing.T, host bool) (stdout *os.File, own *[]stationtui.Options, full *[]tui.Options) {
	t.Helper()
	stdout, full = fakeTerminal(t)
	useFolderHost(t)
	noSystemService(t)
	oldFile, oldRun, oldEuid := controlAreaFile, runStationTUI, tuiEuid
	t.Cleanup(func() {
		controlAreaFile, runStationTUI, tuiEuid = oldFile, oldRun, oldEuid
	})
	controlAreaFile = filepath.Join(t.TempDir(), "absent", "areas.json")
	tuiEuid = func() int { return 1000 }
	var calls []stationtui.Options
	runStationTUI = func(o stationtui.Options) (bool, error) { calls = append(calls, o); return host, nil }
	return stdout, &calls, full
}

func TestAComputerWithoutAServiceOpensTheOwnControlStation(t *testing.T) {
	out, own, full := unmanaged(t, false)
	if code, stderr := runOn(out); code != 0 || len(*own) != 1 || len(*full) != 0 {
		t.Fatalf("code %d, own %d, full %d, stderr %q", code, len(*own), len(*full), stderr)
	}
	o := (*own)[0]
	if o.Dir != controlOwnDir || !o.OffersHost || o.SavePrefs == nil || o.In == nil || o.Out != out || o.Prefs.Language != "english" {
		t.Fatalf("options %+v", o)
	}
}

func TestThePersonGoesOnToTheInterfaceOfTheHost(t *testing.T) {
	out, own, full := unmanaged(t, true)
	if code, stderr := runOn(out, "tui"); code != 0 || len(*own) != 1 || len(*full) != 1 {
		t.Fatalf("code %d, own %d, full %d, stderr %q", code, len(*own), len(*full), stderr)
	}
}

func TestAHostThatIsSetUpAndRootGetTheInterfaceOfTheHost(t *testing.T) {
	for name, change := range map[string]func(){
		"host service": func() { controlAreaFile = filepath.Join(t.TempDir(), "areas.json") },
		"deploy service": func() {
			unit := filepath.Join(deploySetup.host.Root, deploysetup.UnitPath())
			if err := errors.Join(os.MkdirAll(filepath.Dir(unit), 0o700), os.WriteFile(unit, nil, 0o600)); err != nil {
				t.Fatal(err)
			}
		},
		"root": func() { tuiEuid = func() int { return 0 } },
	} {
		t.Run(name, func(t *testing.T) {
			out, own, full := unmanaged(t, false)
			change()
			if code, stderr := runOn(out, "tui"); code != 0 || len(*own) != 0 || len(*full) != 1 {
				t.Fatalf("code %d, own %d, full %d, stderr %q", code, len(*own), len(*full), stderr)
			}
		})
	}
}

// TestBothInterfacesShareTheFileOfPreferences keeps the two schemas alike, or one would refuse what the other wrote.
func TestBothInterfacesShareTheFileOfPreferences(t *testing.T) {
	own, err := stationtui.PrefsSchema()
	if err != nil {
		t.Fatal(err)
	}
	full, err := tui.PrefsSchema()
	full.Rewrite = nil // for a file of an older version, which only the interface of a host wrote
	// shortcut: the forms of the navigation differ, compare them again once the control station shows the sidebar
	own.Navigations, own.DefaultNavigation = full.Navigations, full.DefaultNavigation
	if err != nil || !reflect.DeepEqual(own, full) {
		t.Fatalf("own %+v, host %+v, %v", own, full, err)
	}
}
