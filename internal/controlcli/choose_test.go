package controlcli

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/spf13/cobra"

	"github.com/castrowithcee/qatlas-host/internal/clitext/asktest"
	"github.com/castrowithcee/qatlas-host/internal/ownstation"
)

var (
	madeOnce sync.Once
	madeDir  string
	// scratch holds what the tests of the package make once; TestMain removes it.
	scratch string
)

func TestMain(m *testing.M) {
	var err error
	if scratch, err = os.MkdirTemp("", "qhost-controlcli-test-"); err != nil {
		panic(err)
	}
	asktest.Nobody()
	code := m.Run()
	_ = os.RemoveAll(scratch)
	os.Exit(code)
}

// existingStation is a folder that holds a station, a copy of one that is made once, since making one takes a second.
func existingStation(t *testing.T) string {
	t.Helper()
	madeOnce.Do(func() {
		madeDir = filepath.Join(scratch, "control")
		s, err := ownstation.New(context.Background(), ownstation.Options{Dir: madeDir})
		if err == nil {
			_, err = s.Create(passphrase)
			s.Close()
		}
		if err != nil {
			panic(err)
		}
	})
	dir := filepath.Join(t.TempDir(), "control")
	if err := os.CopyFS(dir, os.DirFS(madeDir)); err != nil {
		t.Fatal(err)
	}
	// The vault reads private files only.
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.Chmod(path, 0o700)
		}
		return os.Chmod(path, 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestTheChoiceBetweenTheHostServiceAndTheOwnStation(t *testing.T) {
	service := newFake(false, nil)
	existing := existingStation(t)
	absent := filepath.Join(t.TempDir(), "none")
	for _, c := range []struct {
		name    string
		euid    int
		service bool
		on      bool
		onErr   error
		dir     string
		command string
		own     bool
	}{
		{name: "root works with the service", euid: 0, service: true, dir: existing, command: "hosts", own: false},
		{name: "no service on the machine", euid: 1000, service: false, dir: absent, command: "hosts", own: true},
		{name: "the area is on", euid: 1000, service: true, on: true, dir: existing, command: "hosts", own: false},
		{name: "the areas file is out of reach", euid: 1000, service: true, onErr: fs.ErrPermission, dir: absent, command: "hosts", own: true},
		{name: "another error reading the areas file", euid: 1000, service: true, onErr: errors.New("malformed"), dir: existing, command: "hosts", own: false},
		{name: "the area is off, no own station", euid: 1000, service: true, dir: absent, command: "hosts", own: false},
		{name: "the area is off, the first coupling", euid: 1000, service: true, dir: absent, command: "redeem", own: true},
		{name: "the area is off, the text of a new device", euid: 1000, service: true, dir: absent, command: "device request", own: true},
		{name: "the area is off, an own station exists", euid: 1000, service: true, dir: existing, command: "hosts", own: true},
	} {
		env := Env{Service: service, Dir: c.dir, Facts: Facts{Euid: func() int { return c.euid }, HasService: func() bool { return c.service },
			ControlOn: func() (bool, error) { return c.on, c.onErr }}}
		cmd := &cobra.Command{}
		var note strings.Builder
		cmd.SetErr(&note)
		b, err := env.choose(cmd, c.command)
		if err != nil || b.Own() != c.own {
			t.Errorf("%s: own = %v, %v", c.name, b != nil && b.Own(), err)
		}
		// The own station is named on standard error, the service only when the user has an own station that stays unused.
		if c.own != strings.Contains(note.String(), "Your own control station answers") ||
			(!c.own && c.dir == existing && c.euid != 0) != strings.Contains(note.String(), "stays unused") {
			t.Errorf("%s: note %q", c.name, note.String())
		}
	}
}

func TestWithoutAHostServiceTheOwnStationAnswersAndRootIsRefused(t *testing.T) {
	env := Env{Dir: filepath.Join(t.TempDir(), "none"), Facts: Facts{Euid: func() int { return 1000 }}}
	if b, err := env.choose(&cobra.Command{}, "hosts"); err != nil || !b.Own() {
		t.Fatalf("choice = %v, %v", b, err)
	}
	env.Facts.Euid = func() int { return 0 }
	if _, err := env.choose(&cobra.Command{}, "hosts"); err == nil || !strings.Contains(err.Error(), "does not run as root") {
		t.Fatalf("root: %v", err)
	}
}
