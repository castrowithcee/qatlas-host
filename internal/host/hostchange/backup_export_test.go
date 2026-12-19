package hostchange

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// testTar builds a tar archive of regular files from name/content pairs; a name ending in "/" is a folder.
func testTar(t *testing.T, entries ...[2]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, e := range entries {
		h := &tar.Header{Name: e[0], Mode: 0o644, Typeflag: tar.TypeReg, Size: int64(len(e[1])), ModTime: time.Unix(1700000000, 0)}
		if strings.HasSuffix(e[0], "/") {
			h.Typeflag, h.Mode, h.Size = tar.TypeDir, 0o755, 0
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(e[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func exportPlan(t *testing.T, args ...string) Plan {
	t.Helper()
	restoreTargets(t)
	plan, err := planBackupExport(args, nil)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func TestExportPlanNamesTheToolTheFileAndTheOwner(t *testing.T) {
	dir := t.TempDir()
	plan := exportPlan(t, "disk", "0123abcd", filepath.Join(dir, "out.zip"), "/srv/app")
	line := plan.Commands[0].Display()
	for _, want := range []string{builtinPrefix + stepBackupExport, exportUIDPreview, exportNative, filepath.Join(dir, "out.zip"), "systemd-run", "dump --archive zip 0123abcd /srv/app"} {
		if !strings.Contains(line, want) {
			t.Errorf("the command lacks %q: %s", want, line)
		}
	}
	for _, want := range []string{"0600", "never overwritten", "secrets of the host", "/srv/app"} {
		if !strings.Contains(plan.Sentence, want) {
			t.Errorf("the sentence lacks %q: %s", want, plan.Sentence)
		}
	}
	resolved, err := plan.Resolve(withActor(context.Background(), 1000))
	if err != nil || !strings.Contains(resolved[0].Display(), " uid=1000 ") || strings.Contains(resolved[0].Display(), "SUDO_UID") {
		t.Errorf("the owner is not the admin behind sudo: %v %v", resolved, err)
	}
	if plan.NotReversible == "" {
		t.Error("claims to be reversible")
	}
}

func TestExportOfBorgAsZipMakesTheZipItself(t *testing.T) {
	plan := exportPlan(t, "vault", "qhost-2030-01-01", filepath.Join(t.TempDir(), "out.zip"))
	line := plan.Commands[0].Display()
	if !strings.Contains(line, exportTarToZip) || !strings.Contains(line, "export-tar ::qhost-2030-01-01 -") || strings.Contains(line, "zip ::") {
		t.Errorf("%s", line)
	}
	tarPlan := exportPlan(t, "vault", "qhost-2030-01-01", filepath.Join(t.TempDir(), "out.tar"))
	if !strings.Contains(tarPlan.Commands[0].Display(), exportTarToTar) {
		t.Errorf("%s", tarPlan.Commands[0].Display())
	}
}

func TestExportRefusesFilesThatAreNotPlainNewPaths(t *testing.T) {
	restoreTargets(t)
	for name, args := range map[string][]string{
		"no suffix":     {"disk", "0123abcd", "/srv/out"},
		"gz":            {"disk", "0123abcd", "/srv/out.tar.gz"},
		"relative":      {"disk", "0123abcd", "out.tar"},
		"dotdot":        {"disk", "0123abcd", "/srv/../out.tar"},
		"private area":  {"disk", "0123abcd", RestoreStage + "/out.tar"},
		"journal":       {"disk", "0123abcd", "/var/lib/qhost-host/journal/out.tar"},
		"too many":      {"disk", "0123abcd", "/srv/out.tar", "/etc", "/more"},
		"no file":       {"disk", "0123abcd"},
		"wildcard path": {"disk", "0123abcd", "/srv/out.tar", "/etc/*"},
		"unknown":       {"nope", "0123abcd", "/srv/out.tar"},
		"bad snapshot":  {"disk", "--latest", "/srv/out.tar"},
	} {
		if _, err := planBackupExport(args, nil); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestExportCaptureRefusesAnExistingFileALinkAndAMissingFolder(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "there.tar"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "gone"), filepath.Join(dir, "dangling.tar")); err != nil {
		t.Fatal(err)
	}
	for name, file := range map[string]string{"exists": "there.tar", "dangling link": "dangling.tar", "through a link": "link/out.tar", "no folder": "none/out.tar"} {
		if err := checkExportFile(filepath.Join(dir, file)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := checkExportFile(filepath.Join(real, "out.tar")); err != nil {
		t.Errorf("a new file in a real folder: %v", err)
	}
}

func exportStep(uid string, way, file string, produce ...string) Command {
	return Command{Argv: append([]string{stepBackupExport, uid, way, file}, produce...), Builtin: true}
}

func TestExportStepWritesAPrivateFileOfTheAdminAndNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.tar")
	if err := os.WriteFile(src, testTar(t, [2]string{"etc/hosts", "127.0.0.1 demo"}), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out.tar")
	uid := exportUIDMark + strconv.Itoa(os.Getuid())
	if err := runBackupExportStep(exportStep(uid, exportNative, out, "cat", src)); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(out)
	if err != nil || info.Mode() != 0o600 {
		t.Fatalf("%v %v", info, err)
	}
	if err := runBackupExportStep(exportStep(uid, exportNative, out, "cat", src)); err == nil {
		t.Error("overwrote the file")
	}
	zipOut := filepath.Join(dir, "out.zip")
	if err := runBackupExportStep(exportStep(uid, exportTarToZip, zipOut, "cat", src)); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(zipOut)
	if err != nil || len(zr.File) != 1 || zr.File[0].Name != "etc/hosts" {
		t.Fatalf("zip: %v %v", zr, err)
	}
	zr.Close()
}

func TestExportStepLeavesNoFileWhenTheToolFails(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "out")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	err := runBackupExportStep(exportStep(exportUIDMark+strconv.Itoa(os.Getuid()), exportNative, filepath.Join(dir, "out.tar"), "sh", "-c", "echo half; echo 'no repository' >&2; exit 3"))
	if err == nil || !strings.Contains(err.Error(), "no repository") {
		t.Errorf("error %v", err)
	}
	if err := runBackupExportStep(exportStep(exportUIDMark+strconv.Itoa(os.Getuid()), exportTarToZip, filepath.Join(dir, "out.zip"), "sh", "-c", "echo not a tar stream")); err == nil {
		t.Error("a broken stream became a file")
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("left %v", left)
	}
}

func TestExportStepRefusesWrongArguments(t *testing.T) {
	for name, c := range map[string]Command{
		"no owner":    exportStep("x", exportNative, "/srv/out.tar", "cat"),
		"bad owner":   exportStep("uid=-1", exportNative, "/srv/out.tar", "cat"),
		"bad way":     exportStep("uid=0", "zip", "/srv/out.tar", "cat"),
		"no suffix":   exportStep("uid=0", exportNative, "/srv/out", "cat"),
		"no command":  {Argv: []string{stepBackupExport, "uid=0", exportNative, "/srv/out.tar"}, Builtin: true},
		"private dir": exportStep("uid=0", exportNative, RestoreStage+"/out.tar", "cat"),
	} {
		if err := runBackupExportStep(c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
