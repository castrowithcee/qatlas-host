package hostchange

import (
	"archive/tar"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/backuptarget"
)

// useUnpackStage points the unpacking at a private temporary folder next to a sibling "outside" and returns both.
func useUnpackStage(t *testing.T) (stage, outside string) {
	t.Helper()
	root := t.TempDir()
	stage, outside = filepath.Join(root, "stage"), filepath.Join(root, "outside")
	if err := os.Mkdir(stage, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	oldStage, oldLimits, oldChown := unpackStage, unpackLimits, unpackChown
	unpackStage = stage
	unpackChown = func(string, int, int) error { return nil }
	unpackLimits = func() (backuptarget.Limits, error) {
		return backuptarget.Limits{MaxBytes: 1 << 20, MaxEntries: 100}, nil
	}
	t.Cleanup(func() { unpackStage, unpackLimits, unpackChown = oldStage, oldLimits, oldChown })
	recordSource(t)
	return stage, outside
}

func archiveFile(t *testing.T, data []byte) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "in.tar")
	if err := os.WriteFile(name, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}

// hostileTar holds a link out of the folder and a file written through it.
func hostileTar(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, h := range []*tar.Header{{Name: "etc", Typeflag: tar.TypeSymlink, Linkname: "../outside"}, {Name: "etc/passwd", Typeflag: tar.TypeReg, Mode: 0o644, Size: 1}} {
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Size > 0 {
			_, _ = tw.Write([]byte("x"))
		}
	}
	_ = tw.Close()
	return buf.Bytes()
}

func TestImportFilesPlanUnpacksAndLooksBeforeItCopies(t *testing.T) {
	file := archiveFile(t, testTar(t, [2]string{"etc/hosts", "h"}, [2]string{"srv/app/a", "a"}))
	plan, err := planBackupImportFiles([]string{file, "/", "/etc/hosts", "/srv/app"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	lines := displays(plan.Commands)
	want := []string{stopRestores, "rm -rf -- " + RestoreStage, "mkdir -p -m 0700 -- " + RestoreStage, builtinPrefix + stepBackupUnpack + " " + file + " /etc/hosts /srv/app",
		"find " + RestoreStage + "/etc/hosts -maxdepth 0", "find " + RestoreStage + "/srv/app -maxdepth 0"}
	if !slices.Equal(lines[:6], want) {
		t.Errorf("start:\n%s", strings.Join(lines, "\n"))
	}
	if !slices.Contains(lines, "cp -a --remove-destination -T -- "+RestoreStage+"/srv/app /srv/app") || lines[len(lines)-1] != "rm -rf -- "+RestoreStage {
		t.Errorf("end:\n%s", strings.Join(lines, "\n"))
	}
	for _, s := range []string{"private folder", "no entry may lie outside", "setuid", "zip archive has no owners", "never"} {
		if !strings.Contains(plan.Sentence+" never", s) {
			t.Errorf("the sentence lacks %q: %s", s, plan.Sentence)
		}
	}
	if plan.NotReversible == "" {
		t.Error("claims to be reversible")
	}
}

func TestImportTakesTheWholeArchiveOnlyIntoAFolder(t *testing.T) {
	file := archiveFile(t, testTar(t, [2]string{"a", "a"}))
	plan, err := planBackupImportFiles([]string{file, "/srv/restored", "/"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	lines := displays(plan.Commands)
	if lines[3] != builtinPrefix+stepBackupUnpack+" "+file || !slices.Contains(lines, "cp -a --remove-destination -T -- "+RestoreStage+" /srv/restored") {
		t.Errorf("\n%s", strings.Join(lines, "\n"))
	}
	if _, err := planBackupImportFiles([]string{file, "/", "/"}, nil); err == nil {
		t.Error("the whole archive over the root was accepted")
	}
}

func TestImportRefusesWhatARestoreRefuses(t *testing.T) {
	file := archiveFile(t, testTar(t, [2]string{"a", "a"}))
	for name, args := range map[string][]string{
		"relative file":    {"in.tar", "/", "/etc"},
		"private area":     {RestoreStage + "/in.tar", "/", "/etc"},
		"dotdot file":      {"/srv/../in.tar", "/", "/etc"},
		"no path":          {file, "/"},
		"relative path":    {file, "/", "etc"},
		"dotdot path":      {file, "/", "/srv/../etc"},
		"wildcard":         {file, "/", "/srv/*"},
		"twice":            {file, "/", "/srv/a", "/srv/a"},
		"private place":    {file, RestoreStage, "/etc"},
		"journal":          {file, "/", "/var/lib/qhost-host/journal/x"},
		"all to old place": {file, "/", "/"},
	} {
		if _, err := planBackupImportFiles(args, nil); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestImportCaptureChecksTheArchiveBeforeAnythingRuns(t *testing.T) {
	useUnpackStage(t)
	dest := t.TempDir()
	good := archiveFile(t, testTar(t, [2]string{"etc/hosts", "h"}))
	plan, err := planBackupImportFiles([]string{good, dest, "/etc/hosts"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Capture(context.Background()); err != nil {
		t.Errorf("a good archive: %v", err)
	}
	for name, c := range map[string]struct {
		file string
		path string
	}{
		"hostile":    {archiveFile(t, hostileTar(t)), "/etc"},
		"no path":    {good, "/srv"},
		"not there":  {filepath.Join(t.TempDir(), "gone.tar"), "/etc/hosts"},
		"no archive": {archiveFile(t, []byte("plain text, no archive at all")), "/etc"},
	} {
		plan, err := planBackupImportFiles([]string{c.file, dest, c.path}, nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if _, err := plan.Capture(context.Background()); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestImportCaptureRefusesAPlaceThroughALink(t *testing.T) {
	useUnpackStage(t)
	root := t.TempDir()
	if err := os.Symlink(root, filepath.Join(t.TempDir(), "x")); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	good := archiveFile(t, testTar(t, [2]string{"etc/hosts", "h"}))
	plan, err := planBackupImportFiles([]string{good, link, "/etc/hosts"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Capture(context.Background()); err == nil {
		t.Error("a place through a link was accepted")
	}
}

func TestUnpackStepFillsOnlyThePrivateFolder(t *testing.T) {
	stage, outside := useUnpackStage(t)
	file := archiveFile(t, testTar(t, [2]string{"etc/", ""}, [2]string{"etc/hosts", "h"}, [2]string{"srv/a", "a"}))
	if err := runBackupUnpackStep(unpackCommand(file, []string{"/etc"})); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(stage, "etc/hosts")); string(b) != "h" {
		t.Errorf("content %q", b)
	}
	if _, err := os.Stat(filepath.Join(stage, "srv")); err == nil {
		t.Error("an entry outside the selection was unpacked")
	}
	if err := runBackupUnpackStep(unpackCommand(archiveFile(t, hostileTar(t)), nil)); err == nil {
		t.Error("a hostile archive was unpacked")
	}
	if left, _ := os.ReadDir(outside); len(left) != 0 {
		t.Errorf("something landed outside: %v", left)
	}
}

func TestUnpackStepNeedsAPrivateFolderAndPlainArguments(t *testing.T) {
	stage, _ := useUnpackStage(t)
	file := archiveFile(t, testTar(t, [2]string{"a", "a"}))
	if err := os.Chmod(stage, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := runBackupUnpackStep(unpackCommand(file, nil)); err == nil {
		t.Error("a folder others may enter was used")
	}
	if err := os.Chmod(stage, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]Command{
		"no file":  {Argv: []string{stepBackupUnpack}},
		"relative": unpackCommand("in.tar", nil),
		"wildcard": unpackCommand(file, []string{"/a/*"}),
		"dotdot":   unpackCommand(file, []string{"/a/../b"}),
	} {
		if err := runBackupUnpackStep(c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestUnpackStepRefusesMoreDataThanTheDiskTakes(t *testing.T) {
	useUnpackStage(t)
	unpackLimits = func() (backuptarget.Limits, error) { return backuptarget.Limits{MaxBytes: 10, MaxEntries: 100}, nil }
	file := archiveFile(t, testTar(t, [2]string{"a", strings.Repeat("x", 100)}))
	if err := runBackupUnpackStep(unpackCommand(file, nil)); err == nil {
		t.Error("an archive beyond the free space was unpacked")
	}
}

func TestImportStackFollowsTheRestoreOfAStack(t *testing.T) {
	f := useFakeRestore(t)
	f.parts = shopParts
	parts, err := RestoreStackParts(shopParts)
	if err != nil {
		t.Fatal(err)
	}
	useUnpackStage(t)
	file := archiveFile(t, testTar(t, [2]string{"srv/stacks/shop/data/a", "a"}, [2]string{"var/lib/docker/volumes/demo-shop_db/_data/b", "b"},
		[2]string{"var/lib/qhost-deploy/dumps/shop/db.sql", "dump"}))
	plan, err := planBackupImportStack(append([]string{file, "shop"}, parts...), nil)
	if err != nil {
		t.Fatal(err)
	}
	lines := displays(plan.Commands)
	if !strings.HasPrefix(lines[3], builtinPrefix+stepBackupUnpack+" "+file+" /srv/stacks/shop/data ") {
		t.Errorf("extract: %s", lines[3])
	}
	checkStackOrder(t, append([]string{"systemd-run"}, lines[1:]...))
	if !strings.Contains(plan.Sentence, "the archive file "+file) || !strings.Contains(plan.Sentence, "stays stopped") {
		t.Errorf("sentence: %s", plan.Sentence)
	}
	if _, err := plan.Capture(context.Background()); err != nil {
		t.Errorf("capture: %v", err)
	}
	short := archiveFile(t, testTar(t, [2]string{"srv/stacks/shop/data/a", "a"}))
	plan, _ = planBackupImportStack(append([]string{short, "shop"}, parts...), nil)
	if _, err := plan.Capture(context.Background()); err == nil {
		t.Error("an archive without the volume and the dump was accepted")
	}
	if _, err := planBackupImportStack(append([]string{file, "../shop"}, parts...), nil); err == nil {
		t.Error("a bad stack name was accepted")
	}
}
