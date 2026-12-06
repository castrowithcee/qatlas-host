package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// useAreas points the choices at a folder of the test and sets who runs the command.
func useAreas(t *testing.T, euid int) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "etc")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "areas.json")
	oldFile, oldEuid := areaFile, areaEuid
	areaFile, areaEuid = func() string { return file }, func() int { return euid }
	t.Cleanup(func() { areaFile, areaEuid = oldFile, oldEuid })
	return file
}

func areaOut(t *testing.T, args ...string) map[string]any {
	t.Helper()
	code, out, stderr := run(t, append([]string{"area"}, append(args, "--output", "json")...)...)
	if code != 0 {
		t.Fatalf("%v: %d %s", args, code, stderr)
	}
	return objectOf(t, out)
}

func TestAreaDefaultFollowsTheInstanceAndShowsTheSetupWhenOnWithoutService(t *testing.T) {
	file := useAreas(t, 1000)
	useHostRoot(t, 1000)
	got := areaOut(t, "show")
	if got["deploy"] != "off" || got["deploy_source"] != "default" || got["file"] != file || got["next_step"] != nil {
		t.Fatalf("without service: %v", got)
	}
	useAreas(t, 0)
	if got := areaOut(t, "on", "deploy"); got["deploy"] != "on" || got["deploy_source"] != "file" || got["next_step"] != "sudo qhost deploy-service setup" {
		t.Fatalf("on without service: %v", got)
	}
}

func TestAreaSwitchNeedsRootAndWritesNothingWithout(t *testing.T) {
	file := useAreas(t, 1000)
	if code, _, stderr := run(t, "area", "off", "deploy"); code == 0 || !strings.Contains(stderr, "sudo") {
		t.Fatalf("non-root: %d %s", code, stderr)
	}
	if _, err := os.Stat(file); err == nil {
		t.Fatal("a file was written without root")
	}
	if code, _, _ := run(t, "area", "off", "other"); code == 0 {
		t.Fatal("an unknown area was accepted")
	}
}

func TestAreaOffHidesOnlyAndLeavesTheServiceAlone(t *testing.T) {
	useAreas(t, 0)
	root, ran := useHostRoot(t, 0)
	unit := filepath.Join(root, "usr/local/lib/systemd/system/qhost-deploy.service")
	if err := os.MkdirAll(filepath.Dir(unit), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unit, []byte("[Unit]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := areaOut(t, "show"); got["deploy"] != "on" || got["deploy_source"] != "default" {
		t.Fatalf("with service: %v", got)
	}
	if got := areaOut(t, "off", "deploy"); got["deploy"] != "off" || got["deploy_source"] != "file" {
		t.Fatalf("off: %v", got)
	}
	if len(*ran) != 0 {
		t.Fatalf("a command ran: %q", *ran)
	}
	if b, err := os.ReadFile(unit); err != nil || string(b) != "[Unit]\n" {
		t.Fatalf("unit changed: %q %v", b, err)
	}
}

func TestAreaDamagedFileIsKeptAndShowFallsBackToTheDefault(t *testing.T) {
	file := useAreas(t, 0)
	useHostRoot(t, 0)
	if err := os.WriteFile(file, []byte(`{"schema":99,"areas":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := areaOut(t, "show"); got["deploy"] != "off" || got["warning"] == nil {
		t.Fatalf("show: %v", got)
	}
	if code, _, stderr := run(t, "area", "on", "deploy"); code == 0 || !strings.Contains(stderr, "was not changed") {
		t.Fatalf("on: %d %s", code, stderr)
	}
	if b, _ := os.ReadFile(file); string(b) != `{"schema":99,"areas":{}}` {
		t.Fatalf("file changed: %q", b)
	}
}
