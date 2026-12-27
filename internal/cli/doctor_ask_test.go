package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/ptytest"

	"github.com/castrowithcee/qatlas-host/internal/testwait"
)

const doctorChild = "QHOST_CLI_DOCTOR_CHILD"

// TestDoctorChild is the child of the terminal test below: the doctor on a host with one repairable finding.
func TestDoctorChild(t *testing.T) {
	if os.Getenv(doctorChild) != "1" {
		t.Skip("runs only as the child of the terminal test")
	}
	t.Run("run", func(t *testing.T) {
		_, made := useFixableHost(t)
		code := Run([]string{"doctor"}, os.Stdout, os.Stderr)
		fmt.Printf("\nend code=%d made=%d\n", code, *made)
	})
}

func TestDoctorAtATerminalAsksAndRepairsOnlyAfterAYes(t *testing.T) {
	for answer, want := range map[string]string{"y\r": "end code=0 made=1", "n\r": "end code=3 made=0"} {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		term, err := ptytest.Start(ptytest.Command{Path: exe, Args: []string{"-test.run=^TestDoctorChild$"},
			Env: []string{doctorChild + "=1", "TERM=xterm-256color", "HOME=" + t.TempDir()}, Size: ptytest.Size{Columns: 160, Rows: 50}})
		if errors.Is(err, errors.ErrUnsupported) {
			t.Skip(err)
		}
		if err != nil {
			t.Fatal(err)
		}
		defer term.Close()
		if err := term.WaitForText(testwait.Scale(10*time.Second), "of the repair plan above?"); err != nil {
			t.Fatalf("%v\n%q", err, term.Output())
		}
		if _, err := term.Write([]byte(answer)); err != nil {
			t.Fatal(err)
		}
		if err := term.WaitForText(testwait.Scale(10*time.Second), want); err != nil {
			t.Fatalf("answer %q: %v\n%q", answer, err, term.Output())
		}
		if _, err := term.Wait(testwait.Scale(10 * time.Second)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDoctorWithoutRootRepairsNothingAndNamesSudo(t *testing.T) {
	useHealthyHost(t, false)
	dir := filepath.Join(doctorEnv(nil).Root, "run", "qhost")
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := run(t, "doctor", "--confirm")
	if info, err := os.Stat(dir); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("the folder was changed: %v %v", info, err)
	}
	if code != 3 || !strings.Contains(stderr, "Not run without root, repair with: sudo qhost doctor --confirm host-run-dir") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}

// No help text and no next step of a finding may name the removed option of the doctor. All of them are literals of
// the sources, so the sources, the recorded screens and the scripts are searched.
func TestNothingNamesTheRemovedRepairOption(t *testing.T) {
	option := "--" + "fix"
	err := filepath.WalkDir(filepath.Join("..", ".."), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			if err == nil && d.Name() == ".git" {
				return fs.SkipDir
			}
			return err
		}
		switch filepath.Ext(path) {
		case ".go", ".golden", ".sh", ".md", ".1":
		default:
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), option) {
			t.Errorf("%s names %s", path, option)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
