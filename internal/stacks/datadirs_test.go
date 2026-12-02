package stacks

import (
	"errors"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const mountsCompose = "services:\n  app:\n    image: registry.example.test/demo/app:${DEMO_VERSION}\n    volumes:\n" +
	"      - ./data:/var/data\n      - ./local-files:/srv/files\n      - ./site:/srv/site\n      - ./conf:/etc/app:ro\n" +
	"      - ./acme.json:/acme.json\n      - ./static.conf:/static.conf:ro\n"

// gitStack writes the files of a stack into a git repository at its root, stages the paths in tracked and
// loads the stack.
func gitStack(t *testing.T, files map[string]string, tracked ...string) Stack {
	t.Helper()
	root := t.TempDir()
	writeStack(t, root, "demo-stack", files)
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	for _, args := range [][]string{{"init", "-q"}, append([]string{"add", "--"}, tracked...)} {
		cmd := exec.Command("git", args...)
		cmd.Dir = filepath.Join(root, "demo-stack")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	s, ok := load(t, root)["demo-stack"]
	if !ok {
		t.Fatal("stack not detected")
	}
	return s
}

func mountFiles() map[string]string {
	return map[string]string{
		"compose.yaml": mountsCompose, "data/a": "x", "local-files/b": "x", "site/index.html": "x", "conf/app.conf": "x",
		"acme.json": "{}", "static.conf": "x",
	}
}

func TestDataDirsAreUntrackedMountedFolders(t *testing.T) {
	s := gitStack(t, mountFiles(), "site")
	if got, want := s.DataMounts(), []string{"data", "local-files", "site"}; !slices.Equal(got, want) {
		t.Fatalf("data mounts = %v, want %v", got, want)
	}
	if got, want := s.WritableFileMounts(), []string{"acme.json"}; !slices.Equal(got, want) {
		t.Fatalf("writable files = %v, want %v", got, want)
	}
	// site holds a tracked file, so a restore would delete versioned content: it is no data folder.
	if got, want := s.DataDirs(), []string{"data", "local-files"}; !slices.Equal(got, want) {
		t.Fatalf("data dirs = %v, want %v", got, want)
	}
	for rel, want := range map[string]bool{"data": true, "data/db": true, "local-files/x": true, "site": false, "conf": false, "acme.json": false, "other": false} {
		if got := s.InDataDir(rel); got != want {
			t.Errorf("InDataDir(%q) = %v, want %v", rel, got, want)
		}
	}
}

func TestDefaultBackupSavesAllDataDirs(t *testing.T) {
	s := gitStack(t, mountFiles(), "site")
	if p := EffectiveBackup(s, false); p.Source != BackupDefault || !slices.Equal(p.Rules.Paths, []string{"data", "local-files"}) {
		t.Fatalf("plan = %+v", p)
	}
	// A folder that is gone now stays in the restore rules, so an older backup of it can still be restored.
	if err := exec.Command("rm", "-rf", filepath.Join(s.Dir, "local-files")).Run(); err != nil {
		t.Fatal(err)
	}
	if p := EffectiveBackup(s, false); !slices.Equal(p.Rules.Paths, []string{"data"}) {
		t.Fatalf("plan = %+v", p)
	}
	if r := RestoreBackup(s); !slices.Equal(r.Paths, []string{"data", "local-files"}) {
		t.Fatalf("restore rules = %+v", r)
	}
}

func TestSettingsRefuseBackupPathOutsideDataDirs(t *testing.T) {
	s := gitStack(t, mountFiles(), "site")
	for path, ok := range map[string]bool{"local-files": true, "local-files/sub": true, "data/db": true, "site": false, "conf": false, "other": false} {
		rules, err := ParseSettings([]byte(`{"version": 1, "backup": {"paths": ["` + path + `"]}}`))
		if err != nil {
			t.Fatal(err)
		}
		root := filepath.Dir(s.Dir)
		with, found := WithSettings(root, s.Folder, rules)
		if !found {
			t.Fatal("stack not found")
		}
		switch {
		case ok && with.Err != nil:
			t.Errorf("%s: %v", path, with.Err)
		case !ok && (with.Err == nil || !IsSettingsError(with.Err) || !strings.Contains(with.Err.Error(), "not a data folder")):
			t.Errorf("%s: err = %v", path, with.Err)
		}
	}
}

func TestHostMountsLeaveReadOnlyReferencedConfigurationToTheRepository(t *testing.T) {
	s := gitStack(t, mountFiles())
	if got, want := s.HostMounts(), []string{"acme.json", "data", "local-files", "site"}; !slices.Equal(got, want) {
		t.Fatalf("host mounts = %v, want %v", got, want)
	}
	s.Err = errors.New("unreadable")
	if got := s.HostMounts(); !slices.Equal(got, s.BindMounts) {
		t.Fatalf("host mounts of an unreadable stack = %v, want all", got)
	}
}
