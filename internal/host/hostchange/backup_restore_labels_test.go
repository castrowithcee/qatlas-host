package hostchange

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// fakeLabels is a host with SELinux on which every place has one label; it notes the labels that are set.
type fakeLabels struct{ set []string }

func (*fakeLabels) Active() (bool, error)               { return true, nil }
func (*fakeLabels) PlaceLabel(p string) (string, error) { return "label of " + filepath.Base(p), nil }

func (f *fakeLabels) SetTree(_ context.Context, p, label string) error {
	f.set = append(f.set, "set "+p+" "+label)
	return nil
}

func (f *fakeLabels) SettleTree(_ context.Context, p, place string) error {
	f.set = append(f.set, "settle "+p+" "+place)
	return nil
}

func useFakeLabels(t *testing.T) *fakeLabels {
	t.Helper()
	f, old := &fakeLabels{}, restoreLabels
	t.Cleanup(func() { restoreLabels = old })
	restoreLabels = f
	return f
}

func TestUnderSELinuxTheCopyOfRestoredFilesIsAStepWithLabels(t *testing.T) {
	restoreTargets(t)
	useFakeLabels(t)
	plan, err := planBackupRestoreFiles([]string{"disk", "0123abcd", "/", "/etc/hosts"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := builtinPrefix + stepRestoreCopy + " " + RestoreStage + "/etc/hosts /etc/hosts"
	if !slices.ContainsFunc(plan.Commands, func(c Command) bool { return c.Display() == want }) {
		t.Errorf("no %q in %v", want, plan.Commands)
	}
	for _, args := range [][]string{{"/etc/hosts", "/srv/hosts"}, {RestoreStage + "/etc/hosts", "srv"}, {RestoreStage + "/../x", "/srv/x"}, {RestoreStage}} {
		if err := runRestoreCopyStep(Command{Argv: append([]string{stepRestoreCopy}, args...), Builtin: true}); err == nil {
			t.Errorf("the arguments %q were taken", args)
		}
	}
}

func TestRestoredDataGetsTheLabelItsPlaceHadBeforeTheCopy(t *testing.T) {
	f, dir := useFakeLabels(t), t.TempDir()
	from := filepath.Join(dir, "stage")
	if err := os.MkdirAll(filepath.Join(from, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	files, data := filepath.Join(dir, "files"), filepath.Join(dir, "data")
	if err := copyLabelled(context.Background(), from, files); err != nil {
		t.Fatal(err)
	}
	if err := replaceStackData(context.Background(), from, data); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{files, data} {
		if _, err := os.Stat(filepath.Join(d, "sub")); err != nil {
			t.Error(err)
		}
	}
	if want := []string{"settle " + files + " label of files", "set " + data + " label of data"}; !slices.Equal(f.set, want) {
		t.Errorf("set %q, want %q", f.set, want)
	}
}
