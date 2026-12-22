package hostchange

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/oldaccounts"
)

// stacksExec runs the step itself and records every other command; the ones that name fail end with an error.
type stacksExec struct {
	ran  []string
	fail string
}

func (e *stacksExec) Run(ctx context.Context, c Command) ([]byte, error) {
	if c.Argv[0] == stepRestoreStacks {
		return runSystemBuiltin(ctx, c)
	}
	line := strings.Join(c.Argv, " ")
	e.ran = append(e.ran, line)
	if e.fail != "" && strings.Contains(line, e.fail) {
		return nil, errors.New("exit status 1")
	}
	return nil, nil
}

func stacksRunner(t *testing.T, e Executor, live *strings.Builder) *Runner {
	t.Helper()
	j, err := OpenJournal(filepath.Join(t.TempDir(), "host", "journal"), os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	return &Runner{Registry: Default(), Journal: j, Exec: e, Now: time.Now, Live: live}
}

func TestRestoreStacksGoesOnAfterAStackThatFails(t *testing.T) {
	restoreTargets(t)
	useUnpackStage(t)
	useFakeRestore(t).parts = shopParts
	calls := recordSource(t)
	e := &stacksExec{fail: stepStackRestoreData + " broken"}
	var live strings.Builder
	r := stacksRunner(t, e, &live)
	res, err := r.Apply(context.Background(), ActionBackupRestoreStacks, []string{"disk", "0123abcd", "stack:system/broken", "stack:system/shop"}, nil)
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%+v %v", res.Entry, err)
	}
	if !slices.Equal(*calls, []string{stopRestores, stopRestores}) {
		t.Errorf("an extract that was cut off is not ended at the start and at the end: %q", *calls)
	}
	got := ParseRestoreOutcomes([]byte(live.String()))
	if len(got) != 2 || got[0].Status != RestoreSkipped || !strings.Contains(got[0].Reason, "exit status 1") || got[1].Status != RestoreApplied {
		t.Errorf("%+v", got)
	}
	if list, _ := r.Journal.List(); len(list) != 3 {
		t.Errorf("%d entries in the journal, want one for the step and one for each stack", len(list))
	}
	for _, bad := range []string{"shop", "stack:shop", "stack:system/../x", "stack:other/shop", "stack:rootless:/shop"} {
		if _, err := restoreStacksEntries([]string{bad}); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
}

// borg looks owners up by name, which would move the data of a container on a host whose accounts have other numbers.
func TestRestoreStackTakesTheOwnersOfAnotherHostByNumber(t *testing.T) {
	const here, other = "00000000000000000000000000000001", "00000000000000000000000000000002"
	for _, c := range []struct {
		target, old string
		numeric     bool
	}{{"vault", other, true}, {"vault", here, false}, {"vault", "", false}, {"disk", other, false}} {
		w := newRestoreWorld(t)
		useFakeRestore(t).parts = shopParts
		oldID := hostMachineID
		t.Cleanup(func() { hostMachineID = oldID })
		hostMachineID = filepath.Join(w.root, "machine-id")
		w.write(t, "machine-id", here+"\n")
		if c.old != "" {
			w.snapshot[machineIDPath] = c.old + "\n"
		}
		sourceOutput = func(_ context.Context, argv []string) ([]byte, error) {
			switch p := argv[len(argv)-1]; {
			case !strings.HasSuffix(p, strings.TrimPrefix(machineIDPath, "/")) || c.old == "":
				return nil, nil
			case strings.Contains(strings.Join(argv, " "), " list "):
				return []byte("-r--r--r-- root root 33 " + strings.TrimPrefix(machineIDPath, "/") + "\n"), nil
			}
			return []byte(c.old + "\n"), nil
		}
		args := shopArgs(t)
		args[0] = c.target
		plan, err := planBackupRestoreStack(args, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := plan.Capture(context.Background()); err != nil {
			t.Fatal(err)
		}
		cmds, err := plan.Resolve(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(displays(cmds)[3], "--numeric-ids"); got != c.numeric {
			t.Errorf("%s from %q: by number %v, want %v: %s", c.target, c.old, got, c.numeric, displays(cmds)[3])
		}
	}
}

func TestRestoreStackNamesTheAccountsWithAnotherNumberHere(t *testing.T) {
	w := newDataWorld(t)
	if note := movedAccountsNote("disk", "0123abcd"); note != "" {
		t.Errorf("without restored accounts: %q", note)
	}
	w.write(t, "/etc/passwd", "anna:x:1001:1001::/home/anna:/bin/sh\nsame:x:1002:1002::/home/same:/bin/sh\n")
	_, target, _, err := restoreSource("test", []string{"disk", "0123abcd"})
	if err != nil {
		t.Fatal(err)
	}
	n := oldaccounts.Numbers{Format: 1, Users: []oldaccounts.Number{{Name: "anna", Old: 1000, New: 1001}, {Name: "same", Old: 1002, New: 1002}, {Name: "gone", Old: 1003, New: -1}}}
	if err := n.Save(numbersFile("disk", target, "0123abcd")); err != nil {
		t.Fatal(err)
	}
	if note := movedAccountsNote("disk", "0123abcd"); !strings.Contains(note, "user anna (1000 there") || strings.Contains(note, "same (") || strings.Contains(note, "gone") {
		t.Errorf("%q", note)
	}
}
