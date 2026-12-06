package cli

import (
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestWindowShowAndStatusNameWhatTheWindowWaitsFor(t *testing.T) {
	w := control.WindowResult{Days: []string{"mon"}, Open: true, Running: true, WaitingFor: "backup"}
	if row := windowRow("system", w); row["waiting_for"] != "backup" {
		t.Fatalf("row %v", row)
	}
	var named bool
	for _, f := range windowFields(w) {
		named = named || f.Name == "waiting_for" && f.Value == "backup"
	}
	if !named {
		t.Fatalf("fields %v", windowFields(w))
	}
	if f := windowWaitFields("instance.alice.", &w); len(f) != 1 || f[0].Name != "instance.alice.window_waiting_for" || f[0].Value != "backup" {
		t.Fatalf("status fields %v", f)
	}
	w.WaitingFor = ""
	if row := windowRow("system", w); row["waiting_for"] != nil || windowWaitFields("", &w) != nil || windowWaitFields("", nil) != nil {
		t.Fatal("a window that does not wait names something it waits for")
	}
}
