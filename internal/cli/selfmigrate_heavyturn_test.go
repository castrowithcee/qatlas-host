package cli

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/deploysetup"
	"github.com/castrowithcee/qatlas-host/packaging"
)

func TestHeavyTurnTransitionInstallsTheUnitOnceAndReloadsSystemd(t *testing.T) {
	root := t.TempDir()
	var calls []string
	old := deploySetup
	t.Cleanup(func() { deploySetup = old })
	deploySetup.host.Run = func(_ context.Context, name string, args ...string) error {
		calls = append(calls, name+" "+args[0])
		return nil
	}
	if done, err := heavyTurnTransition.done(context.Background(), root); done || err != nil {
		t.Fatalf("done = %v, %v before the unit exists", done, err)
	}
	if err := heavyTurnTransition.apply(context.Background(), root); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, deploysetup.HeavyTurnUnitPath()))
	if err != nil || string(got) != string(packaging.HeavyTurnUnit) {
		t.Fatalf("unit = %q, %v", got, err)
	}
	if len(calls) != 1 || calls[0] != "systemctl daemon-reload" {
		t.Fatalf("calls = %q", calls)
	}
	if done, err := heavyTurnTransition.done(context.Background(), root); !done || err != nil {
		t.Fatalf("done = %v, %v after the unit exists", done, err)
	}
	if _, err := runTransitions(context.Background(), root, []transition{heavyTurnTransition}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 {
		t.Fatalf("a done step ran again: %q", calls)
	}
}
