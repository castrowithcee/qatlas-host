package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
)

// applyWithRevert makes a change with a deadline in the change fixture, whose clock starts at 2030-01-02 03:04:05,
// and returns its journal id.
func applyWithRevert(t *testing.T) (*changeFixture, string) {
	t.Helper()
	f := newChangeFixture(t, 0)
	changeEnv.unitDir, changeEnv.stampDir = t.TempDir(), t.TempDir()
	useControllingTerminal(t, true)
	code, out, errOut := run(t, "host", "apply", "demo.set", "alpha", "new", "--revert-after", "10m", "--confirm", "--output", "json")
	m := decode(t, out)
	if code != 0 || !strings.HasPrefix(m["revert_at"].(string), "2030-01-02T03:") {
		t.Fatalf("code %d out %q err %q", code, out, errOut)
	}
	return f, m["journal_id"].(string)
}

func useLogin(began time.Time) {
	changeEnv.loginStart = func() (time.Time, error) { return began, nil }
}

func orderTimer(id string) string {
	return filepath.Join(changeEnv.unitDir, "qhost-revert-"+id+".timer")
}

func journalRow(t *testing.T) map[string]any {
	t.Helper()
	_, out, _ := run(t, "host", "journal", "--output", "json")
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil || len(rows) == 0 {
		t.Fatalf("journal %q: %v", out, err)
	}
	return rows[0]
}

func TestHostConfirmRefusesAnOldLoginOrNone(t *testing.T) {
	_, id := applyWithRevert(t)
	if row := journalRow(t); row["revert_at"] == "" || row["confirmed_at"] != "" {
		t.Fatalf("journal row %v", row)
	}
	useLogin(time.Date(2030, 1, 2, 3, 0, 0, 0, time.UTC))
	code, _, errOut := run(t, "host", "confirm", id)
	if code == 0 || !strings.Contains(errOut, "new SSH connection") {
		t.Fatalf("old login: code %d err %q", code, errOut)
	}
	changeEnv.loginStart = nil
	if code, _, errOut := run(t, "host", "confirm", id); code == 0 || !strings.Contains(errOut, "no way to find the login") {
		t.Fatalf("no login: code %d err %q", code, errOut)
	}
	if _, err := os.Stat(orderTimer(id)); err != nil || journalRow(t)["confirmed_at"] != "" {
		t.Fatalf("a refused confirmation removed the order or marked the entry: %v", err)
	}
}

func TestHostConfirmFromANewLoginDeletesTheOrder(t *testing.T) {
	f, id := applyWithRevert(t)
	f.w.calls = nil
	useLogin(time.Date(2030, 1, 2, 3, 5, 0, 0, time.UTC))
	code, out, errOut := run(t, "host", "confirm", id, "--output", "json")
	if code != 0 || decode(t, out)["confirmed_at"] == "" || decode(t, out)["journal_id"] != id {
		t.Fatalf("new login: code %d out %q err %q", code, out, errOut)
	}
	if _, err := os.Stat(orderTimer(id)); !os.IsNotExist(err) {
		t.Errorf("the order is still there: %v", err)
	}
	if got := strings.Join(f.w.calls, "|"); got != "systemctl stop qhost-revert-"+id+".timer|systemctl daemon-reload" {
		t.Errorf("calls %s", got)
	}
	if row := journalRow(t); row["confirmed_at"] == "" || row["revert_at"] == "" {
		t.Errorf("journal row %v", row)
	}
}

func TestHostConfirmIsForAPersonAtATerminal(t *testing.T) {
	_, id := applyWithRevert(t)
	useLogin(time.Date(2030, 1, 2, 3, 5, 0, 0, time.UTC))
	if code, _, errOut := run(t, "host", "confirm", id, "--agent"); code == 0 || !strings.Contains(errOut, "not for an agent") {
		t.Errorf("agent: code %d err %q", code, errOut)
	}
	useControllingTerminal(t, false)
	if code, _, errOut := run(t, "host", "confirm", id); code == 0 || !strings.Contains(errOut, "needs a terminal") {
		t.Errorf("no terminal: code %d err %q", code, errOut)
	}
	if _, err := os.Stat(orderTimer(id)); err != nil || journalRow(t)["confirmed_at"] != "" {
		t.Fatalf("a refused confirmation removed the order or marked the entry: %v", err)
	}
}

func TestHostConfirmRefusesAChangeThatDidNotFinish(t *testing.T) {
	f := newChangeFixture(t, 0)
	useControllingTerminal(t, true)
	const id = "20300102T030405.000000Z-abcdef"
	j, err := changeEnv.openJournal()
	if err != nil {
		t.Fatal(err)
	}
	e := hostchange.Entry{ID: id, Action: "demo.set", Result: hostchange.ResultPending, RevertAt: time.Date(2030, 1, 2, 3, 14, 5, 0, time.UTC)}
	if err := j.Write(e); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := run(t, "host", "confirm", id)
	if code == 0 || !strings.Contains(errOut, "did not finish") || !strings.Contains(errOut, "sudo qhost host undo "+id) || len(f.w.calls) != 0 {
		t.Errorf("code %d, stderr %q, ran %v", code, errOut, f.w.calls)
	}
}

// failTakeBack lets the move of the deadline after a change and then the command that restores alpha fail.
type failTakeBack struct {
	hostchange.Executor
	restarts int
}

func (e *failTakeBack) Run(ctx context.Context, c hostchange.Command) ([]byte, error) {
	if strings.HasPrefix(c.Display(), "systemctl restart") {
		e.restarts++
		if e.restarts == 2 {
			return nil, errors.New("exit status 1")
		}
	}
	if c.Display() == "demo-set alpha old" {
		return nil, errors.New("exit status 1")
	}
	return e.Executor.Run(ctx, c)
}

func TestHostApplySaysThatAChangeIsNotTakenBack(t *testing.T) {
	newChangeFixture(t, 0)
	changeEnv.unitDir, changeEnv.stampDir = t.TempDir(), t.TempDir()
	useControllingTerminal(t, true)
	changeEnv.exec = &failTakeBack{Executor: changeEnv.exec}
	code, out, errOut := run(t, "host", "apply", "demo.set", "alpha", "new", "--revert-after", "10m", "--confirm", "--output", "json")
	m := decode(t, out)
	id := m["journal_id"].(string)
	if code == 0 || m["not_restored"] != id || m["second_attempt_at"] == "" || !strings.Contains(errOut, "not taken back") ||
		!strings.Contains(errOut, "sudo qhost host undo "+id) || strings.Contains(errOut, "host confirm") {
		t.Fatalf("code %d out %q err %q", code, out, errOut)
	}
	if _, err := os.Stat(orderTimer(id)); err != nil {
		t.Errorf("the order of the second attempt is gone: %v", err)
	}
	row := journalRow(t)
	if row["not_restored"] != true || row["reversible"] != true || !strings.Contains(row["next_step"].(string), "tried once more") {
		t.Errorf("journal row %v", row)
	}
	if code, _, errOut := run(t, "host", "confirm", id); code == 0 || !strings.Contains(errOut, "cannot be confirmed") {
		t.Errorf("confirm: code %d err %q", code, errOut)
	}
}
