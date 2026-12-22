package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHostApplyWithRevertAfterOrdersTheRevert(t *testing.T) {
	f := newChangeFixture(t, 0)
	changeEnv.unitDir = t.TempDir()

	code, _, errOut := run(t, "host", "apply", "demo.set", "alpha", "new", "--revert-after", "5m")
	if code != 2 || !strings.Contains(errOut, "within 5m0s, the root helper takes the change back") || len(f.w.calls) != 0 {
		t.Fatalf("preview: code %d err %q calls %v", code, errOut, f.w.calls)
	}
	code, out, errOut := run(t, "host", "apply", "demo.set", "alpha", "new", "--revert-after", "5m", "--confirm", "--output", "json")
	if code != 0 || decode(t, out)["result"] != "applied" || !strings.Contains(errOut, "takes the change back at 2030-01-02T03:") {
		t.Fatalf("code %d out %q err %q", code, out, errOut)
	}
	id, _ := decode(t, out)["journal_id"].(string)
	if _, err := os.Stat(filepath.Join(changeEnv.unitDir, "qhost-revert-"+id+".timer")); err != nil {
		t.Errorf("no order: %v", err)
	}
	if got := strings.Join(f.w.calls, "|"); !strings.HasSuffix(got, "|systemctl restart qhost-revert-"+id+".timer") {
		t.Errorf("calls %s", got)
	}
	if got := strings.Join(f.w.calls, "|"); !strings.HasPrefix(got, "systemctl daemon-reload|systemctl restart qhost-revert-"+id+".timer|demo-set ") {
		t.Errorf("the order comes after the first command: %s", got)
	}
}

func TestHostApplyRefusesAnInvalidRevertAfter(t *testing.T) {
	f := newChangeFixture(t, 0)
	changeEnv.unitDir = t.TempDir()
	for _, args := range [][]string{
		{"host", "apply", "demo.set", "alpha", "new", "--revert-after", "10s", "--confirm"},
		{"host", "apply", "demo.set", "alpha", "new", "--revert-after", "10s"},
		{"host", "apply", "demo.login", "--revert-after", "10m"},
		{"host", "apply", "--proposal", "demo", "--revert-after", "10m", "--confirm"},
	} {
		if code, _, errOut := run(t, args...); code != 2 || strings.Contains(errOut, "These commands run") {
			t.Errorf("%v: code %d err %q", args, code, errOut)
		}
	}
	if len(f.w.calls) != 0 || journalFiles(t, f.dir) != 0 {
		t.Errorf("ran %v", f.w.calls)
	}
}
