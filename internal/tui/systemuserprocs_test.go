package tui

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// runningProcess puts a process of uid with a command line into the fake process table of the model.
func runningProcess(t *testing.T, m *Model, pid, uid int, name, cmdline string) {
	t.Helper()
	dir := filepath.Join(m.sys.proc, strconv.Itoa(pid))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	status := "Name:\t" + name + "\nUid:\t" + strconv.Itoa(uid) + "\t" + strconv.Itoa(uid) + "\t0\t0\n"
	if err := os.WriteFile(filepath.Join(dir, "status"), []byte(status), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cmdline"), []byte(strings.ReplaceAll(cmdline, " ", "\x00")), 0o644); err != nil {
		t.Fatal(err)
	}
}

// appliedActions are the actions of the changes asked for, in order.
func appliedActions(f *fakeRoot) []string {
	var ids []string
	for _, r := range f.reqs {
		if i := slices.Index(r.Args, "--"); !r.Validate && i >= 0 && r.Args[1] == "apply" {
			ids = append(ids, r.Args[i+1])
		}
	}
	return ids
}

func TestDeleteWithProcessesLocksEndsAndDeletes(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	runningProcess(t, m, 4711, 1002, "sleep", "sleep 600")
	toUser(t, m, "cleo")
	send(m, "d", "ctrl+s")
	screen := flat(m.render())
	for _, want := range []string{"4711 sleep 600", "usermod -L", "end-processes cleo", "userdel cleo"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the preview lacks %q:\n%s", want, screen)
		}
	}
	send(m, "y")
	want := []string{hostchange.ActionUserLock, hostchange.ActionUserEndProcesses, hostchange.ActionUserDelete}
	if got := appliedActions(f); !slices.Equal(got, want) {
		t.Fatalf("actions %q, want %q", got, want)
	}
}

func TestDeleteWithProcessesStopsAtARefusedStep(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	f.reports = func(argv []string) string {
		if slices.Contains(argv, hostchange.ActionUserEndProcesses) {
			return `{"journal_id":"","action":"user.end-processes","result":"refused","override":"","error":"cleo is stuck"}`
		}
		return appliedReport("demo")
	}
	runningProcess(t, m, 4711, 1002, "sleep", "sleep 600")
	toUser(t, m, "cleo")
	send(m, "d", "ctrl+s", "y")
	if got := appliedActions(f); !slices.Equal(got, []string{hostchange.ActionUserLock, hostchange.ActionUserEndProcesses}) {
		t.Fatalf("actions %q", got)
	}
	if !strings.Contains(flat(m.render()), "cleo is stuck") {
		t.Fatalf("the refusal is not shown:\n%s", m.render())
	}
}

func TestDeleteWithProcessesOfEngineUserIsRefusedBeforeAnything(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	runningProcess(t, m, 4711, 1002, "dockerd", "dockerd")
	toUser(t, m, "cleo")
	send(m, "d", "ctrl+s")
	if m.modal != nil || len(appliedActions(f)) != 0 || !strings.Contains(flat(m.render()), "container engine") {
		t.Fatalf("a user with an engine was offered the chain:\n%s", m.render())
	}
}

func TestLockOffersEndingSessionsAsAChoiceNotTheDefault(t *testing.T) {
	m, f := systemModel(t, i18n.English, wideWidth, 40)
	runningProcess(t, m, 4711, 1002, "sleep", "sleep 600")
	toUser(t, m, "cleo")
	pickChangeRow(t, m, chgLock)
	send(m, "ctrl+s")
	if !strings.Contains(flat(m.render()), "Running sessions stay open until they end.") {
		t.Fatalf("the default does not keep the sessions:\n%s", m.render())
	}
	send(m, "y")
	if got := appliedActions(f); !slices.Equal(got, []string{hostchange.ActionUserLock}) {
		t.Fatalf("actions %q", got)
	}
	send(m, "esc")
	toUser(t, m, "cleo")
	pickChangeRow(t, m, chgLock)
	send(m, "pick:next", "ctrl+s", "y")
	if got := appliedActions(f)[1:]; !slices.Equal(got, []string{hostchange.ActionUserLock, hostchange.ActionUserEndProcesses}) {
		t.Fatalf("actions %q", got)
	}
}

func TestGoldenSystemLockWithProcesses(t *testing.T) {
	goldenSystem(t, "system.user.lock.processes", func(t *testing.T, m *Model) {
		runningProcess(t, m, 4711, 1002, "sleep", "sleep 600")
		toUser(t, m, "cleo")
		pickChangeRow(t, m, chgLock)
	})
}

func TestGoldenSystemDeleteWithProcessesConfirm(t *testing.T) {
	goldenSystem(t, "system.user.delete.processes", func(t *testing.T, m *Model) {
		runningProcess(t, m, 4711, 1002, "sleep", "sleep 600")
		toUser(t, m, "cleo")
		send(m, "d", "ctrl+s")
	})
}
